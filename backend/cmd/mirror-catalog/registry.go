package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"strings"
)

var manifestAccept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

// repo is one repository on one registry with its own token cache.
type repo struct {
	client   *http.Client
	scheme   string
	host     string
	path     string
	username string
	password string
	push     bool
	token    string
}

func (r *repo) url(kind, ref string) string {
	return r.scheme + "://" + r.host + "/v2/" + r.path + "/" + kind + "/" + ref
}

// do sends one request, answering a Bearer challenge once.
func (r *repo) do(ctx context.Context, method, target string, header http.Header, body func() io.Reader, size int64) (*http.Response, error) {
	send := func() (*http.Response, error) {
		var b io.Reader
		if body != nil {
			b = body()
		}
		req, err := http.NewRequestWithContext(ctx, method, target, b)
		if err != nil {
			return nil, err
		}
		for k, v := range header {
			req.Header[k] = v
		}
		if size >= 0 && body != nil {
			req.ContentLength = size
		}
		if r.token != "" {
			req.Header.Set("Authorization", "Bearer "+r.token)
		}
		return r.client.Do(req)
	}
	resp, err := send()
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	drain(resp)
	if err := r.authenticate(ctx, challenge); err != nil {
		return nil, err
	}
	return send()
}

func (r *repo) authenticate(ctx context.Context, challenge string) error {
	scheme, rest, _ := strings.Cut(challenge, " ")
	if strings.EqualFold(scheme, "Basic") {
		return errors.New("registry requires basic authentication, which is not supported")
	}
	if !strings.EqualFold(scheme, "Bearer") {
		return fmt.Errorf("unsupported authentication challenge %q", scheme)
	}
	params := map[string]string{}
	for _, part := range strings.Split(rest, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			params[strings.ToLower(k)] = strings.Trim(v, `"`)
		}
	}
	realm, err := url.Parse(params["realm"])
	if err != nil || realm.Scheme != "https" && !(realm.Scheme == "http" && r.scheme == "http") {
		return errors.New("invalid token realm")
	}
	// Credentials go only to a realm on the registry host itself.
	if r.username != "" && realm.Hostname() != strings.Split(r.host, ":")[0] {
		return errors.New("token realm is not on the registry host")
	}
	action := "pull"
	if r.push {
		action = "pull,push"
	}
	q := realm.Query()
	if params["service"] != "" {
		q.Set("service", params["service"])
	}
	q.Set("scope", "repository:"+r.path+":"+action)
	realm.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realm.String(), nil)
	if err != nil {
		return err
	}
	if r.username != "" {
		req.SetBasicAuth(r.username, r.password)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("token service status %d", resp.StatusCode)
	}
	var tok struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tok); err != nil {
		return err
	}
	r.token = tok.Token
	if r.token == "" {
		r.token = tok.AccessToken
	}
	if r.token == "" {
		return errors.New("empty registry token")
	}
	return nil
}

// errorText is the start of a registry error body, for the operator.
func errorText(resp *http.Response) string {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	resp.Body.Close()
	return strings.TrimSpace(string(b))
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
}

// getManifest returns a manifest by reference and its media type, checking
// the digest when ref is one.
func (r *repo) getManifest(ctx context.Context, ref string) ([]byte, string, error) {
	resp, err := r.do(ctx, http.MethodGet, r.url("manifests", ref), http.Header{"Accept": {manifestAccept}}, nil, -1)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("manifest %s@%s: status %d", r.path, ref, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, "", err
	}
	if strings.HasPrefix(ref, "sha256:") && digestOf(data) != ref {
		return nil, "", fmt.Errorf("manifest %s@%s: digest mismatch", r.path, ref)
	}
	mediaType := resp.Header.Get("Content-Type")
	var probe struct {
		MediaType string `json:"mediaType"`
	}
	if json.Unmarshal(data, &probe) == nil && probe.MediaType != "" {
		mediaType = probe.MediaType
	}
	return data, mediaType, nil
}

// headManifest returns the digest a reference names, or "" when absent.
func (r *repo) headManifest(ctx context.Context, ref string) (string, error) {
	resp, err := r.do(ctx, http.MethodHead, r.url("manifests", ref), http.Header{"Accept": {manifestAccept}}, nil, -1)
	if err != nil {
		return "", err
	}
	drain(resp)
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Header.Get("Docker-Content-Digest"), nil
	case http.StatusNotFound:
		return "", nil
	default:
		return "", fmt.Errorf("manifest %s@%s: status %d", r.path, ref, resp.StatusCode)
	}
}

func (r *repo) putManifest(ctx context.Context, ref, mediaType string, data []byte) error {
	resp, err := r.do(ctx, http.MethodPut, r.url("manifests", ref), http.Header{"Content-Type": {mediaType}},
		func() io.Reader { return bytes.NewReader(data) }, int64(len(data)))
	if err != nil {
		return err
	}
	drain(resp)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("put manifest %s:%s: status %d", r.path, ref, resp.StatusCode)
	}
	if got := resp.Header.Get("Docker-Content-Digest"); got != "" && got != digestOf(data) {
		return fmt.Errorf("put manifest %s:%s: registry stored %s", r.path, ref, got)
	}
	return nil
}

func (r *repo) hasBlob(ctx context.Context, digest string) (bool, error) {
	resp, err := r.do(ctx, http.MethodHead, r.url("blobs", digest), nil, nil, -1)
	if err != nil {
		return false, err
	}
	drain(resp)
	return resp.StatusCode == http.StatusOK, nil
}

// putBlob uploads one blob monolithically; the registry verifies the digest.
func (r *repo) putBlob(ctx context.Context, digest string, size int64, body func() io.Reader) error {
	resp, err := r.do(ctx, http.MethodPost, r.scheme+"://"+r.host+"/v2/"+r.path+"/blobs/uploads/", nil, nil, -1)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("start upload %s: status %d: %s", r.path, resp.StatusCode, errorText(resp))
	}
	drain(resp)
	loc, err := resp.Location()
	if err != nil {
		return fmt.Errorf("start upload %s: no location", r.path)
	}
	q := loc.Query()
	q.Set("digest", digest)
	loc.RawQuery = q.Encode()
	resp, err = r.do(ctx, http.MethodPut, loc.String(), http.Header{"Content-Type": {"application/octet-stream"}}, body, size)
	if err != nil {
		return err
	}
	drain(resp)
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("upload %s %s: status %d", r.path, digest, resp.StatusCode)
	}
	return nil
}

// getBlob opens an upstream blob; redirects to storage drop the token.
func (r *repo) getBlob(ctx context.Context, digest string) (io.ReadCloser, error) {
	resp, err := r.do(ctx, http.MethodGet, r.url("blobs", digest), nil, nil, -1)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		drain(resp)
		return nil, fmt.Errorf("blob %s@%s: status %d", r.path, digest, resp.StatusCode)
	}
	return resp.Body, nil
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

type digester struct{ h hash.Hash }

func newDigester() *digester                    { return &digester{h: sha256.New()} }
func (d *digester) Write(p []byte) (int, error) { return d.h.Write(p) }
func (d *digester) digest() string              { return "sha256:" + hex.EncodeToString(d.h.Sum(nil)) }
