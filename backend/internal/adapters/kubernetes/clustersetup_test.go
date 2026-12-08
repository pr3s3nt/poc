package kubernetes

import (
	"testing"

	"orchestrator/internal/ports/persistence"
)

func TestClusterSetupResourcePaths(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"apps/v1", "Deployment"}:                 "deployments.v1.apps",
		{"v1", "Namespace"}:                       "namespaces",
		{"argoproj.io/v1alpha1", "Application"}:   "applications.v1alpha1.argoproj.io",
		{"networking.k8s.io/v1", "NetworkPolicy"}: "networkpolicies.v1.networking.k8s.io",
	} {
		if got, err := resourceArg(in[0], in[1]); err != nil || got != want {
			t.Errorf("%v -> %q %v", in, got, err)
		}
	}
	if _, err := resourceArg("v1; rm", "Secret"); err == nil {
		t.Error("invalid apiVersion accepted")
	}
	for o, want := range map[persistence.ClusterObject]string{
		{APIVersion: "v1", Kind: "Secret", Namespace: "argocd", Name: "a"}:                               "/api/v1/namespaces/argocd/secrets/a",
		{APIVersion: "apiextensions.k8s.io/v1", Kind: "CustomResourceDefinition", Name: "x.argoproj.io"}: "/apis/apiextensions.k8s.io/v1/customresourcedefinitions/x.argoproj.io",
		{APIVersion: "rbac.authorization.k8s.io/v1", Kind: "ClusterRoleBinding", Name: "b"}:              "/apis/rbac.authorization.k8s.io/v1/clusterrolebindings/b",
	} {
		if got, err := apiPath(o); err != nil || got != want {
			t.Errorf("%v -> %q %v", o, got, err)
		}
	}
	if _, err := apiPath(persistence.ClusterObject{APIVersion: "v1", Kind: "Pod", Name: "p"}); err == nil {
		t.Error("unsupported kind accepted")
	}
	if _, err := apiPath(persistence.ClusterObject{APIVersion: "v1", Kind: "Secret", Namespace: "a/../b", Name: "p"}); err == nil {
		t.Error("path traversal accepted")
	}
}

func TestClusterSetupDecodeAndKubeconfig(t *testing.T) {
	out := []byte(`{"apiVersion":"v1","kind":"List","items":[{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"argocd","uid":"u1"}}]}`)
	if got := decodeApplied(out); len(got) != 1 || got[0].UID != "u1" || got[0].Name != "argocd" {
		t.Fatalf("decode: %+v", got)
	}
	single := []byte(`{"apiVersion":"v1","kind":"Secret","metadata":{"name":"s","namespace":"n","uid":"u2"}}`)
	if got := decodeApplied(single); len(got) != 1 || got[0].Namespace != "n" {
		t.Fatalf("decode single: %+v", got)
	}
	doc := []byte(`apiVersion: v1
kind: Config
current-context: a
contexts:
- name: a
  context: {cluster: c1, user: u}
- name: b
  context: {cluster: c2, user: u}
clusters:
- name: c1
  cluster: {server: "https://127.0.0.1:1", tls-server-name: kubernetes}
- name: c2
  cluster: {server: "https://h:2", proxy-url: "http://proxy:3"}
`)
	server, name, err := kubeconfigServer(doc, "")
	if err != nil || server != "https://127.0.0.1:1" || name != "kubernetes" {
		t.Fatal(server, name, err)
	}
	if _, _, err := kubeconfigServer(doc, "b"); err == nil {
		t.Fatal("proxied server accepted")
	}
}
