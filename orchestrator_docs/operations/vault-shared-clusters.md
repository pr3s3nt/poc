---
id: OPS-VAULT-SHARED-CLUSTERS
artifact: operations-runbook
status: current
last_reviewed: 2026-12-16
related: [ADR-008, ADR-012, ADR-045, UC-12-SPEC, UC-19-SPEC]
---

# One shared Vault for workload clusters

One Vault serves every Environment, including Environments on clusters other
than the Console's (user decision 2026-12-16, issue #120). Staging and
Production stay separate because each workload cluster has its own Kubernetes
auth mount in Vault, and the Console registers one secret store per cluster.
Secret delivery itself is unchanged
([ADR-008](../architecture/decisions/ADR-008-vso-native-secret-delivery.md)):
the Console writes an immutable bundle to Vault and Git only carries the Vault
Secrets Operator (VSO) objects, never a value.

```text
Console ── writes bundles, roles, policies ──► Vault (one instance, KV v2 "kv")
                                                ├─ auth/kubernetes-<staging-cluster>
                                                └─ auth/kubernetes-<production-cluster>
Staging cluster:    VSO ── logs in with the Pod ServiceAccount ──► auth/kubernetes-<staging-cluster>
Production cluster: VSO ── logs in with the Pod ServiceAccount ──► auth/kubernetes-<production-cluster>
Vault ── TokenReview ──► API server of the cluster that issued the token
```

The Console creates each workload role only in the auth mount of the store
selected for its Environment. A Staging Pod token is valid only for the
Staging mount, so it cannot log in to a Production role.

## Prerequisites

- **Network, both directions.** Every workload cluster reaches Vault on the
  address entered as the store's workload address. Vault reaches each workload
  cluster's API server, under a name its serving certificate contains, for
  TokenReview.
- **TLS.** Use HTTPS for Vault outside test clusters and enter the Vault CA in
  the store when it is private. The Console never disables certificate checks
  for VSO.
- **Availability.** A Pod whose Secret cannot be synchronized does not start, in
  every Environment. Run Vault where its availability and backups match
  Production.
- VSO 1.5.1 on each workload cluster (pinned chart, as in
  [vault-kind.md](vault-kind.md)):

  ```bash
  helm --kube-context <cluster> install vault-secrets-operator \
    hashicorp/vault-secrets-operator --version 1.5.1 \
    --namespace vault-secrets-operator-system --create-namespace --wait
  ```

  With Argo CD, an AppProject that lists allowed namespaced kinds must include
  `VaultConnection`, `VaultAuth` and `VaultStaticSecret` of
  `secrets.hashicorp.com` ([Argo CD runbook](argocd-gitops.md#4-appproject)).

## Per workload cluster

Run these steps once for each cluster, with `<c>` a short cluster name.

1. **Token reviewer** on the workload cluster: a ServiceAccount bound to
   `system:auth-delegator` and a token Secret for it.

   ```bash
   kubectl --context <c> -n kube-system create serviceaccount vault-token-reviewer
   kubectl --context <c> create clusterrolebinding vault-token-reviewer \
     --clusterrole=system:auth-delegator \
     --serviceaccount=kube-system:vault-token-reviewer
   kubectl --context <c> -n kube-system apply -f - <<'EOF'
   apiVersion: v1
   kind: Secret
   type: kubernetes.io/service-account-token
   metadata:
     name: vault-token-reviewer
     annotations:
       kubernetes.io/service-account.name: vault-token-reviewer
   EOF
   ```

2. **Auth mount** in Vault, with an administrator token:

   ```bash
   vault auth enable -path=kubernetes-<c> kubernetes
   vault write auth/kubernetes-<c>/config \
     kubernetes_host=https://<api-server-name>:<port> \
     kubernetes_ca_cert=@<cluster-ca.crt> \
     token_reviewer_jwt=@<reviewer-token> \
     disable_local_ca_jwt=true
   ```

   `disable_local_ca_jwt=true` keeps Vault from using its own cluster's
   credentials when it runs in Kubernetes.

3. **Store policy and token.** Copy the platform store policy
   (`orchestrator-applications`), replace `auth/kubernetes/` with
   `auth/kubernetes-<c>/`, and create a periodic orphan token with only that
   policy. Keep the token out of shell history and Git.

   ```bash
   vault read -field=policy sys/policies/acl/orchestrator-applications \
     | sed 's#auth/kubernetes/#auth/kubernetes-<c>/#g' \
     | vault policy write orchestrator-applications-<c> -
   vault token create -orphan -period=768h -no-default-policy \
     -policy=orchestrator-applications-<c> -field=token > <owner-only-file>
   ```

4. **Secret store in the Console** (secret store page, Platform Engineer):

   | Field | Value |
   |---|---|
   | Backend address | How the Console reaches Vault |
   | Workload address | How Pods of cluster `<c>` reach Vault |
   | KV mount | `kv` |
   | Auth mount | `kubernetes-<c>` |
   | Token | The token of step 3 |

   The store must verify ready. Register one store per cluster, all with
   the same backend address.

5. **Environments.** Nothing to select. The Console picks the store whose auth
   mount has the `kubernetes_ca_cert` of the Environment's cluster, so step 2
   must set it. See [secret store change](secret-store-change.md).

## Check

- A Pod on cluster `<c>` logs in to a role of `kubernetes-<c>`, and is refused
  by the mount of another cluster.
- After a deploy, `kubectl -n <namespace> get vaultstaticsecret` shows
  `SYNCED`/`READY` true. Do not print Secret data or Vault values.
- Git of the deploy repository and the index repository contains
  `VaultStaticSecret` objects and no secret value.

## Test clusters on kind

The kind run of issue #120 used the Console Vault and two test clusters on a
separate (rootless) Docker network, recorded in the
[verification record](../verification/2026-12-16-vault-shared-clusters.md):

- Pods could not reach the host network, so a socket relay on the host brought
  the Vault port into the test clusters' Docker network as one container. Use
  real routing or a load balancer outside test clusters.
- Vault reached each test API server through the existing API relay. A
  selectorless Service in Vault's namespace, named like the API server
  certificate, made the certificate check pass. Use DNS outside test clusters.
- Without a registry reachable from the test clusters, images were loaded into
  the nodes and given digest references, because promotion requires images
  pinned by digest.
