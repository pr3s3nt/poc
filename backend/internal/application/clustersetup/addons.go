package clustersetup

import (
	"context"

	"orchestrator/internal/ports/persistence"
)

// Addon is one catalog add-on delivered through Argo CD (ADR-044 §5).
type Addon struct {
	Key       string
	Name      string
	Version   string
	Artifacts []Artifact
}

// addonCatalog is filled by the add-on phase of issue #74.
var addonCatalog []Addon

// Addons returns the add-on catalog.
func Addons() []Addon { return append([]Addon(nil), addonCatalog...) }

func (s *Service) expireAddon(ctx context.Context, op persistence.ClusterOperation) {
	addons, err := s.repo.ListClusterAddons(ctx, op.OrganizationKey, op.ConnectionKey)
	if err != nil {
		return
	}
	for _, a := range addons {
		if a.AddonKey == op.Subject && (a.Status == StatusInstalling || a.Status == StatusRemoving) {
			a.Status, a.ReasonCode, a.UpdatedAt = StatusOutcomeUnknown, ReasonLeaseExpired, s.now()
			a.Version++
			_ = s.repo.SaveClusterAddon(ctx, a.Version-1, a)
		}
	}
}

// AddonStatus is one row of the Thành phần cụm table.
type AddonStatus struct {
	Key              string `json:"key"`
	Name             string `json:"name"`
	CatalogVersion   string `json:"catalogVersion"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	Status           string `json:"status"`
	Owner            string `json:"owner"`
	ReasonCode       string `json:"reasonCode,omitempty"`
}

// AddonsView is GET /api/v1/driver-accounts/{key}/addons.
type AddonsView struct {
	CatalogVersion string        `json:"catalogVersion"`
	Addons         []AddonStatus `json:"addons"`
}
