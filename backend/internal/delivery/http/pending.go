package http

import (
	"errors"
	"log"
	"net/http"
	"orchestrator/internal/application/pending"
	"orchestrator/internal/platform/ids"
	"strings"
)

type previewPendingRequest struct {
	SourceOperationID string `json:"sourceOperationId,omitempty"`
}

type deployPendingRequest struct {
	Token             *string `json:"token"`
	ReviewRequestID   string  `json:"reviewRequestId,omitempty"`
	SourceOperationID string  `json:"sourceOperationId,omitempty"`
}

func (s *Server) handlePreviewPending(w http.ResponseWriter, r *http.Request) {
	app, env, ok := s.authorizedConfiguration(w, r)
	if !ok {
		return
	}
	var req previewPendingRequest
	if !decodeStrict(w, r, 1<<10, &req) {
		return
	}
	var preview pending.Preview
	var err error
	if req.SourceOperationID != "" && env == "production" {
		preview, err = s.pending.PreviewPromotion(r.Context(), app, req.SourceOperationID)
	} else if req.SourceOperationID == "" {
		preview, err = s.pending.Preview(r.Context(), app, env)
	} else {
		writeCode(w, codeInvalidRequest, "")
		return
	}
	if err != nil {
		reason := "UNCLASSIFIED"
		for _, marker := range []string{"cannot be rebuilt", "cannot be updated", "legacy literal binding", "catalog update of database or persistent storage", "image must come from the configured Harbor registry", "Service reference cycle", "apply or discard workload changes", "template"} {
			if strings.Contains(err.Error(), marker) {
				reason = marker
				break
			}
		}
		log.Printf("pending preview rejected: reason=%s type=%T", reason, err)
		s.writePendingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleDeployPending(w http.ResponseWriter, r *http.Request) {
	app, env, ok := s.authorizedConfiguration(w, r)
	if !ok {
		return
	}
	identity, _ := s.sessionIdentity(r)
	var req deployPendingRequest
	if !decodeStrict(w, r, 1<<10, &req) {
		return
	}
	if req.Token == nil || *req.Token == "" {
		writeCode(w, codeInvalidRequest, "")
		return
	}
	if req.ReviewRequestID != "" && !ids.ValidUUID(req.ReviewRequestID) {
		writeCode(w, codeInvalidRequest, "reviewRequestId")
		return
	}
	var report pending.DeployReport
	var err error
	if req.SourceOperationID != "" && env == "production" {
		report, err = s.pending.DeployPromotion(r.Context(), app, identity.UserID, *req.Token, req.ReviewRequestID, req.SourceOperationID)
	} else if req.SourceOperationID == "" {
		report, err = s.pending.DeployWithReview(r.Context(), app, env, identity.UserID, *req.Token, req.ReviewRequestID)
	} else {
		writeCode(w, codeInvalidRequest, "")
		return
	}
	if err != nil {
		s.writePendingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) writePendingError(w http.ResponseWriter, err error) {
	if errors.Is(err, pending.ErrFleetDefinitionTarget) {
		writeCode(w, codeFleetDefinitionTarget, "")
		return
	}
	var argo *pending.ArgoTargetUnavailable
	if errors.As(err, &argo) {
		params := map[string]string{"reason": argo.Reason}
		if argo.Cluster != "" {
			params["cluster"] = argo.Cluster
		}
		writeFailure(w, failure{code: codeArgoTargetUnavailable, params: params})
		return
	}
	var addons *pending.AddonsRequired
	if errors.As(err, &addons) {
		writeFailure(w, failure{code: codeAddonsRequired, params: map[string]string{"reason": codeAddonsRequired, "cluster": addons.Cluster, "addons": strings.Join(addons.Missing, ",")}})
		return
	}
	var mismatch *pending.FleetTargetMismatch
	if errors.As(err, &mismatch) {
		writeFailure(w, failure{code: codeFleetTargetMismatch, params: map[string]string{"reason": codeFleetTargetMismatch, "plannerAccount": mismatch.PlannerAccount, "fleetCluster": mismatch.FleetCluster}})
		return
	}
	var promotion *pending.PromotionError
	if errors.As(err, &promotion) {
		writeFailure(w, failure{code: codePromotionBlocked, params: map[string]string{"reason": promotion.Reason, "configKey": promotion.Key, "workload": promotion.Workload, "detail": promotion.Detail}})
		return
	}
	s.writeError(w, err)
}

func (s *Server) handlePreviewRollback(w http.ResponseWriter, r *http.Request) {
	app, env, ok := s.authorizedConfiguration(w, r)
	if !ok {
		return
	}
	var req struct{}
	if !decodeStrict(w, r, 1<<10, &req) {
		return
	}
	preview, err := s.pending.PreviewRollback(r.Context(), app, env)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}
func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	app, env, ok := s.authorizedConfiguration(w, r)
	if !ok {
		return
	}
	var req struct {
		Token        string `json:"token"`
		Confirmation string `json:"confirmation"`
	}
	if !decodeStrict(w, r, 8<<10, &req) {
		return
	}
	identity, _ := s.sessionIdentity(r)
	report, err := s.pending.Rollback(r.Context(), app, env, identity.UserID, req.Token, req.Confirmation)
	if err != nil {
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
