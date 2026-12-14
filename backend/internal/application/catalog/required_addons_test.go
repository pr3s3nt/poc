package catalog

import (
	"testing"

	"orchestrator/internal/domain/resource"
)

func TestRequiredAddonsOnlyOnExistingCluster(t *testing.T) {
	values := func(addons any) map[string]any {
		return map[string]any{"values": map[string]any{"variables": map[string]any{}, "requiredAddons": addons}}
	}
	cluster := resource.Definition{DriverType: resource.DriverExistingCluster, DriverInputs: values([]any{"gateway-api", "traefik"})}
	if _, err := validateDriverInputShape(cluster); err != nil {
		t.Fatal(err)
	}
	cluster.DriverInputs = values([]any{"Traefik"})
	if _, err := validateDriverInputShape(cluster); err == nil {
		t.Fatal("invalid add-on key accepted")
	}
	workload := resource.Definition{DriverType: resource.DriverTemplate, DriverInputs: values([]any{"traefik"})}
	if _, err := validateDriverInputShape(workload); err == nil {
		t.Fatal("requiredAddons belongs to the cluster Definition")
	}
}
