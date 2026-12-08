package argocd

import (
	"encoding/json"
	"path"
	"sort"
	"strings"

	domain "orchestrator/internal/domain/delivery"
	port "orchestrator/internal/ports/delivery"
	"orchestrator/internal/ports/execution"
	gitport "orchestrator/internal/ports/gitpublication"

	"gopkg.in/yaml.v3"
)

// RevisionAnnotation carries the delivery revision on every delivered object.
const RevisionAnnotation = "orchestrator.io/delivery-revision"

// Package is the deterministic generated unit and the private payload the
// coordinator stores encrypted: the Git files plus the exact object bodies.
type Package struct {
	UnitName    string
	Publication gitport.Intent
	Objects     []execution.ObjectRef
	Bodies      []map[string]any
}

// UnitName is the stable Application name of one delivery unit.
func UnitName(scope domain.Scope) string {
	raw, _ := json.Marshal(domain.Scope{OrganizationID: scope.OrganizationID, EnvironmentID: scope.EnvironmentID, UnitKey: scope.UnitKey})
	return "orch-" + hash(string(raw))[:24]
}

func validObjectName(s string) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

// unitPath keeps the Fleet repository layout (ADR-044 §6): per Application
// repositories use readable unit paths, a shared repository the unit name.
func unitPath(i port.Intent, cfg Config) (string, error) {
	if cfg.ApplicationID == "" {
		return path.Join(cfg.Root, UnitName(i.Revision.Scope)), nil
	}
	var rel string
	switch {
	case i.Revision.Scope.UnitKey == domain.EnvironmentAppUnit && i.Revision.Phase == domain.Rollout:
		rel = "app"
	case i.Revision.Scope.UnitKey == domain.EnvironmentMigrateUnit && i.Revision.Phase == domain.Job:
		rel = "migrate"
	case i.Revision.Scope.UnitKey == domain.EnvironmentAppUnit || i.Revision.Scope.UnitKey == domain.EnvironmentMigrateUnit:
		return "", ErrConfig
	default:
		parts := strings.Split(i.Revision.Scope.UnitKey, "/")
		if len(parts) == 2 && parts[0] == "_routes" {
			parts[0] = "routes"
		}
		if len(parts) != 2 || !validObjectName(parts[0]) || !strings.EqualFold(parts[1], string(i.Revision.Phase)) {
			return "", ErrConfig
		}
		rel = path.Join(parts[0], strings.ToLower(string(i.Revision.Phase)))
	}
	return path.Join(cfg.Root, rel), nil
}

// PackageUnit admits the same object classes as Fleet: no Secret bytes (only
// public certificate Secrets), Vault Secrets Operator kinds, Jobs only in the
// Job phase and without TTL, no Helm hooks.
func PackageUnit(i port.Intent, manifests []execution.Manifest) (Package, error) {
	if err := i.Validate(); err != nil {
		return Package{}, err
	}
	cfg, err := ParseConfig(i.Binding.Config)
	if err != nil {
		return Package{}, err
	}
	if cfg.RepositoryURL == "" || cfg.Branch == "" || i.Target.Namespace == "" || !label.MatchString(i.Target.Namespace) {
		return Package{}, ErrConfig
	}
	files := map[string][]byte{}
	pkg := Package{UnitName: UnitName(i.Revision.Scope)}
	seen := map[string]bool{}
	type entry struct {
		key  string
		body map[string]any
	}
	var entries []entry
	for _, m := range manifests {
		if m.Secret || (m.Kind == "Secret" && !execution.PublicCertificateSecret(m.Object)) || m.Namespace != i.Target.Namespace || m.Object == nil || !label.MatchString(strings.ToLower(m.Kind)) || !validObjectName(m.Name) {
			return Package{}, ErrConfig
		}
		if strings.HasPrefix(m.APIVersion, "secrets.hashicorp.com/") && (m.APIVersion != "secrets.hashicorp.com/v1beta1" || (m.Kind != "VaultConnection" && m.Kind != "VaultAuth" && m.Kind != "VaultStaticSecret")) {
			return Package{}, domain.ErrUnsupported
		}
		if (i.Revision.Phase == domain.Job) != (m.Kind == "Job") {
			return Package{}, ErrConfig
		}
		if m.Kind == "Job" {
			spec, _ := m.Object["spec"].(map[string]any)
			if _, ttl := spec["ttlSecondsAfterFinished"]; ttl {
				return Package{}, domain.ErrUnsupported
			}
		}
		raw, err := json.Marshal(m.Object)
		if err != nil {
			return Package{}, ErrConfig
		}
		var obj map[string]any
		if json.Unmarshal(raw, &obj) != nil {
			return Package{}, ErrConfig
		}
		md, ok := obj["metadata"].(map[string]any)
		if !ok || md["name"] != m.Name || md["namespace"] != m.Namespace || obj["kind"] != m.Kind || obj["apiVersion"] != m.APIVersion {
			return Package{}, ErrConfig
		}
		annotations, _ := md["annotations"].(map[string]any)
		if annotations == nil {
			annotations = map[string]any{}
		}
		if _, hook := annotations["helm.sh/hook"]; hook {
			return Package{}, domain.ErrUnsupported
		}
		for k := range annotations {
			if strings.HasPrefix(k, "argocd.argoproj.io/") {
				return Package{}, domain.ErrUnsupported
			}
		}
		annotations[RevisionAnnotation] = i.Revision.ID
		md["annotations"] = annotations
		labels, _ := md["labels"].(map[string]any)
		if labels == nil || labels["app.kubernetes.io/managed-by"] != "orchestrator" {
			return Package{}, ErrConfig
		}
		labels["orchestrator.io/managed-by"] = "orchestrator"
		key := m.APIVersion + "/" + m.Kind + "/" + m.Name
		if seen[key] {
			return Package{}, ErrConfig
		}
		seen[key] = true
		body, err := yaml.Marshal(obj)
		if err != nil {
			return Package{}, ErrConfig
		}
		name := m.Name
		if len(name) > 120 {
			name = name[:120]
		}
		files[strings.ToLower(m.Kind)+"-"+name+"-"+hash(key)[:20]+".yaml"] = body
		entries = append(entries, entry{key, obj})
		pkg.Objects = append(pkg.Objects, execution.ObjectRef{APIVersion: m.APIVersion, Kind: m.Kind, Name: m.Name})
	}
	if len(entries) == 0 {
		return Package{}, ErrConfig
	}
	sort.Slice(pkg.Objects, func(a, b int) bool { return pkg.Objects[a].Key() < pkg.Objects[b].Key() })
	sort.Slice(entries, func(a, b int) bool { return entries[a].key < entries[b].key })
	for _, e := range entries {
		pkg.Bodies = append(pkg.Bodies, e.body)
	}
	dir, err := unitPath(i, cfg)
	if err != nil {
		return Package{}, err
	}
	pkg.Publication = gitport.Intent{ID: i.ID, DestinationKey: hash(cfg.RepositoryURL, cfg.Branch), Branch: cfg.Branch, Path: dir, Files: files, TreeDigest: gitport.Digest(files)}
	return pkg, nil
}
