---
id: DOC-INDEX
artifact: documentation-index
status: current
last_reviewed: 2026-11-18
---

# Documentation index

Index này giúp người và AI tìm bộ tài liệu nhỏ nhất, đúng thẩm quyền cho một
task. Nó chỉ điều hướng; không tự sở hữu product behavior, architecture hay
implementation status.

## Project entry points

- [Repository overview](../README.md)
- [AI agent workflow](../AGENTS.md)
- [Current project state](CURRENT_STATE.md)
- [Native application observability implementation](implementation/native-observability.md)
- [Native observability operations](operations/observability.md)
- [Project glossary](GLOSSARY.md)
- [Documentation rules](DOCUMENTATION_RULES.md)

- [Platform-managed delivery decision](architecture/decisions/ADR-033-platform-managed-delivery.md)
- [Simplified CD configuration decision](architecture/decisions/ADR-034-simplified-cd-configuration.md)
- [Simplified CD configuration verification](verification/2026-11-04-simplified-cd.md)
- [Rancher-compatible Fleet discovery and kind verification](verification/2026-11-04-rancher-fleet.md)
- [Platform-managed delivery verification](verification/2026-11-02-platform-managed-cd.md)

## Route by task

| Task | Read first |
|---|---|
| Bàn giao ứng dụng/UI/preview để người dùng mở thử | [Tailscale handoff](operations/tailscale-handoff.md) và quy tắc trong `AGENTS.md` |
| Bootstrap/seed cấu hình platform để sử dụng | [Bootstrap guide](../scripts/bootstrap/README.md), [local API seed on kind](operations/platform-seed.md) |
| Thêm/sửa kịch bản hoặc setup E2E | [E2E script guide](../e2e/README.md), rồi use case và runbook liên quan |
| Hiểu scope, mức hoàn thành hoặc limitation | [Current project state](CURRENT_STATE.md) |
| Tra cứu thuật ngữ | [Glossary](GLOSSARY.md) |
| Xây/sửa UI, mock hoặc prototype | [Shared UI design](architecture/ui/README.md), rồi UI của use case liên quan |
| Thay đổi UC-00 | [UC-00 context](usecase/UC-00/README.md) |
| Thay đổi UC-01 | [UC-01 context](usecase/UC-01/README.md) |
| Thay đổi UC-02 | [UC-02 context](usecase/UC-02/README.md) |
| Thay đổi UC-03 | [UC-03 context](usecase/UC-03/README.md) |
| Thay đổi UC-04 | [UC-04 context](usecase/UC-04/README.md) |
| Thay đổi UC-05 | [UC-05 context](usecase/UC-05/README.md) |
| Thay đổi UC-06 | [UC-06 context](usecase/UC-06/README.md) |
| Thay đổi UC-07 | [UC-07 context](usecase/UC-07/README.md) |
| Thay đổi UC-08 | [UC-08 context](usecase/UC-08/README.md) |
| Thay đổi UC-09 | [UC-09 context](usecase/UC-09/README.md) |
| Thay đổi UC-12 | [UC-12 context](usecase/UC-12/README.md) |
| Thay đổi UC-16 | [UC-16 context](usecase/UC-16/README.md) |
| Thay đổi UC-17 | [UC-17 context](usecase/UC-17/README.md) |
| Thay đổi UC-18 | [UC-18 context](usecase/UC-18/README.md) |
| Thay đổi UC-19 (giao ứng dụng qua Argo CD có sẵn) | [UC-19 context](usecase/UC-19/README.md) |
| Thay đổi shared architecture/domain | [Architecture index](architecture/README.md) |
| Thay đổi schema/constraint | [Database schema](architecture/database/schema.md) |
| Hiểu rationale của quyết định | [ADR index](architecture/decisions/README.md) |
| Làm hạng mục đang hoạt động | [Iteration index](iterations/README.md) |
| Làm vấn đề deferred/open | [Backlog index](backlog/README.md) |
| So thiết kế với code | [Implementation index](implementation/README.md) |
| So contract với Humanitec/Score | [Compatibility matrix](implementation/humanitec-compatibility.md) |
| Điều tra khác biệt design/code | [Known deviations](implementation/deviations.md) |
| Agent trực tiếp code/review/check; quy trình writer lịch sử | [Agent workflow runbook](operations/claude-tmux.md) |
| Build/run/troubleshoot | [Operations index](operations/README.md) |
| Xem bằng chứng execution | [Verification index](verification/README.md) |
| Kiểm requirement → design → test | [Traceability matrix](traceability/matrix.md) |
| Thay đổi cấu trúc tài liệu | [Documentation rules](DOCUMENTATION_RULES.md) |

## Canonical ownership

| Kind of information | Canonical owner | Không được thay thế bởi |
|---|---|---|
| Required use-case behavior | `usecase/UC-xx/specification.md` | Code, test, diagram, verification |
| Use-case collaboration | `usecase/UC-xx/realization.md` và diagrams | Implementation prose |
| Shared architecture/model | Artifact tương ứng dưới `architecture/` | Bản sao trong use case hoặc code comment |
| Database schema/constraint/enumeration | `architecture/database/schema.md` | Adapter hoặc migration prose |
| Accepted decision/rationale | ADR tương ứng | Plan, code hoặc discussion note |
| Current implemented scope/limitations | `CURRENT_STATE.md` | README, historical plan hoặc evidence |
| Open/deferred problem | Record tương ứng dưới `backlog/` | Current architecture |
| Design–implementation difference | `implementation/deviations.md` | Sửa ngầm canonical design |
| Design-to-code navigation | `implementation/code-map.md` | Product requirements |
| Actual implemented behavior | Source code và tests | Required behavior |
| Current work order | Active record dưới `iterations/` | Historical `plan.md` |
| Operational procedure | Record dưới `operations/` | Verification evidence |
| Result of one execution | Dated record dưới `verification/` | Current status hoặc requirement |
| Shared terminology | `GLOSSARY.md` | Định nghĩa cục bộ mâu thuẫn |
| AI working rules | Root `AGENTS.md` | Product docs |

## Conflict resolution

Khi hai nguồn mâu thuẫn, xác định loại thông tin rồi dùng bảng ownership; không
chọn nguồn chỉ vì mới hơn, dài hơn hoặc gần code hơn.

1. Xác định chính xác khái niệm mâu thuẫn.
2. Xác định canonical owner.
3. Phân loại nguồn là current, deferred, historical hay evidence.
4. Phân loại vấn đề: implementation defect, unrecorded requirement change,
   stale summary hay unresolved decision.
5. Sửa canonical owner trước, rồi cập nhật dependent artifacts/code/tests.
6. Nếu không đủ dữ kiện, ghi backlog khi thuộc scope và không tự đoán.

## DEVEX-ENV task entry

[Workload environment editor handoff](implementation/workload-environment-editor.md)
collects the approved UC-12/16 design, API contracts, implementation order and
acceptance scenarios for the unified table (implemented 2026-10-24), plus the
Name/Value-first ENV-UX refinement approved 2026-10-27.

## Major artifact indexes

Account diagnostics: start at [UC-04 DIAG-01..14](usecase/UC-04/specification.md#account-diagnostics--diag-0114),
then [the contract](architecture/contracts/account-diagnostics.md) and
[implementation/acceptance handoff](implementation/account-diagnostics.md).

- [Use cases](usecase/README.md)
- [Architecture](architecture/README.md)
- [Implementation](implementation/README.md)
- [Traceability and design gate](traceability/design-gate.md)
- [Operations](operations/README.md)
- [Verification](verification/README.md)
- [Backlog](backlog/README.md)
- [Iterations](iterations/README.md)

## Terraform v2 design route

Start with [ADR-014](architecture/decisions/ADR-014-terraform-v2-lifecycle.md),
then affected use-case specifications, [module contract](architecture/contracts/terraform-modules.md),
[state contract](architecture/contracts/terraform-state.md) and
[acceptance scope](operations/terraform-v2-acceptance.md). Full recovery, orphan
reconciliation and platform backup are explicitly deferred in D12–D14.

M04 đã hoàn tất ngày16-10-2026: [plan](iterations/M04-terraform-v2/README.md),
[rule reconciliation](implementation/v2-rule-reconciliation.md). Chặng 1 đã duyệt; quyết định 2026-10-14 bỏ điểm duyệt 2. I04-11
pass + video/estimate + cleanup sạch thì tự chạy AWS; quyết định2026-10-15
bỏ điểm duyệt cuối và yêu cầu sửa/check/chạy lại khi scenario thất bại.

Kết quả và cleanup cuối: [bàn giao M04](verification/2026-10-16-m04-completion.md).

## Bootstrap bằng Definitions trực tiếp — issue #33

[Implementation/approved scope](implementation/direct-bootstrap.md),
[config và cách chạy](../scripts/bootstrap/README.md),
[execution flow](../scripts/bootstrap/EXECUTION_FLOW.md) và
[smoke scenario](../e2e/scenarios/bootstrap-acceptance/README.md) và
[verified handoff](verification/2026-11-04-direct-bootstrap.md).
SchemaVersion 3 nhận input môi trường, bootstrap Definitions không cần Catalog
và deploy acceptance app ở cuối lệnh đầy đủ; schemaVersion 2 Catalog được giữ.

## Score authoring — issue #83

Namespace/provider inheritance and template-owned HTTPRoute — issue #84:
[accepted decision](architecture/decisions/ADR-043-namespace-placement-template-routes.md),
[contract/sequence](architecture/contracts/namespace-template-routes.md),
[implementation and live inspection](implementation/namespace-template-routes.md).

[Score admission and extensions](architecture/contracts/score-workload.md) defines
standard input, profile resolution and the unchanged infrastructure boundary.
[Implementation](implementation/score-workload.md) and
[verification](verification/2026-11-16-score-authoring.md) record feature-branch
status and baseline/runtime limits.

## Generic Workload and Template Driver

Approved replacement: [ADR-035](architecture/decisions/ADR-035-generic-workload-template-driver.md),
[contract](architecture/contracts/generic-workload.md). Implementation is in progress;
this route supersedes the Score/Render Bundle behavior below, not infrastructure.

## Git-owned Kubernetes manifest rendering

For the requested change after infrastructure provisioning, start with
[ADR-021](architecture/decisions/ADR-021-git-render-bundles.md), then
[Git bundle contract](architecture/contracts/git-render-bundles.md),
[implementation handoff](implementation/git-render-bundles.md) and
[real Playwright acceptance](operations/git-render-bundles-acceptance.md).
UC-03/05/06/07 RB requirements own behavior; implemented and accepted 2026-10-24
([verification](verification/2026-10-24-git-render-bundles.md)).
This route does not activate a roadmap iteration.

## Basic application logging and monitoring

[ADR-023](architecture/decisions/ADR-023-native-observability.md) and
[UC-09 TEL](usecase/UC-09/specification.md#native-application-observability--tel)
define the approved native collector slice of issue #1; read the
[shared contract](architecture/contracts/observability.md) for API/storage.
The mock is approved UI reference, not evidence of collection or retention.
[Real new-user acceptance](verification/2026-10-25-native-observability-live.md)
records the native Kubernetes end-to-end run, including product cleanup.

## Workload catalog, stateful storage và scheduled jobs — issue #24

Bắt đầu từ [implementation entry](implementation/workload-catalog.md), rồi
[spec extension](usecase/UC-16/workload-catalog-specification.md),
[contract draft](architecture/contracts/workload-catalog.md),
[UI](usecase/UC-16/ui/workload-catalog.md) và
[Passbolt deployment preparation](operations/passbolt-catalog.md).
Implementation đang nghiệm thu trên task branch; xem handoff để biết checks/gaps.
Route này không tự kích hoạt iteration hoặc cấp thêm quyền runtime.

Acceptance workload PVC/CronJob: [runbook](operations/acceptance-storage-schedule.md),
[browser observations](../e2e/scenarios/acceptance-storage-schedule/README.md).

ZIP module/render sources: [ADR-026](architecture/decisions/ADR-026-zip-source-upload.md), [UC-03](usecase/UC-03/README.md).
ZIP upload usage: [runbook](operations/zip-source-upload.md).

PostgreSQL versioned upgrades: [runbook](operations/postgres-upgrades.md).

Platform Git access: [UC-03 specification/contract](usecase/UC-03/git-access.md).

## Environment CD and reconciliation

Start with [ADR-030](architecture/decisions/ADR-030-delivery-reconciliation.md),
then [implementation route](implementation/delivery-reconciliation.md) and
[operator runbook](operations/delivery-reconciliation.md) for the
owning use-case specs, contracts, diagrams, schema, UI and acceptance gates.
[ADR-032](architecture/decisions/ADR-032-cd-only-manifests.md) requires a verified
CD binding per Environment for real deployments; Direct is historical only. Implementation is integrated into main; see Current state and
the merge verification for validation limits. This requested change
does not activate another roadmap iteration.

Versioned Git catalog releases (issue #28): [implementation route](implementation/catalog-releases.md).

Controlled Definition upgrades: [specification](usecase/UC-03/definition-versions.md), [implementation and limits](implementation/definition-versions.md), [verification](verification/2026-11-03-definition-versions.md).

Git-only issue #33 follow-up: [real Git inputs/PVC/idempotency acceptance and
final-success video](verification/2026-11-04-git-bootstrap-pvc.md).

Company staging and GitHub Enterprise: [bootstrap setup kit](../scripts/bootstrap/enterprise/README.md)
and [internal-AI handoff](../scripts/bootstrap/enterprise/AI_HANDOFF.md).

- [One Fleet GitRepo per Application](architecture/decisions/ADR-036-application-fleet-gitrepo.md).
- [Retire public routes and Application subdomains](architecture/decisions/ADR-037-retire-public-routes.md).

Complete workload configuration/defaults (issue #37):
[WD specification](usecase/UC-16/workload-defaults-specification.md),
[contract](architecture/contracts/workload-defaults.md).

[Hướng dẫn Add/Edit Workload và mặc định](operations/workload-authoring.md).

[Issue #37 verification and runtime limits](verification/2026-11-06-workload-defaults.md).

Template-only workload defaults: [ADR-039](architecture/decisions/ADR-039-template-owned-workload-defaults.md).
Stable template renderer pin across backend upgrades: [ADR-041](architecture/decisions/ADR-041-stable-template-renderer-pin.md).
- [Readable IDP application/repository/resource names](architecture/decisions/ADR-038-readable-idp-names.md).

## Configurable seed Organization — issue #47

[API seed installation procedure](operations/platform-seed.md#configurable-organization--issue-47)
covers credential-free identity preparation, first-Admin/backend configuration
and pre-import Organization checks.

[Organization seed verification](verification/2026-11-07-organization-seed.md)
records CLI/API, PostgreSQL, runtime rerun and full-check evidence for issue #47.

## Console authoring restrictions — issue #45

[Verification and remaining gate](verification/2026-11-07-ui-authoring-restrictions.md):
Workload import is hidden; Definition source selection is Git-only on Console.
Backend APIs and existing stored source revisions are unchanged.

Compatible security template and UI Online Boutique trial (issue #47):
[verification and remaining gates](verification/2026-11-07-compatible-security-boutique.md).

## Detailed Deploy and Recovery progress — issue #69

[UC-09 DP requirements](usecase/UC-09/specification.md#deploy-and-recovery-progress--issue-69),
[progress contract](architecture/contracts/deployment-progress.md) and
[UI design](usecase/UC-09/ui/screens.md#detailed-deployrecovery-progress--issue-69)
define the persisted timeline and Recovery checks.
[Implementation and acceptance gate](implementation/deploy-recovery-progress.md),
[original verification](verification/2026-11-11-deploy-recovery-progress.md),
[accepted main integration](verification/2026-11-12-deploy-recovery-progress-main.md).

## Workload UI/.env — issue #72

[Specification](usecase/UC-16/envfile-specification.md),
[acceptance runner](../e2e/scenarios/workload-envfile/README.md),
[verification and main baseline limits](verification/2026-11-11-workload-envfile.md).
Integrated into main after acceptance; see the
[merge/deployment record](verification/2026-11-11-envfile-main.md).

## Catalog document registration — issue #76

Synchronized editing of existing Definitions — issue #87:
[implementation and checks](implementation/definition-code-editor.md),
[CODE-01–06](usecase/UC-03/specification.md#sửa-definition-bằng-code--issue-87-approved-2026-11-18).

[Hướng dẫn viết và nhập file Type/Definition](operations/resource-catalog-files.md):
mẫu YAML/JSON, source pins, mapping, criteria, fallback và cách dùng tab nhập.

[UC-02 FILE](usecase/UC-02/specification.md#nhậpxuất-document--issue-76),
[UC-03 FILE](usecase/UC-03/specification.md#nhậpxuất-document--issue-76),
[browser scenarios](../e2e/scenarios/catalog-document/README.md) and
[verification / full-suite baseline limits](verification/2026-11-12-catalog-documents.md).

[Accepted main integration and rollout — issue #76](verification/2026-11-12-catalog-documents-main.md)
records the complete baseline comparison, preserved data and post-rollout checks.

## Definition Git document source — issue #79

[UC-03 GFILE](usecase/UC-03/specification.md#nguồn-git-trong-file-definition--issue-79),
[prepare/export API](usecase/UC-03/ui/api-mapping.md#git-document-preparationexport--issue-79)
and [file authoring guide](operations/resource-catalog-files.md) cover
url/ref/path authoring, explicit check then pinned registration and portable Git exports.

## Keycloak SSO — issue #77

[UC-00 SSO](usecase/UC-00/specification.md#keycloak-sso--issue-77),
[configuration/test lifecycle](operations/keycloak-sso.md),
[browser acceptance](../e2e/scenarios/keycloak-sso/README.md),
[feature verification](verification/2026-11-13-keycloak-sso.md),
[accepted main integration/local-mode rollout](verification/2026-11-17-keycloak-main.md).

## First-run setup — issue #89

[Approved behavior and design](usecase/UC-00/first-run-setup.md): operator-authorized
Console initialization and a platform guide with user-supplied Git catalog sources.

Setup [implementation/code map](implementation/first-run-setup.md) and
[operator procedure](operations/first-run-setup.md).

## Kubernetes installation package — issue #91

[Deployment architecture](architecture/deployment/kubernetes.md) owns independent
kind/staging/production packaging, manual Vault unseal and phase/ownership gates.
