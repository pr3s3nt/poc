package http

import (
	"context"
	"time"

	appdelivery "orchestrator/internal/application/delivery"
	appsvc "orchestrator/internal/application/deployment"
	deliverydomain "orchestrator/internal/domain/delivery"
	"orchestrator/internal/domain/deployment"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/ports/persistence"
)

// markNowServing sets NowServing on failed Deployments whose published revision
// was observed running after the failure (UC-06 CD-12). It reads stored
// observations only; the FAILED result is history and never changes.
func (s *Server) markNowServing(ctx context.Context, organizationKey, applicationKey, environmentKey string, list []deployment.Deployment) {
	candidate := false
	for _, d := range list {
		candidate = candidate || failedAfterPublish(d)
	}
	if !candidate || s.reconciliation == nil {
		return
	}
	op, ok := s.lastDeliveryOperation(ctx, applicationKey, environmentKey)
	if !ok || (op.Status != environment.OpFailed && op.Status != environment.OpRecovered) {
		return
	}
	rows, env, err := s.reconciliation.StoredObservations(ctx, organizationKey, applicationKey, environmentKey, "", 200)
	if err != nil || env.Busy() {
		return
	}
	applyNowServing(list, op, env, rows, time.Now().UTC())
}

func applyNowServing(list []deployment.Deployment, op environment.Operation, env environment.Environment, rows []persistence.DeliveryObservation, now time.Time) {
	// The oldest observation of a workload's units, or zero when one is not running.
	serving := map[string]time.Time{}
	for _, row := range rows {
		observed := row.Observation.Effective(now, appdelivery.ObservationInterval)
		at := observed.ObservedAt
		if !observed.Complete || observed.Health != deliverydomain.Healthy || observed.Sync != deliverydomain.InSync ||
			observed.ObservedRevision == "" || observed.ObservedRevision != observed.IntendedRevision {
			at = time.Time{}
		}
		if prior, seen := serving[row.WorkloadID]; !seen || at.Before(prior) {
			serving[row.WorkloadID] = at
		}
	}
	for i := range list {
		d := &list[i]
		if !failedAfterPublish(*d) || d.EnvironmentID != env.ID || d.TargetGeneration != env.TargetGeneration || d.StartedAt.Before(op.StartedAt) {
			continue
		}
		at, seen := serving[d.WorkloadID]
		if !seen {
			// One release carries every workload of the Environment (ADR-042).
			at = serving[deliverydomain.EnvironmentWorkload]
		}
		d.NowServing = at.After(*d.FinishedAt)
	}
}

func failedAfterPublish(d deployment.Deployment) bool {
	return d.Status == deployment.StatusFailed && d.FinishedAt != nil && appsvc.PublishedFailure(d.FailureReason)
}

// lastDeliveryOperation returns the newest operation that changes what runs.
func (s *Server) lastDeliveryOperation(ctx context.Context, applicationKey, environmentKey string) (environment.Operation, bool) {
	ops, err := s.store.ListOperations(ctx, applicationKey, environmentKey, 20)
	if err != nil {
		return environment.Operation{}, false
	}
	for _, op := range ops {
		switch op.Kind {
		case environment.OpDeploy, environment.OpRemove:
			return op, true
		}
	}
	return environment.Operation{}, false
}

// failedRevisionServing reports whether everything the last operation failed to
// bring up is running now.
func (s *Server) failedRevisionServing(ctx context.Context, organizationKey string, env environment.Environment) bool {
	op, ok := s.lastDeliveryOperation(ctx, env.ApplicationKey, env.Key)
	if !ok {
		return false
	}
	history, err := s.store.ListDeployments(ctx, env.ApplicationKey, env.Key)
	if err != nil {
		return false
	}
	failed := []deployment.Deployment{}
	for _, d := range history {
		if d.Status == deployment.StatusFailed && !d.StartedAt.Before(op.StartedAt) {
			failed = append(failed, d)
		}
	}
	s.markNowServing(ctx, organizationKey, env.ApplicationKey, env.Key, failed)
	for _, d := range failed {
		if !d.NowServing {
			return false
		}
	}
	return len(failed) > 0
}
