package configuration

import (
	"context"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"sort"
	"strings"

	"orchestrator/internal/domain/deployment"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/secretstore"
	configport "orchestrator/internal/ports/configuration"
	"orchestrator/internal/ports/persistence"
)

// SetClusterAuthority enables choosing the store by the Environment's cluster.
func (s *Service) SetClusterAuthority(authority ClusterAuthority) { s.clusters = authority }

// EnsureSecretStore selects the store whose Kubernetes login serves the
// cluster the Environment runs on (ADR-042, issue #124). Nobody has to know
// which registration belongs to which cluster. It corrects an earlier wrong
// selection only while no workload runs, and otherwise changes nothing.
func (s *Service) EnsureSecretStore(ctx context.Context, app, env string) error {
	l, err := s.load(ctx, app, env)
	if err != nil {
		return err
	}
	_, err = s.ensureStore(ctx, l)
	return err
}

// EnsureForPreview is EnsureSecretStore for an Environment about to be planned.
// Without a selected store it acts only when a desired workload reads resource
// outputs, which may be secret, or on a promotion, whose workloads are not in
// this Environment's drafts; a missing store is then reported by the deploy that
// really needs one.
func (s *Service) EnsureForPreview(ctx context.Context, app, env string, promotion bool) error {
	l, err := s.load(ctx, app, env)
	if err != nil {
		return err
	}
	if l.env.Busy() {
		return nil
	}
	if l.env.SecretStoreKey == "" && !promotion {
		drafts, err := s.store.ListWorkloadDrafts(ctx, app, env)
		if err != nil {
			return err
		}
		needed := false
		for _, draft := range drafts {
			needed = needed || (draft.State == environment.DraftUpsert && mentions(draft.Workload, "${resources."))
		}
		if !needed {
			return nil
		}
	}
	_, err = s.ensureStore(ctx, l)
	if errors.Is(err, ErrNoStore) || errors.Is(err, persistence.ErrVersionConflict) || errors.Is(err, persistence.ErrEnvironmentBusy) {
		return nil
	}
	return err
}

func mentions(value any, text string) bool {
	switch v := value.(type) {
	case string:
		return strings.Contains(v, text)
	case map[string]any:
		for _, item := range v {
			if mentions(item, text) {
				return true
			}
		}
	case []any:
		for _, item := range v {
			if mentions(item, text) {
				return true
			}
		}
	}
	return false
}

func (s *Service) ensureStore(ctx context.Context, l loaded) (string, error) {
	current := l.env.SecretStoreKey
	if current != "" {
		instances, err := s.store.ListWorkloadInstances(ctx, l.env.ApplicationKey+"/"+l.env.Key)
		if err != nil {
			return current, err
		}
		for _, instance := range instances {
			if instance.Status != deployment.InstanceRemoved {
				return current, nil
			}
		}
	}
	chosen, err := s.storeForCluster(ctx, l)
	if err != nil || chosen == current {
		return current, err
	}
	result, err := s.SetSecretStore(ctx, SwitchCommand{
		OrganizationKey: l.org, ApplicationKey: l.env.ApplicationKey, EnvironmentKey: l.env.Key, StoreKey: chosen,
		ExpectedVersion: l.env.Version, ExpectedConfigVersion: l.scope.Version, MayChange: true,
	})
	if err != nil {
		return current, err
	}
	return result.Environment.SecretStoreKey, nil
}

// storeForCluster returns the READY store of the Environment's cluster. A store
// that names the cluster's CA wins; the selected one is kept among several. A
// store that names no CA serves Vault's own cluster and is used only when it is
// the single such store and nothing is selected.
func (s *Service) storeForCluster(ctx context.Context, l loaded) (string, error) {
	all, err := s.store.ListSecretStores(ctx, l.org)
	if err != nil {
		return "", err
	}
	stores := make([]secretstore.Store, 0, len(all))
	for _, store := range all {
		if store.OrganizationKey == l.org && store.Status == secretstore.StatusReady {
			stores = append(stores, store)
		}
	}
	current := l.env.SecretStoreKey
	if len(stores) == 1 && current == "" {
		return stores[0].Key, nil
	}
	sort.Slice(stores, func(i, j int) bool {
		if !stores[i].CreatedAt.Equal(stores[j].CreatedAt) {
			return stores[i].CreatedAt.Before(stores[j].CreatedAt)
		}
		return stores[i].Key < stores[j].Key
	})
	cluster := ""
	if s.clusters != nil {
		if cluster, err = s.clusters(ctx, l.env.ApplicationKey, l.env.Key); err != nil {
			return "", err
		}
	}
	reader, _ := s.registry.(configport.WorkloadClusterReader)
	matched, unnamed := "", []string{}
	if want := certificates(cluster); len(want) > 0 && reader != nil {
		for _, store := range stores {
			ca, err := reader.WorkloadClusterCA(ctx, l.org, store.Key)
			if err != nil {
				continue // an unreadable store never wins
			}
			have := certificates(ca)
			if len(have) == 0 {
				unnamed = append(unnamed, store.Key)
				continue
			}
			if shares(want, have) && (matched == "" || store.Key == current) {
				matched = store.Key
			}
		}
	}
	switch {
	case matched != "":
		return matched, nil
	case current != "":
		return current, nil
	case len(unnamed) == 1:
		return unnamed[0], nil
	}
	return "", ErrNoStore
}

func certificates(text string) map[[32]byte]bool {
	out := map[[32]byte]bool{}
	for rest := []byte(text); ; {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			return out
		}
		if block.Type == "CERTIFICATE" {
			out[sha256.Sum256(block.Bytes)] = true
		}
	}
}

func shares(a, b map[[32]byte]bool) bool {
	for sum := range a {
		if b[sum] {
			return true
		}
	}
	return false
}
