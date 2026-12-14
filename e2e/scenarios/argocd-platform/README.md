# Argo CD hub-and-spoke delivery — issue #74

Validates [UC-19](../../../orchestrator_docs/usecase/UC-19/specification.md),
[ADR-044 §6](../../../orchestrator_docs/architecture/decisions/ADR-044-argocd-hub-and-spoke.md#6-argo-cd-delivery-provider)
and the [platform contract](../../../orchestrator_docs/architecture/contracts/argocd-platform.md).

## Prerequisites

- A Console with a READY Argo CD hub, the Staging and Production cluster accounts
  connected as READY spokes, and a READY `argocd` CD configuration selected as
  default ([Harbor mirror runbook](../../../orchestrator_docs/operations/harbor-mirror.md)
  for the catalog images).
- An Application whose Staging and Production Environments were each deployed
  at least once through that configuration (existing-cluster Definitions select
  the two clusters); for `--phase promote`, Staging must run a release that
  Production does not.
- Kubeconfig files that can read the hub's `argocd` namespace and the two
  application namespaces. They, the password file and the evidence directory
  stay outside Git (mode 0600/0700).
- `npm ci --prefix scripts/bootstrap` and `npm ci --prefix e2e`, Chromium for
  Playwright, and `kubectl` on `PATH`.

## Run

From the repository root, with the shared Console variables of the
[E2E guide](../../README.md):

```sh
export ORCH_PLATFORM_URL=https://console.example ORCH_PLATFORM_USERNAME=admin \
  ORCH_PLATFORM_PASSWORD_FILE=/private/password ORCH_HEADLESS=1 \
  ORCH_ARGOCD_APP=<application key> ORCH_ARGOCD_HUB_ACCOUNT=<hub account key> \
  ORCH_ARGOCD_HUB_KUBECONFIG=/private/hub.kubeconfig \
  ORCH_ARGOCD_STAGING_KUBECONFIG=/private/staging.kubeconfig \
  ORCH_ARGOCD_PRODUCTION_KUBECONFIG=/private/production.kubeconfig \
  ORCH_ARGOCD_EVIDENCE=/private/argocd-evidence
node e2e/scenarios/argocd-platform/run.mjs --phase inspect
node e2e/scenarios/argocd-platform/run.mjs --phase promote
```

## Assertions

`inspect` (read-only):

- The hub account page renders the Argo CD section; the hub is READY.
- A READY `argocd` CD configuration exists and the CD configuration page renders.
- Staging and Production each have exactly one platform Application in the hub
  `argocd` namespace targeting the Environment namespace, pinned to a commit that
  Argo CD reports synced and healthy, without a resources finalizer and with
  `prune=false`, in its own AppProject limited to one repository and that
  namespace with no cluster-scoped kinds.
- Every Deployment in both namespaces finished its rollout (no old Pods) and
  runs images by digest.

`promote` additionally clicks **Đưa lên Production**, waits for the Preview,
clicks **Triển khai lên Production** once, then asserts that Production runs the
Staging images at a new commit with the same Application identity, and that
Staging's commit and Deployment UIDs did not change.

## Side effects and cleanup

`inspect` changes nothing. `promote` deploys one Production release of the
given Application; nothing else is created. No cleanup is needed: roll
Production back through the Console when required. Screenshots and
`<phase>-result.json` are written to the evidence directory only.
