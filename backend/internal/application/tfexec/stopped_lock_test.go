package tfexec_test

import (
	"context"
	"testing"

	"orchestrator/internal/domain/environment"
	"orchestrator/internal/ports/persistence"
	"orchestrator/internal/ports/terraformexec"
)

// leaveLock simulates a Terraform process that took its state lock and died
// (killed, or crashed when the host ran out of processes) without UNLOCK.
func leaveLock(h *harness, op environment.Operation, lockID string) {
	h.t.Helper()
	inst, ok := h.instance(context.Background(), defaultDescriptor, defaultScope())
	if !ok {
		h.t.Fatal("instance not registered before plan")
	}
	h.exec(`INSERT INTO terraform_state_locks(resource_instance_id,lock_id,environment_operation_id,owner,fencing_generation,lock_metadata,acquired_at,heartbeat_at,deadline) VALUES($1::uuid,$2,$3::uuid,$4,$5,'{}',now(),now(),now()+interval '1 hour')`,
		inst.ID, lockID, op.ID, op.Owner, op.Fence)
}

// TestRetryIsNotBlockedByTheStoppedInvocationsLock covers issue #121: the
// first plan died holding its lock; the retry used to fail with the state
// backend refusing a new lock of the same run.
func TestRetryIsNotBlockedByTheStoppedInvocationsLock(t *testing.T) {
	h := newHarness(t)
	ctx, op := h.claim("proc-a")
	planCalls := 0
	h.runner.onPlan = func(plan terraformexec.Plan, mode terraformexec.PlanMode) (terraformexec.Plan, error) {
		planCalls++
		if planCalls == 1 {
			leaveLock(h, op, "crashed-plan")
			return terraformexec.Plan{}, &terraformexec.StepError{Step: "plan", Class: terraformexec.ClassTransient, Outcome: terraformexec.OutcomeConfirmed, Stopped: true}
		}
		return plan, nil
	}
	if _, err := h.svc.Execute(ctx, h.request("run-1", h.mod, inputs("db1", "k"))); err != nil || planCalls != 2 || h.runner.applies != 1 {
		t.Fatalf("retry after a crashed plan: %v plans=%d applies=%d", err, planCalls, h.runner.applies)
	}
	if n := h.count(`SELECT count(*) FROM terraform_state_locks`); n != 0 {
		t.Fatalf("%d locks remain", n)
	}
	h.release(op, environment.OpSucceeded)
}

// A failed run whose process is confirmed stopped ends without leaving its
// lock, so the claim can end FAILED instead of INTERRUPTED. An unconfirmed
// process keeps its lock and the Environment is held.
func TestStoppedFailureReleasesItsLockAndUnconfirmedKeepsIt(t *testing.T) {
	for _, stopped := range []bool{true, false} {
		h := newHarness(t)
		ctx, op := h.claim("proc-a")
		h.runner.onPlan = func(plan terraformexec.Plan, mode terraformexec.PlanMode) (terraformexec.Plan, error) {
			leaveLock(h, op, "crashed-plan")
			return terraformexec.Plan{}, &terraformexec.StepError{Step: "plan", Class: terraformexec.ClassInput, Outcome: terraformexec.OutcomeConfirmed, Stopped: stopped}
		}
		if _, err := h.svc.Execute(ctx, h.request("run-1", h.mod, inputs("db1", "k"))); err == nil {
			t.Fatal("a failed plan succeeded")
		}
		locks := h.count(`SELECT count(*) FROM terraform_state_locks`)
		if stopped {
			if locks != 0 || persistence.Held(ctx) {
				t.Fatalf("stopped failure: locks=%d held=%v", locks, persistence.Held(ctx))
			}
			h.release(op, environment.OpFailed)
		} else if locks != 1 {
			t.Fatalf("unconfirmed process lost its lock: %d", locks)
		}
	}
}
