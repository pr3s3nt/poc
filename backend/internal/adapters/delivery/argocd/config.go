// Package argocd implements the ADR-045 Argo CD GitOps delivery provider: the
// Console publishes each Environment's units into the application's deploy
// repository and one Environment entry into the platform team's index
// repository; the platform team's ApplicationSet turns each entry into one
// Application, and the provider only reads that Application (read-only
// account) and the target cluster.
package argocd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	domain "orchestrator/internal/domain/delivery"
	port "orchestrator/internal/ports/delivery"
)

// Kind is the provider kind registered for Argo CD bindings.
const Kind = "argocd"

// clusterPrefix keys the Argo CD cluster name of one target account.
const clusterPrefix = "cluster."

// DefaultIndexRepository is the index repository name when none is set.
const DefaultIndexRepository = "orch-argocd-index"

// IndexBranch is the branch of the index repository the ApplicationSet reads.
const IndexBranch = "main"

var (
	ErrConfig     = errors.New("argocd: invalid binding configuration")
	ErrOwnership  = errors.New("argocd: Application or object ownership mismatch")
	ErrController = errors.New("argocd: Argo CD state could not be read")
	// ErrClusterUnmapped: the target account has no Argo CD cluster name.
	ErrClusterUnmapped = errors.New("argocd: the target account has no Argo CD cluster name")
	// ErrGitCA: a private Git CA is configured by the platform team in Argo CD,
	// not through the Console.
	ErrGitCA = errors.New("argocd: a private Git CA bundle is not supported")
)

var (
	label       = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	gitRef      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	accountKey  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	clusterName = regexp.MustCompile(`^[^\s\x00-\x1f\x7f]{1,253}$`)
	// repositorySegment is one repository name accepted by Git hosts.
	repositorySegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	allowedFixed      = map[string]bool{"gitConnectionKey": true, "repositoryURL": true, "branch": true, "root": true,
		"repositoryOwner": true, "repositoryAPI": true, "repositoryHost": true, "repositoryPrefix": true,
		"applicationID": true, "environmentKey": true, "applicationRepoName": true, "caBundle": true, "argocdNamespace": true, "argocdIndexRepository": true}
)

// Config is nonsecret publication topology and the Argo CD view.
type Config struct {
	RepositoryURL, Branch, Root   string
	ApplicationID, EnvironmentKey string
	Namespace                     string
	// IndexURL is the clone URL of the index repository (ADR-045 §2); empty
	// until the Git Connection resolved the repository owner.
	IndexURL string
	// Clusters maps a target infrastructure account key to its Argo CD
	// cluster name.
	Clusters map[string]string
	Policy   domain.RepositoryPolicy
}

func ParseConfig(raw map[string]string) (Config, error) {
	c := Config{RepositoryURL: raw["repositoryURL"], Branch: raw["branch"], Root: raw["root"], ApplicationID: raw["applicationID"], EnvironmentKey: raw["environmentKey"], Namespace: raw["argocdNamespace"], Clusters: map[string]string{}}
	for k, v := range raw {
		if name, ok := strings.CutPrefix(k, clusterPrefix); ok {
			if !accountKey.MatchString(name) || !clusterName.MatchString(v) {
				return Config{}, ErrConfig
			}
			c.Clusters[name] = v
			continue
		}
		if !allowedFixed[k] {
			return Config{}, ErrConfig
		}
	}
	if strings.TrimSpace(raw["caBundle"]) != "" {
		return Config{}, ErrGitCA
	}
	if c.Namespace == "" {
		c.Namespace = "argocd"
	}
	if !label.MatchString(c.Namespace) {
		return Config{}, ErrConfig
	}
	index := raw["argocdIndexRepository"]
	if index == "" {
		index = DefaultIndexRepository
	}
	if !repositorySegment.MatchString(index) || strings.HasSuffix(index, ".git") {
		return Config{}, ErrConfig
	}
	if owner, host := raw["repositoryOwner"], strings.TrimRight(raw["repositoryHost"], "/"); owner != "" && host != "" {
		c.IndexURL = host + "/" + owner + "/" + index + ".git"
		if u, err := url.Parse(c.IndexURL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return Config{}, ErrConfig
		}
	}
	if (c.ApplicationID == "") != (c.EnvironmentKey == "") || (c.ApplicationID != "" && (!label.MatchString(c.ApplicationID) || (c.EnvironmentKey != "staging" && c.EnvironmentKey != "production"))) {
		return Config{}, ErrConfig
	}
	if raw["repositoryOwner"] != "" && c.RepositoryURL == "" {
		c.Policy = domain.RepositoryPolicy{Enabled: true, Host: "github", APIBase: raw["repositoryAPI"], CloneBase: raw["repositoryHost"], Owner: raw["repositoryOwner"], Prefix: raw["repositoryPrefix"], Root: c.Root}
		if c.Policy.Validate() != nil {
			return Config{}, ErrConfig
		}
		return c, nil
	}
	if c.RepositoryURL == "" && c.ApplicationID == "" {
		// Saved before the Git Connection resolved the owner: nothing to publish yet.
		return c, nil
	}
	u, err := url.Parse(c.RepositoryURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Config{}, ErrConfig
	}
	if !gitRef.MatchString(c.Branch) || strings.Contains(c.Branch, "..") || strings.Contains(c.Branch, "//") || strings.HasSuffix(c.Branch, "/") || strings.HasSuffix(c.Branch, ".lock") {
		return Config{}, ErrConfig
	}
	if c.Root == "" || strings.HasPrefix(c.Root, "/") || path.Clean(c.Root) != c.Root || strings.Contains(c.Root, "..") || strings.ContainsAny(c.Root, "\\\x00\r\n") {
		return Config{}, ErrConfig
	}
	return c, nil
}

// ConfigurationFields: Git Connection, the Argo CD namespace, the index
// repository and the cluster name of each target account (UC-19 CFG-01). The
// read-only Argo CD account is the binding's management account.
func (p *Provider) ConfigurationFields() []port.ConfigurationField {
	return []port.ConfigurationField{
		{Key: "gitConnectionKey", Kind: "gitConnection", LabelKey: "cd.fields.gitConnectionKey"},
		{Key: "argocdNamespace", Kind: "text", Required: true, Default: "argocd", LabelKey: "cd.fields.argocdNamespace"},
		{Key: "argocdIndexRepository", Kind: "text", Required: true, Default: DefaultIndexRepository, LabelKey: "cd.fields.argocdIndexRepository"},
		{Key: "cluster", Kind: "clusterMap", LabelKey: "cd.fields.argocdClusters"},
	}
}

// DefaultConfiguration supplies the per-application repository policy the
// form never asks about; submitted values win.
func (p *Provider) DefaultConfiguration() map[string]string {
	return map[string]string{"repositoryAPI": "https://api.github.com", "repositoryHost": "https://github.com", "repositoryPrefix": "orch-app-", "root": "environments", "argocdNamespace": "argocd", "argocdIndexRepository": DefaultIndexRepository}
}

func (p *Provider) ValidateConfiguration(b port.BindingVersion) error {
	if b.Config["applicationID"] != "" || b.Config["environmentKey"] != "" || b.Config["repositoryURL"] != "" {
		return ErrConfig
	}
	_, err := ParseConfig(b.Config)
	if errors.Is(err, ErrGitCA) {
		return nil // saved, then Verify reports GIT_CA_UNSUPPORTED
	}
	return err
}

// RepositoryPolicy and BindApplicationRepository give every Application its
// own repository, like Fleet (ADR-033).
func (p *Provider) RepositoryPolicy(b domain.BindingVersion) (domain.RepositoryPolicy, error) {
	if b.Config["repositoryOwner"] == "" {
		return domain.RepositoryPolicy{}, nil
	}
	policy := domain.RepositoryPolicy{Enabled: true, Host: "github", APIBase: b.Config["repositoryAPI"], CloneBase: b.Config["repositoryHost"], Owner: b.Config["repositoryOwner"], Prefix: b.Config["repositoryPrefix"], Root: b.Config["root"]}
	return policy, policy.Validate()
}

func (p *Provider) BindApplicationRepository(b domain.BindingVersion, r domain.ApplicationRepository, env string) (domain.BindingVersion, error) {
	if r.Validate() != nil || r.Status != "READY" || r.OrganizationID != b.OrganizationID || r.BindingID != b.ID || r.BindingVersion != b.Version || (env != "staging" && env != "production") {
		return b, ErrConfig
	}
	policy, err := p.RepositoryPolicy(b)
	if err != nil || !policy.Enabled {
		return b, ErrConfig
	}
	b = b.Clone()
	b.Config["repositoryURL"] = r.CloneURL
	b.Config["branch"] = r.Branch
	b.Config["root"] = path.Join(policy.Root, env)
	b.Config["applicationID"] = r.ApplicationID
	b.Config["environmentKey"] = env
	return b, nil
}

// PublicationDestination is the Git lease key, shared with Fleet so two
// providers never publish to one branch concurrently.
func (p *Provider) PublicationDestination(b port.BindingVersion) (string, error) {
	cfg, err := ParseConfig(b.Config)
	if err != nil {
		return "", err
	}
	return hash(cfg.RepositoryURL + "\x00" + cfg.Branch), nil
}

func hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// InspectConfiguration has nothing to discover: cluster names come from the
// platform team's Argo CD.
func (p *Provider) InspectConfiguration(context.Context, port.BindingVersion) (port.ConfigurationDiscovery, error) {
	return port.ConfigurationDiscovery{Options: map[string][]port.ConfigurationOption{}}, nil
}

// ClusterFor returns the Argo CD cluster name of a target account.
func ClusterFor(raw map[string]string, account string) (string, bool) {
	name := raw[clusterPrefix+account]
	return name, account != "" && name != ""
}

// MappedAccounts lists the target accounts with an Argo CD cluster name.
func MappedAccounts(raw map[string]string) []string {
	var out []string
	for k := range raw {
		if name, ok := strings.CutPrefix(k, clusterPrefix); ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// repositoryName is the last path segment of the clone URL without ".git".
func repositoryName(cloneURL string) string {
	u, err := url.Parse(cloneURL)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(path.Base(strings.TrimSuffix(u.Path, "/")), ".git")
}

// ApplicationName is "<repository>-<env>" (ADR-045 §2), lower-cased; a name
// that is not a DNS label falls back to a stable hash.
func ApplicationName(cfg Config) string {
	name := strings.ToLower(repositoryName(cfg.RepositoryURL)) + "-" + cfg.EnvironmentKey
	if len(name) <= 63 && label.MatchString(name) {
		return name
	}
	return "orch-" + hash(cfg.RepositoryURL, cfg.EnvironmentKey)[:24] + "-" + cfg.EnvironmentKey
}

// sameRepository compares clone URLs ignoring a ".git" suffix, a trailing
// slash and host case.
func sameRepository(a, b string) bool {
	norm := func(s string) string {
		u, err := url.Parse(strings.TrimSpace(s))
		if err != nil {
			return s
		}
		return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git")
	}
	return a != "" && norm(a) == norm(b)
}
