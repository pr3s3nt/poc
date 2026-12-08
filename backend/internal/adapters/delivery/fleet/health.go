package fleet

import (
	k8s "orchestrator/internal/adapters/kubernetes"
	domain "orchestrator/internal/domain/delivery"
)

// Runtime readiness is independent of Fleet's aggregate ready flag, which also
// becomes false for a healthy but Modified release.
func objectHealth(kind string, object map[string]any) domain.Health {
	return k8s.ObjectHealth(kind, object)
}
