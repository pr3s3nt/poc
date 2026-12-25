package vault

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"orchestrator/internal/domain/secretstore"
	configport "orchestrator/internal/ports/configuration"
	"orchestrator/internal/ports/credentials"
	"orchestrator/internal/ports/persistence"
)

// Registry resolves Organization-scoped Vault KV v2 stores from persisted
// metadata plus the platform credential store (ADR-012).
type Registry struct {
	stores persistence.SecretStoreRepository
	creds  credentials.Store

	mu    sync.Mutex
	cache map[string]*Provider
}

// NewRegistry wires the store repository and the platform credential store. A
// nil credential store makes every store unavailable (fail closed): there is no
// flag or global token fallback.
func NewRegistry(stores persistence.SecretStoreRepository, creds credentials.Store) *Registry {
	return &Registry{stores: stores, creds: creds, cache: map[string]*Provider{}}
}

func (r *Registry) token(ctx context.Context, store secretstore.Store) (string, error) {
	if r.creds == nil || store.CredentialRef == "" {
		return "", configport.ErrStoreUnavailable
	}
	raw, err := r.creds.Get(ctx, store.OrganizationKey, store.CredentialScope(), store.CredentialRef)
	if err != nil {
		return "", configport.ErrStoreUnavailable
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", configport.ErrStoreUnavailable
	}
	return token, nil
}

// Describe returns the persisted store when it is READY in the Organization.
func (r *Registry) describe(ctx context.Context, org, key string) (secretstore.Store, error) {
	store, err := r.stores.GetSecretStore(ctx, org, key)
	if err != nil || store.OrganizationKey != org || store.Status != secretstore.StatusReady || store.Provider != secretstore.ProviderVaultKV2 {
		return secretstore.Store{}, configport.ErrStoreUnavailable
	}
	return store, nil
}

func (r *Registry) provider(ctx context.Context, org, key string) (*Provider, secretstore.Store, error) {
	store, err := r.describe(ctx, org, key)
	if err != nil {
		return nil, store, err
	}
	cacheKey := store.ID + "|" + store.CredentialRef
	r.mu.Lock()
	cached := r.cache[cacheKey]
	r.mu.Unlock()
	if cached != nil {
		return cached, store, nil
	}
	token, err := r.token(ctx, store)
	if err != nil {
		return nil, store, err
	}
	p, err := NewWithCA(store.BackendAddress, token, store.Mount, store.TLSCAPEM)
	if err != nil {
		return nil, store, configport.ErrStoreUnavailable
	}
	if err := p.SetAgentAddress(store.WorkloadAddress); err != nil {
		return nil, store, configport.ErrStoreUnavailable
	}
	if err := p.SetAuthMount(store.AuthMount); err != nil {
		return nil, store, configport.ErrStoreUnavailable
	}
	r.mu.Lock()
	r.cache[cacheKey] = p
	r.mu.Unlock()
	return p, store, nil
}

// Provider returns the scoped provider of one store.
func (r *Registry) Provider(ctx context.Context, org, key string) (configport.Provider, error) {
	p, _, err := r.provider(ctx, org, key)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// PrepareBundle reads every ref through its owning store and writes the
// immutable bundle, policy and role in the delivery store.
func (r *Registry) PrepareBundle(ctx context.Context, req configport.BundleRequest) (configport.WorkloadBundle, error) {
	delivery, store, err := r.provider(ctx, req.OrganizationKey, req.DeliveryStoreKey)
	if err != nil {
		return configport.WorkloadBundle{}, err
	}
	values := map[string]map[string]string{}
	for container, entries := range req.Values {
		values[container] = map[string]string{}
		for name, value := range entries {
			values[container][name] = value
		}
	}
	for container, entries := range req.Refs {
		if values[container] == nil {
			values[container] = map[string]string{}
		}
		for name, ref := range entries {
			owner := delivery
			if ref.StoreKey != req.DeliveryStoreKey {
				if ref.StoreKey == "" {
					return configport.WorkloadBundle{}, fmt.Errorf("%w: a configuration value has no store identity", configport.ErrStoreUnavailable)
				}
				owner, _, err = r.provider(ctx, req.OrganizationKey, ref.StoreKey)
				if err != nil {
					return configport.WorkloadBundle{}, err
				}
			}
			if !owner.OwnsRef(ref.ValueRef, req.ApplicationKey, req.EnvironmentKey) {
				return configport.WorkloadBundle{}, fmt.Errorf("vault: value reference is outside workload scope")
			}
			value, err := owner.ReadValue(ctx, ref.ValueRef)
			if err != nil {
				return configport.WorkloadBundle{}, err
			}
			values[container][name] = value
		}
	}
	var bundle configport.WorkloadBundle
	if req.Versioned {
		bundle, err = delivery.writeVersionedBundle(ctx, req.ApplicationKey, req.EnvironmentKey, req.WorkloadID, req.Namespace, values)
	} else {
		bundle, err = delivery.writeBundle(ctx, req.ApplicationKey, req.EnvironmentKey, req.WorkloadID, req.Namespace, req.RevisionID, req.DeploymentID, values, req.CDOwned)
	}
	if err != nil {
		return configport.WorkloadBundle{}, err
	}
	bundle.StoreKey = store.Key
	return bundle, nil
}

// PrepareAccess is the agent-delivery variant for refs of one store.
func (r *Registry) PrepareAccess(ctx context.Context, req configport.AccessRequest) (configport.WorkloadAccess, error) {
	p, _, err := r.provider(ctx, req.OrganizationKey, req.StoreKey)
	if err != nil {
		return configport.WorkloadAccess{}, err
	}
	serviceAccount := configport.WorkloadServiceAccount(req.ApplicationKey, req.EnvironmentKey, req.WorkloadID)
	if req.CDOwned {
		serviceAccount = configport.WorkloadServiceAccount(req.ApplicationKey, req.EnvironmentKey, req.WorkloadID+"/"+req.RevisionID)
	}
	return p.prepareWorkloadAccess(ctx, req.ApplicationKey, req.EnvironmentKey, req.WorkloadID, req.Namespace, req.RevisionID, req.Refs, serviceAccount)
}

// CheckWorkloadAuth verifies the store and its Kubernetes auth mount.
func (r *Registry) CheckWorkloadAuth(ctx context.Context, org, key string) error {
	p, _, err := r.provider(ctx, org, key)
	if err != nil {
		return err
	}
	return p.CheckWorkloadAuth(ctx, "check")
}

var (
	_ configport.Registry              = (*Registry)(nil)
	_ configport.WorkloadClusterReader = (*Registry)(nil)
)

// WorkloadClusterCA implements configport.WorkloadClusterReader.
func (r *Registry) WorkloadClusterCA(ctx context.Context, org, key string) (string, error) {
	p, _, err := r.provider(ctx, org, key)
	if err != nil {
		return "", err
	}
	return p.workloadClusterCA(ctx)
}

// PurgeValues deletes, by exact reference, the value objects of one
// Application Environment in one store (UC-18 MS-08): the given Secret value
// refs and the delivery bundle of each listed Deployment. A ref outside the
// Environment's own value path is refused; an already absent object counts
// as deleted. Nothing is listed or deleted by prefix.
func (r *Registry) PurgeValues(ctx context.Context, org, storeKey, app, env string, refs, deploymentIDs []string) (int, error) {
	p, _, err := r.provider(ctx, org, storeKey)
	if err != nil {
		return 0, err
	}
	targets := make([]string, 0, len(refs)+len(deploymentIDs))
	for _, ref := range refs {
		if !p.OwnsRef(ref, app, env) {
			return 0, fmt.Errorf("vault: value reference is outside the Application Environment")
		}
		targets = append(targets, ref)
	}
	for _, id := range deploymentIDs {
		ref := "kv2://" + p.mount + "/" + pathPrefix + app + "/envs/" + env + "/values/" + id
		if !p.OwnsRef(ref, app, env) {
			continue
		}
		targets = append(targets, ref)
	}
	for _, ref := range targets {
		if err := p.deleteAndVerifyValue(ctx, ref); err != nil {
			return 0, err
		}
	}
	return len(refs), nil
}

// PurgeWorkloads deletes the fixed value path, policy and role of each listed
// workload of one Application Environment (ADR-042, UC-18 MS-08).
func (r *Registry) PurgeWorkloads(ctx context.Context, org, storeKey, app, env string, workloads []string) (int, error) {
	p, _, err := r.provider(ctx, org, storeKey)
	if err != nil {
		return 0, err
	}
	for _, workload := range workloads {
		if err := p.DeleteWorkload(ctx, app, env, workload); err != nil {
			return 0, err
		}
	}
	return len(workloads), nil
}
