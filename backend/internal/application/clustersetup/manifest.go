package clustersetup

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Argo CD hub constants (contract "Argo CD objects").
const (
	ArgoNamespace     = "argocd"
	PullSecretName    = "orchestrator-harbor-pull"
	FieldManager      = "orchestrator-argocd"
	LabelManagedBy    = "orchestrator.io/managed-by"
	LabelOrganization = "orchestrator.io/organization"
	LabelComponent    = "orchestrator.io/component"
)

// Owner is the identity stamped on every object the platform creates.
type Owner struct {
	Installation string
	Organization string
}

func (o Owner) labels(component string) map[string]any {
	return map[string]any{LabelManagedBy: o.Installation, LabelOrganization: o.Organization, LabelComponent: component}
}

// PullCredential is the registry robot account used for image pulls. It is
// only ever placed in a Kubernetes Secret, never returned or logged.
type PullCredential struct {
	Username string
	Password string
}

// HubManifest is the rendered set of objects of one Argo CD installation.
type HubManifest struct {
	Objects   []map[string]any
	Workloads []ObjectKey // Deployments and StatefulSets to wait for
}

// ObjectKey names one object without its UID.
type ObjectKey struct {
	APIVersion string
	Kind       string
	Namespace  string
	Name       string
}

func (k ObjectKey) String() string {
	if k.Namespace == "" {
		return k.Kind + "/" + k.Name
	}
	return k.Kind + "/" + k.Namespace + "/" + k.Name
}

var clusterScopedKinds = map[string]bool{"CustomResourceDefinition": true, "ClusterRole": true, "ClusterRoleBinding": true, "Namespace": true}

// decodeManifest parses a multi-document YAML stream into JSON-compatible maps.
func decodeManifest(raw []byte) ([]map[string]any, error) {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var out []map[string]any
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("clustersetup: decode catalog manifest: %w", err)
		}
		if len(doc) == 0 {
			continue
		}
		// Normalize through JSON so nested values use JSON types only.
		b, err := json.Marshal(doc)
		if err != nil {
			return nil, fmt.Errorf("clustersetup: encode catalog object: %w", err)
		}
		var clean map[string]any
		if err := json.Unmarshal(b, &clean); err != nil {
			return nil, err
		}
		out = append(out, clean)
	}
}

var (
	argoCDCacheMu sync.Mutex
	argoCDCache   []map[string]any
)

// argoCDObjects returns a private copy of the decoded pinned manifest. The
// caller verified the embedded bytes; decoding happens once per process.
func argoCDObjects() ([]map[string]any, error) {
	argoCDCacheMu.Lock()
	defer argoCDCacheMu.Unlock()
	if argoCDCache == nil {
		docs, err := decodeManifest(argoCDInstallYAML)
		if err != nil {
			return nil, err
		}
		argoCDCache = docs
	}
	out := make([]map[string]any, len(argoCDCache))
	for i, o := range argoCDCache {
		out[i] = deepCopy(o)
	}
	return out, nil
}

func deepCopy(o map[string]any) map[string]any {
	var walk func(v any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			m := make(map[string]any, len(x))
			for k, vv := range x {
				m[k] = walk(vv)
			}
			return m
		case []any:
			out := make([]any, len(x))
			for i, vv := range x {
				out[i] = walk(vv)
			}
			return out
		default:
			return v
		}
	}
	return walk(o).(map[string]any)
}

func keyOf(obj map[string]any) ObjectKey {
	md, _ := obj["metadata"].(map[string]any)
	ns, _ := md["namespace"].(string)
	name, _ := md["name"].(string)
	api, _ := obj["apiVersion"].(string)
	kind, _ := obj["kind"].(string)
	return ObjectKey{APIVersion: api, Kind: kind, Namespace: ns, Name: name}
}

func setLabels(obj map[string]any, labels map[string]any) {
	md, _ := obj["metadata"].(map[string]any)
	if md == nil {
		md = map[string]any{}
		obj["metadata"] = md
	}
	current, _ := md["labels"].(map[string]any)
	if current == nil {
		current = map[string]any{}
	}
	for k, v := range labels {
		current[k] = v
	}
	md["labels"] = current
}

// RenderHub renders the pinned Argo CD manifest for one hub: namespace,
// internal image references by digest, pull secret, registry CA and the
// ownership labels. It fails closed on an image the catalog does not pin.
func RenderHub(owner Owner, reg Registry, caPEM string, pull *PullCredential) (HubManifest, error) {
	if err := verifyEmbeddedCatalog(); err != nil {
		return HubManifest{}, err
	}
	if !ValidRegistry(reg) {
		return HubManifest{}, errors.New("clustersetup: registry settings are invalid")
	}
	docs, err := argoCDObjects()
	if err != nil {
		return HubManifest{}, err
	}
	images := map[string]string{}
	for _, a := range []Artifact{argoCDImage, dexImage, redisImage} {
		images[a.UpstreamReference()] = a.Internal(reg)
	}
	labels := owner.labels("argocd")
	ns := map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": ArgoNamespace}}
	setLabels(ns, labels)
	out := HubManifest{Objects: []map[string]any{ns}}
	if pull != nil {
		secret, err := pullSecret(owner, reg, ArgoNamespace, *pull)
		if err != nil {
			return HubManifest{}, err
		}
		out.Objects = append(out.Objects, secret)
	}
	for _, obj := range docs {
		key := keyOf(obj)
		md := obj["metadata"].(map[string]any)
		if !clusterScopedKinds[key.Kind] {
			md["namespace"] = ArgoNamespace
		}
		setLabels(obj, labels)
		switch key.Kind {
		case "Deployment", "StatefulSet":
			if err := rewritePodTemplate(obj, images, pull != nil); err != nil {
				return HubManifest{}, fmt.Errorf("%s: %w", key, err)
			}
			out.Workloads = append(out.Workloads, keyOf(obj))
		case "ConfigMap":
			if key.Name == "argocd-tls-certs-cm" && strings.TrimSpace(caPEM) != "" {
				host, _, _ := strings.Cut(reg.Host, ":")
				obj["data"] = map[string]any{host: caPEM}
			}
		}
		out.Objects = append(out.Objects, obj)
	}
	return out, nil
}

func rewritePodTemplate(obj map[string]any, images map[string]string, withPullSecret bool) error {
	spec, _ := obj["spec"].(map[string]any)
	tpl, _ := spec["template"].(map[string]any)
	pod, _ := tpl["spec"].(map[string]any)
	if pod == nil {
		return errors.New("no pod template")
	}
	for _, field := range []string{"initContainers", "containers"} {
		list, _ := pod[field].([]any)
		for _, c := range list {
			container, _ := c.(map[string]any)
			image, _ := container["image"].(string)
			internal, ok := images[image]
			if !ok {
				return fmt.Errorf("image %q is not pinned by the catalog", image)
			}
			container["image"] = internal
			container["imagePullPolicy"] = "IfNotPresent"
		}
	}
	if withPullSecret {
		pod["imagePullSecrets"] = []any{map[string]any{"name": PullSecretName}}
	}
	return nil
}

func pullSecret(owner Owner, reg Registry, namespace string, pull PullCredential) (map[string]any, error) {
	if pull.Username == "" || pull.Password == "" {
		return nil, errors.New("clustersetup: registry robot credential is incomplete")
	}
	auth := base64.StdEncoding.EncodeToString([]byte(pull.Username + ":" + pull.Password))
	config, err := json.Marshal(map[string]any{"auths": map[string]any{reg.Host: map[string]any{"auth": auth}}})
	if err != nil {
		return nil, err
	}
	secret := map[string]any{
		"apiVersion": "v1", "kind": "Secret", "type": "kubernetes.io/dockerconfigjson",
		"metadata": map[string]any{"name": PullSecretName, "namespace": namespace},
		"data":     map[string]any{".dockerconfigjson": base64.StdEncoding.EncodeToString(config)},
	}
	setLabels(secret, owner.labels("registry"))
	return secret, nil
}
