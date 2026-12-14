---
id: OPS-HARBOR-MIRROR
artifact: operations-runbook
status: current
last_reviewed: 2026-12-08
related: [ADR-044, UC-19-SPEC]
---

# Mirror the platform catalog into Harbor

Clusters have no Internet access. Argo CD, the spoke probe and every cluster
add-on come from the internal Harbor configured in **Cài đặt nền tảng →
Registry nội bộ** ([ADR-044 §2](../architecture/decisions/ADR-044-argocd-hub-and-spoke.md#2-platform-registry-git-and-the-air-gap)).
The catalog is embedded in the product release; mirror it again after every
upgrade that changes the catalog version.

## What is mirrored

The mirror list (`GET /api/v1/platform/registry/mirror-list`, also downloadable
from **Registry nội bộ**) has one entry per artifact:

| Kind | Upstream | Internal repository |
|---|---|---|
| `IMAGE` | Upstream image, copied by digest with every platform manifest of an index | `<project>/<upstream path without registry host>` |
| `CHART` | Release `.tgz` (`source`, `sourceSha256`), pushed as an OCI Helm chart | `<project>/charts/<name>` |
| `FILES` | Release manifest file (`source`, `sourceSha256`), pushed as an OCI artifact with one uncompressed tar layer | `<project>/k8s-manifests/<name>` |

Charts and files are packaged deterministically (fixed config, tar entries with
time 0 and mode 0644), so their pushed digest equals the catalog `digest`. Argo
CD resolves charts by tag; the Console's artifact check therefore also requires
the tag to name the pinned digest.

## Procedure

1. On a machine with Internet access and push access to the Harbor project, use
   the `mirror-catalog` command built from the **same release** as the Console:

   ```sh
   cd backend && go build -o mirror-catalog ./cmd/mirror-catalog
   ./mirror-catalog -registry <harbor host[:port]> -project <project> \
     -username <account with push access> -password-file <private file> \
     [-ca-file <Harbor CA PEM>]
   ```

   The command verifies each image digest and each release file SHA-256,
   refuses any mismatch and skips artifacts already present with the pinned
   digest, so it is safe to re-run. `-dry-run` only lists missing artifacts and
   exits non-zero if any is missing.
2. Re-open the relevant Preview in the Console; `ARTIFACT_MISSING` blockers must
   be gone.

Recommended Harbor settings for the project: private, **tag immutability** for
`charts/**` and `k8s-manifests/**` (a re-pushed tag would no longer match the
pin), and a robot account with pull only for the Console. The push account is
used only by this command.

Credentials (Harbor accounts, Git tokens) are entered only in the Console or
passed to the command through private files; never commit them or paste them
into tickets or logs.
