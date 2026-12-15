package pending

import (
	"context"
	"errors"
	"slices"
	"testing"

	"orchestrator/internal/domain/resource"
	"orchestrator/internal/planning"
	"orchestrator/internal/ports/persistence"
)

type addonStore struct {
	persistence.Store
	persistence.ClusterSetupRepository
	addons []persistence.ClusterAddon
}

func (s addonStore) ListClusterAddons(_ context.Context, _, conn string) ([]persistence.ClusterAddon, error) {
	var out []persistence.ClusterAddon
	for _, a := range s.addons {
		if a.ConnectionKey == conn {
			out = append(out, a)
		}
	}
	return out, nil
}

func TestPreviewBlocksMissingRequiredAddons(t *testing.T) {
	defs := []resource.Definition{{Key: "spoke", DriverType: resource.DriverExistingCluster, DriverInputs: map[string]any{"values": map[string]any{"variables": map[string]any{}, "requiredAddons": []any{"gateway-api", "traefik"}}}}}
	placement := planning.Placement{Source: planning.PlacementWorkloadReference, Provider: planning.ClusterExisting, Account: "prd", ClusterDefinition: "spoke"}
	st := addonStore{addons: []persistence.ClusterAddon{
		{ConnectionKey: "prd", AddonKey: "gateway-api", Status: "READY"},
		{ConnectionKey: "prd", AddonKey: "traefik", Status: "FAILED"},
		{ConnectionKey: "stg", AddonKey: "traefik", Status: "READY"},
	}}
	err := checkRequiredAddons(context.Background(), st, "acme", placement, defs)
	var blocked *AddonsRequired
	if !errors.As(err, &blocked) || blocked.Cluster != "prd" || !slices.Equal(blocked.Missing, []string{"traefik"}) {
		t.Fatalf("a FAILED add-on is not READY: %v", err)
	}
	st.addons[1].Status = "READY"
	if err := checkRequiredAddons(context.Background(), st, "acme", placement, defs); err != nil {
		t.Fatal(err)
	}
	placement.ClusterDefinition = "other"
	if err := checkRequiredAddons(context.Background(), addonStore{}, "acme", placement, defs); err != nil {
		t.Fatalf("a Definition without requiredAddons never blocks: %v", err)
	}
}

func TestRequiredAddonsSyntax(t *testing.T) {
	for _, bad := range []any{"traefik", []any{"Traefik"}, []any{"a", "a"}, []any{1}} {
		if _, err := resource.RequiredAddons(bad); err == nil {
			t.Fatalf("%v must be refused", bad)
		}
	}
	if got, err := resource.RequiredAddons([]any{"cloudnative-pg"}); err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

type argoStore struct {
	addonStore
	hub    persistence.ArgoHub
	spokes []persistence.ArgoSpoke
}

func (s argoStore) GetArgoHub(context.Context, string) (persistence.ArgoHub, error) {
	return s.hub, nil
}
func (s argoStore) ListArgoSpokes(context.Context, string) ([]persistence.ArgoSpoke, error) {
	return s.spokes, nil
}

func TestPreviewBlocksArgoTargetThatIsNotReady(t *testing.T) {
	placement := planning.Placement{Source: planning.PlacementWorkloadReference, Provider: planning.ClusterExisting, Account: "prd"}
	st := argoStore{hub: persistence.ArgoHub{ConnectionKey: "stg", Status: "INSTALLING"}, spokes: []persistence.ArgoSpoke{{ConnectionKey: "prd", Status: "READY"}}}
	var blocked *ArgoTargetUnavailable
	if err := checkArgoTarget(context.Background(), st, "acme", placement); !errors.As(err, &blocked) || blocked.Reason != "HUB_NOT_READY" {
		t.Fatalf("hub: %v", err)
	}
	st.hub.Status = "READY"
	st.spokes[0].Status = "FAILED"
	if err := checkArgoTarget(context.Background(), st, "acme", placement); !errors.As(err, &blocked) || blocked.Reason != "SPOKE_NOT_READY" || blocked.Cluster != "prd" {
		t.Fatalf("spoke: %v", err)
	}
	st.spokes[0].Status = "READY"
	if err := checkArgoTarget(context.Background(), st, "acme", placement); err != nil {
		t.Fatal(err)
	}
}
