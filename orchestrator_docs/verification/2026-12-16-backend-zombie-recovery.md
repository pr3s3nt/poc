---
id: VER-2026-12-16-BACKEND-ZOMBIE-RECOVERY
artifact: verification-record
status: current
last_reviewed: 2026-12-16
---

# Backend process exhaustion and deploy recovery — issue #121

## Scope

Branch `features/backend-zombie-recovery` (`00620b5f`, `65adbc06`) on the
retained kind Console. Behavior:
[Terraform state contract](../architecture/contracts/terraform-state.md)
(locks of a stopped invocation; recovery of an interrupted operation).

## Incident

The backend ran as PID 1 without a reaper. git 2.49 detached automatic
maintenance after fetches and commits; the orphans became zombies (about 15
per minute) until the container reached its process limit. A Terraform plan
then died holding its state lock: the retry was refused by that lock
(`PLANNING failed (BACKEND)`), the operation became INTERRUPTED, and recovery
answered 500 because the claim cannot end while a lock is held.

## Automated checks

- New tests with real PostgreSQL and Terraform 1.9.8: state store release of
  stopped and recovered locks, executor retry and terminal failure, HTTP
  recovery, error mapping, git maintenance in the foreground. With the fix
  disabled they reproduce the incident (500; `PLANNING failed (BACKEND)`).
- Affected packages locally: 19 failures, identical on `main` `65570f07` in
  the same environment (renderer, baseline and upgrade fixtures, missing
  PostgreSQL client tools).
- Product CI backend job: 105 failing entries, identical to `main` run
  `49549689408`.

## Kind rollout

| Step | Result |
|---|---|
| Installer upgrade | Refused while the interrupted operation existed (by design); backend image rolled out first, installer upgrade after recovery succeeded |
| PID 1 | `tini` |
| Recovery of the stuck Production deploy in the Console | RECOVERED, fence advanced, no state lock or held operation left |
| Promotion preview | Loaded; image-only change, deploy enabled |
| Processes, sampled every 10 minutes from 08:41 UTC | 35–42 tasks, 0 zombies (before the fix: over 4 000 zombies) |
