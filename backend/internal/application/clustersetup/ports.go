package clustersetup

import (
	"context"
	"errors"
	"time"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/ports/persistence"
)

// Target names one Kubernetes Connection of an Organization. Adapters reach
// it only through the Connection's own credential.
type Target struct {
	Organization string
	Connection   string
}

// CertificateNames are the subject alternative names of an API server's
// serving certificate.
type CertificateNames struct {
	DNSNames []string
	IPs      []string
}

// Cluster is the Kubernetes access UC-19 needs.
type Cluster interface {
	// Apply applies objects server side with the platform field manager and
	// returns their identities. Manifests are never logged.
	Apply(ctx context.Context, t Target, objects []map[string]any, force bool) ([]persistence.ClusterObject, error)
	Get(ctx context.Context, t Target, apiVersion, kind, namespace, name string) (map[string]any, bool, error)
	List(ctx context.Context, t Target, apiVersion, kind, namespace string) ([]map[string]any, error)
	// Delete deletes one object with a UID precondition; a missing object is success.
	Delete(ctx context.Context, t Target, obj persistence.ClusterObject) error
	// WaitRollout waits for a Deployment or StatefulSet to be available.
	WaitRollout(ctx context.Context, t Target, key ObjectKey, timeout time.Duration) error
	// Logs returns the logs of the first Pod of a Job.
	Logs(ctx context.Context, t Target, namespace, job string) (string, error)
	ServingCertificate(ctx context.Context, t Target) (CertificateNames, error)
}

// RegistryAccess is what a registry check needs; the password never leaves
// the adapter.
type RegistryAccess struct {
	Host     string
	Project  string
	CAPEM    string
	Username string
	Password string
}

// RegistryReader checks mirrored artifacts in the internal registry.
type RegistryReader interface {
	Has(ctx context.Context, access RegistryAccess, a Artifact) (bool, error)
}

// Connections reads Organization-scoped Connections.
type Connections interface {
	GetConnection(ctx context.Context, organizationKey, key string) (application.Connection, error)
}

// Credentials stores the registry robot password.
type Credentials interface {
	Put(ctx context.Context, organizationKey, connectionKey string, value []byte) (string, error)
	Get(ctx context.Context, organizationKey, connectionKey, reference string) ([]byte, error)
	Delete(ctx context.Context, organizationKey, connectionKey, reference string) error
}

// RegistryCredentialScope is the credential scope of the registry robot account.
const RegistryCredentialScope = "platform-registry"

// Service errors. HTTP maps them to fixed public codes.
var (
	ErrInvalid      = errors.New("clustersetup: invalid request")
	ErrNotFound     = errors.New("clustersetup: not found")
	ErrStalePreview = errors.New("clustersetup: preview is stale")
	ErrBlocked      = errors.New("clustersetup: request is blocked")
	ErrBusy         = errors.New("clustersetup: cluster has an active operation")
	ErrConflict     = errors.New("clustersetup: version conflict")
	ErrUnavailable  = errors.New("clustersetup: cluster setup is unavailable")
)
