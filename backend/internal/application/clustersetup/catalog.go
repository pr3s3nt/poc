package clustersetup

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

// CatalogVersion identifies the embedded, versioned platform catalog
// (ADR-044 §2). Every artifact is pinned by digest and served from the
// Organization's internal registry; nothing is fetched from the Internet.
const CatalogVersion = "2026.12.0"

// ArgoCDVersion is the Argo CD release installed on a hub.
const ArgoCDVersion = "v3.6.4"

//go:embed catalog/argocd-v3.6.4-install.yaml
var argoCDInstallYAML []byte

// argoCDInstallSHA256 pins the unmodified upstream manifest
// (github.com/argoproj/argo-cd/manifests/install.yaml at v3.6.4).
const argoCDInstallSHA256 = "e26d1a14dac27b38af2929a6936954da00f00d4b9721acae37d2fd1c59b2f88d"

// Artifact kinds of the mirror list.
const (
	ArtifactImage = "IMAGE"
	ArtifactChart = "CHART"
)

// Artifact is one upstream artifact the platform deploys.
type Artifact struct {
	Kind     string `json:"kind"`
	Upstream string `json:"upstream"` // registry/path without tag or digest
	Tag      string `json:"tag"`
	Digest   string `json:"digest"`
}

// UpstreamReference is the reference the upstream manifest uses.
func (a Artifact) UpstreamReference() string { return a.Upstream + ":" + a.Tag }

// Path is the repository path inside the internal project: the upstream
// path without its registry host.
func (a Artifact) Path() string {
	_, path, _ := strings.Cut(a.Upstream, "/")
	return path
}

// Internal is the digest reference in the internal registry.
func (a Artifact) Internal(r Registry) string {
	return r.Host + "/" + r.Project + "/" + a.Path() + "@" + a.Digest
}

// InternalTag is the tagged mirror destination.
func (a Artifact) InternalTag(r Registry) string {
	return r.Host + "/" + r.Project + "/" + a.Path() + ":" + a.Tag
}

// Registry is the public part of the registry settings used for references.
type Registry struct {
	Host    string
	Project string
}

var (
	argoCDImage  = Artifact{Kind: ArtifactImage, Upstream: "quay.io/argoproj/argocd", Tag: "v3.6.4", Digest: "sha256:49f36ec5292e8009ef43e6404bdc123d59c0d52f992f9a6c9ec85e011a735121"}
	dexImage     = Artifact{Kind: ArtifactImage, Upstream: "ghcr.io/dexidp/dex", Tag: "v2.46.0", Digest: "sha256:933fcd3f523338c847b88ef84a7145fb2fcb7b9917f08418612afeaaa2001777"}
	redisImage   = Artifact{Kind: ArtifactImage, Upstream: "public.ecr.aws/docker/library/redis", Tag: "8.10.1-alpine", Digest: "sha256:ef216d85ec44f4fdf7c0e6df2d1757a4734ed32fbb278cabd3181b5a27353b79"}
	probeImage   = Artifact{Kind: ArtifactImage, Upstream: "docker.io/curlimages/curl", Tag: "8.17.0", Digest: "sha256:935d9100e9ba842cdb060de42472c7ca90cfe9a7c96e4dacb55e79e560b3ff40"}
	hubArtifacts = []Artifact{argoCDImage, dexImage, redisImage, probeImage}
)

// HubArtifacts returns the artifacts a hub needs: Argo CD and the spoke probe.
func HubArtifacts() []Artifact { return append([]Artifact(nil), hubArtifacts...) }

// MirrorList returns every artifact of the catalog, hub first then add-ons.
func MirrorList() []Artifact {
	out := HubArtifacts()
	for _, a := range Addons() {
		out = append(out, a.Artifacts...)
	}
	return out
}

func verifyEmbeddedCatalog() error {
	sum := sha256.Sum256(argoCDInstallYAML)
	if hex.EncodeToString(sum[:]) != argoCDInstallSHA256 {
		return fmt.Errorf("clustersetup: embedded Argo CD manifest does not match its pinned digest")
	}
	return nil
}

var (
	registryHost    = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?(:[0-9]{1,5})?$`)
	registryProject = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,253}[a-z0-9])?$`)
)

// ValidRegistry reports whether host and project are acceptable references.
func ValidRegistry(r Registry) bool {
	return registryHost.MatchString(r.Host) && registryProject.MatchString(r.Project)
}
