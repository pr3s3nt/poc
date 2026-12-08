package clustersetup

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"orchestrator/internal/ports/persistence"
)

const testOrg = "acme"

type harness struct {
	svc     *Service
	repo    *memRepo
	cluster *fakeCluster
	reg     *fakeRegistry
	creds   *fakeCreds
	conns   fakeConns
	clock   *testClock
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{repo: newMemRepo(), cluster: newFakeCluster(), reg: &fakeRegistry{missing: map[string]bool{}}, creds: &fakeCreds{},
		conns: fakeConns{}, clock: &testClock{now: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}}
	for _, key := range []string{"stg", "prd"} {
		h.conns[testOrg+"|"+key] = kubeConn(testOrg, key)
	}
	h.svc = New(h.repo, h.conns, h.creds, h.cluster, h.reg, Config{Installation: "inst-1", Instance: "proc-1", Now: h.clock.Now, PollInterval: time.Millisecond, ProbeTimeout: time.Second})
	t.Cleanup(func() { h.svc.cancel(); h.svc.Wait() })
	return h
}

func (h *harness) configureRegistry(t *testing.T) {
	t.Helper()
	pw := "robot-secret-value"
	if _, err := h.svc.SaveRegistry(context.Background(), testOrg, "pe", RegistryInput{Host: "harbor.local:8443", Project: "platform", RobotUsername: "robot$platform", RobotPassword: &pw}); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) waitOp(t *testing.T, id string) OperationView {
	t.Helper()
	h.svc.Wait()
	op, err := h.svc.Operation(context.Background(), testOrg, id)
	if err != nil {
		t.Fatal(err)
	}
	return op
}

func (h *harness) installHub(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	p, err := h.svc.HubPreview(ctx, testOrg, "stg", HubInstall, "pe")
	if err != nil || p.Status != PreviewReady {
		t.Fatalf("install preview: %v %+v", err, p.Blockers)
	}
	id, err := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token)
	if err != nil {
		t.Fatal(err)
	}
	if op := h.waitOp(t, id); op.Status != OpSucceeded {
		t.Fatalf("install failed: %+v", op)
	}
}

func hasBlocker(p Preview, code string) bool {
	for _, b := range p.Blockers {
		if b.Code == code {
			return true
		}
	}
	return false
}

func TestHubInstallFromInternalRegistry(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	p, err := h.svc.HubPreview(ctx, testOrg, "stg", HubInstall, "pe")
	if err != nil || p.Status != PreviewBlocked || !hasBlocker(p, ReasonRegistryMissing) || p.Token != "" {
		t.Fatalf("missing registry not blocked: %v %+v", err, p)
	}
	h.configureRegistry(t)
	h.reg.missing[argoCDImage.Upstream] = true
	p, _ = h.svc.HubPreview(ctx, testOrg, "stg", HubInstall, "pe")
	if !hasBlocker(p, ReasonArtifactMissing) || len(p.MissingArtifacts) != 1 || !strings.Contains(p.MissingArtifacts[0], "harbor.local:8443/platform/argoproj/argocd:v3.6.4") {
		t.Fatalf("missing artifact not reported: %+v", p)
	}
	delete(h.reg.missing, argoCDImage.Upstream)
	h.installHub(t)

	hub, err := h.repo.GetArgoHub(ctx, testOrg)
	if err != nil || hub.Status != StatusReady || hub.InstalledVersion != ArgoCDVersion || hub.Ownership != OwnershipInstalled || len(hub.Receipt) < 50 {
		t.Fatalf("hub record: %v %+v", err, hub)
	}
	// Every pod image comes from the internal registry by digest with the pull secret.
	server, ok, _ := h.cluster.Get(ctx, Target{testOrg, "stg"}, "apps/v1", "Deployment", ArgoNamespace, "argocd-server")
	if !ok {
		t.Fatal("argocd-server not applied")
	}
	b, _ := json.Marshal(server)
	if !strings.Contains(string(b), "harbor.local:8443/platform/argoproj/argocd@"+argoCDImage.Digest) || !strings.Contains(string(b), PullSecretName) || strings.Contains(string(b), "quay.io") {
		t.Fatalf("image not rewritten: %s", b)
	}
	if labelsOf(server)[LabelManagedBy] != "inst-1" || labelsOf(server)[LabelOrganization] != testOrg {
		t.Fatal("ownership labels missing")
	}
	for _, objs := range h.cluster.applies["stg"] {
		for _, o := range objs {
			if k := keyOf(o); !clusterScopedKinds[k.Kind] && k.Namespace != ArgoNamespace {
				t.Fatalf("object outside argocd namespace: %s", k)
			}
		}
	}
	// The pull credential never appears in public results.
	sum, _ := h.svc.Summary(ctx, testOrg)
	view, _ := json.Marshal([]any{sum, p})
	if strings.Contains(string(view), "robot-secret-value") {
		t.Fatal("credential leaked")
	}
	if sum.Hub == nil || sum.Hub.Status != StatusReady || sum.Hub.UpgradeAvailable {
		t.Fatalf("summary: %+v", sum.Hub)
	}
	p, _ = h.svc.HubPreview(ctx, testOrg, "prd", HubInstall, "pe")
	if !hasBlocker(p, ReasonHubExists) {
		t.Fatal("second hub not blocked")
	}
	p, _ = h.svc.HubPreview(ctx, testOrg, "stg", HubUpgrade, "pe")
	if !hasBlocker(p, ReasonUpToDate) {
		t.Fatal("up-to-date upgrade not blocked")
	}
}

func TestHubApplyRejectsStaleAndReplaysToken(t *testing.T) {
	h := newHarness(t)
	h.configureRegistry(t)
	ctx := context.Background()
	p, _ := h.svc.HubPreview(ctx, testOrg, "stg", HubInstall, "pe")
	// The registry changed after the Preview: the token is stale.
	pw := "other"
	if _, err := h.svc.SaveRegistry(ctx, testOrg, "pe", RegistryInput{Host: "harbor.local:8443", Project: "platform", RobotUsername: "robot$platform", RobotPassword: &pw, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token); !errors.Is(err, ErrStalePreview) {
		t.Fatal("stale token accepted", err)
	}
	p, _ = h.svc.HubPreview(ctx, testOrg, "stg", HubInstall, "pe")
	if _, err := h.svc.HubApply(ctx, testOrg, "stg", "other-user", p.Token); !errors.Is(err, ErrStalePreview) {
		t.Fatal("token of another actor accepted", err)
	}
	if _, err := h.svc.HubApply(ctx, testOrg, "prd", "pe", p.Token); !errors.Is(err, ErrStalePreview) {
		t.Fatal("token for another account accepted", err)
	}
	id, err := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token)
	if err != nil {
		t.Fatal(err)
	}
	again, err := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token)
	if err != nil || again != id {
		t.Fatal("replay did not return the same operation", err)
	}
	h.clock.Advance(PreviewTTL + time.Minute)
	p2, _ := h.svc.HubPreview(ctx, testOrg, "stg", HubRemove, "pe")
	h.clock.Advance(PreviewTTL + time.Minute)
	if _, err := h.svc.HubApply(ctx, testOrg, "stg", "pe", p2.Token); !errors.Is(err, ErrStalePreview) {
		t.Fatal("expired token accepted", err)
	}
}

func TestExistingArgoCDIsAdoptedNotOverwritten(t *testing.T) {
	h := newHarness(t)
	h.configureRegistry(t)
	ctx := context.Background()
	existing := map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "argocd-server", "namespace": ArgoNamespace},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"containers": []any{map[string]any{"image": "quay.io/argoproj/argocd:v3.5.0"}}}}}}
	h.cluster.mu.Lock()
	h.cluster.put("stg", existing)
	h.cluster.mu.Unlock()
	p, _ := h.svc.HubPreview(ctx, testOrg, "stg", HubInstall, "pe")
	if !hasBlocker(p, ReasonArgoCDExists) || p.Detected.Owner != ownerUnmanaged || p.Detected.Version != "v3.5.0" {
		t.Fatalf("unmanaged Argo CD not detected: %+v", p)
	}
	p, _ = h.svc.HubPreview(ctx, testOrg, "stg", HubAdopt, "pe")
	if p.Status != PreviewReady {
		t.Fatalf("adopt blocked: %+v", p.Blockers)
	}
	id, _ := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token)
	if op := h.waitOp(t, id); op.Status != OpSucceeded {
		t.Fatalf("adopt failed: %+v", op)
	}
	hub, _ := h.repo.GetArgoHub(ctx, testOrg)
	if hub.Ownership != OwnershipAdopted || hub.InstalledVersion != "v3.5.0" {
		t.Fatalf("adopted hub: %+v", hub)
	}
	sum, _ := h.svc.Summary(ctx, testOrg)
	if !sum.Hub.UpgradeAvailable {
		t.Fatal("older adopted Argo CD offers no upgrade")
	}
	// Another installation's Argo CD is read-only.
	h2 := newHarness(t)
	h2.configureRegistry(t)
	foreign := deepCopy(existing)
	setLabels(foreign, map[string]any{LabelManagedBy: "other-installation", LabelOrganization: testOrg})
	h2.cluster.mu.Lock()
	h2.cluster.put("stg", foreign)
	h2.cluster.mu.Unlock()
	for _, action := range []string{HubInstall, HubAdopt} {
		p, _ := h2.svc.HubPreview(ctx, testOrg, "stg", action, "pe")
		if !hasBlocker(p, ReasonForeignOwner) {
			t.Fatalf("%s on foreign Argo CD not blocked", action)
		}
	}
}

func probeLogs(uid string, exit int, http string) func(map[string]any) string {
	return func(map[string]any) string {
		body := `{"kind":"Namespace","apiVersion":"v1","metadata":{"name":"kube-system","uid":"` + uid + `"}}`
		return body + "\nprobe-http=" + http + "\nprobe-exit=" + string(rune('0'+exit))
	}
}

func (h *harness) seedNamespace(conn, uid string) {
	h.cluster.mu.Lock()
	defer h.cluster.mu.Unlock()
	h.cluster.objects[objKey(conn, "Namespace", "", "kube-system")] = map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "kube-system", "uid": uid}}
}

const prdUID = "11111111-2222-4333-8444-555555555555"

func TestSpokeConnectProbesFromHubAndRegisters(t *testing.T) {
	h := newHarness(t)
	h.configureRegistry(t)
	h.installHub(t)
	ctx := context.Background()
	h.seedNamespace("prd", prdUID)
	h.seedNamespace("stg", "99999999-2222-4333-8444-555555555555")
	h.cluster.certs["prd"] = CertificateNames{DNSNames: []string{"poc112-prd-control-plane", "kubernetes"}, IPs: []string{"172.19.0.3"}}

	p, _ := h.svc.SpokePreview(ctx, testOrg, "prd", SpokeConnect, "", "pe")
	if !hasBlocker(p, ReasonAddressRequired) {
		t.Fatal("missing address not blocked")
	}
	p, _ = h.svc.SpokePreview(ctx, testOrg, "prd", SpokeConnect, "10.0.0.9:6443", "pe")
	if !hasBlocker(p, ReasonAddressNotInCert) {
		t.Fatal("address outside the certificate not blocked")
	}
	p, err := h.svc.SpokePreview(ctx, testOrg, "prd", SpokeConnect, "https://poc112-prd-control-plane:6443", "pe")
	if err != nil || p.Status != PreviewReady {
		t.Fatalf("connect preview: %v %+v", err, p.Blockers)
	}
	logs := probeLogs(prdUID, 0, "200")
	numericUser := false
	h.cluster.probe = func(job map[string]any) string {
		// Kubelet cannot verify runAsNonRoot for images with a named user.
		pod := job["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)
		sc := pod["securityContext"].(map[string]any)
		uid, ok := sc["runAsUser"].(int64)
		numericUser = ok && uid > 0 && sc["runAsNonRoot"] == true
		return logs(job)
	}
	id, err := h.svc.SpokeApply(ctx, testOrg, "prd", "pe", p.Token)
	if err != nil {
		t.Fatal(err)
	}
	if op := h.waitOp(t, id); op.Status != OpSucceeded {
		t.Fatalf("connect failed: %+v", op)
	}
	if !numericUser {
		t.Fatal("probe pod must run as a numeric non-root user")
	}
	sp, ok := h.svc.ReadySpoke(ctx, testOrg, "prd")
	if !ok || sp.Address != "poc112-prd-control-plane:6443" || sp.ClusterUID != prdUID || len(sp.Receipt) != 4 {
		t.Fatalf("spoke: %+v", sp)
	}
	secret, found, _ := h.cluster.Get(ctx, Target{testOrg, "stg"}, "v1", "Secret", ArgoNamespace, ClusterSecretName(testOrg, "prd"))
	if !found || labelsOf(secret)[clusterSecretType] != "cluster" {
		t.Fatal("cluster Secret not registered on the hub")
	}
	// The probe Job and its credential Secret are removed.
	probe := "orch-probe-" + shortHash(id)
	if h.cluster.has("stg", "Job", ArgoNamespace, probe) || h.cluster.has("stg", "Secret", ArgoNamespace, probe) {
		t.Fatal("probe objects left on the hub")
	}
	op, _ := h.svc.Operation(ctx, testOrg, id)
	view, _ := json.Marshal([]any{op, p})
	if strings.Contains(string(view), "c2VjcmV0LXRva2Vu") || strings.Contains(string(view), "secret-token") {
		t.Fatal("spoke token leaked")
	}

	// The hub itself becomes a spoke in-cluster, without an address.
	p, _ = h.svc.SpokePreview(ctx, testOrg, "stg", SpokeConnect, "", "pe")
	if p.Status != PreviewReady {
		t.Fatalf("in-cluster preview: %+v", p.Blockers)
	}
	id, _ = h.svc.SpokeApply(ctx, testOrg, "stg", "pe", p.Token)
	if op := h.waitOp(t, id); op.Status != OpSucceeded {
		t.Fatalf("in-cluster connect: %+v", op)
	}
	if sp, ok := h.svc.ReadySpoke(ctx, testOrg, "stg"); !ok || !sp.InCluster {
		t.Fatal("in-cluster spoke not ready")
	}

	// An Application targeting the spoke blocks disconnect; the hub cannot be removed while spokes remain.
	h.cluster.mu.Lock()
	h.cluster.put("stg", map[string]any{"apiVersion": applicationAPI, "kind": "Application", "metadata": map[string]any{"name": "web", "namespace": ArgoNamespace},
		"spec": map[string]any{"destination": map[string]any{"server": "https://poc112-prd-control-plane:6443"}}})
	h.cluster.mu.Unlock()
	p, _ = h.svc.SpokePreview(ctx, testOrg, "prd", SpokeDisconnect, "", "pe")
	if !hasBlocker(p, ReasonTargetsRemain) {
		t.Fatal("disconnect with targeting Application not blocked")
	}
	p, _ = h.svc.HubPreview(ctx, testOrg, "stg", HubRemove, "pe")
	if !hasBlocker(p, ReasonTargetsRemain) {
		t.Fatal("hub removal with spokes not blocked")
	}
	h.cluster.mu.Lock()
	delete(h.cluster.objects, objKey("stg", "Application", ArgoNamespace, "web"))
	h.cluster.mu.Unlock()
	p, _ = h.svc.SpokePreview(ctx, testOrg, "prd", SpokeDisconnect, "", "pe")
	id, _ = h.svc.SpokeApply(ctx, testOrg, "prd", "pe", p.Token)
	if op := h.waitOp(t, id); op.Status != OpSucceeded {
		t.Fatalf("disconnect: %+v", op)
	}
	if h.cluster.has("prd", "ServiceAccount", "kube-system", spokeManager) || h.cluster.has("stg", "Secret", ArgoNamespace, ClusterSecretName(testOrg, "prd")) {
		t.Fatal("disconnect left spoke objects")
	}
}

func TestSpokeProbeFailuresRejectAndCleanUp(t *testing.T) {
	for name, tc := range map[string]struct {
		logs   func(map[string]any) string
		reason string
	}{
		"other cluster": {probeLogs("00000000-2222-4333-8444-555555555555", 0, "200"), ReasonIdentityMismatch},
		"certificate": {func(map[string]any) string {
			return "curl: (60) SSL: no alternative certificate subject name matches\nprobe-http=000\nprobe-exit=60"
		}, ReasonAddressNotInCert},
		"unreachable": {func(map[string]any) string { return "curl: (7) Failed to connect\nprobe-http=000\nprobe-exit=7" }, ReasonAddressUnreachable},
		"credential":  {probeLogs(prdUID, 0, "401"), ReasonCredentialRejected},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.configureRegistry(t)
			h.installHub(t)
			ctx := context.Background()
			h.seedNamespace("prd", prdUID)
			h.cluster.certs["prd"] = CertificateNames{DNSNames: []string{"poc112-prd-control-plane"}}
			p, _ := h.svc.SpokePreview(ctx, testOrg, "prd", SpokeConnect, "poc112-prd-control-plane:6443", "pe")
			h.cluster.probe = tc.logs
			id, err := h.svc.SpokeApply(ctx, testOrg, "prd", "pe", p.Token)
			if err != nil {
				t.Fatal(err)
			}
			op := h.waitOp(t, id)
			if op.Status != OpFailed || op.ReasonCode != tc.reason {
				t.Fatalf("operation: %+v", op)
			}
			sp, _ := h.svc.findSpoke(ctx, testOrg, "prd")
			if sp.Status != StatusRejected || sp.ReasonCode != tc.reason || len(sp.Receipt) != 0 {
				t.Fatalf("spoke: %+v", sp)
			}
			if h.cluster.has("prd", "ServiceAccount", "kube-system", spokeManager) || h.cluster.has("stg", "Secret", ArgoNamespace, ClusterSecretName(testOrg, "prd")) {
				t.Fatal("rejected spoke left objects")
			}
			// A rejected spoke can be retried with a corrected address.
			p, _ = h.svc.SpokePreview(ctx, testOrg, "prd", SpokeConnect, "poc112-prd-control-plane:6443", "pe")
			if p.Status != PreviewReady {
				t.Fatalf("retry blocked: %+v", p.Blockers)
			}
		})
	}
}

func TestHubRemoveDeletesReceiptAndBusyGuard(t *testing.T) {
	h := newHarness(t)
	h.configureRegistry(t)
	h.installHub(t)
	ctx := context.Background()
	p, _ := h.svc.HubPreview(ctx, testOrg, "stg", HubRemove, "pe")
	if p.Status != PreviewReady || len(p.Objects) < 50 {
		t.Fatalf("remove preview: %+v", p.Blockers)
	}
	// Another running operation on the same cluster makes Apply busy.
	if err := h.repo.CreateClusterOperation(ctx, persistence.ClusterOperation{ID: "op-x", OrganizationKey: testOrg, ConnectionKey: "stg", RequestDigest: "x", Status: OpRunning, Owner: "other", Fence: 1, LeaseUntil: h.clock.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token); !errors.Is(err, ErrBusy) {
		t.Fatal("busy cluster accepted", err)
	}
	// The owner stopped renewing: the sweep releases the cluster.
	h.clock.Advance(2 * time.Hour)
	h.svc.Sweep(ctx)
	p, _ = h.svc.HubPreview(ctx, testOrg, "stg", HubRemove, "pe")
	id, err := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token)
	if err != nil {
		t.Fatal(err)
	}
	if op := h.waitOp(t, id); op.Status != OpSucceeded {
		t.Fatalf("remove: %+v", op)
	}
	if _, err := h.repo.GetArgoHub(ctx, testOrg); !errors.Is(err, persistence.ErrNotFound) {
		t.Fatal("hub record kept")
	}
	if h.cluster.has("stg", "Deployment", ArgoNamespace, "argocd-server") || h.cluster.has("stg", "Namespace", "", ArgoNamespace) {
		t.Fatal("Argo CD objects kept")
	}
	last := h.cluster.deleted[len(h.cluster.deleted)-1]
	if !strings.HasSuffix(last, "|Namespace|argocd") {
		t.Fatalf("namespace not deleted last: %s", last)
	}
}

func TestRolloutFailureMarksHubFailedAndAllowsRepair(t *testing.T) {
	h := newHarness(t)
	h.configureRegistry(t)
	ctx := context.Background()
	h.cluster.applyErr["stg"] = errors.New("apply rejected")
	p, _ := h.svc.HubPreview(ctx, testOrg, "stg", HubInstall, "pe")
	id, _ := h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token)
	op := h.waitOp(t, id)
	if op.Status != OpFailed || op.ReasonCode != ReasonApplyFailed || op.Steps[0].Status != StepFailed || op.Steps[1].Status != StepSkipped || op.Steps[1].ReasonCode != "" {
		t.Fatalf("operation: %+v", op)
	}
	hub, _ := h.repo.GetArgoHub(ctx, testOrg)
	if hub.Status != StatusFailed || hub.ReasonCode != ReasonApplyFailed {
		t.Fatalf("hub: %+v", hub)
	}
	delete(h.cluster.applyErr, "stg")
	p, _ = h.svc.HubPreview(ctx, testOrg, "stg", HubUpgrade, "pe")
	if p.Status != PreviewReady {
		t.Fatalf("repair blocked: %+v", p.Blockers)
	}
	id, _ = h.svc.HubApply(ctx, testOrg, "stg", "pe", p.Token)
	if op := h.waitOp(t, id); op.Status != OpSucceeded {
		t.Fatalf("repair: %+v", op)
	}
}

func TestAddressAndProbeHelpers(t *testing.T) {
	for in, want := range map[string]string{
		"poc112-prd-control-plane:6443":         "poc112-prd-control-plane:6443",
		"https://API.example.com":               "api.example.com:443",
		"https://10.1.2.3:6443/":                "10.1.2.3:6443",
		"bad host:1":                            "",
		"https://u:p@host:6443":                 "",
		"host:0":                                "",
		"[::1]:6443":                            "",
		"host:6443/path":                        "",
		"-bad.example:6443":                     "",
		"very.long." + strings.Repeat("a", 300): "",
	} {
		got, ok := NormalizeAddress(in)
		if (want == "") == ok || got != want {
			t.Errorf("%q -> %q %v", in, got, ok)
		}
	}
	names := CertificateNames{DNSNames: []string{"*.example.com", "kubernetes"}, IPs: []string{"10.1.2.3"}}
	for addr, want := range map[string]bool{"api.example.com:443": true, "a.b.example.com:443": false, "kubernetes:6443": true, "10.1.2.3:6443": true, "10.1.2.4:6443": false} {
		if certificateCovers(names, addr) != want {
			t.Errorf("%s covered != %v", addr, want)
		}
	}
	if _, err := parseToken("cs1.INSTALL..1.short.x"); err == nil {
		t.Error("malformed token accepted")
	}
}

func TestRegistrySettingsKeepPasswordPrivate(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	bad := "not a certificate"
	if _, err := h.svc.SaveRegistry(ctx, testOrg, "pe", RegistryInput{Host: "harbor.local", Project: "platform", CABundle: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid CA accepted", err)
	}
	if _, err := h.svc.SaveRegistry(ctx, testOrg, "pe", RegistryInput{Host: "Harbor Local", Project: "platform"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid host accepted", err)
	}
	h.configureRegistry(t)
	v, _ := h.svc.Registry(ctx, testOrg)
	b, _ := json.Marshal(v)
	if !v.RobotConfigured || strings.Contains(string(b), "robot-secret-value") {
		t.Fatalf("registry view: %s", b)
	}
	// Keeping the password: same username without a new password.
	v, err := h.svc.SaveRegistry(ctx, testOrg, "pe", RegistryInput{Host: "harbor.local:8443", Project: "mirror", RobotUsername: "robot$platform", Version: 1})
	if err != nil || v.Project != "mirror" || !v.RobotConfigured {
		t.Fatal("password not kept", err)
	}
	if _, err := h.svc.SaveRegistry(ctx, testOrg, "pe", RegistryInput{Host: "harbor.local:8443", Project: "mirror", RobotUsername: "robot$other", Version: 2}); !errors.Is(err, ErrInvalid) {
		t.Fatal("username change without password accepted", err)
	}
	if _, err := h.svc.SaveRegistry(ctx, testOrg, "pe", RegistryInput{Host: "harbor.local:8443", Project: "mirror", Version: 1}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale version accepted", err)
	}
	list, err := h.svc.MirrorList(ctx, testOrg)
	if err != nil || len(list.Artifacts) != len(MirrorList()) || list.Artifacts[0].Internal != "harbor.local:8443/mirror/argoproj/argocd@"+argoCDImage.Digest {
		t.Fatalf("mirror list: %v %+v", err, list)
	}
}

func TestRenderedHubMatchesPinnedCatalog(t *testing.T) {
	m, err := RenderHub(Owner{Installation: "i", Organization: "o"}, Registry{Host: "harbor.local", Project: "p"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, o := range m.Objects {
		kinds[keyOf(o).Kind]++
	}
	if kinds["CustomResourceDefinition"] != 3 || kinds["Deployment"] != 6 || kinds["StatefulSet"] != 1 || kinds["Namespace"] != 1 || kinds["Secret"] != 2 {
		t.Fatalf("unexpected objects: %v", kinds)
	}
	if len(m.Workloads) != 7 {
		t.Fatalf("workloads: %d", len(m.Workloads))
	}
	saved := argoCDInstallYAML
	argoCDInstallYAML = append([]byte("# tampered\n"), saved...)
	defer func() { argoCDInstallYAML = saved }()
	if _, err := RenderHub(Owner{}, Registry{Host: "harbor.local", Project: "p"}, "", nil); err == nil {
		t.Fatal("tampered catalog accepted")
	}
}
