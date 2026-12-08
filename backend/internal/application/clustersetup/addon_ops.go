package clustersetup

import "context"

func findAddon(key string) (Addon, bool) {
	for _, a := range addonCatalog {
		if a.Key == key {
			return a, true
		}
	}
	return Addon{}, false
}

// AddonStatuses lists the catalog add-ons of one Kubernetes account.
func (s *Service) AddonStatuses(ctx context.Context, org, key string) (AddonsView, error) {
	if _, err := s.kubernetesConnection(ctx, org, key); err != nil {
		return AddonsView{}, err
	}
	return AddonsView{CatalogVersion: CatalogVersion, Addons: []AddonStatus{}}, nil
}

// AddonPreview is the read-only Preview of an add-on action.
func (s *Service) AddonPreview(ctx context.Context, org, key, addon, action, actor string) (Preview, error) {
	if _, ok := findAddon(addon); !ok {
		return Preview{}, ErrNotFound
	}
	return Preview{}, ErrInvalid
}

// AddonApply starts a confirmed add-on action.
func (s *Service) AddonApply(ctx context.Context, org, key, addon, actor, token string) (string, error) {
	if _, ok := findAddon(addon); !ok {
		return "", ErrNotFound
	}
	return "", ErrStalePreview
}
