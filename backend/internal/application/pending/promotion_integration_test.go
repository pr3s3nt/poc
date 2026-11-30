package pending_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	deliveryapp "orchestrator/internal/application/delivery"
	"orchestrator/internal/application/envops"
	"orchestrator/internal/application/pending"
	"orchestrator/internal/application/workloadconfig"
	"orchestrator/internal/bootstrap"
	"orchestrator/internal/bootstrap/bootstraptest"
	"orchestrator/internal/domain/configuration"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/planning"
	"orchestrator/internal/platform/canon"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/seed/seedtest"
)

func TestPromotionKeepsSelectedReleaseAfterNewStagingDeploy(t *testing.T) {
	ctx := context.Background()
	opts := seedtest.Defaults()
	opts.EnvironmentKey = "staging"
	app, err := bootstraptest.Build(ctx, bootstrap.Options{Seed: opts, Adapters: bootstrap.AdapterFake})
	if err != nil {
		t.Fatal(err)
	}
	workloads := workloadconfig.NewService(app.Store)
	svc := pending.NewSimulationService(app.Store, planning.NewService(bootstrap.FakeTemplateSources()), workloads, planning.RegistryInspector{Metadata: app.Modules})
	svc.SetDeployer(app.Deployments)
	t.Cleanup(app.Close)
	production := opts
	production.EnvironmentKey = "production"
	application, err := app.Store.GetApplication(ctx, opts.ApplicationKey)
	if err != nil {
		t.Fatal(err)
	}
	initial := environment.DeploymentSet{ID: ids.New(), EnvironmentID: ids.New(), EnvironmentKey: opts.ApplicationKey + "/production", Document: environment.NewDocument(), DocumentHash: "empty"}
	if err := app.Store.SaveDeploymentSet(ctx, initial); err != nil {
		t.Fatal(err)
	}
	if err := app.Store.SaveEnvironment(ctx, environment.Environment{
		ID: initial.EnvironmentID, Key: "production", Name: "Production", Type: "production",
		ApplicationID: application.ID, ApplicationKey: application.Key,
		NamespaceIdentity: "acceptance-production", CurrentDeploymentSetID: initial.ID, Version: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := seedtest.PublishCatalog(ctx, app.Store, production); err != nil {
		t.Fatal(err)
	}
	configure := func(env, value string) {
		t.Helper()
		scope, err := app.Store.GetConfigurationScope(ctx, opts.ApplicationKey, env)
		if err != nil {
			t.Fatal(err)
		}
		err = app.Store.CommitConfigurationRevision(ctx, scope.Version, configuration.Revision{
			ID: ids.New(), ApplicationKey: opts.ApplicationKey, EnvironmentKey: env, Version: scope.Version + 1,
			Entries: map[string]configuration.Entry{
				"QUEUE":                      {Kind: configuration.Variable, Value: value},
				"HOSTNAME":                   {Kind: configuration.Variable, Value: "production.example"},
				"PROMOTION_worker_RESOURCES": {Kind: configuration.Variable, Value: `{"db":{"database":"production_db","username":"prod_user"}}`},
				"PROMOTION_worker_COMPUTE":   {Kind: configuration.Variable, Value: `{"main":{"requests":{"cpu":"250m","memory":"512Mi"},"limits":{"memory":"2Gi"}}}`},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	configure("staging", "staging-queue")
	release := func(image string) string {
		t.Helper()
		raw := scoreFor("worker", image, false)
		raw["resources"] = map[string]any{
			"env": map[string]any{"type": "environment"},
			"db":  map[string]any{"type": "postgres", "params": map[string]any{"database": "staging_db", "username": "stage_user"}},
		}
		raw["containers"].(map[string]any)["main"].(map[string]any)["variables"] = map[string]any{"QUEUE": "${resources.env.QUEUE}", "HOSTNAME": "staging.example", "DATABASE": "${resources.db.database}"}
		view, err := workloads.List(ctx, opts.ApplicationKey, "staging")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := workloads.Save(ctx, opts.ApplicationKey, "staging", "worker", raw, view.DraftVersion); err != nil {
			t.Fatal(err)
		}
		p, err := svc.Preview(ctx, opts.ApplicationKey, "staging")
		if err != nil {
			t.Fatal(err)
		}
		if report, err := svc.Deploy(ctx, opts.ApplicationKey, "staging", "test", p.Token); err != nil || report.Status != "SUCCEEDED" {
			t.Fatalf("staging fixture deploy: %s %v", report.Status, err)
		}
		snapshot, err := svc.LastSuccessfulRelease(ctx, opts.ApplicationKey, "staging")
		if err != nil {
			t.Fatal(err)
		}
		// The simulation adapter has no real CD receipt. Seed its proof explicitly
		// to exercise plan selection and the production claim, not CD convergence.
		lease, err := envops.NewManager(app.Store).Begin(ctx, envops.Claim{ApplicationKey: opts.ApplicationKey, EnvironmentKey: "staging", Kind: environment.OpDeploy})
		if err != nil {
			t.Fatal(err)
		}
		snapshot.OperationID = lease.Operation.ID
		snapshot.Delivery = deliveryapp.PreviewPin{Revision: 1, CapabilitiesDigest: "fixture-cd"}
		snapshot.Digest = ""
		snapshot.Digest, err = canon.Hash(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		if err := lease.Stage("RELEASE_READY", map[string]any{"releaseSnapshot": snapshot}); err != nil {
			t.Fatal(err)
		}
		if err := lease.End(environment.OpSucceeded, ""); err != nil {
			t.Fatal(err)
		}
		return snapshot.OperationID
	}
	image := "example.invalid/worker@sha256:" + strings.Repeat("a", 64)
	selected := release(image)
	_, err = svc.PreviewPromotion(ctx, opts.ApplicationKey, selected)
	var blocked *pending.PromotionError
	if !errors.As(err, &blocked) || !slices.Equal(blocked.References, []string{"HOSTNAME", "PROMOTION_worker_RESOURCES.db", "QUEUE"}) {
		t.Fatalf("missing Production configuration: %v", err)
	}
	configure("production", "production-queue")
	preview, err := svc.PreviewPromotion(ctx, opts.ApplicationKey, selected)
	if err != nil || len(preview.Changes) != 1 || preview.SourceOperationID != selected {
		t.Fatalf("promotion preview: %d changes %v", len(preview.Changes), err)
	}
	if draft, err := workloads.List(ctx, opts.ApplicationKey, "production"); err != nil || len(draft.Workloads) != 0 {
		t.Fatalf("Preview changed Production: %v", err)
	}
	latest := release("example.invalid/worker@sha256:" + strings.Repeat("b", 64))
	if latest == selected {
		t.Fatal("new source was not recorded")
	}
	current, err := svc.PreviewPromotion(ctx, opts.ApplicationKey, pending.CurrentStagingRelease)
	if err != nil || current.SourceOperationID != latest || current.Token == preview.Token {
		t.Fatalf("new Staging release: %v", err)
	}
	configure("production", "updated-production-queue")
	if _, err := svc.DeployPromotion(ctx, opts.ApplicationKey, "test", preview.Token, ids.New(), selected); !errors.Is(err, pending.ErrStalePreview) {
		t.Fatalf("stale Production Preview was accepted: %v", err)
	}
	preview, err = svc.PreviewPromotion(ctx, opts.ApplicationKey, selected)
	if err != nil {
		t.Fatal(err)
	}
	requestID := ids.New()
	report, err := svc.DeployPromotion(ctx, opts.ApplicationKey, "test", preview.Token, requestID, selected)
	if err != nil || report.Status != "SUCCEEDED" {
		t.Fatalf("promote selected release: %s %v", report.Status, err)
	}
	env, err := app.Store.GetEnvironment(ctx, opts.ApplicationKey, "production")
	if err != nil {
		t.Fatal(err)
	}
	set, err := app.Store.GetDeploymentSet(ctx, env.CurrentDeploymentSetID)
	if err != nil {
		t.Fatal(err)
	}
	if got := set.Document.Modules["worker"].Spec.Containers["main"].Image; got != image {
		t.Fatalf("deployed image %q, want %q", got, image)
	}
	module := set.Document.Modules["worker"]
	compute := module.Spec.Containers["main"].Resources
	if compute == nil || compute.Requests == nil || compute.Limits == nil ||
		compute.Requests.CPU != "250m" || compute.Requests.Memory != "512Mi" || compute.Limits.Memory != "2Gi" {
		t.Fatalf("Production compute was not deployed: %+v", compute)
	}
	if module.Spec.Containers["main"].Variables["HOSTNAME"] != "${context.uc12.HOSTNAME}" ||
		module.Externals["db"].Params["database"] != "production_db" ||
		module.Externals["db"].Params["username"] != "prod_user" {
		t.Fatal("Production workload did not keep its own variable and PostgreSQL configuration")
	}
	op, err := app.Store.GetReviewOperation(ctx, opts.ApplicationKey, "production", requestID)
	if err != nil || op.Detail["promotionSourceOperationId"] != selected {
		t.Fatalf("source provenance missing: %v", err)
	}
}
