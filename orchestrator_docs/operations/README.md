---
id: OPERATIONS-INDEX
artifact: operations-index
status: current
last_reviewed: 2026-12-16
---

# Operations index

[Viết và nhập file Resource Type / Resource Definition](resource-catalog-files.md)
hướng dẫn YAML/JSON, upload/paste qua tab nhập, source pin, mapping và xử lý lỗi.

Khi đưa ứng dụng/Console/UI cho người dùng thử, làm theo
[bàn giao qua Tailscale](tailscale-handoff.md): gửi URL đã mở kiểm tra trên browser,
giữ dịch vụ hoạt động và cung cấp đúng trang cần thử.

Trước khi thêm runner E2E/setup mới, dùng [quy ước thư mục E2E](../../e2e/README.md).
Scripts nằm dưới `e2e/`; procedure vẫn ở index này và evidence ở `verification/`.
Các runner hiện có giữ đường dẫn cho tới migration/refactor liên quan.

[Hướng dẫn trang Thêm/Sửa Workload](workload-authoring.md) đi từ chọn template,
giá trị mờ, container/Service/storage/CronJob tới lưu draft → Preview → Deploy;
bao gồm xử lý lỗi và cách quản lý default qua Git.

[Generic Terraform resource completion on kind](terraform-completion-kind.md)
verifies UC-08 BR-10 with real Git modules and the full application, including
shared/private resources, valid updates and product cleanup.

[Application deletion acceptance](application-deletion-acceptance.md) runs the

- [Xóa một Application thử nghiệm khỏi PostgreSQL](application-database-purge.md)
UC-18 Developer deletion at the end of the existing kind and AWS A02 harnesses.

[Acceptance app PVC/CronJob](acceptance-storage-schedule.md) describes the
opt-in volume test file and scheduled PostgreSQL receipts, with browser
observations separate from authorized Kubernetes lifecycle verification.

[Independent kind/staging/production installations](../../deploy/kubernetes/README.md)
provide the phased Kubernetes operator procedure, PostgreSQL/Vault TLS, manual
unseal, retained-data backup and upgrade. Staging/production execution remains an
operator action; agent verification uses an isolated kind namespace.

| Environment | Runbook | External mutation |
|---|---|---|
| Application telemetry | [Native logging/monitoring](observability.md) | Read-only collector; Metrics Server/RBAC/database preparation is an explicit operator action |
| Local fake adapters | [Local development](local.md) | No cluster/cloud mutation |
| Offline staging providers | [Image check and staging configuration](terraform-offline.md) | Local image build/check; staging rollout is a separate operator action |
| Personal-machine containers | [Docker Compose](docker-local.md) | Local Docker volumes; cluster mutation only on explicit deploy |
| UC-09 review video | [Human-paced local recording](local.md#uc-09-human-paced-review-recording) | Local browser/display only; publish reviewed evidence separately |
| Existing kind cluster | [kind verification](kind.md) | Creates a run-specific namespace and workloads |
| Orchestrator on Kubernetes | [Install and upgrade](../../deploy/kubernetes/README.md) | Shared installer for kind, staging and production |
| Persistent Preview Console | [Preview on kind](preview-kind.md) | Separate local services; deployment is explicit |
| AWS | [AWS verification](aws.md) | Creates paid VPC/EKS/Aurora/ECR resources, then destroys them |

[Đổi Secret Store của Environment](secret-store-change.md) là thủ tục PE/Admin
theo ADR-042; Developer chọn kho lần đầu nhưng không đổi kho.

[UC-12 Vault on kind](vault-kind.md) documents the persistent Vault release,
VSO, its sealed/init handoff and the legacy Agent Injector. It is separate from
the run-scoped kind verification cleanup procedure.

[Triển khai acceptance app thủ công lên k8s-4f](acceptance-app-manual-k8s4f.md)
hướng dẫn Connection, Vault/VSO, Secret Store, image và FE/BE/PostgreSQL qua Console.
Ứng dụng được giữ lại sau khi thao tác; không có cleanup tự động như E2E runner.

[Môi trường dev K8S-4F mới](k8s4f-dev.md) phân biệt cụm vật lý `kind-k8s-4f`
và Connection mới `K8S-4F` (`k8s-4f-2`) với Connection cũ trên `idp-internal`;
ghi cách truy cập IDP, frontend và dữ liệu được giữ lại.

[Fleet GitRepo on kind](fleet-gitrepo-kind.md) documents the optional
Harbor-image workload delivery path and its separate Git/registry credentials.

[Orchestrator PostgreSQL on kind](postgres-kind.md) documents the dedicated
persistent database installed for the future system store and Terraform state.

[Self-hosted Orchestrator on kind](self-host-kind.md) documents the container
images and the recorded flow in which the Orchestrator deploys itself and then
the acceptance app.

Runbook là procedure hiện hành. Kết quả của từng execution phải được ghi thành
dated record mới trong [verification index](../verification/README.md), không
ghi đè runbook hoặc evidence cũ.

[Codex điều phối Claude qua tmux](claude-tmux.md) quy định procedure code/review/validation/commit/push và cleanup session riêng của task.

- [Terraform v2 acceptance and authorized execution](terraform-v2-acceptance.md) — required live Web Console/app flow, real adapters and ownership cleanup.

- [Terraform module GitHub sources](terraform-module-sources.md): published modules, Definition authoring and isolated verification.

- [Argo CD GitOps for the platform team](argocd-gitops.md) — install, cluster registration, ApplicationSet and read-only account for ADR-045/UC-19.
- [Workload endpoints on Argo CD clusters](argocd-endpoints.md) — Gateway, DNS, `k8s-gateway` Definitions and Environment selection so the Console shows a workload URL.
- [One shared Vault for workload clusters](vault-shared-clusters.md) — one Kubernetes auth mount and one secret store per cluster, so Staging and Production share a Vault but not access.
- [Public routes: Ingress or Gateway API HTTPRoute](public-routes.md) — ADR-024 runtime flags and staging Gateway setup.
- [Git render-bundle real acceptance](git-render-bundles-acceptance.md) — required new isolated kind/Compose Playwright procedure; runner is an implementation deliverable, no fake-adapter acceptance.

[Kubernetes staging catalog bootstrap](staging-catalog.md) — Types-only startup và Playwright đăng ký catalog sau Driver Account `k8s-4f`.

- [Passbolt qua workload catalog — preparation, chưa executable trước feature gates](passbolt-catalog.md).

ZIP source preparation: [module and render-bundle upload](zip-source-upload.md).

PostgreSQL versioned upgrades: [runbook](postgres-upgrades.md).

[Optional CD and drift reconciliation](delivery-reconciliation.md) — runtime flags, verified binding/Environment flow, reviewed repair, owner-only retention and recovery boundaries.
