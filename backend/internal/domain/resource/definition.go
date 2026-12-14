package resource

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DriverType selects the executor adapter used to provision a resource.
type DriverType string

// Driver types supported by the MVP.
const (
	DriverTerraform       DriverType = "terraform"
	DriverKubernetes      DriverType = "kubernetes"
	DriverExistingCluster DriverType = "existing-cluster"
	DriverEcho            DriverType = "echo"
	DriverTemplate        DriverType = "template"
	DriverEndpoint        DriverType = "endpoint"
	DriverExistingGateway DriverType = "existing-gateway"
)

// MatchContext carries the values a Matching Criterion is evaluated against.
// The five fields are the Humanitec matching contract (UC-03 BR-06).
type MatchContext struct {
	EnvironmentType string
	ApplicationID   string
	EnvironmentID   string
	ResourceID      string
	Class           string
}

// CriteriaWeights is the fixed specificity table of UC-03 BR-06.
var CriteriaWeights = map[string]int{
	"env_type": 1,
	"app_id":   2,
	"env_id":   4,
	"res_id":   8,
	"class":    16,
}

// Criterion is one Matching Criterion of a Resource Definition (UC-03).
type Criterion struct {
	EnvironmentType string `json:"env_type,omitempty"`
	ApplicationID   string `json:"app_id,omitempty"`
	EnvironmentID   string `json:"env_id,omitempty"`
	ResourceID      string `json:"res_id,omitempty"`
	Class           string `json:"class,omitempty"`
}

func (c Criterion) fields() [][2]string {
	return [][2]string{
		{c.EnvironmentType, "env_type"},
		{c.ApplicationID, "app_id"},
		{c.EnvironmentID, "env_id"},
		{c.ResourceID, "res_id"},
		{c.Class, "class"},
	}
}

// Specificity is the sum of the weights of every declared field.
func (c Criterion) Specificity() int {
	score := 0
	for _, f := range c.fields() {
		if f[0] != "" {
			score += CriteriaWeights[f[1]]
		}
	}
	return score
}

// Matches reports whether every declared criterion field equals the context value.
func (c Criterion) Matches(ctx MatchContext) bool {
	pairs := [][2]string{
		{c.EnvironmentType, ctx.EnvironmentType},
		{c.ApplicationID, ctx.ApplicationID},
		{c.EnvironmentID, ctx.EnvironmentID},
		{c.ResourceID, ctx.ResourceID},
		{c.Class, ctx.Class},
	}
	for _, p := range pairs {
		if p[0] != "" && p[0] != p[1] {
			return false
		}
	}
	return true
}

// ProvisionRule is one `provision` entry of a Resource Definition. The map key
// is the descriptor of the co-provisioned resource, written as
// `TYPE[.CLASS][#ID]`, where a missing or `@` segment is inherited from the
// node that owns the rule (UC-06 BR-08).
type ProvisionRule struct {
	IsDependent     bool           `json:"is_dependent,omitempty"`
	MatchDependents bool           `json:"match_dependents,omitempty"`
	Params          map[string]any `json:"params,omitempty"`
}

// Definition is a Resource Definition: how a Resource Type is implemented (UC-03).
//
// Key is the immutable technical ID, Name the editable display text. Version is
// the positive compare-and-set counter of UC-03 V02-06. DriverAccount is the
// key of the scoped Driver Account (Connection) that supplies cloud identity
// when the driver needs one; it is never inferred from the Environment.
type Definition struct {
	RenderPin       *TemplateSource          `json:"renderPin,omitempty"`
	RevisionID      string                   `json:"revisionId,omitempty"`
	Key             string                   `json:"key"`
	Name            string                   `json:"name"`
	ResourceTypeKey string                   `json:"resourceType"`
	DriverType      DriverType               `json:"driverType"`
	DriverAccount   string                   `json:"driverAccount,omitempty"`
	DriverInputs    map[string]any           `json:"driverInputs,omitempty"`
	Provision       map[string]ProvisionRule `json:"provision,omitempty"`
	Criteria        []Criterion              `json:"criteria"`
	SourceFingerpr  string                   `json:"sourceFingerprint,omitempty"`
	Version         int64                    `json:"version"`
}

// MaxDefinitionNameLength bounds the display Name of a Definition.
const MaxDefinitionNameLength = 253

// ValidateName reports why a display Name is unusable: it must be non-empty
// after trimming, at most MaxDefinitionNameLength characters and free of
// control characters (UC-03 V02-01).
func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is empty")
	}
	if utf8.RuneCountInString(name) > MaxDefinitionNameLength {
		return fmt.Errorf("name is longer than %d characters", MaxDefinitionNameLength)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("name contains a control character")
		}
	}
	return nil
}

// DriverValues returns `driverInputs.values`, the Humanitec container for the
// Terraform source and variables.
func (d Definition) DriverValues() map[string]any {
	values, _ := d.DriverInputs["values"].(map[string]any)
	if values == nil {
		return map[string]any{}
	}
	return values
}

// Source returns `driverInputs.values.source`.
func (d Definition) Source() map[string]any {
	source, _ := d.DriverValues()["source"].(map[string]any)
	if source == nil {
		return map[string]any{}
	}
	return source
}

// Variables returns `driverInputs.values.variables`.
func (d Definition) Variables() map[string]any {
	variables, _ := d.DriverValues()["variables"].(map[string]any)
	if variables == nil {
		return map[string]any{}
	}
	return variables
}

// RequiredAddons parses `driverInputs.values.requiredAddons` of an
// existing-cluster Definition: catalog add-on keys that must be READY on the
// cluster before a Preview may deploy to it (UC-19 BR-07).
func RequiredAddons(v any) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("requiredAddons must be a list of add-on keys")
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		key, ok := item.(string)
		if !ok || !addonKey.MatchString(key) || slices.Contains(out, key) {
			return nil, fmt.Errorf("requiredAddons must list distinct add-on keys")
		}
		out = append(out, key)
	}
	return out, nil
}

var addonKey = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// RequiredAddons returns the add-ons an existing-cluster Definition requires.
func (d Definition) RequiredAddons() []string {
	if d.DriverType != DriverExistingCluster {
		return nil
	}
	out, _ := RequiredAddons(d.DriverValues()["requiredAddons"])
	return out
}

// BestCriterion returns the highest scoring criterion that matches the context.
func (d Definition) BestCriterion(ctx MatchContext) (Criterion, int, bool) {
	best, score, found := Criterion{}, -1, false
	for _, c := range d.Criteria {
		if !c.Matches(ctx) {
			continue
		}
		if s := c.Specificity(); s > score {
			best, score, found = c, s, true
		}
	}
	return best, score, found
}

// Validate reports structural problems in a Resource Definition.
func (d Definition) Validate() error {
	if d.Key == "" {
		return fmt.Errorf("resource: definition key is empty")
	}
	if d.ResourceTypeKey == "" {
		return fmt.Errorf("resource: definition %q has no resource type", d.Key)
	}
	if err := ValidateName(d.Name); err != nil {
		return fmt.Errorf("resource: definition %q: %v", d.Key, err)
	}
	if d.Version < 1 {
		return fmt.Errorf("resource: definition %q has no positive version", d.Key)
	}
	switch d.DriverType {
	case DriverTerraform, DriverKubernetes, DriverExistingCluster, DriverEcho, DriverTemplate, DriverEndpoint, DriverExistingGateway:
	default:
		return fmt.Errorf("resource: definition %q has unknown driver %q", d.Key, d.DriverType)
	}
	if len(d.Criteria) == 0 {
		return fmt.Errorf("resource: definition %q has no matching criteria", d.Key)
	}
	for key := range d.Provision {
		if key == "" {
			return fmt.Errorf("resource: definition %q has an empty provision key", d.Key)
		}
	}
	return nil
}

// SortDefinitions orders definitions by key so planning stays deterministic.
func SortDefinitions(defs []Definition) {
	sort.Slice(defs, func(i, j int) bool { return defs[i].Key < defs[j].Key })
}
