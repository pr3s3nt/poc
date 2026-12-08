---
id: OPS-HARBOR-MIRROR
artifact: operations-runbook
status: draft
last_reviewed: 2026-12-08
related: [ADR-044, UC-19-SPEC]
---

# Mirror the platform catalog into Harbor

Draft: the mirror command is implemented in phase 3 of
[issue #74](https://github.com/pr3s3nt/poc/issues/74). Until then this page
records the intended procedure of [ADR-044](../architecture/decisions/ADR-044-argocd-hub-and-spoke.md#2-platform-registry-git-and-the-air-gap).

Clusters have no Internet access. Every Argo CD and add-on chart or image comes
from the internal Harbor configured in **Nền tảng → Registry nội bộ**.

## Procedure

1. On a machine with Internet access and push access to the Harbor project,
   obtain the mirror list for the running product version from
   **Registry nội bộ → Danh sách mirror** (`GET /api/v1/platform/registry/mirror-list`).
   It lists each upstream reference, its digest and the derived internal reference
   `<harbor>/<project>/<upstream path>@<digest>`.
2. Run the mirror command with that list. It copies each artifact by digest
   (images and OCI Helm charts) and refuses an artifact whose digest differs
   from the list.
3. Re-open the relevant Preview in the Console; `ARTIFACT_MISSING` blockers must
   be gone.

Credentials (Harbor robot account, Git tokens) are entered only in the Console
or passed to the mirror command through private files; never commit them or
paste them into tickets or logs.
