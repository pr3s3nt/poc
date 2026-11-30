package pending

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"orchestrator/internal/domain/configuration"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/resource"
)

const sharedPromotionResources = "PROMOTION_SHARED_RESOURCES"

type promotionConfiguration struct {
	revision configuration.Revision
	types    map[string]resource.Type
	problems map[string]struct{}
}

func (p *promotionConfiguration) require(key string) {
	p.problems[key] = struct{}{}
}

func (p *promotionConfiguration) err() error {
	if len(p.problems) == 0 {
		return nil
	}
	references := slices.Sorted(maps.Keys(p.problems))
	return &PromotionError{Reason: "PRODUCTION_INPUTS_REQUIRED", References: references}
}

func (p *promotionConfiguration) resources(key string, source map[string]environment.ResourceEntry) map[string]environment.ResourceEntry {
	out := maps.Clone(source)
	var overrides map[string]map[string]any
	entry := p.revision.Entries[key]
	valid := entry.Kind == configuration.Variable && json.Unmarshal([]byte(entry.Value), &overrides) == nil
	for alias, spec := range source {
		if len(spec.Params) == 0 {
			continue
		}
		params := overrides[alias]
		typ := p.types[spec.Type]
		if !valid || params == nil || typ.Key == "" {
			p.require(key + "." + alias)
			continue
		}
		for field := range spec.Params {
			if _, ok := params[field]; !ok {
				p.require(key + "." + alias + "." + field)
			}
		}
		for field, value := range params {
			input, ok := typ.Input(field)
			if !ok || value == nil || input.CheckValue(value) != nil || containsPromotionExpression(value) {
				p.require(key + "." + alias + "." + field)
			}
		}
		for _, input := range typ.Inputs {
			if _, ok := params[input.Name]; input.Required && !ok {
				p.require(key + "." + alias + "." + input.Name)
			}
		}
		spec.Params = params
		out[alias] = spec
	}
	return out
}

func containsPromotionExpression(value any) bool {
	switch typed := value.(type) {
	case string:
		return strings.Contains(typed, "${")
	case []any:
		return slices.ContainsFunc(typed, containsPromotionExpression)
	case map[string]any:
		for _, child := range typed {
			if containsPromotionExpression(child) {
				return true
			}
		}
	}
	return false
}

func (p *promotionConfiguration) replaceLiteral(key string) string {
	if !environmentKey.MatchString(key) {
		p.require("variables." + key)
		return ""
	}
	if _, ok := p.revision.Entries[key]; !ok {
		p.require(key)
	}
	return fmt.Sprintf("${context.uc12.%s}", key)
}

func (p *promotionConfiguration) compute(key string, containers map[string]environment.Container) {
	entry, ok := p.revision.Entries[key]
	if !ok {
		return
	}
	var overrides map[string]*environment.ContainerResourceRequirements
	decoder := json.NewDecoder(strings.NewReader(entry.Value))
	decoder.DisallowUnknownFields()
	if entry.Kind != configuration.Variable || decoder.Decode(&overrides) != nil || len(overrides) == 0 || decoder.Decode(new(any)) != io.EOF {
		p.require(key)
		return
	}
	for name, resources := range overrides {
		container, exists := containers[name]
		if !exists || resources == nil || (resources.Requests == nil && resources.Limits == nil) {
			p.require(key + "." + name)
			continue
		}
		result := container.Resources.Clone()
		if result == nil {
			result = &environment.ContainerResourceRequirements{}
		}
		result.Requests = mergeCompute(result.Requests, resources.Requests)
		result.Limits = mergeCompute(result.Limits, resources.Limits)
		if err := result.ValidateComputePolicy(); err != nil {
			p.require(key + "." + name)
			continue
		}
		container.Resources = result
		containers[name] = container
	}
}

func mergeCompute(base, override *environment.ComputeResources) *environment.ComputeResources {
	if override == nil {
		return base
	}
	result := *override
	if base != nil {
		if result.CPU == "" {
			result.CPU = base.CPU
		}
		if result.Memory == "" {
			result.Memory = base.Memory
		}
	}
	return &result
}
