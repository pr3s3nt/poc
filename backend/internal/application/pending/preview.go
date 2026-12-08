// Package pending coordinates UC-05 preview and UC-06/07 deployment of UC-12/16 desired changes.
package pending

import (
	"context"
	"errors"
	"fmt"
	catalogapp "orchestrator/internal/application/catalogrelease"
	catalogdomain "orchestrator/internal/domain/catalogrelease"
	"slices"
	"sort"
	"strings"

	deliveryapp "orchestrator/internal/application/delivery"
	appsvc "orchestrator/internal/application/deployment"
	"orchestrator/internal/application/deploymentreview"
	"orchestrator/internal/application/envops"
	"orchestrator/internal/application/resourcecleanup"
	"orchestrator/internal/application/target"
	"orchestrator/internal/application/workloadconfig"
	"orchestrator/internal/domain/application"
	"orchestrator/internal/domain/configuration"
	deliverydomain "orchestrator/internal/domain/delivery"
	domain "orchestrator/internal/domain/deployment"
	"orchestrator/internal/domain/endpoint"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/resource"
	"orchestrator/internal/domain/tfmodule"
	"orchestrator/internal/planning"
	"orchestrator/internal/planning/workloadspec"
	"orchestrator/internal/platform/canon"
	"orchestrator/internal/ports/persistence"
)

var ErrFleetDefinitionTarget = errors.New("cluster Definition requires a verified Fleet target in the selected workspace")
var ErrStalePreview = errors.New("pending: preview is stale; preview changes again")
var ErrInvalid = errors.New("pending: invalid desired configuration")

type PromotionImage struct {
	Container string `json:"container"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
}

// AddonsRequired blocks a Preview whose target cluster lacks a READY add-on
// its existing-cluster Definition requires (UC-19 BR-07).
type AddonsRequired struct {
	Cluster string
	Missing []string
}

func (e *AddonsRequired) Error() string {
	return "the target cluster lacks required add-ons: " + strings.Join(e.Missing, ", ")
}

// checkRequiredAddons reads the platform's add-on records; it never calls
// the cluster, so Preview stays a read of recorded state.
func checkRequiredAddons(ctx context.Context, st persistence.Store, org string, placement planning.Placement, definitions []resource.Definition) error {
	if placement.Source != planning.PlacementWorkloadReference || placement.Provider != planning.ClusterExisting || placement.Account == "" {
		return nil
	}
	var required []string
	for _, def := range definitions {
		if def.Key == placement.ClusterDefinition {
			required = def.RequiredAddons()
			break
		}
	}
	if len(required) == 0 {
		return nil
	}
	ready := map[string]bool{}
	if repo, ok := st.(persistence.ClusterSetupRepository); ok {
		addons, err := repo.ListClusterAddons(ctx, org, placement.Account)
		if err != nil {
			return err
		}
		for _, a := range addons {
			ready[a.AddonKey] = a.Status == "READY"
		}
	}
	var missing []string
	for _, key := range required {
		if !ready[key] {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return &AddonsRequired{Cluster: placement.Account, Missing: missing}
	}
	return nil
}

// ArgoTargetUnavailable blocks a Preview of an Argo CD Environment whose hub
// or target spoke is not READY (UC-19, ADR-044 §6).
type ArgoTargetUnavailable struct {
	Reason  string // HUB_NOT_READY or SPOKE_NOT_READY
	Cluster string
}

func (e *ArgoTargetUnavailable) Error() string {
	return "the Argo CD target is not ready: " + e.Reason
}

// checkArgoTarget reads the recorded hub and spoke status only.
func checkArgoTarget(ctx context.Context, st persistence.Store, org string, placement planning.Placement) error {
	if placement.Source != planning.PlacementWorkloadReference || placement.Account == "" {
		return nil
	}
	repo, ok := st.(persistence.ClusterSetupRepository)
	if !ok {
		return &ArgoTargetUnavailable{Reason: "HUB_NOT_READY"}
	}
	hub, err := repo.GetArgoHub(ctx, org)
	if err != nil || hub.Status != "READY" {
		return &ArgoTargetUnavailable{Reason: "HUB_NOT_READY"}
	}
	spokes, err := repo.ListArgoSpokes(ctx, org)
	if err != nil {
		return err
	}
	for _, sp := range spokes {
		if sp.ConnectionKey == placement.Account && sp.Status == "READY" {
			return nil
		}
	}
	return &ArgoTargetUnavailable{Reason: "SPOKE_NOT_READY", Cluster: placement.Account}
}

type FleetTargetMismatch struct {
	PlannerAccount string
	FleetCluster   string
}

func (e *FleetTargetMismatch) Error() string {
	return "workload placement does not match the Fleet target"
}

type Change struct {
	PromotionImages []PromotionImage            `json:"promotionImages,omitempty"`
	Rendering       resource.RenderingSelection `json:"rendering"`
	WorkloadID      string                      `json:"workloadId"`
	Action          domain.Action               `json:"action"`
	Delta           domain.DeltaDocument        `json:"delta"`
	Resources       planning.Classification     `json:"resources"`
	// ResourceIntents is the safe resource projection (UC-05 BR-10): no
	// params, resolved inputs, secret or state reference.
	ResourceIntents []planning.ResourceIntent `json:"resourceIntents"`
	// Placements are the safe per-workload/resource cluster and namespace pins.
	Placements []planning.Placement `json:"placements"`
	PlanHash   string               `json:"planHash"`
	// Endpoint is this workload's prospective public address (EP-03). Its
	// availability was checked without a write; Deploy reserves it atomically.
	Endpoint *endpoint.Desired `json:"endpoint,omitempty"`
}

// NewerDefinition tells that a pinned Environment uses a Definition revision
// older than the current Active one (UC-03 DV-04). It is a notice only.
type NewerDefinition struct {
	Key            string `json:"key"`
	SelectedNumber int64  `json:"selectedNumber"`
	ActiveNumber   int64  `json:"activeNumber"`
}

// newerDefinitions lists resolved revisions that are not the Active revision.
func newerDefinitions(ctx context.Context, st persistence.Store, org string, defs []resource.Definition) ([]NewerDefinition, error) {
	out := []NewerDefinition{}
	for _, d := range defs {
		if d.RevisionID == "" {
			continue
		}
		h, err := st.GetDefinitionHistory(ctx, org, d.Key)
		if err != nil {
			return nil, err
		}
		if h.ActiveID == "" || h.ActiveID == d.RevisionID {
			continue
		}
		n := NewerDefinition{Key: d.Key}
		for _, v := range h.Versions {
			switch v.ID {
			case d.RevisionID:
				n.SelectedNumber = v.Number
			case h.ActiveID:
				n.ActiveNumber = v.Number
			}
		}
		if n.ActiveNumber > n.SelectedNumber {
			out = append(out, n)
		}
	}
	return out, nil
}

type Preview struct {
	SourceOperationID             string `json:"sourceOperationId,omitempty"`
	promotionDrafts               map[string]environment.WorkloadDraft
	DefinitionRevision            int64                                  `json:"definitionRevision"`
	DefinitionsPending            bool                                   `json:"definitionsPending"`
	NewerDefinitions              []NewerDefinition                      `json:"newerDefinitions,omitempty"`
	DefinitionSnapshots           []resource.Definition                  `json:"-"`
	DesiredCatalog                *catalogdomain.Selection               `json:"desiredCatalog,omitempty"`
	AppliedCatalog                *catalogdomain.Selection               `json:"appliedCatalog,omitempty"`
	CatalogPin                    string                                 `json:"catalogPin,omitempty"`
	CatalogRevision               int64                                  `json:"catalogRevision,omitempty"`
	CatalogPending                bool                                   `json:"catalogPending,omitempty"`
	DeliveryPolicyOnly            bool                                   `json:"deliveryPolicyOnly"`
	DeliveryUnits                 []deliveryapp.TransferUnit             `json:"deliveryUnits,omitempty"`
	DeliveryTransfer              bool                                   `json:"deliveryTransfer"`
	DeliveryPending               bool                                   `json:"deliveryPending"`
	DeliveryBindingPin            deliveryapp.PreviewPin                 `json:"deliveryBindingPin"`
	DesiredDelivery               deliverydomain.Selection               `json:"desiredDelivery"`
	AppliedDelivery               deliverydomain.Selection               `json:"appliedDelivery"`
	DeliveryConfigurationRevision int64                                  `json:"deliveryConfigurationRevision"`
	Review                        deploymentreview.Review                `json:"review"`
	lastPlan                      *planning.Plan                         `json:"-"`
	previous                      map[string][]deploymentreview.Artifact `json:"-"`
	lastIntents                   []planning.ResourceIntent              `json:"-"`
	final                         environment.Document                   `json:"-"`
	Token                         string                                 `json:"token"`
	ApplicationKey                string                                 `json:"applicationKey"`
	EnvironmentKey                string                                 `json:"environmentKey"`
	BaseSetID                     string                                 `json:"baseDeploymentSetId"`
	BaseVersion                   int64                                  `json:"baseVersion"`
	DraftVersion                  int64                                  `json:"draftVersion"`
	// ConfigVersion, Binding and SecretStoreKey pin the rest of the snapshot
	// (ADR-012): any Settings, configuration or draft change invalidates the token.
	ConfigVersion    int64               `json:"configVersion"`
	Binding          environment.Binding `json:"binding"`
	SecretStoreKey   string              `json:"secretStoreKey,omitempty"`
	ConfigRevisionID string              `json:"configRevisionId,omitempty"`
	RunID            string              `json:"runId"`
	Changes          []Change            `json:"changes"`
}

type Service struct {
	rollbackCleanup *resourcecleanup.Service
	simulation      bool // Explicit fake-adapter simulation; never a real-cluster fallback.

	store             persistence.Store
	planner           *planning.Service
	workloads         *workloadconfig.Service
	terraform         planning.ModuleInspector
	deployer          *appsvc.Service
	imageRegistryHost string
	ops               *envops.Manager
	reviewer          deploymentreview.Assembler
}

func (s *Service) SetReviewer(reviewer deploymentreview.Assembler) { s.reviewer = reviewer }

// SetOperations shares the Environment claim manager with the other services.
func (s *Service) SetOperations(ops *envops.Manager) { s.ops = ops }

func (s *Service) operations() *envops.Manager {
	if s.ops == nil {
		s.ops = envops.NewManager(s.store)
	}
	return s.ops
}

func NewService(store persistence.Store, planner *planning.Service, workloads *workloadconfig.Service, inspector planning.ModuleInspector) *Service {
	return &Service{store: store, planner: planner, workloads: workloads, terraform: inspector}
}

// NewSimulationService is for explicit fake-adapter simulation only. Real runtime
// composition must use NewService, which requires CD before any provision/apply.
func NewSimulationService(store persistence.Store, planner *planning.Service, workloads *workloadconfig.Service, inspector planning.ModuleInspector) *Service {
	s := NewService(store, planner, workloads, inspector)
	s.simulation = true
	return s
}

// SetImageRegistryHost constrains the optional Fleet mode at Preview time,
// before UC-08 provisions a namespace or other resources.
func (s *Service) SetImageRegistryHost(host string) { s.imageRegistryHost = host }

// Preview plans the pending changes against ONE read-only snapshot (UC-05 BR-01,
// OC-06): the Application, Environment, Connection, Deployment Set, configuration,
// drafts, instances, catalog, Active Resources and the baseline plans behind the
// resource intents are all read through the same view; nothing is read from the
// outer store while planning. Nothing is written.
func (s *Service) Preview(ctx context.Context, appKey, envKey string) (Preview, error) {
	return s.preview(ctx, appKey, envKey, "")
}

func (s *Service) PreviewPromotion(ctx context.Context, appKey, source string) (Preview, error) {
	if source == "" {
		return Preview{}, &PromotionError{Reason: "INVALID_SOURCE"}
	}
	return s.preview(ctx, appKey, "production", source)
}

func (s *Service) preview(ctx context.Context, appKey, envKey, source string) (Preview, error) {
	var out Preview
	err := s.store.ReadSnapshot(ctx, func(ctx context.Context, view persistence.Store) error {
		var err error
		out, err = s.previewInWithSource(ctx, view, appKey, envKey, false, source)
		return err
	})
	if err != nil {
		return Preview{}, err
	}
	if out.lastPlan != nil {
		out.Review = s.reviewer.Assemble(ctx, out.lastPlan, out.lastIntents, out.previous)
		// Desired actions belong to the complete pending batch, not only its last step.
		actions := map[string]string{}
		for _, change := range out.Changes {
			actions[change.WorkloadID] = string(change.Action)
		}
		for i := range out.Review.Nodes {
			node := &out.Review.Nodes[i]
			if node.Kind == "workload" {
				if action, ok := actions[node.Name]; ok {
					node.Intent = action
					if action == "DEPLOY" {
						node.Intent = "CREATE"
					}
				}
			}
		}
	}
	return out, nil
}

// previewIn plans on one view. With all=true every workload of the final
// desired state is planned, including the unchanged ones (diagnostics need the
// whole desired state, Preview only the delta).
func (s *Service) previewIn(ctx context.Context, st persistence.Store, appKey, envKey string, all bool) (Preview, error) {
	return s.previewInWithSource(ctx, st, appKey, envKey, all, "")
}

func (s *Service) previewInWithSource(ctx context.Context, st persistence.Store, appKey, envKey string, all bool, source string) (Preview, error) {
	app, err := st.GetApplication(ctx, appKey)
	if err != nil {
		return Preview{}, err
	}
	env, err := st.GetEnvironment(ctx, appKey, envKey)
	if err != nil {
		return Preview{}, err
	}
	if !s.simulation {
		if err := deliveryapp.RequireCD(env); err != nil {
			return Preview{}, err
		}
	}
	deliveryPin, err := deliveryapp.PinForPreview(ctx, st, app.OrganizationKey, env)
	if err != nil {
		return Preview{}, err
	}
	providerKind := ""
	if !s.simulation {
		if providerKind, err = deliveryapp.SelectedProvider(ctx, st, app.OrganizationKey, env); err != nil {
			return Preview{}, err
		}
	}
	deliveryPending := env.DesiredDelivery.Effective() != env.AppliedDelivery.Effective()

	set, err := st.GetDeploymentSet(ctx, env.CurrentDeploymentSetID)
	if err != nil {
		return Preview{}, err
	}
	transferRequired, err := deliverydomain.RequiresTransfer(env.AppliedDelivery, env.DesiredDelivery, len(set.Document.Modules) > 0)
	if err != nil {
		return Preview{}, err
	}
	policyOnly := deliveryPending && !transferRequired && len(set.Document.Modules) > 0
	scope, err := st.GetConfigurationScope(ctx, appKey, envKey)
	if err != nil {
		return Preview{}, err
	}
	desired := configuration.Revision{Entries: map[string]configuration.Entry{}}
	if scope.DesiredRevisionID != "" {
		desired, err = st.GetConfigurationRevision(ctx, scope.DesiredRevisionID)
		if err != nil {
			return Preview{}, err
		}
	}
	drafts, err := st.ListWorkloadDrafts(ctx, appKey, envKey)
	if err != nil {
		return Preview{}, err
	}
	instances, err := st.ListWorkloadInstances(ctx, appKey+"/"+envKey)
	if err != nil {
		return Preview{}, err
	}
	instanceByID := map[string]domain.WorkloadInstance{}
	for _, instance := range instances {
		instanceByID[instance.WorkloadID] = instance
	}

	types, err := st.ListResourceTypes(ctx, app.OrganizationKey)
	if err != nil {
		return Preview{}, err
	}
	catalogBinding, err := st.GetCatalogEnvironment(ctx, appKey, envKey)
	if err != nil {
		return Preview{}, err
	}
	definitionSelection, err := st.GetDefinitionSelection(ctx, appKey, envKey)
	if err != nil {
		return Preview{}, err
	}
	definitionsPending := definitionSelection.Pending()
	catalogPending := catalogBinding.Desired != nil && (catalogBinding.Applied == nil || catalogBinding.Desired.Digest() != catalogBinding.Applied.Digest())
	definitions, releasePin, err := catalogapp.ResolveDefinitions(ctx, st, app.OrganizationKey, appKey, envKey)
	if err != nil {
		return Preview{}, err
	}
	newer, err := newerDefinitions(ctx, st, app.OrganizationKey, definitions)
	if err != nil {
		return Preview{}, err
	}
	// Active Resources and their baseline plans come from the same snapshot view; the intent
	// projection below reads only these captured records.
	active, err := st.ListActiveResources(ctx, app.OrganizationKey)
	if err != nil {
		return Preview{}, err
	}
	baselines, err := appsvc.CaptureBaselines(ctx, st, app.OrganizationKey, active)
	if err != nil {
		return Preview{}, err
	}
	reviewBaselines, err := deploymentreview.CapturePrevious(ctx, st, app.OrganizationKey, appKey, envKey, env.TargetGeneration, active)
	if err != nil {
		return Preview{}, err
	}
	typeMap := map[string]resource.Type{}
	for _, typ := range types {
		typeMap[typ.Key] = typ
	}
	accounts, err := target.Accounts(ctx, st, app.OrganizationKey)
	if err != nil {
		return Preview{}, err
	}
	templateSources, err := persistence.TemplateSourcesOf(ctx, st, app.OrganizationKey)
	if err != nil {
		return Preview{}, err
	}
	catalog := planning.Catalog{DefinitionSelectionRevision: definitionSelection.Revision, ReleaseSelection: catalogBinding.Desired, ReleasePin: releasePin, Types: typeMap, Definitions: definitions, Accounts: accounts, TemplateSources: templateSources}

	var release ReleaseSnapshot
	pending := map[string]environment.WorkloadDraft{}
	for _, draft := range drafts {
		pending[draft.WorkloadID] = draft
	}
	if source != "" {
		if len(drafts) != 0 || deliveryPending || catalogPending || definitionsPending {
			return Preview{}, &PromotionError{Reason: "PRODUCTION_PENDING_CHANGES"}
		}
		release, pending, err = promotionDrafts(ctx, st, s.workloads.Bound(st), appKey, env, set, desired, source)
		if err != nil {
			return Preview{}, err
		}
	}
	for id, module := range set.Document.Modules {
		if _, exists := pending[id]; exists {
			continue
		}
		if all || catalogPending || definitionsPending {
			raw, err := workloadconfig.ReconstructWorkloadProven(id, module, set.Document, set.LiteralProofs.ProverFor(id), set.ResourceAliases[id])
			if err != nil {
				return Preview{}, fmt.Errorf("%w: workload %s cannot be rebuilt: %v", ErrInvalid, id, err)
			}
			pending[id] = environment.WorkloadDraft{ApplicationKey: appKey, EnvironmentKey: envKey, WorkloadID: id, State: environment.DraftUpsert, Workload: raw}
			continue
		}
		changed, err := usesChangedConfiguration(ctx, st, module, desired, instanceByID[id].AppliedConfigRevisionID)
		if err != nil {
			return Preview{}, err
		}
		if policyOnly && !changed {
			continue
		}
		selected, err := s.planner.SelectWorkloadRendering(app, env, id, module.WorkloadClass(), catalog)
		if err != nil {
			return Preview{}, publicPlanningError(id, err)
		}
		unchangedRenderer, err := sameRendering(ctx, st, instanceByID[id].LastDeploymentID, id, selected)
		if err != nil {
			return Preview{}, err
		}
		if !changed && unchangedRenderer && (!deliveryPending || transferRequired || policyOnly) {
			continue
		}
		raw, err := workloadconfig.ReconstructWorkloadProven(id, module, set.Document, set.LiteralProofs.ProverFor(id), set.ResourceAliases[id])
		if err != nil {
			return Preview{}, fmt.Errorf("%w: workload %s cannot be rebuilt: %v", ErrInvalid, id, err)
		}
		pending[id] = environment.WorkloadDraft{ApplicationKey: appKey, EnvironmentKey: envKey, WorkloadID: id, State: environment.DraftUpsert, Workload: raw}
	}
	// Complete removal uses the applied manager's retained receipts even if a
	// different manager was saved as draft. It does not adopt workloads only to
	// delete them, and must not block Application deletion on that draft.
	allDeleting := len(pending) > 0 && len(pending) == len(set.Document.Modules)
	for id, draft := range pending {
		if _, exists := set.Document.Modules[id]; !exists || draft.State != environment.DraftDelete {
			allDeleting = false
		}
	}
	if allDeleting {
		transferRequired = false
		policyOnly = false
	}
	if (transferRequired || policyOnly) && (catalogPending || definitionsPending || (len(pending) > 0 && !all)) {
		return Preview{}, fmt.Errorf("%w: apply or discard workload changes before changing delivery manager", ErrInvalid)
	}
	ordered, err := orderDrafts(pending)
	if err != nil {
		return Preview{}, err
	}
	preview := Preview{DefinitionRevision: definitionSelection.Revision, DefinitionsPending: definitionsPending, NewerDefinitions: newer, DefinitionSnapshots: append([]resource.Definition{}, definitions...), DesiredCatalog: catalogBinding.Desired, AppliedCatalog: catalogBinding.Applied, CatalogPin: releasePin, CatalogRevision: catalogBinding.Revision, CatalogPending: catalogPending, DeliveryTransfer: transferRequired, DeliveryPending: deliveryPending, DeliveryBindingPin: deliveryPin, ApplicationKey: appKey, EnvironmentKey: envKey, BaseSetID: set.ID, BaseVersion: env.Version, DraftVersion: env.DraftVersion, ConfigRevisionID: scope.DesiredRevisionID,
		DesiredDelivery: env.DesiredDelivery.Effective(), AppliedDelivery: env.AppliedDelivery.Effective(), DeliveryConfigurationRevision: env.DeliveryConfigRevision, ConfigVersion: scope.Version, Binding: env.Binding(), SecretStoreKey: env.SecretStoreKey, Changes: []Change{}, previous: reviewBaselines}
	preview.DeliveryPolicyOnly = policyOnly
	if source != "" {
		preview.SourceOperationID = release.OperationID
		preview.promotionDrafts = pending
	}
	if transferRequired || policyOnly {
		preview.DeliveryUnits, err = deliveryapp.TransferPreview(ctx, st, app.OrganizationKey, env, set.Document.ModuleIDs())
		if err != nil {
			return Preview{}, err
		}
	}
	// Keep the execution identity stable across revisions of one environment.
	// The preview token separately pins the mutable base/draft/configuration state.
	pinHash, err := canon.Hash([]string{appKey, envKey})
	if err != nil {
		return Preview{}, err
	}
	preview.RunID = "pending-" + pinHash[:16]
	base := set.Document
	validator := s.workloads.Bound(st)
	if source != "" {
		overlay := promotionDraftView{Store: st, drafts: pending}
		var view persistence.Store = overlay
		if repo, ok := st.(persistence.TemplateSourceRepository); ok {
			view = struct {
				promotionDraftView
				persistence.TemplateSourceRepository
			}{overlay, repo}
		}
		validator = s.workloads.Bound(view)
	}
	for _, id := range ordered {
		draft := pending[id]
		var before, after *workloadspec.Document
		if module, exists := base.Modules[id]; exists {
			raw, err := workloadconfig.ReconstructWorkloadProven(id, module, base, set.LiteralProofs.ProverFor(id), set.ResourceAliases[id])
			if err != nil {
				return Preview{}, fmt.Errorf("%w: workload %s cannot be updated: %v", ErrInvalid, id, err)
			}
			before, err = workloadspec.FromMap(raw)
			if err != nil {
				return Preview{}, err
			}
		}
		if draft.State == environment.DraftUpsert {
			if err := validator.ValidateImport(ctx, appKey, envKey, draft.Workload); err != nil {
				return Preview{}, err
			}
			after, err = workloadspec.FromMap(draft.Workload)
			if err != nil {
				return Preview{}, err
			}
			if err := validateImageRegistry(after, s.imageRegistryHost); err != nil {
				return Preview{}, err
			}
		}
		action := domain.ActionDeploy
		if after == nil {
			action = domain.ActionRemove
		} else if before != nil {
			action = domain.ActionUpdate
		}
		plan, err := s.planner.Plan(planning.Request{OrganizationKey: app.OrganizationKey, App: app, Env: env, BaseSet: base, Before: before, After: after, WorkloadID: id, Action: action, Catalog: catalog, Active: active, Terraform: s.terraform, RunID: preview.RunID,
			// Each step may be intermediate; the final batch state is validated below.
			AllowIntermediateEnvironmentState: true})
		if err != nil {
			return Preview{}, publicPlanningError(id, err)
		}
		if catalogPending || definitionsPending {
			if err := validateCatalogDataUpdates(plan, baselines.Reader(), catalog.Types); err != nil {
				return Preview{}, err
			}
		}
		if !all && !catalogPending && !definitionsPending && draft.State == environment.DraftUpsert && before != nil {
			same, err := equivalentSets(base, plan.CandidateSet)
			if err != nil {
				return Preview{}, err
			}
			if same {
				changed, err := usesChangedConfiguration(ctx, st, base.Modules[id], desired, instanceByID[id].AppliedConfigRevisionID)
				if err != nil {
					return Preview{}, err
				}
				if !changed {
					sameRenderer, err := sameRendering(ctx, st, instanceByID[id].LastDeploymentID, id, plan.Rendering[id])
					if err != nil {
						return Preview{}, err
					}
					if sameRenderer {
						continue
					}
				}
			}
		}
		for i := range preview.DefinitionSnapshots {
			for _, selected := range plan.Rendering {
				if preview.DefinitionSnapshots[i].Key == selected.DefinitionKey {
					pin := selected.Bundle
					preview.DefinitionSnapshots[i].RenderPin = &pin
					break
				}
			}
		}
		change := Change{Rendering: plan.Rendering[id], WorkloadID: id, Action: action, Delta: plan.Delta, Resources: plan.Classification, ResourceIntents: plan.ResourceIntents(baselines.Reader()), Placements: plan.PlacementList(), PlanHash: plan.PlanHash}
		for _, placement := range change.Placements {
			if providerKind == "argocd" {
				if err := checkArgoTarget(ctx, st, app.OrganizationKey, placement); err != nil {
					return Preview{}, err
				}
			}
			if err := checkRequiredAddons(ctx, st, app.OrganizationKey, placement, definitions); err != nil {
				return Preview{}, err
			}
			if deliveryPin.DefinitionTargets && placement.Source == planning.PlacementWorkloadReference {
				var cluster string
				for _, def := range definitions {
					if def.Key == placement.ClusterDefinition && def.DriverType == resource.DriverExistingCluster {
						cluster, _ = def.DriverValues()["fleetCluster"].(string)
						break
					}
				}
				if cluster == "" || (deliveryPin.FleetCluster != "" && cluster != deliveryPin.FleetCluster) {
					return Preview{}, ErrFleetDefinitionTarget
				}
				if deliveryPin.FleetCluster == "" {
					if len(set.Document.Modules) != 0 || deliveryPending {
						return Preview{}, ErrStalePreview
					}
					selected := env
					selected.DesiredDelivery.FleetTarget = cluster
					selected.AppliedDelivery = selected.DesiredDelivery
					deliveryPin, err = deliveryapp.PinForPreview(ctx, st, app.OrganizationKey, selected)
					if errors.Is(err, deliverydomain.ErrUnsupported) {
						return Preview{}, ErrFleetDefinitionTarget
					}
					if err != nil {
						return Preview{}, err
					}
					preview.DeliveryBindingPin = deliveryPin
				}
			}
			if deliveryPin.FleetCluster != "" && placement.Source == planning.PlacementWorkloadReference && placement.Provider == planning.ClusterExisting && placement.Account != deliveryPin.FleetAccount {
				return Preview{}, &FleetTargetMismatch{PlannerAccount: placement.Account, FleetCluster: deliveryPin.FleetCluster}
			}
		}
		if source != "" {
			change.PromotionImages = promotionImages(before, after)
			change.Delta = domain.DeltaDocument{} // promotion projects actions, pins and images only
			if after != nil && !slices.ContainsFunc(change.Placements, func(target planning.Placement) bool {
				return target.Source == planning.PlacementWorkloadReference && target.Cluster != "" && target.Namespace != ""
			}) {
				return Preview{}, &PromotionError{Reason: "PRODUCTION_TARGET_REQUIRED"}
			}
		}
		if desired, ok := plan.Endpoints[id]; ok {
			if err := checkEndpoint(ctx, st, endpoint.Owner{Organization: app.OrganizationKey, Application: appKey, Environment: envKey, Generation: env.TargetGeneration, Workload: id}, desired); err != nil {
				return Preview{}, publicPlanningError(id, err)
			}
			change.Endpoint = &desired
		}
		if deliveryPin.DefinitionTargets && deliveryPin.FleetCluster == "" {
			return Preview{}, ErrFleetDefinitionTarget
		}
		preview.Changes = append(preview.Changes, change)
		preview.lastPlan = plan
		preview.lastIntents = plan.ResourceIntents(baselines.Reader())
		base = plan.CandidateSet
	}
	// Service-reference rules apply to the final batch state only.
	if err := planning.ValidateServiceReferences(base); err != nil {
		return Preview{}, publicPlanningError("", &planning.StageError{Stage: planning.StageServiceRefs, Err: err})
	}
	preview.final = base
	if preview.lastPlan != nil {
		// Keep execution plans/hashes untouched; review compares the final desired set to the original base.
		final := *preview.lastPlan
		final.BaseSet = set.Document
		preview.lastPlan = &final
	}
	preview.Token, err = canon.Hash(preview)
	if err == nil && source != "" {
		preview.Token, err = canon.Hash([]string{preview.Token, release.Digest})
	}
	return preview, err
}

// publicPlanningError replaces a raw planner message, which may quote
// catalog, Definition or other persisted content, with a fixed sentence.
// Unstaged errors are internal and returned unchanged.
// checkEndpoint is the advisory, read-only Preview availability check.
func checkEndpoint(ctx context.Context, st persistence.Store, owner endpoint.Owner, desired endpoint.Desired) error {
	repo, ok := st.(persistence.EndpointRepository)
	if !ok {
		return fmt.Errorf("pending: endpoint reservation service is unavailable")
	}
	err := repo.CheckEndpoint(ctx, desired.Claim(), owner)
	if errors.Is(err, persistence.ErrHostnameTaken) {
		return planning.EndpointTaken(desired.Hostname)
	}
	return err
}

func publicPlanningError(workloadID string, err error) error {
	message, ok := planning.PublicMessage(err)
	if !ok {
		return err
	}
	// Staged failures keep their stage/reason (never the raw text) so the
	// public envelope can tell no-match, tie or unavailable renderer and a
	// graph/class mismatch apart.
	var staged *planning.StageError
	if errors.As(err, &staged) {
		if workloadID != "" {
			return fmt.Errorf("%w: workload %s: %s: %w", ErrInvalid, workloadID, message, staged)
		}
		return fmt.Errorf("%w: %s: %w", ErrInvalid, message, staged)
	}
	if workloadID != "" {
		return fmt.Errorf("%w: workload %s: %s", ErrInvalid, workloadID, message)
	}
	return fmt.Errorf("%w: %s", ErrInvalid, message)
}

func equivalentSets(a, b environment.Document) (bool, error) {
	// Compare effective Service defaults and canonical route order.
	a = canonicalServices(a)
	b = canonicalServices(b)
	left, err := canon.Hash(a)
	if err != nil {
		return false, err
	}
	right, err := canon.Hash(b)
	return left == right, err
}

func canonicalServices(set environment.Document) environment.Document {
	copy := environment.Document{Modules: make(map[string]environment.Module, len(set.Modules)), Shared: set.Shared}
	for id, module := range set.Modules {
		module.Spec.Service = module.Spec.Service.Canonical()
		copy.Modules[id] = module
	}
	return copy
}

func validateImageRegistry(doc *workloadspec.Document, host string) error {
	if host == "" || doc == nil {
		return nil
	}
	for name, container := range doc.Containers {
		if !strings.HasPrefix(container.Image, host+"/") {
			return fmt.Errorf("%w: container %s image must come from the configured Harbor registry", ErrInvalid, name)
		}
	}
	return nil
}

func usesChangedConfiguration(ctx context.Context, store persistence.Store, module environment.Module, desired configuration.Revision, appliedID string) (bool, error) {
	if desired.ID == appliedID {
		return false, nil
	}
	applied := configuration.Revision{Entries: map[string]configuration.Entry{}}
	if appliedID != "" {
		loaded, err := store.GetConfigurationRevision(ctx, appliedID)
		if err != nil {
			return false, err
		}
		applied = loaded
	}
	if e := module.Spec.Execution; e != nil {
		for _, file := range e.SecretFiles {
			key := strings.TrimSuffix(strings.TrimPrefix(file.Ref, "${context.uc12."), "}")
			if desired.Entries[key] != applied.Entries[key] {
				return true, nil
			}
		}
	}
	for _, container := range module.Spec.Containers {
		for _, value := range container.Variables {
			if !strings.HasPrefix(value, "${context.uc12.") || !strings.HasSuffix(value, "}") {
				continue
			}
			key := strings.TrimSuffix(strings.TrimPrefix(value, "${context.uc12."), "}")
			if desired.Entries[key] != applied.Entries[key] {
				return true, nil
			}
		}
	}
	return false, nil
}

func orderDrafts(drafts map[string]environment.WorkloadDraft) ([]string, error) {
	ids := make([]string, 0, len(drafts))
	for id := range drafts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	state := map[string]int{}
	ordered := []string{}
	var visit func(string) error
	visit = func(id string) error {
		if state[id] == 1 {
			return fmt.Errorf("%w: Service reference cycle", ErrInvalid)
		}
		if state[id] == 2 {
			return nil
		}
		state[id] = 1
		draft := drafts[id]
		if draft.State == environment.DraftUpsert {
			parsed, err := workloadspec.FromMap(draft.Workload)
			if err != nil {
				return err
			}
			for _, alias := range parsed.ResourceAliases() {
				resource := parsed.Resources[alias]
				if resource.Type != "service" {
					continue
				}
				target, _ := resource.Params["workload"].(string)
				if dep, exists := drafts[target]; exists && dep.State == environment.DraftUpsert {
					if err := visit(target); err != nil {
						return err
					}
				}
			}
		}
		state[id] = 2
		ordered = append(ordered, id)
		return nil
	}
	for _, id := range ids {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func sameRendering(ctx context.Context, st persistence.Store, deploymentID, workloadID string, selected resource.RenderingSelection) (bool, error) {
	if deploymentID == "" {
		return selected.DriverType == "", nil
	}
	snapshot, err := st.GetPlan(ctx, deploymentID)
	if errors.Is(err, persistence.ErrNotFound) {
		return selected.DriverType == "", nil
	}
	if err != nil {
		return false, err
	}
	selections, _ := snapshot["rendering"].(map[string]any)
	old := selections[workloadID]
	if old == nil {
		return selected.DriverType == "", nil
	}
	a, err := canon.Hash(old)
	if err != nil {
		return false, err
	}
	selectedMap, err := canon.Map(selected)
	if err != nil {
		return false, err
	}
	b, err := canon.Hash(selectedMap)
	return a == b, err
}

// OrderDrafts returns workload IDs in Service-reference dependency order; a
// target transition deploys the complete Environment in the same order.
func OrderDrafts(drafts map[string]environment.WorkloadDraft) ([]string, error) {
	return orderDrafts(drafts)
}

// Desired is the complete desired state of one Environment, planned on ONE
// read-only snapshot together with every record it was planned from, so a
// diagnostic can never mix versions of the drafts, configuration, catalog or
// module pins.
type Desired struct {
	Preview     Preview
	Application application.Application
	Environment environment.Environment
	// ConfigVersion is the desired configuration scope version (0: none yet).
	ConfigVersion int64
	Definitions   []resource.Definition
	// Final is the final desired Deployment Set document (drafts applied).
	Final environment.Document
	// Bundles are the verified module bundles behind the planned resources,
	// keyed by resource descriptor.
	Bundles map[string]tfmodule.Bundle
	// Workloads counts the final desired state (drafts on top of the applied
	// set) whether or not planning accepted it.
	Workloads int
	// PlanErr is the planner's rejection of the desired state, if any; the
	// remaining fields still describe the same snapshot.
	PlanErr error
}

// Desired plans every workload of the final desired state (drafts on top of
// the applied set, unchanged workloads included) on one snapshot. Nothing is
// written. A planner rejection is returned in PlanErr; any other failure is an
// error.
func (s *Service) Desired(ctx context.Context, appKey, envKey string) (Desired, error) {
	var out Desired
	err := s.store.ReadSnapshot(ctx, func(ctx context.Context, view persistence.Store) error {
		app, err := view.GetApplication(ctx, appKey)
		if err != nil {
			return err
		}
		env, err := view.GetEnvironment(ctx, appKey, envKey)
		if err != nil {
			return err
		}
		scope, err := view.GetConfigurationScope(ctx, appKey, envKey)
		if err != nil {
			return err
		}
		defs, _, err := catalogapp.ResolveDefinitions(ctx, view, app.OrganizationKey, appKey, envKey)
		if err != nil {
			return err
		}
		out = Desired{Application: app, Environment: env, ConfigVersion: scope.Version, Definitions: defs, Bundles: map[string]tfmodule.Bundle{}}
		workloads := map[string]bool{}
		if applied, err := view.GetDeploymentSet(ctx, env.CurrentDeploymentSetID); err == nil {
			for id := range applied.Document.Modules {
				workloads[id] = true
			}
		} else if !errors.Is(err, persistence.ErrNotFound) {
			return err
		}
		drafts, err := view.ListWorkloadDrafts(ctx, appKey, envKey)
		if err != nil {
			return err
		}
		for _, d := range drafts {
			if d.State == environment.DraftDelete {
				delete(workloads, d.WorkloadID)
				continue
			}
			workloads[d.WorkloadID] = true
		}
		out.Workloads = len(workloads)
		preview, perr := s.previewIn(ctx, view, appKey, envKey, true)
		if perr != nil {
			var staged *planning.StageError
			if errors.As(perr, &staged) || errors.Is(perr, ErrInvalid) {
				out.PlanErr = perr
				return nil
			}
			return perr
		}
		out.Preview, out.Final = preview, preview.final
		for _, change := range preview.Changes {
			for _, intent := range change.ResourceIntents {
				if intent.Module == nil {
					continue
				}
				ref := tfmodule.SourceRef{SourceID: intent.Module.SourceID, ModuleID: intent.Module.Module, Revision: intent.Module.Revision, Subdirectory: intent.Module.Subdirectory, ContentSHA256: intent.Module.ContentSHA256}
				bundle, err := view.GetModuleBundle(ctx, ref)
				if err != nil {
					if errors.Is(err, persistence.ErrNotFound) {
						continue
					}
					return err
				}
				out.Bundles[intent.Descriptor] = bundle
			}
		}
		return nil
	})
	return out, err
}
