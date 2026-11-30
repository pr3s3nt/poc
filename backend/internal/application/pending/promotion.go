package pending

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"

	"orchestrator/internal/domain/resource"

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
var environmentKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type PromotionError struct {
	Reason     string
	References []string
}

func (e *PromotionError) Error() string { return "promotion: " + e.Reason }
func (e *PromotionError) Unwrap() error { return ErrInvalid }

func promotionDrafts(ctx context.Context, st persistence.Store, workloads *workloadconfig.Service, app string, target environment.Environment, production environment.DeploymentSet, config configuration.Revision, types map[string]resource.Type, sourceID string) (ReleaseSnapshot, map[string]environment.WorkloadDraft, error) {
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
	inputs := promotionConfiguration{revision: config, types: types, problems: map[string]struct{}{}}
	var shared map[string]environment.ResourceEntry
	sharedChecked := false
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
		if !exists {
			if !sharedChecked {
				shared = inputs.resources(sharedPromotionResources, set.Document.Shared)
				sharedChecked = true
			}
			document.Shared = shared
			resourceKey := "PROMOTION_" + strings.ReplaceAll(id, "-", "_") + "_RESOURCES"
			module.Externals = inputs.resources(resourceKey, module.Externals)
		}
		merged, err := promotionModule(module, destination, exists, sourceConfig, &inputs)
		if err != nil {
			return ReleaseSnapshot{}, nil, err
		}
		computeKey := "PROMOTION_" + strings.ReplaceAll(id, "-", "_") + "_COMPUTE"
		inputs.compute(computeKey, merged.Spec.Containers)
		if len(inputs.problems) != 0 {
			continue
		}
		if !exists {
			proofs = nil // A new workload must use references for environment values.
		}
		raw, err := workloadconfig.ReconstructWorkloadProven(id, merged, document, proofs, aliases)
		if err != nil {
			return ReleaseSnapshot{}, nil, &PromotionError{Reason: "WORKLOAD_CONFIGURATION"}
		}
		raw, _, err = workloads.ResolveDefaults(ctx, app, target.Key, raw)
		if err != nil {
			if _, configured := config.Entries[computeKey]; configured && errors.Is(err, environment.ErrExecution) {
				inputs.require(computeKey)
				continue
			}
			return ReleaseSnapshot{}, nil, &PromotionError{Reason: "WORKLOAD_CONFIGURATION"}
		}
		drafts[id] = environment.WorkloadDraft{ApplicationKey: app, EnvironmentKey: target.Key, WorkloadID: id, State: environment.DraftUpsert, Workload: raw}
	}
	if err := inputs.err(); err != nil {
		return ReleaseSnapshot{}, nil, err
	}
	for id := range production.Document.Modules {
		if _, exists := drafts[id]; !exists {
			drafts[id] = environment.WorkloadDraft{ApplicationKey: app, EnvironmentKey: target.Key, WorkloadID: id, State: environment.DraftDelete}
		}
	}
	return source, drafts, nil
}

func promotionModule(source, target environment.Module, exists bool, sourceConfig configuration.Revision, inputs *promotionConfiguration) (environment.Module, error) {
	result := source
	if exists {
		if source.WorkloadClass() != target.WorkloadClass() {
			return environment.Module{}, &PromotionError{Reason: "WORKLOAD_CONFIGURATION"}
		}
		result = target
	} else {
		result.Spec.Replicas = nil
		result.Annotations = nil
		if execution := source.Spec.Execution.Clone(); execution != nil {
			if len(execution.Inputs) != 0 || execution.ServiceAccountName != "" || len(execution.Volumes) != 0 || len(execution.VolumeClaimTemplates) != 0 {
				return environment.Module{}, &PromotionError{Reason: "WORKLOAD_CONFIGURATION"}
			}
			execution.TemplateDefaults = nil
			result.Spec.Execution = execution
		}
	}
	validateReference := func(value string, fromSource bool) {
		key := environmentReference.FindStringSubmatch(value)
		if key == nil {
			return
		}
		from, sourceOK := sourceConfig.Entries[key[1]]
		to, targetOK := inputs.revision.Entries[key[1]]
		if !targetOK || (fromSource && sourceOK && from.Kind != to.Kind) {
			inputs.require(key[1])
		}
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
				validateReference(v, false)
			}
			for k, v := range container.Variables {
				if _, ok := vars[k]; !ok {
					if !strings.Contains(v, "${") {
						v = inputs.replaceLiteral(k)
					} else if environmentReference.MatchString(v) {
						validateReference(v, true)
					} else {
						return environment.Module{}, &PromotionError{Reason: "WORKLOAD_CONFIGURATION"}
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
			vars := make(map[string]string, len(container.Variables))
			for k, v := range container.Variables {
				if !strings.Contains(v, "${") || strings.HasPrefix(v, "$${") {
					v = inputs.replaceLiteral(k)
				} else {
					validateReference(v, true)
				}
				vars[k] = v
			}
			container.Variables = vars
		}
		result.Spec.Containers[name] = container
	}
	if result.Spec.Execution != nil {
		for _, file := range result.Spec.Execution.SecretFiles {
			validateReference(file.Ref, !exists)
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
