package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence"
)

// ADR-044 / UC-19 repository on a real PostgreSQL: Organization scope,
// compare-and-set, one hub per Organization, one RUNNING operation per
// Connection, request digest idempotency, fencing and lease expiry.
func TestClusterSetupPersistence(t *testing.T) {
	db := freshDatabase(t)
	ctx := context.Background()
	st, err := Open(ctx, db.Console)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, org := range []string{"cs-org", "cs-other"} {
		if err := st.SaveOrganization(ctx, application.Organization{ID: ids.New(), Key: org, Name: org}); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"hub", "spoke"} {
		conn := application.Connection{ID: ids.New(), Key: key, Name: key, OrganizationKey: "cs-org", Kind: application.ConnectionKubernetes,
			AuthenticationType: application.AuthKubeconfig, Config: map[string]any{"kubeContext": key}, SecretRef: "opaque-" + key,
			Status: application.ConnectionReady, Verification: map[string]any{}, Version: 1}
		if err := st.CreateConnection(ctx, conn); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)

	reg := persistence.RegistrySettings{OrganizationKey: "cs-org", Host: "harbor.example:8443", Project: "platform", RobotUsername: "robot$p", RobotCredentialRef: "opaque-ref", Version: 1, UpdatedAt: now, UpdatedBy: "pe"}
	if err := st.SaveRegistrySettings(ctx, 0, reg); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRegistrySettings(ctx, 0, reg); !errors.Is(err, persistence.ErrVersionConflict) {
		t.Fatal("stale registry creation accepted", err)
	}
	if _, err := st.GetRegistrySettings(ctx, "cs-other"); !errors.Is(err, persistence.ErrNotFound) {
		t.Fatal("foreign Organization read registry settings")
	}
	reg.RobotUsername = ""
	reg.Version = 2
	if err := st.SaveRegistrySettings(ctx, 1, reg); err == nil {
		t.Fatal("robot reference without username accepted")
	}

	hub := persistence.ArgoHub{OrganizationKey: "cs-org", ConnectionKey: "hub", ConnectionVersion: 1, Status: "INSTALLING", Ownership: "INSTALLED", CatalogVersion: "c1", Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := st.SaveArgoHub(ctx, 0, hub); err != nil {
		t.Fatal(err)
	}
	second := hub
	second.ConnectionKey = "spoke"
	if err := st.SaveArgoHub(ctx, 0, second); !errors.Is(err, persistence.ErrVersionConflict) {
		t.Fatal("second hub accepted", err)
	}
	hub.Status, hub.Version = "READY", 2
	hub.Receipt = []persistence.ClusterObject{{APIVersion: "v1", Kind: "Namespace", Name: "argocd", UID: ids.New(), Cluster: "hub"}}
	if err := st.SaveArgoHub(ctx, 1, hub); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveArgoHub(ctx, 1, hub); !errors.Is(err, persistence.ErrVersionConflict) {
		t.Fatal("stale hub update accepted", err)
	}
	got, err := st.GetArgoHub(ctx, "cs-org")
	if err != nil || got.Status != "READY" || len(got.Receipt) != 1 || got.Receipt[0].Name != "argocd" {
		t.Fatal("hub did not round-trip", err)
	}

	spoke := persistence.ArgoSpoke{ID: ids.New(), OrganizationKey: "cs-org", ConnectionKey: "spoke", Address: "spoke.example:6443", Status: "CONNECTING", Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := st.SaveArgoSpoke(ctx, 0, spoke); err != nil {
		t.Fatal(err)
	}
	bad := spoke
	bad.ID, bad.ConnectionKey, bad.Address, bad.InCluster = ids.New(), "hub", "x:1", true
	if err := st.SaveArgoSpoke(ctx, 0, bad); err == nil {
		t.Fatal("in-cluster spoke with an address accepted")
	}
	spokes, err := st.ListArgoSpokes(ctx, "cs-org")
	if err != nil || len(spokes) != 1 || spokes[0].Address != "spoke.example:6443" {
		t.Fatal("spokes did not round-trip", err)
	}
	if err := st.DeleteArgoSpoke(ctx, "cs-org", "spoke", 1); err != nil {
		t.Fatal(err)
	}

	op := persistence.ClusterOperation{ID: ids.New(), OrganizationKey: "cs-org", ConnectionKey: "hub", Kind: "HUB_INSTALL", Subject: "hub", RequestDigest: "d1",
		Actor: "pe", Status: "RUNNING", Owner: "instance-a", Fence: 1, LeaseUntil: now.Add(time.Minute), CreatedAt: now, UpdatedAt: now,
		Steps: []persistence.ClusterOperationStep{{Key: "apply", Status: "PENDING"}}}
	if err := st.CreateClusterOperation(ctx, op); err != nil {
		t.Fatal(err)
	}
	busy := op
	busy.ID, busy.RequestDigest = ids.New(), "d2"
	if err := st.CreateClusterOperation(ctx, busy); !errors.Is(err, persistence.ErrClusterBusy) {
		t.Fatal("second running operation accepted", err)
	}
	dup := op
	dup.ID, dup.Status = ids.New(), "SUCCEEDED"
	if err := st.CreateClusterOperation(ctx, dup); !errors.Is(err, persistence.ErrDuplicate) {
		t.Fatal("duplicate request digest accepted", err)
	}
	if found, err := st.GetClusterOperationByDigest(ctx, "cs-org", "d1"); err != nil || found.ID != op.ID {
		t.Fatal("operation not found by digest", err)
	}
	if _, err := st.GetClusterOperation(ctx, "cs-other", op.ID); !errors.Is(err, persistence.ErrNotFound) {
		t.Fatal("foreign Organization read operation")
	}
	stale := op
	stale.Owner = "instance-b"
	if err := st.UpdateClusterOperation(ctx, stale); !errors.Is(err, persistence.ErrOperationLost) {
		t.Fatal("foreign owner updated the operation", err)
	}
	op.Steps[0].Status = "SUCCEEDED"
	op.LeaseUntil = now.Add(-time.Second)
	if err := st.UpdateClusterOperation(ctx, op); err != nil {
		t.Fatal(err)
	}
	expired, err := st.ExpireClusterOperations(ctx, now)
	if err != nil || len(expired) != 1 || expired[0].ID != op.ID || expired[0].Status != "OUTCOME_UNKNOWN" || expired[0].Steps[0].Status != "SUCCEEDED" {
		t.Fatal("lease expiry not recorded", err, expired)
	}
	if err := st.UpdateClusterOperation(ctx, op); !errors.Is(err, persistence.ErrOperationLost) {
		t.Fatal("expired operation was still writable", err)
	}
	if err := st.CreateClusterOperation(ctx, busy); err != nil {
		t.Fatal("expired operation still blocks the Connection", err)
	}
	if err := st.DeleteArgoHub(ctx, "cs-org", 2); err != nil {
		t.Fatal(err)
	}
}
