// Package argocd implements the ADR-044 §6 Argo CD delivery provider: the
// same Git publication as Fleet, one hub Application per delivery unit pinned
// to the published commit, and guarded cleanup on the spoke.
package argocd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"

	domain "orchestrator/internal/domain/delivery"
	port "orchestrator/internal/ports/delivery"
)

// Kind is the provider kind registered for Argo CD bindings.
const Kind = "argocd"

var (
	ErrConfig     = errors.New("argocd: invalid binding configuration")
	ErrOwnership  = errors.New("argocd: controller ownership or incarnation mismatch")
	ErrController = errors.New("argocd: controller operation could not be confirmed")
	ErrHub        = errors.New("argocd: the organization has no READY hub for this binding")
	ErrSpoke      = errors.New("argocd: the target cluster is not a READY spoke")
	// ErrGitCA: a private Git CA would have to be written into the hub's
	// shared argocd-tls-certs-cm, which this provider does not own yet.
	ErrGitCA = errors.New("argocd: a private Git CA bundle is not supported yet")
)

var (
	label   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	gitRef  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	allowed = map[string]bool{"gitConnectionKey": true, "repositoryURL": true, "branch": true, "root": true,
		"repositoryOwner": true, "repositoryAPI": true, "repositoryHost": true, "repositoryPrefix": true,
		"applicationID": true, "environmentKey": true, "applicationRepoName": true, "caBundle": true}
)

// Config is nonsecret publication topology only. The hub comes from the
// Organization and the destination from the delivery target's Connection.
type Config struct {
	RepositoryURL, Branch, Root   string
	ApplicationID, EnvironmentKey string
	Policy                        domain.RepositoryPolicy
}

func ParseConfig(raw map[string]string) (Config, error) {
	for k := range raw {
		if !allowed[k] {
			return Config{}, ErrConfig
		}
	}
	if strings.TrimSpace(raw["caBundle"]) != "" {
		return Config{}, ErrGitCA
	}
	c := Config{RepositoryURL: raw["repositoryURL"], Branch: raw["branch"], Root: raw["root"], ApplicationID: raw["applicationID"], EnvironmentKey: raw["environmentKey"]}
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

// ConfigurationFields is the simplified CD form: only the Git Connection.
func (p *Provider) ConfigurationFields() []port.ConfigurationField {
	return []port.ConfigurationField{{Key: "gitConnectionKey", Kind: "gitConnection", LabelKey: "cd.fields.gitConnectionKey"}}
}

// DefaultConfiguration supplies the per-application repository policy the
// form never asks about; submitted values win.
func (p *Provider) DefaultConfiguration() map[string]string {
	return map[string]string{"repositoryAPI": "https://api.github.com", "repositoryHost": "https://github.com", "repositoryPrefix": "orch-app-", "root": "environments"}
}

func (p *Provider) ValidateConfiguration(b port.BindingVersion) error {
	if b.Config["applicationID"] != "" || b.Config["environmentKey"] != "" {
		return ErrConfig
	}
	_, err := ParseConfig(b.Config)
	if errors.Is(err, ErrGitCA) {
		return nil // saved, then Verify reports GIT_CA_UNSUPPORTED
	}
	return err
}

// RepositoryPolicy and BindApplicationRepository give every Application its
// own repository, exactly like Fleet (ADR-044 §6: repository layout unchanged).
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
	sum := sha256.Sum256([]byte(cfg.RepositoryURL + "\x00" + cfg.Branch))
	return hex.EncodeToString(sum[:]), nil
}

func hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// InspectConfiguration has nothing to discover: the hub and spokes come from
// cluster setup (UC-19), never from the form.
func (p *Provider) InspectConfiguration(context.Context, port.BindingVersion) (port.ConfigurationDiscovery, error) {
	return port.ConfigurationDiscovery{Options: map[string][]port.ConfigurationOption{}}, nil
}
