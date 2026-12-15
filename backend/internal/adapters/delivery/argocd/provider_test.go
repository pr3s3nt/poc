package argocd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	domain "orchestrator/internal/domain/delivery"
	port "orchestrator/internal/ports/delivery"
	"orchestrator/internal/ports/execution"
	gitport "orchestrator/internal/ports/gitpublication"
)

const (
	deployRepo = "https://github.com/acme/orch-app-shop.git"
	indexRepo  = "https://github.com/acme/orch-argocd-index.git"
)

// fakeRepo is one Git repository: directories by path and a linear history.
type fakeRepo struct {
	dirs      map[string]map[string][]byte
	commits   []string
	published []gitport.Intent
	conflicts int
}

func (f *fakeRepo) Publish(ctx context.Context, i gitport.Intent, guard gitport.Guard) (gitport.Receipt, error) {
	if err := guard(ctx); err != nil {
		return gitport.Receipt{}, err
	}
	if f.conflicts > 0 {
		f.conflicts--
		return gitport.Receipt{}, gitport.ErrConflict
	}
	f.published = append(f.published, i)
	if i.Delete {
		delete(f.dirs, i.Path)
	} else {
		f.dirs[i.Path] = i.Files
	}
	commit := fmt.Sprintf("%040d", len(f.commits)+1)
	f.commits = append(f.commits, commit)
	return gitport.Receipt{IntentID: i.ID, Commit: commit, TreeDigest: i.TreeDigest}, nil
}
func (f *fakeRepo) ObservePublication(context.Context, gitport.Intent) (gitport.Receipt, bool, error) {
	return gitport.Receipt{}, false, nil
}
func (f *fakeRepo) ListFiles(_ context.Context, _, dir string) ([]string, error) {
	var out []string
	for p, files := range f.dirs {
		if rel, ok := strings.CutPrefix(p, dir+"/"); ok {
			for name := range files {
				out = append(out, rel+"/"+name)
			}
		}
	}
	return out, nil
}
func (f *fakeRepo) IsAncestor(_ context.Context, _, ancestor, commit string) (bool, error) {
	return ancestor <= commit, nil
}

type fakeResolver struct{ repos map[string]*fakeRepo }

func (f fakeResolver) ResolvePublisher(_ context.Context, b port.BindingVersion) (gitport.Publisher, error) {
	r, ok := f.repos[b.Config["repositoryURL"]]
	if !ok {
		return nil, errors.New("repository not found")
	}
	return r, nil
}

type fakeReader struct {
	mu      sync.Mutex
	apps    map[string]map[string]any
	listErr error
}

func (f *fakeReader) GetApplication(_ context.Context, _ execution.Target, _, name string) (map[string]any, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.apps[name]
	return a, ok, nil
}
func (f *fakeReader) ListApplications(context.Context, execution.Target, string) ([]map[string]any, error) {
	return nil, f.listErr
}

type fakeManagement struct{}

func (fakeManagement) ResolveManagementTarget(context.Context, port.BindingVersion) (execution.Target, error) {
	return execution.Target{Connection: "argocd-reader"}, nil
}

type fakeCluster struct {
	live    map[string]map[string]any
	removed []string
}

func (f *fakeCluster) Inspect(_ context.Context, _ execution.Target, refs []execution.ObjectRef) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	for _, r := range refs {
		if o, ok := f.live[r.Key()]; ok {
			out[r.Key()] = o
		}
	}
	return out, nil
}
func (f *fakeCluster) Remove(_ context.Context, _ execution.Target, ref execution.ObjectRef, uid string) error {
	f.removed = append(f.removed, ref.Name+"@"+uid)
	return nil
}

type harness struct {
	p       *Provider
	deploy  *fakeRepo
	index   *fakeRepo
	reader  *fakeReader
	cluster *fakeCluster
}

func newHarness() *harness {
	h := &harness{deploy: &fakeRepo{dirs: map[string]map[string][]byte{}}, index: &fakeRepo{dirs: map[string]map[string][]byte{}},
		reader: &fakeReader{apps: map[string]map[string]any{}}, cluster: &fakeCluster{live: map[string]map[string]any{}}}
	h.p = &Provider{Reader: h.reader, Cluster: h.cluster, Publishers: fakeResolver{map[string]*fakeRepo{deployRepo: h.deploy, indexRepo: h.index}},
		Management: fakeManagement{}, Guard: func(context.Context, port.Intent) error { return nil },
		WithdrawTimeout: 2 * time.Second, PollInterval: time.Millisecond}
	return h
}

func bindingConfig() map[string]string {
	return map[string]string{"repositoryURL": deployRepo, "branch": "main", "root": "environments/staging", "applicationID": "shop", "environmentKey": "staging",
		"repositoryOwner": "acme", "repositoryHost": "https://github.com", "argocdNamespace": "argocd", "cluster.prd-account": "poc112"}
}

func intent() port.Intent {
	return port.Intent{ID: "intent", OrganizationKey: "acme", Owner: port.Owner{OperationID: "op", Instance: "worker", Fence: 1},
		Binding:  port.BindingVersion{ID: "binding", Version: 1, OrganizationID: "org", ProviderKind: Kind, Config: bindingConfig(), Capabilities: Capabilities()},
		Revision: domain.Revision{ID: "revision-1", Scope: domain.Scope{OrganizationID: "org", EnvironmentID: "environment", UnitKey: domain.EnvironmentAppUnit}, Phase: domain.Rollout, PayloadDigest: strings.Repeat("a", 64), ArtifactRef: "private", Selection: domain.Selection{Mode: domain.CD, BindingID: "binding", BindingVersion: 1}},
		Target:   execution.Target{Organization: "acme", Connection: "prd-account", Namespace: "shop-staging"}}
}

func manifest(kind, name string) execution.Manifest {
	api := "apps/v1"
	switch kind {
	case "Service", "ConfigMap", "Secret":
		api = "v1"
	case "Job":
		api = "batch/v1"
	}
	obj := map[string]any{"apiVersion": api, "kind": kind, "metadata": map[string]any{"name": name, "namespace": "shop-staging",
		"labels": map[string]any{"app.kubernetes.io/managed-by": "orchestrator"}}, "spec": map[string]any{}}
	return execution.Manifest{APIVersion: api, Kind: kind, Name: name, Namespace: "shop-staging", Object: obj}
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

// application plays the ApplicationSet: the Application of the index entry.
func (h *harness) application(revision string, resources ...map[string]any) map[string]any {
	var res []any
	for _, r := range resources {
		res = append(res, r)
	}
	app := map[string]any{"spec": map[string]any{"source": map[string]any{"repoURL": deployRepo, "targetRevision": "main", "path": "environments/staging"},
		"destination": map[string]any{"name": "poc112", "namespace": "shop-staging"}},
		"status": map[string]any{"sync": map[string]any{"status": "Synced", "revision": revision}, "resources": res}}
	h.reader.mu.Lock()
	h.reader.apps["orch-app-shop-staging"] = app
	h.reader.mu.Unlock()
	return app
}

func (h *harness) live(i port.Intent, kind, name, uid string) {
	h.cluster.live["apps/v1/"+kind+"/"+name] = map[string]any{"metadata": map[string]any{"uid": uid, "generation": float64(2), "annotations": map[string]any{RevisionAnnotation: i.Revision.ID}},
		"spec": map[string]any{"replicas": float64(1)}, "status": map[string]any{"observedGeneration": float64(2), "readyReplicas": float64(1), "updatedReplicas": float64(1), "availableReplicas": float64(1)}}
}

func TestPackageRefusesJobsSecretsAndArgoAnnotations(t *testing.T) {
	i := intent()
	pkg, err := PackageUnit(i, []execution.Manifest{manifest("Deployment", "web"), manifest("Service", "web")})
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Publication.Path != "environments/staging/app" || len(pkg.Publication.Files) != 2 || pkg.Publication.DestinationKey != hash(deployRepo, "main") {
		t.Fatalf("publication %s %d", pkg.Publication.Path, len(pkg.Publication.Files))
	}
	for name, body := range pkg.Publication.Files {
		if !strings.Contains(string(body), RevisionAnnotation+": revision-1") {
			t.Fatalf("%s lacks the revision annotation", name)
		}
	}
	if _, err := PackageUnit(i, []execution.Manifest{manifest("Job", "migrate")}); !errors.Is(err, domain.ErrJobUnsupported) {
		t.Fatalf("Job: %v", err)
	}
	secret := manifest("Secret", "creds")
	secret.Object["data"] = map[string]any{"password": "eA=="}
	if _, err := PackageUnit(i, []execution.Manifest{secret}); err == nil {
		t.Fatal("Secret bytes must never reach Git")
	}
	hooked := manifest("Deployment", "web")
	hooked.Object["metadata"].(map[string]any)["annotations"] = map[string]any{"argocd.argoproj.io/hook": "PreSync"}
	if _, err := PackageUnit(i, []execution.Manifest{hooked}); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatalf("Argo CD annotation: %v", err)
	}
}

func TestSubmitWritesTheIndexEntryThenTheUnit(t *testing.T) {
	h := newHarness()
	h.index.conflicts = 2 // two other Environments pushed the index first
	_, r := h.submit(t, intent(), manifest("Deployment", "web"))
	entry := h.index.dirs["applications/orch-app-shop-staging"]["application.json"]
	var doc map[string]string
	if json.Unmarshal(entry, &doc) != nil {
		t.Fatalf("index entry %q", entry)
	}
	want := map[string]string{"application": "orch-app-shop-staging", "cluster": "poc112", "directory": "environments/staging", "namespace": "shop-staging", "repoURL": deployRepo, "revision": "main"}
	if fmt.Sprint(doc) != fmt.Sprint(want) {
		t.Fatalf("index entry %v", doc)
	}
	if len(h.deploy.dirs["environments/staging/app"]) != 1 || len(h.deploy.dirs) != 1 {
		t.Fatalf("deploy repository %v", h.deploy.dirs)
	}
	if r.Handle["layout"] != layout || r.Handle["application"] != "orch-app-shop-staging" || r.Handle["commit"] == "" || r.Handle["path"] != "environments/staging/app" {
		t.Fatalf("receipt %v", r.Handle)
	}

	unmapped := intent()
	unmapped.Target.Connection = "other-account"
	prepared, err := h.p.Prepare(context.Background(), unmapped, []execution.Manifest{manifest("Deployment", "web")})
	if err != nil {
		t.Fatal(err)
	}
	unmapped.Revision = prepared.Revision
	if _, err := h.p.Submit(context.Background(), unmapped, prepared); !errors.Is(err, ErrClusterUnmapped) {
		t.Fatalf("unmapped cluster: %v", err)
	}
}

func TestSubmitStopsAfterRepeatedIndexConflicts(t *testing.T) {
	h := newHarness()
	h.index.conflicts = indexAttempts
	i := intent()
	prepared, err := h.p.Prepare(context.Background(), i, []execution.Manifest{manifest("Deployment", "web")})
	if err != nil {
		t.Fatal(err)
	}
	i.Revision = prepared.Revision
	if _, err := h.p.Submit(context.Background(), i, prepared); !errors.Is(err, gitport.ErrConflict) || len(h.deploy.published) != 0 {
		t.Fatalf("conflict: %v, unit published %d", err, len(h.deploy.published))
	}
}

func TestObserveReadsTheApplicationAndLiveObjects(t *testing.T) {
	h := newHarness()
	i, r := h.submit(t, intent(), manifest("Deployment", "web"))
	ctx := context.Background()

	out, err := h.p.Observe(ctx, i, r)
	if err != nil || out.Sync != domain.Pending || out.ReasonCode != "ARGOCD_APPLICATION_MISSING" {
		t.Fatalf("missing Application: %+v %v", out, err)
	}

	app := h.application(r.Handle["commit"])
	app["status"].(map[string]any)["operationState"] = map[string]any{"phase": "Failed", "message": "deployments.apps is forbidden", "startedAt": time.Now().UTC().Format(time.RFC3339)}
	out, err = h.p.Observe(ctx, i, r)
	if err != nil || out.Health != domain.Degraded || out.ReasonCode != "ARGOCD_FORBIDDEN" {
		t.Fatalf("failed sync: %+v %v", out, err)
	}

	h.live(i, "Deployment", "web", "uid-1")
	out, err = h.p.Observe(ctx, i, r)
	if err != nil || out.Sync != domain.InSync || out.Health != domain.Healthy || !out.Complete || len(out.Objects) != 1 || out.Objects[0].UID != "uid-1" {
		t.Fatalf("ready: %+v %v", out, err)
	}

	app["spec"].(map[string]any)["source"].(map[string]any)["repoURL"] = "https://github.com/acme/other.git"
	if _, err := h.p.Observe(ctx, i, r); !errors.Is(err, ErrOwnership) {
		t.Fatalf("foreign Application: %v", err)
	}
}

func TestWithdrawRemovesTheIndexEntryWithTheLastUnit(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	route := intent()
	route.ID = "route-intent"
	route.Revision.Scope.UnitKey = "_routes/route"
	route.Revision.Phase = domain.Route
	route, routeReceipt := h.submit(t, route, manifest("Deployment", "edge"))
	i, r := h.submit(t, intent(), manifest("Deployment", "web"))

	// Argo CD still manages the object, then syncs the removal and keeps the
	// object as requiresPruning.
	h.application(r.Handle["commit"], map[string]any{"kind": "Deployment", "name": "web", "namespace": "shop-staging"})
	go func() {
		time.Sleep(20 * time.Millisecond)
		h.application(strings.Repeat("9", 40), map[string]any{"kind": "Deployment", "name": "web", "namespace": "shop-staging", "requiresPruning": true})
	}()
	proof, err := h.p.Withdraw(ctx, i, r)
	if err != nil || !proof.ManagementStopped || len(proof.RetainedObjects) != 1 {
		t.Fatalf("withdraw: %+v %v", proof, err)
	}
	if _, kept := h.index.dirs["applications/orch-app-shop-staging"]; !kept {
		t.Fatal("the index entry must stay while the route unit remains")
	}

	h.reader.mu.Lock()
	delete(h.reader.apps, "orch-app-shop-staging") // the ApplicationSet deleted it
	h.reader.mu.Unlock()
	if _, err := h.p.Withdraw(ctx, route, routeReceipt); err != nil {
		t.Fatal(err)
	}
	if len(h.deploy.dirs) != 0 {
		t.Fatalf("deploy repository %v", h.deploy.dirs)
	}
	if _, kept := h.index.dirs["applications/orch-app-shop-staging"]; kept {
		t.Fatal("the index entry must be deleted with the last unit")
	}
}

func TestVerifyReadsApplicationsAndTheIndexRepository(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	saved := port.BindingVersion{ID: "binding", Version: 1, OrganizationID: "org", ProviderKind: Kind, Config: map[string]string{"repositoryOwner": "acme", "repositoryHost": "https://github.com", "repositoryAPI": "https://api.github.com", "repositoryPrefix": "orch-app-", "root": "environments", "argocdNamespace": "argocd", "cluster.prd-account": "poc112"}}
	if err := h.p.ValidateConfiguration(saved); err != nil {
		t.Fatal(err)
	}
	if v, err := h.p.Verify(ctx, saved); err != nil || !v.Ready {
		t.Fatalf("verify: %+v %v", v, err)
	}
	missing := saved.Clone()
	missing.Config["argocdIndexRepository"] = "absent"
	if v, _ := h.p.Verify(ctx, missing); v.Ready || v.ReasonCode != "ARGOCD_INDEX_UNAVAILABLE" {
		t.Fatalf("absent index: %+v", v)
	}
	h.reader.listErr = errors.New("forbidden")
	if v, _ := h.p.Verify(ctx, saved); v.Ready || v.ReasonCode != "ARGOCD_READ_FAILED" {
		t.Fatalf("read failure: %+v", v)
	}
	bound := saved.Clone()
	bound.Config["repositoryURL"] = deployRepo
	if err := h.p.ValidateConfiguration(bound); err == nil {
		t.Fatal("a saved binding must not carry a deploy repository")
	}
	bad := saved.Clone()
	bad.Config["cluster.prd account"] = "x"
	if err := h.p.ValidateConfiguration(bad); err == nil {
		t.Fatal("invalid account key accepted")
	}

	sample, err := ApplicationSetSample(saved)
	if err != nil || !strings.Contains(sample, "repoURL: "+indexRepo) || !strings.Contains(sample, "path: applications/*/application.json") || !strings.Contains(sample, "prune: false") {
		t.Fatalf("sample %v\n%s", err, sample)
	}
}
