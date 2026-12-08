package clustersetup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence"
)

// memRepo is an in-memory ClusterSetupRepository with the same CAS rules.
type memRepo struct {
	mu       sync.Mutex
	registry map[string]persistence.RegistrySettings
	hubs     map[string]persistence.ArgoHub
	spokes   map[string]persistence.ArgoSpoke // org|key
	addons   map[string]persistence.ClusterAddon
	ops      map[string]persistence.ClusterOperation
}

func newMemRepo() *memRepo {
	return &memRepo{registry: map[string]persistence.RegistrySettings{}, hubs: map[string]persistence.ArgoHub{}, spokes: map[string]persistence.ArgoSpoke{},
		addons: map[string]persistence.ClusterAddon{}, ops: map[string]persistence.ClusterOperation{}}
}

func (m *memRepo) GetRegistrySettings(_ context.Context, org string) (persistence.RegistrySettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.registry[org]
	if !ok {
		return v, persistence.ErrNotFound
	}
	return v, nil
}

func (m *memRepo) SaveRegistrySettings(_ context.Context, expected int64, v persistence.RegistrySettings) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.registry[v.OrganizationKey]
	if v.Version != expected+1 || (expected == 0 && ok) || (expected > 0 && (!ok || cur.Version != expected)) {
		return persistence.ErrVersionConflict
	}
	m.registry[v.OrganizationKey] = v
	return nil
}

func (m *memRepo) GetArgoHub(_ context.Context, org string) (persistence.ArgoHub, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.hubs[org]
	if !ok {
		return v, persistence.ErrNotFound
	}
	v.Receipt = append([]persistence.ClusterObject(nil), v.Receipt...)
	return v, nil
}

func (m *memRepo) SaveArgoHub(_ context.Context, expected int64, v persistence.ArgoHub) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.hubs[v.OrganizationKey]
	if v.Version != expected+1 || (expected == 0 && ok) || (expected > 0 && (!ok || cur.Version != expected || cur.ConnectionKey != v.ConnectionKey)) {
		return persistence.ErrVersionConflict
	}
	m.hubs[v.OrganizationKey] = v
	return nil
}

func (m *memRepo) DeleteArgoHub(_ context.Context, org string, expected int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.hubs[org]
	if !ok || cur.Version != expected {
		return persistence.ErrVersionConflict
	}
	delete(m.hubs, org)
	return nil
}

func (m *memRepo) ListArgoSpokes(_ context.Context, org string) ([]persistence.ArgoSpoke, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []persistence.ArgoSpoke
	for _, v := range m.spokes {
		if v.OrganizationKey == org {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *memRepo) SaveArgoSpoke(_ context.Context, expected int64, v persistence.ArgoSpoke) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := v.OrganizationKey + "|" + v.ConnectionKey
	cur, ok := m.spokes[k]
	if v.Version != expected+1 || (expected == 0 && ok) || (expected > 0 && (!ok || cur.Version != expected)) || v.InCluster != (v.Address == "") {
		return persistence.ErrVersionConflict
	}
	m.spokes[k] = v
	return nil
}

func (m *memRepo) DeleteArgoSpoke(_ context.Context, org, key string, expected int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.spokes[org+"|"+key]
	if !ok || cur.Version != expected {
		return persistence.ErrVersionConflict
	}
	delete(m.spokes, org+"|"+key)
	return nil
}

func (m *memRepo) ListClusterAddons(_ context.Context, org, key string) ([]persistence.ClusterAddon, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []persistence.ClusterAddon
	for _, v := range m.addons {
		if v.OrganizationKey == org && (key == "" || v.ConnectionKey == key) {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *memRepo) SaveClusterAddon(_ context.Context, expected int64, v persistence.ClusterAddon) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := v.OrganizationKey + "|" + v.ConnectionKey + "|" + v.AddonKey
	cur, ok := m.addons[k]
	if v.Version != expected+1 || (expected == 0 && ok) || (expected > 0 && (!ok || cur.Version != expected)) {
		return persistence.ErrVersionConflict
	}
	m.addons[k] = v
	return nil
}

func (m *memRepo) DeleteClusterAddon(_ context.Context, org, key, addon string, expected int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := org + "|" + key + "|" + addon
	cur, ok := m.addons[k]
	if !ok || cur.Version != expected {
		return persistence.ErrVersionConflict
	}
	delete(m.addons, k)
	return nil
}

func (m *memRepo) CreateClusterOperation(_ context.Context, op persistence.ClusterOperation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.ops {
		if o.OrganizationKey == op.OrganizationKey && o.RequestDigest == op.RequestDigest {
			return persistence.ErrDuplicate
		}
		if o.OrganizationKey == op.OrganizationKey && o.ConnectionKey == op.ConnectionKey && o.Status == OpRunning && op.Status == OpRunning {
			return persistence.ErrClusterBusy
		}
	}
	m.ops[op.ID] = cloneOp(op)
	return nil
}

func cloneOp(op persistence.ClusterOperation) persistence.ClusterOperation {
	op.Steps = append([]persistence.ClusterOperationStep(nil), op.Steps...)
	cp := map[string]string{}
	for k, v := range op.Checkpoint {
		cp[k] = v
	}
	op.Checkpoint = cp
	return op
}

func (m *memRepo) GetClusterOperation(_ context.Context, org, id string) (persistence.ClusterOperation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	op, ok := m.ops[id]
	if !ok || op.OrganizationKey != org {
		return op, persistence.ErrNotFound
	}
	return cloneOp(op), nil
}

func (m *memRepo) GetClusterOperationByDigest(_ context.Context, org, digest string) (persistence.ClusterOperation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, op := range m.ops {
		if op.OrganizationKey == org && op.RequestDigest == digest {
			return cloneOp(op), nil
		}
	}
	return persistence.ClusterOperation{}, persistence.ErrNotFound
}

func (m *memRepo) UpdateClusterOperation(_ context.Context, op persistence.ClusterOperation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.ops[op.ID]
	if !ok || cur.Owner != op.Owner || cur.Fence != op.Fence || cur.Status != OpRunning {
		return persistence.ErrOperationLost
	}
	m.ops[op.ID] = cloneOp(op)
	return nil
}

func (m *memRepo) ExpireClusterOperations(_ context.Context, now time.Time) ([]persistence.ClusterOperation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []persistence.ClusterOperation
	for id, op := range m.ops {
		if op.Status == OpRunning && op.LeaseUntil.Before(now) {
			op.Status, op.ReasonCode = StatusOutcomeUnknown, ReasonLeaseExpired
			m.ops[id] = op
			out = append(out, cloneOp(op))
		}
	}
	return out, nil
}

// fakeConns serves Kubernetes Connections of one Organization.
type fakeConns map[string]application.Connection

func (f fakeConns) GetConnection(_ context.Context, org, key string) (application.Connection, error) {
	c, ok := f[org+"|"+key]
	if !ok {
		return c, persistence.ErrNotFound
	}
	return c, nil
}

func kubeConn(org, key string) application.Connection {
	return application.Connection{ID: ids.New(), Key: key, Name: key, OrganizationKey: org, Kind: application.ConnectionKubernetes,
		AuthenticationType: application.AuthKubeconfig, Status: application.ConnectionReady, Version: 3}
}

type fakeCreds struct {
	mu   sync.Mutex
	data map[string][]byte
}

func (f *fakeCreds) Put(_ context.Context, org, scope string, value []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.data == nil {
		f.data = map[string][]byte{}
	}
	ref := ids.New()
	f.data[org+"|"+scope+"|"+ref] = append([]byte(nil), value...)
	return ref, nil
}

func (f *fakeCreds) Get(_ context.Context, org, scope, ref string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.data[org+"|"+scope+"|"+ref]
	if !ok {
		return nil, errors.New("missing")
	}
	return v, nil
}

func (f *fakeCreds) Delete(_ context.Context, org, scope, ref string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.data, org+"|"+scope+"|"+ref)
	return nil
}

type fakeRegistry struct{ missing map[string]bool }

func (f *fakeRegistry) Has(_ context.Context, access RegistryAccess, a Artifact) (bool, error) {
	if access.Host == "" {
		return false, errors.New("no host")
	}
	return !f.missing[a.Upstream], nil
}

// fakeCluster keeps objects per Connection with server-assigned UIDs.
type fakeCluster struct {
	mu       sync.Mutex
	objects  map[string]map[string]any // conn|kind|ns|name
	applies  map[string][][]map[string]any
	certs    map[string]CertificateNames
	probe    func(job map[string]any) string
	applyErr map[string]error
	deleted  []string
	// argo, when set, plays Argo CD: it returns an applied Application's status.
	argo func(app map[string]any) map[string]any
}

func newFakeCluster() *fakeCluster {
	return &fakeCluster{objects: map[string]map[string]any{}, applies: map[string][][]map[string]any{}, certs: map[string]CertificateNames{}, applyErr: map[string]error{}}
}

func objKey(conn, kind, ns, name string) string { return conn + "|" + kind + "|" + ns + "|" + name }

func (f *fakeCluster) put(conn string, obj map[string]any) map[string]any {
	k := keyOf(obj)
	md := obj["metadata"].(map[string]any)
	key := objKey(conn, k.Kind, k.Namespace, k.Name)
	if prior, ok := f.objects[key]; ok {
		pmd := prior["metadata"].(map[string]any)
		md["uid"] = pmd["uid"]
	} else {
		md["uid"] = ids.New()
	}
	if k.Kind == "Secret" && obj["type"] == "kubernetes.io/service-account-token" {
		obj["data"] = map[string]any{"token": "c2VjcmV0LXRva2Vu", "ca.crt": "Y2EtZGF0YQ=="}
	}
	if k.Kind == "Job" {
		obj["status"] = map[string]any{"succeeded": float64(1)}
	}
	if k.Kind == "Application" && f.argo != nil {
		obj["status"] = f.argo(obj)
	}
	f.objects[key] = obj
	return obj
}

func (f *fakeCluster) Apply(_ context.Context, t Target, objects []map[string]any, _ bool) ([]persistence.ClusterObject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.applyErr[t.Connection]; err != nil {
		return nil, err
	}
	f.applies[t.Connection] = append(f.applies[t.Connection], objects)
	var out []persistence.ClusterObject
	for _, o := range objects {
		stored := f.put(t.Connection, deepCopy(o))
		k := keyOf(stored)
		out = append(out, persistence.ClusterObject{APIVersion: k.APIVersion, Kind: k.Kind, Namespace: k.Namespace, Name: k.Name, UID: uidOf(stored)})
	}
	return out, nil
}

func (f *fakeCluster) Get(_ context.Context, t Target, _, kind, ns, name string) (map[string]any, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objects[objKey(t.Connection, kind, ns, name)]
	if !ok {
		return nil, false, nil
	}
	return deepCopy(o), true, nil
}

func (f *fakeCluster) List(_ context.Context, t Target, _, kind, ns string) ([]map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	prefix := t.Connection + "|" + kind + "|" + ns + "|"
	if ns == AllNamespaces {
		prefix = t.Connection + "|" + kind + "|"
	}
	for k, o := range f.objects {
		if strings.HasPrefix(k, prefix) {
			out = append(out, deepCopy(o))
		}
	}
	return out, nil
}

func (f *fakeCluster) Delete(_ context.Context, t Target, o persistence.ClusterObject) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := objKey(t.Connection, o.Kind, o.Namespace, o.Name)
	if cur, ok := f.objects[key]; ok {
		if uidOf(cur) != o.UID {
			return fmt.Errorf("uid mismatch")
		}
		delete(f.objects, key)
	}
	f.deleted = append(f.deleted, t.Connection+"|"+o.Kind+"|"+o.Name)
	return nil
}

func (f *fakeCluster) WaitRollout(context.Context, Target, ObjectKey, time.Duration) error {
	return nil
}

func (f *fakeCluster) Logs(_ context.Context, t Target, ns, job string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.objects[objKey(t.Connection, "Job", ns, job)]
	if f.probe == nil || o == nil {
		return "", errors.New("no logs")
	}
	return f.probe(o), nil
}

func (f *fakeCluster) ServingCertificate(_ context.Context, t Target) (CertificateNames, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.certs[t.Connection]
	if !ok {
		return c, errors.New("unreachable")
	}
	return c, nil
}

func (f *fakeCluster) has(conn, kind, ns, name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.objects[objKey(conn, kind, ns, name)]
	return ok
}
