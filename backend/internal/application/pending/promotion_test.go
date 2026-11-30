package pending

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"orchestrator/internal/domain/configuration"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/resource"
)

func TestPromotionUsesProductionConfiguration(t *testing.T) {
	digest := "registry.example/worker@sha256:" + strings.Repeat("a", 64)
	staging := environment.Module{Spec: environment.ModuleSpec{
		Containers: map[string]environment.Container{"worker": {
			Image: digest,
			Variables: map[string]string{
				"QUEUE": "${context.uc12.EMAIL_QUEUE}",
				"TOKEN": "${context.uc12.EMAIL_TOKEN}",
			},
		}},
	}}
	source := configuration.Revision{Entries: map[string]configuration.Entry{
		"EMAIL_QUEUE": {Kind: configuration.Variable, Value: "emails-staging"},
		"EMAIL_TOKEN": {Kind: configuration.Secret, ValueRef: "staging-only"},
	}}
	production := configuration.Revision{Entries: map[string]configuration.Entry{
		"EMAIL_QUEUE": {Kind: configuration.Variable, Value: "emails-prod"},
	}}
	inputs := promotionConfiguration{revision: production, problems: map[string]struct{}{}}
	_, err := promotionModule(staging, environment.Module{}, false, source, &inputs)
	if err == nil {
		err = inputs.err()
	}
	var configError *PromotionError
	if !errors.As(err, &configError) || configError.Reason != "PRODUCTION_INPUTS_REQUIRED" || !slices.Equal(configError.References, []string{"EMAIL_TOKEN"}) {
		t.Fatalf("missing configuration: %v", err)
	}
	production.Entries["EMAIL_TOKEN"] = configuration.Entry{Kind: configuration.Secret, ValueRef: "prod-only"}
	clear(inputs.problems)
	merged, err := promotionModule(staging, environment.Module{}, false, source, &inputs)
	if err != nil {
		t.Fatal(err)
	}
	image := merged.Spec.Containers["worker"]
	if image.Image != digest || image.Variables["QUEUE"] != "${context.uc12.EMAIL_QUEUE}" || image.Variables["TOKEN"] != "${context.uc12.EMAIL_TOKEN}" {
		t.Fatalf("promotion must retain the image pin and value-free references: %+v", image)
	}
	container := staging.Spec.Containers["worker"]
	container.Image = "registry.example/worker:latest"
	staging.Spec.Containers["worker"] = container
	_, err = promotionModule(staging, environment.Module{}, false, source, &inputs)
	if !errors.As(err, &configError) || configError.Reason != "IMAGE_DIGEST_REQUIRED" {
		t.Fatalf("mutable tag was accepted: %v", err)
	}
}

func TestPromotionReplacesStagingResourceParametersAndLiterals(t *testing.T) {
	staging := environment.Module{
		Externals: map[string]environment.ResourceEntry{
			"db":     {Type: "postgres", Params: map[string]any{"database": "staging_db"}},
			"public": {Type: "endpoint", Params: map[string]any{"name": "staging", "port": "http"}},
		},
		Spec: environment.ModuleSpec{Containers: map[string]environment.Container{"main": {
			Image:     "registry.example/keycloak@sha256:" + strings.Repeat("a", 64),
			Variables: map[string]string{"KC_HOSTNAME": "staging.example"},
		}}},
	}
	const key = "PROMOTION_keycloak_RESOURCES"
	inputs := promotionConfiguration{
		revision: configuration.Revision{Entries: map[string]configuration.Entry{}},
		types: map[string]resource.Type{
			"postgres": {Key: "postgres", Inputs: []resource.InputField{{Name: "database", Type: "string", Required: true}}},
			"endpoint": {Key: "endpoint", Inputs: []resource.InputField{{Name: "name", Type: "string", Required: true}, {Name: "port", Type: "string", Required: true}}},
		},
		problems: map[string]struct{}{},
	}
	candidate := staging
	candidate.Externals = inputs.resources(key, staging.Externals)
	if _, err := promotionModule(candidate, environment.Module{}, false, configuration.Revision{}, &inputs); err != nil {
		t.Fatal(err)
	}
	var failure *PromotionError
	if !errors.As(inputs.err(), &failure) || !slices.Equal(failure.References, []string{"KC_HOSTNAME", key + ".db", key + ".public"}) {
		t.Fatalf("missing inputs = %+v", failure)
	}
	clear(inputs.problems)
	inputs.revision.Entries["KC_HOSTNAME"] = configuration.Entry{Kind: configuration.Variable, Value: "production.example"}
	inputs.revision.Entries[key] = configuration.Entry{Kind: configuration.Variable, Value: `{"db":{"database":"production_db"},"public":{"name":"production","port":"http"}}`}
	candidate.Externals = inputs.resources(key, staging.Externals)
	result, err := promotionModule(candidate, environment.Module{}, false, configuration.Revision{}, &inputs)
	if err != nil || inputs.err() != nil {
		t.Fatalf("valid Production inputs refused: %v %v", err, inputs.err())
	}
	if result.Externals["db"].Params["database"] != "production_db" || result.Externals["public"].Params["name"] != "production" ||
		result.Spec.Containers["main"].Variables["KC_HOSTNAME"] != "${context.uc12.KC_HOSTNAME}" ||
		staging.Externals["db"].Params["database"] != "staging_db" {
		t.Fatal("promotion did not isolate Production parameters from Staging")
	}
	clear(inputs.problems)
	inputs.revision.Entries[key] = configuration.Entry{Kind: configuration.Variable, Value: `{"db":{"database":42},"public":{"name":"${context.uc12.SECRET}","port":"http"}}`}
	inputs.resources(key, staging.Externals)
	if !errors.As(inputs.err(), &failure) || !slices.Equal(failure.References, []string{key + ".db.database", key + ".public.name"}) {
		t.Fatalf("invalid inputs = %+v", failure)
	}
}

func TestPromotionRejectsInvalidComputeInputs(t *testing.T) {
	const key = "PROMOTION_worker_COMPUTE"
	tests := []struct{ label, value, field string }{
		{"invalid quantity", `{"main":{"limits":{"memory":"lots"}}}`, key + ".main"},
		{"limit below request", `{"main":{"requests":{"memory":"2Gi"},"limits":{"memory":"512Mi"}}}`, key + ".main"},
		{"unknown container", `{"other":{"limits":{"memory":"2Gi"}}}`, key + ".other"},
		{"unknown field", `{"main":{"limits":{"mem":"2Gi"}}}`, key},
		{"trailing document", `{"main":{"limits":{"memory":"2Gi"}}} {}`, key},
	}
	for _, test := range tests {
		t.Run(test.label, func(t *testing.T) {
			inputs := promotionConfiguration{
				revision: configuration.Revision{Entries: map[string]configuration.Entry{key: {
					Kind: configuration.Variable, Value: test.value,
				}}},
				problems: map[string]struct{}{},
			}
			containers := map[string]environment.Container{"main": {}}
			inputs.compute(key, containers)
			var failure *PromotionError
			if !errors.As(inputs.err(), &failure) || !slices.Equal(failure.References, []string{test.field}) {
				t.Fatalf("incorrect compute diagnostics: %+v", failure)
			}
			if containers["main"].Resources != nil {
				t.Fatal("invalid override changed candidate resources")
			}
		})
	}
}
