---
id: VERIFICATION-INDEX
artifact: verification-index
status: current
last_reviewed: 2026-12-16
---

# Verification evidence

Mỗi record ghi observation của một lần execution cụ thể. Evidence không định
nghĩa requirement và không chứng minh checkout mới hơn vẫn pass. Run mới phải
tạo file mới; không sửa record cũ để thay ngày/kết quả.

| Date | Scope | Record |
|---|---|---|
| 2026-12-16 | Issue #121 backend zombie processes, Terraform lock release and deploy recovery on kind; CI identical to main | [Backend zombie recovery](2026-12-16-backend-zombie-recovery.md) |
| 2026-12-16 | Issue #122 workload endpoints on the two Argo CD clusters: Gateways, `k8s-gateway` Definitions, Environment selection, Console URLs and browser checks | [Argo CD endpoints](2026-12-16-argocd-endpoints.md) |
| 2026-12-16 | Issue #120 acceptance app with PostgreSQL, Redis and secrets on two Argo CD clusters through one shared Vault: Staging deploy with init container migration, Production promotion, Vault login isolation between clusters, no secret value in Git | [Shared Vault for workload clusters](2026-12-16-vault-shared-clusters.md) |
| 2026-12-15 | Issue #118 Argo CD GitOps through the index repository and ApplicationSet on two kind clusters; init container migrations (success, failure, Fleet); browser promote; workload removal and application deletion | [Argo CD GitOps](2026-12-15-argocd-gitops.md) |
| 2026-12-08 | Issue #74 Argo CD hub/spokes, add-ons and `argocd` delivery on two kind clusters with Harbor and github.com; browser promote; identical backend failures with main | [Argo CD platform](2026-12-08-argocd-platform.md) |
| 2026-11-25 | Issue #101 retained Console migration, fresh installer lifecycle, GitHub SSO and rollback retention | [Kubernetes deployment consolidation](2026-11-25-kubernetes-only-deployment.md) |
| 2026-11-21 | Issue #96 Keycloak guide, real Console deploy on kind, Vault/PostgreSQL/admin login and scoped cleanup | [Keycloak deployment guide](2026-11-21-keycloak-guide.md) |
| 2026-11-19 | Issue #94 database-only purge, real PostgreSQL, shared references and rollback, full kind comparison | [Application database purge](2026-11-19-application-database-purge.md) |
| 2026-11-19 | Issue #80 workload removal with an unavailable template, PostgreSQL API checks, kind rollout and full-suite comparison | [Workload removal template cache](2026-11-19-workload-removal-template-cache.md) |
| 2026-11-19 | Issue #80 main rollout, Console Force and Retry, live Fleet/Job/PostgreSQL/PV cleanup, catalog deletion and full-suite comparison | [Application and catalog deletion](2026-11-19-application-catalog-deletion.md) |
| 2026-11-18 | Accepted #89/#91 merges, retained kind rollout, private backup/restore, browser/API and trial retirement | [Setup/Kubernetes main integration](2026-11-18-setup-kubernetes-main.md) |
| 2026-11-18 | Issue #91 independent kind installation, TLS/manual unseal, retained update/restart and full-suite baseline limits | [Kubernetes installation](2026-11-18-kubernetes-installations.md) |
| 2026-11-18 | Accepted #84/#87 main merge, waived repeat tests, retained kind rollout and trial retirement | [Routes/editor main integration](2026-11-18-routes-editor-main.md) |
| 2026-11-18 | Issue #83 user-requested trial cleanup, owned resources removed and current main preserved | [Score trial cleanup](2026-11-18-score-cleanup.md) |
| 2026-11-18 | Issue #87 synchronized Definition form/code, four real drivers, unchanged active pins; 1093 frontend tests and guarded cleanup; unchanged backend evidence reused | [Definition editor](2026-11-18-definition-code-editor.md) |
| 2026-11-17 | Issue #84 class dropdowns replace raw references; legacy/Echo live forms and generated JSON agree; 1078 frontend tests, owned cleanup, unchanged backend evidence reused | [Reference controls](2026-11-17-gateway-reference-controls.md) |
| 2026-11-17 | Issue #84 Echo refinement after incoming main merge: native/Score lifecycle and cleanup, 1076 frontend tests; identical backend/main failures/skips and PostgreSQL timeout | [Echo Gateway](2026-11-17-echo-gateway.md) |
| 2026-11-17 | Issue #83 accepted main merge, kind rollout, post-rollout browser checks and preserved user trial | [Score main integration](2026-11-17-score-main.md) |
| 2026-11-17 | Issue #83 synchronized form/Score/extension tabs, preservation/error guards and actual Console round trip | [Score tab synchronization](2026-11-17-score-tab-sync.md) |
| 2026-11-17 | Keycloak Score trial: Vault auth/address setup repair, Secret Store copy, fresh Console deploy, managed HTTPRoute and browser/OIDC checks | [Keycloak Score](2026-11-17-keycloak-score.md) |
| 2026-11-16 | Issue #84: native/Score template routes, namespace DB, update/restart/cleanup; 1067 frontend tests, identical main backend failures/skips | [Namespace/template routes](2026-11-16-namespace-template-routes.md) |
| 2026-11-11 | Issue #72 accepted/merged; verified image rollout and trial cleanup; user waived main retest | [Envfile main merge](2026-11-11-envfile-main.md) |
| 2026-11-11 | Issue #72 latest choice: right-aligned green file-entry action | [Green file entry](2026-11-11-envfile-entry-green.md) |
| 2026-11-11 | Issue #72: left-aligned blue file-entry action; browser geometry/color/keyboard checks | [File-entry accent](2026-11-11-envfile-entry-accent.md) |
| 2026-11-11 | Issue #72 follow-up: remove UI tab label, default table and file-entry action, focused/browser checks | [Environment entry labels](2026-11-11-envfile-entry-labels.md) |
| 2026-11-11 | Issue #72: synchronized UI/.env, bulk create-only Secrets, 1025 frontend tests, real kind/browser acceptance and main Go baseline failures | [Workload .env](2026-11-11-workload-envfile.md) |
| 2026-11-10 | Final main run for #55/#48; first-Rollout absence recovery compares controller identity instead of resourceVersion; three kind recoveries | [Recovery controller identity](2026-11-10-recovery-controller-identity.md) |
| 2026-11-10 | First Rollout interrupted after its Prerequisite: absence evidence tests and kind recovery through the Console keeping Prerequisite, Service and controller | [Rollout recovery after Prerequisite](2026-11-10-rollout-recovery-prerequisite.md) |
| 2026-11-09 | Determined rollout failure ends FAILED and releases the Environment; Recover of held operations; Console reason/log link; kind run with old and new builds | [Rollout failure release](2026-11-09-rollout-failure-release.md) |
| 2026-11-09 | Stable template renderer pin: template sources stay AVAILABLE across an unrelated backend rebuild; deploy before/after upgrade on kind | [Stable template renderer pin](2026-11-09-stable-template-renderer-pin.md) |
| 2026-11-08 | DB connection-string outputs and Type output extension: unit/integration, Console trial and five databases on kind via `uri`/`connection` | [DB connection outputs](2026-11-08-db-connection-outputs.md) |
| 2026-11-08 | Apache Airflow 3 via Console: platform setup, four workloads + PostgreSQL, one batch Deploy, DAG run and task log | [Airflow](2026-11-08-airflow.md) |
| 2026-11-08 | One template card per ID, latest/older exact pins, main frontend rollout and real-browser checks | [Grouped template versions](2026-11-08-grouped-template-versions.md) |
| 2026-11-08 | Organization seed main merge, obsolete static test retirement and retained kind Console upgrade | [Main integration](2026-11-08-organization-seed-main-merge.md) |
| 2026-11-06 | Issue #37 merge, naming/ADR integration, real kind/Fleet/SQL gate, verified backup and retained Console main upgrade | [Main merge verification](2026-11-06-workload-defaults-main-merge.md) |
| 2026-11-06 | Effective runtime validation 400, actionable PDB feedback, preserved draft and real VI/EN correction/retry | [Resolution errors](2026-11-06-workload-resolution-errors.md) |
| 2026-11-06 | Retained issue #37 Console switched to pinned Git source; scoped Definition, both Environment selections and real browser/API checks | [Git template source](2026-11-06-workload-git-source.md) |
| 2026-11-06 | Distinct workload select choices, muted inherited hints, explicit reset and real VI/EN no-op Save | [Default select choices](2026-11-06-workload-default-selects.md) |
| 2026-11-06 | Remove backend default policy; template-owned values, real SQL/Fleet/kind, authorized test cleanup and verified replacement Console link | [Template-only defaults](2026-11-06-template-only-defaults.md) |
| 2026-11-06 | Compact workload form, muted default hints, scoped advanced and unchanged desired Save | [Simple default hints](2026-11-06-workload-simple-default-hints.md) |
| 2026-11-06 | Generic template missing-image wait/resolution and inherited image regression | [Template image resolution](2026-11-06-template-image-resolution.md) |
| 2026-11-06 | Frequency-based workload layout, VI/EN real Console/no-op Save and timezone dependency | [Layout follow-up](2026-11-06-workload-frequency-layout.md) |
| 2026-11-06 | Issue #37: versioned runtime defaults, real PostgreSQL, browser/Fleet and kind PVC retention/reuse | [Workload defaults](2026-11-06-workload-defaults.md) |
| 2026-11-06 | Custom workload volume/file/lifecycle authoring, real PostgreSQL/Secret creation/Preview and Tailscale handoff | [Chinhform runtime form](2026-11-06-chinhform-runtime.md) |
| 2026-11-06 | In-cluster Console, Tailscale port 3070, local API platform seed, unchanged rerun and backend restart persistence | [Record](2026-11-06-kind-console-api-seed.md) |
| 2026-11-06 | Readable IDP names and stable random suffix: local Go/race, real PostgreSQL, HTTP recreation; baseline limits, no live deploy | [Naming checks](2026-11-06-idp-naming.md) |
| 2026-11-05 | One Fleet GitRepo per Application: source checks and legacy test cleanup; new-layout live gate pending | [Record](2026-11-05-application-fleet-gitrepo.md) |
| 2026-11-04 | Issue #33 Git-only inputs, backend PVC retention, unchanged reruns and final-success video | [Git bootstrap/PVC](2026-11-04-git-bootstrap-pvc.md) |
| 2026-11-04 | Rancher-compatible Fleet discovery/Verify, opaque registration identity, version/schema gates; user-selected kind-only runtime acceptance | [Rancher Fleet](2026-11-04-rancher-fleet.md) |
| 2026-11-04 | Issue #31: inline Connections, schema 6→7 preservation, private GitHub/Fleet YAML delivery; runtime phase results and limits | [Simplified CD](2026-11-04-simplified-cd.md) |
| 2026-11-02 | Restored Definition forms, Catalog module pins/provenance, 992 frontend tests, real Tailscale browser, preserved 16 Applications | [Definition/Catalog form](2026-11-02-definition-catalog.md) |
| 2026-11-02 | Real Console/GitHub/PostgreSQL/Vault/Kubernetes: Catalog-only source, release upgrade 1→2 Ready replicas, HTTP 200, preserved UIDs and container recreation | [Catalog-only live UI](2026-11-02-catalog-only-live.md) |
| 2026-10-29 | Fast headless catalog/workload/PVC only: backend-only Preview, real file persistence after UID-guarded Pod recreation, 8 assertions | [Focused PVC acceptance](2026-10-29-acceptance-pvc-focused.md) |
| 2026-10-29 | Current-main Console upgrade, paced headless acceptance app deploy, five checks and job DONE, published video | [Headless acceptance recording](2026-10-29-acceptance-headless-recording.md) |
| 2026-10-29 | Acceptance volume file, one-shot scheduled receipts, real local SQL/Redis and browser process-restart observations; no Kubernetes run | [Acceptance PVC/CronJob local](2026-10-29-acceptance-pvc-cron-local.md) |
| 2026-10-29 | Direct Backend volume-mount dialog, scoped storage selection, VI/EN browser checks and frontend refresh; no deployment | [Inline volume mount](2026-10-29-inline-volume-mount.md) |
| 2026-10-29 | K8S-4F kubeconfig account, six Types, five infrastructure Definitions, phase pacing and exact-config rerun through UI; no deployment | [K8S-4F catalog setup](2026-10-29-k8s4f-catalog-setup.md) |
| 2026-10-29 | Paced UI Resource Type registration, form-only bundle inputs, rerun and Backend mount controls; no deployment | [Resource Type form setup](2026-10-29-resource-type-form-setup.md) |
| 2026-10-29 | Portable Playwright Git bundle setup, exact-config rerun and five real picker templates; no deployment | [Git bundle setup](2026-10-29-render-bundle-setup.md) |
| 2026-10-28 | Integrated Application deletion + direct workload form: real kind, UI-only business actions, jobs/cache/update/reuse, native absence and teardown, 15 assertions | [Integrated form/deletion](2026-10-28-application-deletion-form-integration.md) |
| 2026-10-28 | UC-18 A02 Spot-capacity failure; original-state operator recovery and six native absence checks, local teardown verified | [AWS attempt and cleanup](2026-10-28-application-deletion-aws-cleanup.md) |
| 2026-10-27 | UC-18 Developer Application deletion on real kind: full app, then deletion through the Console, 46/46 and verified teardown | [Application deletion on kind](2026-10-27-application-deletion-kind.md) |
| 2026-10-27 | Name/Value entry; real form-only kind app/jobs/update/reuse, VI/EN build review and video | [Workload variable form](2026-10-27-workload-env-form.md) |

| 2026-10-28 | ZIP source inspection/cache, local browser uploads and template save/reopen; no deployment | [ZIP source upload](2026-10-28-zip-source-upload.md) |
| 2026-10-27 | Release-verified provider mirror; production runner init 7/7 with Docker network disabled; focused PostgreSQL 69/69 | [Offline provider image](2026-10-27-offline-terraform-providers.md) |
| 2026-10-26 | Source-bound reuse of passed kind/AWS deployment/job/cache/update observations; focused cache correction; original failed full A02/R5 results retained, no additional cloud run or SG/IAM scope | [Completion verification scope review](2026-10-26-terraform-completion-scope-review.md) |
| 2026-10-26 | Real AWS A02 full-app attempt: R4 job/cache/update passed, R5 EKS node join blocked; original-module operator cleanup/native absence verified; acceptance and merge pending | [AWS attempt and cleanup](2026-10-26-terraform-completion-aws-r5.md) |
| 2026-10-26 | UC-08 BR-10 provider completion, ID-less resource schema, shared/private resources, update/reuse, real kind/Playwright 57/57 and product cleanup | [Terraform resource completion](2026-10-26-terraform-resource-completion.md) |
| 2026-10-26 | ADR-024 open object set, inventory and Gateway API HTTPRoute; real kind/Envoy Gateway/browser 36/36 and product cleanup | [Open workload objects](2026-10-26-open-workload-objects.md) |
| 2026-10-25 | PR #19 combined with main diagnostics; conflicts, PostgreSQL, race/frontend and diagram checks | [Integration checks](2026-10-25-observability-main-integration.md) |
| 2026-10-25 | Native logging/monitoring, real new-user kind/Kubernetes/SQL/browser, 48 checks and UI cleanup | [Live end-to-end](2026-10-25-native-observability-live.md) |
| 2026-10-25 | Issue #1 basic native telemetry; real disposable SQL, authenticated HTTP, product browser with synthetic received history | [Native observability](2026-10-25-native-observability.md) |

| 2026-10-25 | Post-merge fencing/template deadline fixture races, preserved guards and independent PostgreSQL validation | [CI stabilization](2026-10-25-diagnostics-ci.md) |
| 2026-10-25 | PR #17 merged main; independent real browser37/37, recovery and verified teardown | [Main acceptance](2026-10-25-diagnostics-main.md) |
| 2026-10-25 | Account diagnostics: independent real kind/PostgreSQL/Vault Console acceptance37/37, native cleanup and read-only AWS scope | [Pre-merge evidence](2026-10-25-account-diagnostics.md) |
| 2026-10-24 | PR #16 merge conflicts, main integration, cleanup runner fix and independent real-adapter 47/47 browser acceptance | [Main verification](2026-10-24-pr16-main-verification.md) |
| 2026-10-24 | Issue #14 Git-owned manifest rendering; real kind/Compose Playwright RB-E01..E10 A→B→restart→A, UI cleanup, checks | [Git render bundles](2026-10-24-git-render-bundles.md) |

| 2026-10-24 | DEVEX-ENV implementation (issue #13); Go/PostgreSQL, frontend, fake-adapter desktop browser Việt/Anh | [Implementation](2026-10-24-devex-env-implementation.md) |
| 2026-10-24 | DEVEX-ENV approved docs; current Việt/Anh product UI reference using fixture GETs, no new feature implementation | [Design/reference](2026-10-24-devex-env-design.md) |
| 2026-10-23 | UC-17 / issue #12 platform effectiveness đợt 1; Go/PostgreSQL restart, frontend, fake-adapter desktop browser | [UC-17 effectiveness](2026-10-23-uc17-platform-effectiveness.md) |
| 2026-10-21 | Issue #8 v3 visual correction; focused catalog/detail, cards, mapping rows, fixed Save and browser geometry | [V3 visual correction](2026-10-21-resource-definition-v3-visual.md) |
| 2026-10-21 | Issue #8 Resource Definition v3; focused frontend checks and real HTTP/Git browser/CAS/mobile | [Resource Definition v3](2026-10-21-resource-definition-v3.md) |
| 2026-10-20 | Issue #7 direct Git module authoring; focused checks and HTTPS Git/browser create/edit/reload | [Git module authoring](2026-10-20-git-module-authoring.md) |
| 2026-10-18 | V03 Definition-selected Internal cluster/workload; final frontend-only real acceptance PASS, removal gate, video, deferred coverage and cleanup | [V03 handoff](2026-10-18-v03-handoff.md) |
| 2026-10-17 | V02 Definition/edit/matching; independent SQL/Vault/headed video and limitations | [V02 handoff](2026-10-17-v02-handoff.md) |
| 2026-10-17 | V01 delivered catalog; independent SQL/Vault/Playwright/video/checks and runtime limits | [V01 handoff](2026-10-17-v01-handoff.md) |
| 2026-10-16 | M04 I04-06..12 hoàn tất, năm kịch bản thật/cleanup/video/checks và chi phí | [Bàn giao M04](2026-10-16-m04-completion.md) |
| 2026-10-14 | I04-11 A01 fail; job/cache đạt, namespace r2 dọn theo quyền15Oct, sửa lỗi/khép registry; chưa đạt AWS gate | [Biên bản k8s-4f](2026-10-14-i04-11-k8s4f.md) |
| 2026-10-14 | I04-10 runner/supervisor/durable outputs, local SQL/CLI/race checks; live scenarios pending | [Integration verification](2026-10-14-i04-10-integration.md) |
| 2026-10-14 | I04-06 AWS onboarding, scoped Vault/SQL, IAM context guards and Codex headed browser | [AWS Connection verification](2026-10-14-i04-06-aws-connection.md) |
| 2026-10-14 | I04-05 AWS modules, shared private network, EKS allowlist/pins and independent PostgreSQL/CLI validation | [AWS module verification](2026-10-14-i04-05-aws-modules.md) |
| 2026-10-13 | I04-04 Kubernetes modules, secret binding guards, registry/CLI and independent PostgreSQL validation | [Kubernetes module verification](2026-10-13-i04-04-kubernetes-modules.md) |
| 2026-10-13 | I04-03 durable executor, scoped providers, cleanup retry/restart and independent PostgreSQL/CLI validation | [Executor verification](2026-10-13-i04-03-terraform-executor.md) |
| 2026-10-13 | I04-02 immutable module registry, transitive pins, metadata-only planner, PostgreSQL race/grants and independent validation | [Registry verification](2026-10-13-i04-02-module-registry.md) |
| 2026-10-12 | T30 atomic desired key rename, lossless references, CAS/rollback, headed fake evidence; PostgreSQL execution gate unrun | [Key rename](2026-10-12-T30-key-rename.md) |
| 2026-10-12 | T29 backup/reset runner preparation and authorized dev K8S-4F rebuild; see record for actual execution status | [Dev rebuild](2026-10-12-T29-dev-rebuild.md) |
| 2026-10-12 | T28 fresh baseline/strict JSON preparation, local checks and disposable PostgreSQL approval gate | [Fresh persistence baseline](2026-10-12-T28-fresh-baseline.md) |
| 2026-10-12 | T27 ENVIRONMENT-only scope, preserved generation identity, missing-only seed, unchanged conformance and headed fake Settings regression | [Environment scope cleanup](2026-10-12-T27-environment-scope.md) |
| 2026-10-12 | T25 publicRoutes-only input, safe no-write alias rejection and headed fake route edit/reopen | [Public routes cleanup](2026-10-12-T25-public-routes.md) |
| 2026-10-12 | T22 upload-only registration, scoped KUBECONFIG, host-default rejection and local regressions | [Explicit Kubernetes credentials](2026-10-12-T22-explicit-kubeconfig.md) |
| 2026-10-11 | T19 exact matching preview, scoped snapshot/no writes and headed fake evidence | [Matching preview](2026-10-11-T19-matching-preview.md) |
| 2026-10-11 | T06 Vietnamese Connections, auto-inspect, name ownership, stale replies and headed local evidence | [Connections](2026-10-11-T06-connections.md) |
| 2026-10-11 | T04 Vietnamese Resource Types details/copy, support labels, Definition prefill and headed fake evidence | [Resource Types](2026-10-11-T04-resource-types.md) |
| 2026-10-10 | T02 Vietnamese resource form, auto driver/module/profile, READY Connection dropdowns, metadata retention and headed fake evidence | [Resource form](2026-10-10-T02-resource-form.md) |
| 2026-10-10 | T01 Vietnamese terminology, reusable local fake runner, headed smoke and failure/cleanup evidence | [Refactor foundation](2026-10-10-T01-refactor-foundation.md) |
| 2026-10-09 | Persistent Docker Console deploy to new physical kind-k8s-4f, retained FE/BE/PostgreSQL and reviewed captioned GitHub video | [K8S-4F dev retained deployment](2026-10-09-k8s4f-dev-retained.md) |
| 2026-10-09 | Retained k8s-4f Console Connection, real kind FE/BE/PostgreSQL Playwright, implicit cluster binding and cleanup | [k8s-4f live verification](2026-10-09-k8s4f-live.md) |
| 2026-10-09 | Implicit internal cluster binding, reserved Definition admission/race/FK ordering, Console projection and fake-adapter browser restart | [Implicit cluster local delivery](2026-10-09-implicit-existing-cluster-local.md) |
| 2026-10-08 | Requested backend/frontend Dockerfiles, automatic Compose rebuild and final local startup/UI smoke | [Dockerfile/Compose refresh](2026-10-08-dockerfile-compose-refresh.md) |
| 2026-10-08 | Ordinary verified Compose Vault seed, legacy-preserving conversion, real two-Vault human UI recording, credential-reference runtime and token refresh | [Normal Compose Vault store](2026-10-08-compose-vault-normal-store.md) |
| 2026-10-08 | Default source-built Compose, automatic platform Vault database seed, real Vault UI secret writes, token ACL isolation and restart persistence | [Compose Vault bootstrap](2026-10-08-compose-vault-bootstrap.md) |
| 2026-10-08 | Editable per-Environment Connections/stores, two real Vaults/VSO, stale-preview rejection, PostgreSQL migration, route/restart/cleanup and reviewed human MP4 | [Environment stores/transitions](2026-10-08-environment-stores-kind.md) |
| 2026-10-07 | Environment Settings set-once targets, legacy migration, independent AWS scope tests and real kind human UI recording | [Environment connection verification](2026-10-07-environment-connection-kind.md) |
| 2026-10-07 | Uploaded nondefault Connection selected through human UI; real kind Deploy/diagnostics, host-fallback rejection control, reviewed MP4 and cleanup | [Live connection selection](2026-10-07-application-connection-selection-kind.md) |
| 2026-10-07 | Application-level connection selection, scoped choices, target guards and fake-adapter Playwright create/deploy/restart | [Connection selection verification](2026-10-07-application-connection-selection-local.md) |
| 2026-10-07 | Four-service Docker Compose, browser kubeconfig Save with simulated API, scoped Vault token and persistence across container replacement | [Local Compose verification](2026-10-07-docker-compose-local.md) |
| 2026-10-06 | UC-04 desktop form/list layout correction, keyboard focus review and revised read-only kind recording | [Connections UI review](2026-10-06-uc04-connections-ui.md) |
| 2026-10-06 | UC-04 kubeconfig upload API/UI, scoped Vault credentials, executor target resolution, Claude review, isolated PostgreSQL and published read-only kind video | [Upload verification](2026-10-06-uc04-kubeconfig-upload.md) |

| 2026-10-06 | Definition-selected score-k8s 0.15.0 registration/Preview/Deploy, CLI semantics and Secret bridge with fake infrastructure; no live mutation | [Local rendering verification](2026-10-06-score-k8s-rendering-local.md) |
| 2026-10-06 | Definition-selected score-k8s rendering through Web Console registration, Preview provenance and real Deploy on kind, with live manifest checks and recording | [score-k8s kind verification](2026-10-06-score-k8s-rendering-kind.md) |
| 2026-10-02 | Human-paced Developer kind deployment with current key picker; Platform Engineer catalog validation and live connection READY, reviewed published MP4s | [Human UI recordings](2026-10-02-human-ui-kind-recordings.md) |
| 2026-10-02 | UC-16 existing-key checklists, aliases, scope/late-response guards and lossless form projection; four-round Claude review | [Local picker verification](2026-10-02-workload-key-picker-local.md) |
| 2026-10-02 | UC-02/03 ID and Driver Inputs policy; UC-16 Save/import params; Claude code-only implementation and two-round review | [Local validation hardening](2026-10-02-catalog-workload-validation-local.md) |
| 2026-09-30 | UC-02..04 insert-only registration, safe errors, PostgreSQL race/rollback/reopen, truthful UI and no-restart matching | [Registration hardening](2026-09-30-registration-hardening-local.md) · [MP4](https://github.com/pr3s3nt/poc/releases/download/acceptance-recordings/uc02-04-human-local-20260930-080921.mp4) |
| 2026-09-30 | UC-07 update/remove, shared-resource preservation, PostgreSQL atomic marker/restart, strict scoped API/UI and human-paced UI-only recording | [Update/remove verification](2026-09-30-uc07-update-remove-local.md) · [MP4](https://github.com/pr3s3nt/poc/releases/download/acceptance-recordings/uc07-human-local-20260930-073724-10075.mp4) |
| 2026-09-30 | Standalone Score Preview, consistent memory/PostgreSQL snapshot, no mutation, safe API/UI and human-paced UI-only recording | [Preview verification](2026-09-30-uc05-preview-local.md) · [MP4](https://github.com/pr3s3nt/poc/releases/download/acceptance-recordings/uc05-human-local-20260930-065714-19834.mp4) |
| 2026-09-30 | Human-paced UC-09 recording with real address bar, visible pointer, clicks, typing and review pauses | [UC-09 review video](2026-09-30-uc09-human-video-local.md) · [MP4](https://github.com/pr3s3nt/poc/releases/download/acceptance-recordings/uc09-human-local-20260930-043252-720.mp4) |
| 2026-09-30 | UC-09 authenticated scoped history/detail, immutable workload snapshots and JSON/PostgreSQL browser restart verification | [Local observability](2026-09-30-uc09-local-observability.md) |
| 2026-09-30 | UC-00/UC-01 local browser onboarding, sign-out/re-login and backend restart persistence | [Local onboarding](2026-09-30-uc00-uc01-local-onboarding.md) |
| 2026-09-21 | Local walking skeleton and Web Console | [Walking skeleton](2026-09-21-walking-skeleton.md) |
| 2026-09-21 | Internal Kubernetes happy path and cleanup | [kind happy path](2026-09-21-kind-happy-path.md) |
| 2026-09-21 | AWS VPC/EKS/Aurora happy path, cost and cleanup | [AWS happy path](2026-09-21-aws-happy-path.md) |
| 2026-09-21 | Humanitec contract review and planner fixture conformance | [Contract conformance](2026-09-21-contract-conformance.md) |
| 2026-09-21 | Root backend/frontend layout migration | [Layout migration](2026-09-21-root-layout-migration.md) |
| 2026-09-21 | Clean-clone documentation links and product CI | [Clean-clone CI fix](2026-09-21-clean-clone-ci.md) |
| 2026-09-22 | Humanitec Delta, container resources and conformance coverage reconciliation | [Humanitec gap reconciliation](2026-09-22-humanitec-gap-reconciliation.md) |
| 2026-09-22 | I06-05 conformance catalog criteria semantics, 33/33 fixtures | [IMP-010 conformance catalog](2026-09-22-imp010-conformance-catalog.md) |
| 2026-09-22 | I06-06 Deployment Delta Snapshot, 33/33 fixtures with Delta assertion | [IMP-008 Delta Snapshot](2026-09-22-imp008-delta-snapshot.md) |
| 2026-09-22 | I06-07 Score container resources, 33/33 fixtures, kind live resources and cleanup | [IMP-009 container resources](2026-09-22-imp009-container-resources.md) |
| 2026-09-22 | I06-07 kind rerun on final BR-11 renderer policy, seeded resource cases and cleanup | [IMP-009 kind rerun](2026-09-22-imp009-kind-rerun.md) |
| 2026-09-26 | UC-12 persistent Vault installation on kind; uninitialized/sealed handoff | [Vault kind install](2026-09-26-uc12-vault-kind-install.md) |
| 2026-09-26 | UC-12 Vault initialization/unseal and private key-file handoff | [Vault init](2026-09-26-uc12-vault-init.md) |
| 2026-09-27 | UC-12/16 Preview → Deploy, Vault Agent on kind, secret rotation and cleanup | [UC-12/16 kind verification](2026-09-27-uc12-uc16-kind.md) |
| 2026-09-28 | Fleet GitRepo + Harbor-image workload deploy/remove on kind and cleanup | [Fleet GitRepo kind verification](2026-09-28-fleet-gitrepo-kind.md) |
| 2026-09-28 | UC-12 VSO Secret sync, rotation and direct kind deploy/remove | [UC-12 VSO kind verification](2026-09-28-uc12-vso-kind.md) |
| 2026-09-28 | UC-03 profile matching and UC-16 resource-input form local checks | [UC-03/16 resource inputs](2026-09-28-uc03-uc16-resource-inputs.md) |
| 2026-09-28 | UC-16 public Service port → UC-06 Traefik Ingress → kind HTTP and removal | [Public Ingress kind verification](2026-09-28-public-ingress-kind.md) |
| 2026-09-28 | Multi-path direct Ingress, Fleet route bundle/prune, no-op Preview and Pod UID | [Public routes recheck](2026-09-28-public-routes-recheck.md) |
| 2026-09-28 | Official Backstage image import and amd64 Pod smoke test on kind | [Backstage image smoke test](2026-09-28-backstage-image-kind.md) |
| 2026-09-28 | Backstage UC-12/16 Preview → Deploy, PostgreSQL, Ingress and guest API on kind | [Backstage kind end-to-end](2026-09-28-backstage-kind-e2e.md) |
| 2026-09-29 | Dedicated Orchestrator PostgreSQL installation on kind | [PostgreSQL kind installation](2026-09-29-orchestrator-postgres-kind.md) |
| 2026-09-29 | Normalized PostgreSQL repositories, constraints, restart persistence and backup/restore | [PostgreSQL system store](2026-09-29-postgres-system-store.md) |
| 2026-09-29 | UC-04 host kube-context read-only verification on kind | [UC-04 context verifier](2026-09-29-uc04-kind-context.md) |
| 2026-09-29 | Browser-driven acceptance app deployment, environment/secret/DB checks and cleanup on kind | [Playwright acceptance](2026-09-29-acceptance-playwright-kind.md) |
| 2026-09-29 | Continuous Playwright video from sign-in through deployed diagnostic checks on kind | [Recorded Playwright acceptance](2026-09-29-acceptance-playwright-video-kind.md) · [WebM](artifacts/acceptance-playwright-kind-2026-09-29.webm) |
| 2026-09-29 | Review-paced Playwright video with readable pauses at each deployment step | [Review-paced Playwright acceptance](2026-09-29-acceptance-playwright-review-video-kind.md) · [WebM](artifacts/acceptance-playwright-kind-review-2026-09-29.webm) |
| 2026-09-29 | Human-paced Playwright video: visible cursor, typed form input, workload form entry and job submit | [Human-paced Playwright acceptance](2026-09-29-acceptance-playwright-human-video-kind.md) · [WebM release asset](https://github.com/pr3s3nt/poc/releases/download/acceptance-recordings/acceptance-human-kind-2026-09-29.webm) |
| 2026-09-29 | Orchestrator images deployed by the Orchestrator, then the in-cluster instance deploying the acceptance app; full browser window recorded | [Self-hosted Orchestrator on kind](2026-09-29-self-host-playwright-kind.md) · [MP4 release asset](https://github.com/pr3s3nt/poc/releases/download/acceptance-recordings/self-host-kind-2026-09-29.mp4) |

- [2026-10-13 — Terraform v2 Step 1 design verification](2026-10-13-terraform-v2-design.md) — documentation-only; read-only AWS identity, no v2 live acceptance.

- [2026-10-13 — A–D reconciliation và plan M04](2026-10-13-terraform-v2-reconciliation.md) — docs-only; gate 1 chờ người dùng duyệt trước code.

- [2026-10-15 — I04-12 AWS A02/A03](2026-10-15-i04-12-aws.md) — hoàn tất A02r2/A03r2; FAIL cũ giữ, xem biên bản bàn giao16-10.


- [2026-10-18 V04–V06 completion, handoff and pre-code coverage](2026-10-18-v040506-handoff.md) — V04/V05/V06 complete, including A02→clean→A03 and final-source post-removal A03; source/check reuse, failed history, ownership, costs and independent cleanup recorded.

- [2026-10-23 — Visual deployment review implementation](2026-10-23-visual-preview-implementation.md) — independent code review, desktop product HTTP/browser with fake execution adapters, disposable PostgreSQL and supported-format limits.

- [2026-10-23 — Deployment review fidelity correction](2026-10-23-visual-preview-fidelity.md) — actual prototype/runtime comparison at 1512px/1280px, UI correction and Tailscale HTTP deployment verification.

- [2026-10-23 — Preview connector and Application error diagnosis](2026-10-23-preview-errors-diagnosis.md) — exact reported Application, routing correction, legacy Environment guard and explicit demo inventory unavailability; 33-page read-only audit.

- [2026-10-23 — Persistent Preview Console on real kind](2026-10-23-preview-kind-live.md) — isolated PostgreSQL/Vault runtime, real three-workload/PostgreSQL/Redis deployment, exact code baseline, image update, restart/job persistence and product cleanup.

- [2026-10-23 — No-change Preview white screen](2026-10-23-preview-no-change-white-screen.md) — zero-value review guard, actual no-op payload regression, hook transitions and existing Application browser verification.

- [2026-10-23 — Collapsible sidebar and colored Preview](2026-10-23-sidebar-preview-space.md) — persistent desktop rail, 184px graph-width gain, colored SVG/type cards and preserved node/file/input state.

- [2026-10-23 — Node facts and readable connectors](2026-10-23-preview-node-facts.md) — typed safe database/port facts, larger cards, independent tracks/ports, focus control and real browser geometry checks.

- [2026-10-26 staging catalog bootstrap](2026-10-26-staging-catalog.md): missing-only seed, operator Playwright create/rerun and Connections UI retirement; local verification only.

- [2026-10-27 root e2e acceptance app through the UI](2026-10-27-e2e-acceptance-app-ui.md): staging-like local stack on kind `k8s-4f`, UI setup scripts and a passing acceptance application deploy; deployment retained.

- [2026-10-29/30 optional CD and infrastructure reconciliation](2026-10-29-delivery-ui-progress.md): real Fleet v0.15.2 ordinary-form UI lifecycle, handoff/recovery, self-heal/HPA, migration Job/CronJob, reviewed Terraform repair, validation and owned cleanup evidence.

- [2026-10-30 reconciliation merge](2026-10-30-reconciliation-merge.md) — schema v3, compatibility checks and execution limits.

- [2026-11-02: Platform-managed CD repositories](2026-11-02-platform-managed-cd.md).

- [Direct Definition bootstrap and acceptance — 2026-11-04](2026-11-04-direct-bootstrap.md).

- [HTTPRoute real domain through Traefik — 2026-11-05](2026-11-05-httproute-domain.md)
- [Public endpoint real domain, rename and schema 9 — 2026-11-05](2026-11-05-endpoint-domain.md)
- [Dev bootstrap acceptance app on an endpoint — 2026-11-05](2026-11-05-dev-endpoint-bootstrap.md)

- [Container volume/file UI — WC-22](2026-11-06-container-volume-ui.md).

- [Existing volume sources before creation — WC-23](2026-11-06-reuse-first-volumes.md).
- [2026-11-11 One Fleet bundle per Environment, versioned secrets — issue #67](2026-11-11-environment-bundle.md)
- [2026-11-11 Stuck StatefulSet recovery and Active Definition revision — issue #68](2026-11-11-stuck-statefulset.md)

- [2026-11-18 Combined Gateway/routes and synchronized Definition editor — issues #84/#87](2026-11-18-integrated-routes-editor.md).

- [2026-11-18 First-run Console and user-supplied Git platform setup — issue #89](2026-11-18-first-run-setup.md).
