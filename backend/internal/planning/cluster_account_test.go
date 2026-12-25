package planning

import (
	"testing"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/resource"
)

func TestClusterAccountFollowsTheDefinitionsOfEachEnvironment(t *testing.T) {
	class := func(c, env string) []resource.Criterion { return []resource.Criterion{{Class: c, EnvironmentID: env}} }
	values := func(v map[string]any) map[string]any { return map[string]any{"values": v} }
	cluster := func(key, account, env string) resource.Definition {
		return resource.Definition{Key: key, Name: key, Version: 1, ResourceTypeKey: TypeCluster, DriverType: resource.DriverExistingCluster, DriverAccount: account, Criteria: class("default", env), DriverInputs: values(map[string]any{"variables": map[string]any{}})}
	}
	account := func(key string, status application.ConnectionStatus) application.Connection {
		return application.Connection{Key: key, OrganizationKey: "acme", Kind: application.ConnectionKubernetes, Status: status, Version: 1}
	}
	catalog := Catalog{
		Types: map[string]resource.Type{TypeCluster: {Key: TypeCluster}, TypeNamespace: {Key: TypeNamespace}, "workload": {Key: "workload"}},
		Definitions: []resource.Definition{
			{Key: "workload", Name: "workload", Version: 1, ResourceTypeKey: "workload", DriverType: resource.DriverTemplate, Criteria: class("default", ""), DriverInputs: values(map[string]any{"variables": map[string]any{
				"template_source": "bundle", "namespace": "${resources['k8s-namespace.default#environments.@app.@env'].outputs.name}"}})},
			{Key: "namespace", Name: "namespace", Version: 1, ResourceTypeKey: TypeNamespace, DriverType: resource.DriverTerraform, Criteria: class("default", ""), DriverInputs: values(map[string]any{
				"variables": map[string]any{}, "provider_bindings": map[string]any{"kubernetes": map[string]any{"target": "resource", "resource_ref": "k8s-cluster.default#environments.@app.@env"}}})},
			cluster("staging-cluster", "stg", "staging"), cluster("production-cluster", "prd", "production"),
		},
		Accounts: map[string]application.Connection{"stg": account("stg", application.ConnectionReady), "prd": account("prd", application.ConnectionReady)},
	}
	s := NewService()
	app := application.Application{Key: "shop", OrganizationKey: "acme"}
	at := func(env string) string {
		return s.ClusterAccount("acme", app, environment.Environment{ApplicationKey: "shop", Key: env, Type: env}, catalog)
	}
	if at("staging") != "stg" || at("production") != "prd" {
		t.Fatalf("got %q and %q", at("staging"), at("production"))
	}
	catalog.Accounts["prd"] = account("prd", "REJECTED")
	if at("production") != "" {
		t.Fatal("an account that is not READY decides nothing")
	}
	catalog.Definitions = catalog.Definitions[1:]
	if at("staging") != "" {
		t.Fatal("without a workload Definition the cluster is undecided")
	}
}
