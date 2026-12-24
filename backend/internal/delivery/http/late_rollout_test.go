package http

import (
	"testing"
	"time"

	appsvc "orchestrator/internal/application/deployment"
	deliverydomain "orchestrator/internal/domain/delivery"
	"orchestrator/internal/domain/deployment"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/ports/persistence"
)

// UC-06 CD-12: only fresh, complete evidence after the failure marks it.
func TestNowServingNeedsLaterEvidenceOfTheFailedRevision(t *testing.T) {
	now := time.Now().UTC()
	finished := now.Add(-time.Minute)
	env := environment.Environment{ID: "env", TargetGeneration: 1}
	op := environment.Operation{Kind: environment.OpDeploy, Status: environment.OpFailed, StartedAt: now.Add(-6 * time.Minute)}
	failed := deployment.Deployment{EnvironmentID: "env", TargetGeneration: 1, WorkloadID: "api", Status: deployment.StatusFailed,
		FailureReason: appsvc.FailureRolloutNotReady, StartedAt: now.Add(-5 * time.Minute), FinishedAt: &finished}
	running := deliverydomain.Observation{IntendedRevision: "r2", ObservedRevision: "r2", Complete: true,
		Sync: deliverydomain.InSync, Health: deliverydomain.Healthy, ObservedAt: now.Add(-time.Second)}
	row := func(workload string, change func(*deliverydomain.Observation)) persistence.DeliveryObservation {
		observed := running
		if change != nil {
			change(&observed)
		}
		return persistence.DeliveryObservation{WorkloadID: workload, Observation: observed}
	}
	for name, tc := range map[string]struct {
		deployment func(*deployment.Deployment)
		rows       []persistence.DeliveryObservation
		want       bool
	}{
		"own unit running":            {nil, []persistence.DeliveryObservation{row("api", nil)}, true},
		"environment release running": {nil, []persistence.DeliveryObservation{row(deliverydomain.EnvironmentWorkload, nil)}, true},
		"no observation":              {nil, nil, false},
		"another workload":            {nil, []persistence.DeliveryObservation{row("web", nil)}, false},
		"one unit not running": {nil, []persistence.DeliveryObservation{row("api", nil),
			row("api", func(o *deliverydomain.Observation) { o.Health = deliverydomain.Progressing })}, false},
		"other revision":          {nil, []persistence.DeliveryObservation{row("api", func(o *deliverydomain.Observation) { o.ObservedRevision = "r1" })}, false},
		"seen before the failure": {nil, []persistence.DeliveryObservation{row("api", func(o *deliverydomain.Observation) { o.ObservedAt = finished.Add(-time.Second) })}, false},
		"earlier operation":       {func(d *deployment.Deployment) { d.StartedAt = op.StartedAt.Add(-time.Hour) }, []persistence.DeliveryObservation{row("api", nil)}, false},
		"never published":         {func(d *deployment.Deployment) { d.FailureReason = appsvc.FailureRuntime }, []persistence.DeliveryObservation{row("api", nil)}, false},
		"earlier target":          {func(d *deployment.Deployment) { d.TargetGeneration = 0 }, []persistence.DeliveryObservation{row("api", nil)}, false},
	} {
		d := failed
		if tc.deployment != nil {
			tc.deployment(&d)
		}
		list := []deployment.Deployment{d}
		applyNowServing(list, op, env, tc.rows, now)
		if list[0].NowServing != tc.want || list[0].Status != deployment.StatusFailed {
			t.Errorf("%s: nowServing=%v status=%s", name, list[0].NowServing, list[0].Status)
		}
	}
}
