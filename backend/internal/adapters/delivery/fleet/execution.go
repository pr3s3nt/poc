package fleet

import (
	"context"
	"encoding/json"

	"orchestrator/internal/adapters/delivery/artifact"
	"orchestrator/internal/ports/execution"

	"gopkg.in/yaml.v3"
)


func (p *Provider) ExportArtifact(_ context.Context, raw []byte) ([]execution.Manifest, error) {
	var pkg Package
	if json.Unmarshal(raw, &pkg) != nil {
		return nil, ErrConfig
	}
	objects := []map[string]any{}
	for name, body := range pkg.Publication.Files {
		if name == "fleet.yaml" {
			continue
		}
		var obj map[string]any
		if yaml.Unmarshal(body, &obj) != nil {
			return nil, ErrConfig
		}
		objects = append(objects, obj)
	}
	return artifact.Export(objects)
}
