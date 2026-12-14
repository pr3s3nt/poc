package argocd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"orchestrator/internal/adapters/delivery/artifact"
	k8s "orchestrator/internal/adapters/kubernetes"
	"orchestrator/internal/application/clustersetup"
	domain "orchestrator/internal/domain/delivery"
	port "orchestrator/internal/ports/delivery"
	"orchestrator/internal/ports/execution"
	gitport "orchestrator/internal/ports/gitpublication"
	"orchestrator/internal/ports/persistence"
)

const (
	applicationAPI = "argoproj.io/v1alpha1"
	argoNamespace  = clustersetup.ArgoNamespace
	layout         = "argocd"
	secretType     = "argocd.argoproj.io/secret-type"
)

// Hub is the cluster-setup view the provider needs: the READY hub and spokes,
// and object access on the hub through the hub account's Connection.
type Hub interface {
	ReadyHub(ctx context.Context, org string) (persistence.ArgoHub, bool)
	ReadySpoke(ctx context.Context, org, key string) (persistence.ArgoSpoke, bool)
}

// HubCluster is the cluster-setup Kubernetes port (server-side apply,
// UID-preconditioned delete).
type HubCluster interface {
	Apply(ctx context.Context, t clustersetup.Target, objects []map[string]any, force bool) ([]persistence.ClusterObject, error)
	Get(ctx context.Context, t clustersetup.Target, apiVersion, kind, namespace, name string) (map[string]any, bool, error)
	Delete(ctx context.Context, t clustersetup.Target, o persistence.ClusterObject) error
	List(ctx context.Context, t clustersetup.Target, apiVersion, kind, namespace string) ([]map[string]any, error)
}

type PublisherResolver interface {
	ResolvePublisher(context.Context, port.BindingVersion) (gitport.Publisher, error)
}

// Spoke reads and removes delivered objects on the target cluster.
type Spoke interface {
	Inspect(ctx context.Context, target execution.Target, refs []execution.ObjectRef) (map[string]map[string]any, error)
	Remove(ctx context.Context, target execution.Target, ref execution.ObjectRef, uid string) error
}

// KubectlSpoke is the production Spoke through the target's Connection.
type KubectlSpoke struct {
	KubectlPath string
	Credentials execution.KubeconfigSource
}

func (k KubectlSpoke) Inspect(ctx context.Context, t execution.Target, refs []execution.ObjectRef) (map[string]map[string]any, error) {
	cli, close, err := k8s.OpenCLI(ctx, k.KubectlPath, k.Credentials, t)
	if err != nil {
		return nil, err
	}
	defer close()
	return k8s.InspectDeliveryObjects(ctx, cli, t, refs)
}

func (k KubectlSpoke) Remove(ctx context.Context, t execution.Target, ref execution.ObjectRef, uid string) error {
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
	Hub        Hub
	Cluster    HubCluster
	Publishers PublisherResolver
	Management ManagementTargets
	// OrganizationKey maps a binding's Organization ID to its key.
	OrganizationKey func(context.Context, string) (string, error)
	// ReaderCredentials returns {"Username","Password"} JSON for the repository.
	ReaderCredentials func(context.Context, port.BindingVersion) ([]byte, error)
	Spoke             Spoke
	Guard             func(context.Context, port.Intent) error
	RecoveryGuard     func(context.Context, port.Intent) error
}

func Capabilities() domain.Capabilities {
	return domain.Capabilities{ContractVersion: "v1", ExactRevision: true, DriftDetection: true, SelfHeal: true, PhasedDelivery: true, RetainOnWithdraw: true, GuardedPrune: true}
}

func (p *Provider) Describe(context.Context, port.BindingVersion) (domain.Capabilities, error) {
	return Capabilities(), nil
}

// hub resolves the Organization's READY hub and checks that the binding's
// management account is that hub.
func (p *Provider) hub(ctx context.Context, org string, b port.BindingVersion) (clustersetup.Target, error) {
	if p.Hub == nil || p.Management == nil {
		return clustersetup.Target{}, ErrHub
	}
	h, ok := p.Hub.ReadyHub(ctx, org)
	if !ok {
		return clustersetup.Target{}, ErrHub
	}
	mt, err := p.Management.ResolveManagementTarget(ctx, b)
	if err != nil || mt.Connection != h.ConnectionKey {
		return clustersetup.Target{}, ErrHub
	}
	return clustersetup.Target{Organization: org, Connection: h.ConnectionKey}, nil
}

func (p *Provider) Verify(ctx context.Context, b port.BindingVersion) (port.Verification, error) {
	now := time.Now().UTC()
	if p.OrganizationKey == nil || p.Publishers == nil {
		return port.Verification{ReasonCode: "VERIFICATION_FAILED", CheckedAt: now}, ErrController
	}
	org, err := p.OrganizationKey(ctx, b.OrganizationID)
	if err != nil {
		return port.Verification{ReasonCode: "VERIFICATION_FAILED", CheckedAt: now}, err
	}
	if _, err := p.hub(ctx, org, b); err != nil {
		return port.Verification{ReasonCode: "HUB_NOT_READY", CheckedAt: now}, nil
	}
	cfg, err := ParseConfig(b.Config)
	if errors.Is(err, ErrGitCA) {
		return port.Verification{ReasonCode: "GIT_CA_UNSUPPORTED", CheckedAt: now}, nil
	}
	if err != nil {
		return port.Verification{ReasonCode: "VERIFICATION_FAILED", CheckedAt: now}, err
	}
	// Per-application repositories are created at first deploy; a fixed
	// repository must be readable with the writer credential now.
	if !cfg.Policy.Enabled {
		if _, err := p.Publishers.ResolvePublisher(ctx, b); err != nil {
			return port.Verification{ReasonCode: "GIT_ACCESS_FAILED", CheckedAt: now}, nil
		}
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

func ownerLabels(i port.Intent, unit string) map[string]any {
	return map[string]any{"orchestrator.io/organization-id": i.Revision.Scope.OrganizationID, "orchestrator.io/environment-id": i.Revision.Scope.EnvironmentID, "orchestrator.io/delivery-unit": unit}
}

func owns(obj map[string]any, i port.Intent, unit string) bool {
	md, _ := obj["metadata"].(map[string]any)
	labels, _ := md["labels"].(map[string]any)
	for k, v := range ownerLabels(i, unit) {
		if labels[k] != v {
			return false
		}
	}
	return true
}

func projectName(i port.Intent) string {
	return "orch-env-" + hash(i.Revision.Scope.EnvironmentID)[:20]
}
func repoSecretName(org, url string) string {
	return "orch-repo-" + hash(org, url)[:20]
}

// hubObjects are the repository Secret, the AppProject of the Environment and
// the unit Application pinned to the published commit. The Application has
// no resources finalizer: withdrawal retains objects for guarded cleanup.
func (p *Provider) hubObjects(ctx context.Context, i port.Intent, pkg Package, cfg Config, commit, server string) ([]map[string]any, error) {
	if p.ReaderCredentials == nil {
		return nil, ErrConfig
	}
	raw, err := p.ReaderCredentials(ctx, i.Binding)
	if err != nil {
		return nil, ErrController
	}
	var cred struct{ Username, Password string }
	if json.Unmarshal(raw, &cred) != nil || cred.Username == "" || cred.Password == "" || strings.ContainsAny(cred.Username+cred.Password, "\x00\r\n") {
		return nil, ErrController
	}
	enc := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	secret := map[string]any{"apiVersion": "v1", "kind": "Secret", "type": "Opaque",
		"metadata": map[string]any{"name": repoSecretName(i.Revision.Scope.OrganizationID, cfg.RepositoryURL), "namespace": argoNamespace,
			"labels": map[string]any{secretType: "repository", "orchestrator.io/organization-id": i.Revision.Scope.OrganizationID, "orchestrator.io/delivery-binding": i.Binding.ID}},
		"data": map[string]any{"type": enc("git"), "url": enc(cfg.RepositoryURL), "username": enc(cred.Username), "password": enc(cred.Password)}}
	project := map[string]any{"apiVersion": applicationAPI, "kind": "AppProject",
		"metadata": map[string]any{"name": projectName(i), "namespace": argoNamespace,
			"labels": map[string]any{"orchestrator.io/organization-id": i.Revision.Scope.OrganizationID, "orchestrator.io/environment-id": i.Revision.Scope.EnvironmentID}},
		"spec": map[string]any{"description": "Orchestrator Environment", "sourceRepos": []any{cfg.RepositoryURL},
			"destinations":               []any{map[string]any{"server": server, "namespace": i.Target.Namespace}},
			"clusterResourceWhitelist":   []any{},
			"namespaceResourceWhitelist": []any{map[string]any{"group": "*", "kind": "*"}}}}
	automated := map[string]any{"prune": false, "selfHeal": i.Revision.Selection.SelfHeal}
	app := map[string]any{"apiVersion": applicationAPI, "kind": "Application",
		"metadata": map[string]any{"name": pkg.UnitName, "namespace": argoNamespace, "labels": ownerLabels(i, pkg.UnitName),
			"annotations": map[string]any{RevisionAnnotation: i.Revision.ID}},
		"spec": map[string]any{"project": projectName(i),
			"source":      map[string]any{"repoURL": cfg.RepositoryURL, "targetRevision": commit, "path": pkg.Publication.Path},
			"destination": map[string]any{"server": server, "namespace": i.Target.Namespace},
			"syncPolicy": map[string]any{"automated": automated, "syncOptions": []any{"CreateNamespace=false", "ServerSideApply=true"},
				"retry": map[string]any{"limit": int64(5), "backoff": map[string]any{"duration": "10s", "factor": int64(2), "maxDuration": "3m"}}}}}
	return []map[string]any{secret, project, app}, nil
}

func (p *Provider) spokeServer(ctx context.Context, i port.Intent) (string, error) {
	sp, ok := p.Hub.ReadySpoke(ctx, i.OrganizationKey, i.Target.Connection)
	if !ok || i.Target.Connection == "" {
		return "", ErrSpoke
	}
	return clustersetup.SpokeServer(sp), nil
}

func (p *Provider) Submit(ctx context.Context, i port.Intent, prepared port.Prepared) (port.Receipt, error) {
	if p.Guard == nil || p.Publishers == nil || p.Cluster == nil {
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
	hub, err := p.hub(ctx, i.OrganizationKey, i.Binding)
	if err != nil {
		return port.Receipt{}, err
	}
	server, err := p.spokeServer(ctx, i)
	if err != nil {
		return port.Receipt{}, err
	}
	// A live Application of this unit must be ours before anything changes.
	if cur, found, err := p.Cluster.Get(ctx, hub, applicationAPI, "Application", argoNamespace, pkg.UnitName); err != nil {
		return port.Receipt{}, err
	} else if found && !owns(cur, i, pkg.UnitName) {
		return port.Receipt{}, ErrOwnership
	}
	publisher, err := p.Publishers.ResolvePublisher(ctx, i.Binding)
	if err != nil {
		return port.Receipt{}, err
	}
	git, err := publisher.Publish(ctx, pkg.Publication, func(ctx context.Context) error { return p.Guard(ctx, i) })
	if err != nil {
		return port.Receipt{}, err
	}
	if git.IntentID != i.ID || git.TreeDigest != pkg.Publication.TreeDigest || git.Commit == "" {
		return port.Receipt{}, ErrOwnership
	}
	objects, err := p.hubObjects(ctx, i, pkg, cfg, git.Commit, server)
	if err != nil {
		return port.Receipt{}, err
	}
	if err := p.Guard(ctx, i); err != nil {
		return port.Receipt{}, err
	}
	applied, err := p.Cluster.Apply(ctx, hub, objects, false)
	if err != nil {
		return port.Receipt{}, err
	}
	uid := ""
	for _, o := range applied {
		if o.Kind == "Application" {
			uid = o.UID
		}
	}
	if uid == "" {
		return port.Receipt{}, ErrController
	}
	inventory, _ := json.Marshal(pkg.Objects)
	return port.Receipt{IntentID: i.ID, RevisionID: i.Revision.ID, PayloadDigest: i.Revision.PayloadDigest, Handle: map[string]string{
		"layout": layout, "application": pkg.UnitName, "applicationUID": uid, "commit": git.Commit, "path": pkg.Publication.Path,
		"server": server, "inventory": string(inventory)}}, nil
}

func unknown(i port.Intent) domain.Observation {
	return domain.Observation{Scope: i.Revision.Scope, IntendedRevision: i.Revision.ID, Sync: domain.SyncUnknown, Health: domain.HealthUnknown, Drift: domain.DriftUnknown, ObservedAt: time.Now().UTC()}
}

// application reads the receipted Application and proves its identity.
func (p *Provider) application(ctx context.Context, i port.Intent, r port.Receipt) (map[string]any, bool, clustersetup.Target, error) {
	if r.Handle["layout"] != layout || r.Handle["application"] == "" {
		return nil, false, clustersetup.Target{}, ErrOwnership
	}
	hub, err := p.hub(ctx, i.OrganizationKey, i.Binding)
	if err != nil {
		return nil, false, hub, err
	}
	app, found, err := p.Cluster.Get(ctx, hub, applicationAPI, "Application", argoNamespace, r.Handle["application"])
	if err != nil || !found {
		return nil, found, hub, err
	}
	md, _ := app["metadata"].(map[string]any)
	if md["uid"] != r.Handle["applicationUID"] || !owns(app, i, r.Handle["application"]) {
		return nil, true, hub, ErrOwnership
	}
	return app, true, hub, nil
}

// healthRank orders Argo CD health from best to worst.
var healthRank = map[string]int{"Healthy": 0, "Suspended": 1, "Progressing": 2, "Missing": 3, "Unknown": 3, "Degraded": 4}

// Observe is read-only. Sync and health are computed from the Application's
// resources at the pinned commit, ignoring objects Argo CD would prune: the
// platform removes those itself after the new revision is ready (guarded
// prune), so they must not hold readiness.
func (p *Provider) Observe(ctx context.Context, i port.Intent, r port.Receipt) (domain.Observation, error) {
	out := unknown(i)
	if p.Cluster == nil || r.RevisionID != i.Revision.ID || r.PayloadDigest != i.Revision.PayloadDigest {
		return out, ErrOwnership
	}
	app, found, _, err := p.application(ctx, i, r)
	if err != nil {
		return out, err
	}
	if !found {
		return out, ErrController
	}
	spec, _ := app["spec"].(map[string]any)
	source, _ := spec["source"].(map[string]any)
	if source["targetRevision"] != r.Handle["commit"] || source["path"] != r.Handle["path"] {
		return out, ErrOwnership
	}
	status, _ := app["status"].(map[string]any)
	syncStatus, _ := status["sync"].(map[string]any)
	op, _ := status["operationState"].(map[string]any)
	opResult, _ := op["syncResult"].(map[string]any)
	phase, _ := op["phase"].(string)
	if syncStatus["revision"] != r.Handle["commit"] || opResult["revision"] != r.Handle["commit"] {
		out.Sync, out.Health = domain.Pending, domain.Progressing
		return out, nil
	}
	switch phase {
	case "Running", "Terminating", "":
		out.Sync, out.Health = domain.Pending, domain.Progressing
		return out, nil
	case "Failed", "Error":
		message, _ := op["message"].(string)
		out.Sync, out.Health = domain.OutOfSync, domain.Degraded
		out.ReasonCode = applyReasonCode(message)
		return out, nil
	}
	worst, drift := "Healthy", false
	resources, _ := status["resources"].([]any)
	health := map[string]string{}
	for _, raw := range resources {
		res, _ := raw.(map[string]any)
		if prune, _ := res["requiresPruning"].(bool); prune {
			continue
		}
		if res["status"] == "OutOfSync" {
			drift = true
		}
		h, _ := res["health"].(map[string]any)
		if hs, _ := h["status"].(string); hs != "" {
			kind, _ := res["kind"].(string)
			name, _ := res["name"].(string)
			health[kind+"/"+name] = hs
			if healthRank[hs] > healthRank[worst] {
				worst = hs
			}
		}
	}
	var refs []execution.ObjectRef
	if json.Unmarshal([]byte(r.Handle["inventory"]), &refs) != nil || len(refs) == 0 {
		return out, ErrOwnership
	}
	if p.Spoke == nil {
		return out, ErrController
	}
	live, err := p.Spoke.Inspect(ctx, i.Target, refs)
	if err != nil {
		return out, err
	}
	rank := map[domain.Health]int{domain.Healthy: 0, domain.Progressing: 1, domain.Degraded: 2}
	liveWorst := domain.Healthy
	for _, ref := range refs {
		obj, ok := live[ref.Key()]
		if !ok {
			out.Sync, out.Health = domain.Pending, domain.Progressing
			return out, nil
		}
		md, _ := obj["metadata"].(map[string]any)
		ann, _ := md["annotations"].(map[string]any)
		uid, _ := md["uid"].(string)
		if uid == "" || ann[RevisionAnnotation] != i.Revision.ID {
			out.Sync, out.Health = domain.Pending, domain.Progressing
			return out, nil
		}
		// The live object's own status decides readiness; Argo CD 3 may not
		// persist per-resource health, and a missing value is not healthy.
		o := domain.ObjectObservation{APIVersion: ref.APIVersion, Kind: ref.Kind, Name: ref.Name, Namespace: i.Target.Namespace, UID: uid, Health: k8s.ObjectHealth(ref.Kind, obj)}
		switch health[ref.Kind+"/"+ref.Name] {
		case "Degraded":
			o.Health = domain.Degraded
		case "Progressing", "Missing":
			if o.Health == domain.Healthy {
				o.Health = domain.Progressing
			}
		}
		if rank[o.Health] > rank[liveWorst] {
			liveWorst = o.Health
		}
		out.Objects = append(out.Objects, o)
	}
	out.ObservedRevision, out.PayloadDigest, out.Complete = i.Revision.ID, i.Revision.PayloadDigest, true
	out.Sync, out.Drift = domain.InSync, domain.NoDrift
	if drift {
		out.Sync, out.Drift = domain.OutOfSync, domain.Detected
	}
	switch worst {
	case "Healthy", "Suspended":
		out.Health = domain.Healthy
	case "Degraded":
		out.Health = domain.Degraded
	default:
		out.Health = domain.Progressing
	}
	if rank[liveWorst] > rank[out.Health] {
		out.Health = liveWorst
	}
	out.ObservedAt = time.Now().UTC()
	return out, nil
}

func applyReasonCode(message string) string {
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "forbidden"):
		return "ARGOCD_FORBIDDEN"
	case strings.Contains(lower, "authentication") || strings.Contains(lower, "unauthorized"):
		return "ARGOCD_AUTH"
	}
	return "ARGOCD_APPLY_FAILED"
}

// Withdraw stops Argo CD management of the unit: the Application has no
// resources finalizer, so deleting it retains every delivered object.
func (p *Provider) Withdraw(ctx context.Context, i port.Intent, r port.Receipt) (port.WithdrawalProof, error) {
	if p.Guard == nil || p.Cluster == nil {
		return port.WithdrawalProof{}, ErrController
	}
	if err := p.Guard(ctx, i); err != nil {
		return port.WithdrawalProof{}, err
	}
	app, found, hub, err := p.application(ctx, i, r)
	if err != nil && !errors.Is(err, ErrOwnership) {
		return port.WithdrawalProof{}, err
	}
	if errors.Is(err, ErrOwnership) && found {
		// Replaced by another incarnation: never delete what is not ours.
		return port.WithdrawalProof{}, err
	}
	if found {
		md, _ := app["metadata"].(map[string]any)
		if finalizers, _ := md["finalizers"].([]any); len(finalizers) > 0 {
			return port.WithdrawalProof{}, ErrOwnership
		}
		if err := p.Cluster.Delete(ctx, hub, persistence.ClusterObject{APIVersion: applicationAPI, Kind: "Application", Namespace: argoNamespace, Name: r.Handle["application"], UID: r.Handle["applicationUID"]}); err != nil {
			return port.WithdrawalProof{}, err
		}
	}
	if err == nil || !found {
		if err := p.releaseShared(ctx, i, r.Handle["application"]); err != nil {
			return port.WithdrawalProof{}, err
		}
	}
	var refs []execution.ObjectRef
	_ = json.Unmarshal([]byte(r.Handle["inventory"]), &refs)
	return port.WithdrawalProof{Receipt: r, ManagementStopped: true, RetainedObjects: refs}, nil
}

// releaseShared removes the Environment's AppProject once no Application uses
// it, and the repository Secret (a reader credential) once no Application
// reads that repository. Each is deleted only when its labels show this
// Organization/Environment created it, by exact UID.
func (p *Provider) releaseShared(ctx context.Context, i port.Intent, withdrawn string) error {
	hub, err := p.hub(ctx, i.OrganizationKey, i.Binding)
	if err != nil {
		return err
	}
	apps, err := p.Cluster.List(ctx, hub, applicationAPI, "Application", argoNamespace)
	if err != nil {
		return err
	}
	cfg, _ := ParseConfig(i.Binding.Config)
	projectUsed, repoUsed := false, false
	for _, app := range apps {
		md, _ := app["metadata"].(map[string]any)
		if md["name"] == withdrawn {
			continue
		}
		spec, _ := app["spec"].(map[string]any)
		src, _ := spec["source"].(map[string]any)
		projectUsed = projectUsed || spec["project"] == projectName(i)
		repoUsed = repoUsed || (cfg.RepositoryURL != "" && src["repoURL"] == cfg.RepositoryURL)
	}
	release := func(apiVersion, kind, name string, want map[string]any) error {
		obj, found, err := p.Cluster.Get(ctx, hub, apiVersion, kind, argoNamespace, name)
		if err != nil || !found {
			return err
		}
		md, _ := obj["metadata"].(map[string]any)
		labels, _ := md["labels"].(map[string]any)
		for k, v := range want {
			if labels[k] != v {
				return nil // not ours: leave it
			}
		}
		uid, _ := md["uid"].(string)
		return p.Cluster.Delete(ctx, hub, persistence.ClusterObject{APIVersion: apiVersion, Kind: kind, Namespace: argoNamespace, Name: name, UID: uid})
	}
	org := i.Revision.Scope.OrganizationID
	if !projectUsed {
		if err := release(applicationAPI, "AppProject", projectName(i), map[string]any{"orchestrator.io/organization-id": org, "orchestrator.io/environment-id": i.Revision.Scope.EnvironmentID}); err != nil {
			return err
		}
	}
	if !repoUsed && cfg.RepositoryURL != "" {
		return release("v1", "Secret", repoSecretName(org, cfg.RepositoryURL), map[string]any{secretType: "repository", "orchestrator.io/organization-id": org})
	}
	return nil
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
// longer declares, only once that revision is ready.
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
	if p.Guard == nil || p.Spoke == nil {
		return ErrController
	}
	for _, o := range objects {
		if err := p.Guard(ctx, i); err != nil {
			return err
		}
		if err := p.Spoke.Remove(ctx, i.Target, o.ObjectRef, o.UID); err != nil {
			return err
		}
	}
	return nil
}

// SameExecution compares the acknowledged Job set with a proposed one.
func (p *Provider) SameExecution(_ context.Context, raw []byte, proposed []execution.Manifest) (bool, error) {
	var pkg Package
	if json.Unmarshal(raw, &pkg) != nil || len(pkg.Bodies) == 0 {
		return false, domain.ErrInvalid
	}
	var prior, next []map[string]any
	for _, b := range pkg.Bodies {
		if b["kind"] != "Job" {
			return false, domain.ErrInvalid
		}
		prior = append(prior, b)
	}
	for _, m := range proposed {
		if m.Kind != "Job" {
			return false, domain.ErrInvalid
		}
		b, err := json.Marshal(m.Object)
		if err != nil {
			return false, err
		}
		var obj map[string]any
		if json.Unmarshal(b, &obj) != nil {
			return false, domain.ErrInvalid
		}
		next = append(next, obj)
	}
	return artifact.SameExecution(prior, next)
}

// ExportArtifact returns the admitted objects without delivery provenance.
func (p *Provider) ExportArtifact(_ context.Context, raw []byte) ([]execution.Manifest, error) {
	var pkg Package
	if json.Unmarshal(raw, &pkg) != nil || len(pkg.Bodies) == 0 {
		return nil, domain.ErrInvalid
	}
	return artifact.Export(pkg.Bodies)
}
