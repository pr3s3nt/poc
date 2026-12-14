package kubernetes

import (
	"testing"

	domain "orchestrator/internal/domain/delivery"
)

func TestDeploymentWithOldPodsIsNotHealthy(t *testing.T) {
	o := map[string]any{"metadata": map[string]any{"generation": float64(3)}, "spec": map[string]any{"replicas": float64(1)},
		// maxSurge=1: the new Pod exists but the old one still serves traffic.
		"status": map[string]any{"observedGeneration": float64(3), "replicas": float64(2), "updatedReplicas": float64(1), "readyReplicas": float64(1), "availableReplicas": float64(1)}}
	if h := ObjectHealth("Deployment", o); h != domain.Progressing {
		t.Fatalf("surge rollout: %s", h)
	}
	o["status"].(map[string]any)["replicas"] = float64(1)
	if h := ObjectHealth("Deployment", o); h != domain.Healthy {
		t.Fatalf("finished rollout: %s", h)
	}
}
