package persistence

import (
	"context"
	"errors"
	"time"
)

// ADR-044 / UC-19 cluster setup records. They hold public metadata, receipts
// of objects the platform created and opaque credential references only.

// ErrClusterBusy is returned when another cluster operation is RUNNING on the
// same Connection.
var ErrClusterBusy = errors.New("persistence: cluster has an active operation")

// RegistrySettings is the Organization's internal registry (Harbor).
type RegistrySettings struct {
	OrganizationKey    string
	Host               string
	Project            string
	CAPEM              string
	RobotUsername      string
	RobotCredentialRef string
	Version            int64
	UpdatedAt          time.Time
	UpdatedBy          string
}

// ClusterObject identifies one Kubernetes object recorded in a receipt.
type ClusterObject struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
	UID        string `json:"uid"`
	// Cluster is "hub" or "spoke" for spoke receipts; empty otherwise.
	Cluster string `json:"cluster,omitempty"`
}

// ArgoHub is the Organization's single Argo CD hub.
type ArgoHub struct {
	OrganizationKey   string
	ConnectionKey     string
	ConnectionVersion int64
	Status            string
	Ownership         string
	CatalogVersion    string
	InstalledVersion  string
	Receipt           []ClusterObject
	ReasonCode        string
	Version           int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ArgoSpoke is one cluster registered in the hub's Argo CD.
type ArgoSpoke struct {
	ID              string
	OrganizationKey string
	ConnectionKey   string
	InCluster       bool
	Address         string
	ClusterUID      string
	Status          string
	Receipt         []ClusterObject
	ReasonCode      string
	CheckedAt       *time.Time
	Version         int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// ClusterAddon is a platform-managed or adopted add-on on one cluster.
type ClusterAddon struct {
	ID               string
	OrganizationKey  string
	ConnectionKey    string
	AddonKey         string
	CatalogVersion   string
	InstalledVersion string
	Ownership        string
	Status           string
	ApplicationUID   string
	Receipt          []ClusterObject
	ReasonCode       string
	Version          int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ClusterOperationStep is one safe, public progress step.
type ClusterOperationStep struct {
	Key        string     `json:"key"`
	Status     string     `json:"status"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	ReasonCode string     `json:"reasonCode,omitempty"`
}

// ClusterOperation is one fenced hub, spoke or add-on change.
type ClusterOperation struct {
	ID              string
	OrganizationKey string
	ConnectionKey   string
	Kind            string
	Subject         string
	RequestDigest   string
	Actor           string
	Status          string
	Owner           string
	Fence           int64
	LeaseUntil      time.Time
	Steps           []ClusterOperationStep
	Checkpoint      map[string]string
	ReasonCode      string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	FinishedAt      *time.Time
}

// ClusterSetupRepository persists UC-19 records. Save methods are
// compare-and-set on Version: expected 0 inserts a new record.
type ClusterSetupRepository interface {
	GetRegistrySettings(ctx context.Context, org string) (RegistrySettings, error)
	SaveRegistrySettings(ctx context.Context, expected int64, v RegistrySettings) error

	GetArgoHub(ctx context.Context, org string) (ArgoHub, error)
	SaveArgoHub(ctx context.Context, expected int64, v ArgoHub) error
	DeleteArgoHub(ctx context.Context, org string, expected int64) error

	ListArgoSpokes(ctx context.Context, org string) ([]ArgoSpoke, error)
	SaveArgoSpoke(ctx context.Context, expected int64, v ArgoSpoke) error
	DeleteArgoSpoke(ctx context.Context, org, connectionKey string, expected int64) error

	ListClusterAddons(ctx context.Context, org, connectionKey string) ([]ClusterAddon, error)
	SaveClusterAddon(ctx context.Context, expected int64, v ClusterAddon) error
	DeleteClusterAddon(ctx context.Context, org, connectionKey, addonKey string, expected int64) error

	// CreateClusterOperation returns ErrClusterBusy when the Connection has a
	// RUNNING operation and ErrDuplicate when the request digest was used.
	CreateClusterOperation(ctx context.Context, op ClusterOperation) error
	GetClusterOperation(ctx context.Context, org, id string) (ClusterOperation, error)
	GetClusterOperationByDigest(ctx context.Context, org, digest string) (ClusterOperation, error)
	// UpdateClusterOperation writes a RUNNING operation held by op.Owner and
	// op.Fence; ErrOperationLost otherwise.
	UpdateClusterOperation(ctx context.Context, op ClusterOperation) error
	// ExpireClusterOperations marks RUNNING operations whose lease ended
	// before now OUTCOME_UNKNOWN and returns them.
	ExpireClusterOperations(ctx context.Context, now time.Time) ([]ClusterOperation, error)
}
