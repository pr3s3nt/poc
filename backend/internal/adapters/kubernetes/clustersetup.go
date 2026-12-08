package kubernetes

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"orchestrator/internal/application/clustersetup"
	"orchestrator/internal/domain/application"
	"orchestrator/internal/ports/execution"
	"orchestrator/internal/ports/persistence"
)

// ClusterSetup is the UC-19 Kubernetes adapter (ADR-044). Every call reaches
// the cluster only through the named Connection's own credential.
type ClusterSetup struct {
	KubectlPath string
	Credentials execution.KubeconfigSource
	Connections interface {
		GetConnection(ctx context.Context, organizationKey, key string) (application.Connection, error)
	}
	// DeleteTimeout bounds waiting for one deleted object to disappear.
	DeleteTimeout time.Duration
}

var _ clustersetup.Cluster = (*ClusterSetup)(nil)

var (
	setupName      = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$`)
	setupKind      = regexp.MustCompile(`^[A-Z][A-Za-z]{1,62}$`)
	setupAPI       = regexp.MustCompile(`^([a-z0-9.-]+/)?v[0-9a-z]+$`)
	setupNamespace = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
)

// plurals are the resources UC-19 creates or deletes.
var plurals = map[string]string{
	"Namespace": "namespaces", "ServiceAccount": "serviceaccounts", "Secret": "secrets", "ConfigMap": "configmaps",
	"Service": "services", "Role": "roles", "RoleBinding": "rolebindings", "ClusterRole": "clusterroles",
	"ClusterRoleBinding": "clusterrolebindings", "Deployment": "deployments", "StatefulSet": "statefulsets",
	"NetworkPolicy": "networkpolicies", "CustomResourceDefinition": "customresourcedefinitions", "Job": "jobs",
	"Application": "applications", "AppProject": "appprojects", "ApplicationSet": "applicationsets",
}

func (c *ClusterSetup) target(ctx context.Context, t clustersetup.Target) (execution.Target, error) {
	if c.Connections == nil {
		return execution.Target{}, ErrCredentialTarget
	}
	conn, err := c.Connections.GetConnection(ctx, t.Organization, t.Connection)
	if err != nil || conn.Kind != application.ConnectionKubernetes {
		return execution.Target{}, ErrCredentialTarget
	}
	return execution.Target{Kind: "kubernetes", Context: conn.ConfigString("kubeContext"), Organization: t.Organization, Connection: t.Connection}, nil
}

func (c *ClusterSetup) open(ctx context.Context, t clustersetup.Target) (CLI, func(), error) {
	target, err := c.target(ctx, t)
	if err != nil {
		return CLI{}, func() {}, err
	}
	return OpenCLI(ctx, c.KubectlPath, c.Credentials, target)
}

// resourceArg is kubectl's fully qualified resource name.
func resourceArg(apiVersion, kind string) (string, error) {
	if !setupAPI.MatchString(apiVersion) || !setupKind.MatchString(kind) {
		return "", errors.New("kubernetes: invalid resource type")
	}
	group, version, found := strings.Cut(apiVersion, "/")
	plural, ok := plurals[kind]
	if !ok {
		plural = strings.ToLower(kind) + "s"
	}
	if !found {
		return plural, nil
	}
	return plural + "." + version + "." + group, nil
}

func objectOf(item map[string]any) persistence.ClusterObject {
	md, _ := item["metadata"].(map[string]any)
	o := persistence.ClusterObject{}
	o.APIVersion, _ = item["apiVersion"].(string)
	o.Kind, _ = item["kind"].(string)
	o.Namespace, _ = md["namespace"].(string)
	o.Name, _ = md["name"].(string)
	o.UID, _ = md["uid"].(string)
	return o
}

// Apply applies objects server side and returns their identities.
func (c *ClusterSetup) Apply(ctx context.Context, t clustersetup.Target, objects []map[string]any, force bool) ([]persistence.ClusterObject, error) {
	cli, cleanup, err := c.open(ctx, t)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	list := map[string]any{"apiVersion": "v1", "kind": "List", "items": objects}
	payload, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("kubernetes: encode manifests: %w", err)
	}
	args := []string{"apply", "--server-side", "--field-manager=" + clustersetup.FieldManager, "-f", "-", "-o", "json"}
	if force {
		args = append(args, "--force-conflicts")
	}
	out, runErr := cli.Run(ctx, payload, args...)
	applied := decodeApplied(out)
	if runErr != nil {
		return applied, runErr
	}
	if len(applied) != len(objects) {
		return applied, errors.New("kubernetes: apply did not return every object")
	}
	return applied, nil
}

// decodeApplied reads kubectl's apply output: one object or a List.
func decodeApplied(out []byte) []persistence.ClusterObject {
	var applied []persistence.ClusterObject
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for dec.More() {
		var doc map[string]any
		if err := dec.Decode(&doc); err != nil {
			break
		}
		if items, ok := doc["items"].([]any); ok && doc["kind"] == "List" {
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					applied = append(applied, objectOf(m))
				}
			}
			continue
		}
		applied = append(applied, objectOf(doc))
	}
	return applied
}

// Get returns one object; a missing object or resource type is not found.
func (c *ClusterSetup) Get(ctx context.Context, t clustersetup.Target, apiVersion, kind, namespace, name string) (map[string]any, bool, error) {
	res, err := resourceArg(apiVersion, kind)
	if err != nil || !setupName.MatchString(name) || (namespace != "" && !setupNamespace.MatchString(namespace)) {
		return nil, false, errors.New("kubernetes: invalid object reference")
	}
	cli, cleanup, err := c.open(ctx, t)
	if err != nil {
		return nil, false, err
	}
	defer cleanup()
	obj, found, err := cli.Get(ctx, namespace, res, name)
	if errors.Is(err, ErrResourceTypeNotFound) {
		return nil, false, nil
	}
	return obj, found, err
}

// List returns the objects of one type in namespace; a missing type is empty.
func (c *ClusterSetup) List(ctx context.Context, t clustersetup.Target, apiVersion, kind, namespace string) ([]map[string]any, error) {
	res, err := resourceArg(apiVersion, kind)
	all := namespace == clustersetup.AllNamespaces
	if err != nil || (namespace != "" && !all && !setupNamespace.MatchString(namespace)) {
		return nil, errors.New("kubernetes: invalid list reference")
	}
	cli, cleanup, err := c.open(ctx, t)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	args := []string{"get", res, "-o", "json"}
	switch {
	case all:
		args = append(args, "--all-namespaces")
	case namespace != "":
		args = append(args, "-n", namespace)
	}
	out, err := cli.Run(ctx, nil, args...)
	if errors.Is(err, ErrResourceTypeNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("kubernetes: decode %s list", kind)
	}
	return list.Items, nil
}

func apiPath(o persistence.ClusterObject) (string, error) {
	plural, ok := plurals[o.Kind]
	if !ok || !setupAPI.MatchString(o.APIVersion) || !setupName.MatchString(o.Name) || (o.Namespace != "" && !setupNamespace.MatchString(o.Namespace)) {
		return "", errors.New("kubernetes: unsupported receipt object")
	}
	base := "/api/" + o.APIVersion
	if strings.Contains(o.APIVersion, "/") {
		base = "/apis/" + o.APIVersion
	}
	if o.Namespace != "" {
		base += "/namespaces/" + o.Namespace
	}
	return base + "/" + plural + "/" + o.Name, nil
}

// Delete deletes one receipt object with a UID precondition and waits until
// it is gone. A missing object is success; a replacement is an error.
func (c *ClusterSetup) Delete(ctx context.Context, t clustersetup.Target, o persistence.ClusterObject) error {
	path, err := apiPath(o)
	if err != nil || !kubernetesUID.MatchString(o.UID) {
		return errors.New("kubernetes: delete without a valid receipt identity")
	}
	cli, cleanup, err := c.open(ctx, t)
	if err != nil {
		return err
	}
	defer cleanup()
	timeout := c.DeleteTimeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	payload, _ := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "DeleteOptions", "propagationPolicy": "Background", "preconditions": map[string]any{"uid": o.UID}})
	_, err = cli.Run(waitCtx, payload, "delete", "--raw", path, "-f", "-")
	if errors.Is(err, ErrObjectNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	res, _ := resourceArg(o.APIVersion, o.Kind)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		obj, found, getErr := cli.Get(waitCtx, o.Namespace, res, o.Name)
		if errors.Is(getErr, ErrResourceTypeNotFound) {
			return nil
		}
		if getErr != nil {
			return getErr
		}
		if !found {
			return nil
		}
		md, _ := obj["metadata"].(map[string]any)
		if uid, _ := md["uid"].(string); uid != o.UID {
			return errors.New("kubernetes: a replacement object appeared before deletion completed")
		}
		select {
		case <-waitCtx.Done():
			return errors.New("kubernetes: the object did not disappear before the deletion deadline")
		case <-ticker.C:
		}
	}
}

// WaitRollout waits for a Deployment or StatefulSet.
func (c *ClusterSetup) WaitRollout(ctx context.Context, t clustersetup.Target, key clustersetup.ObjectKey, timeout time.Duration) error {
	if (key.Kind != "Deployment" && key.Kind != "StatefulSet") || !setupName.MatchString(key.Name) || !setupNamespace.MatchString(key.Namespace) {
		return errors.New("kubernetes: invalid rollout reference")
	}
	cli, cleanup, err := c.open(ctx, t)
	if err != nil {
		return err
	}
	defer cleanup()
	return cli.RolloutStatus(ctx, key.Namespace, strings.ToLower(key.Kind), key.Name, timeout)
}

// Logs returns the logs of a Job's Pod.
func (c *ClusterSetup) Logs(ctx context.Context, t clustersetup.Target, namespace, job string) (string, error) {
	if !setupNamespace.MatchString(namespace) || !setupName.MatchString(job) {
		return "", errors.New("kubernetes: invalid job reference")
	}
	cli, cleanup, err := c.open(ctx, t)
	if err != nil {
		return "", err
	}
	defer cleanup()
	out, err := cli.Run(ctx, nil, "logs", "job/"+job, "-n", namespace, "--tail=200")
	return string(out), err
}

// ServingCertificate reads the API server certificate SANs through the
// Connection's server address. Only a TLS handshake happens: no client
// certificate or token is presented.
func (c *ClusterSetup) ServingCertificate(ctx context.Context, t clustersetup.Target) (clustersetup.CertificateNames, error) {
	target, err := c.target(ctx, t)
	if err != nil {
		return clustersetup.CertificateNames{}, err
	}
	if c.Credentials == nil {
		return clustersetup.CertificateNames{}, ErrCredentialTarget
	}
	document, err := c.Credentials.ResolveKubeconfig(ctx, target)
	if err != nil {
		return clustersetup.CertificateNames{}, ErrCredentialTarget
	}
	server, serverName, err := kubeconfigServer(document, target.Context)
	if err != nil {
		return clustersetup.CertificateNames{}, err
	}
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return clustersetup.CertificateNames{}, errors.New("kubernetes: the server address is not HTTPS")
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "443")
	}
	if serverName == "" {
		serverName = u.Hostname()
	}
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{ServerName: serverName, InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}} //nolint:gosec // reads SANs only; nothing is sent
	dialCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := dialer.DialContext(dialCtx, "tcp", host)
	if err != nil {
		return clustersetup.CertificateNames{}, ErrUnreachable
	}
	defer conn.Close()
	state := conn.(*tls.Conn).ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return clustersetup.CertificateNames{}, errors.New("kubernetes: no serving certificate")
	}
	leaf := state.PeerCertificates[0]
	names := clustersetup.CertificateNames{DNSNames: append([]string(nil), leaf.DNSNames...)}
	for _, ip := range leaf.IPAddresses {
		names.IPs = append(names.IPs, ip.String())
	}
	return names, nil
}

// kubeconfigServer returns the server URL and TLS server name of a context.
func kubeconfigServer(document []byte, kubeContext string) (string, string, error) {
	var cfg struct {
		CurrentContext string `yaml:"current-context"`
		Contexts       []struct {
			Name    string `yaml:"name"`
			Context struct {
				Cluster string `yaml:"cluster"`
			} `yaml:"context"`
		} `yaml:"contexts"`
		Clusters []struct {
			Name    string `yaml:"name"`
			Cluster struct {
				Server        string `yaml:"server"`
				TLSServerName string `yaml:"tls-server-name"`
				ProxyURL      string `yaml:"proxy-url"`
			} `yaml:"cluster"`
		} `yaml:"clusters"`
	}
	if err := yaml.Unmarshal(document, &cfg); err != nil {
		return "", "", errors.New("kubernetes: the kubeconfig cannot be read")
	}
	if kubeContext == "" {
		kubeContext = cfg.CurrentContext
	}
	clusterName := ""
	for _, c := range cfg.Contexts {
		if c.Name == kubeContext {
			clusterName = c.Context.Cluster
		}
	}
	for _, c := range cfg.Clusters {
		if c.Name == clusterName && clusterName != "" {
			if c.Cluster.ProxyURL != "" {
				return "", "", errors.New("kubernetes: the server is behind a proxy")
			}
			return c.Cluster.Server, c.Cluster.TLSServerName, nil
		}
	}
	return "", "", errors.New("kubernetes: the context has no cluster")
}
