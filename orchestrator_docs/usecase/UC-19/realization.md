---
id: UC-19-REALIZATION
artifact: use-case-realization
status: current
last_reviewed: 2026-12-08
related: [UC-19-SPEC, ADR-044]
---

# UC-19 realization — Chuẩn bị cụm cho Argo CD

Diagrams: [sequence](sequence.puml) ([PNG](sequence.png)), [VOPC](vopc.puml) ([PNG](vopc.png)).

## Participants

| Participant | Kind | Responsibility |
|---|---|---|
| `ClusterSetupController` | boundary | HTTP endpoints of [the contract](../../architecture/contracts/argocd-platform.md); session Organization/role |
| `HubService` | control | Hub Preview/Apply/adopt/remove; one hub per Organization |
| `SpokeService` | control | Spoke Preview/Apply/disconnect, address and identity checks |
| `AddonService` | control | Catalog status, add-on Preview/Apply, in-use guard |
| `ClusterOperationRunner` | control | Owner/fence/lease execution and unknown-outcome observation |
| `AddonCatalog` | entity | Embedded versioned catalog, Harbor mapping |
| `RegistrySettings` | entity | Harbor host/project/CA, write-only robot credential |
| `ClusterSetupRepository` | entity | Hub, spokes, add-ons, cluster operations (ADR-027 schema) |
| `KubernetesClient` | adapter | Server-side apply, reads, UID-guarded deletes on hub/spoke Connections |
| `ArgoCDObjects` | adapter | Cluster Secret, repository Secret, AppProject, Application on the hub |
| `HarborReader` | adapter | Existence checks of mirrored artifacts |

## Collaboration

1. Preview (HUB-01, SPK-02, ADD-02) reads one repository snapshot, the
   Connection, live cluster state through `KubernetesClient` and Harbor
   presence. It never writes. The token binds Organization, Connection version,
   catalog version, detected state digest and expiry.
2. Apply re-validates the token and creates a cluster operation with owner and
   fence. `ClusterOperationRunner` performs each step with a checkpoint;
   a transport failure after a mutating request records `OUTCOME_UNKNOWN`
   and the next attempt observes before writing.
3. Hub install: render catalog manifest with Harbor references → server-side
   apply (field manager `orchestrator-argocd`) → wait for availability →
   receipt.
4. Spoke connect: spoke objects through the spoke Connection → probe Job on
   the hub → cluster Secret through the hub Connection → receipt, or rollback of
   the objects just created. Steps that never ran are reported `SKIPPED`.
5. Add-ons: AppProject `orchestrator-addons` and one Application per add-on and
   cluster through `ArgoCDObjects`; status from Application sync/health plus
   catalog detection rules on the target cluster.
6. Guards (ERR-06, ERR-07) query delivery units (ADR-030 tables) and add-on
   in-use probes inside the same operation before any deletion.
