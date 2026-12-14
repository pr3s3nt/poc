// Package clustersetup implements UC-19 (ADR-044): the Organization's Argo CD
// hub installed by the platform from the internal registry, spoke clusters
// registered in it, and cluster add-ons delivered through Argo CD.
package clustersetup

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"orchestrator/internal/domain/application"
	"orchestrator/internal/platform/ids"
	"orchestrator/internal/ports/persistence"
)

// Record statuses (UC-19 states).
const (
	StatusInstalling     = "INSTALLING"
	StatusReady          = "READY"
	StatusFailed         = "FAILED"
	StatusOutcomeUnknown = "OUTCOME_UNKNOWN"
	StatusRemoving       = "REMOVING"
	StatusConnecting     = "CONNECTING"
	StatusRejected       = "REJECTED"
	StatusDisconnecting  = "DISCONNECTING"

	OwnershipInstalled = "INSTALLED"
	OwnershipAdopted   = "ADOPTED"

	OpRunning   = "RUNNING"
	OpSucceeded = "SUCCEEDED"
	OpFailed    = "FAILED"

	StepPending   = "PENDING"
	StepRunning   = "RUNNING"
	StepSucceeded = "SUCCEEDED"
	StepFailed    = "FAILED"
	StepSkipped   = "SKIPPED"

	PreviewReady   = "READY"
	PreviewBlocked = "BLOCKED"
)

// Reason codes (contract "Statuses and reason codes").
const (
	ReasonArtifactMissing       = "ARTIFACT_MISSING"
	ReasonRegistryMissing       = "REGISTRY_NOT_CONFIGURED"
	ReasonRegistryUnavailable   = "REGISTRY_UNAVAILABLE"
	ReasonForeignOwner          = "FOREIGN_OWNER"
	ReasonArgoCDExists          = "ARGOCD_EXISTS"
	ReasonArgoCDMissing         = "ARGOCD_MISSING"
	ReasonHubExists             = "HUB_EXISTS"
	ReasonHubNotReady           = "HUB_NOT_READY"
	ReasonNotHub                = "NOT_HUB"
	ReasonUpToDate              = "UP_TO_DATE"
	ReasonSpokeExists           = "SPOKE_EXISTS"
	ReasonNotSpoke              = "NOT_SPOKE"
	ReasonAddressRequired       = "ADDRESS_REQUIRED"
	ReasonAddressInvalid        = "ADDRESS_INVALID"
	ReasonAddressNotInCert      = "ADDRESS_NOT_IN_CERTIFICATE"
	ReasonAddressUnreachable    = "ADDRESS_UNREACHABLE"
	ReasonIdentityMismatch      = "CLUSTER_IDENTITY_MISMATCH"
	ReasonCredentialRejected    = "SPOKE_CREDENTIAL_REJECTED"
	ReasonTargetsRemain         = "TARGETS_REMAIN"
	ReasonClusterBusy           = "CLUSTER_BUSY"
	ReasonConnectionUnavailable = "CONNECTION_UNAVAILABLE"
	ReasonClusterUnavailable    = "CLUSTER_UNAVAILABLE"
	ReasonRolloutNotReady       = "ROLLOUT_NOT_READY"
	ReasonApplyFailed           = "APPLY_FAILED"
	ReasonDeleteFailed          = "DELETE_FAILED"
	ReasonProbeFailed           = "PROBE_FAILED"
	ReasonLeaseExpired          = "LEASE_EXPIRED"
	ReasonStale                 = "STALE"
	ReasonAddonInUse            = "ADDON_IN_USE"
	ReasonAddonUnknown          = "ADDON_UNKNOWN"
	ReasonAddonMissing          = "ADDON_NOT_INSTALLED"
	ReasonAddonExists           = "ADDON_EXISTS"
	ReasonSyncFailed            = "SYNC_FAILED"
)

// PreviewTTL bounds a Preview token.
const PreviewTTL = 15 * time.Minute

// Config holds runtime settings.
type Config struct {
	// Installation is stamped on every object as orchestrator.io/managed-by.
	Installation string
	// Instance identifies this process as the owner of running operations.
	Instance       string
	Now            func() time.Time
	LeaseTTL       time.Duration
	RolloutTimeout time.Duration
	ProbeTimeout   time.Duration
	SyncTimeout    time.Duration
	PollInterval   time.Duration
}

func (c Config) withDefaults() Config {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Instance == "" {
		c.Instance = ids.New()
	}
	if c.LeaseTTL <= 0 {
		c.LeaseTTL = 2 * time.Minute
	}
	if c.RolloutTimeout <= 0 {
		c.RolloutTimeout = 10 * time.Minute
	}
	if c.ProbeTimeout <= 0 {
		c.ProbeTimeout = 2 * time.Minute
	}
	if c.SyncTimeout <= 0 {
		c.SyncTimeout = 10 * time.Minute
	}
	if c.PollInterval <= 0 {
		c.PollInterval = 2 * time.Second
	}
	return c
}

// Service implements UC-19.
type Service struct {
	repo     persistence.ClusterSetupRepository
	conns    Connections
	creds    Credentials
	cluster  Cluster
	registry RegistryReader
	cfg      Config

	mu     sync.Mutex
	base   context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New returns the service. Start must run before Apply executes operations.
func New(repo persistence.ClusterSetupRepository, conns Connections, creds Credentials, cluster Cluster, registry RegistryReader, cfg Config) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{repo: repo, conns: conns, creds: creds, cluster: cluster, registry: registry, cfg: cfg.withDefaults(), base: ctx, cancel: cancel}
}

// Start runs the lease sweep and returns the closer that stops background work.
func (s *Service) Start(ctx context.Context) func() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		s.Sweep(s.base)
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.base.Done():
				return
			case <-ticker.C:
				s.Sweep(s.base)
			}
		}
	}()
	return func() { s.cancel(); s.wg.Wait() }
}

// Wait blocks until background operations finish (tests).
func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) now() time.Time { return s.cfg.Now().UTC() }

func (s *Service) owner(org string) Owner {
	return Owner{Installation: s.cfg.Installation, Organization: org}
}

// Check is one Preview verification.
type Check struct {
	Key        string `json:"key"`
	Status     string `json:"status"` // PASS, FAIL, UNKNOWN
	ReasonCode string `json:"reasonCode,omitempty"`
}

// Blocker stops a Preview with a safe subject.
type Blocker struct {
	Code    string `json:"code"`
	Subject string `json:"subject,omitempty"`
}

// PlannedObject is one object a change will create, update or delete.
type PlannedObject struct {
	Cluster   string `json:"cluster"` // hub or spoke
	Action    string `json:"action"`  // APPLY, DELETE, LABEL, UNLABEL
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

// Detected describes an existing Argo CD or add-on.
type Detected struct {
	Owner   string `json:"owner"` // NONE, SELF, FOREIGN, UNMANAGED
	Version string `json:"version,omitempty"`
}

// Preview is the read-only result of every UC-19 Preview.
type Preview struct {
	Status           string          `json:"status"`
	Action           string          `json:"action"`
	Token            string          `json:"token,omitempty"`
	ExpiresAt        *time.Time      `json:"expiresAt,omitempty"`
	Detected         *Detected       `json:"detected,omitempty"`
	Checks           []Check         `json:"checks"`
	Objects          []PlannedObject `json:"objects"`
	MissingArtifacts []string        `json:"missingArtifacts"`
	Blockers         []Blocker       `json:"blockers"`
}

func newPreview(action string) Preview {
	return Preview{Action: action, Checks: []Check{}, Objects: []PlannedObject{}, MissingArtifacts: []string{}, Blockers: []Blocker{}}
}

func (p *Preview) block(code, subject string) {
	for _, b := range p.Blockers {
		if b.Code == code && b.Subject == subject {
			return
		}
	}
	p.Blockers = append(p.Blockers, Blocker{Code: code, Subject: subject})
}

// plan is a Preview plus the private material an Apply needs.
type plan struct {
	preview Preview
	param   string
	digest  map[string]any
	// connection is the Connection the operation locks; subject defaults to it.
	connection string
	kind       string
	subject    string
	steps      []string
	execute    func(r *run) error
	register   func(ctx context.Context, opID string) error
}

func digestOf(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (s *Service) seal(p *plan, org, actor string) {
	if len(p.preview.Blockers) > 0 {
		p.preview.Status = PreviewBlocked
		return
	}
	p.preview.Status = PreviewReady
	expires := time.Unix(s.now().Add(PreviewTTL).Unix(), 0).UTC()
	nonce := strings.ReplaceAll(ids.New(), "-", "")[:16]
	param := base64.RawURLEncoding.EncodeToString([]byte(p.param))
	p.preview.Token = "cs1." + p.preview.Action + "." + param + "." + strconv.FormatInt(expires.Unix(), 10) + "." + nonce + "." + tokenHash(p.digest, org, actor, expires.Unix(), nonce)
	p.preview.ExpiresAt = &expires
}

func tokenHash(digest map[string]any, org, actor string, expires int64, nonce string) string {
	return digestOf(map[string]any{"v": "orchestrator-cluster-setup-v1", "org": org, "actor": actor, "expires": expires, "nonce": nonce, "state": digest})
}

// previewToken is a parsed Preview token. Action and parameter only select
// what to re-plan; the hash binds them to the observed state.
type previewToken struct {
	action  string
	param   string
	expires int64
	nonce   string
	hash    string
}

var tokenAction = regexp.MustCompile(`^[A-Z]{3,12}$`)

func parseToken(token string) (previewToken, error) {
	parts := strings.Split(token, ".")
	if len(token) > 2048 || len(parts) != 6 || parts[0] != "cs1" || !tokenAction.MatchString(parts[1]) || len(parts[4]) != 16 || len(parts[5]) != 64 {
		return previewToken{}, ErrStalePreview
	}
	param, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return previewToken{}, ErrStalePreview
	}
	unix, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || unix <= 0 {
		return previewToken{}, ErrStalePreview
	}
	for _, part := range parts[4:] {
		if _, err := hex.DecodeString(part); err != nil {
			return previewToken{}, ErrStalePreview
		}
	}
	return previewToken{action: parts[1], param: string(param), expires: unix, nonce: parts[4], hash: parts[5]}, nil
}

// kubernetesConnection returns a READY Kubernetes Connection of org.
func (s *Service) kubernetesConnection(ctx context.Context, org, key string) (application.Connection, error) {
	conn, err := s.conns.GetConnection(ctx, org, key)
	if errors.Is(err, persistence.ErrNotFound) {
		return conn, ErrNotFound
	}
	if err != nil {
		return conn, err
	}
	if conn.OrganizationKey != org || conn.Kind != application.ConnectionKubernetes {
		return conn, ErrNotFound
	}
	return conn, nil
}

// registryState is the registry configuration with its robot credential.
type registryState struct {
	settings persistence.RegistrySettings
	ok       bool
	pull     *PullCredential
}

func (r registryState) public() Registry {
	return Registry{Host: r.settings.Host, Project: r.settings.Project}
}

func (r registryState) access() RegistryAccess {
	a := RegistryAccess{Host: r.settings.Host, Project: r.settings.Project, CAPEM: r.settings.CAPEM}
	if r.pull != nil {
		a.Username, a.Password = r.pull.Username, r.pull.Password
	}
	return a
}

func (s *Service) loadRegistry(ctx context.Context, org string) (registryState, error) {
	v, err := s.repo.GetRegistrySettings(ctx, org)
	if errors.Is(err, persistence.ErrNotFound) {
		return registryState{}, nil
	}
	if err != nil {
		return registryState{}, err
	}
	out := registryState{settings: v, ok: true}
	if v.RobotCredentialRef != "" {
		if s.creds == nil {
			return registryState{}, ErrUnavailable
		}
		password, err := s.creds.Get(ctx, org, RegistryCredentialScope, v.RobotCredentialRef)
		if err != nil || len(password) == 0 {
			return registryState{}, ErrUnavailable
		}
		out.pull = &PullCredential{Username: v.RobotUsername, Password: string(password)}
	}
	return out, nil
}

// checkArtifacts adds a blocker per artifact missing from the registry.
func (s *Service) checkArtifacts(ctx context.Context, p *Preview, reg registryState, artifacts []Artifact) {
	if !reg.ok {
		p.block(ReasonRegistryMissing, "")
		p.Checks = append(p.Checks, Check{Key: "registry", Status: "FAIL", ReasonCode: ReasonRegistryMissing})
		return
	}
	failed := false
	for _, a := range artifacts {
		found, err := s.registry.Has(ctx, reg.access(), a)
		if err != nil {
			p.block(ReasonRegistryUnavailable, reg.settings.Host)
			p.Checks = append(p.Checks, Check{Key: "registry", Status: "FAIL", ReasonCode: ReasonRegistryUnavailable})
			return
		}
		if !found {
			failed = true
			p.MissingArtifacts = append(p.MissingArtifacts, a.InternalTag(reg.public()))
			p.block(ReasonArtifactMissing, a.InternalTag(reg.public()))
		}
	}
	if failed {
		p.Checks = append(p.Checks, Check{Key: "registry", Status: "FAIL", ReasonCode: ReasonArtifactMissing})
	} else {
		p.Checks = append(p.Checks, Check{Key: "registry", Status: "PASS"})
	}
}

// apply admits a confirmed Preview: it re-plans, compares the token and
// starts one fenced operation.
func (s *Service) apply(ctx context.Context, org, actor, token string, replan func(action, param string) (*plan, error)) (string, error) {
	tok, err := parseToken(token)
	if err != nil {
		return "", err
	}
	requestDigest := digestOf([]string{"cluster-setup-request", org, token})
	if prior, err := s.repo.GetClusterOperationByDigest(ctx, org, requestDigest); err == nil {
		return prior.ID, nil
	}
	if !s.now().Before(time.Unix(tok.expires, 0)) {
		return "", ErrStalePreview
	}
	p, err := replan(tok.action, tok.param)
	if errors.Is(err, ErrInvalid) {
		return "", ErrStalePreview
	}
	if err != nil {
		return "", err
	}
	if len(p.preview.Blockers) > 0 {
		for _, b := range p.preview.Blockers {
			if b.Code == ReasonClusterBusy {
				return "", ErrBusy
			}
		}
		return "", ErrStalePreview
	}
	if p.preview.Action != tok.action || p.param != tok.param || tokenHash(p.digest, org, actor, tok.expires, tok.nonce) != tok.hash {
		return "", ErrStalePreview
	}
	now := s.now()
	connection := p.connection
	if connection == "" {
		connection = p.subject
	}
	op := persistence.ClusterOperation{
		ID: ids.New(), OrganizationKey: org, ConnectionKey: connection, Kind: p.kind, Subject: p.subject,
		RequestDigest: requestDigest, Actor: actor, Status: OpRunning, Owner: s.cfg.Instance, Fence: 1,
		LeaseUntil: now.Add(s.cfg.LeaseTTL), Checkpoint: map[string]string{}, CreatedAt: now, UpdatedAt: now,
	}
	for _, key := range p.steps {
		op.Steps = append(op.Steps, persistence.ClusterOperationStep{Key: key, Status: StepPending})
	}
	if err := s.repo.CreateClusterOperation(ctx, op); err != nil {
		if errors.Is(err, persistence.ErrClusterBusy) {
			return "", ErrBusy
		}
		if errors.Is(err, persistence.ErrDuplicate) {
			if prior, err := s.repo.GetClusterOperationByDigest(ctx, org, requestDigest); err == nil {
				return prior.ID, nil
			}
		}
		return "", err
	}
	r := &run{s: s, op: op}
	if p.register != nil {
		if err := p.register(ctx, op.ID); err != nil {
			r.finish(context.Background(), ReasonStale)
			if errors.Is(err, persistence.ErrVersionConflict) {
				return "", ErrStalePreview
			}
			return "", err
		}
	}
	s.mu.Lock()
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		r.execute(p.execute)
	}()
	return op.ID, nil
}

// OperationView is the public progress of one cluster operation.
type OperationView struct {
	ID         string                             `json:"id"`
	Kind       string                             `json:"kind"`
	AccountKey string                             `json:"accountKey"`
	Status     string                             `json:"status"`
	Steps      []persistence.ClusterOperationStep `json:"steps"`
	ReasonCode string                             `json:"reasonCode,omitempty"`
	CreatedAt  time.Time                          `json:"createdAt"`
	FinishedAt *time.Time                         `json:"finishedAt,omitempty"`
}

// Operation returns one operation of org.
func (s *Service) Operation(ctx context.Context, org, id string) (OperationView, error) {
	if !ids.ValidUUID(id) {
		return OperationView{}, ErrNotFound
	}
	op, err := s.repo.GetClusterOperation(ctx, org, id)
	if errors.Is(err, persistence.ErrNotFound) {
		return OperationView{}, ErrNotFound
	}
	if err != nil {
		return OperationView{}, err
	}
	steps := op.Steps
	if steps == nil {
		steps = []persistence.ClusterOperationStep{}
	}
	return OperationView{ID: op.ID, Kind: op.Kind, AccountKey: op.ConnectionKey, Status: op.Status, Steps: steps, ReasonCode: op.ReasonCode, CreatedAt: op.CreatedAt, FinishedAt: op.FinishedAt}, nil
}

// Sweep marks operations whose owner stopped renewing OUTCOME_UNKNOWN and
// holds their subject in OUTCOME_UNKNOWN until a new Preview observes it.
func (s *Service) Sweep(ctx context.Context) {
	expired, err := s.repo.ExpireClusterOperations(ctx, s.now())
	if err != nil {
		return
	}
	for _, op := range expired {
		switch {
		case strings.HasPrefix(op.Kind, "HUB_"):
			if hub, err := s.repo.GetArgoHub(ctx, op.OrganizationKey); err == nil && hub.ConnectionKey == op.ConnectionKey && (hub.Status == StatusInstalling || hub.Status == StatusRemoving) {
				hub.Status, hub.ReasonCode, hub.UpdatedAt = StatusOutcomeUnknown, ReasonLeaseExpired, s.now()
				hub.Version++
				_ = s.repo.SaveArgoHub(ctx, hub.Version-1, hub)
			}
		case strings.HasPrefix(op.Kind, "SPOKE_"):
			if spoke, ok := s.findSpoke(ctx, op.OrganizationKey, op.ConnectionKey); ok && (spoke.Status == StatusConnecting || spoke.Status == StatusDisconnecting) {
				spoke.Status, spoke.ReasonCode, spoke.UpdatedAt = StatusOutcomeUnknown, ReasonLeaseExpired, s.now()
				spoke.Version++
				_ = s.repo.SaveArgoSpoke(ctx, spoke.Version-1, spoke)
			}
		case strings.HasPrefix(op.Kind, "ADDON_"):
			s.expireAddon(ctx, op)
		}
	}
}

func (s *Service) findSpoke(ctx context.Context, org, key string) (persistence.ArgoSpoke, bool) {
	spokes, err := s.repo.ListArgoSpokes(ctx, org)
	if err != nil {
		return persistence.ArgoSpoke{}, false
	}
	for _, sp := range spokes {
		if sp.ConnectionKey == key {
			return sp, true
		}
	}
	return persistence.ArgoSpoke{}, false
}

// HubView is the public hub summary.
type HubView struct {
	AccountKey       string `json:"accountKey"`
	Status           string `json:"status"`
	Ownership        string `json:"ownership"`
	Version          string `json:"version"`
	CatalogVersion   string `json:"catalogVersion"`
	UpgradeAvailable bool   `json:"upgradeAvailable"`
	ReasonCode       string `json:"reasonCode,omitempty"`
}

// SpokeView is the public spoke summary.
type SpokeView struct {
	AccountKey string     `json:"accountKey"`
	Status     string     `json:"status"`
	Address    string     `json:"address,omitempty"`
	InCluster  bool       `json:"inCluster"`
	CheckedAt  *time.Time `json:"checkedAt,omitempty"`
	ReasonCode string     `json:"reasonCode,omitempty"`
}

// Summary is GET /api/v1/argocd.
type Summary struct {
	CatalogVersion string      `json:"catalogVersion"`
	ArgoCDVersion  string      `json:"argocdVersion"`
	Hub            *HubView    `json:"hub"`
	Spokes         []SpokeView `json:"spokes"`
}

// Summary returns the Organization's hub and spokes.
func (s *Service) Summary(ctx context.Context, org string) (Summary, error) {
	out := Summary{CatalogVersion: CatalogVersion, ArgoCDVersion: ArgoCDVersion, Spokes: []SpokeView{}}
	hub, err := s.repo.GetArgoHub(ctx, org)
	if err == nil {
		out.Hub = &HubView{AccountKey: hub.ConnectionKey, Status: hub.Status, Ownership: hub.Ownership, Version: hub.InstalledVersion,
			CatalogVersion: hub.CatalogVersion, ReasonCode: hub.ReasonCode,
			UpgradeAvailable: hub.Status == StatusReady && (hub.InstalledVersion != ArgoCDVersion || hub.CatalogVersion != CatalogVersion)}
	} else if !errors.Is(err, persistence.ErrNotFound) {
		return out, err
	}
	spokes, err := s.repo.ListArgoSpokes(ctx, org)
	if err != nil {
		return out, err
	}
	for _, sp := range spokes {
		out.Spokes = append(out.Spokes, SpokeView{AccountKey: sp.ConnectionKey, Status: sp.Status, Address: sp.Address, InCluster: sp.InCluster, CheckedAt: sp.CheckedAt, ReasonCode: sp.ReasonCode})
	}
	sort.Slice(out.Spokes, func(i, j int) bool { return out.Spokes[i].AccountKey < out.Spokes[j].AccountKey })
	return out, nil
}

// ReadyHub returns the Organization's READY hub (used by the argocd provider).
func (s *Service) ReadyHub(ctx context.Context, org string) (persistence.ArgoHub, bool) {
	hub, err := s.repo.GetArgoHub(ctx, org)
	return hub, err == nil && hub.Status == StatusReady
}

// ReadySpoke returns a READY spoke of org by Connection key.
func (s *Service) ReadySpoke(ctx context.Context, org, key string) (persistence.ArgoSpoke, bool) {
	sp, ok := s.findSpoke(ctx, org, key)
	return sp, ok && sp.Status == StatusReady
}
