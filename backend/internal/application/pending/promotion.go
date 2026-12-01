package pending

import (
	"context"
	"errors"
	"regexp"
	"sort"

	"orchestrator/internal/application/workloadconfig"
	"orchestrator/internal/domain/configuration"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/planning/workloadspec"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence"
)

const CurrentStagingRelease = "current"

var pinnedImage = regexp.MustCompile(`^[^@[:space:]]+@sha256:[0-9a-f]{64}$`)
var environmentReference = regexp.MustCompile(`^\${context\.uc12\.([A-Za-z_][A-Za-z0-9_]*)\}$`)

// PromotionError carries a fixed, value-free explanation for the Console.
type PromotionError struct {
	Reason   string
	Workload string
	Detail   string
	Key      string
}

func workloadPromotionError(id, detail string) *PromotionError {
	return &PromotionError{Reason: "WORKLOAD_CONFIGURATION", Workload: id, Detail: detail}
}

func (e *PromotionError) Error() string { return "promotion: " + e.Reason }
func (e *PromotionError) Unwrap() error { return ErrInvalid }

func promotionDrafts(ctx context.Context, st persistence.Store, workloads *workloadconfig.Service, app string, target environment.Environment, production environment.DeploymentSet, config configuration.Revision, sourceID string) (ReleaseSnapshot, map[string]environment.WorkloadDraft, error) {
	if target.Key != "production" || (sourceID != CurrentStagingRelease && !ids.ValidUUID(sourceID)) {
		return ReleaseSnapshot{}, nil, &PromotionError{Reason: "INVALID_SOURCE"}
	}
	staging, err := st.GetEnvironment(ctx, app, "staging")
	if err != nil {
		return ReleaseSnapshot{}, nil, err
	}
	var op environment.Operation
	if sourceID == CurrentStagingRelease {
		ops, err := st.ListOperations(ctx, app, "staging", 100)
		if err != nil {
			return ReleaseSnapshot{}, nil, err
		}
		if staging.Busy() {
			return ReleaseSnapshot{}, nil, &PromotionError{Reason: "NO_CURRENT_RELEASE"}
		}
		for _, candidate := range ops {
			if candidate.Kind == environment.OpDeploy {
				op = candidate
				break
			}
		}
	} else {
		op, err = st.GetOperation(ctx, sourceID)
		if err != nil {
			return ReleaseSnapshot{}, nil, err
		}
	}
	if op.ApplicationKey != app || op.EnvironmentKey != staging.Key || op.Kind != environment.OpDeploy || op.Status != environment.OpSucceeded {
		return ReleaseSnapshot{}, nil, &PromotionError{Reason: "INVALID_SOURCE"}
	}
	source, err := verifyRelease(ctx, st, staging, op)
	if err != nil {
		return ReleaseSnapshot{}, nil, &PromotionError{Reason: "INVALID_SOURCE"}
	}
	if sourceID == CurrentStagingRelease && source.DeploymentSetID != staging.CurrentDeploymentSetID {
		return ReleaseSnapshot{}, nil, &PromotionError{Reason: "NO_CURRENT_RELEASE"}
	}
	if source.Delivery.CapabilitiesDigest == "" {
		// Only a release completed by verified delivery can prove the requested image.
		return ReleaseSnapshot{}, nil, &PromotionError{Reason: "INVALID_SOURCE"}
	}
	set, err := st.GetDeploymentSet(ctx, source.DeploymentSetID)
	if err != nil {
		return ReleaseSnapshot{}, nil, err
	}
	sourceConfig := configuration.Revision{}
	if source.ConfigRevisionID != "" {
		sourceConfig, err = st.GetConfigurationRevision(ctx, source.ConfigRevisionID)
		if err != nil {
			return ReleaseSnapshot{}, nil, err
		}
	}
	drafts := map[string]environment.WorkloadDraft{}
	for _, id := range set.Document.ModuleIDs() {
		module := set.Document.Modules[id]
		destination, exists := production.Document.Modules[id]
		document := set.Document
		proofs, aliases := set.LiteralProofs.ProverFor(id), set.ResourceAliases[id]
		if exists {
			// Production owns its dependency graph, runtime settings and bindings.
			document = production.Document
			proofs, aliases = production.LiteralProofs.ProverFor(id), production.ResourceAliases[id]
		}
		merged, err := promotionModule(id, module, destination, exists, sourceConfig, config, document)
		if err != nil {
			return ReleaseSnapshot{}, nil, err
		}
		if !exists {
			proofs = nil // A new workload must use references for environment values.
		}
		raw, err := workloadconfig.ReconstructWorkloadProven(id, merged, document, proofs, aliases)
		if err != nil {
			if errors.Is(err, workloadconfig.ErrUnprovenLiteral) {
				return ReleaseSnapshot{}, nil, workloadPromotionError(id, "VARIABLE")
			}
			return ReleaseSnapshot{}, nil, workloadPromotionError(id, "REFERENCES")
		}
		raw, _, err = workloads.ResolveDefaults(ctx, app, target.Key, raw)
		if err != nil {
			return ReleaseSnapshot{}, nil, workloadPromotionError(id, "DEFAULTS")
		}
		drafts[id] = environment.WorkloadDraft{ApplicationKey: app, EnvironmentKey: target.Key, WorkloadID: id, State: environment.DraftUpsert, Workload: raw}
	}
	for id := range production.Document.Modules {
		if _, exists := drafts[id]; !exists {
			drafts[id] = environment.WorkloadDraft{ApplicationKey: app, EnvironmentKey: target.Key, WorkloadID: id, State: environment.DraftDelete}
		}
	}
	return source, drafts, nil
}

func promotionModule(id string, source, target environment.Module, exists bool, sourceConfig, targetConfig configuration.Revision, document environment.Document) (environment.Module, error) {
	result := source
	if exists {
		if source.WorkloadClass() != target.WorkloadClass() {
			return environment.Module{}, workloadPromotionError(id, "CLASS")
		}
		result = target
	} else {
		// Explicit resource parameters may contain environment-specific identities.
		for _, resources := range []map[string]environment.ResourceEntry{source.Externals, document.Shared} {
			for _, entry := range resources {
				if len(entry.Params) != 0 {
					return environment.Module{}, workloadPromotionError(id, "RESOURCE_PARAMS")
				}
			}
		}
		result.Spec.Replicas = nil
		result.Annotations = nil
		if execution := source.Spec.Execution.Clone(); execution != nil {
			switch {
			case len(execution.Inputs) != 0:
				return environment.Module{}, workloadPromotionError(id, "INPUTS")
			case execution.ServiceAccountName != "":
				return environment.Module{}, workloadPromotionError(id, "SERVICE_ACCOUNT")
			case len(execution.Volumes) != 0:
				return environment.Module{}, workloadPromotionError(id, "VOLUMES")
			case len(execution.VolumeClaimTemplates) != 0:
				return environment.Module{}, workloadPromotionError(id, "CLAIMS")
			}
			execution.TemplateDefaults = nil
			result.Spec.Execution = execution
		}
	}
	validateKey := func(value string) error {
		if key := environmentReference.FindStringSubmatch(value); key != nil {
			from, sourceOK := sourceConfig.Entries[key[1]]
			to, targetOK := targetConfig.Entries[key[1]]
			if !targetOK || (sourceOK && from.Kind != to.Kind) {
				return &PromotionError{Reason: "PRODUCTION_CONFIGURATION", Key: key[1]}
			}
		}
		return nil
	}
	result.Spec.Containers = make(map[string]environment.Container, len(source.Spec.Containers))
	for name, container := range source.Spec.Containers {
		if !pinnedImage.MatchString(container.Image) {
			return environment.Module{}, &PromotionError{Reason: "IMAGE_DIGEST_REQUIRED"}
		}
		if previous, ok := target.Spec.Containers[name]; ok {
			vars := make(map[string]string, len(previous.Variables)+len(container.Variables))
			for k, v := range previous.Variables {
				vars[k] = v
			}
			for k, v := range container.Variables {
				if _, ok := vars[k]; !ok {
					if environmentReference.FindStringSubmatch(v) == nil {
						return environment.Module{}, workloadPromotionError(id, "VARIABLE")
					}
					vars[k] = v
				}
			}
			container.Variables = vars
			container.VariableOrder = previous.VariableOrder
			container.Resources = previous.Resources
			container.SecurityContext = previous.SecurityContext
		} else {
			container.Resources = nil
			container.SecurityContext = nil
		}
		for _, v := range container.Variables {
			if err := validateKey(v); err != nil {
				return environment.Module{}, err
			}
		}
		result.Spec.Containers[name] = container
	}
	if result.Spec.Execution != nil {
		for _, file := range result.Spec.Execution.SecretFiles {
			if err := validateKey(file.Ref); err != nil {
				return environment.Module{}, err
			}
		}
	}
	return result, nil
}

// promotionDraftView lets the import validator see service dependencies in the
// same release. The overlay is read-only and scoped to Production.
type promotionDraftView struct {
	persistence.Store
	drafts map[string]environment.WorkloadDraft
}

func (v promotionDraftView) GetWorkloadDraft(ctx context.Context, app, env, workload string) (environment.WorkloadDraft, error) {
	if draft, ok := v.drafts[workload]; ok && draft.ApplicationKey == app && draft.EnvironmentKey == env {
		return draft, nil
	}
	return v.Store.GetWorkloadDraft(ctx, app, env, workload)
}

func promotionImages(before, after *workloadspec.Document) []PromotionImage {
	images := map[string]PromotionImage{}
	if before != nil {
		for name, container := range before.Containers {
			images[name] = PromotionImage{Container: name, Before: container.Image}
		}
	}
	if after != nil {
		for name, container := range after.Containers {
			image := images[name]
			image.Container, image.After = name, container.Image
			images[name] = image
		}
	}
	out := make([]PromotionImage, 0, len(images))
	for _, image := range images {
		out = append(out, image)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Container < out[j].Container })
	return out
}
