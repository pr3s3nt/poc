// mirror-catalog copies the pinned platform catalog (ADR-044 §2) into the
// internal Harbor project: images by digest, charts and manifest files from
// their release URLs, checked by SHA-256 and packaged deterministically so
// every pushed digest equals the catalog pin. Run it, from the same release
// as the Console, on a machine with Internet access and push access.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"orchestrator/internal/application/clustersetup"
)

type options struct {
	registry     string
	project      string
	username     string
	passwordFile string
	caFile       string
	dryRun       bool
}

func main() {
	var o options
	flag.StringVar(&o.registry, "registry", "", "internal registry host[:port]")
	flag.StringVar(&o.project, "project", "", "Harbor project")
	flag.StringVar(&o.username, "username", "", "account with push access to the project")
	flag.StringVar(&o.passwordFile, "password-file", "", "file holding the account password")
	flag.StringVar(&o.caFile, "ca-file", "", "optional PEM CA bundle of the internal registry")
	flag.BoolVar(&o.dryRun, "dry-run", false, "only report which artifacts are missing")
	flag.Parse()
	if err := run(context.Background(), o, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mirror-catalog:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o options, out io.Writer) error {
	if !clustersetup.ValidRegistry(clustersetup.Registry{Host: o.registry, Project: o.project}) {
		return errors.New("specify a valid -registry and -project")
	}
	password := ""
	if o.passwordFile != "" {
		raw, err := os.ReadFile(o.passwordFile)
		if err != nil {
			return errors.New("cannot read -password-file")
		}
		password = strings.TrimSpace(string(raw))
	}
	internal, err := httpClient(o.caFile)
	if err != nil {
		return err
	}
	m := &mirror{upstream: &http.Client{Timeout: 30 * time.Minute}, internal: internal, opts: o, password: password, out: out, scheme: "https"}
	fmt.Fprintf(out, "catalog %s → %s/%s\n", clustersetup.CatalogVersion, o.registry, o.project)
	missing := 0
	for _, a := range clustersetup.MirrorList() {
		done, err := m.artifact(ctx, a)
		if err != nil {
			return fmt.Errorf("%s %s: %w", a.Kind, a.UpstreamReference(), err)
		}
		if !done {
			missing++
		}
	}
	if o.dryRun && missing > 0 {
		return fmt.Errorf("%d artifacts are missing", missing)
	}
	return nil
}

func httpClient(caFile string) (*http.Client, error) {
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil || !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("cannot read a PEM certificate from -ca-file")
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return &http.Client{Transport: transport, Timeout: 30 * time.Minute}, nil
}

type mirror struct {
	upstream *http.Client
	internal *http.Client
	opts     options
	password string
	out      io.Writer
	scheme   string
	// upstreamScheme and upstreamHost override registry resolution in tests.
	upstreamScheme string
	upstreamHost   func(string) string
}

func (m *mirror) dest(path string) *repo {
	return &repo{client: m.internal, scheme: m.scheme, host: m.opts.registry, path: m.opts.project + "/" + path,
		username: m.opts.username, password: m.password, push: true}
}

// artifact mirrors one artifact; it reports whether it is present afterwards.
func (m *mirror) artifact(ctx context.Context, a clustersetup.Artifact) (bool, error) {
	dst := m.dest(a.Path())
	if digest, err := dst.headManifest(ctx, a.Tag); err == nil && digest == a.Digest {
		if have, err := dst.headManifest(ctx, a.Digest); err == nil && have != "" {
			fmt.Fprintf(m.out, "present  %s:%s\n", a.Path(), a.Tag)
			return true, nil
		}
	} else if err != nil {
		return false, err
	}
	if m.opts.dryRun {
		fmt.Fprintf(m.out, "missing  %s:%s\n", a.Path(), a.Tag)
		return false, nil
	}
	var err error
	switch a.Kind {
	case clustersetup.ArtifactImage:
		err = m.copyImage(ctx, a, dst)
	case clustersetup.ArtifactChart, clustersetup.ArtifactFiles:
		err = m.pushPackaged(ctx, a, dst)
	default:
		err = fmt.Errorf("unknown artifact kind %q", a.Kind)
	}
	if err != nil {
		return false, err
	}
	fmt.Fprintf(m.out, "mirrored %s:%s %s\n", a.Path(), a.Tag, a.Digest)
	return true, nil
}

// upstreamRepo resolves an upstream image repository; docker.io serves from
// registry-1.docker.io.
func (m *mirror) upstreamRepo(upstream string) *repo {
	host, path, _ := strings.Cut(upstream, "/")
	if host == "docker.io" {
		host = "registry-1.docker.io"
	}
	scheme := "https"
	if m.upstreamHost != nil {
		host, scheme = m.upstreamHost(host), m.upstreamScheme
	}
	return &repo{client: m.upstream, scheme: scheme, host: host, path: path}
}

func (m *mirror) copyImage(ctx context.Context, a clustersetup.Artifact, dst *repo) error {
	src := m.upstreamRepo(a.Upstream)
	if err := m.copyManifest(ctx, src, dst, a.Digest, 0); err != nil {
		return err
	}
	data, mediaType, err := src.getManifest(ctx, a.Digest)
	if err != nil {
		return err
	}
	return dst.putManifest(ctx, a.Tag, mediaType, data)
}

type ociManifest struct {
	MediaType string `json:"mediaType"`
	Manifests []struct {
		Digest string `json:"digest"`
	} `json:"manifests"`
	Config *struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"config"`
	Layers []struct {
		Digest    string `json:"digest"`
		Size      int64  `json:"size"`
		MediaType string `json:"mediaType"`
	} `json:"layers"`
}

// copyManifest copies an index or manifest by digest with every child.
func (m *mirror) copyManifest(ctx context.Context, src, dst *repo, digest string, depth int) error {
	if depth > 2 {
		return errors.New("nested index too deep")
	}
	data, mediaType, err := src.getManifest(ctx, digest)
	if err != nil {
		return err
	}
	var man ociManifest
	if err := json.Unmarshal(data, &man); err != nil {
		return errors.New("cannot decode manifest")
	}
	for _, child := range man.Manifests {
		if err := m.copyManifest(ctx, src, dst, child.Digest, depth+1); err != nil {
			return err
		}
	}
	type blob struct {
		digest string
		size   int64
	}
	var blobs []blob
	if man.Config != nil {
		blobs = append(blobs, blob{man.Config.Digest, man.Config.Size})
	}
	for _, l := range man.Layers {
		if strings.Contains(l.MediaType, "foreign") {
			continue
		}
		blobs = append(blobs, blob{l.Digest, l.Size})
	}
	for _, b := range blobs {
		if err := m.copyBlob(ctx, src, dst, b.digest, b.size); err != nil {
			return err
		}
	}
	return dst.putManifest(ctx, digest, mediaType, data)
}

// copyBlob stages an upstream blob in a private temporary file, checks its
// digest, then uploads it.
func (m *mirror) copyBlob(ctx context.Context, src, dst *repo, digest string, size int64) error {
	if ok, err := dst.hasBlob(ctx, digest); err != nil || ok {
		return err
	}
	body, err := src.getBlob(ctx, digest)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "mirror-blob-*")
	if err != nil {
		body.Close()
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := newDigester()
	n, err := io.Copy(io.MultiWriter(f, h), body)
	body.Close()
	if err != nil {
		return err
	}
	if h.digest() != digest || (size > 0 && n != size) {
		return fmt.Errorf("blob %s: content does not match its digest", digest)
	}
	return dst.putBlob(ctx, digest, n, func() io.Reader {
		_, _ = f.Seek(0, io.SeekStart)
		return f
	})
}

// pushPackaged downloads a release file, checks its SHA-256, packages it and
// pushes the artifact when its digest equals the catalog pin.
func (m *mirror) pushPackaged(ctx context.Context, a clustersetup.Artifact, dst *repo) error {
	data, err := m.download(ctx, a.Source)
	if err != nil {
		return err
	}
	if sum := digestOf(data); sum != "sha256:"+a.SourceSHA256 {
		return fmt.Errorf("%s: SHA-256 %s does not match the catalog", a.Source, sum)
	}
	var packed clustersetup.Packed
	if a.Kind == clustersetup.ArtifactChart {
		name := strings.TrimPrefix(a.Upstream, "charts/")
		packed, err = clustersetup.PackChart(name, a.Tag, data)
	} else {
		packed, err = clustersetup.PackFiles(map[string][]byte{a.File: data}, []string{a.File})
	}
	if err != nil {
		return err
	}
	if packed.Digest() != a.Digest {
		return fmt.Errorf("packaged digest %s does not match the catalog", packed.Digest())
	}
	for _, b := range append([]clustersetup.Blob{packed.Config}, packed.Layers...) {
		if ok, err := dst.hasBlob(ctx, b.Digest()); err != nil {
			return err
		} else if !ok {
			data := b.Data
			if err := dst.putBlob(ctx, b.Digest(), int64(len(data)), func() io.Reader { return strings.NewReader(string(data)) }); err != nil {
				return err
			}
		}
	}
	return dst.putManifest(ctx, a.Tag, clustersetup.MediaManifest, packed.Manifest)
}

func (m *mirror) download(ctx context.Context, source string) ([]byte, error) {
	if !strings.HasPrefix(source, "https://") && m.upstreamHost == nil {
		return nil, errors.New("source must use HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.upstream.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", source, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}
