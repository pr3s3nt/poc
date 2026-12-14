package http

import (
	"errors"
	"net/http"

	"orchestrator/internal/application/clustersetup"
)

// UC-19 / ADR-044 routes (contract architecture/contracts/argocd-platform.md).
// Platform Engineer and Admin only; the Organization comes from the session.

func (s *Server) registerArgoCDRoutes() {
	s.mux.HandleFunc("GET /api/v1/argocd", s.handleArgoSummary)
	s.mux.HandleFunc("POST /api/v1/driver-accounts/{key}/argocd-hub/preview", s.handleArgoHubPreview)
	s.mux.HandleFunc("POST /api/v1/driver-accounts/{key}/argocd-hub/apply", s.handleArgoHubApply)
	s.mux.HandleFunc("POST /api/v1/driver-accounts/{key}/argocd-spoke/preview", s.handleArgoSpokePreview)
	s.mux.HandleFunc("POST /api/v1/driver-accounts/{key}/argocd-spoke/apply", s.handleArgoSpokeApply)
	s.mux.HandleFunc("GET /api/v1/driver-accounts/{key}/addons", s.handleAddons)
	s.mux.HandleFunc("POST /api/v1/driver-accounts/{key}/addons/{addon}/preview", s.handleAddonPreview)
	s.mux.HandleFunc("POST /api/v1/driver-accounts/{key}/addons/{addon}/apply", s.handleAddonApply)
	s.mux.HandleFunc("GET /api/v1/cluster-operations/{id}", s.handleClusterOperation)
	s.mux.HandleFunc("GET /api/v1/platform/registry", s.handleGetRegistry)
	s.mux.HandleFunc("PUT /api/v1/platform/registry", s.handleSaveRegistry)
	s.mux.HandleFunc("GET /api/v1/platform/registry/mirror-list", s.handleMirrorList)
}

// clusterSetupActor authorizes a UC-19 request and returns org and actor.
func (s *Server) clusterSetupActor(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	org, ok := s.platformActor(w, r)
	if !ok {
		return "", "", false
	}
	if s.clusterSetup == nil {
		writeCode(w, codeServiceUnavailable, "")
		return "", "", false
	}
	who, _ := s.sessionIdentity(r)
	actor := who.Username
	if actor == "" {
		actor = who.UserID
	}
	return org, actor, true
}

func (s *Server) clusterSetupError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, clustersetup.ErrInvalid):
		writeCode(w, codeInvalidRequest, "")
	case errors.Is(err, clustersetup.ErrNotFound):
		writeCode(w, codeNotFound, "")
	case errors.Is(err, clustersetup.ErrStalePreview), errors.Is(err, clustersetup.ErrBlocked):
		writeCode(w, codeStalePreview, "")
	case errors.Is(err, clustersetup.ErrBusy):
		writeCode(w, codeClusterBusy, "")
	case errors.Is(err, clustersetup.ErrConflict):
		writeCode(w, codeStaleVersion, "")
	default:
		writeCode(w, codeServiceUnavailable, "")
	}
}

func (s *Server) handleArgoSummary(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	v, err := s.clusterSetup.Summary(r.Context(), org)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleArgoHubPreview(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if !decodeStrict(w, r, 1024, &body) {
		return
	}
	v, err := s.clusterSetup.HubPreview(r.Context(), org, r.PathValue("key"), body.Action, actor)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type tokenBody struct {
	Token string `json:"token"`
}

func (s *Server) handleArgoHubApply(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	var body tokenBody
	if !decodeStrict(w, r, 4096, &body) {
		return
	}
	id, err := s.clusterSetup.HubApply(r.Context(), org, r.PathValue("key"), actor, body.Token)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"operationId": id})
}

func (s *Server) handleArgoSpokePreview(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Action  string `json:"action"`
		Address string `json:"address"`
	}
	if !decodeStrict(w, r, 2048, &body) {
		return
	}
	v, err := s.clusterSetup.SpokePreview(r.Context(), org, r.PathValue("key"), body.Action, body.Address, actor)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleArgoSpokeApply(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	var body tokenBody
	if !decodeStrict(w, r, 4096, &body) {
		return
	}
	id, err := s.clusterSetup.SpokeApply(r.Context(), org, r.PathValue("key"), actor, body.Token)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"operationId": id})
}

func (s *Server) handleAddons(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	v, err := s.clusterSetup.AddonStatuses(r.Context(), org, r.PathValue("key"))
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleAddonPreview(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if !decodeStrict(w, r, 1024, &body) {
		return
	}
	v, err := s.clusterSetup.AddonPreview(r.Context(), org, r.PathValue("key"), r.PathValue("addon"), body.Action, actor)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleAddonApply(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	var body tokenBody
	if !decodeStrict(w, r, 4096, &body) {
		return
	}
	id, err := s.clusterSetup.AddonApply(r.Context(), org, r.PathValue("key"), r.PathValue("addon"), actor, body.Token)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"operationId": id})
}

func (s *Server) handleClusterOperation(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	v, err := s.clusterSetup.Operation(r.Context(), org, r.PathValue("id"))
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleGetRegistry(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	v, err := s.clusterSetup.Registry(r.Context(), org)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleSaveRegistry(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Host          string  `json:"host"`
		Project       string  `json:"project"`
		CABundle      *string `json:"caBundle"`
		RobotUsername string  `json:"robotUsername"`
		RobotPassword *string `json:"robotPassword"`
		Version       int64   `json:"version"`
	}
	if !decodeStrict(w, r, 96<<10, &body) {
		return
	}
	v, err := s.clusterSetup.SaveRegistry(r.Context(), org, actor, clustersetup.RegistryInput{Host: body.Host, Project: body.Project,
		CABundle: body.CABundle, RobotUsername: body.RobotUsername, RobotPassword: body.RobotPassword, Version: body.Version})
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleMirrorList(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.clusterSetupActor(w, r)
	if !ok {
		return
	}
	v, err := s.clusterSetup.MirrorList(r.Context(), org)
	if err != nil {
		s.clusterSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
