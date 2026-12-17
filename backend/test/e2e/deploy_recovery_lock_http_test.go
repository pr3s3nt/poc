package e2e

import (
	"context"
	"net/http"
	"testing"
	"time"

	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/resource"
	"orchestrator/internal/domain/tfresource"
	"orchestrator/internal/ports/persistence"
)

// TestDeployRecoveryReleasesTheStoppedRunsStateLock reproduces issue #121: a
// deploy whose Terraform invocation died holding its state lock became
// INTERRUPTED, and recovery answered 500 because the claim cannot end while a
// lock is held. Recovery now releases the stopped run's lock and frees the
// Environment.
func TestDeployRecoveryReleasesTheStoppedRunsStateLock(t *testing.T) {
	f := newRCFixture(t)
	ctx, op := f.claim("staging")
	inst := f.register(ctx, "k8s-namespace.default#recovery", resource.ScopeEnvironment, tfresource.InstanceReady)
	f.exec(`INSERT INTO terraform_state_locks(resource_instance_id,lock_id,environment_operation_id,owner,fencing_generation,lock_metadata,acquired_at,heartbeat_at,deadline) VALUES($1::uuid,'crashed-plan',$2::uuid,$3,$4,'{}',now(),now(),now()+interval '2 hours')`,
		inst.ID, op.ID, op.Owner, op.Fence)
	if n, err := f.app.Store.MarkInterrupted(context.Background(), time.Now().Add(time.Hour)); err != nil || n != 1 {
		t.Fatalf("mark interrupted: %d %v", n, err)
	}

	url := f.base() + "/operations/" + op.ID + "/recover"
	status, raw, _ := f.do(f.pe, http.MethodPost, url, map[string]any{"priorExecutionStopped": true})
	if status != http.StatusOK {
		t.Fatalf("recover = %d, expected 200: %s", status, raw)
	}
	if n := f.count(`SELECT count(*) FROM terraform_state_locks WHERE environment_operation_id=$1::uuid`, op.ID); n != 0 {
		t.Fatalf("%d state locks of the stopped run remain", n)
	}
	got, err := f.app.Store.GetOperation(context.Background(), op.ID)
	if err != nil || got.Status != environment.OpRecovered {
		t.Fatalf("operation after recovery: %s %v", got.Status, err)
	}
	// The Environment is free again.
	next, err := f.app.Store.ClaimEnvironment(context.Background(), persistence.OperationClaim{ApplicationKey: f.appKey, EnvironmentKey: "staging", Owner: "next", Kind: environment.OpDeploy, Deadline: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatalf("Environment still held: %v", err)
	}
	f.release(next)
}
