package clustersetup

import (
	"context"
	"errors"
	"sync"
	"time"

	"orchestrator/internal/ports/persistence"
)

// failure carries a public reason code; the cause is never shown.
type failure struct {
	code string
	err  error
}

func (f *failure) Error() string { return f.code }
func (f *failure) Unwrap() error { return f.err }

func fail(code string, err error) error {
	if err == nil {
		err = errors.New(code)
	}
	return &failure{code: code, err: err}
}

func reasonOf(err error) string {
	var f *failure
	if errors.As(err, &f) {
		return f.code
	}
	if errors.Is(err, persistence.ErrOperationLost) {
		return ReasonLeaseExpired
	}
	return ReasonClusterUnavailable
}

// run executes one fenced operation and keeps its lease.
type run struct {
	s      *Service
	mu     sync.Mutex
	op     persistence.ClusterOperation
	ctx    context.Context
	cancel context.CancelFunc
	lost   bool
}

func (r *run) execute(fn func(r *run) error) {
	r.ctx, r.cancel = context.WithCancel(r.s.base)
	defer r.cancel()
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(r.s.cfg.LeaseTTL / 3)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-r.ctx.Done():
				return
			case <-ticker.C:
				r.mu.Lock()
				_ = r.writeLocked()
				r.mu.Unlock()
			}
		}
	}()
	err := fn(r)
	close(done)
	code := ""
	if err != nil {
		code = reasonOf(err)
	}
	r.finish(context.Background(), code)
}

// writeLocked renews the lease with the current progress.
func (r *run) writeLocked() error {
	if r.lost {
		return persistence.ErrOperationLost
	}
	now := r.s.now()
	r.op.LeaseUntil = now.Add(r.s.cfg.LeaseTTL)
	r.op.UpdatedAt = now
	err := r.s.repo.UpdateClusterOperation(context.Background(), r.op)
	if errors.Is(err, persistence.ErrOperationLost) {
		r.lost = true
		if r.cancel != nil {
			r.cancel()
		}
	}
	return err
}

func (r *run) setStep(key, status, reason string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.s.now()
	for i := range r.op.Steps {
		if r.op.Steps[i].Key != key {
			continue
		}
		r.op.Steps[i].Status = status
		r.op.Steps[i].ReasonCode = reason
		if status == StepRunning {
			r.op.Steps[i].StartedAt = &now
		} else {
			r.op.Steps[i].FinishedAt = &now
		}
	}
	return r.writeLocked()
}

// step runs one named step; a lost lease stops the operation.
func (r *run) step(key string, fn func(ctx context.Context) error) error {
	if err := r.setStep(key, StepRunning, ""); errors.Is(err, persistence.ErrOperationLost) {
		return err
	}
	if err := fn(r.ctx); err != nil {
		_ = r.setStep(key, StepFailed, reasonOf(err))
		return err
	}
	if err := r.setStep(key, StepSucceeded, ""); errors.Is(err, persistence.ErrOperationLost) {
		return err
	}
	return nil
}

func (r *run) finish(_ context.Context, code string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lost {
		return
	}
	now := r.s.now()
	r.op.Status = OpSucceeded
	if code != "" {
		r.op.Status = OpFailed
		r.op.ReasonCode = code
	}
	r.op.FinishedAt = &now
	for i := range r.op.Steps {
		if code == "" {
			continue
		}
		// The interrupted step carries the reason; later steps never ran.
		switch r.op.Steps[i].Status {
		case StepRunning:
			r.op.Steps[i].Status = StepFailed
			if r.op.Steps[i].ReasonCode == "" {
				r.op.Steps[i].ReasonCode = code
			}
		case StepPending:
			r.op.Steps[i].Status = StepSkipped
		}
	}
	_ = r.writeLocked()
}

// poll calls check until it reports done, fails or the timeout passes.
func (s *Service) poll(ctx context.Context, timeout time.Duration, check func(ctx context.Context) (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()
	for {
		done, err := check(ctx)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// mergeReceipt keeps every recorded object, replacing identities that a
// later apply returned.
func mergeReceipt(old, applied []persistence.ClusterObject) []persistence.ClusterObject {
	key := func(o persistence.ClusterObject) string {
		return o.Cluster + "|" + o.APIVersion + "|" + o.Kind + "|" + o.Namespace + "|" + o.Name
	}
	index := map[string]int{}
	out := make([]persistence.ClusterObject, 0, len(old)+len(applied))
	for _, o := range old {
		index[key(o)] = len(out)
		out = append(out, o)
	}
	for _, o := range applied {
		if i, ok := index[key(o)]; ok {
			out[i] = o
			continue
		}
		index[key(o)] = len(out)
		out = append(out, o)
	}
	return out
}

// deleteReceipt deletes receipt objects in safe order: namespaced objects in
// reverse, then cluster-scoped ones, Namespaces last.
func (s *Service) deleteReceipt(ctx context.Context, targets map[string]Target, receipt []persistence.ClusterObject) error {
	var namespaced, scoped, namespaces []persistence.ClusterObject
	for i := len(receipt) - 1; i >= 0; i-- {
		o := receipt[i]
		switch {
		case o.Kind == "Namespace":
			namespaces = append(namespaces, o)
		case o.Namespace == "":
			scoped = append(scoped, o)
		default:
			namespaced = append(namespaced, o)
		}
	}
	for _, group := range [][]persistence.ClusterObject{namespaced, scoped, namespaces} {
		for _, o := range group {
			t, ok := targets[o.Cluster]
			if !ok {
				return fail(ReasonDeleteFailed, errors.New("receipt names an unknown cluster"))
			}
			if err := s.cluster.Delete(ctx, t, o); err != nil {
				return fail(ReasonDeleteFailed, err)
			}
		}
	}
	return nil
}
