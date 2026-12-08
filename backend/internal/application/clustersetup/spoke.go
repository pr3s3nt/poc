package clustersetup

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence"
)

// Spoke actions (contract "Spoke preview").
const (
	SpokeConnect    = "CONNECT"
	SpokeDisconnect = "DISCONNECT"
)

const (
	spokeManager      = "orchestrator-argocd-manager"
	spokeManagerToken = "orchestrator-argocd-manager-token"
	inClusterServer   = "https://kubernetes.default.svc"
	clusterSecretType = "argocd.argoproj.io/secret-type"
)

var addressHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// NormalizeAddress accepts host, host:port or https://host[:port] and returns
// host:port. Only DNS names and IPv4 literals are accepted.
func NormalizeAddress(raw string) (string, bool) {
	a := strings.TrimSpace(strings.ToLower(raw))
	a = strings.TrimPrefix(a, "https://")
	a = strings.TrimSuffix(a, "/")
	if a == "" || len(a) > 260 || strings.ContainsAny(a, "/?#@ ") {
		return "", false
	}
	host, port := a, "443"
	if h, p, err := net.SplitHostPort(a); err == nil {
		host, port = h, p
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() == nil {
			return "", false
		}
	} else if !addressHost.MatchString(host) {
		return "", false
	}
	return net.JoinHostPort(host, port), true
}

// certificateCovers reports whether the address host is a SAN of the
// certificate (single-label wildcards allowed for DNS names).
func certificateCovers(names CertificateNames, address string) bool {
	host, _, _ := net.SplitHostPort(address)
	if ip := net.ParseIP(host); ip != nil {
		for _, s := range names.IPs {
			if other := net.ParseIP(s); other != nil && other.Equal(ip) {
				return true
			}
		}
		return false
	}
	for _, n := range names.DNSNames {
		n = strings.ToLower(n)
		if n == host {
			return true
		}
		if strings.HasPrefix(n, "*.") {
			if _, rest, ok := strings.Cut(host, "."); ok && rest == n[2:] {
				return true
			}
		}
	}
	return false
}

func shortHash(parts ...string) string {
	return digestOf(parts)[:12]
}

// ClusterSecretName is the hub Secret registering a spoke in Argo CD.
func ClusterSecretName(org, key string) string { return "orch-cluster-" + shortHash(org, key) }

// SpokePreview is the read-only Preview of a spoke action.
func (s *Service) SpokePreview(ctx context.Context, org, key, action, address, actor string) (Preview, error) {
	p, err := s.planSpoke(ctx, org, key, action, address)
	if err != nil {
		return Preview{}, err
	}
	s.seal(p, org, actor)
	return p.preview, nil
}

// SpokeApply starts a confirmed spoke action.
func (s *Service) SpokeApply(ctx context.Context, org, key, actor, token string) (string, error) {
	return s.apply(ctx, org, actor, token, func(action, param string) (*plan, error) {
		return s.planSpoke(ctx, org, key, action, param)
	})
}

func (s *Service) planSpoke(ctx context.Context, org, key, action, rawAddress string) (*plan, error) {
	if action != SpokeConnect && action != SpokeDisconnect {
		return nil, ErrInvalid
	}
	conn, err := s.kubernetesConnection(ctx, org, key)
	if err != nil {
		return nil, err
	}
	p := &plan{preview: newPreview(action), kind: "SPOKE_" + action, subject: key}
	hub, err := s.repo.GetArgoHub(ctx, org)
	hasHub := err == nil
	if err != nil && !errors.Is(err, persistence.ErrNotFound) {
		return nil, err
	}
	spoke, hasSpoke := s.findSpoke(ctx, org, key)
	p.digest = map[string]any{"kind": p.kind, "connection": key, "connectionVersion": conn.Version, "catalog": CatalogVersion,
		"hub": []any{hasHub, hub.ConnectionKey, hub.Version, hub.Status}, "spoke": []any{hasSpoke, spoke.Version, spoke.Status}}
	if conn.Status != application.ConnectionReady {
		p.preview.block(ReasonConnectionUnavailable, key)
		return p, nil
	}
	if !hasHub || hub.Status != StatusReady {
		p.preview.block(ReasonHubNotReady, "")
		return p, nil
	}
	if hasSpoke && busyStatus(spoke.Status) {
		p.preview.block(ReasonClusterBusy, key)
	}
	if action == SpokeConnect {
		return p, s.planSpokeConnect(ctx, p, org, key, rawAddress, hub, spoke, hasSpoke)
	}
	return p, s.planSpokeDisconnect(ctx, p, org, key, hub, spoke, hasSpoke)
}

func (s *Service) planSpokeConnect(ctx context.Context, p *plan, org, key, rawAddress string, hub persistence.ArgoHub, spoke persistence.ArgoSpoke, hasSpoke bool) error {
	if hasSpoke && spoke.Status == StatusReady {
		p.preview.block(ReasonSpokeExists, key)
	}
	hubTarget := Target{Organization: org, Connection: hub.ConnectionKey}
	spokeTarget := Target{Organization: org, Connection: key}
	inCluster := hub.ConnectionKey == key
	address := ""
	if !inCluster {
		var ok bool
		if strings.TrimSpace(rawAddress) == "" {
			p.preview.block(ReasonAddressRequired, "")
			return nil
		}
		if address, ok = NormalizeAddress(rawAddress); !ok {
			p.preview.block(ReasonAddressInvalid, "")
			return nil
		}
		p.param = address
	} else if strings.TrimSpace(rawAddress) != "" {
		p.preview.block(ReasonAddressInvalid, "")
		return nil
	}
	p.digest["address"] = address
	ns, found, err := s.cluster.Get(ctx, spokeTarget, "v1", "Namespace", "", "kube-system")
	if err != nil || !found {
		p.preview.Checks = append(p.preview.Checks, Check{Key: "cluster", Status: "FAIL", ReasonCode: ReasonClusterUnavailable})
		p.preview.block(ReasonClusterUnavailable, key)
		return nil
	}
	p.preview.Checks = append(p.preview.Checks, Check{Key: "cluster", Status: "PASS"})
	clusterUID := uidOf(ns)
	p.digest["clusterUID"] = clusterUID
	for _, other := range s.spokesWithUID(ctx, org, clusterUID) {
		if other != key {
			p.preview.block(ReasonSpokeExists, other)
		}
	}
	if inCluster {
		p.steps = []string{"record"}
		p.register = s.registerSpoke(org, key, true, "", clusterUID, spoke, hasSpoke)
		p.execute = func(r *run) error {
			err := r.step("record", func(ctx context.Context) error {
				return s.updateSpoke(ctx, org, key, func(sp *persistence.ArgoSpoke) {
					now := s.now()
					sp.Status, sp.ReasonCode, sp.CheckedAt = StatusReady, "", &now
				})
			})
			if err != nil {
				code := reasonOf(err)
				_ = s.updateSpoke(context.Background(), org, key, func(sp *persistence.ArgoSpoke) { sp.Status, sp.ReasonCode = StatusRejected, code })
			}
			return err
		}
		return nil
	}
	// Address checks (SPK-02). The serving certificate is read without
	// credentials; the hub probe remains authoritative.
	if names, err := s.cluster.ServingCertificate(ctx, spokeTarget); err != nil {
		p.preview.Checks = append(p.preview.Checks, Check{Key: "certificate", Status: "UNKNOWN"})
	} else if !certificateCovers(names, address) {
		p.preview.Checks = append(p.preview.Checks, Check{Key: "certificate", Status: "FAIL", ReasonCode: ReasonAddressNotInCert})
		p.preview.block(ReasonAddressNotInCert, address)
	} else {
		p.preview.Checks = append(p.preview.Checks, Check{Key: "certificate", Status: "PASS"})
	}
	existing, found, err := s.cluster.Get(ctx, spokeTarget, "v1", "ServiceAccount", "kube-system", spokeManager)
	if err != nil {
		p.preview.block(ReasonClusterUnavailable, key)
		return nil
	}
	if found && s.ownerOf(org, existing) != ownerSelf {
		p.preview.block(ReasonForeignOwner, "kube-system/"+spokeManager)
	}
	reg, err := s.loadRegistry(ctx, org)
	if err != nil {
		return err
	}
	s.checkArtifacts(ctx, &p.preview, reg, []Artifact{probeImage})
	p.digest["registry"] = reg.settings.Version
	owner := s.owner(org)
	spokeObjs := spokeAccessObjects(owner)
	p.preview.Objects = append(planned("spoke", "APPLY", spokeObjs), PlannedObject{Cluster: "hub", Action: "APPLY", Kind: "Secret", Namespace: ArgoNamespace, Name: ClusterSecretName(org, key)})
	p.steps = []string{"spoke-access", "probe", "register", "record"}
	p.register = s.registerSpoke(org, key, false, address, clusterUID, spoke, hasSpoke)
	p.execute = func(r *run) error {
		var receipt []persistence.ClusterObject
		var token, ca []byte
		err := r.step("spoke-access", func(ctx context.Context) error {
			objs, err := s.cluster.Apply(ctx, spokeTarget, spokeObjs, false)
			for i := range objs {
				objs[i].Cluster = "spoke"
			}
			receipt = append(receipt, objs...)
			if err != nil {
				return fail(ReasonApplyFailed, err)
			}
			return s.poll(ctx, s.cfg.ProbeTimeout, func(ctx context.Context) (bool, error) {
				secret, found, err := s.cluster.Get(ctx, spokeTarget, "v1", "Secret", "kube-system", spokeManagerToken)
				if err != nil || !found {
					return false, err
				}
				data, _ := secret["data"].(map[string]any)
				t, _ := data["token"].(string)
				c, _ := data["ca.crt"].(string)
				if t == "" || c == "" {
					return false, nil
				}
				token, _ = base64.StdEncoding.DecodeString(t)
				ca, _ = base64.StdEncoding.DecodeString(c)
				return len(token) > 0 && len(ca) > 0, nil
			})
		})
		if err == nil {
			err = r.step("probe", func(ctx context.Context) error {
				return s.probeSpoke(ctx, r.op.ID, owner, hubTarget, reg, address, clusterUID, token, ca)
			})
		}
		if err == nil {
			err = r.step("register", func(ctx context.Context) error {
				secret := clusterSecret(owner, ClusterSecretName(org, key), key, "https://"+address, token, ca)
				objs, err := s.cluster.Apply(ctx, hubTarget, []map[string]any{secret}, false)
				for i := range objs {
					objs[i].Cluster = "hub"
				}
				receipt = append(receipt, objs...)
				if err != nil {
					return fail(ReasonApplyFailed, err)
				}
				return nil
			})
		}
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				return s.updateSpoke(ctx, org, key, func(sp *persistence.ArgoSpoke) {
					now := s.now()
					sp.Status, sp.ReasonCode, sp.CheckedAt, sp.Receipt = StatusReady, "", &now, receipt
				})
			})
		}
		if err != nil {
			code := reasonOf(err)
			// Remove what this attempt created; the receipt stays when
			// cleanup cannot prove deletion.
			cleanupErr := s.deleteReceipt(context.Background(), map[string]Target{"hub": hubTarget, "spoke": spokeTarget}, receipt)
			_ = s.updateSpoke(context.Background(), org, key, func(sp *persistence.ArgoSpoke) {
				now := s.now()
				sp.Status, sp.ReasonCode, sp.CheckedAt = StatusRejected, code, &now
				sp.Receipt = nil
				if cleanupErr != nil {
					sp.Receipt = receipt
				}
			})
		}
		return err
	}
	return nil
}

func (s *Service) spokesWithUID(ctx context.Context, org, uid string) []string {
	spokes, err := s.repo.ListArgoSpokes(ctx, org)
	if err != nil {
		return nil
	}
	var out []string
	for _, sp := range spokes {
		if sp.ClusterUID == uid && uid != "" && sp.Status != StatusRejected {
			out = append(out, sp.ConnectionKey)
		}
	}
	return out
}

func (s *Service) registerSpoke(org, key string, inCluster bool, address, uid string, spoke persistence.ArgoSpoke, hasSpoke bool) func(context.Context, string) error {
	return func(ctx context.Context, _ string) error {
		now := s.now()
		if !hasSpoke {
			return s.repo.SaveArgoSpoke(ctx, 0, persistence.ArgoSpoke{ID: ids.New(), OrganizationKey: org, ConnectionKey: key, InCluster: inCluster,
				Address: address, ClusterUID: uid, Status: StatusConnecting, Version: 1, CreatedAt: now, UpdatedAt: now})
		}
		next := spoke
		next.InCluster, next.Address, next.ClusterUID, next.Status, next.ReasonCode = inCluster, address, uid, StatusConnecting, ""
		next.Version, next.UpdatedAt = spoke.Version+1, now
		return s.repo.SaveArgoSpoke(ctx, spoke.Version, next)
	}
}

func spokeAccessObjects(owner Owner) []map[string]any {
	labels := owner.labels("argocd-spoke")
	sa := map[string]any{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": map[string]any{"name": spokeManager, "namespace": "kube-system"}}
	binding := map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRoleBinding", "metadata": map[string]any{"name": spokeManager},
		"roleRef":  map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": "cluster-admin"},
		"subjects": []any{map[string]any{"kind": "ServiceAccount", "name": spokeManager, "namespace": "kube-system"}}}
	token := map[string]any{"apiVersion": "v1", "kind": "Secret", "type": "kubernetes.io/service-account-token",
		"metadata": map[string]any{"name": spokeManagerToken, "namespace": "kube-system", "annotations": map[string]any{"kubernetes.io/service-account.name": spokeManager}}}
	for _, o := range []map[string]any{sa, binding, token} {
		setLabels(o, labels)
	}
	return []map[string]any{sa, binding, token}
}

func clusterSecret(owner Owner, name, clusterName, server string, token, ca []byte) map[string]any {
	config, _ := json.Marshal(map[string]any{"bearerToken": string(token), "tlsClientConfig": map[string]any{"insecure": false, "caData": base64.StdEncoding.EncodeToString(ca)}})
	enc := func(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) }
	secret := map[string]any{"apiVersion": "v1", "kind": "Secret", "type": "Opaque",
		"metadata": map[string]any{"name": name, "namespace": ArgoNamespace},
		"data":     map[string]any{"name": enc(clusterName), "server": enc(server), "config": enc(string(config))}}
	labels := owner.labels("argocd-cluster")
	labels[clusterSecretType] = "cluster"
	setLabels(secret, labels)
	return secret
}

var (
	probeUID  = regexp.MustCompile(`"uid":\s*"([0-9a-f-]{36})"`)
	probeHTTP = regexp.MustCompile(`probe-http=([0-9]{3})`)
	probeExit = regexp.MustCompile(`probe-exit=([0-9]+)`)
)

// probeSpoke runs a short Job on the hub that calls the spoke API through the
// declared address with the new token and the spoke CA (SPK-04). TLS
// verification proves the SAN; the namespace UID proves the identity.
func (s *Service) probeSpoke(ctx context.Context, opID string, owner Owner, hub Target, reg registryState, address, wantUID string, token, ca []byte) error {
	name := "orch-probe-" + shortHash(opID)
	labels := owner.labels("argocd-probe")
	secret := map[string]any{"apiVersion": "v1", "kind": "Secret", "type": "Opaque",
		"metadata": map[string]any{"name": name, "namespace": ArgoNamespace},
		"data": map[string]any{"ca.crt": base64.StdEncoding.EncodeToString(ca),
			"header": base64.StdEncoding.EncodeToString([]byte("Authorization: Bearer " + string(token)))}}
	setLabels(secret, labels)
	script := `out=$(curl -sS --max-time 20 --cacert /probe/ca.crt -H @/probe/header -w '\nprobe-http=%{http_code}' "https://$ADDR/api/v1/namespaces/kube-system" 2>&1); rc=$?; echo "$out"; echo "probe-exit=$rc"`
	pod := map[string]any{
		"restartPolicy": "Never", "automountServiceAccountToken": false,
		"securityContext": map[string]any{"runAsNonRoot": true, "runAsUser": int64(65532), "runAsGroup": int64(65532), "seccompProfile": map[string]any{"type": "RuntimeDefault"}},
		"containers": []any{map[string]any{
			"name": "probe", "image": probeImage.Internal(reg.public()), "imagePullPolicy": "IfNotPresent",
			"command": []any{"sh", "-c", script}, "env": []any{map[string]any{"name": "ADDR", "value": address}},
			"securityContext": map[string]any{"allowPrivilegeEscalation": false, "capabilities": map[string]any{"drop": []any{"ALL"}}},
			"volumeMounts":    []any{map[string]any{"name": "probe", "mountPath": "/probe", "readOnly": true}},
		}},
		"volumes": []any{map[string]any{"name": "probe", "secret": map[string]any{"secretName": name}}},
	}
	if reg.pull != nil {
		pod["imagePullSecrets"] = []any{map[string]any{"name": PullSecretName}}
	}
	job := map[string]any{"apiVersion": "batch/v1", "kind": "Job", "metadata": map[string]any{"name": name, "namespace": ArgoNamespace},
		"spec": map[string]any{"backoffLimit": 0, "activeDeadlineSeconds": 90, "ttlSecondsAfterFinished": 600,
			"template": map[string]any{"metadata": map[string]any{"labels": labels}, "spec": pod}}}
	setLabels(job, labels)
	objs := []map[string]any{secret}
	if reg.pull != nil {
		// The hub pull secret exists for installed hubs; an adopted hub gets it here.
		ps, err := pullSecret(owner, reg.public(), ArgoNamespace, *reg.pull)
		if err != nil {
			return fail(ReasonProbeFailed, err)
		}
		objs = append([]map[string]any{ps}, objs...)
	}
	objs = append(objs, job)
	applied, err := s.cluster.Apply(ctx, hub, objs, false)
	defer func() {
		for i := len(applied) - 1; i >= 0; i-- {
			if applied[i].Kind == "Secret" && applied[i].Name == PullSecretName {
				continue
			}
			_ = s.cluster.Delete(context.Background(), hub, applied[i])
		}
	}()
	if err != nil {
		return fail(ReasonProbeFailed, err)
	}
	finished := false
	err = s.poll(ctx, s.cfg.ProbeTimeout, func(ctx context.Context) (bool, error) {
		obj, found, err := s.cluster.Get(ctx, hub, "batch/v1", "Job", ArgoNamespace, name)
		if err != nil || !found {
			return false, err
		}
		status, _ := obj["status"].(map[string]any)
		succeeded, _ := status["succeeded"].(float64)
		failedPods, _ := status["failed"].(float64)
		finished = succeeded > 0 || failedPods > 0
		return finished, nil
	})
	if err != nil {
		return fail(ReasonProbeFailed, err)
	}
	logs, err := s.cluster.Logs(ctx, hub, ArgoNamespace, name)
	if err != nil {
		return fail(ReasonProbeFailed, err)
	}
	return classifyProbe(logs, wantUID)
}

func classifyProbe(logs, wantUID string) error {
	exit := -1
	if m := probeExit.FindStringSubmatch(logs); m != nil {
		exit, _ = strconv.Atoi(m[1])
	}
	httpCode := ""
	if m := probeHTTP.FindStringSubmatch(logs); m != nil {
		httpCode = m[1]
	}
	switch {
	case exit == 60 || exit == 51 || (exit == 35 && strings.Contains(logs, "certificate")):
		return fail(ReasonAddressNotInCert, nil)
	case exit == 6 || exit == 7 || exit == 28 || exit == 35:
		return fail(ReasonAddressUnreachable, nil)
	case exit != 0:
		return fail(ReasonProbeFailed, nil)
	case httpCode == "401" || httpCode == "403":
		return fail(ReasonCredentialRejected, nil)
	case httpCode != "200":
		return fail(ReasonProbeFailed, nil)
	}
	m := probeUID.FindStringSubmatch(logs)
	if m == nil {
		return fail(ReasonProbeFailed, nil)
	}
	if m[1] != wantUID {
		return fail(ReasonIdentityMismatch, nil)
	}
	return nil
}

func (s *Service) planSpokeDisconnect(ctx context.Context, p *plan, org, key string, hub persistence.ArgoHub, spoke persistence.ArgoSpoke, hasSpoke bool) error {
	if !hasSpoke {
		p.preview.block(ReasonNotSpoke, key)
		return nil
	}
	hubTarget := Target{Organization: org, Connection: hub.ConnectionKey}
	spokeTarget := Target{Organization: org, Connection: key}
	addons, err := s.repo.ListClusterAddons(ctx, org, key)
	if err != nil {
		return err
	}
	if len(addons) > 0 {
		p.preview.block(ReasonTargetsRemain, "addons:"+strconv.Itoa(len(addons)))
	}
	apps, err := s.cluster.List(ctx, hubTarget, applicationAPI, "Application", ArgoNamespace)
	if err != nil {
		p.preview.block(ReasonClusterUnavailable, hub.ConnectionKey)
		return nil
	}
	targeting := 0
	for _, app := range apps {
		if applicationTargets(app, spoke) {
			targeting++
		}
	}
	if targeting > 0 {
		p.preview.block(ReasonTargetsRemain, "applications:"+strconv.Itoa(targeting))
	}
	p.digest["targeting"] = targeting
	p.digest["receipt"] = spoke.Receipt
	p.preview.Objects = receiptObjects("spoke", "DELETE", spoke.Receipt)
	p.steps = []string{"unregister", "record"}
	p.register = func(ctx context.Context, _ string) error {
		next := spoke
		next.Status, next.ReasonCode, next.Version, next.UpdatedAt = StatusDisconnecting, "", spoke.Version+1, s.now()
		return s.repo.SaveArgoSpoke(ctx, spoke.Version, next)
	}
	p.execute = func(r *run) error {
		err := r.step("unregister", func(ctx context.Context) error {
			return s.deleteReceipt(ctx, map[string]Target{"hub": hubTarget, "spoke": spokeTarget}, spoke.Receipt)
		})
		if err == nil {
			err = r.step("record", func(ctx context.Context) error {
				cur, ok := s.findSpoke(ctx, org, key)
				if !ok {
					return nil
				}
				return s.repo.DeleteArgoSpoke(ctx, org, key, cur.Version)
			})
		}
		if err != nil {
			code := reasonOf(err)
			_ = s.updateSpoke(context.Background(), org, key, func(sp *persistence.ArgoSpoke) { sp.Status, sp.ReasonCode = StatusRejected, code })
		}
		return err
	}
	return nil
}

// applicationTargets reports whether an Argo CD Application deploys to spoke.
func applicationTargets(app map[string]any, spoke persistence.ArgoSpoke) bool {
	spec, _ := app["spec"].(map[string]any)
	dest, _ := spec["destination"].(map[string]any)
	server, _ := dest["server"].(string)
	name, _ := dest["name"].(string)
	if spoke.InCluster {
		return server == inClusterServer || name == "in-cluster" || (server == "" && name == "")
	}
	return name == spoke.ConnectionKey || server == "https://"+spoke.Address
}

func (s *Service) updateSpoke(ctx context.Context, org, key string, change func(*persistence.ArgoSpoke)) error {
	for attempt := 0; attempt < 3; attempt++ {
		cur, ok := s.findSpoke(ctx, org, key)
		if !ok {
			return persistence.ErrNotFound
		}
		next := cur
		change(&next)
		next.Version, next.UpdatedAt = cur.Version+1, s.now()
		err := s.repo.SaveArgoSpoke(ctx, cur.Version, next)
		if !errors.Is(err, persistence.ErrVersionConflict) {
			return err
		}
	}
	return persistence.ErrVersionConflict
}
