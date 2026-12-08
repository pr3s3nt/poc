// Package harbor reads the internal OCI registry (Harbor) for UC-19: it only
// checks that catalog artifacts were mirrored. Credentials are never logged
// or returned.
package harbor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"orchestrator/internal/application/clustersetup"
)

// Reader implements clustersetup.RegistryReader with the OCI distribution API.
type Reader struct {
	// Timeout bounds one check; default 15 seconds.
	Timeout time.Duration
	// Transport overrides the HTTP transport (tests).
	Transport http.RoundTripper
}

var _ clustersetup.RegistryReader = (*Reader)(nil)

var manifestTypes = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

func (r *Reader) client(access clustersetup.RegistryAccess) (*http.Client, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if r.Transport != nil {
		return &http.Client{Transport: r.Transport, Timeout: timeout}, nil
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if strings.TrimSpace(access.CAPEM) != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(access.CAPEM)) {
			return nil, errors.New("harbor: invalid CA bundle")
		}
		cfg.RootCAs = pool
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = cfg
	transport.Proxy = nil
	return &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

// Has reports whether the artifact exists by digest in the internal project.
func (r *Reader) Has(ctx context.Context, access clustersetup.RegistryAccess, a clustersetup.Artifact) (bool, error) {
	if !clustersetup.ValidRegistry(clustersetup.Registry{Host: access.Host, Project: access.Project}) || !strings.HasPrefix(a.Digest, "sha256:") {
		return false, errors.New("harbor: invalid reference")
	}
	client, err := r.client(access)
	if err != nil {
		return false, err
	}
	repository := access.Project + "/" + a.Path()
	target := "https://" + access.Host + "/v2/" + repository + "/manifests/" + a.Digest
	status, challenge, err := head(ctx, client, target, "")
	if err != nil {
		return false, err
	}
	if status == http.StatusUnauthorized {
		token, err := bearerToken(ctx, client, challenge, repository, access)
		if err != nil {
			return false, err
		}
		if status, _, err = head(ctx, client, target, "Bearer "+token); err != nil {
			return false, err
		}
	}
	switch status {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		// Harbor answers 401/403 for an absent repository the robot may not see.
		return false, nil
	default:
		return false, fmt.Errorf("harbor: unexpected status %d", status)
	}
}

func head(ctx context.Context, client *http.Client, target, authorization string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return 0, "", errors.New("harbor: invalid request")
	}
	req.Header.Set("Accept", manifestTypes)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", errors.New("harbor: registry unreachable")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("WWW-Authenticate"), nil
}

// bearerToken runs the registry token flow named by a Bearer challenge. The
// realm must be on the configured registry host.
func bearerToken(ctx context.Context, client *http.Client, challenge, repository string, access clustersetup.RegistryAccess) (string, error) {
	scheme, params, ok := strings.Cut(challenge, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", errors.New("harbor: unsupported authentication challenge")
	}
	values := map[string]string{}
	for _, part := range strings.Split(params, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			values[strings.ToLower(k)] = strings.Trim(v, `"`)
		}
	}
	realm, err := url.Parse(values["realm"])
	if err != nil || realm.Scheme != "https" || !strings.EqualFold(realm.Host, access.Host) {
		return "", errors.New("harbor: token realm is not the configured registry")
	}
	q := realm.Query()
	if values["service"] != "" {
		q.Set("service", values["service"])
	}
	q.Set("scope", "repository:"+repository+":pull")
	realm.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realm.String(), nil)
	if err != nil {
		return "", errors.New("harbor: invalid token request")
	}
	if access.Username != "" {
		req.SetBasicAuth(access.Username, access.Password)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("harbor: token service unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("harbor: token service status %d", resp.StatusCode)
	}
	var body struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", errors.New("harbor: invalid token response")
	}
	if body.Token != "" {
		return body.Token, nil
	}
	if body.AccessToken != "" {
		return body.AccessToken, nil
	}
	return "", errors.New("harbor: empty token")
}
