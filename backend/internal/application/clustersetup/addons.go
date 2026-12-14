package clustersetup

import (
	"context"

	"orchestrator/internal/ports/persistence"
)

// Addon is one catalog add-on delivered to a spoke by an Argo CD Application
// in the AppProject orchestrator-addons (ADR-044 §5).
type Addon struct {
	Key  string
	Name string
	// Version is the upstream release shown in the Console.
	Version string
	// Namespace receives the release; empty for cluster-scoped manifests.
	Namespace string
	// Source is the chart (CHART) or manifest files (FILES) Argo CD renders.
	Source Artifact
	// Images are mirrored with the source and referenced by digest.
	Images []Artifact
	// Values returns the Helm values for the internal registry.
	Values func(r Registry) map[string]any
	// Requires lists add-ons that must be READY or present first.
	Requires []string
	// Detect finds an installation the platform did not make.
	Detect []ObjectKey
	// InUse lists object types whose instances block removal.
	InUse []ObjectKey
}

// Artifacts returns the source then the images.
func (a Addon) Artifacts() []Artifact { return append([]Artifact{a.Source}, a.Images...) }

func pullSecrets() []any { return []any{map[string]any{"name": PullSecretName}} }

func imageValues(a Artifact, r Registry) map[string]any {
	return map[string]any{"repository": a.Repository(r), "tag": a.Tag + "@" + a.Digest}
}

var (
	vsoImage = Artifact{Kind: ArtifactImage, Upstream: "docker.io/hashicorp/vault-secrets-operator", Tag: "1.6.2",
		Digest: "sha256:8f77bc42ac47a4a1b2d1bb8b3a398fc53c19b3ce626002824a87ceb6cf91e5ad"}
	rbacProxyImage = Artifact{Kind: ArtifactImage, Upstream: "quay.io/brancz/kube-rbac-proxy", Tag: "v0.18.1",
		Digest: "sha256:e6a323504999b2a4d2a6bf94f8580a050378eba0900fd31335cf9df5787d9a9b"}
	cnpgImage = Artifact{Kind: ArtifactImage, Upstream: "ghcr.io/cloudnative-pg/cloudnative-pg", Tag: "1.30.2",
		Digest: "sha256:f96f6be3d81ec93819b443c665c575c609342fca840df90d4d87dae314a5b913"}
	postgresImage = Artifact{Kind: ArtifactImage, Upstream: "ghcr.io/cloudnative-pg/postgresql", Tag: "18.7-system-trixie",
		Digest: "sha256:12865265f2a0f5bb63c3acd644bc8dc6c3bdf688e7c8a6cf77978d69bfbfca28"}
	pgbouncerImage = Artifact{Kind: ArtifactImage, Upstream: "ghcr.io/cloudnative-pg/pgbouncer", Tag: "1.26.1",
		Digest: "sha256:9f648625e11f67f5171f1edd31648c7d02a1a4a5e1b8adf7d4a9db30dce8c22b"}
	metricsImage = Artifact{Kind: ArtifactImage, Upstream: "registry.k8s.io/metrics-server/metrics-server", Tag: "v0.9.0",
		Digest: "sha256:d9862115e7c7881280d3d75ca26bda8ffc0fc213315979575bf23ce9826205c0"}
	traefikImage = Artifact{Kind: ArtifactImage, Upstream: "docker.io/library/traefik", Tag: "v3.8.0",
		Digest: "sha256:00c9734983e74ae35a1fc18eaee9e9da13f3dde95c4e45b3b8c3b60e0dbd2d17"}
)

func chart(name, version, source, sourceSHA, digest string) Artifact {
	return Artifact{Kind: ArtifactChart, Upstream: "charts/" + name, Tag: version, Digest: digest, Source: source, SourceSHA256: sourceSHA}
}

// chartName is the Helm chart name of a CHART artifact.
func (a Artifact) chartName() string {
	if len(a.Upstream) > len("charts/") {
		return a.Upstream[len("charts/"):]
	}
	return a.Upstream
}

// addonCatalog is the pinned add-on set of CatalogVersion.
var addonCatalog = []Addon{
	{
		Key: "gateway-api", Name: "Gateway API CRDs", Version: "v1.7.0",
		Source: Artifact{Kind: ArtifactFiles, Upstream: "k8s-manifests/gateway-api", Tag: "v1.7.0", File: "standard-install.yaml",
			Source:       "https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.7.0/standard-install.yaml",
			SourceSHA256: "4e2602c4cbe1afbc394d86f4ac6522e1a5263b01133bba1e40a6d1a549e753a1",
			Digest:       "sha256:9f2301ac7f2e7d80b10764d10b4bd66f4dd724cb9bf83f74345a20816b782c46"},
		Detect: []ObjectKey{{APIVersion: "apiextensions.k8s.io/v1", Kind: "CustomResourceDefinition", Name: "gateways.gateway.networking.k8s.io"}},
		InUse: []ObjectKey{{APIVersion: "gateway.networking.k8s.io/v1", Kind: "Gateway"},
			{APIVersion: "gateway.networking.k8s.io/v1", Kind: "HTTPRoute"}},
	},
	{
		Key: "traefik", Name: "Traefik (Gateway API)", Version: "v3.8.0", Namespace: "traefik",
		Source: chart("traefik", "43.1.0", "https://traefik.github.io/charts/traefik/traefik-43.1.0.tgz",
			"301a57a778c4ad7130dfe6bd13a5ed6c546551b9a22df45cc90a3fb206acf53f", "sha256:0d00162214f600ca171e6b52cb49d7e65cbf18a14f37f82dc1652b739e927c68"),
		Images: []Artifact{traefikImage},
		Values: func(r Registry) map[string]any {
			return map[string]any{
				"image":      map[string]any{"registry": r.Host + "/" + r.Project, "repository": traefikImage.Path(), "tag": traefikImage.Tag + "@" + traefikImage.Digest},
				"deployment": map[string]any{"imagePullSecrets": pullSecrets()},
				"providers":  map[string]any{"kubernetesGateway": map[string]any{"enabled": true}},
				// NodePort is reachable on clusters without a load balancer and
				// keeps the Service healthy for Argo CD.
				"service": map[string]any{"spec": map[string]any{"type": "NodePort"}},
			}
		},
		Requires: []string{"gateway-api"},
		Detect:   []ObjectKey{{APIVersion: "apiextensions.k8s.io/v1", Kind: "CustomResourceDefinition", Name: "ingressroutes.traefik.io"}},
		InUse:    []ObjectKey{{APIVersion: "gateway.networking.k8s.io/v1", Kind: "HTTPRoute"}},
	},
	{
		Key: "vault-secrets-operator", Name: "Vault Secrets Operator", Version: "1.6.2", Namespace: "vault-secrets-operator-system",
		Source: chart("vault-secrets-operator", "1.6.2", "https://helm.releases.hashicorp.com/vault-secrets-operator-1.6.2.tgz",
			"0753310fc2d40f089fded7d1040e838994c8799ae7c59bd5f961ebf6361a1aa5", "sha256:9306d035335c81e3fb89119dfcb01c6fb9e2c0e8d4c53ffc6ce25f3df0d7f659"),
		Images: []Artifact{vsoImage, rbacProxyImage},
		Values: func(r Registry) map[string]any {
			return map[string]any{
				"controller": map[string]any{
					"imagePullSecrets": pullSecrets(),
					"kubeRbacProxy":    map[string]any{"image": imageValues(rbacProxyImage, r)},
					"manager":          map[string]any{"image": imageValues(vsoImage, r)},
				},
				// Argo CD applies the chart CRDs on every sync.
				"hooks": map[string]any{"upgradeCRDs": map[string]any{"enabled": false}},
			}
		},
		Detect: []ObjectKey{{APIVersion: "apiextensions.k8s.io/v1", Kind: "CustomResourceDefinition", Name: "vaultstaticsecrets.secrets.hashicorp.com"}},
		InUse: []ObjectKey{{APIVersion: "secrets.hashicorp.com/v1beta1", Kind: "VaultStaticSecret"},
			{APIVersion: "secrets.hashicorp.com/v1beta1", Kind: "VaultDynamicSecret"},
			{APIVersion: "secrets.hashicorp.com/v1beta1", Kind: "VaultPKISecret"}},
	},
	{
		Key: "cloudnative-pg", Name: "CloudNativePG", Version: "1.30.2", Namespace: "cnpg-system",
		Source: chart("cloudnative-pg", "0.29.2", "https://github.com/cloudnative-pg/charts/releases/download/cloudnative-pg-v0.29.2/cloudnative-pg-0.29.2.tgz",
			"9df3f074ecaa8af10277ad155899470618ea9a565d7c7c48187bdc7887655960", "sha256:a9b60b934060121a539a9812ac0aac8e27d7841ceddf4b814bbd15b2bff73cda"),
		Images: []Artifact{cnpgImage, postgresImage, pgbouncerImage},
		Values: func(r Registry) map[string]any {
			return map[string]any{
				"image":            imageValues(cnpgImage, r),
				"imagePullSecrets": pullSecrets(),
				// Operand defaults also come from the internal registry.
				"config": map[string]any{"data": map[string]any{
					"POSTGRES_IMAGE_NAME":  postgresImage.Pinned(r),
					"PGBOUNCER_IMAGE_NAME": pgbouncerImage.Pinned(r),
				}},
			}
		},
		Detect: []ObjectKey{{APIVersion: "apiextensions.k8s.io/v1", Kind: "CustomResourceDefinition", Name: "clusters.postgresql.cnpg.io"}},
		InUse:  []ObjectKey{{APIVersion: "postgresql.cnpg.io/v1", Kind: "Cluster"}},
	},
	{
		Key: "metrics-server", Name: "metrics-server", Version: "v0.9.0", Namespace: "metrics-server",
		Source: chart("metrics-server", "3.14.0", "https://github.com/kubernetes-sigs/metrics-server/releases/download/metrics-server-helm-chart-3.14.0/metrics-server-3.14.0.tgz",
			"c2ca1185c01e6e7f53dd1b7d131f0c9b3fa50e003ed068b784563a1b5a3422a1", "sha256:e379f482314c910976d3d6e2a40e61ab58914c8409e77c337e3ba92492e9f5db"),
		Images: []Artifact{metricsImage},
		Values: func(r Registry) map[string]any {
			return map[string]any{
				"image":            imageValues(metricsImage, r),
				"imagePullSecrets": pullSecrets(),
				// Kubelet serving certificates are self-signed on kubeadm and
				// kind clusters (ADR-044 §5 accepted risk).
				"args": []any{"--kubelet-insecure-tls", "--kubelet-preferred-address-types=InternalIP,Hostname,ExternalIP"},
			}
		},
		Detect: []ObjectKey{{APIVersion: "apiregistration.k8s.io/v1", Kind: "APIService", Name: "v1beta1.metrics.k8s.io"}},
		InUse:  []ObjectKey{{APIVersion: "autoscaling/v2", Kind: "HorizontalPodAutoscaler"}},
	},
}

// Addons returns the add-on catalog.
func Addons() []Addon { return append([]Addon(nil), addonCatalog...) }

func findAddon(key string) (Addon, bool) {
	for _, a := range addonCatalog {
		if a.Key == key {
			return a, true
		}
	}
	return Addon{}, false
}

func (s *Service) expireAddon(ctx context.Context, op persistence.ClusterOperation) {
	addons, err := s.repo.ListClusterAddons(ctx, op.OrganizationKey, op.ConnectionKey)
	if err != nil {
		return
	}
	for _, a := range addons {
		if a.AddonKey == op.Subject && (a.Status == StatusInstalling || a.Status == StatusRemoving) {
			a.Status, a.ReasonCode, a.UpdatedAt = StatusOutcomeUnknown, ReasonLeaseExpired, s.now()
			a.Version++
			_ = s.repo.SaveClusterAddon(ctx, a.Version-1, a)
		}
	}
}

// AddonStatus is one row of the Thành phần cụm table.
type AddonStatus struct {
	Key              string   `json:"key"`
	Name             string   `json:"name"`
	CatalogVersion   string   `json:"catalogVersion"`
	Version          string   `json:"version"`
	InstalledVersion string   `json:"installedVersion,omitempty"`
	Status           string   `json:"status"`
	Owner            string   `json:"owner"`
	Requires         []string `json:"requires"`
	ReasonCode       string   `json:"reasonCode,omitempty"`
}

// AddonsView is GET /api/v1/driver-accounts/{key}/addons.
type AddonsView struct {
	CatalogVersion string        `json:"catalogVersion"`
	Spoke          bool          `json:"spoke"`
	Addons         []AddonStatus `json:"addons"`
}
