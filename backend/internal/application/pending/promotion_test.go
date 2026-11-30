package pending

import (
	"errors"
	"strings"
	"testing"

	"orchestrator/internal/domain/configuration"
	"orchestrator/internal/domain/environment"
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
	_, err := promotionModule(staging, environment.Module{}, false, source, production, environment.NewDocument())
	var configError *PromotionError
	if !errors.As(err, &configError) || configError.Reason != "PRODUCTION_CONFIGURATION" || configError.Key != "EMAIL_TOKEN" {
		t.Fatalf("missing configuration: %v", err)
	}
	production.Entries["EMAIL_TOKEN"] = configuration.Entry{Kind: configuration.Secret, ValueRef: "prod-only"}
	merged, err := promotionModule(staging, environment.Module{}, false, source, production, environment.NewDocument())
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
	_, err = promotionModule(staging, environment.Module{}, false, source, production, environment.NewDocument())
	if !errors.As(err, &configError) || configError.Reason != "IMAGE_DIGEST_REQUIRED" {
		t.Fatalf("mutable tag was accepted: %v", err)
	}
}
