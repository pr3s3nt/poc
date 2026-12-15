package pending

import (
	"errors"
	"testing"

	"orchestrator/internal/planning"
)

func TestArgoClusterMustBeMappedForWorkloadPlacements(t *testing.T) {
	binding := map[string]string{"cluster.prd-account": "poc112"}
	placement := planning.Placement{Source: planning.PlacementWorkloadReference, Provider: planning.ClusterExisting, Account: "prd-account"}
	if err := checkArgoCluster(binding, placement); err != nil {
		t.Fatal(err)
	}
	placement.Account = "other-account"
	var unmapped *ArgoClusterUnmapped
	if err := checkArgoCluster(binding, placement); !errors.As(err, &unmapped) || unmapped.Cluster != "other-account" {
		t.Fatalf("unmapped account: %v", err)
	}
	placement.Source = ""
	if err := checkArgoCluster(binding, placement); err != nil {
		t.Fatalf("non-workload placement: %v", err)
	}
}
