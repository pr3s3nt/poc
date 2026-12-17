---
id: VER-2026-12-16-ARGOCD-ENDPOINTS
artifact: verification-record
status: current
last_reviewed: 2026-12-16
---

# Workload endpoints on Argo CD clusters — issue #122

## Scope

Retained kind Console (`main` code plus the issue #121 backend), the two
Argo CD test clusters of issues #118/#120 and the application of issue #120.
Configuration only; no product code changed. Behavior:
[endpoint contract](../architecture/contracts/endpoint.md),
[DV-01/DV-02](../usecase/UC-03/definition-versions.md),
[runbook](../operations/argocd-endpoints.md).

## Platform preparation

- Traefik v3.7.17 (Gateway API provider), GatewayClass and one HTTP Gateway
  admitting all namespaces on each test cluster; both `PROGRAMMED True`.
- One wildcard domain per cluster through a front proxy that routes by host
  suffix to that cluster's Gateway; the Console cluster's existing Gateway
  stays the default route.
- Two `k8s-gateway` Definitions (driver `echo`), each matched to one
  Environment of the test application.

## Observations

| Step | Result |
|---|---|
| Endpoint added to `frontend` (same value in both Environments), Staging Deploy before selecting the new Definition | Preview and Console showed a URL of the Console cluster's domain; Deploy FAILED (route bound to a Gateway absent from that cluster). Expected under DV-02: the deployed Environment kept its frozen selection |
| New `k8s-gateway` Definition selected in each Environment's settings, Staging Deploy | SUCCEEDED; Console shows the Staging URL; HTTPRoute `Accepted=True`, `ResolvedRefs=True`, Argo CD tracking annotation; the reservation of the failed attempt was released |
| Production Deploy | SUCCEEDED; Production URL shown and served |
| Browser: Console links of both Environments | Open the application; all five checks PASS |
| Promotion preview after a new Staging image | Image-only change, `Deploy to Production` enabled |
| Earlier endpoint of the Console cluster | Served again through the same front proxy |

## Limits

HTTP only; test DNS, not a public domain. Promotion with the endpoint is
left to the user acceptance. The Environment page still shows the previous
recovery notice after a later successful deployment.
