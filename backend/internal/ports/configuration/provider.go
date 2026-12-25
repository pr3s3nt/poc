// Package configuration defines the provider boundary for Application values.
package configuration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"orchestrator/internal/domain/secretstore"
)

// ErrStoreUnavailable means a referenced store is missing, foreign, not READY
// or lacks usable credentials. It never carries remote text or credentials.
var ErrStoreUnavailable = errors.New("configuration: the secret store is unavailable")

// ErrNoStore means no store is selected where one is required.
var ErrNoStore = errors.New("configuration: no secret store is selected")

// Provider stores values outside orchestrator state and returns opaque refs.
// ReadValue is an internal-only operation; delivery must never expose secrets.
// One Provider is bound to exactly one registered store.
type Provider interface {
	WriteValue(ctx context.Context, applicationKey, environmentKey, value string) (string, error)
	ReadValue(ctx context.Context, ref string) (string, error)
}

// StoreRef names a value together with the store that owns it.
type StoreRef struct {
	StoreKey string
	ValueRef string
}

// WorkloadServiceAccount is the Kubernetes ServiceAccount every secret
// delivery revision of one workload uses. It is deterministic so workload
// removal can find the delivery objects that belong to exactly this workload.
func WorkloadServiceAccount(applicationKey, environmentKey, workloadID string) string {
	sum := sha256.Sum256([]byte(applicationKey + "/" + environmentKey + "/" + workloadID))
	return "orch-" + hex.EncodeToString(sum[:10])
}

// WorkloadAccess is the immutable, least-privilege Vault identity for one
// workload/revision. It contains no value or token bytes.
type WorkloadAccess struct {
	Role           string
	Address        string
	ServiceAccount string
}

// WorkloadBundle is the immutable store source and Kubernetes destination for
// one applied workload revision. Keys map container/environment names to Secret
// data keys; no value bytes cross this port. The store identity, in-cluster
// address and Kubernetes auth mount are pinned here, never read from flags.
type WorkloadBundle struct {
	StoreKey, Address, Mount, AuthMount, Path, Role, ServiceAccount, SecretName string
	CAPEM                                                                       string
	Keys                                                                        map[string]map[string]string
	// Version is the pinned KV v2 version of a versioned workload path
	// (ADR-042); zero for a per-deployment bundle.
	Version int
}

// BundleRequest asks the delivery store to host one workload's bundle. Each
// ref is read through its own owning store, so historical and current refs mix.
type BundleRequest struct {
	OrganizationKey, ApplicationKey, EnvironmentKey, WorkloadID string
	Namespace, RevisionID, DeploymentID                         string
	DeliveryStoreKey                                            string
	Refs                                                        map[string]map[string]StoreRef
	// Values are private dependency outputs; never serialize them into Git/API.
	Values map[string]map[string]string `json:"-"`
	// CDOwned scopes ServiceAccounts away from historical direct auxiliaries.
	CDOwned bool
	// Versioned writes to the workload's fixed path as a KV v2 version and uses
	// the fixed per-workload identity (ADR-042) instead of a per-deployment bundle.
	Versioned bool
}

// AccessRequest is the agent-delivery variant: all refs live in one store.
type AccessRequest struct {
	CDOwned                                                     bool
	OrganizationKey, ApplicationKey, EnvironmentKey, WorkloadID string
	Namespace, RevisionID, StoreKey                             string
	Refs                                                        []string
}

// Registry resolves Organization-scoped stores. Runtime lookup never falls
// back to another store or a host credential.
type Registry interface {
	Provider(ctx context.Context, organizationKey, storeKey string) (Provider, error)
	PrepareBundle(ctx context.Context, req BundleRequest) (WorkloadBundle, error)
	PrepareAccess(ctx context.Context, req AccessRequest) (WorkloadAccess, error)
	// CheckWorkloadAuth verifies, before a secret-dependent deploy, that the
	// store still verifies and its Kubernetes auth mount accepts role writes.
	CheckWorkloadAuth(ctx context.Context, organizationKey, storeKey string) error
}

// WorkloadClusterReader is implemented by registries whose stores name the
// cluster their Kubernetes login serves.
type WorkloadClusterReader interface {
	// WorkloadClusterCA returns the PEM CA of that cluster's API server, or ""
	// when the store relies on the cluster Vault itself runs in.
	WorkloadClusterCA(ctx context.Context, organizationKey, storeKey string) (string, error)
}

// VerifyRequest is the private input of a registration verification.
type VerifyRequest struct {
	BackendAddress, Mount, AuthMount, CAPEM, Token string
}

// Verifier proves a store usable before it is persisted READY. Failures are
// typed categories with fixed text; token and remote bodies never appear.
type Verifier interface {
	Verify(ctx context.Context, req VerifyRequest) (map[string]any, error)
}

// Verification categories returned by a Verifier.
var (
	ErrUnreachable   = errors.New("the secret store could not be reached")
	ErrTokenRejected = errors.New("the secret store rejected the token")
	ErrNotKV2        = errors.New("the mount is not a Vault KV version 2 engine")
	ErrCapability    = errors.New("the token lacks a required capability")
	ErrProbe         = errors.New("the read/write probe failed")
	ErrProbeCleanup  = errors.New("the probe object could not be removed")
)

// Description projects a store into the nonsecret fields the resolver needs.
type Description = secretstore.Store
