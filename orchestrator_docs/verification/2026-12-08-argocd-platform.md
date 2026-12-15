---
id: VER-2026-12-08-ARGOCD-PLATFORM
artifact: verification-record
status: current
last_reviewed: 2026-12-08
---

# Argo CD hub-and-spoke delivery — issue #74

## Scope and revisions

Branch `features/argocd`, product code up to `8ad36ffd`, compared with
`origin/main` `faeb7539`. Not merged or deployed to the retained environment.
Behavior: [UC-19](../usecase/UC-19/specification.md),
[ADR-044](../architecture/decisions/ADR-044-argocd-hub-and-spoke.md),
[platform contract](../architecture/contracts/argocd-platform.md).

## Real environment

A feature Console stack, an internal Harbor registry and two kind clusters: one
is the Argo CD hub and the Staging spoke, the other the Production spoke. Git
publication used per-application repositories on github.com through the
platform Git settings.

- Hub install, spoke connection and the five catalog add-ons from Harbor were
  verified in the earlier phases of the issue (see the issue comments).
- An `argocd` CD configuration on the hub account verified READY and became the
  default. Definitions selected each cluster per Environment type and declared
  `requiredAddons`, satisfied on both clusters.
- Staging first deploy, Production promotion of the same image digest, two
  Staging updates, adding and removing a workload, and deleting a separate test
  Application ran through the product API. Each unit was one hub Application
  pinned to the published commit, without a resources finalizer and with
  `prune=false`, in an AppProject limited to its repository and namespace.
  Removing a workload deleted only its objects; the remaining Deployment kept
  its UID. Deleting the test Application removed its Application, AppProject,
  repository credential Secret and namespace and left the other application
  unchanged.
- The run found and fixed: readiness that trusted absent Argo CD per-resource
  health, a Deployment with old Pods counted as ready (shared with Fleet),
  shared hub objects left after withdrawal, a private Git CA rejected without a
  reason, and Fleet discovery running for Argo CD in the CD form.
- Browser scenario `e2e/scenarios/argocd-platform` (replaced by
  `argocd-gitops` in issue #118) through the
  feature Tailscale URL: `inspect` passed; `promote` clicked **Đưa lên
  Production** and **Triển khai lên Production**, Production moved to the Staging
  image at a new commit with the same Application, Staging unchanged.

## Automated checks

- Backend: `go build ./...`, `go vet` on changed packages, `-race` for the
  `argocd` adapter. Full suite with real PostgreSQL on both revisions: the same
  134 failing tests in the same 33 packages, no skips, no failure only on the
  branch.
- Frontend: typecheck, build, lint (one warning that also exists on `main`).
  Full Vitest runs fail a different small set each time (timeouts under
  parallel load) on both revisions; every failing file passes when rerun alone.
  The changed delivery, shared API and platform suites pass.
- Documentation checker and `git diff --check`.

## Limits

No retained-environment deployment yet. Fleet-only recovery extensions and a
private Git CA are not supported by the `argocd` provider
([deviations](../implementation/deviations.md)).
