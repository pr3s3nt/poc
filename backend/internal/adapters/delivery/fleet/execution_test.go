package fleet

import (
	"errors"
	domain "orchestrator/internal/domain/delivery"
	"orchestrator/internal/ports/execution"
	"testing"
)

// ADR-045 §5: Fleet packages never contain a Job, in any phase.
func TestPackageRefusesJobs(t *testing.T) {
	job := configMap()
	job.APIVersion = "batch/v1"
	job.Kind = "Job"
	job.Object["apiVersion"] = job.APIVersion
	job.Object["kind"] = job.Kind
	delete(job.Object, "data")
	job.Object["spec"] = map[string]any{"template": map[string]any{"spec": map[string]any{"restartPolicy": "Never", "containers": []any{map[string]any{"name": "work", "image": "example:v1"}}}}}
	for _, phase := range []domain.Phase{domain.Job, domain.Prerequisite} {
		i := packageIntent()
		i.Revision.Phase = phase
		if _, err := PackageUnit(i, []execution.Manifest{job}); !errors.Is(err, domain.ErrJobUnsupported) {
			t.Fatalf("%s: Job admitted: %v", phase, err)
		}
	}
	i := packageIntent()
	i.Revision.Phase = domain.Job
	if _, err := PackageUnit(i, []execution.Manifest{configMap()}); !errors.Is(err, domain.ErrJobUnsupported) {
		t.Fatalf("Job phase admitted: %v", err)
	}
}
