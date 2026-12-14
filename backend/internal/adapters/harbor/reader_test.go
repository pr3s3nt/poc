package harbor

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orchestrator/internal/application/clustersetup"
)

func TestReaderUsesTokenFlowAndCA(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	var host string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/service/token":
			user, pass, ok := r.BasicAuth()
			if !ok || user != "robot$p" || pass != "pw" || !strings.HasPrefix(r.URL.Query().Get("scope"), "repository:platform/argoproj/") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"token":"t1"}`))
		case r.Header.Get("Authorization") != "Bearer t1":
			w.Header().Set("WWW-Authenticate", `Bearer realm="https://`+host+`/service/token",service="harbor-registry"`)
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodHead && r.URL.Path == "/v2/platform/argoproj/argocd/manifests/"+digest:
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	host = strings.TrimPrefix(srv.URL, "https://")
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	access := clustersetup.RegistryAccess{Host: host, Project: "platform", CAPEM: ca, Username: "robot$p", Password: "pw"}
	r := &Reader{}
	ok, err := r.Has(context.Background(), access, clustersetup.Artifact{Upstream: "quay.io/argoproj/argocd", Tag: "v1", Digest: digest})
	if err != nil || !ok {
		t.Fatal("mirrored artifact not found", err)
	}
	ok, err = r.Has(context.Background(), access, clustersetup.Artifact{Upstream: "quay.io/argoproj/other", Tag: "v1", Digest: digest})
	if err != nil || ok {
		t.Fatal("absent artifact reported", err)
	}
	access.CAPEM = ""
	if _, err = r.Has(context.Background(), access, clustersetup.Artifact{Upstream: "quay.io/argoproj/argocd", Tag: "v1", Digest: digest}); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
}

func TestReaderRejectsForeignTokenRealm(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="https://evil.example/token",service="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	access := clustersetup.RegistryAccess{Host: strings.TrimPrefix(srv.URL, "https://"), Project: "platform", CAPEM: ca, Username: "u", Password: "secret"}
	if _, err := (&Reader{}).Has(context.Background(), access, clustersetup.Artifact{Upstream: "quay.io/a/b", Digest: "sha256:" + strings.Repeat("b", 64)}); err == nil {
		t.Fatal("credentials sent to a foreign realm")
	}
}

func TestReaderChecksChartTagNamesPinnedDigest(t *testing.T) {
	digest := "sha256:" + strings.Repeat("c", 64)
	tagDigest := digest
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/platform/charts/traefik/manifests/" + digest:
			w.WriteHeader(http.StatusOK)
		case "/v2/platform/charts/traefik/manifests/43.1.0":
			w.Header().Set("Docker-Content-Digest", tagDigest)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	access := clustersetup.RegistryAccess{Host: strings.TrimPrefix(srv.URL, "https://"), Project: "platform", CAPEM: ca}
	chart := clustersetup.Artifact{Kind: clustersetup.ArtifactChart, Upstream: "charts/traefik", Tag: "43.1.0", Digest: digest}
	if ok, err := (&Reader{}).Has(context.Background(), access, chart); err != nil || !ok {
		t.Fatal("pinned chart not found", err)
	}
	// Argo CD resolves the tag: a re-pushed tag is not the pinned chart.
	tagDigest = "sha256:" + strings.Repeat("d", 64)
	if ok, err := (&Reader{}).Has(context.Background(), access, chart); err != nil || ok {
		t.Fatal("moved chart tag accepted", err)
	}
}
