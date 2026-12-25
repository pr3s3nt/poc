package configuration

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"

	domain "orchestrator/internal/domain/configuration"
	"orchestrator/internal/domain/deployment"
	"orchestrator/internal/domain/environment"
)

func testCA(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	template := &x509.Certificate{SerialNumber: serial}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func (f *fixture) onCluster(ca string) {
	f.svc.SetClusterAuthority(func(context.Context, string, string) (string, error) { return ca, nil })
}

func (f *fixture) selected(t *testing.T) string {
	t.Helper()
	env, err := f.st.GetEnvironment(context.Background(), appKey, "staging")
	if err != nil {
		t.Fatal(err)
	}
	return env.SecretStoreKey
}

func TestFirstSecretSelectsTheStoreOfTheCluster(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	staging, production := testCA(t), testCA(t)
	f.registry.ServeCluster("vault-a", production)
	f.registry.ServeCluster("vault-b", staging)
	f.onCluster("\n" + staging)
	view, err := f.svc.Put(ctx, appKey, "staging", "TOKEN", domain.Secret, "value", 0)
	if err != nil || view.SecretStoreKey != "vault-b" || view.Keys[0].StoreKey != "vault-b" {
		t.Fatalf("view %+v err %v", view, err)
	}
}

func TestUndecidedClusterNeverGuessesBetweenStores(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.registry.ServeCluster("vault-a", testCA(t))
	f.registry.ServeCluster("vault-b", testCA(t))
	for _, cluster := range []string{"", testCA(t)} {
		f.onCluster(cluster)
		if _, err := f.svc.Put(ctx, appKey, "staging", "TOKEN", domain.Secret, "value", 0); !errors.Is(err, ErrNoStore) {
			t.Fatalf("got %v", err)
		}
	}
	// The one store without a CA serves the cluster Vault runs in.
	f.registry.ServeCluster("vault-a", "")
	if view, err := f.svc.Put(ctx, appKey, "staging", "TOKEN", domain.Secret, "value", 0); err != nil || view.SecretStoreKey != "vault-a" {
		t.Fatalf("view %+v err %v", view, err)
	}
}

func TestPreviewCorrectsAWrongStoreOnlyWithoutRunningWorkloads(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	cluster := testCA(t)
	f.registry.ServeCluster("vault-a", testCA(t))
	f.registry.ServeCluster("vault-b", cluster)
	f.selectStore(t, "staging", "vault-a")
	if _, err := f.svc.Put(ctx, appKey, "staging", "TOKEN", domain.Secret, "value", 0); err != nil {
		t.Fatal(err)
	}
	f.onCluster(cluster)
	instance := deployment.WorkloadInstance{EnvironmentKey: appKey + "/staging", WorkloadID: "web", Status: deployment.InstanceReady}
	if err := f.st.UpsertWorkloadInstance(ctx, instance); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnsureForPreview(ctx, appKey, "staging", false); err != nil || f.selected(t) != "vault-a" {
		t.Fatalf("running workload: %s %v", f.selected(t), err)
	}
	instance.Status = deployment.InstanceRemoved
	if err := f.st.UpsertWorkloadInstance(ctx, instance); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnsureForPreview(ctx, appKey, "staging", false); err != nil || f.selected(t) != "vault-b" {
		t.Fatalf("no workload: %s %v", f.selected(t), err)
	}
	view, err := f.svc.List(ctx, appKey, "staging")
	if err != nil || view.Keys[0].StoreKey != "vault-b" {
		t.Fatalf("the secret must move with the store: %+v %v", view, err)
	}
}

func TestPreviewSelectsAStoreOnlyWhenAWorkloadReadsResources(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	cluster := testCA(t)
	f.registry.ServeCluster("vault-b", cluster)
	f.onCluster(cluster)
	if err := f.svc.EnsureForPreview(ctx, appKey, "staging", false); err != nil || f.selected(t) != "" {
		t.Fatalf("nothing needs a store: %q %v", f.selected(t), err)
	}
	draft := environment.WorkloadDraft{ApplicationKey: appKey, EnvironmentKey: "staging", WorkloadID: "web", State: environment.DraftUpsert,
		Workload: map[string]any{"containers": map[string]any{"main": map[string]any{"variables": map[string]any{"DB": "${resources.db.password}"}}}}}
	if err := f.st.SaveWorkloadDraft(ctx, 0, draft); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnsureForPreview(ctx, appKey, "staging", false); err != nil || f.selected(t) != "vault-b" {
		t.Fatalf("got %q %v", f.selected(t), err)
	}
}

func TestPromotionPreviewSelectsAStoreWithoutDrafts(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	cluster := testCA(t)
	f.registry.ServeCluster("vault-b", cluster)
	f.onCluster(cluster)
	if err := f.svc.EnsureForPreview(ctx, appKey, "staging", true); err != nil || f.selected(t) != "vault-b" {
		t.Fatalf("got %q %v", f.selected(t), err)
	}
	other := newFixture(t)
	other.onCluster("")
	if err := other.svc.EnsureForPreview(ctx, appKey, "staging", true); err != nil || other.selected(t) != "" {
		t.Fatalf("an undecided cluster stays unselected: %q %v", other.selected(t), err)
	}
}

func TestKubeconfigCAUsesTheCurrentContext(t *testing.T) {
	want := testCA(t)
	encode := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	raw := "current-context: b\ncontexts:\n- {name: a, context: {cluster: one}}\n- {name: b, context: {cluster: two}}\nclusters:\n- {name: one, cluster: {certificate-authority-data: " + encode(testCA(t)) + "}}\n- {name: two, cluster: {certificate-authority-data: " + encode(want) + "}}\n"
	if kubeconfigCA([]byte(raw)) != want || kubeconfigCA([]byte("{")) != "" {
		t.Fatal("wrong cluster CA")
	}
}
