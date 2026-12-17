---
id: OPS-ARGOCD-ENDPOINTS
artifact: operations-runbook
status: current
last_reviewed: 2026-12-16
related: [ENDPOINT-CONTRACT, ADR-043, ADR-045, UC03-DEFINITION-VERSIONS]
---

# Workload endpoints on Argo CD clusters

A workload gets a URL in the Console by declaring an `endpoint` resource
([endpoint contract](../architecture/contracts/endpoint.md)). The Console
writes the HTTPRoute with the workload manifests to Git; Argo CD applies it
([Argo CD GitOps](argocd-gitops.md)). The platform team owns the Gateway,
DNS and TLS of each cluster. Staging and Production run on different
clusters, so each cluster needs its own Gateway and Definition.

## 1. Gateway on each cluster

Any Gateway API controller works; the verification used Traefik v3 with the
Gateway API provider. Per cluster:

- the Gateway API CRDs (standard channel);
- the controller with RBAC to read Gateway API objects, Services,
  EndpointSlices and to update route status;
- one GatewayClass and one Gateway with an HTTP listener whose
  `allowedRoutes.namespaces.from` admits the application namespaces
  (`All`, or a selector that matches them).

Check: `kubectl get gateway -A` shows `PROGRAMMED True`.

## 2. DNS

Give each cluster an exclusive wildcard domain, for example
`*.stg.apps.example.com` and `*.prd.apps.example.com`, pointing at the
address that reaches that cluster's Gateway. A shared front proxy may route
by host suffix to each cluster. Names outside the Console go into the
Definition's `reservedNames`.

## 3. Definitions in the Console

The `endpoint` Definition (`endpoint` driver) reads its Gateway from a
`k8s-gateway` resource. Register one `k8s-gateway` Definition per cluster
(driver `echo`), matched to the Environments on that cluster:

```json
{
  "key": "gateway-staging",
  "resourceType": "k8s-gateway",
  "driverType": "echo",
  "criteria": [{"class": "default", "env_id": "staging"}],
  "driverInputs": {"values": {"variables": {"gateway": {
    "cluster": "${resources['k8s-cluster.default#environments.@app.@env'].outputs.cluster}",
    "rootDomain": "stg.apps.example.com",
    "scheme": "http",
    "gatewayName": "endpoint-gateway",
    "gatewayNamespace": "endpoint-gateway",
    "gatewaySectionName": "web"
  }}}}
}
```

Narrow `criteria` with `app_id` when only some applications use the cluster.

## 4. Select the Definition in deployed Environments

An Environment that already has a successful deployment keeps its Definition
selection frozen ([DV-01/DV-02](../usecase/UC-03/definition-versions.md)): a
new Definition is not used until it is selected. In **Environment settings**,
select the new `k8s-gateway` Definition for each such Environment, then
Preview. Preview must show the URL with the cluster's domain; a URL with
another cluster's domain means the old selection is still in use and the
route will never be accepted. New Environments use the matching Definition
without this step.

## 5. Workload and check

The developer adds the endpoint to the workload (`name`, `port` of a
`service.ports` entry, `path`), with the same value in Staging and Production
so promotion stays image-only. After Deploy:

- the Environment page shows the URL next to the workload;
- `kubectl -n <namespace> get httproute` shows the route with
  `Accepted=True` and `ResolvedRefs=True` for the Gateway, and an
  `argocd.argoproj.io/tracking-id` annotation;
- the URL opens the workload.
