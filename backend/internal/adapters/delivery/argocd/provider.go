package argocd

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"

	"orchestrator/internal/adapters/delivery/artifact"
	k8s "orchestrator/internal/adapters/kubernetes"
	domain "orchestrator/internal/domain/delivery"
	port "orchestrator/internal/ports/delivery"
	"orchestrator/internal/ports/execution"
	gitport "orchestrator/internal/ports/gitpublication"
)

const (
	applicationResource = "applications.argoproj.io"
	layout              = "argocd-gitops"
	// indexRoot holds one directory per Environment with its
	// application.json in the index repository (ADR-045 §2); a publication
	// replaces one directory.
	indexRoot = "applications"
	indexFile = "application.json"
	// indexAttempts bounds retries of an index write rejected because another
	// Environment pushed first.
	indexAttempts = 5
	// clockSkew tolerates clock differences between the Console and Argo CD
	// when deciding whether a failed sync started after this submission.
	clockSkew = 30 * time.Second
)

// Reader reads Argo CD Applications through the binding's read-only account.
type Reader interface {
	GetApplication(ctx context.Context, account execution.Target, namespace, name string) (map[string]any, bool, error)
	ListApplications(ctx context.Context, account execution.Target, namespace string) ([]map[string]any, error)
}

// KubectlReader is the production Reader.
type KubectlReader struct {
	KubectlPath string
	Credentials execution.KubeconfigSource
}

func (k KubectlReader) GetApplication(ctx context.Context, t execution.Target, namespace, name string) (map[string]any, bool, error) {
	cli, close, err := k8s.OpenCLI(ctx, k.KubectlPath, k.Credentials, t)
	if err != nil {
		return nil, false, err
	}
	defer close()
	return cli.Get(ctx, namespace, applicationResource, name)
}

func (k KubectlReader) ListApplications(ctx context.Context, t execution.Target, namespace string) ([]map[string]any, error) {
	cli, close, err := k8s.OpenCLI(ctx, k.KubectlPath, k.Credentials, t)
	if err != nil {
		return nil, err
	}
	defer close()
	out, err := cli.Run(ctx, nil, "get", applicationResource, "-n", namespace, "-o", "json")
	if err != nil {
		return nil, err
	}
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if json.Unmarshal(out, &list) != nil {
		return nil, ErrController
	}
	return list.Items, nil
}

type PublisherResolver interface {
	ResolvePublisher(context.Context, port.BindingVersion) (gitport.Publisher, error)
}

// Repository is the optional Git view the provider needs for withdrawal.
type Repository interface {
	ListFiles(ctx context.Context, branch, dir string) ([]string, error)
	IsAncestor(ctx context.Context, branch, ancestor, commit string) (bool, error)
}

// Cluster reads and removes delivered objects on the target cluster through
// the target's infrastructure account.
type Cluster interface {
	Inspect(ctx context.Context, target execution.Target, refs []execution.ObjectRef) (map[string]map[string]any, error)
	Remove(ctx context.Context, target execution.Target, ref execution.ObjectRef, uid string) error
}

// KubectlCluster is the production Cluster.
type KubectlCluster struct {
	KubectlPath string
	Credentials execution.KubeconfigSource
}

func (k KubectlCluster) Inspect(ctx context.Context, t execution.Target, refs []execution.ObjectRef) (map[string]map[string]any, error) {
	cli, close, err := k8s.OpenCLI(ctx, k.KubectlPath, k.Credentials, t)
	if err != nil {
		return nil, err
	}
	defer close()
	return k8s.InspectDeliveryObjects(ctx, cli, t, refs)
}

func (k KubectlCluster) Remove(ctx context.Context, t execution.Target, ref execution.ObjectRef, uid string) error {
	cli, close, err := k8s.OpenCLI(ctx, k.KubectlPath, k.Credentials, t)
	if err != nil {
		return err
	}
	defer close()
	return k8s.RemoveDirectDeliveryObject(ctx, cli, t, ref, uid)
}

type ManagementTargets interface {
	ResolveManagementTarget(context.Context, port.BindingVersion) (execution.Target, error)
}

type Provider struct {
	Reader     Reader
	Cluster    Cluster
	Publishers PublisherResolver
	Management ManagementTargets
	Guard      func(context.Context, port.Intent) error
	// WithdrawTimeout bounds the wait for Argo CD to stop managing a
	// withdrawn unit; PollInterval paces it.
	WithdrawTimeout, PollInterval time.Duration
	Now                           func() time.Time
}

func Capabilities() domain.Capabilities {
	return domain.Capabilities{ContractVersion: "v1", ExactRevision: true, DriftDetection: true, PhasedDelivery: true, RetainOnWithdraw: true, GuardedPrune: true}
}

func (p *Provider) Describe(context.Context, port.BindingVersion) (domain.Capabilities, error) {
	return Capabilities(), nil
}

func (p *Provider) now() time.Time {
	if p.Now != nil {
		return p.Now().UTC()
	}
	return time.Now().UTC()
}

func (p *Provider) account(ctx context.Context, b port.BindingVersion) (execution.Target, error) {
	if p.Management == nil {
		return execution.Target{}, ErrController
	}
	return p.Management.ResolveManagementTarget(ctx, b)
}

// Verify lists Applications with the read-only account (UC-19 CFG-02).
func (p *Provider) Verify(ctx context.Context, b port.BindingVersion) (port.Verification, error) {
	now := p.now()
	if p.Reader == nil || p.Publishers == nil {
		return port.Verification{ReasonCode: "VERIFICATION_FAILED", CheckedAt: now}, ErrController
	}
	cfg, err := ParseConfig(b.Config)
	if errors.Is(err, ErrGitCA) {
		return port.Verification{ReasonCode: "GIT_CA_UNSUPPORTED", CheckedAt: now}, nil
	}
	if err != nil {
		return port.Verification{ReasonCode: "VERIFICATION_FAILED", CheckedAt: now}, err
	}
	account, err := p.account(ctx, b)
	if err != nil {
		return port.Verification{ReasonCode: "ARGOCD_READ_FAILED", CheckedAt: now}, nil
	}
	if _, err := p.Reader.ListApplications(ctx, account, cfg.Namespace); err != nil {
		return port.Verification{ReasonCode: "ARGOCD_READ_FAILED", CheckedAt: now}, nil
	}
	// Per-application repositories are created at first deploy; the index
	// repository must exist and be reachable with the Git Connection now.
	if cfg.IndexURL == "" {
		return port.Verification{ReasonCode: "ARGOCD_INDEX_UNAVAILABLE", CheckedAt: now}, nil
	}
	if _, err := p.indexPublisher(ctx, b, cfg); err != nil {
		return port.Verification{ReasonCode: "ARGOCD_INDEX_UNAVAILABLE", CheckedAt: now}, nil
	}
	return port.Verification{Ready: true, Capabilities: Capabilities(), CheckedAt: now}, nil
}

func (p *Provider) Prepare(_ context.Context, i port.Intent, manifests []execution.Manifest) (port.Prepared, error) {
	pkg, err := PackageUnit(i, manifests)
	if err != nil {
		return port.Prepared{}, err
	}
	raw, err := json.Marshal(pkg)
	if err != nil {
		return port.Prepared{}, ErrConfig
	}
	revision := i.Revision
	revision.PayloadDigest = pkg.Publication.TreeDigest
	return port.Prepared{Revision: revision, Objects: pkg.Objects, Payload: raw}, nil
}

func decode(raw []byte, i port.Intent) (Package, error) {
	var pkg Package
	if json.Unmarshal(raw, &pkg) != nil || len(pkg.Bodies) == 0 || pkg.Publication.TreeDigest != i.Revision.PayloadDigest || gitport.Digest(pkg.Publication.Files) != i.Revision.PayloadDigest {
		return Package{}, ErrConfig
	}
	return pkg, nil
}

// environmentDocument is the index entry of one Environment, the
// ApplicationSet input (contract "Environment entry").
func environmentDocument(cfg Config, cluster, namespace string) ([]byte, error) {
	raw, err := json.Marshal(map[string]string{"application": ApplicationName(cfg), "cluster": cluster, "directory": cfg.Root, "namespace": namespace, "repoURL": cfg.RepositoryURL, "revision": cfg.Branch})
	if err != nil {
		return nil, ErrConfig
	}
	return append(raw, '\n'), nil
}

// indexPublisher writes the index repository with the binding's Git
// Connection.
func (p *Provider) indexPublisher(ctx context.Context, b port.BindingVersion, cfg Config) (gitport.Publisher, error) {
	if cfg.IndexURL == "" {
		return nil, ErrConfig
	}
	index := b.Clone()
	index.Config["repositoryURL"], index.Config["branch"] = cfg.IndexURL, IndexBranch
	return p.Publishers.ResolvePublisher(ctx, index)
}

// indexIntent publishes (files) or deletes (nil) the Environment's entry.
func indexIntent(id string, cfg Config, files map[string][]byte) gitport.Intent {
	i := gitport.Intent{ID: id, DestinationKey: hash(cfg.IndexURL, IndexBranch), Branch: IndexBranch, Path: path.Join(indexRoot, ApplicationName(cfg)), Files: files, TreeDigest: gitport.Digest(files)}
	if len(files) == 0 {
		i.Files, i.TreeDigest, i.Delete = map[string][]byte{}, gitport.Digest(nil), true
	}
	return i
}

// publishIndex retries a push rejected because another Environment wrote the
// index first; each Environment owns its directory, so a retry on the new
// head is safe and idempotent.
func publishIndex(ctx context.Context, publisher gitport.Publisher, intent gitport.Intent, guard gitport.Guard) error {
	var err error
	for attempt := 0; attempt < indexAttempts; attempt++ {
		if _, err = publisher.Publish(ctx, intent, guard); !errors.Is(err, gitport.ErrConflict) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(attempt+1) * 200 * time.Millisecond):
		}
	}
	return err
}

func publication(id string, cfg Config, dir string, files map[string][]byte) gitport.Intent {
	i := gitport.Intent{ID: id, DestinationKey: hash(cfg.RepositoryURL, cfg.Branch), Branch: cfg.Branch, Path: dir, Files: files, TreeDigest: gitport.Digest(files)}
	if len(files) == 0 {
		i.Files, i.TreeDigest, i.Delete = map[string][]byte{}, gitport.Digest(nil), true
	}
	return i
}

// Submit publishes the Environment entry into the index repository when it
// differs, then the unit tree. Nothing is written to Argo CD (ADR-045 §4).
func (p *Provider) Submit(ctx context.Context, i port.Intent, prepared port.Prepared) (port.Receipt, error) {
	if p.Guard == nil || p.Publishers == nil {
		return port.Receipt{}, ErrController
	}
	pkg, err := decode(prepared.Payload, i)
	if err != nil {
		return port.Receipt{}, err
	}
	if pkg.Publication.ID != i.ID {
		return port.Receipt{}, ErrOwnership
	}
	cfg, err := ParseConfig(i.Binding.Config)
	if err != nil {
		return port.Receipt{}, err
	}
	cluster, ok := cfg.Clusters[i.Target.Connection]
	if !ok {
		return port.Receipt{}, ErrClusterUnmapped
	}
	doc, err := environmentDocument(cfg, cluster, i.Target.Namespace)
	if err != nil {
		return port.Receipt{}, err
	}
	index, err := p.indexPublisher(ctx, i.Binding, cfg)
	if err != nil {
		return port.Receipt{}, err
	}
	publisher, err := p.Publishers.ResolvePublisher(ctx, i.Binding)
	if err != nil {
		return port.Receipt{}, err
	}
	guard := func(ctx context.Context) error { return p.Guard(ctx, i) }
	submitted := p.now()
	if err := publishIndex(ctx, index, indexIntent(i.ID+"/index", cfg, map[string][]byte{indexFile: doc}), guard); err != nil {
		return port.Receipt{}, err
	}
	git, err := publisher.Publish(ctx, pkg.Publication, guard)
	if err != nil {
		return port.Receipt{}, err
	}
	if git.IntentID != i.ID || git.TreeDigest != pkg.Publication.TreeDigest || git.Commit == "" {
		return port.Receipt{}, ErrOwnership
	}
	inventory, _ := json.Marshal(pkg.Objects)
	return port.Receipt{IntentID: i.ID, RevisionID: i.Revision.ID, PayloadDigest: i.Revision.PayloadDigest, ObservedAt: submitted, Handle: map[string]string{
		"layout": layout, "application": ApplicationName(cfg), "commit": git.Commit, "path": pkg.Publication.Path,
		"submittedAt": submitted.Format(time.RFC3339), "inventory": string(inventory)}}, nil
}

func unknown(i port.Intent) domain.Observation {
	return domain.Observation{Scope: i.Revision.Scope, IntendedRevision: i.Revision.ID, Sync: domain.SyncUnknown, Health: domain.HealthUnknown, Drift: domain.DriftUnknown, ObservedAt: time.Now().UTC()}
}

func pending(out domain.Observation, reason string) domain.Observation {
	out.Sync, out.Health, out.ReasonCode = domain.Pending, domain.Progressing, reason
	return out
}

// application reads the Environment's Application and proves it delivers this
// repository directory into the target namespace.
func (p *Provider) application(ctx context.Context, i port.Intent, r port.Receipt) (map[string]any, bool, error) {
	if p.Reader == nil || r.Handle["layout"] != layout || r.Handle["application"] == "" {
		return nil, false, ErrOwnership
	}
	cfg, err := ParseConfig(i.Binding.Config)
	if err != nil {
		return nil, false, err
	}
	if r.Handle["application"] != ApplicationName(cfg) {
		return nil, false, ErrOwnership
	}
	account, err := p.account(ctx, i.Binding)
	if err != nil {
		return nil, false, err
	}
	app, found, err := p.Reader.GetApplication(ctx, account, cfg.Namespace, r.Handle["application"])
	if err != nil || !found {
		return nil, found, err
	}
	spec, _ := app["spec"].(map[string]any)
	source, _ := spec["source"].(map[string]any)
	dest, _ := spec["destination"].(map[string]any)
	repoURL, _ := source["repoURL"].(string)
	if !sameRepository(repoURL, cfg.RepositoryURL) || asString(source["targetRevision"]) != cfg.Branch || strings.Trim(asString(source["path"]), "/") != cfg.Root || dest["namespace"] != i.Target.Namespace {
		return nil, true, ErrOwnership
	}
	return app, true, nil
}

func asString(v any) string { s, _ := v.(string); return s }

// failure reports a sync failure or Application error that happened after
// this submission, with Argo CD's message.
func failure(app map[string]any, since time.Time) (string, bool) {
	status, _ := app["status"].(map[string]any)
	op, _ := status["operationState"].(map[string]any)
	if phase := asString(op["phase"]); phase == "Failed" || phase == "Error" {
		started, err := time.Parse(time.RFC3339, asString(op["startedAt"]))
		if err == nil && !started.Before(since.Add(-clockSkew)) {
			return asString(op["message"]), true
		}
	}
	conditions, _ := status["conditions"].([]any)
	for _, raw := range conditions {
		c, _ := raw.(map[string]any)
		if t := asString(c["type"]); strings.HasSuffix(t, "Error") {
			return asString(c["message"]), true
		}
	}
	return "", false
}

func reasonCode(message string) string {
	lower := strings.ToLower(message)
	if strings.Contains(lower, "forbidden") || strings.Contains(lower, "is not permitted") {
		return "ARGOCD_FORBIDDEN"
	}
	return "ARGOCD_SYNC_FAILED"
}

// resourceState indexes the Application resources by kind/name in the
// target namespace.
func resourceState(app map[string]any, namespace string) map[string]map[string]any {
	status, _ := app["status"].(map[string]any)
	resources, _ := status["resources"].([]any)
	out := map[string]map[string]any{}
	for _, raw := range resources {
		res, _ := raw.(map[string]any)
		if ns := asString(res["namespace"]); ns != "" && ns != namespace {
			continue
		}
		out[asString(res["kind"])+"/"+asString(res["name"])] = res
	}
	return out
}

// Observe is read-only (UC-19 DEL-04): the Application must be present and
// without a failure after this submission, and every unit object must be live
// on the target cluster with this revision and a finished rollout.
func (p *Provider) Observe(ctx context.Context, i port.Intent, r port.Receipt) (domain.Observation, error) {
	out := unknown(i)
	if r.RevisionID != i.Revision.ID || r.PayloadDigest != i.Revision.PayloadDigest {
		return out, ErrOwnership
	}
	app, found, err := p.application(ctx, i, r)
	if err != nil {
		return out, err
	}
	if !found {
		return pending(out, "ARGOCD_APPLICATION_MISSING"), nil
	}
	since, err := time.Parse(time.RFC3339, r.Handle["submittedAt"])
	if err != nil {
		return out, ErrOwnership
	}
	var refs []execution.ObjectRef
	if json.Unmarshal([]byte(r.Handle["inventory"]), &refs) != nil || len(refs) == 0 {
		return out, ErrOwnership
	}
	if p.Cluster == nil {
		return out, ErrController
	}
	live, err := p.Cluster.Inspect(ctx, i.Target, refs)
	if err != nil {
		return out, err
	}
	current := true
	for _, ref := range refs {
		obj, ok := live[ref.Key()]
		md, _ := obj["metadata"].(map[string]any)
		ann, _ := md["annotations"].(map[string]any)
		if !ok || asString(md["uid"]) == "" || ann[RevisionAnnotation] != i.Revision.ID {
			current = false
			break
		}
	}
	if !current {
		if message, failed := failure(app, since); failed {
			out.Sync, out.Health, out.ReasonCode = domain.OutOfSync, domain.Degraded, reasonCode(message)
			return out, nil
		}
		return pending(out, ""), nil
	}
	resources := resourceState(app, i.Target.Namespace)
	rank := map[domain.Health]int{domain.Healthy: 0, domain.Progressing: 1, domain.Degraded: 2}
	worst, drift := domain.Healthy, false
	for _, ref := range refs {
		obj := live[ref.Key()]
		md, _ := obj["metadata"].(map[string]any)
		o := domain.ObjectObservation{APIVersion: ref.APIVersion, Kind: ref.Kind, Name: ref.Name, Namespace: i.Target.Namespace, UID: asString(md["uid"]), Health: k8s.ObjectHealth(ref.Kind, obj)}
		if res, ok := resources[ref.Kind+"/"+ref.Name]; ok {
			if prune, _ := res["requiresPruning"].(bool); !prune && res["status"] == "OutOfSync" {
				drift = true
			}
		}
		if rank[o.Health] > rank[worst] {
			worst = o.Health
		}
		out.Objects = append(out.Objects, o)
	}
	out.ObservedRevision, out.PayloadDigest, out.Complete = i.Revision.ID, i.Revision.PayloadDigest, true
	out.Sync, out.Drift, out.Health = domain.InSync, domain.NoDrift, worst
	if drift {
		out.Sync, out.Drift = domain.OutOfSync, domain.Detected
	}
	out.ObservedAt = time.Now().UTC()
	return out, nil
}

// Withdraw removes the unit tree from Git, deletes the index entry when no
// unit of the Environment remains, and waits until Argo CD no longer manages the unit objects
// (UC-19 RM-01/02). The ApplicationSet keeps prune off, so objects stay.
func (p *Provider) Withdraw(ctx context.Context, i port.Intent, r port.Receipt) (port.WithdrawalProof, error) {
	proof := port.WithdrawalProof{Receipt: r}
	if p.Guard == nil || p.Publishers == nil || r.Handle["layout"] != layout {
		return proof, ErrOwnership
	}
	if err := p.Guard(ctx, i); err != nil {
		return proof, err
	}
	cfg, err := ParseConfig(i.Binding.Config)
	if err != nil {
		return proof, err
	}
	if r.Handle["path"] == "" || !strings.HasPrefix(r.Handle["path"], cfg.Root+"/") {
		return proof, ErrOwnership
	}
	publisher, err := p.Publishers.ResolvePublisher(ctx, i.Binding)
	if err != nil {
		return proof, err
	}
	repo, ok := publisher.(Repository)
	if !ok {
		return proof, ErrController
	}
	guard := func(ctx context.Context) error { return p.Guard(ctx, i) }
	removal, err := publisher.Publish(ctx, publication(i.ID+"/withdraw", cfg, r.Handle["path"], nil), guard)
	if err != nil {
		return proof, err
	}
	remaining, err := repo.ListFiles(ctx, cfg.Branch, cfg.Root)
	if err != nil {
		return proof, err
	}
	if len(remaining) == 0 {
		index, err := p.indexPublisher(ctx, i.Binding, cfg)
		if err != nil {
			return proof, err
		}
		if err := publishIndex(ctx, index, indexIntent(i.ID+"/index-withdraw", cfg, nil), guard); err != nil {
			return proof, err
		}
	}
	var refs []execution.ObjectRef
	_ = json.Unmarshal([]byte(r.Handle["inventory"]), &refs)
	timeout, interval := p.WithdrawTimeout, p.PollInterval
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		stopped, err := p.managementStopped(wait, i, r, repo, cfg, removal.Commit, refs)
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			return proof, err
		}
		if stopped {
			proof.ManagementStopped, proof.RetainedObjects = true, refs
			return proof, nil
		}
		select {
		case <-wait.Done():
			return proof, domain.ErrOutcomeUnknown
		case <-time.After(interval):
		}
		if err := p.Guard(ctx, i); err != nil {
			return proof, err
		}
	}
}

// managementStopped: the Application is gone, or it synced a commit that
// contains the removal and none of the unit objects is managed any more.
func (p *Provider) managementStopped(ctx context.Context, i port.Intent, r port.Receipt, repo Repository, cfg Config, removal string, refs []execution.ObjectRef) (bool, error) {
	app, found, err := p.application(ctx, i, r)
	if err != nil {
		return false, err
	}
	if !found {
		return true, nil
	}
	status, _ := app["status"].(map[string]any)
	sync, _ := status["sync"].(map[string]any)
	revision := asString(sync["revision"])
	if revision == "" {
		return false, nil
	}
	if revision != removal {
		contains, err := repo.IsAncestor(ctx, cfg.Branch, removal, revision)
		if err != nil || !contains {
			return false, err
		}
	}
	resources := resourceState(app, i.Target.Namespace)
	for _, ref := range refs {
		if res, ok := resources[ref.Kind+"/"+ref.Name]; ok {
			if prune, _ := res["requiresPruning"].(bool); !prune {
				return false, nil
			}
		}
	}
	return true, nil
}

func (p *Provider) Reconcile(context.Context, port.Intent, port.Receipt) (port.Receipt, error) {
	return port.Receipt{}, domain.ErrUnsupported
}

// RemoveRetainedObjects deletes exact incarnations after management stopped.
func (p *Provider) RemoveRetainedObjects(ctx context.Context, i port.Intent, r port.Receipt, objects []port.AppliedObject) error {
	proof, err := p.Withdraw(ctx, i, r)
	if err != nil {
		return err
	}
	if !proof.ManagementStopped {
		return ErrOwnership
	}
	return p.remove(ctx, i, objects)
}

// PruneReleasedObjects removes objects an acknowledged newer revision no
// longer declares, only once that revision is ready. Argo CD keeps them as
// requiresPruning because the ApplicationSet disables prune.
func (p *Provider) PruneReleasedObjects(ctx context.Context, i port.Intent, r port.Receipt, objects []port.AppliedObject) error {
	observed, err := p.Observe(ctx, i, r)
	if err != nil {
		return err
	}
	if !observed.Ready(i.Revision, time.Now().UTC(), 30*time.Second) {
		return domain.ErrStale
	}
	current := map[string]bool{}
	for _, o := range observed.Objects {
		current[o.APIVersion+"/"+o.Kind+"/"+o.Name] = true
	}
	for _, o := range objects {
		if current[o.Key()] {
			return domain.ErrInvalid
		}
	}
	return p.remove(ctx, i, objects)
}

func (p *Provider) remove(ctx context.Context, i port.Intent, objects []port.AppliedObject) error {
	if p.Guard == nil || p.Cluster == nil {
		return ErrController
	}
	for _, o := range objects {
		if err := p.Guard(ctx, i); err != nil {
			return err
		}
		if err := p.Cluster.Remove(ctx, i.Target, o.ObjectRef, o.UID); err != nil {
			return err
		}
	}
	return nil
}

// ExportArtifact returns the admitted objects without delivery provenance.
func (p *Provider) ExportArtifact(_ context.Context, raw []byte) ([]execution.Manifest, error) {
	var pkg Package
	if json.Unmarshal(raw, &pkg) != nil || len(pkg.Bodies) == 0 {
		return nil, domain.ErrInvalid
	}
	return artifact.Export(pkg.Bodies)
}
