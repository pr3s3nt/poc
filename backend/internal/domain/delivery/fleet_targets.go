package delivery

import (
	"encoding/json"
	"maps"
)

// FleetTargets indexes the downstream pins captured during workspace discovery.
// The immutable binding version owns the directory and the repository writer.
type FleetTargets map[string]map[string]string

func (b BindingVersion) FleetTargets() (FleetTargets, error) {
	var targets FleetTargets
	if b.ProviderKind != "fleet" || json.Unmarshal([]byte(b.Config["fleetTargets"]), &targets) != nil || len(targets) == 0 {
		return nil, ErrUnsupported
	}
	return targets, nil
}

func (b BindingVersion) WithFleetTarget(name string) (BindingVersion, error) {
	if name == "" {
		return b, nil
	}
	targets, err := b.FleetTargets()
	target, ok := targets[name]
	if err != nil || !ok || target["targetCluster"] != name || target["targetKubeSystemUID"] == "" || target["targetClusterUID"] == "" || target["targetAccountKey"] == "" {
		return b, ErrUnsupported
	}
	b = b.Clone()
	maps.Copy(b.Config, target)
	return b, nil
}
