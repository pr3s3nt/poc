package clustersetup

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"orchestrator/internal/ports/persistence"
)

// connectSpokes records both clusters as READY spokes of the stg hub.
func (h *harness) connectSpokes(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	for _, sp := range []persistence.ArgoSpoke{
		{ID: "sp-stg", OrganizationKey: testOrg, ConnectionKey: "stg", InCluster: true, Status: StatusReady, Version: 1},
		{ID: "sp-prd", OrganizationKey: testOrg, ConnectionKey: "prd", Address: "172.19.0.3:6443", Status: StatusReady, Version: 1},
	} {
		if err := h.repo.SaveArgoSpoke(ctx, 0, sp); err != nil {
			t.Fatal(err)
		}
	}
}

// argoSyncs makes the fake hub sync every Application to its target revision.
func (h *harness) argoSyncs(health string) {
	h.cluster.argo = func(app map[string]any) map[string]any {
		src := app["spec"].(map[string]any)["source"].(map[string]any)
		return map[string]any{"sync": map[string]any{"status": "Synced", "revision": src["targetRevision"]}, "health": map[string]any{"status": health}}
	}
}

func (h *harness) addon(t *testing.T, key, addon, action string) (Preview, OperationView) {
	t.Helper()
	ctx := context.Background()
	p, err := h.svc.AddonPreview(ctx, testOrg, key, addon, action, "pe")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != PreviewReady {
		return p, OperationView{}
	}
	id, err := h.svc.AddonApply(ctx, testOrg, key, addon, "pe", p.Token)
	if err != nil {
		t.Fatal(err)
	}
	return p, h.waitOp(t, id)
}

func addonStatus(t *testing.T, h *harness, key, addon string) AddonStatus {
	t.Helper()
	v, err := h.svc.AddonStatuses(context.Background(), testOrg, key)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range v.Addons {
		if a.Key == addon {
			return a
		}
	}
	t.Fatalf("add-on %s not listed", addon)
	return AddonStatus{}
}

func TestAddonInstallThroughHubApplication(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	p, err := h.svc.AddonPreview(ctx, testOrg, "prd", "traefik", HubInstall, "pe")
	if err == nil && !hasBlocker(p, ReasonRegistryMissing) && !hasBlocker(p, ReasonHubNotReady) {
		t.Fatalf("install without hub not blocked: %+v", p)
	}
	h.configureRegistry(t)
	h.installHub(t)
	p, _ = h.svc.AddonPreview(ctx, testOrg, "prd", "traefik", HubInstall, "pe")
	if !hasBlocker(p, ReasonNotSpoke) {
		t.Fatalf("install on a non-spoke not blocked: %+v", p.Blockers)
	}
	h.connectSpokes(t)
	h.argoSyncs("Healthy")

	// Traefik needs the Gateway API CRDs first.
	p, _ = h.svc.AddonPreview(ctx, testOrg, "prd", "traefik", HubInstall, "pe")
	if !hasBlocker(p, ReasonAddonMissing) || p.Token != "" {
		t.Fatalf("missing dependency not blocked: %+v", p.Blockers)
	}
	h.reg.missing["charts/traefik"] = true
	if _, op := h.addon(t, "prd", "gateway-api", HubInstall); op.Status != OpSucceeded {
		t.Fatalf("gateway-api install: %+v", op)
	}
	p, _ = h.svc.AddonPreview(ctx, testOrg, "prd", "traefik", HubInstall, "pe")
	if !hasBlocker(p, ReasonArtifactMissing) || hasBlocker(p, ReasonAddonMissing) {
		t.Fatalf("missing chart not reported: %+v", p.Blockers)
	}
	delete(h.reg.missing, "charts/traefik")
	if _, op := h.addon(t, "prd", "traefik", HubInstall); op.Status != OpSucceeded {
		t.Fatalf("traefik install: %+v", op)
	}

	hubT := Target{testOrg, "stg"}
	app, found, _ := h.cluster.Get(ctx, hubT, applicationAPI, "Application", ArgoNamespace, AddonApplicationName(testOrg, "prd", "traefik"))
	if !found {
		t.Fatal("Application not created on the hub")
	}
	spec := app["spec"].(map[string]any)
	src := spec["source"].(map[string]any)
	if spec["project"] != AddonProject || spec["destination"].(map[string]any)["server"] != "https://172.19.0.3:6443" ||
		src["repoURL"] != "harbor.local:8443/platform/charts" || src["chart"] != "traefik" || src["targetRevision"] != "43.1.0" {
		t.Fatalf("Application source/destination: %+v", spec)
	}
	b, _ := json.Marshal(app)
	if !strings.Contains(string(b), `"registry":"harbor.local:8443/platform","repository":"library/traefik"`) || strings.Contains(string(b), "docker.io") || !strings.Contains(string(b), PullSecretName) {
		t.Fatalf("values must point at the internal registry: %s", b)
	}
	if !strings.Contains(string(b), argoFinalizer) || labelsOf(app)[labelAddon] != "traefik" || labelsOf(app)[LabelManagedBy] != "inst-1" {
		t.Fatal("Application finalizer or labels missing")
	}
	files, _, _ := h.cluster.Get(ctx, hubT, applicationAPI, "Application", ArgoNamespace, AddonApplicationName(testOrg, "prd", "gateway-api"))
	fsrc := files["spec"].(map[string]any)["source"].(map[string]any)
	if fsrc["repoURL"] != "oci://harbor.local:8443/platform/k8s-manifests/gateway-api" || !strings.HasPrefix(fsrc["targetRevision"].(string), "sha256:") {
		t.Fatalf("files source must pin the digest: %+v", fsrc)
	}
	// Repository Secrets carry the pull robot; the chart one enables OCI.
	repo, found, _ := h.cluster.Get(ctx, hubT, "v1", "Secret", ArgoNamespace, ChartsRepoSecret)
	if !found || labelsOf(repo)[argoSecretType] != "repository" || repo["data"].(map[string]any)["enableOCI"] != "dHJ1ZQ==" {
		t.Fatalf("chart repository Secret: %+v", repo)
	}
	// The spoke gets the release namespace and its pull Secret.
	if !h.cluster.has("prd", "Namespace", "", "traefik") || !h.cluster.has("prd", "Secret", "traefik", PullSecretName) {
		t.Fatal("spoke namespace or pull secret missing")
	}
	st := addonStatus(t, h, "prd", "traefik")
	if st.Status != StatusReady || st.InstalledVersion != "v3.8.0" || st.Owner != "SELF" {
		t.Fatalf("status: %+v", st)
	}
	if hub, _ := h.repo.GetArgoHub(ctx, testOrg); !receiptHas(hub.Receipt, "AppProject", AddonProject) {
		t.Fatal("shared AppProject belongs to the hub receipt")
	}
	// The hub cannot be removed while add-ons remain.
	if hp, _ := h.svc.HubPreview(ctx, testOrg, "stg", HubRemove, "pe"); hp.Status != PreviewBlocked {
		t.Fatal("hub removal with add-ons not blocked")
	}
}

func receiptHas(r []persistence.ClusterObject, kind, name string) bool {
	for _, o := range r {
		if o.Kind == kind && o.Name == name {
			return true
		}
	}
	return false
}

func TestAddonDetectsExternalAndForeignInstalls(t *testing.T) {
	h := newHarness(t)
	h.configureRegistry(t)
	h.installHub(t)
	h.connectSpokes(t)
	h.argoSyncs("Healthy")
	ctx := context.Background()
	h.cluster.put("prd", map[string]any{"apiVersion": "apiregistration.k8s.io/v1", "kind": "APIService", "metadata": map[string]any{"name": "v1beta1.metrics.k8s.io"}})
	h.cluster.put("prd", map[string]any{"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"metadata": map[string]any{"name": "clusters.postgresql.cnpg.io", "annotations": map[string]any{argoTrackingID: "other-app:apiextensions.k8s.io/CustomResourceDefinition:/clusters.postgresql.cnpg.io"}}})
	if st := addonStatus(t, h, "prd", "metrics-server"); st.Status != StatusExternal {
		t.Fatalf("unmanaged install: %+v", st)
	}
	if st := addonStatus(t, h, "prd", "cloudnative-pg"); st.Status != StatusForeign {
		t.Fatalf("install tracked by another Application: %+v", st)
	}
	p, _ := h.svc.AddonPreview(ctx, testOrg, "prd", "metrics-server", HubInstall, "pe")
	if !hasBlocker(p, ReasonAddonExists) {
		t.Fatalf("install over an existing add-on not blocked: %+v", p.Blockers)
	}
	if p, _ := h.svc.AddonPreview(ctx, testOrg, "prd", "cloudnative-pg", HubAdopt, "pe"); p.Status != PreviewBlocked {
		t.Fatal("adopting a foreign add-on not blocked")
	}
	if _, op := h.addon(t, "prd", "metrics-server", HubAdopt); op.Status != OpSucceeded {
		t.Fatalf("adopt: %+v", op)
	}
	if row, ok, _ := h.svc.addonRow(ctx, testOrg, "prd", "metrics-server"); !ok || row.Ownership != OwnershipAdopted || len(row.Receipt) != 0 {
		t.Fatalf("adopted row: %+v", row)
	}
	// Adoption labels the existing install and creates no Application.
	api, _, _ := h.cluster.Get(ctx, Target{testOrg, "prd"}, "", "APIService", "", "v1beta1.metrics.k8s.io")
	if labelsOf(api)[LabelManagedBy] != "inst-1" || h.cluster.has("stg", "Application", ArgoNamespace, AddonApplicationName(testOrg, "prd", "metrics-server")) {
		t.Fatalf("adopt must only label: %+v", api)
	}
	if st := addonStatus(t, h, "prd", "metrics-server"); st.Status != StatusReady || st.Owner != "SELF" {
		t.Fatalf("adopted status: %+v", st)
	}
	// Removing an adopted add-on gives it back and deletes nothing.
	if _, op := h.addon(t, "prd", "metrics-server", HubRemove); op.Status != OpSucceeded {
		t.Fatalf("release adopted: %+v", op)
	}
	if !h.cluster.has("prd", "APIService", "", "v1beta1.metrics.k8s.io") {
		t.Fatal("releasing an adopted add-on deleted it")
	}
}

func TestAddonRemoveGuardsAndDeletesApplication(t *testing.T) {
	h := newHarness(t)
	h.configureRegistry(t)
	h.installHub(t)
	h.connectSpokes(t)
	h.argoSyncs("Healthy")
	ctx := context.Background()
	for _, a := range []string{"gateway-api", "traefik", "cloudnative-pg"} {
		if _, op := h.addon(t, "stg", a, HubInstall); op.Status != OpSucceeded {
			t.Fatalf("%s install: %+v", a, op)
		}
	}
	p, _ := h.svc.AddonPreview(ctx, testOrg, "stg", "gateway-api", HubRemove, "pe")
	if !hasBlocker(p, ReasonAddonInUse) {
		t.Fatalf("removing a dependency not blocked: %+v", p.Blockers)
	}
	h.cluster.put("stg", map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": map[string]any{"name": "db", "namespace": "shop"}})
	p, _ = h.svc.AddonPreview(ctx, testOrg, "stg", "cloudnative-pg", HubRemove, "pe")
	if len(p.Blockers) != 1 || p.Blockers[0].Code != ReasonAddonInUse || p.Blockers[0].Subject != "Cluster:1" {
		t.Fatalf("in-use custom resources not counted: %+v", p.Blockers)
	}
	delete(h.cluster.objects, objKey("stg", "Cluster", "shop", "db"))
	_, op := h.addon(t, "stg", "cloudnative-pg", HubRemove)
	if op.Status != OpSucceeded {
		t.Fatalf("remove: %+v", op)
	}
	if h.cluster.has("stg", "Application", ArgoNamespace, AddonApplicationName(testOrg, "stg", "cloudnative-pg")) || h.cluster.has("stg", "Namespace", "", "cnpg-system") {
		t.Fatal("Application or created namespace left behind")
	}
	if st := addonStatus(t, h, "stg", "cloudnative-pg"); st.Status != StatusNotInstalled {
		t.Fatalf("status after remove: %+v", st)
	}
}

func TestAddonSyncFailureMarksFailedAndAllowsRetry(t *testing.T) {
	h := newHarness(t)
	h.svc.cfg.SyncTimeout = 20 * 1e6 // 20ms
	h.configureRegistry(t)
	h.installHub(t)
	h.connectSpokes(t)
	h.argoSyncs("Degraded")
	_, op := h.addon(t, "prd", "metrics-server", HubInstall)
	if op.Status != OpFailed || op.ReasonCode != ReasonSyncFailed {
		t.Fatalf("degraded sync: %+v", op)
	}
	if st := addonStatus(t, h, "prd", "metrics-server"); st.Status != StatusFailed {
		t.Fatalf("status after failure: %+v", st)
	}
	h.argoSyncs("Healthy")
	if _, op := h.addon(t, "prd", "metrics-server", HubInstall); op.Status != OpSucceeded {
		t.Fatalf("retry: %+v", op)
	}
	// A catalog bump shows as drift and an upgrade becomes possible.
	row, _, _ := h.svc.addonRow(context.Background(), testOrg, "prd", "metrics-server")
	row.InstalledVersion = "v0.8.0"
	_ = h.repo.SaveClusterAddon(context.Background(), row.Version, func() persistence.ClusterAddon { r := row; r.Version++; return r }())
	if st := addonStatus(t, h, "prd", "metrics-server"); st.Status != StatusDrift {
		t.Fatalf("older version not shown as drift: %+v", st)
	}
	if _, op := h.addon(t, "prd", "metrics-server", HubUpgrade); op.Status != OpSucceeded {
		t.Fatalf("upgrade: %+v", op)
	}
}

func TestPackagingIsDeterministic(t *testing.T) {
	chart := []byte("chart-archive-bytes")
	a, err := PackChart("traefik", "43.1.0", chart)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := PackChart("traefik", "43.1.0", chart)
	if a.Digest() != b.Digest() || !strings.HasPrefix(a.Digest(), "sha256:") {
		t.Fatal("chart packaging is not deterministic")
	}
	var man struct {
		Config struct{ MediaType string } `json:"config"`
		Layers []struct {
			MediaType string
			Digest    string
		} `json:"layers"`
	}
	if err := json.Unmarshal(a.Manifest, &man); err != nil || man.Config.MediaType != MediaHelmConfig || len(man.Layers) != 1 ||
		man.Layers[0].MediaType != MediaHelmChart || man.Layers[0].Digest != DigestOf(chart) {
		t.Fatalf("chart manifest: %s", a.Manifest)
	}
	if string(a.Config.Data) != `{"apiVersion":"v2","name":"traefik","version":"43.1.0"}` {
		t.Fatalf("chart config: %s", a.Config.Data)
	}

	files := map[string][]byte{"standard-install.yaml": []byte("kind: List\n")}
	f1, err := PackFiles(files, []string{"standard-install.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	f2, _ := PackFiles(files, []string{"standard-install.yaml"})
	if f1.Digest() != f2.Digest() || !strings.Contains(string(f1.Manifest), ArtifactTypeFiles) {
		t.Fatal("files packaging is not deterministic")
	}
	tr := tar.NewReader(bytes.NewReader(f1.Layers[0].Data))
	hdr, err := tr.Next()
	if err != nil || hdr.Name != "standard-install.yaml" || hdr.ModTime.Unix() != 0 || hdr.Mode != 0o644 {
		t.Fatalf("tar entry: %v %+v", err, hdr)
	}
	body, _ := io.ReadAll(tr)
	if string(body) != "kind: List\n" {
		t.Fatal("tar content")
	}
}

func TestCatalogAddonsArePinned(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range Addons() {
		if seen[a.Key] {
			t.Fatalf("duplicate add-on %s", a.Key)
		}
		seen[a.Key] = true
		for _, req := range a.Requires {
			if _, ok := findAddon(req); !ok {
				t.Fatalf("%s requires unknown %s", a.Key, req)
			}
		}
		for _, art := range a.Artifacts() {
			if !strings.HasPrefix(art.Digest, "sha256:") || len(art.Digest) != 71 || art.Tag == "" {
				t.Fatalf("%s artifact not pinned: %+v", a.Key, art)
			}
			if art.Kind != ArtifactImage && (len(art.SourceSHA256) != 64 || !strings.HasPrefix(art.Source, "https://")) {
				t.Fatalf("%s source not pinned: %+v", a.Key, art)
			}
		}
		if a.Values == nil {
			continue
		}
		vals, _ := json.Marshal(a.Values(Registry{Host: "harbor.local:8443", Project: "platform"}))
		for _, img := range a.Images {
			if !strings.Contains(string(vals), img.Digest) {
				t.Fatalf("%s values do not pin %s", a.Key, img.Upstream)
			}
		}
		for _, public := range []string{"docker.io", "quay.io", "ghcr.io", "registry.k8s.io", "hashicorp/"} {
			if strings.Contains(strings.ReplaceAll(string(vals), "platform/hashicorp/", ""), public) {
				t.Fatalf("%s values reference public registry %s: %s", a.Key, public, vals)
			}
		}
	}
}
