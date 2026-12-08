package clustersetup

import (
	"context"
	"encoding/base64"
	"errors"
	"sort"
	"strconv"
	"strings"

	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence"
)

// Add-on view statuses that have no stored row.
const (
	StatusNotInstalled = "NOT_INSTALLED"
	StatusExternal     = "EXTERNAL"
	StatusForeign      = "FOREIGN"
	StatusDrift        = "DRIFT"
	OwnershipPlatform  = "PLATFORM"

	// AddonProject is the AppProject of every platform add-on Application.
	AddonProject = "orchestrator-addons"
	// ChartsRepoSecret registers the internal Helm OCI chart repository.
	ChartsRepoSecret = "orchestrator-harbor-charts"
	// AllNamespaces asks Cluster.List for every namespace.
	AllNamespaces = "*"

	argoTrackingID  = "argocd.argoproj.io/tracking-id"
	argoSecretType  = "argocd.argoproj.io/secret-type"
	argoFinalizer   = "resources-finalizer.argocd.argoproj.io"
	labelAddon      = "orchestrator.io/addon"
	addonAppPrefix  = "orch-addon-"
	ownerUnmanagedA = "UNMANAGED"
)

// AddonApplicationName is the hub Application of an add-on on one account.
func AddonApplicationName(org, account, addon string) string {
	return addonAppPrefix + addon + "-" + shortHash(org, account)
}

// addonState is everything an add-on decision reads.
type addonState struct {
	addon   Addon
	row     persistence.ClusterAddon
	hasRow  bool
	status  string
	owner   string
	app     map[string]any
	hasApp  bool
	reason  string
	present bool // detected on the spoke, by anyone
}

func (s *Service) addonRow(ctx context.Context, org, key, addon string) (persistence.ClusterAddon, bool, error) {
	rows, err := s.repo.ListClusterAddons(ctx, org, key)
	if err != nil {
		return persistence.ClusterAddon{}, false, err
	}
	for _, r := range rows {
		if r.AddonKey == addon {
			return r, true, nil
		}
	}
	return persistence.ClusterAddon{}, false, nil
}

// observe reads the stored row, the hub Application and the spoke.
func (s *Service) observeAddon(ctx context.Context, org, key string, a Addon, hub Target, spoke Target, hubReady bool) (addonState, error) {
	st := addonState{addon: a, owner: "NONE"}
	row, ok, err := s.addonRow(ctx, org, key, a.Key)
	if err != nil {
		return st, err
	}
	st.row, st.hasRow = row, ok
	if hubReady {
		app, found, err := s.cluster.Get(ctx, hub, applicationAPI, "Application", ArgoNamespace, AddonApplicationName(org, key, a.Key))
		if err != nil {
			return st, err
		}
		st.app, st.hasApp = app, found
	}
	present, foreign, err := s.detectAddon(ctx, spoke, a, org, key)
	if err != nil {
		return st, err
	}
	st.present = present
	switch {
	case st.hasRow:
		st.owner = "SELF"
		st.status, st.reason = row.Status, row.ReasonCode
		switch {
		case row.Status != StatusReady:
		case row.Ownership == OwnershipAdopted && !st.hasApp:
			// Adopted as found: not delivered by Argo CD until upgraded.
			if !present {
				st.status, st.reason = StatusDrift, ReasonAddonMissing
			}
		default:
			st.status, st.reason = liveAddonStatus(a, row, st.app, st.hasApp)
		}
	case st.hasApp && s.ownerOf(org, st.app) == ownerForeign:
		st.status, st.owner = StatusForeign, "FOREIGN"
	case foreign:
		st.status, st.owner = StatusForeign, "FOREIGN"
	case present:
		st.status, st.owner = StatusExternal, ownerUnmanagedA
	default:
		st.status = StatusNotInstalled
	}
	return st, nil
}

// detectAddon reports whether the add-on is on the spoke and whether an
// Argo CD Application other than ours tracks it.
func (s *Service) detectAddon(ctx context.Context, spoke Target, a Addon, org, key string) (bool, bool, error) {
	ours := AddonApplicationName(org, key, a.Key)
	for _, d := range a.Detect {
		obj, found, err := s.cluster.Get(ctx, spoke, d.APIVersion, d.Kind, d.Namespace, d.Name)
		if err != nil {
			return false, false, err
		}
		if !found {
			continue
		}
		md, _ := obj["metadata"].(map[string]any)
		ann, _ := md["annotations"].(map[string]any)
		if tracking, _ := ann[argoTrackingID].(string); tracking != "" && !strings.HasPrefix(tracking, ours+":") {
			return true, true, nil
		}
		return true, false, nil
	}
	return false, false, nil
}

// liveAddonStatus refines a READY row with the Application's status.
func liveAddonStatus(a Addon, row persistence.ClusterAddon, app map[string]any, found bool) (string, string) {
	if !found {
		return StatusDrift, ReasonSyncFailed
	}
	status, _ := app["status"].(map[string]any)
	sync, _ := status["sync"].(map[string]any)
	health, _ := status["health"].(map[string]any)
	if h, _ := health["status"].(string); h == "Degraded" || h == "Missing" {
		return StatusFailed, ReasonSyncFailed
	}
	if st, _ := sync["status"].(string); st == "OutOfSync" {
		return StatusDrift, ""
	}
	if row.InstalledVersion != a.Version || row.CatalogVersion != CatalogVersion {
		return StatusDrift, ""
	}
	return StatusReady, ""
}

// AddonStatuses lists the catalog add-ons of one Kubernetes account.
func (s *Service) AddonStatuses(ctx context.Context, org, key string) (AddonsView, error) {
	if _, err := s.kubernetesConnection(ctx, org, key); err != nil {
		return AddonsView{}, err
	}
	view := AddonsView{CatalogVersion: CatalogVersion, Addons: []AddonStatus{}}
	hub, hubReady := s.ReadyHub(ctx, org)
	_, isSpoke := s.ReadySpoke(ctx, org, key)
	view.Spoke = isSpoke && hubReady
	hubT := Target{Organization: org, Connection: hub.ConnectionKey}
	spokeT := Target{Organization: org, Connection: key}
	for _, a := range addonCatalog {
		row := AddonStatus{Key: a.Key, Name: a.Name, CatalogVersion: CatalogVersion, Version: a.Version, Requires: append([]string{}, a.Requires...)}
		st, err := s.observeAddon(ctx, org, key, a, hubT, spokeT, hubReady)
		if err != nil {
			row.Status, row.Owner, row.ReasonCode = "UNKNOWN", "NONE", ReasonClusterUnavailable
		} else {
			row.Status, row.Owner, row.ReasonCode = st.status, st.owner, st.reason
			if st.hasRow {
				row.InstalledVersion = st.row.InstalledVersion
			}
		}
		view.Addons = append(view.Addons, row)
	}
	return view, nil
}

// AddonPreview is the read-only Preview of an add-on action.
func (s *Service) AddonPreview(ctx context.Context, org, key, addon, action, actor string) (Preview, error) {
	p, err := s.planAddon(ctx, org, key, addon, action)
	if err != nil {
		return Preview{}, err
	}
	s.seal(p, org, actor)
	return p.preview, nil
}

// AddonApply starts a confirmed add-on action.
func (s *Service) AddonApply(ctx context.Context, org, key, addon, actor, token string) (string, error) {
	if _, ok := findAddon(addon); !ok {
		return "", ErrNotFound
	}
	return s.apply(ctx, org, actor, token, func(action, param string) (*plan, error) {
		if param != addon {
			return nil, ErrInvalid
		}
		return s.planAddon(ctx, org, key, addon, action)
	})
}

func validAddonAction(action string) bool {
	return action == HubInstall || action == HubAdopt || action == HubUpgrade || action == HubRemove
}

func (s *Service) planAddon(ctx context.Context, org, key, addonKey, action string) (*plan, error) {
	a, ok := findAddon(addonKey)
	if !ok {
		return nil, ErrNotFound
	}
	if !validAddonAction(action) {
		return nil, ErrInvalid
	}
	conn, err := s.kubernetesConnection(ctx, org, key)
	if err != nil {
		return nil, err
	}
	reg, err := s.loadRegistry(ctx, org)
	if err != nil {
		return nil, err
	}
	p := &plan{preview: newPreview(action), kind: "ADDON_" + action, subject: addonKey, connection: key, param: addonKey}
	hub, hubReady := s.ReadyHub(ctx, org)
	spoke, spokeReady := s.ReadySpoke(ctx, org, key)
	p.digest = map[string]any{"kind": p.kind, "connection": key, "connectionVersion": conn.Version, "catalog": CatalogVersion,
		"registry": reg.settings.Version, "hub": []any{hub.ConnectionKey, hub.Version, hubReady}, "spoke": []any{spoke.Version, spokeReady}}
	if !hubReady {
		p.preview.block(ReasonHubNotReady, "")
		return p, nil
	}
	if !spokeReady {
		p.preview.block(ReasonNotSpoke, key)
		return p, nil
	}
	hubT := Target{Organization: org, Connection: hub.ConnectionKey}
	spokeT := Target{Organization: org, Connection: key}
	st, err := s.observeAddon(ctx, org, key, a, hubT, spokeT, true)
	if err != nil {
		p.preview.Checks = append(p.preview.Checks, Check{Key: "cluster", Status: "FAIL", ReasonCode: ReasonClusterUnavailable})
		p.preview.block(ReasonClusterUnavailable, key)
		return p, nil
	}
	p.preview.Checks = append(p.preview.Checks, Check{Key: "cluster", Status: "PASS"})
	p.digest["addon"] = []any{st.status, st.row.Version, st.hasApp, uidOf(st.app), st.present}
	if busyStatus(st.status) {
		p.preview.block(ReasonClusterBusy, key)
	}
	switch action {
	case HubInstall, HubAdopt, HubUpgrade:
		s.planAddonApply(ctx, p, org, key, action, a, st, hub, spoke, reg)
	case HubRemove:
		s.planAddonRemove(ctx, p, org, key, a, st, hubT, spokeT)
	}
	return p, nil
}

func (s *Service) planAddonApply(ctx context.Context, p *plan, org, key, action string, a Addon, st addonState, hub persistence.ArgoHub, spoke persistence.ArgoSpoke, reg registryState) {
	switch action {
	case HubInstall:
		switch {
		case st.status == StatusForeign:
			p.preview.block(ReasonForeignOwner, a.Key)
		case st.status == StatusExternal:
			p.preview.block(ReasonAddonExists, a.Key)
		case st.hasRow && st.row.Status != StatusFailed && st.row.Status != StatusOutcomeUnknown:
			p.preview.block(ReasonAddonExists, a.Key)
		}
	case HubAdopt:
		if st.status != StatusExternal {
			p.preview.block(ReasonAddonMissing, a.Key)
		}
	case HubUpgrade:
		if !st.hasRow {
			p.preview.block(ReasonAddonMissing, a.Key)
		} else if st.status == StatusReady && st.hasApp {
			p.preview.block(ReasonUpToDate, a.Version)
		}
	}
	if action == HubAdopt {
		s.planAddonAdopt(ctx, p, org, key, a, st)
		return
	}
	for _, req := range a.Requires {
		dep, _ := findAddon(req)
		ds, err := s.observeAddon(ctx, org, key, dep, Target{Organization: org, Connection: hub.ConnectionKey}, Target{Organization: org, Connection: key}, true)
		if err != nil || !(ds.status == StatusReady || ds.status == StatusDrift || ds.status == StatusExternal) {
			p.preview.block(ReasonAddonMissing, req)
		}
	}
	s.checkArtifacts(ctx, &p.preview, reg, a.Artifacts())
	if !reg.ok {
		return
	}
	hubT := Target{Organization: org, Connection: hub.ConnectionKey}
	spokeT := Target{Organization: org, Connection: key}
	// Spoke: the release namespace (only when absent) and its pull Secret.
	var spokeObjs []map[string]any
	owner := s.owner(org)
	createNamespace := false
	if a.Namespace != "" {
		_, found, err := s.cluster.Get(ctx, spokeT, "v1", "Namespace", "", a.Namespace)
		if err != nil {
			p.preview.block(ReasonClusterUnavailable, key)
			return
		}
		createNamespace = !found
		p.digest["namespace"] = found
		if createNamespace {
			ns := map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": a.Namespace}}
			setLabels(ns, owner.labels("addon"))
			spokeObjs = append(spokeObjs, ns)
		}
		if reg.pull != nil {
			secret, err := pullSecret(owner, reg.public(), a.Namespace, *reg.pull)
			if err != nil {
				p.preview.block(ReasonApplyFailed, "")
				return
			}
			spokeObjs = append(spokeObjs, secret)
		}
	}
	hubObjs, err := s.addonHubObjects(ctx, org, key, a, reg, spoke)
	if err != nil {
		p.preview.block(ReasonClusterUnavailable, hub.ConnectionKey)
		return
	}
	p.preview.Objects = append(planned("spoke", "APPLY", spokeObjs), planned("hub", "APPLY", hubObjs)...)
	p.steps = []string{"prepare", "application", "sync", "record"}
	ownership := OwnershipPlatform
	if st.hasRow && st.row.Ownership == OwnershipAdopted {
		ownership = OwnershipAdopted
	}
	p.register = func(ctx context.Context, _ string) error {
		now := s.now()
		if !st.hasRow {
			return s.repo.SaveClusterAddon(ctx, 0, persistence.ClusterAddon{ID: ids.New(), OrganizationKey: org, ConnectionKey: key, AddonKey: a.Key,
				CatalogVersion: CatalogVersion, Ownership: ownership, Status: StatusInstalling, Version: 1, CreatedAt: now, UpdatedAt: now})
		}
		next := st.row
		next.Status, next.ReasonCode, next.UpdatedAt, next.Version = StatusInstalling, "", now, st.row.Version+1
		return s.repo.SaveClusterAddon(ctx, st.row.Version, next)
	}
	appName := AddonApplicationName(org, key, a.Key)
	p.execute = func(r *run) error {
		var spokeApplied, hubApplied []persistence.ClusterObject
		err := r.step("prepare", func(ctx context.Context) error {
			if len(spokeObjs) == 0 {
				return nil
			}
			objs, err := s.cluster.Apply(ctx, spokeT, spokeObjs, false)
			for i := range objs {
				objs[i].Cluster = "spoke"
			}
			spokeApplied = objs
			if err != nil {
				return fail(ReasonApplyFailed, err)
			}
			return nil
		})
		if err == nil {
			err = r.step("application", func(ctx context.Context) error {
				objs, err := s.cluster.Apply(ctx, hubT, hubObjs, false)
				for i := range objs {
					objs[i].Cluster = "hub"
				}
				hubApplied = objs
				if err != nil {
					return fail(ReasonApplyFailed, err)
				}
				return nil
			})
		}
		if err == nil {
			err = r.step("sync", func(ctx context.Context) error {
				perr := s.poll(ctx, s.cfg.SyncTimeout, func(ctx context.Context) (bool, error) {
					app, found, err := s.cluster.Get(ctx, hubT, applicationAPI, "Application", ArgoNamespace, appName)
					if err != nil || !found {
						return false, nil
					}
					return applicationSynced(app, a), nil
				})
				if perr != nil {
					return fail(ReasonSyncFailed, perr)
				}
				return nil
			})
		}
		// Shared hub objects (repository Secrets, AppProject) belong to the hub
		// receipt; the add-on keeps its spoke objects and Application.
		var shared, own []persistence.ClusterObject
		for _, o := range hubApplied {
			if o.Kind == "Application" {
				own = append(own, o)
			} else {
				shared = append(shared, o)
			}
		}
		if len(shared) > 0 {
			_ = s.updateHub(context.Background(), org, func(h *persistence.ArgoHub) { h.Receipt = mergeReceipt(h.Receipt, shared) })
		}
		created := spokeApplied
		if !createNamespace {
			created = withoutKind(created, "Namespace")
		}
		receipt := append(created, own...)
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				return s.updateAddon(ctx, org, key, a.Key, func(row *persistence.ClusterAddon) {
					row.Status, row.ReasonCode, row.Ownership = StatusReady, "", ownership
					row.InstalledVersion, row.CatalogVersion = a.Version, CatalogVersion
					row.Receipt = mergeReceipt(row.Receipt, receipt)
					for _, o := range own {
						row.ApplicationUID = o.UID
					}
				})
			})
		}
		if err != nil {
			code := reasonOf(err)
			_ = s.updateAddon(context.Background(), org, key, a.Key, func(row *persistence.ClusterAddon) {
				row.Status, row.ReasonCode = StatusFailed, code
				row.Receipt = mergeReceipt(row.Receipt, receipt)
			})
		}
		return err
	}
}

// adoptTargets are the detected objects an adoption labels; nothing else
// changes until an explicit upgrade hands the add-on to Argo CD.
func (s *Service) adoptTargets(ctx context.Context, spoke Target, a Addon, owner Owner, withLabels bool) ([]map[string]any, error) {
	var objs []map[string]any
	for _, d := range a.Detect {
		_, found, err := s.cluster.Get(ctx, spoke, d.APIVersion, d.Kind, d.Namespace, d.Name)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		md := map[string]any{"name": d.Name}
		if d.Namespace != "" {
			md["namespace"] = d.Namespace
		}
		o := map[string]any{"apiVersion": d.APIVersion, "kind": d.Kind, "metadata": md}
		if withLabels {
			labels := owner.labels("addon")
			labels[labelAddon] = a.Key
			setLabels(o, labels)
		}
		objs = append(objs, o)
	}
	return objs, nil
}

func (s *Service) planAddonAdopt(ctx context.Context, p *plan, org, key string, a Addon, st addonState) {
	spokeT := Target{Organization: org, Connection: key}
	objs, err := s.adoptTargets(ctx, spokeT, a, s.owner(org), true)
	if err != nil {
		p.preview.block(ReasonClusterUnavailable, key)
		return
	}
	p.preview.Objects = planned("spoke", "LABEL", objs)
	p.steps = []string{"label", "record"}
	p.register = func(ctx context.Context, _ string) error {
		now := s.now()
		return s.repo.SaveClusterAddon(ctx, 0, persistence.ClusterAddon{ID: ids.New(), OrganizationKey: org, ConnectionKey: key, AddonKey: a.Key,
			CatalogVersion: CatalogVersion, Ownership: OwnershipAdopted, Status: StatusInstalling, Version: 1, CreatedAt: now, UpdatedAt: now})
	}
	p.execute = func(r *run) error {
		err := r.step("label", func(ctx context.Context) error {
			if _, err := s.cluster.Apply(ctx, spokeT, objs, false); err != nil {
				return fail(ReasonApplyFailed, err)
			}
			return nil
		})
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				return s.updateAddon(ctx, org, key, a.Key, func(row *persistence.ClusterAddon) { row.Status, row.ReasonCode = StatusReady, "" })
			})
		}
		if err != nil {
			code := reasonOf(err)
			_ = s.updateAddon(context.Background(), org, key, a.Key, func(row *persistence.ClusterAddon) { row.Status, row.ReasonCode = StatusFailed, code })
		}
		return err
	}
}

func withoutKind(objs []persistence.ClusterObject, kind string) []persistence.ClusterObject {
	out := objs[:0:0]
	for _, o := range objs {
		if o.Kind != kind {
			out = append(out, o)
		}
	}
	return out
}

// applicationSynced is true when Argo CD synced the pinned revision and the
// add-on is healthy.
func applicationSynced(app map[string]any, a Addon) bool {
	status, _ := app["status"].(map[string]any)
	sync, _ := status["sync"].(map[string]any)
	health, _ := status["health"].(map[string]any)
	st, _ := sync["status"].(string)
	h, _ := health["status"].(string)
	rev, _ := sync["revision"].(string)
	want := a.Source.Tag
	if a.Source.Kind == ArtifactFiles {
		want = a.Source.Digest
	}
	return st == "Synced" && h == "Healthy" && rev == want
}

// addonHubObjects are the repository Secret, the AppProject and the
// Application on the hub.
func (s *Service) addonHubObjects(ctx context.Context, org, key string, a Addon, reg registryState, spoke persistence.ArgoSpoke) ([]map[string]any, error) {
	owner := s.owner(org)
	r := reg.public()
	repoURL, repoSecret, repoType := chartsRepoURL(r), ChartsRepoSecret, "helm"
	if a.Source.Kind == ArtifactFiles {
		repoURL, repoSecret, repoType = filesRepoURL(a.Source, r), "orchestrator-harbor-"+a.Key, "oci"
	}
	data := map[string]any{"name": repoSecret, "type": repoType, "url": repoURL}
	if repoType == "helm" {
		data["enableOCI"] = "true"
	}
	if reg.pull != nil {
		data["username"], data["password"] = reg.pull.Username, reg.pull.Password
	}
	enc := map[string]any{}
	for k, v := range data {
		enc[k] = base64.StdEncoding.EncodeToString([]byte(v.(string)))
	}
	secret := map[string]any{"apiVersion": "v1", "kind": "Secret", "type": "Opaque",
		"metadata": map[string]any{"name": repoSecret, "namespace": ArgoNamespace}, "data": enc}
	labels := owner.labels("argocd-repository")
	labels[argoSecretType] = "repository"
	setLabels(secret, labels)

	spokes, err := s.repo.ListArgoSpokes(ctx, org)
	if err != nil {
		return nil, err
	}
	var destinations []any
	var servers []string
	for _, sp := range spokes {
		if sp.Status == StatusReady || sp.ConnectionKey == spoke.ConnectionKey {
			servers = append(servers, SpokeServer(sp))
		}
	}
	sort.Strings(servers)
	for _, srv := range servers {
		destinations = append(destinations, map[string]any{"server": srv, "namespace": "*"})
	}
	var sources []any
	sources = append(sources, chartsRepoURL(r))
	for _, ad := range addonCatalog {
		if ad.Source.Kind == ArtifactFiles {
			sources = append(sources, filesRepoURL(ad.Source, r))
		}
	}
	project := map[string]any{"apiVersion": applicationAPI, "kind": "AppProject",
		"metadata": map[string]any{"name": AddonProject, "namespace": ArgoNamespace},
		"spec": map[string]any{"description": "Orchestrator platform add-ons", "sourceRepos": sources, "destinations": destinations,
			"clusterResourceWhitelist": []any{map[string]any{"group": "*", "kind": "*"}}}}
	setLabels(project, owner.labels("addon-project"))

	source := map[string]any{"repoURL": repoURL}
	if a.Source.Kind == ArtifactFiles {
		source["targetRevision"], source["path"] = a.Source.Digest, "."
	} else {
		source["chart"], source["targetRevision"] = a.Source.chartName(), a.Source.Tag
		helm := map[string]any{"releaseName": a.Source.chartName()}
		if a.Values != nil {
			helm["valuesObject"] = a.Values(r)
		}
		source["helm"] = helm
	}
	dest := map[string]any{"server": SpokeServer(spoke)}
	if a.Namespace != "" {
		dest["namespace"] = a.Namespace
	}
	app := map[string]any{"apiVersion": applicationAPI, "kind": "Application",
		"metadata": map[string]any{"name": AddonApplicationName(org, key, a.Key), "namespace": ArgoNamespace, "finalizers": []any{argoFinalizer}},
		"spec": map[string]any{"project": AddonProject, "source": source, "destination": dest,
			"syncPolicy": map[string]any{"automated": map[string]any{"prune": true, "selfHeal": true},
				"syncOptions": []any{"ServerSideApply=true", "CreateNamespace=false"},
				"retry":       map[string]any{"limit": int64(5), "backoff": map[string]any{"duration": "10s", "factor": int64(2), "maxDuration": "3m"}}}}}
	appLabels := owner.labels("addon")
	appLabels[labelAddon] = a.Key
	setLabels(app, appLabels)
	return []map[string]any{secret, project, app}, nil
}

func chartsRepoURL(r Registry) string { return r.Host + "/" + r.Project + "/charts" }

func filesRepoURL(a Artifact, r Registry) string { return "oci://" + a.Repository(r) }

// SpokeServer is the Argo CD destination server of a spoke.
func SpokeServer(sp persistence.ArgoSpoke) string {
	if sp.InCluster {
		return inClusterServer
	}
	return "https://" + sp.Address
}

func (s *Service) planAddonRemove(ctx context.Context, p *plan, org, key string, a Addon, st addonState, hubT, spokeT Target) {
	if !st.hasRow {
		if st.status == StatusForeign {
			p.preview.block(ReasonForeignOwner, a.Key)
		} else {
			p.preview.block(ReasonAddonMissing, a.Key)
		}
		return
	}
	// Add-ons that depend on this one block removal while present.
	for _, other := range addonCatalog {
		for _, req := range other.Requires {
			if req != a.Key {
				continue
			}
			os, err := s.observeAddon(ctx, org, key, other, hubT, spokeT, true)
			if err != nil || os.status != StatusNotInstalled {
				p.preview.block(ReasonAddonInUse, other.Key)
			}
		}
	}
	counts := map[string]int{}
	for _, k := range a.InUse {
		items, err := s.cluster.List(ctx, spokeT, k.APIVersion, k.Kind, AllNamespaces)
		if err != nil {
			p.preview.block(ReasonClusterUnavailable, key)
			return
		}
		for _, it := range items {
			md, _ := it["metadata"].(map[string]any)
			if ns, _ := md["namespace"].(string); a.Namespace != "" && ns == a.Namespace {
				continue // created by the add-on itself
			}
			counts[k.Kind]++
		}
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p.preview.block(ReasonAddonInUse, k+":"+strconv.Itoa(counts[k]))
	}
	p.digest["inUse"] = counts
	for _, o := range st.row.Receipt {
		p.preview.Objects = append(p.preview.Objects, PlannedObject{Cluster: o.Cluster, Action: "DELETE", Kind: o.Kind, Namespace: o.Namespace, Name: o.Name})
	}
	p.steps = []string{"delete", "record"}
	row := st.row
	p.register = func(ctx context.Context, _ string) error {
		next := row
		next.Status, next.ReasonCode, next.UpdatedAt, next.Version = StatusRemoving, "", s.now(), row.Version+1
		return s.repo.SaveClusterAddon(ctx, row.Version, next)
	}
	p.execute = func(r *run) error {
		err := r.step("delete", func(ctx context.Context) error {
			// The Application first: its finalizer removes the release from the
			// spoke; then the namespace and pull Secret the platform created.
			var apps, rest []persistence.ClusterObject
			for _, o := range row.Receipt {
				if o.Kind == "Application" {
					apps = append(apps, o)
				} else {
					rest = append(rest, o)
				}
			}
			for _, o := range apps {
				if err := s.cluster.Delete(ctx, hubT, o); err != nil {
					return fail(ReasonDeleteFailed, err)
				}
				if err := s.poll(ctx, s.cfg.SyncTimeout, func(ctx context.Context) (bool, error) {
					_, found, err := s.cluster.Get(ctx, hubT, o.APIVersion, o.Kind, o.Namespace, o.Name)
					return err == nil && !found, nil
				}); err != nil {
					return fail(ReasonDeleteFailed, err)
				}
			}
			if row.Ownership == OwnershipAdopted && len(apps) == 0 {
				// Never delivered by the platform: only give the objects back.
				objs, err := s.adoptTargets(ctx, spokeT, a, s.owner(org), false)
				if err == nil && len(objs) > 0 {
					_, err = s.cluster.Apply(ctx, spokeT, objs, false)
				}
				if err != nil {
					return fail(ReasonApplyFailed, err)
				}
			}
			return s.deleteReceipt(ctx, map[string]Target{"hub": hubT, "spoke": spokeT}, rest)
		})
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				cur, ok, err := s.addonRow(ctx, org, key, a.Key)
				if err != nil || !ok {
					return err
				}
				return s.repo.DeleteClusterAddon(ctx, org, key, a.Key, cur.Version)
			})
		}
		if err != nil {
			code := reasonOf(err)
			_ = s.updateAddon(context.Background(), org, key, a.Key, func(row *persistence.ClusterAddon) {
				row.Status, row.ReasonCode = StatusFailed, code
			})
		}
		return err
	}
}

func (s *Service) updateAddon(ctx context.Context, org, key, addon string, change func(*persistence.ClusterAddon)) error {
	for attempt := 0; attempt < 3; attempt++ {
		cur, ok, err := s.addonRow(ctx, org, key, addon)
		if err != nil {
			return err
		}
		if !ok {
			return persistence.ErrNotFound
		}
		next := cur
		change(&next)
		next.Version, next.UpdatedAt = cur.Version+1, s.now()
		err = s.repo.SaveClusterAddon(ctx, cur.Version, next)
		if !errors.Is(err, persistence.ErrVersionConflict) {
			return err
		}
	}
	return persistence.ErrVersionConflict
}
