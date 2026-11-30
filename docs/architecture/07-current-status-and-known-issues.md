# 07. Current status and known issues

This is a snapshot from 2026-11-02, at `master` = `origin/master` =
`11ffbfd`.

## Where the project stands

### Timeline

| When | What |
|---|---|
| 2024-04-12 | `v1.1.0` (`25207b1`), the last release tag. The published `opene/joviandss-csi:latest` image comes from this code era (old node code, `pkg/node/targetapi.go`). |
| 2024-04 to 07 | All feature work happened on `nfs-support`: NFS, clones, the node rework, the split of `pkg/driver` into `iscsi_driver.go` and `nfs_driver.go`, and the build-time protocol selection. It was never merged at the time. |
| 2026-10-02 | Static code review, `review/2026-10-02-code-review.md`, on pre-merge `master`. |
| 2026-10-17 to 21 | Maintenance on `master`: full module import path and the `jcom` alias (`1f1f814`), sidecars moved to `registry.k8s.io`, Talos patches, `doc/` renamed to `docs/` (`2d94828`). |
| 2026-10-27 to 28 | csi-sanity v5.6.0 runs against the **published image** (results in `kub-testing/`). Every Controller run ended in controller crashes (F1–F5). The Node run passed 14/15, and the failure was F6 (NodeStage idempotency). |
| 2026-10-28 | Design 0001 (merge `nfs-support`) and design 0002 (controller crash fixes) were written. The decided order is 0001 first, then 0002, then F6. |
| 2026-10-31 | **Merge commit `11ffbfd`.** It is pushed: `origin/master` is at the same commit. |
| 2026-11-01 | An image tarball of `11ffbfd` exists in `tmp/images/` (untracked). |

### Work files

- `docs/design/0002-rest-api-compliance-design.md` and `docs/design/0003-controller-crash-fixes-design.md` (split from the old 0002 on 2026-11-02) are **untracked**.
- `review/backlog.md` is **untracked**.
- `tmp/` is **untracked**.

### Open points

- **Verification of the merge.** 0001 requires that the merged iSCSI image
  does at least as well as the published one in csi-sanity on the test
  cluster (T1, success criterion S3). This repo has no record of T1
  results; check `kub-testing/project-status.md`. The node-side findings
  below suggest that the merged iSCSI node path has **regressed** compared
  with the published image.
- **0002 needs re-anchoring.** It cites pre-merge line numbers, and it
  says so. After the merge:
  - D5 (C6) is **already fixed**.
  - D4 (F4) moved to `iscsi_driver.go:497`.
  - Its open questions 2–5 and 7 are still open.
- **Other branches:** `nfs-support` and `node-volume-mounting-rework` are
  kept, and `origin/helm` has not been merged. Design 0001 plans to merge
  `helm` later under the same rules.
- **NFS** builds but has never been tested live. 0001 explicitly leaves it
  out of scope.

## Review findings on the merged code

The 2026-10-02 review was made before the merge. The table below records
what was re-checked by reading `11ffbfd`. Nothing was run.

### Still present

| ID | Where now | Effect |
|---|---|---|
| C1 / F4 | `pkg/driver/iscsi_driver.go:497` | **The iSCSI controller crashes on every successful DeleteSnapshot.** NFS is fine. |
| C2 | `pkg/driver/snaptoken.go:100,106,110` | Any ListVolumes or ListSnapshots call with a starting token crashes. |
| C3 | `pkg/rest/rproxy.go:138-161` | Any transport error crashes, so an unreachable appliance means a crash loop. |
| C4 | `pkg/rest/rproxy.go:123` | `SetBasicAuth` runs before `http.NewRequest`'s error is checked. |
| C7 / F2 | `pkg/controller/controllerplugin.go:406-414` | VolumeComply dereferences nil on any GetVolume error other than not-found. Together with F1 this means **every CreateVolume retry crashes**. |
| F1 | `pkg/rest/types.go:84` (and `:200`, `:560`) | `Encryption string` against the object that the appliance sends, so volumes cannot be decoded. |
| C8 | `controllerplugin.go:793-826` | ListSnapshots by ID has inverted logic and returns `nil, nil`. |
| C9 | `pkg/controller/listers.go:196,242` | Inverted `err != nil`. The `sd.CSIID()` call on nil crashes when the origin snapshot name starts with `s` and is not a CSI name, and a valid snapshot origin is never reported. |
| C10 / F3 | `controllerplugin.go:1009` | GetCapacity crashes because no logger is in the context. |
| C11 | `controllerplugin.go:964` | `m.Mode` is read on a nil access mode. |
| C13 | `app/joviandssplugin/main.go:124` | The `GetPluginServer` error is ignored, so `Run()` is called on nil. |
| C14 | `main.go` → `SetupControllerPlugin` | `--controller` without `--config` crashes. |
| C16 | `pkg/driver/snapid.go:139,147` | `ss_` snapshots panic in `Name()`. The `parseSDS` error is ignored. |
| C17 | `pkg/rest/rest.go` `SetupEndpoint` | A bad or missing `idletimeout`, or empty `addrs`, crashes the first REST call. |
| D5 | `iscsi_driver.go`, `nfs_driver.go` `cleanIntermediateSnapshots` | Every clone-less snapshot whose name starts with `v` would be deleted. It is not reached today because of D7 and the NFS type bug below. |
| D7 | `pkg/rest/entrielisters.go:53` | The per-volume zvol snapshot listing is a stub. iSCSI ListSnapshots by volume is empty, and intermediate snapshot cleanup never runs. |
| D8, D9 | `listers.go`, `lunid.go`, `snapid.go` | A clone's content source is wrong. Underscores are dropped from `Name()`. |
| K1–K10 | controller and driver | Capacity semantics, broken pagination, ValidateVolumeCapabilities always confirming, no retry after cleanup, rollback deleting the target by the wrong name (`iscsi_driver.go:610`), and more. |
| R1–R3 | REST | No failover or tries. The 202 poll has no sleep. The hard-coded test regex in `errors.go`. |
| S1, S2, S4–S6 | REST, manifests | TLS not verified. Secrets in DEBUG logs. Privileged controller. Broad RBAC. |
| P1–P3 | server, identity | No panic recovery and no graceful stop. Node processes advertise CONTROLLER_SERVICE. Log files are opened without `O_APPEND`. |
| B1, B2, B5 | deploy, config | The iscsiadm path defaults to Talos. Socket path and naming. Config keys (`logpath` vs `logfile`, `endpoint.pool`). |

### Fixed by the merge

- **C6:** CreateSnapshot and DeleteSnapshot now use `rErr`.
- **D4:** the restore error is no longer shadowed (`createNewVolume`
  assigns to the outer `err`).
- **D6:** the counter is no longer shadowed in `listers.go`.
- **B3 (partly):** the sidecars now come from `registry.k8s.io`, though at
  the same old versions.

### No longer applicable: code moved to dead files

C12, D1–D3 and N1–N5 point into `pkg/node/targetapi.go`, which nothing
calls any more. They still describe the **published image**. For the
merged node code, see the next section. Some of the problems carried over
in a new form.

## New findings from this study (merged code, not yet in the review)

All of these come from reading the code only. Confirm each one on the test
cluster before fixing it.

| ID | Where | Defect | Likely effect |
|---|---|---|---|
| NN1 | `pkg/node/nodeplugin.go:140` `NodeUnstageVolume` | It only unmounts the staging path. It never logs out of iSCSI and never deletes the node record. `ISCSiUnStageVolume` exists but cannot be called, because the unstage request has no publish context. | iSCSI sessions leak on every detach. The controller then deletes the target under a live session. |
| NN2 | `pkg/node/iscsi_stage.go:85` | `iscsiadm -m discovery -t <iqn>`. In iscsiadm, `-t` is the discovery *type* (`sendtargets`, `isns`, `fw`). | Discovery probably fails on every portal. **Check this first.** If it does fail, iSCSI staging never works on the merged code. |
| NN3 | `iscsi_stage.go:119-122` | If every portal fails discovery or login, the function returns `nil`. | NodeStage reports success with nothing mounted. The pod writes into the empty staging directory on the node's root filesystem. |
| NN4 | `iscsi_stage.go` | The plugin does not wait for `/dev/disk/by-path/…` to appear after login (`waitForPathToExist` is unused), and it is not idempotent: a retry with a live session fails at login, and the node record is deleted. | Intermittent stage failures. This is F6 in a new form. |
| NN5 | `iscsi_stage.go` → `host.go` `FormatMountVolume` | The access type is not checked. For a block capability `GetMount()` is nil, so the fsType is empty and FormatAndMount formats the device as ext4. The controller does not reject block either. | Review D1 carries over: a `volumeMode: Block` PVC gets formatted. NodePublish then refuses block, too late. |
| NN6 | `pkg/driver/nfs_driver.go:302` | `cleanIntermediateSnapshots` asserts `[]jrest.ResourceSnapshot`, but the NFS listing returns `[]ResourceNASVolumeSnapshot`. | The type assertion always fails, so NFS intermediate snapshots are never cleaned and every busy delete returns the original error. |
| NN7 | `pkg/rest/entrielisters.go:198` | The per-NAS-volume snapshot listing requests `nas-volumes/<v>` and not `…/snapshots`. | It probably returns the volume instead of its snapshots, so NFS ListSnapshots by volume is wrong. **Unverified:** check the v3 API. |
| NN8 | `pkg/controller/controllerplugin.go:158-172` | The iSCSI build without an `iscsi:` config section leaves `cp.d` nil and returns no error. | The first RPC dereferences a nil interface and crashes. |
| NN9 | iSCSI publish and NFS share | `node_id` is ignored. There is no initiator ACL and no CHAP on the target, and no client restriction on the NFS share (`all_squash` only). | Any host on the storage network can attach any published volume, or mount any share. |
| NN10 | `pkg/node/nfs_publish.go` | Dead code that also ignores the `BindVolume` error. | Nothing today. Delete it, or wire it and check the error. |
| NN11 | `pkg/identity` + manifests | Both containers run `--identity`, and both advertise CONTROLLER_SERVICE. | Spec deviation, probably harmless. |

## Suggested next steps

These follow the decisions already made (0001, then 0002, then F6) and add
what the merge changed:

1. Find out whether T1 (csi-sanity on the merged image) has run, and
   record the result. If iSCSI node staging fails, NN2 and NN3 are the
   first suspects.
2. Re-anchor 0002 to `11ffbfd`. D5 is done and D4 moves. Consider adding
   C2, C3 and NN8: they are just as small, and each takes the controller
   down.
3. Write a node design that replaces F6. Its scope:
   - NN1–NN5.
   - Where to keep the stage context for NodeUnstage, for example a small
     file in the staging directory as the old `starget` did, or a lookup
     with `iscsiadm -m session`.
   - Idempotency, and waiting for the device.
4. Delete the dead code in a separate commit after the fixes:
   - `targetapi.go` and `target.go`
   - `nfs_publish.go`
   - the unused `*UnStageVolume` functions
   - `controller/config.go` and `lunid.go_tmp`
   - `StorageInterface`, `lockVolume`, `getRandom*` and `snapshotToken`
5. Add `go vet` and a csi-sanity job (review "Suggested order of work").
   Most of the shadowing and nil bugs above would have been caught.
