package clustersetup

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/ports/persistence"
)

// Hub actions (contract "Hub preview").
const (
	HubInstall = "INSTALL"
	HubAdopt   = "ADOPT"
	HubUpgrade = "UPGRADE"
	HubRemove  = "REMOVE"
)

const (
	applicationAPI = "argoproj.io/v1alpha1"
	ownerNone      = "NONE"
	ownerSelf      = "SELF"
	ownerForeign   = "FOREIGN"
	ownerUnmanaged = "UNMANAGED"
)

func labelsOf(obj map[string]any) map[string]any {
	md, _ := obj["metadata"].(map[string]any)
	labels, _ := md["labels"].(map[string]any)
	return labels
}

func uidOf(obj map[string]any) string {
	md, _ := obj["metadata"].(map[string]any)
	uid, _ := md["uid"].(string)
	return uid
}

func (s *Service) ownerOf(org string, obj map[string]any) string {
	labels := labelsOf(obj)
	managed, _ := labels[LabelManagedBy].(string)
	organization, _ := labels[LabelOrganization].(string)
	switch {
	case managed == "":
		return ownerUnmanaged
	case managed == s.cfg.Installation && organization == org:
		return ownerSelf
	default:
		return ownerForeign
	}
}

// detectArgo reads an existing Argo CD on the cluster (HUB-01).
func (s *Service) detectArgo(ctx context.Context, t Target) (Detected, error) {
	obj, found, err := s.cluster.Get(ctx, t, "apps/v1", "Deployment", ArgoNamespace, "argocd-server")
	if err != nil {
		return Detected{}, err
	}
	if !found {
		_, crd, err := s.cluster.Get(ctx, t, "apiextensions.k8s.io/v1", "CustomResourceDefinition", "", "applications.argoproj.io")
		if err != nil {
			return Detected{}, err
		}
		if crd {
			// Argo CD runs in another namespace: never install beside it.
			return Detected{Owner: ownerForeign}, nil
		}
		return Detected{Owner: ownerNone}, nil
	}
	d := Detected{Owner: s.ownerOf(t.Organization, obj)}
	spec, _ := obj["spec"].(map[string]any)
	tpl, _ := spec["template"].(map[string]any)
	pod, _ := tpl["spec"].(map[string]any)
	containers, _ := pod["containers"].([]any)
	if len(containers) > 0 {
		c, _ := containers[0].(map[string]any)
		image, _ := c["image"].(string)
		d.Version = imageVersion(image)
	}
	return d, nil
}

func imageVersion(image string) string {
	if _, digest, ok := strings.Cut(image, "@"); ok {
		if digest == argoCDImage.Digest {
			return ArgoCDVersion
		}
		return ""
	}
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		return image[i+1:]
	}
	return ""
}

func planned(cluster, action string, objects []map[string]any) []PlannedObject {
	out := make([]PlannedObject, 0, len(objects))
	for _, o := range objects {
		k := keyOf(o)
		out = append(out, PlannedObject{Cluster: cluster, Action: action, Kind: k.Kind, Namespace: k.Namespace, Name: k.Name})
	}
	return out
}

func receiptObjects(cluster, action string, receipt []persistence.ClusterObject) []PlannedObject {
	out := make([]PlannedObject, 0, len(receipt))
	for _, o := range receipt {
		c := o.Cluster
		if c == "" {
			c = cluster
		}
		out = append(out, PlannedObject{Cluster: c, Action: action, Kind: o.Kind, Namespace: o.Namespace, Name: o.Name})
	}
	return out
}

func busyStatus(status string) bool {
	return status == StatusInstalling || status == StatusRemoving || status == StatusConnecting || status == StatusDisconnecting
}

// HubPreview is the read-only Preview of a hub action.
func (s *Service) HubPreview(ctx context.Context, org, key, action, actor string) (Preview, error) {
	p, err := s.planHub(ctx, org, key, action)
	if err != nil {
		return Preview{}, err
	}
	s.seal(p, org, actor)
	return p.preview, nil
}

// HubApply starts a confirmed hub action and returns its operation ID.
func (s *Service) HubApply(ctx context.Context, org, key, actor, token string) (string, error) {
	return s.apply(ctx, org, actor, token, func(action, _ string) (*plan, error) {
		return s.planHub(ctx, org, key, action)
	})
}

func (s *Service) planHub(ctx context.Context, org, key, action string) (*plan, error) {
	switch action {
	case HubInstall, HubAdopt, HubUpgrade, HubRemove:
	default:
		return nil, ErrInvalid
	}
	conn, err := s.kubernetesConnection(ctx, org, key)
	if err != nil {
		return nil, err
	}
	hub, err := s.repo.GetArgoHub(ctx, org)
	hasHub := err == nil
	if err != nil && !errors.Is(err, persistence.ErrNotFound) {
		return nil, err
	}
	spokes, err := s.repo.ListArgoSpokes(ctx, org)
	if err != nil {
		return nil, err
	}
	reg, err := s.loadRegistry(ctx, org)
	if err != nil {
		return nil, err
	}
	t := Target{Organization: org, Connection: key}
	p := &plan{preview: newPreview(action), kind: "HUB_" + action, subject: key}
	p.digest = map[string]any{"kind": p.kind, "connection": key, "connectionVersion": conn.Version, "catalog": CatalogVersion,
		"registry": reg.settings.Version, "hub": []any{hasHub, hub.ConnectionKey, hub.Version, hub.Status}, "spokes": len(spokes)}
	if conn.Status != application.ConnectionReady {
		p.preview.block(ReasonConnectionUnavailable, key)
		return p, nil
	}
	if hasHub && busyStatus(hub.Status) {
		p.preview.block(ReasonClusterBusy, hub.ConnectionKey)
	}
	det, err := s.detectArgo(ctx, t)
	if err != nil {
		p.preview.Checks = append(p.preview.Checks, Check{Key: "cluster", Status: "FAIL", ReasonCode: ReasonClusterUnavailable})
		p.preview.block(ReasonClusterUnavailable, key)
		return p, nil
	}
	p.preview.Checks = append(p.preview.Checks, Check{Key: "cluster", Status: "PASS"})
	p.preview.Detected = &det
	p.digest["detected"] = det
	switch action {
	case HubInstall, HubUpgrade:
		s.planHubApply(ctx, p, org, key, action, hub, hasHub, det, reg)
	case HubAdopt:
		s.planHubAdopt(ctx, p, org, key, hub, hasHub, det, reg)
	case HubRemove:
		if err := s.planHubRemove(ctx, p, org, key, hub, hasHub, det, spokes); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (s *Service) planHubApply(ctx context.Context, p *plan, org, key, action string, hub persistence.ArgoHub, hasHub bool, det Detected, reg registryState) {
	force := false
	if action == HubInstall {
		if hasHub && (hub.ConnectionKey != key || hub.Status == StatusReady) {
			p.preview.block(ReasonHubExists, hub.ConnectionKey)
		}
		switch det.Owner {
		case ownerForeign:
			p.preview.block(ReasonForeignOwner, ArgoNamespace)
		case ownerUnmanaged:
			p.preview.block(ReasonArgoCDExists, ArgoNamespace)
		}
	} else {
		if !hasHub || hub.ConnectionKey != key {
			p.preview.block(ReasonNotHub, key)
			return
		}
		if det.Owner == ownerForeign {
			p.preview.block(ReasonForeignOwner, ArgoNamespace)
		}
		if hub.Status == StatusReady && hub.InstalledVersion == ArgoCDVersion && hub.CatalogVersion == CatalogVersion {
			p.preview.block(ReasonUpToDate, ArgoCDVersion)
		}
		force = hub.Ownership == OwnershipAdopted
	}
	s.checkArtifacts(ctx, &p.preview, reg, HubArtifacts())
	if !reg.ok {
		return
	}
	manifest, err := RenderHub(s.owner(org), reg.public(), reg.settings.CAPEM, reg.pull)
	if err != nil {
		p.preview.block(ReasonApplyFailed, "")
		return
	}
	p.preview.Objects = planned("hub", "APPLY", manifest.Objects)
	p.steps = []string{"apply", "rollout", "record"}
	t := Target{Organization: org, Connection: key}
	ownership := OwnershipInstalled
	if hasHub {
		ownership = hub.Ownership
	}
	p.register = func(ctx context.Context, _ string) error {
		now := s.now()
		if !hasHub {
			return s.repo.SaveArgoHub(ctx, 0, persistence.ArgoHub{OrganizationKey: org, ConnectionKey: key, ConnectionVersion: p.digest["connectionVersion"].(int64),
				Status: StatusInstalling, Ownership: OwnershipInstalled, CatalogVersion: CatalogVersion, Version: 1, CreatedAt: now, UpdatedAt: now})
		}
		next := hub
		next.Status, next.ReasonCode, next.UpdatedAt, next.Version = StatusInstalling, "", now, hub.Version+1
		return s.repo.SaveArgoHub(ctx, hub.Version, next)
	}
	p.execute = func(r *run) error {
		var applied []persistence.ClusterObject
		err := r.step("apply", func(ctx context.Context) error {
			objs, err := s.cluster.Apply(ctx, t, manifest.Objects, force)
			for i := range objs {
				objs[i].Cluster = "hub"
			}
			applied = objs
			if err != nil {
				return fail(ReasonApplyFailed, err)
			}
			return nil
		})
		if err == nil {
			err = r.step("rollout", func(ctx context.Context) error {
				for _, w := range manifest.Workloads {
					if err := s.cluster.WaitRollout(ctx, t, w, s.cfg.RolloutTimeout); err != nil {
						return fail(ReasonRolloutNotReady, err)
					}
				}
				return nil
			})
		}
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				return s.updateHub(ctx, org, func(h *persistence.ArgoHub) {
					h.Status, h.ReasonCode, h.Ownership = StatusReady, "", ownership
					h.InstalledVersion, h.CatalogVersion = ArgoCDVersion, CatalogVersion
					h.Receipt = mergeReceipt(h.Receipt, applied)
				})
			})
		}
		if err != nil {
			code := reasonOf(err)
			_ = s.updateHub(context.Background(), org, func(h *persistence.ArgoHub) {
				h.Status, h.ReasonCode = StatusFailed, code
				h.Receipt = mergeReceipt(h.Receipt, applied)
			})
		}
		return err
	}
}

// adoptObjects are the objects an adopted hub labels; nothing else changes.
func adoptObjects(owner Owner, withLabels bool) []map[string]any {
	objs := []map[string]any{
		{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": ArgoNamespace}},
		{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "argocd-server", "namespace": ArgoNamespace}},
	}
	if withLabels {
		for _, o := range objs {
			setLabels(o, owner.labels("argocd"))
		}
	}
	return objs
}

func (s *Service) planHubAdopt(ctx context.Context, p *plan, org, key string, hub persistence.ArgoHub, hasHub bool, det Detected, reg registryState) {
	if hasHub {
		p.preview.block(ReasonHubExists, hub.ConnectionKey)
	}
	switch det.Owner {
	case ownerNone:
		p.preview.block(ReasonArgoCDMissing, ArgoNamespace)
	case ownerForeign:
		p.preview.block(ReasonForeignOwner, ArgoNamespace)
	}
	// Spoke probes run on the hub: the probe image must be mirrored.
	s.checkArtifacts(ctx, &p.preview, reg, []Artifact{probeImage})
	objs := adoptObjects(s.owner(org), true)
	p.preview.Objects = planned("hub", "LABEL", objs)
	p.steps = []string{"label", "record"}
	t := Target{Organization: org, Connection: key}
	p.register = func(ctx context.Context, _ string) error {
		now := s.now()
		return s.repo.SaveArgoHub(ctx, 0, persistence.ArgoHub{OrganizationKey: org, ConnectionKey: key, ConnectionVersion: p.digest["connectionVersion"].(int64),
			Status: StatusInstalling, Ownership: OwnershipAdopted, CatalogVersion: CatalogVersion, InstalledVersion: det.Version, Version: 1, CreatedAt: now, UpdatedAt: now})
	}
	p.execute = func(r *run) error {
		var applied []persistence.ClusterObject
		err := r.step("label", func(ctx context.Context) error {
			objs, err := s.cluster.Apply(ctx, t, objs, false)
			for i := range objs {
				objs[i].Cluster = "hub"
			}
			applied = objs
			if err != nil {
				return fail(ReasonApplyFailed, err)
			}
			return nil
		})
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				return s.updateHub(ctx, org, func(h *persistence.ArgoHub) {
					h.Status, h.ReasonCode, h.Receipt = StatusReady, "", applied
				})
			})
		}
		if err != nil {
			code := reasonOf(err)
			_ = s.updateHub(context.Background(), org, func(h *persistence.ArgoHub) {
				h.Status, h.ReasonCode, h.Receipt = StatusFailed, code, mergeReceipt(h.Receipt, applied)
			})
		}
		return err
	}
}

func (s *Service) planHubRemove(ctx context.Context, p *plan, org, key string, hub persistence.ArgoHub, hasHub bool, det Detected, spokes []persistence.ArgoSpoke) error {
	if !hasHub || hub.ConnectionKey != key {
		p.preview.block(ReasonNotHub, key)
		return nil
	}
	t := Target{Organization: org, Connection: key}
	if len(spokes) > 0 {
		p.preview.block(ReasonTargetsRemain, "spokes:"+strconv.Itoa(len(spokes)))
	}
	addons, err := s.repo.ListClusterAddons(ctx, org, "")
	if err != nil {
		return err
	}
	if len(addons) > 0 {
		p.preview.block(ReasonTargetsRemain, "addons:"+strconv.Itoa(len(addons)))
	}
	if det.Owner != ownerNone {
		apps, err := s.cluster.List(ctx, t, applicationAPI, "Application", ArgoNamespace)
		if err != nil {
			p.preview.block(ReasonClusterUnavailable, key)
		} else if len(apps) > 0 {
			p.preview.block(ReasonTargetsRemain, "applications:"+strconv.Itoa(len(apps)))
		}
		p.digest["applications"] = len(apps)
	}
	p.digest["receipt"] = hub.Receipt
	adopted := hub.Ownership == OwnershipAdopted
	if adopted {
		p.preview.Objects = receiptObjects("hub", "UNLABEL", hub.Receipt)
		p.steps = []string{"unlabel", "record"}
	} else {
		p.preview.Objects = receiptObjects("hub", "DELETE", hub.Receipt)
		p.steps = []string{"delete", "record"}
	}
	p.register = func(ctx context.Context, _ string) error {
		next := hub
		next.Status, next.ReasonCode, next.UpdatedAt, next.Version = StatusRemoving, "", s.now(), hub.Version+1
		return s.repo.SaveArgoHub(ctx, hub.Version, next)
	}
	p.execute = func(r *run) error {
		var err error
		if adopted {
			err = r.step("unlabel", func(ctx context.Context) error {
				if _, err := s.cluster.Apply(ctx, t, adoptObjects(s.owner(org), false), false); err != nil {
					return fail(ReasonApplyFailed, err)
				}
				return nil
			})
		} else {
			err = r.step("delete", func(ctx context.Context) error {
				return s.deleteReceipt(ctx, map[string]Target{"hub": t, "": t}, hub.Receipt)
			})
		}
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				cur, err := s.repo.GetArgoHub(ctx, org)
				if err != nil {
					return err
				}
				return s.repo.DeleteArgoHub(ctx, org, cur.Version)
			})
		}
		if err != nil {
			code := reasonOf(err)
			_ = s.updateHub(context.Background(), org, func(h *persistence.ArgoHub) { h.Status, h.ReasonCode = StatusFailed, code })
		}
		return err
	}
	return nil
}

// updateHub applies change to the current hub record with compare-and-set,
// retrying once after a concurrent sweep.
func (s *Service) updateHub(ctx context.Context, org string, change func(*persistence.ArgoHub)) error {
	for attempt := 0; attempt < 3; attempt++ {
		hub, err := s.repo.GetArgoHub(ctx, org)
		if err != nil {
			return err
		}
		next := hub
		change(&next)
		next.Version, next.UpdatedAt = hub.Version+1, s.now()
		err = s.repo.SaveArgoHub(ctx, hub.Version, next)
		if !errors.Is(err, persistence.ErrVersionConflict) {
			return err
		}
	}
	return persistence.ErrVersionConflict
}
