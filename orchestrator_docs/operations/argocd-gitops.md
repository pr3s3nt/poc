---
id: OPS-ARGOCD-GITOPS
artifact: operations-runbook
status: current
last_reviewed: 2026-12-15
related: [ADR-045, UC-19-SPEC]
---

# Argo CD GitOps for the platform team

The Console does not install or configure Argo CD
([ADR-045](../architecture/decisions/ADR-045-argocd-gitops-delivery.md)). The
platform team does the steps below once per Argo CD; applications need no
further manual step.

## 1. Install Argo CD

Install a supported Argo CD release (v3.x) with the upstream manifests, Helm
chart or your Terraform module. Without Internet access, mirror the Argo CD
images into the internal registry first and point the chart values or
manifests at it; node runtime trust for that registry is a cluster
prerequisite.

Poll interval: Argo CD reads Git every 180 seconds by default, and every
delivery phase waits for it. Configure a Git webhook to
`https://<argocd-server>/api/webhook`, or lower `timeout.reconciliation` in
`argocd-cm` (test clusters only).

## 2. Register target clusters

Register every target cluster under a stable name:

```bash
argocd cluster add <kube-context> --name <cluster-name>
```

or create a cluster Secret (`argocd.argoproj.io/secret-type: cluster`). Use the
cluster where Argo CD runs as `in-cluster`. In the Console, enter each name in
**Cấu hình CD → Tên cụm trong Argo CD** for the infrastructure account of that
cluster.

## 3. Git access

- Repository credential template (`argocd.argoproj.io/secret-type: repo-creds`)
  for `https://<git-host>/<owner>/` with a read-only token, so Argo CD reads
  every per-application repository.
- Secret `orchestrator-scm` with key `token` in the Argo CD namespace for the
  SCM provider generator (repository list of the owner).
- GitHub Enterprise Server: use its API root (`https://<host>/api/v3`) in the
  ApplicationSet and add its CA to `argocd-tls-certs-cm` if private.

## 4. AppProject

Create AppProject `orchestrator` limited to the deploy repositories
(`https://<git-host>/<owner>/<prefix>*`) and the target clusters/namespaces.
Do not allow cluster-scoped resources unless your templates need them.

## 5. ApplicationSet

Open **Cấu hình CD**, select the Argo CD configuration and copy the
**ApplicationSet** sample. Apply it in the Argo CD namespace:

```bash
kubectl -n argocd apply -f applicationset.yaml
```

Keep `prune: false` and `preserveResourcesOnDeletion: true`: the Console removes
objects itself by UID.

## 6. Read-only account for the Console

Create a ServiceAccount with a Role in the Argo CD namespace that allows only
`get`, `list` and `watch` on `applications.argoproj.io`, issue a kubeconfig for
it and register it in the Console as a Kubernetes infrastructure account
(UC-04). Select it as **Tài khoản đọc Argo CD**.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: orchestrator-read, namespace: argocd}
rules:
  - apiGroups: [argoproj.io]
    resources: [applications]
    verbs: [get, list, watch]
```

## 7. Check

After the first deploy of an application, `kubectl -n argocd get applications`
shows `<repo>-<env>` Synced and Healthy. Errors appear in the Console with the
Argo CD message.

## Removing an Argo CD installed by issue #74

The Console no longer manages it. Delete the Argo CD namespace objects of that
installation, the `orchestrator-addons` AppProject and add-on Applications, and
on each target the `kube-system/orchestrator-argocd-manager` ServiceAccount,
ClusterRoleBinding and token Secret, after checking no workload depends on the
add-ons.
