package clustersetup

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// OCI media types of the artifacts the platform packages itself.
const (
	MediaManifest     = "application/vnd.oci.image.manifest.v1+json"
	MediaEmptyConfig  = "application/vnd.oci.empty.v1+json"
	MediaTarLayer     = "application/vnd.oci.image.layer.v1.tar"
	MediaHelmConfig   = "application/vnd.cncf.helm.config.v1+json"
	MediaHelmChart    = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"
	ArtifactTypeFiles = "application/vnd.orchestrator.manifests.v1"
)

// Blob is one content-addressed OCI blob.
type Blob struct {
	MediaType string
	Data      []byte
}

// Digest is the sha256 digest of the blob.
func (b Blob) Digest() string { return DigestOf(b.Data) }

// DigestOf returns the OCI digest of data.
func DigestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Packed is an OCI image manifest with its config and layers. Packing is
// deterministic, so the manifest digest is pinned in the catalog and the
// mirror tool can prove it pushed exactly the catalog content.
type Packed struct {
	Manifest []byte
	Config   Blob
	Layers   []Blob
}

// Digest is the manifest digest.
func (p Packed) Digest() string { return DigestOf(p.Manifest) }

type descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int    `json:"size"`
}

type imageManifest struct {
	SchemaVersion int          `json:"schemaVersion"`
	MediaType     string       `json:"mediaType"`
	ArtifactType  string       `json:"artifactType,omitempty"`
	Config        descriptor   `json:"config"`
	Layers        []descriptor `json:"layers"`
}

func pack(artifactType string, config Blob, layers ...Blob) (Packed, error) {
	m := imageManifest{SchemaVersion: 2, MediaType: MediaManifest, ArtifactType: artifactType,
		Config: descriptor{MediaType: config.MediaType, Digest: config.Digest(), Size: len(config.Data)}}
	for _, l := range layers {
		m.Layers = append(m.Layers, descriptor{MediaType: l.MediaType, Digest: l.Digest(), Size: len(l.Data)})
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return Packed{}, err
	}
	return Packed{Manifest: raw, Config: config, Layers: layers}, nil
}

// PackChart packages a verified Helm chart archive as a Helm OCI artifact
// with a minimal metadata config, as `helm push` would without timestamps.
func PackChart(name, version string, chart []byte) (Packed, error) {
	config, err := json.Marshal(struct {
		APIVersion string `json:"apiVersion"`
		Name       string `json:"name"`
		Version    string `json:"version"`
	}{"v2", name, version})
	if err != nil {
		return Packed{}, err
	}
	return pack("", Blob{MediaType: MediaHelmConfig, Data: config}, Blob{MediaType: MediaHelmChart, Data: chart})
}

// PackFiles packages Kubernetes manifests as an uncompressed tar layer that
// Argo CD reads as an OCI source. Headers carry no time or owner, so equal
// files give equal digests on every machine and Go version.
func PackFiles(files map[string][]byte, order []string) (Packed, error) {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, name := range order {
		data, ok := files[name]
		if !ok {
			return Packed{}, fmt.Errorf("clustersetup: missing packaged file %q", name)
		}
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR, Typeflag: tar.TypeReg}); err != nil {
			return Packed{}, err
		}
		if _, err := w.Write(data); err != nil {
			return Packed{}, err
		}
	}
	if err := w.Close(); err != nil {
		return Packed{}, err
	}
	return pack(ArtifactTypeFiles, Blob{MediaType: MediaEmptyConfig, Data: []byte("{}")}, Blob{MediaType: MediaTarLayer, Data: buf.Bytes()})
}
