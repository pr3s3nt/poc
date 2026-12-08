package argocd

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"orchestrator/internal/application/clustersetup"
	domain "orchestrator/internal/domain/delivery"
	port "orchestrator/internal/ports/delivery"
	"orchestrator/internal/ports/execution"
	gitport "orchestrator/internal/ports/gitpublication"
	"orchestrator/internal/ports/persistence"
)

type fakeHub struct{ hubReady, spokeReady bool }

func (f fakeHub) ReadyHub(context.Context, string) (persistence.ArgoHub, bool) {
	return persistence.ArgoHub{ConnectionKey: "hub-account", Status: "READY"}, f.hubReady
}
func (f fakeHub) ReadySpoke(_ context.Context, _, key string) (persistence.ArgoSpoke, bool) {
	return persistence.ArgoSpoke{ConnectionKey: key, Address: "spoke.example:6443", Status: "READY"}, f.spokeReady
}

type fakeCluster struct {
	objects map[string]map[string]any
	deleted []string
	uid     int
}

func key(kind, name string) string { return kind + "/" + name }

func (f *fakeCluster) Apply(_ context.Context, _ clustersetup.Target, objs []map[string]any, _ bool) ([]persistence.ClusterObject, error) {
	var out []persistence.ClusterObject
	for _, o := range objs {
		raw, _ := json.Marshal(o)
		var c map[string]any
		_ = json.Unmarshal(raw, &c)
		md := c["metadata"].(map[string]any)
		k := key(c["kind"].(string), md["name"].(string))
		if prior, ok := f.objects[k]; ok {
			md["uid"] = prior["metadata"].(map[string]any)["uid"]
		} else {
			f.uid++
			md["uid"] = "0000000" + string(rune('0'+f.uid)) + "-1111-4222-8333-444444444444"
		}
		f.objects[k] = c
		out = append(out, persistence.ClusterObject{APIVersion: c["apiVersion"].(string), Kind: c["kind"].(string), Namespace: argoNamespace, Name: md["name"].(string), UID: md["uid"].(string)})
	}
	return out, nil
}
func (f *fakeCluster) Get(_ context.Context, _ clustersetup.Target, _, kind, _, name string) (map[string]any, bool, error) {
	o, ok := f.objects[key(kind, name)]
	return o, ok, nil
}
func (f *fakeCluster) List(_ context.Context, _ clustersetup.Target, _, kind, _ string) ([]map[string]any, error) {
	var out []map[string]any
	for _, o := range f.objects {
		if o["kind"] == kind {
			out = append(out, o)
		}
	}
	return out, nil
}
func (f *fakeCluster) Delete(_ context.Context, _ clustersetup.Target, o persistence.ClusterObject) error {
	cur, ok := f.objects[key(o.Kind, o.Name)]
	if ok && cur["metadata"].(map[string]any)["uid"] != o.UID {
		return errors.New("uid mismatch")
	}
	delete(f.objects, key(o.Kind, o.Name))
	f.deleted = append(f.deleted, o.Name)
	return nil
}

type fakePublisher struct{ published []gitport.Intent }

func (f *fakePublisher) Publish(ctx context.Context, i gitport.Intent, guard gitport.Guard) (gitport.Receipt, error) {
	if err := guard(ctx); err != nil {
		return gitport.Receipt{}, err
	}
	f.published = append(f.published, i)
	return gitport.Receipt{IntentID: i.ID, Commit: strings.Repeat("c", 40), TreeDigest: i.TreeDigest}, nil
}
func (f *fakePublisher) ObservePublication(context.Context, gitport.Intent) (gitport.Receipt, bool, error) {
	return gitport.Receipt{}, false, nil
}

type fakeResolver struct{ p *fakePublisher }

func (f fakeResolver) ResolvePublisher(context.Context, port.BindingVersion) (gitport.Publisher, error) {
	return f.p, nil
}

type fakeManagement struct{ conn string }

func (f fakeManagement) ResolveManagementTarget(context.Context, port.BindingVersion) (execution.Target, error) {
	return execution.Target{Connection: f.conn}, nil
}

type fakeSpoke struct {
	live    map[string]map[string]any
	removed []string
}

func (f *fakeSpoke) Inspect(_ context.Context, _ execution.Target, refs []execution.ObjectRef) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	for _, r := range refs {
		if o, ok := f.live[r.Key()]; ok {
			out[r.Key()] = o
		}
	}
	return out, nil
}
func (f *fakeSpoke) Remove(_ context.Context, _ execution.Target, ref execution.ObjectRef, uid string) error {
	f.removed = append(f.removed, ref.Name+"@"+uid)
	return nil
}

type harness struct {
	p       *Provider
	cluster *fakeCluster
	pub     *fakePublisher
	spoke   *fakeSpoke
}

func newHarness() *harness {
	h := &harness{cluster: &fakeCluster{objects: map[string]map[string]any{}}, pub: &fakePublisher{}, spoke: &fakeSpoke{live: map[string]map[string]any{}}}
	h.p = &Provider{Hub: fakeHub{true, true}, Cluster: h.cluster, Publishers: fakeResolver{h.pub}, Management: fakeManagement{"hub-account"}, Spoke: h.spoke,
		OrganizationKey: func(context.Context, string) (string, error) { return "acme", nil },
		ReaderCredentials: func(context.Context, port.BindingVersion) ([]byte, error) {
			return []byte(`{"Username":"reader","Password":"pw"}`), nil
		},
		Guard: func(context.Context, port.Intent) error { return nil }}
	return h
}

func intent() port.Intent {
	return port.Intent{ID: "intent", OrganizationKey: "acme", Owner: port.Owner{OperationID: "op", Instance: "worker", Fence: 1},
		Binding:  port.BindingVersion{ID: "binding", Version: 1, OrganizationID: "org", ProviderKind: Kind, Config: map[string]string{"repositoryURL": "https://github.com/acme/app-deploy.git", "branch": "main", "root": "environments/staging", "applicationID": "shop", "environmentKey": "staging"}, Capabilities: Capabilities()},
		Revision: domain.Revision{ID: "revision-1", Scope: domain.Scope{OrganizationID: "org", EnvironmentID: "environment", UnitKey: domain.EnvironmentAppUnit}, Phase: domain.Rollout, PayloadDigest: strings.Repeat("a", 64), ArtifactRef: "private", Selection: domain.Selection{Mode: domain.CD, BindingID: "binding", BindingVersion: 1}},
		Target:   execution.Target{Organization: "acme", Connection: "prd-account", Namespace: "shop-staging", Extra: map[string]string{"application": "shop", "environment": "staging"}}}
}

func manifest(kind, name string, extra map[string]any) execution.Manifest {
	obj := map[string]any{"apiVersion": "apps/v1", "kind": kind, "metadata": map[string]any{"name": name, "namespace": "shop-staging",
		"labels": map[string]any{"app.kubernetes.io/managed-by": "orchestrator", "orchestrator.io/application": "shop", "orchestrator.io/environment": "staging"}}, "spec": map[string]any{}}
	for k, v := range extra {
		obj[k] = v
	}
	if kind == "Service" || kind == "ConfigMap" {
		obj["apiVersion"] = "v1"
	}
	return execution.Manifest{APIVersion: obj["apiVersion"].(string), Kind: kind, Name: name, Namespace: "shop-staging", Object: obj}
}

func (h *harness) submit(t *testing.T, i port.Intent, manifests ...execution.Manifest) (port.Intent, port.Receipt) {
	t.Helper()
	prepared, err := h.p.Prepare(context.Background(), i, manifests)
	if err != nil {
		t.Fatal(err)
	}
	i.Revision = prepared.Revision
	r, err := h.p.Submit(context.Background(), i, prepared)
	if err != nil {
		t.Fatal(err)
	}
	return i, r
}

// sync plays Argo CD: it reports the pinned commit synced with these resources.
func (h *harness) sync(name, phase string, resources ...map[string]any) {
	app := h.cluster.objects[key("Application", name)]
	commit := app["spec"].(map[string]any)["source"].(map[string]any)["targetRevision"]
	var res []any
	for _, r := range resources {
		res = append(res, r)
	}
	app["status"] = map[string]any{"sync": map[string]any{"status": "Synced", "revision": commit}, "resources": res,
		"operationState": map[string]any{"phase": phase, "message": "denied: forbidden", "syncResult": map[string]any{"revision": commit}}}
}

func (h *harness) live(i port.Intent, kind, name, uid string) {
	api := "apps/v1"
	if kind == "Service" {
		api = "v1"
	}
	h.spoke.live[api+"/"+kind+"/"+name] = map[string]any{"metadata": map[string]any{"uid": uid, "generation": float64(2), "annotations": map[string]any{RevisionAnnotation: i.Revision.ID}},
		"spec": map[string]any{"replicas": float64(1)}, "status": map[string]any{"observedGeneration": float64(2), "readyReplicas": float64(1), "updatedReplicas": float64(1), "availableReplicas": float64(1)}}
}

func TestPackagePublishesPlainManifestsWithoutFleetFiles(t *testing.T) {
	i := intent()
	pkg, err := PackageUnit(i, []execution.Manifest{manifest("Deployment", "web", nil), manifest("Service", "web", nil)})
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Publication.Path != "environments/staging/app" || len(pkg.Publication.Files) != 2 {
		t.Fatalf("publication: %s %d", pkg.Publication.Path, len(pkg.Publication.Files))
	}
	for name, body := range pkg.Publication.Files {
		if name == "fleet.yaml" || strings.Contains(string(body), "meta.helm.sh") || !strings.Contains(string(body), RevisionAnnotation+": revision-1") || !strings.Contains(string(body), "app.kubernetes.io/managed-by: orchestrator") {
			t.Fatalf("file %s: %s", name, body)
		}
	}
	if pkg.Publication.DestinationKey != hash("https://github.com/acme/app-deploy.git", "main") {
		t.Fatal("destination key must match the Fleet publication lease")
	}
	secret := manifest("Secret", "creds", map[string]any{"data": map[string]any{"password": "eA=="}})
	secret.APIVersion, secret.Object["apiVersion"] = "v1", "v1"
	if _, err := PackageUnit(i, []execution.Manifest{secret}); err == nil {
		t.Fatal("Secret bytes must never reach Git")
	}
	hooked := manifest("Deployment", "web", nil)
	hooked.Object["metadata"].(map[string]any)["annotations"] = map[string]any{"argocd.argoproj.io/hook": "PreSync"}
	if _, err := PackageUnit(i, []execution.Manifest{hooked}); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatalf("Argo CD annotations from a workload must be refused: %v", err)
	}
}

func TestSubmitPinsApplicationToPublishedCommit(t *testing.T) {
	h := newHarness()
	i, r := h.submit(t, intent(), manifest("Deployment", "web", nil))
	if len(h.pub.published) != 1 || r.Handle["commit"] != strings.Repeat("c", 40) || r.Handle["layout"] != layout {
		t.Fatalf("receipt: %+v", r.Handle)
	}
	app := h.cluster.objects[key("Application", UnitName(i.Revision.Scope))]
	spec := app["spec"].(map[string]any)
	src := spec["source"].(map[string]any)
	dst := spec["destination"].(map[string]any)
	if src["targetRevision"] != strings.Repeat("c", 40) || src["path"] != "environments/staging/app" || dst["server"] != "https://spoke.example:6443" || dst["namespace"] != "shop-staging" {
		t.Fatalf("Application spec: %+v", spec)
	}
	policy := spec["syncPolicy"].(map[string]any)["automated"].(map[string]any)
	if policy["prune"] != false || app["metadata"].(map[string]any)["finalizers"] != nil {
		t.Fatal("Argo CD must never prune or cascade-delete delivered objects")
	}
	project := h.cluster.objects[key("AppProject", projectName(i))]
	if project == nil || !strings.Contains(mustJSON(project), `"namespace":"shop-staging"`) || !strings.Contains(mustJSON(project), `"clusterResourceWhitelist":[]`) {
		t.Fatalf("AppProject must scope the repository and destination namespace: %s", mustJSON(project))
	}
	secret := h.cluster.objects[key("Secret", repoSecretName("org", "https://github.com/acme/app-deploy.git"))]
	if secret == nil || secret["metadata"].(map[string]any)["labels"].(map[string]any)[secretType] != "repository" {
		t.Fatal("repository Secret missing")
	}

	// A unit Application created by someone else is never taken over.
	h.cluster.objects[key("Application", UnitName(i.Revision.Scope))]["metadata"].(map[string]any)["labels"] = map[string]any{}
	prepared, _ := h.p.Prepare(context.Background(), intent(), []execution.Manifest{manifest("Deployment", "web", nil)})
	if _, err := h.p.Submit(context.Background(), i, prepared); !errors.Is(err, ErrOwnership) {
		t.Fatalf("foreign Application: %v", err)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestSubmitRequiresReadyHubAndSpoke(t *testing.T) {
	h := newHarness()
	h.p.Hub = fakeHub{true, false}
	prepared, _ := h.p.Prepare(context.Background(), intent(), []execution.Manifest{manifest("Deployment", "web", nil)})
	i := intent()
	i.Revision = prepared.Revision
	if _, err := h.p.Submit(context.Background(), i, prepared); !errors.Is(err, ErrSpoke) || len(h.pub.published) != 0 {
		t.Fatalf("unready spoke must stop before publication: %v", err)
	}
	h.p.Hub, h.p.Management = fakeHub{true, true}, fakeManagement{"other"}
	if _, err := h.p.Submit(context.Background(), i, prepared); !errors.Is(err, ErrHub) {
		t.Fatalf("binding on a non-hub account: %v", err)
	}
	v, _ := h.p.Verify(context.Background(), i.Binding)
	if v.Ready || v.ReasonCode != "HUB_NOT_READY" {
		t.Fatalf("verify: %+v", v)
	}
}

func TestObserveReadinessDriftAndFailure(t *testing.T) {
	h := newHarness()
	i, r := h.submit(t, intent(), manifest("Deployment", "web", nil), manifest("Service", "web", nil))
	name := r.Handle["application"]
	ctx := context.Background()
	if o, _ := h.p.Observe(ctx, i, r); o.Sync != domain.Pending {
		t.Fatalf("before Argo CD syncs: %+v", o)
	}
	web := map[string]any{"kind": "Deployment", "name": "web", "status": "Synced", "health": map[string]any{"status": "Healthy"}}
	svc := map[string]any{"kind": "Service", "name": "web", "status": "Synced", "health": map[string]any{"status": "Healthy"}}
	old := map[string]any{"kind": "Deployment", "name": "old", "status": "OutOfSync", "requiresPruning": true, "health": map[string]any{"status": "Degraded"}}
	h.sync(name, "Succeeded", web, svc, old)
	if o, _ := h.p.Observe(ctx, i, r); o.Sync != domain.Pending {
		t.Fatalf("objects not yet live at this revision: %+v", o)
	}
	h.live(i, "Deployment", "web", "uid-web")
	h.live(i, "Service", "web", "uid-svc")
	o, err := h.p.Observe(ctx, i, r)
	if err != nil || !o.Ready(i.Revision, time.Now().UTC(), time.Minute) || len(o.Objects) != 2 || o.Objects[0].UID == "" {
		t.Fatalf("an object awaiting prune must not hold readiness: %v %+v", err, o)
	}
	// Argo CD 3 may record no per-resource health: the live rollout decides.
	delete(web, "health")
	h.sync(name, "Succeeded", web, svc)
	h.spoke.live["apps/v1/Deployment/web"]["status"].(map[string]any)["updatedReplicas"] = float64(0)
	if o, _ := h.p.Observe(ctx, i, r); o.Health != domain.Progressing || o.Ready(i.Revision, time.Now().UTC(), time.Minute) {
		t.Fatalf("an unfinished rollout is never ready: %+v", o)
	}
	h.spoke.live["apps/v1/Deployment/web"]["status"].(map[string]any)["updatedReplicas"] = float64(1)
	web["status"] = "OutOfSync"
	h.sync(name, "Succeeded", web, svc)
	if o, _ := h.p.Observe(ctx, i, r); o.Drift != domain.Detected || o.Sync != domain.OutOfSync {
		t.Fatalf("drift: %+v", o)
	}
	h.sync(name, "Failed", web)
	if o, _ := h.p.Observe(ctx, i, r); o.Health != domain.Degraded || o.ReasonCode != "ARGOCD_FORBIDDEN" {
		t.Fatalf("failed sync: %+v", o)
	}
	// A replaced Application incarnation is never trusted.
	h.cluster.objects[key("Application", name)]["metadata"].(map[string]any)["uid"] = "other"
	if _, err := h.p.Observe(ctx, i, r); !errors.Is(err, ErrOwnership) {
		t.Fatalf("replaced Application: %v", err)
	}
}

func TestWithdrawRetainsObjectsAndPruneIsGuarded(t *testing.T) {
	h := newHarness()
	i, r := h.submit(t, intent(), manifest("Deployment", "web", nil))
	name := r.Handle["application"]
	ctx := context.Background()
	h.sync(name, "Succeeded", map[string]any{"kind": "Deployment", "name": "web", "status": "Synced", "health": map[string]any{"status": "Healthy"}})
	h.live(i, "Deployment", "web", "uid-web")
	stale := []port.AppliedObject{{ObjectRef: execution.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Name: "old"}, UID: "uid-old"}}
	if err := h.p.PruneReleasedObjects(ctx, i, r, stale); err != nil || len(h.spoke.removed) != 1 {
		t.Fatalf("prune: %v %v", err, h.spoke.removed)
	}
	current := []port.AppliedObject{{ObjectRef: execution.ObjectRef{APIVersion: "apps/v1", Kind: "Deployment", Name: "web"}, UID: "uid-web"}}
	if err := h.p.PruneReleasedObjects(ctx, i, r, current); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("an object of the ready revision must never be pruned: %v", err)
	}
	// The other Environment still reads the repository: only this
	// Environment's AppProject goes with its last Application.
	h.cluster.objects[key("Application", "other-env")] = map[string]any{"kind": "Application", "metadata": map[string]any{"name": "other-env", "uid": "x"},
		"spec": map[string]any{"project": "orch-env-other", "source": map[string]any{"repoURL": "https://github.com/acme/app-deploy.git"}}}
	proof, err := h.p.Withdraw(ctx, i, r)
	if err != nil || !proof.ManagementStopped || len(h.spoke.removed) != 1 || !slices.Equal(h.cluster.deleted, []string{name, projectName(i)}) {
		t.Fatalf("withdraw: %v %+v %v", err, proof, h.cluster.deleted)
	}
	delete(h.cluster.objects, key("Application", "other-env"))
	// Idempotent once the Application is gone.
	if proof, err := h.p.Withdraw(ctx, i, r); err != nil || !proof.ManagementStopped || h.cluster.deleted[len(h.cluster.deleted)-1] != repoSecretName("org", "https://github.com/acme/app-deploy.git") {
		t.Fatalf("repeat withdraw must release the unused reader credential: %v %v", err, h.cluster.deleted)
	}
	if err := h.p.RemoveRetainedObjects(ctx, i, r, current); err != nil || len(h.spoke.removed) != 2 {
		t.Fatalf("remove retained: %v", err)
	}
}

func TestRepositoryBindingAndConfiguration(t *testing.T) {
	p := &Provider{}
	b := port.BindingVersion{ID: "binding", Version: 1, OrganizationID: "org", ProviderKind: Kind, Config: map[string]string{"repositoryOwner": "acme", "repositoryAPI": "https://api.github.com", "repositoryHost": "https://github.com", "repositoryPrefix": "orch-app-", "root": "environments"}}
	if err := p.ValidateConfiguration(b); err != nil {
		t.Fatal(err)
	}
	b.Config["caBundle"] = ""
	if err := p.ValidateConfiguration(b); err != nil {
		t.Fatal("platform Git without a CA is accepted:", err)
	}
	ca := b.Clone()
	ca.Config["caBundle"] = "-----BEGIN CERTIFICATE-----"
	if _, err := ParseConfig(ca.Config); !errors.Is(err, ErrGitCA) {
		t.Fatalf("private CA: %v", err)
	}
	bad := b.Clone()
	bad.Config["workspace"] = "fleet-local"
	if p.ValidateConfiguration(bad) == nil {
		t.Fatal("Fleet topology keys are not Argo CD configuration")
	}
	repo := domain.ApplicationRepository{ID: "r", OrganizationID: "org", ApplicationID: "shop", BindingID: "binding", BindingVersion: 1, Name: "orch-app-shop", CloneURL: "https://github.com/acme/orch-app-shop.git", Branch: "main", Status: "READY"}
	bound, err := p.BindApplicationRepository(b, repo, "production")
	if err != nil && !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if err == nil {
		cfg, err := ParseConfig(bound.Config)
		if err != nil || cfg.RepositoryURL != repo.CloneURL || cfg.Root != "environments/production" || cfg.EnvironmentKey != "production" {
			t.Fatalf("bound: %v %+v", err, cfg)
		}
	}
}
