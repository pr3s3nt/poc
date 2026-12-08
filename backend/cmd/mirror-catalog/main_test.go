package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"orchestrator/internal/application/clustersetup"
)

// memRegistry is a minimal OCI distribution registry with Bearer auth.
type memRegistry struct {
	mu        sync.Mutex
	blobs     map[string][]byte
	manifests map[string][]byte // repo@ref
	types     map[string]string
	uploads   int
	auth      bool
}

func newMemRegistry(auth bool) *memRegistry {
	return &memRegistry{blobs: map[string][]byte{}, manifests: map[string][]byte{}, types: map[string]string{}, auth: auth}
}

func (m *memRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.URL.Path == "/token" {
		if u, p, ok := r.BasicAuth(); !ok || u != "pusher" || p != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
		return
	}
	if m.auth && r.Header.Get("Authorization") != "Bearer tok" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="https://`+r.Host+`/token",service="harbor"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v2/")
	switch {
	case strings.HasSuffix(path, "/blobs/uploads/") && r.Method == http.MethodPost:
		w.Header().Set("Location", "/v2/"+path+"session")
		w.WriteHeader(http.StatusAccepted)
	case strings.Contains(path, "/blobs/uploads/") && r.Method == http.MethodPut:
		data, _ := io.ReadAll(r.Body)
		d := r.URL.Query().Get("digest")
		if digestOf(data) != d {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		m.blobs[d] = data
		m.uploads++
		w.WriteHeader(http.StatusCreated)
	case strings.Contains(path, "/blobs/"):
		d := path[strings.LastIndex(path, "/")+1:]
		data, ok := m.blobs[d]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	case strings.Contains(path, "/manifests/"):
		repo, ref, _ := strings.Cut(path, "/manifests/")
		key := repo + "@" + ref
		if r.Method == http.MethodPut {
			data, _ := io.ReadAll(r.Body)
			m.manifests[key] = data
			m.manifests[repo+"@"+digestOf(data)] = data
			m.types[key] = r.Header.Get("Content-Type")
			w.Header().Set("Docker-Content-Digest", digestOf(data))
			w.WriteHeader(http.StatusCreated)
			return
		}
		data, ok := m.manifests[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Docker-Content-Digest", digestOf(data))
		w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (m *memRegistry) putImage(repo, tag string) string {
	layer := []byte("layer-bytes")
	config := []byte(`{"architecture":"amd64"}`)
	m.blobs[digestOf(layer)], m.blobs[digestOf(config)] = layer, config
	man, _ := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
		"config": map[string]any{"digest": digestOf(config), "size": len(config)},
		"layers": []any{map[string]any{"digest": digestOf(layer), "size": len(layer), "mediaType": "application/vnd.oci.image.layer.v1.tar+gzip"}}})
	m.manifests[repo+"@"+digestOf(man)] = man
	index, _ := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": "application/vnd.oci.image.index.v1+json",
		"manifests": []any{map[string]any{"digest": digestOf(man), "mediaType": "application/vnd.oci.image.manifest.v1+json"}}})
	m.manifests[repo+"@"+digestOf(index)] = index
	m.manifests[repo+"@"+tag] = index
	return digestOf(index)
}

func newMirror(up, dst *httptest.Server) *mirror {
	return &mirror{upstream: http.DefaultClient, internal: dst.Client(), out: io.Discard, scheme: "https", password: "pw",
		opts:           options{registry: strings.TrimPrefix(dst.URL, "https://"), project: "platform", username: "pusher"},
		upstreamScheme: "http", upstreamHost: func(string) string { return strings.TrimPrefix(up.URL, "http://") }}
}

func sha(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

func TestMirrorCopiesImageIndexByDigestAndIsIdempotent(t *testing.T) {
	upReg, dstReg := newMemRegistry(false), newMemRegistry(true)
	up, dst := httptest.NewServer(upReg), httptest.NewTLSServer(dstReg)
	defer up.Close()
	defer dst.Close()
	digest := upReg.putImage("library/traefik", "v3.8.0")
	m := newMirror(up, dst)
	a := clustersetup.Artifact{Kind: clustersetup.ArtifactImage, Upstream: "docker.io/library/traefik", Tag: "v3.8.0", Digest: digest}
	ctx := context.Background()
	if ok, err := m.artifact(ctx, a); err != nil || !ok {
		t.Fatalf("mirror: %v", err)
	}
	if !bytes.Equal(dstReg.manifests["platform/library/traefik@v3.8.0"], upReg.manifests["library/traefik@"+digest]) || len(dstReg.blobs) != 2 {
		t.Fatalf("index, child manifest and blobs not copied: %d blobs", len(dstReg.blobs))
	}
	uploads := dstReg.uploads
	if ok, err := m.artifact(ctx, a); err != nil || !ok || dstReg.uploads != uploads {
		t.Fatal("second run must find the artifact present and upload nothing")
	}
	// A wrong pin never reaches the registry.
	bad := a
	bad.Tag, bad.Digest = "v9", "sha256:"+strings.Repeat("0", 64)
	if _, err := m.artifact(ctx, bad); err == nil {
		t.Fatal("unknown digest must fail")
	}
}

func TestMirrorPackagesChartToThePinnedDigest(t *testing.T) {
	upReg, dstReg := newMemRegistry(false), newMemRegistry(true)
	up, dst := httptest.NewServer(upReg), httptest.NewTLSServer(dstReg)
	defer up.Close()
	defer dst.Close()
	chart := []byte("fake-chart-tgz")
	files := http.NewServeMux()
	files.HandleFunc("/traefik-43.1.0.tgz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(chart) })
	src := httptest.NewServer(files)
	defer src.Close()
	m := newMirror(up, dst)
	packed, _ := clustersetup.PackChart("traefik", "43.1.0", chart)
	a := clustersetup.Artifact{Kind: clustersetup.ArtifactChart, Upstream: "charts/traefik", Tag: "43.1.0", Digest: packed.Digest(),
		Source: src.URL + "/traefik-43.1.0.tgz", SourceSHA256: sha(chart)}
	ctx := context.Background()
	if ok, err := m.artifact(ctx, a); err != nil || !ok {
		t.Fatalf("mirror chart: %v", err)
	}
	if digestOf(dstReg.manifests["platform/charts/traefik@43.1.0"]) != packed.Digest() {
		t.Fatal("pushed chart digest differs from the pin")
	}
	tampered := a
	tampered.Tag, tampered.SourceSHA256 = "43.1.1", sha([]byte("other"))
	if _, err := m.artifact(ctx, tampered); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("checksum mismatch must fail: %v", err)
	}
	m.opts.dryRun = true
	missing := a
	missing.Tag = "0.0.1"
	if ok, err := m.artifact(ctx, missing); err != nil || ok {
		t.Fatal("dry run must report a missing artifact without pushing")
	}
}

func TestRunRejectsInvalidRegistry(t *testing.T) {
	if err := run(context.Background(), options{registry: "bad host", project: "p"}, io.Discard); err == nil {
		t.Fatal("invalid registry accepted")
	}
}
