---
id: UC-19-UI-SCREENS
artifact: use-case-ui-screens
status: current
last_reviewed: 2026-12-08
related: [UC-19-SPEC, UC-04]
---

# UC-19 screens

Reuse the Platform shell, the **Tài khoản hạ tầng** list/detail pages and the
existing Preview → confirm pattern. Follow [shared UI design](../../../architecture/ui/README.md);
no new top-level navigation. Short labels; explanations go to help text.

## Tài khoản hạ tầng — list

Add one column **Vai trò CD** for Kubernetes accounts: `Cụm quản trị`,
`Cụm đích`, `Cụm quản trị · Cụm đích` or empty. Status chips reuse existing
tones (ready, pending, failed).

## Tài khoản Kubernetes — detail

New section **Argo CD**:

- No role: buttons **Đặt làm cụm quản trị** and **Kết nối làm cụm đích**
  (the latter disabled with a reason until a hub is READY).
- Hub: Argo CD version, status, list of connected spokes, buttons
  **Nâng cấp** (only when the catalog has a newer version) and **Bỏ vai trò**.
- Spoke: Argo CD address, last check time, button **Ngắt kết nối**.

The Preview panel lists objects to create/change, checks (SAN, identity, Harbor
artifacts) and blockers, then **Xác nhận** / **Quay lại**. A running operation
shows progress steps like deployment progress.

## Thành phần cụm

A tab on the Kubernetes account detail. One table: add-on, version, status,
action. Actions depend on status: **Cài**, **Nâng cấp**, **Nhận quản lý**,
**Gỡ**; none when managed by another Console. Same Preview panel. Only Internal
(Kubernetes) accounts have the tab (`?tab=addons`); actions stay disabled with a
one-line note until the account is a READY spoke. Required add-ons show as
`Cần: …` under the name.

## Platform settings — Registry nội bộ

Under existing platform settings: Harbor host, project, CA bundle (optional),
robot username and password (write-only, shown as “Đã lưu”). A link to the
mirror list download.

## CD configuration

The provider choice shows **Argo CD** first and selected when a hub is READY;
**Fleet** remains available. Argo CD needs only the Git Connection; target
clusters come from Resource Definitions, so the form preselects the hub account
and hides **Tìm cấu hình trên cluster** (Fleet topology discovery).
