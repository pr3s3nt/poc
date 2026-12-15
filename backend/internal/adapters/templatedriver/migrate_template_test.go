package templatedriver

import (
	"context"
	"testing"

	"orchestrator/internal/domain/environment"
	"orchestrator/internal/renderengine"
)

// The standard backend-migrate template adds an init container "migrate" to
// the Deployment running the first app container with migrateArgs (ADR-045
// §5); no template renders a Job.
func TestStandardMigrateTemplateRendersMigrationInitContainer(t *testing.T) {
	files := readBundle(t, standardDir)
	bundle, err := renderengine.Validate(files)
	if err != nil {
		t.Fatal(err)
	}
	renderer, selections := gitRenderer(t, map[string]map[string][]byte{"standard": files})
	deployment := func(id string) map[string]any {
		t.Helper()
		req := gitRequest(selections["standard"])
		main := req.Module.Spec.Containers["main"]
		main.Resources = nil
		req.Module.Spec.Containers["main"] = main
		one := 1
		req.Module.Spec.Replicas = &one
		for _, template := range bundle.Contract.Manifest.WorkloadTemplates {
			if template.ID == id {
				req.Module.Spec.Execution = &environment.WorkloadExecution{Version: 1, Kind: template.Kind, Template: environment.TemplatePin{ID: template.ID, Version: template.Version, SHA256: template.SHA256()}}
			}
		}
		if req.Module.Spec.Execution == nil {
			t.Fatalf("template %s missing", id)
		}
		manifests, err := renderer.Render(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		for _, m := range manifests {
			if m.Kind == "Job" {
				t.Fatalf("template %s rendered a Job", id)
			}
			if m.Kind == "Deployment" {
				out = m.Object
			}
		}
		if out == nil {
			t.Fatalf("template %s rendered no Deployment", id)
		}
		return out
	}
	pod := object(object(object(deployment("backend")["spec"])["template"])["spec"])
	if len(list(pod["initContainers"])) != 0 {
		t.Fatalf("backend template has init containers: %v", pod["initContainers"])
	}
	pod = object(object(object(deployment("backend-migrate")["spec"])["template"])["spec"])
	init := list(pod["initContainers"])
	if len(init) != 1 {
		t.Fatalf("migrate init containers = %v", init)
	}
	c := object(init[0])
	app := object(list(pod["containers"])[0])
	args := list(c["args"])
	if c["name"] != "migrate" || c["image"] != app["image"] || len(args) != 1 || args[0] != "migrate" || c["readinessProbe"] != nil || c["ports"] != nil || c["restartPolicy"] != nil {
		t.Fatalf("migrate init container = %v", c)
	}
	if c["securityContext"] == nil {
		t.Fatalf("migrate init container has no security context: %v", c)
	}
}
