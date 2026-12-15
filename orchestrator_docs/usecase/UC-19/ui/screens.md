---
id: UC-19-UI-SCREENS
artifact: use-case-ui-screens
status: current
last_reviewed: 2026-12-15
related: [UC-19-SPEC, UC-04]
---

# UC-19 screens

Reuse the Platform shell and the existing **Cấu hình CD** page and form. Follow
[shared UI design](../../../architecture/ui/README.md); no new navigation, no
section on the infrastructure account pages. Short labels; explanations go to
help text.

## Cấu hình CD — form, provider Argo CD

Fields in order:

1. **Kết nối Git** — existing Git Connection select.
2. **Tài khoản đọc Argo CD** — select of READY Kubernetes infrastructure accounts.
   Help: “Tài khoản chỉ cần quyền đọc Application trong namespace của Argo CD.”
3. **Namespace Argo CD** — text, default `argocd`.
4. **Repo chỉ mục** — text, default `orch-argocd-index`. Help: “Repo do platform
   team tạo; Argo CD đọc danh sách Environment từ đây.”
5. **Tên cụm trong Argo CD** — a compact table: one row per READY Kubernetes
   infrastructure account (account name, input). Empty rows are not saved.
   Help: “Tên cụm đã đăng ký trong Argo CD (`argocd cluster list`).”

Fleet topology discovery (**Tìm cấu hình trên cluster**) is not shown for
Argo CD. Self-heal is not offered.

## Cấu hình CD — detail, provider Argo CD

Below the existing configuration summary, a section **ApplicationSet** with a
read-only code block of the sample and a **Sao chép** button. One line of help:
“Platform team áp một lần vào namespace Argo CD.” Link to the runbook.

## Deployment progress and errors

Unchanged screens (UC-06). Preview code `ARGOCD_CLUSTER_UNMAPPED` and
deployment failure code `JOB_UNSUPPORTED` have Vietnamese messages. Argo CD
delivery failures (`ARGOCD_APPLICATION_MISSING`, `ARGOCD_SYNC_FAILED`) are
delivery observation reasons shown in the deployment progress.

## Removed

The **Argo CD** section and the **Thành phần cụm** tab of the infrastructure
account pages, the **Registry nội bộ** settings and the hub preselection of the
CD form.
