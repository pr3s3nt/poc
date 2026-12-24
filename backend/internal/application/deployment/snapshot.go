package deployment

import (
	"context"
	"errors"
	"fmt"
	catalogapp "orchestrator/internal/application/catalogrelease"
	deliveryapp "orchestrator/internal/application/delivery"
	deliverydomain "orchestrator/internal/domain/delivery"

	"orchestrator/internal/application/deploymentreview"
	"orchestrator/internal/application/target"
	appdomain "orchestrator/internal/domain/application"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/resource"
	"orchestrator/internal/planning"
	"orchestrator/internal/ports/persistence"
)

// ErrStalePlan reports that planning no longer matches the pinned preview.
var ErrStalePlan = errors.New("deployment: preview plan is stale")

// Safe failure summaries. A failed Deployment persists one of these as its
// FailureReason (shown by UC-09) instead of the raw cause, which may quote
// executor, driver, Kubernetes, store or catalog text. The typed cause is
// still returned to callers for errors.Is decisions.
const (
	FailureStale        = "the Environment changed after this change was planned; preview changes again"
	FailureTargetChange = "the workload target changed since it was applied; a target cannot be moved by an update, so remove and deploy it again"
	FailureRuntime      = "runtime deployment failed during resource provisioning, workload apply/readiness or removal; preview changes again to retry"
	FailureNotFound     = "a required Application, Environment or catalog record was not found"
	// UC-06 CD-10: the revision was delivered and observed failing; the
	// Environment is released so the user can fix the input and deploy again.
	FailureRolloutDegraded = "the workload was delivered but its rollout is failing (for example containers crash or cannot start); check the workload logs, fix the configuration and deploy again"
	FailureRolloutNotReady = "the workload was delivered but did not become ready before the readiness deadline; check the workload logs, fix the configuration and deploy again"
	// The CD controller never applied the revision, so there are no workload logs.
	FailureApplyForbidden = "the CD controller lacks permission in the target namespace; a platform engineer must grant it, then deploy again"
	FailureApplyAuth      = "the CD controller is not authenticated to the target cluster; a platform engineer must fix its access, then deploy again"
	FailureApplyFailed    = "the CD controller could not apply the workload to the target cluster; open the deployment progress, fix the cause and deploy again"
	// ADR-045 §5: a template rendered a Job; migrations run as init containers.
	FailureJobUnsupported = "the workload template renders a Job, which is no longer delivered; select a template version that runs migrations as an init container and deploy again"
)

// Codes of safe summaries the Console localizes (UC-06 CD-10).
const (
	FailureCodeRolloutDegraded = "ROLLOUT_DEGRADED"
	FailureCodeRolloutNotReady = "ROLLOUT_NOT_READY"
	FailureCodeApplyForbidden  = "APPLY_FORBIDDEN"
	FailureCodeApplyAuth       = "APPLY_AUTH"
	FailureCodeApplyFailed     = "APPLY_FAILED"
	FailureCodeJobUnsupported  = "JOB_UNSUPPORTED"
)

// FailureCode returns the code of a known safe summary, or "".
func FailureCode(reason string) string {
	switch reason {
	case FailureRolloutDegraded:
		return FailureCodeRolloutDegraded
	case FailureRolloutNotReady:
		return FailureCodeRolloutNotReady
	case FailureApplyForbidden:
		return FailureCodeApplyForbidden
	case FailureApplyAuth:
		return FailureCodeApplyAuth
	case FailureApplyFailed:
		return FailureCodeApplyFailed
	case FailureJobUnsupported:
		return FailureCodeJobUnsupported
	}
	return ""
}

// FailureLegacy replaces a stored FailureReason that is not a known safe
// summary, such as raw text recorded before summaries existed. Records are
// not rewritten; only the UC-09 read projection changes.
const FailureLegacy = "deployment failed; its recorded diagnostic is not shown. Preview changes again to retry"

// PublishedFailure reports a failure decided after the revision was published:
// the CD controller may still bring that revision up later (UC-06 CD-12).
func PublishedFailure(reason string) bool {
	switch reason {
	case FailureRolloutDegraded, FailureRolloutNotReady, FailureApplyForbidden, FailureApplyAuth, FailureApplyFailed:
		return true
	}
	return false
}

// SafeFailureReason returns reason when it is a known safe summary (or
// empty) and FailureLegacy otherwise.
func SafeFailureReason(reason string) string {
	switch reason {
	case "", FailureTargetChange, FailureStale, FailureRuntime, FailureNotFound, FailureRolloutDegraded, FailureRolloutNotReady, FailureApplyForbidden, FailureApplyAuth, FailureApplyFailed, FailureJobUnsupported:
		return reason
	}
	if planning.IsPublicMessage(reason) {
		return reason
	}
	return FailureLegacy
}

// PublicFailure returns the safe summary for a deployment failure.
func PublicFailure(err error) string {
	switch {
	case errors.Is(err, ErrStalePlan), errors.Is(err, persistence.ErrVersionConflict):
		return FailureStale
	case errors.Is(err, persistence.ErrNotFound):
		return FailureNotFound
	case errors.Is(err, ErrTargetChanged):
		return FailureTargetChange
	case errors.Is(err, deliveryapp.ErrApplyForbidden):
		return FailureApplyForbidden
	case errors.Is(err, deliveryapp.ErrApplyAuth):
		return FailureApplyAuth
	case errors.Is(err, deliveryapp.ErrApplyFailed):
		return FailureApplyFailed
	case errors.Is(err, deliveryapp.ErrRolloutDegraded):
		return FailureRolloutDegraded
	case errors.Is(err, deliveryapp.ErrRolloutNotReady):
		return FailureRolloutNotReady
	case errors.Is(err, deliverydomain.ErrJobUnsupported):
		return FailureJobUnsupported
	}
	if message, ok := planning.PublicMessage(err); ok {
		return message
	}
	return FailureRuntime
}

// PlanningSnapshot is the input of one planning run, read from one consistent
// point in time (UC-05 BR-01, OC-06/07). UC-05 Preview and UC-06 Deploy share
// it so both plan from identical input semantics.
type PlanningSnapshot struct {
	DefinitionsPending          bool
	DefinitionSelectionRevision int64
	CatalogPending              bool
	App                         appdomain.Application
	Env                         environment.Environment
	BaseSetID                   string
	BaseSet                     environment.Document
	// BaseProofs is the private literal provenance of the base set (UC-16 BR-23).
	BaseProofs  environment.LiteralProofs
	BaseAliases environment.ResourceAliases
	Catalog     planning.Catalog
	Types       map[string]resource.Type
	Definitions map[string]resource.Definition
	Active      []resource.ActiveResource
	// Baselines are the plans that last executed the Active Resources, captured
	// in the same snapshot; set only by LoadPlanningSnapshotWithBaselines.
	Baselines       *Baselines
	ReviewBaselines map[string][]deploymentreview.Artifact
}

// LoadPlanningSnapshot reads the Application, Environment, current Deployment
// Set, accounts, catalog and Active Resources inside one read-only store
// snapshot. An Application outside organizationKey is reported as not found.
func LoadPlanningSnapshot(ctx context.Context, st persistence.Store, organizationKey, applicationKey, environmentKey string) (PlanningSnapshot, error) {
	return loadPlanningSnapshot(ctx, st, organizationKey, applicationKey, environmentKey, false)
}

// LoadPlanningSnapshotWithBaselines is LoadPlanningSnapshot that also captures
// the baseline plans of the Active Resources inside the same snapshot, for the
// Preview resource-intent projection.
func LoadPlanningSnapshotWithBaselines(ctx context.Context, st persistence.Store, organizationKey, applicationKey, environmentKey string) (PlanningSnapshot, error) {
	return loadPlanningSnapshot(ctx, st, organizationKey, applicationKey, environmentKey, true)
}

func loadPlanningSnapshot(ctx context.Context, st persistence.Store, organizationKey, applicationKey, environmentKey string, withBaselines bool) (PlanningSnapshot, error) {
	var out PlanningSnapshot
	err := st.ReadSnapshot(ctx, func(ctx context.Context, view persistence.Store) error {
		app, err := view.GetApplication(ctx, applicationKey)
		if err != nil {
			return err
		}
		if app.OrganizationKey != organizationKey {
			return fmt.Errorf("deployment: application %q: %w", applicationKey, persistence.ErrNotFound)
		}
		env, err := view.GetEnvironment(ctx, applicationKey, environmentKey)
		if err != nil {
			return err
		}
		base := environment.NewDocument()
		var baseProofs environment.LiteralProofs
		var baseAliases environment.ResourceAliases
		if env.CurrentDeploymentSetID != "" {
			set, err := view.GetDeploymentSet(ctx, env.CurrentDeploymentSetID)
			if err != nil {
				return err
			}
			base = set.Document
			baseProofs = set.LiteralProofs
			baseAliases = set.ResourceAliases
		}
		typeList, err := view.ListResourceTypes(ctx, organizationKey)
		if err != nil {
			return err
		}
		catalogBinding, err := view.GetCatalogEnvironment(ctx, applicationKey, environmentKey)
		if err != nil {
			return err
		}
		defList, releasePin, err := catalogapp.ResolveDefinitions(ctx, view, organizationKey, applicationKey, environmentKey)
		if err != nil {
			return err
		}
		selection, err := view.GetDefinitionSelection(ctx, applicationKey, environmentKey)
		if err != nil {
			return err
		}
		active, err := view.ListActiveResources(ctx, organizationKey)
		if err != nil {
			return err
		}
		types := map[string]resource.Type{}
		for _, t := range typeList {
			types[t.Key] = t
		}
		definitions := map[string]resource.Definition{}
		for _, d := range defList {
			definitions[d.Key] = d
		}
		accounts, err := target.Accounts(ctx, view, organizationKey)
		if err != nil {
			return err
		}
		// Verified Git render bundle metadata of the same snapshot (ADR-021).
		templateSources, err := persistence.TemplateSourcesOf(ctx, view, organizationKey)
		if err != nil {
			return err
		}
		out = PlanningSnapshot{
			DefinitionsPending: selection.Pending(), DefinitionSelectionRevision: selection.Revision,
			CatalogPending: catalogBinding.Desired != nil && (catalogBinding.Applied == nil || catalogBinding.Desired.Digest() != catalogBinding.Applied.Digest()),
			App:            app, Env: env,
			BaseSetID: env.CurrentDeploymentSetID, BaseSet: base, BaseProofs: baseProofs, BaseAliases: baseAliases,
			Catalog: planning.Catalog{DefinitionSelectionRevision: selection.Revision, ReleaseSelection: catalogBinding.Desired, ReleasePin: releasePin, Types: types, Definitions: defList, Accounts: accounts, TemplateSources: templateSources},
			Types:   types, Definitions: definitions, Active: active,
		}
		if withBaselines || catalogBinding.Desired != nil {
			if out.Baselines, err = CaptureBaselines(ctx, view, organizationKey, active); err != nil {
				return err
			}
		}
		out.ReviewBaselines, err = deploymentreview.CapturePrevious(ctx, view, organizationKey, applicationKey, environmentKey, env.TargetGeneration, active)
		if err != nil {
			return err
		}
		return nil
	})
	return out, err
}
