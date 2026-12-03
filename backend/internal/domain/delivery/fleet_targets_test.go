package delivery

import "testing"

func TestFleetTargetScopedToBinding(t *testing.T) {
	b := BindingVersion{ProviderKind: "fleet", Config: map[string]string{
		"targetCluster": "local", "repositoryOwner": "team",
		"fleetTargets": `{"prd":{"targetCluster":"prd","targetAccountKey":"prod-account","targetClusterUID":"registration-id","targetKubeSystemUID":"cluster-id"}}`,
	}}
	selected, err := b.WithFleetTarget("prd")
	if err != nil || selected.Config["targetAccountKey"] != "prod-account" || selected.Config["repositoryOwner"] != "team" || b.Config["targetCluster"] != "local" {
		t.Fatalf("select immutable registration: %v", err)
	}
	if _, err := b.WithFleetTarget("absent"); err == nil {
		t.Fatal("unknown registration admitted")
	}
}
