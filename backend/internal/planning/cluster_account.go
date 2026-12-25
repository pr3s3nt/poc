package planning

import (
	"orchestrator/internal/domain/application"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/resource"
)

// ClusterAccount returns the Internal account key of the cluster a default
// workload of the Environment runs on, following the same references as a plan:
// workload Definition, namespace, Kubernetes provider, cluster. It needs no
// workload. An empty key means the cluster is not decided by an existing-cluster
// Definition with a READY account; it never guesses.
func (s *Service) ClusterAccount(organizationKey string, app application.Application, env environment.Environment, catalog Catalog) string {
	ctx := Context{OrganizationKey: organizationKey, App: app, Env: env}
	matcher, err := newDefinitionMatcher(ctx, catalog)
	if err != nil {
		return ""
	}
	follow := func(matcher *definitionMatcher, d resource.Descriptor) (resource.Definition, *Node, bool) {
		node := &Node{Descriptor: d.String(), Kind: NodeResource, ResourceType: d.Type, Class: d.Class}
		match, err := matcher.match(node)
		if err != nil {
			return resource.Definition{}, nil, false
		}
		def, ok := matcher.definition(match.DefinitionKey)
		return def, node, ok
	}
	reference := func(raw any, node *Node) (resource.Descriptor, bool) {
		text, _ := raw.(string)
		if whole, _, ok := resource.WorkloadReference(text); ok {
			text = whole
		}
		d, err := ParseDescriptorText(text, node, ctx)
		return d, err == nil
	}
	workload, node, ok := follow(renderMatcher(ctx, matcher), resource.Descriptor{Type: "workload", Class: ClassDefault, ID: "modules." + app.Key})
	if !ok {
		return ""
	}
	cluster, ok := reference(workload.Variables()[resource.VariableCluster], node)
	if !ok {
		target, found := reference(workload.Variables()[resource.VariableNamespace], node)
		if !found {
			return ""
		}
		namespace, namespaceNode, found := follow(matcher, target)
		if !found {
			return ""
		}
		bindings, _ := namespace.DriverValues()["provider_bindings"].(map[string]any)
		kubernetes, _ := bindings["kubernetes"].(map[string]any)
		if cluster, ok = reference(kubernetes["resource_ref"], namespaceNode); !ok {
			return ""
		}
	}
	if cluster.Type != TypeCluster {
		return ""
	}
	def, _, ok := follow(matcher, cluster)
	if !ok || def.DriverType != resource.DriverExistingCluster {
		return ""
	}
	return def.DriverAccount
}
