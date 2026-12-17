package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appsvc "orchestrator/internal/application/deployment"
	"orchestrator/internal/application/resourcecleanup"
	appdomain "orchestrator/internal/domain/application"
	deliverydomain "orchestrator/internal/domain/delivery"
	"orchestrator/internal/domain/deployment"
	"orchestrator/internal/domain/environment"
	"orchestrator/internal/domain/progress"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence"
)

func (s *Server) handleListOperations(w http.ResponseWriter, r *http.Request) {
	_, appKey, envKey, ok := s.scopedEnvironment(w, r)
	if !ok {
		return
	}
	if operationID := r.URL.Query().Get("operationId"); operationID != "" {
		if !ids.ValidUUID(operationID) {
			writeCode(w, codeInvalidRequest, "operationId")
			return
		}
		op, err := s.store.GetOperation(r.Context(), strings.ToLower(operationID))
		if err != nil {
			s.writeError(w, err)
			return
		}
		if op.ApplicationKey != appKey || op.EnvironmentKey != envKey {
			s.writeError(w, persistence.ErrNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"operations": []operationView{operationViewOf(op)}})
		return
	}
	if requestID := r.URL.Query().Get("reviewRequestId"); requestID != "" {
		if !ids.ValidUUID(requestID) {
			writeCode(w, codeInvalidRequest, "reviewRequestId")
			return
		}
		op, err := s.store.GetReviewOperation(r.Context(), appKey, envKey, strings.ToLower(requestID))
		if err != nil && !errors.Is(err, persistence.ErrNotFound) {
			s.writeError(w, err)
			return
		}
		views := []operationView{}
		if err == nil {
			view := operationViewOf(op)
			view.PodWaits = podWaitsOf(op)
			views = append(views, view)
		}
		writeJSON(w, http.StatusOK, map[string]any{"operations": views})
		return
	}
	if s.operations != nil {
		_, _ = s.operations.Sweep(r.Context())
	}
	ops, err := s.store.ListOperations(r.Context(), appKey, envKey, 20)
	if err != nil {
		s.writeError(w, err)
		return
	}
	var currentSetID string
	if envKey == "staging" {
		env, err := s.store.GetEnvironment(r.Context(), appKey, envKey)
		if err != nil {
			s.writeError(w, err)
			return
		}
		if !env.Busy() {
			currentSetID = env.CurrentDeploymentSetID
		}
	}
	views := make([]operationView, 0, len(ops))
	for _, op := range ops {
		view := operationViewOf(op)
		view.PodWaits = podWaitsOf(op)
		if currentSetID != "" && op.Kind == environment.OpDeploy {
			if view.SuccessfulRelease {
				var snapshot struct {
					DeploymentSetID string `json:"deploymentSetId"`
				}
				raw, err := json.Marshal(op.Detail["releaseSnapshot"])
				view.CurrentRelease = err == nil && json.Unmarshal(raw, &snapshot) == nil && snapshot.DeploymentSetID == currentSetID
			}
			currentSetID = ""
		}
		views = append(views, view)
	}
	writeJSON(w, http.StatusOK, map[string]any{"operations": views})
}

// RecoveredLockReleaser releases the Terraform state locks left by an earlier
// fence of the operation in ctx; it needs a RECOVERING claim.
type RecoveredLockReleaser interface {
	ReleaseRecoveredLocks(ctx context.Context) (int, error)
}

// Recovery only settles interrupted workload delivery. Cleanup evidence that
// cannot be reconstructed is held for an operator; it is never reported clean.
func (s *Server) handleRecoverOperation(w http.ResponseWriter, r *http.Request) {
	_, appKey, envKey, ok := s.scopedEnvironment(w, r)
	if !ok {
		return
	}
	identity, _ := s.sessionIdentity(r)
	var body struct {
		PriorExecutionStopped bool `json:"priorExecutionStopped"`
	}
	if !decodeStrict(w, r, 1<<10, &body) {
		return
	}
	if !body.PriorExecutionStopped {
		writeCode(w, codeInvalidRequest, "priorExecutionStopped")
		return
	}
	if s.operations == nil {
		s.writeError(w, persistence.ErrNotFound)
		return
	}
	op, err := s.store.GetOperation(r.Context(), r.PathValue("opid"))
	if err != nil || op.ApplicationKey != appKey || op.EnvironmentKey != envKey {
		s.writeError(w, persistence.ErrNotFound)
		return
	}
	if op.Status != environment.OpInterrupted {
		s.writeError(w, persistence.ErrVersionConflict)
		return
	}
	policyRecovery, _ := op.Detail["deliveryPolicyOnly"].(bool)
	// Stage is retained for attempts admitted before the explicit detail flag.
	policyRecovery = policyRecovery || op.Stage == "DELIVERY_POLICY"
	if op.Kind == environment.OpDriftScan {
		if _, ok := s.platformActor(w, r); !ok {
			return
		}
	}
	if transfer, _ := op.Detail["deliveryTransfer"].(bool); transfer || policyRecovery {
		if _, ok := s.platformActor(w, r); !ok {
			return
		}
	}
	app, err := s.store.GetApplication(r.Context(), appKey)
	if err != nil || app.OrganizationKey != identity.OrganizationKey {
		s.writeError(w, persistence.ErrNotFound)
		return
	}
	if app.Lifecycle() == appdomain.StatusDeleting {
		if app.Deletion == nil || s.appDeletion == nil || op.StartedAt.Before(app.Deletion.RequestedAt) ||
			(op.Kind != environment.OpRemove && op.Kind != environment.OpDeploy && op.Kind != environment.OpResourceCleanup) {
			writeCode(w, codeApplicationDeleting, "")
			return
		}
		deletion, err := s.appDeletion.Get(r.Context(), app.OrganizationKey, appKey, app.Deletion.OperationID)
		if err != nil || deletion.Running {
			writeCode(w, codeApplicationDeleting, "")
			return
		}
	}
	if op.Kind == environment.OpResourceCleanup {
		deletionID, _ := op.Detail["applicationDeletionId"].(string)
		if app.Deletion == nil || deletionID != app.Deletion.OperationID || s.resourceCleanup == nil {
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
	}
	// Generic workload recovery cannot release an unresolved CD mutation. A
	// transfer uses its dedicated forward protocol below; ordinary submissions
	// require exact provider outcome recovery, including provider-verified receipt reconstruction.
	if transfer, _ := op.Detail["deliveryTransfer"].(bool); !transfer && !policyRecovery {
		if repo, ok := s.store.(persistence.DeliveryExecutionRepository); ok {
			organization, lookupErr := s.store.GetOrganization(r.Context(), app.OrganizationKey)
			if lookupErr != nil {
				s.writeError(w, lookupErr)
				return
			}
			currentEnv, lookupErr := s.store.GetEnvironment(r.Context(), appKey, envKey)
			if lookupErr != nil {
				s.writeError(w, lookupErr)
				return
			}
			records, lookupErr := repo.ListDeliveryExecutions(r.Context(), organization.ID, currentEnv.ID)
			if lookupErr != nil {
				s.writeError(w, lookupErr)
				return
			}
			for _, record := range records {
				if record.Mutation.OperationID == op.ID && (record.Mutation.Status == deliverydomain.IntentRunning || record.Mutation.Status == deliverydomain.IntentUnknown) {
					submission := record.Mutation.Action == deliverydomain.Submit && (record.Receipt.IntentID == "" || record.Receipt.IntentID == record.Mutation.ID)
					removal := record.Mutation.Action == deliverydomain.Withdraw && record.Receipt.IntentID != "" && len(record.Inventory) > 0
					if !submission && !removal {
						writeCode(w, codeRecoveryIncomplete, "")
						return
					}
				}
			}
		}
	}
	_, _ = s.operations.Sweep(r.Context())
	priorHeartbeat := op.HeartbeatAt
	op, err = s.store.BeginRecovery(r.Context(), op.ID, s.operations.InstanceID()+"-recovery-"+ids.New()[:8], strings.TrimSpace(identity.Username))
	if err != nil {
		s.writeError(w, err)
		return
	}
	lease := s.operations.Adopt(r.Context(), op)
	lease.PriorHeartbeat(priorHeartbeat)
	progress.Check(lease.Ctx, progress.Step{ID: "prior-stopped", Kind: "PRIOR_STOPPED", Status: "SUCCEEDED"})

	result := map[string]any{"operationId": op.ID, "kind": string(op.Kind)}
	if op.Kind == environment.OpDriftScan {
		scanID, _ := op.Detail["driftScanId"].(string)
		if s.drift == nil || scanID == "" {
			_ = lease.Suspend("drift scan recovery unavailable")
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
		if err := s.drift.RecoverStoppedScan(lease.Ctx, app.OrganizationKey, appKey, envKey, scanID); err != nil {
			_ = lease.Suspend("drift scan outcome requires further recovery")
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
		if err := lease.End(environment.OpRecovered, "interrupted scan remains UNKNOWN; request a fresh scan"); err != nil {
			s.writeError(w, err)
			return
		}
		result["outcome"] = "RECOVERED"
		writeJSON(w, http.StatusOK, map[string]any{"recovery": result})
		return
	}
	if op.Kind == environment.OpResourceCleanup {
		scope := resourcecleanup.Scope{OrganizationKey: app.OrganizationKey, ApplicationKey: appKey, EnvironmentKey: envKey}
		if err := s.resourceCleanup.CheckStoppedCleanup(lease.Ctx, scope, op.ID); err != nil {
			_ = lease.Suspend("CLEANUP_RECOVERY_REQUIRED")
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
		if err := lease.End(environment.OpRecovered, ""); err != nil {
			s.writeError(w, err)
			return
		}
		result["outcome"] = "RECOVERED"
		writeJSON(w, http.StatusOK, map[string]any{"recovery": result})
		return
	}
	if op.Kind != environment.OpDeploy && op.Kind != environment.OpRemove && op.Kind != environment.OpRoutes {
		reason := "recovery cannot prove cleanup state; the Environment remains held"
		_ = lease.Suspend(reason)
		writeFailure(w, failure{code: codeRecoveryIncomplete, extra: map[string]any{"recovery": map[string]any{"operationId": op.ID, "outcome": reason}}})
		return
	}
	// The prior execution is confirmed stopped and fenced out: the Terraform
	// state locks it left (a crashed or killed invocation never unlocks) are
	// released before the claim can end (terraform-state contract, issue #121).
	if s.recoveredLocks != nil {
		if _, err := s.recoveredLocks.ReleaseRecoveredLocks(lease.Ctx); err != nil {
			reason := "the Terraform state locks of the stopped execution could not be released; the Environment remains held"
			_ = lease.Suspend(reason)
			writeFailure(w, failure{code: codeRecoveryIncomplete, extra: map[string]any{"recovery": map[string]any{"operationId": op.ID, "outcome": reason}}})
			return
		}
	}
	if policyRecovery {
		env, err := s.store.GetEnvironment(lease.Ctx, appKey, envKey)
		if err == nil {
			err = s.deployments.ResumeDeliveryPolicy(lease.Ctx, app.OrganizationKey, env, lease.Stage)
		}
		if err != nil {
			_ = lease.Suspend("delivery policy requires further recovery")
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
		if err := lease.End(environment.OpRecovered, ""); err != nil {
			s.writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"recovery": map[string]any{"operationId": op.ID, "kind": string(op.Kind), "outcome": "RECOVERED"}})
		return
	}
	if transfer, _ := op.Detail["deliveryTransfer"].(bool); transfer {
		env, err := s.store.GetEnvironment(lease.Ctx, appKey, envKey)
		if err == nil {
			err = s.deployments.ResumeDeliveryTransfer(lease.Ctx, app.OrganizationKey, env, lease.Stage)
		}
		if err != nil {
			_ = lease.Suspend("delivery transfer requires further recovery")
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
		if err := lease.End(environment.OpRecovered, ""); err != nil {
			s.writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"recovery": map[string]any{"operationId": op.ID, "kind": string(op.Kind), "outcome": "RECOVERED"}})
		return
	}
	progress.Check(lease.Ctx, progress.Step{ID: "delivery", Kind: "RECOVERY_DELIVERY", Status: "RUNNING"})
	if s.reconciliation != nil {
		env, err := s.store.GetEnvironment(lease.Ctx, appKey, envKey)
		if err == nil {
			err = s.reconciliation.RecoverRemovals(lease.Ctx, app.OrganizationKey, env)
		}
		if err == nil {
			err = s.reconciliation.RecoverSubmissions(lease.Ctx, app.OrganizationKey, env)
		}
		if err != nil {
			progress.Check(lease.Ctx, progress.Step{ID: "delivery", Kind: "RECOVERY_DELIVERY", Status: "FAILED", Reason: "RECOVERY_REQUIRED"})
			_ = lease.Suspend("delivery submission requires further recovery")
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
	}
	progress.Check(lease.Ctx, progress.Step{ID: "delivery", Kind: "RECOVERY_DELIVERY", Status: "SUCCEEDED"})
	if app.Lifecycle() == appdomain.StatusDeleting && s.resourceCleanup != nil {
		scope := resourcecleanup.Scope{OrganizationKey: app.OrganizationKey, ApplicationKey: appKey, EnvironmentKey: envKey}
		if err := s.resourceCleanup.CheckStoppedAttempts(lease.Ctx, scope, op.ID); err != nil {
			_ = lease.Suspend("CLEANUP_RECOVERY_REQUIRED")
			writeCode(w, codeRecoveryIncomplete, "")
			return
		}
	}
	progress.Check(lease.Ctx, progress.Step{ID: "records", Kind: "RECOVERY_RECORDS", Status: "RUNNING"})
	list, err := s.store.ListDeployments(lease.Ctx, app.Key, envKey)
	if err == nil {
		for _, item := range list {
			if item.Status == deployment.StatusSucceeded || item.Status == deployment.StatusFailed {
				continue
			}
			now := time.Now().UTC()
			item.Status, item.FailureReason, item.FinishedAt = deployment.StatusFailed, appsvc.FailureRuntime, &now
			if err = s.store.SaveDeployment(lease.Ctx, item); err != nil {
				break
			}
		}
	}
	if err == nil {
		var instances []deployment.WorkloadInstance
		instances, err = s.store.ListWorkloadInstances(lease.Ctx, app.Key+"/"+envKey)
		for _, item := range instances {
			if item.Status != deployment.InstanceApplying && item.Status != deployment.InstanceRemoving {
				continue
			}
			item.Status = deployment.InstanceFailed
			if err = s.store.UpsertWorkloadInstance(lease.Ctx, item); err != nil {
				break
			}
		}
	}
	if err != nil {
		reason := fmt.Sprintf("recovery could not complete (%T); the Environment remains held", err)
		_ = lease.Suspend(reason)
		writeFailure(w, failure{code: codeRecoveryIncomplete, extra: map[string]any{"recovery": map[string]any{"operationId": op.ID, "outcome": reason}}})
		return
	}
	progress.Check(lease.Ctx, progress.Step{ID: "records", Kind: "RECOVERY_RECORDS", Status: "SUCCEEDED"})
	if err := lease.End(environment.OpRecovered, "interrupted delivery records were marked failed; preview the desired state before retrying"); err != nil {
		s.writeError(w, err)
		return
	}
	result["outcome"] = "interrupted deliveries were marked failed; preview the desired state before retrying"
	writeJSON(w, http.StatusOK, map[string]any{"recovery": result})
}
