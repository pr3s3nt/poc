package clustersetup

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"

	"orchestrator/internal/ports/persistence"
)

// RegistryView is the public registry settings; secrets are flags only.
type RegistryView struct {
	Host            string `json:"host"`
	Project         string `json:"project"`
	CAConfigured    bool   `json:"caConfigured"`
	RobotUsername   string `json:"robotUsername"`
	RobotConfigured bool   `json:"robotConfigured"`
	Version         int64  `json:"version"`
	Configured      bool   `json:"configured"`
}

// RegistryInput is a PUT of the registry settings. Nil CA or password keeps
// the stored value; an empty string clears it.
type RegistryInput struct {
	Host          string
	Project       string
	CABundle      *string
	RobotUsername string
	RobotPassword *string
	Version       int64
}

// Registry returns the Organization's registry settings.
func (s *Service) Registry(ctx context.Context, org string) (RegistryView, error) {
	v, err := s.repo.GetRegistrySettings(ctx, org)
	if errors.Is(err, persistence.ErrNotFound) {
		return RegistryView{}, nil
	}
	if err != nil {
		return RegistryView{}, err
	}
	return RegistryView{Host: v.Host, Project: v.Project, CAConfigured: v.CAPEM != "", RobotUsername: v.RobotUsername,
		RobotConfigured: v.RobotCredentialRef != "", Version: v.Version, Configured: true}, nil
}

func validCABundle(bundle string) bool {
	rest := []byte(strings.TrimSpace(bundle))
	count := 0
	for len(rest) > 0 {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" {
			return false
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return false
		}
		count++
		rest = []byte(strings.TrimSpace(string(rest)))
	}
	return count > 0 && len(bundle) <= 64<<10
}

var robotName = func(v string) bool {
	if len(v) == 0 || len(v) > 255 {
		return false
	}
	for _, r := range v {
		if r < 0x21 || r > 0x7e || r == ':' {
			return false
		}
	}
	return true
}

// SaveRegistry stores the registry settings with compare-and-set. The robot
// password goes to the credential store; only its reference is persisted.
func (s *Service) SaveRegistry(ctx context.Context, org, actor string, in RegistryInput) (RegistryView, error) {
	reg := Registry{Host: strings.ToLower(strings.TrimSpace(in.Host)), Project: strings.TrimSpace(in.Project)}
	if !ValidRegistry(reg) || in.Version < 0 {
		return RegistryView{}, ErrInvalid
	}
	cur, err := s.repo.GetRegistrySettings(ctx, org)
	exists := err == nil
	if err != nil && !errors.Is(err, persistence.ErrNotFound) {
		return RegistryView{}, err
	}
	if cur.Version != in.Version {
		return RegistryView{}, ErrConflict
	}
	next := persistence.RegistrySettings{OrganizationKey: org, Host: reg.Host, Project: reg.Project, CAPEM: cur.CAPEM,
		RobotUsername: cur.RobotUsername, RobotCredentialRef: cur.RobotCredentialRef, Version: in.Version + 1, UpdatedAt: s.now(), UpdatedBy: actor}
	if in.CABundle != nil {
		bundle := strings.TrimSpace(*in.CABundle)
		if bundle != "" && !validCABundle(bundle) {
			return RegistryView{}, ErrInvalid
		}
		if bundle != "" {
			bundle += "\n"
		}
		next.CAPEM = bundle
	}
	username := strings.TrimSpace(in.RobotUsername)
	if username != "" && !robotName(username) {
		return RegistryView{}, ErrInvalid
	}
	var oldRef string
	switch {
	case username == "":
		oldRef, next.RobotUsername, next.RobotCredentialRef = cur.RobotCredentialRef, "", ""
	case in.RobotPassword != nil && *in.RobotPassword != "":
		if s.creds == nil || len(*in.RobotPassword) > 4096 {
			return RegistryView{}, ErrInvalid
		}
		ref, err := s.creds.Put(ctx, org, RegistryCredentialScope, []byte(*in.RobotPassword))
		if err != nil {
			return RegistryView{}, ErrUnavailable
		}
		oldRef, next.RobotUsername, next.RobotCredentialRef = cur.RobotCredentialRef, username, ref
	default:
		// The username may change only together with a new password.
		if cur.RobotCredentialRef == "" || username != cur.RobotUsername {
			return RegistryView{}, ErrInvalid
		}
	}
	expected := int64(0)
	if exists {
		expected = cur.Version
	}
	if err := s.repo.SaveRegistrySettings(ctx, expected, next); err != nil {
		if next.RobotCredentialRef != cur.RobotCredentialRef && next.RobotCredentialRef != "" {
			_ = s.creds.Delete(ctx, org, RegistryCredentialScope, next.RobotCredentialRef)
		}
		if errors.Is(err, persistence.ErrVersionConflict) {
			return RegistryView{}, ErrConflict
		}
		return RegistryView{}, err
	}
	if oldRef != "" && oldRef != next.RobotCredentialRef && s.creds != nil {
		_ = s.creds.Delete(ctx, org, RegistryCredentialScope, oldRef)
	}
	return s.Registry(ctx, org)
}

// MirrorEntry is one row of the mirror list.
type MirrorEntry struct {
	Kind        string `json:"kind"`
	Upstream    string `json:"upstream"`
	Digest      string `json:"digest"`
	Internal    string `json:"internal"`
	InternalTag string `json:"internalTag"`
	// Source and SourceSHA256 name the release file of a packaged artifact.
	Source       string `json:"source,omitempty"`
	SourceSHA256 string `json:"sourceSha256,omitempty"`
}

// MirrorListView is GET /api/v1/platform/registry/mirror-list.
type MirrorListView struct {
	CatalogVersion string        `json:"catalogVersion"`
	Artifacts      []MirrorEntry `json:"artifacts"`
}

// MirrorList returns every catalog artifact with its internal references.
func (s *Service) MirrorList(ctx context.Context, org string) (MirrorListView, error) {
	v, err := s.repo.GetRegistrySettings(ctx, org)
	if errors.Is(err, persistence.ErrNotFound) {
		return MirrorListView{}, ErrNotFound
	}
	if err != nil {
		return MirrorListView{}, err
	}
	reg := Registry{Host: v.Host, Project: v.Project}
	out := MirrorListView{CatalogVersion: CatalogVersion, Artifacts: []MirrorEntry{}}
	for _, a := range MirrorList() {
		out.Artifacts = append(out.Artifacts, MirrorEntry{Kind: a.Kind, Upstream: a.UpstreamReference(), Digest: a.Digest, Internal: a.Internal(reg), InternalTag: a.InternalTag(reg),
			Source: a.Source, SourceSHA256: a.SourceSHA256})
	}
	return out, nil
}
