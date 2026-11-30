# ADR 0003: consistency, correctness and readiness to be implemented

Date: 2026-11-29. Record: `docs/adr/0003-iscsi-csi-operational-compliance.md`,
uncommitted working copy (11,853 lines, SHA-256 `237485e7…`). Code:
`03fc012`; the commits and the working tree since then change no code. Read
only: `../jdss-rest-api-spec` at `68a30e5`, the CSI specification at tag
`v1.9.0` (`../kub-spec`), and the logs of cycle `20261123-231354` in
`../kub-testing`. Also read: csi-test v5.6.0, k8s.io/mount-utils v0.30.0 and
external-provisioner v2.1.2.

Line numbers without a file name refer to the record. Code lines refer to
`03fc012`.

## Method

- The record was read in full. The code of Dead code was checked through its
  diffs.
- `check_record.py` and `check_names.py` were run on the record.
- The 39 diffs of Code segments and the 15 of Dead code were extracted,
  applied to a copy of `03fc012`, and merged in the order of What changes.
- The merged trees were built, tested and vetted with Go 1.26.10 on a second
  machine.
- Behaviour was checked against the recordings, the specification, csi-test,
  the mount library and the provisioner's source.

Limits: no appliance was used, csi-sanity was not run and no node code was
run. `pkg/node` has no unit tests. The NFS build was only compiled. The
record's `file:line` citations and the findings of its Appendix were not
checked one by one.

## Verdict

**Not ready to be implemented as written.** The record is coherent, and its
planned code builds once merged. As specified, it has one blocker and four
serious faults of behaviour.

| Stage | What to settle first |
|---|---|
| 1 | finding 4 |
| 2 | nothing found; it can start |
| 3 | findings 7 and 9, and the test file of finding 11 that stage 3 breaks |
| 4 | findings 1, 2 and 6, with findings 10 and 11 |
| 5 | findings 3, 5 and 8, with finding 10 |
| 6, 7 | nothing blocking found |

## Summary

| # | Severity | Stage | Finding |
|---|---|---|---|
| 1 | Blocker | 4 | A claim in decimal units, such as `1G`, can no longer be provisioned |
| 2 | High | 4 | A restore or clone into a larger size, interrupted before the grow, stays stuck |
| 3 | High | 5 | A failed file system grow turns into success on the retry |
| 4 | High | 1 | A repeated NodeStageVolume fails from stage 1 until stage 5 |
| 5 | High | 5 | An identical repeat with the mount flag `ro` answers AlreadyExists |
| 6 | Medium | 4 | A repeated ControllerPublishVolume relies on an unrecorded reply |
| 7 | Medium | 3 | The lab pool holds volumes with Proxmox names that the new name reader takes as the plugin's |
| 8 | Medium | 5 | A mount that cannot be checked can no longer be unstaged or unpublished |
| 9 | Low | 3 | The name segment lacks a check that its item and its diff have |
| 10 | Low | 4, 5 | A capability without an access type is accepted |
| 11 | Low | 3, 4 | Table 8 leaves out two test files that break |

## Blocker

### 1. A claim in decimal units can no longer be provisioned

**Where.** `impl_plugin_ctrl_create_volume_answers_source_and_size`: the size
is the larger of the required size and 16 MiB (line 1556), and every reply
holds the size read back from the appliance (line 1567). The diff: line 7450.

**What happens.** JovianDSS gives a zvol the requested size rounded **down** to
whole blocks. The plugin sends no `blocksize`, so a block is 64 KiB. A claim
of `1G` requires 1,000,000,000 bytes. The volume gets 999,948,288, and the
reply would say so. csi-provisioner v2.1.2 takes a smaller volume as a
failure: it deletes the volume and tries again. Every try ends the same way,
so no PersistentVolume is made. The same holds for `10G`, `500M` and any other
size that is not a multiple of 65,536.

Today such a claim is provisioned, because CreateVolume answers the requested
size (`pkg/controller/controllerplugin.go:384-396`, `:560`). The volume is
slightly smaller than the PersistentVolume says.

**Evidence.**

- jdss-rest-api-spec,
  `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST.tsp`: "The zvol
  gets the size rounded down to whole blocks".
- Run `20261126-151339`, `volume-size-blocksize-thick.hurl`, thick zvols with
  the default block size, as the plugin makes them: 65537 read back as 65536,
  1000000 as 983040, 1073741825 as 1073741824.
- The same run, `volume-enum-values.hurl`: `1e+9` read back as 999948288.
- external-provisioner v2.1.2, `pkg/controller/controller.go:767-783`:
  `respCap < volSizeBytes` calls the cleanup and returns
  `ProvisioningInBackground`. The required size is the claim's `Value()`
  (`:581`, `:595`), not rounded.

**Why no test would show it.** csi-sanity asks for 10 GiB by default
(`pkg/sanity/sanity.go:206`), and the lab passes it 1 GiB (kub-testing,
`tests/csi-sanity/sanity_runner/run.py:37`). Both are multiples of the block,
as every `Gi` size is. No Testing step asks for any other size.

**Also.** The grow of question 66 sends the required size unrounded. Only a
grow from 1 to 2 GiB was recorded. A repeated CreateVolume of a volume that
came out smaller answers AlreadyExists (`controllerplugin.go:453`).

**Fix.** Round the chosen size up to a multiple of the block size, before the
create and before the grow. A multiple of 1 MiB fits every block size that
JovianDSS accepts. Check the limit after rounding, and answer OutOfRange above
it. Add a Testing step with a claim in decimal units.

## High

### 2. An interrupted restore or clone stays stuck

**Where.** The same item (lines 1561-1566) and question 74.

**What happens.** A volume made from a source is cloned at the source's size,
and grown by a second request. Only a failed grow deletes it. It stays at the
source's size when:

- the controller stops between the clone and the grow;
- the clone request fails in the plugin after the appliance made the clone,
  through a timeout or a connection reset;
- the delete that follows a failed grow fails as well.

Every retry then finds the volume. `VolumeComply` answers AlreadyExists,
because the volume is smaller than required, and the claim is never
provisioned. Question 74 expects that a retry starts from nothing.

**Fix.** On the path of an existing volume, grow a volume whose origin is the
requested source and which is smaller than required. Add a Testing step that
stops the call between the clone and the grow.

### 3. A failed file system grow turns into success

**Where.** `impl_plugin_node_stage_finds_session_waits_for_device_and_mounts`:
step 1 compares an existing mount, answers and runs no command (line 1838). The
diff returns early for a mount (lines 8638-8640) and grows only after a new
mount, which it leaves in place on failure (lines 8683-8686).

**What happens.** The grow fails, or the call's time is up, which runs no
cleanup (line 1979). The retry finds the mount and answers OK. The file system
keeps the source's size. CSI makes the resize the plugin's task "at (or
before) the `NodePublish` call" (question 81 quotes it).

**Fix.** On the path of an existing mount, run `NeedResize` and `Resize` as
well.

### 4. Stage 1 breaks a repeated NodeStageVolume until stage 5

**Where.** `impl_plugin_node_stage_fails_when_no_address_logs_in` and its diff.
Exit status 15 is handled only in stage 5 (lines 1812-1815).

**What happens.** A login to a target with a live session exits with status 15.
The record expects the same status from the command that makes the node record.
Stage 1 counts it as a failed address. Once every address has a session, which
with one address is after the first stage, the call answers Internal. Today it
answers success (`pkg/node/iscsi_stage.go:101-106`, `:122`), and after a stage
that succeeded the mount is in place. This hits a retry after a timeout
of a stage that succeeded. csi-sanity's node test "should be idempotent"
stages the volume ten times (`pkg/sanity/node.go:892-901`), so it would fail
from stage 1 on. Line 1137 has the node preset run from that stage.

**Fix.** Move into stage 1 either the answer for an existing mount or the case
for exit status 15.

### 5. An identical repeat with the mount flag `ro` answers AlreadyExists

**Where.** The comparison of a stage (lines 1827-1833, diff line 8577) expects
read-only for SINGLE_NODE_READER_ONLY alone. The comparison of a publish (diff
line 8947) expects it from `readonly` or that access mode.

**What happens.** A capability with a writer mode and the mount flag `ro`, as
a PersistentVolume's `mountOptions` give it, is mounted read-only. The mount
library reads `ro` among the flags (k8s.io/mount-utils v0.30.0,
`formatAndMountSensitive`), and a bind of that mount is read-only too. The same
stage or publish sent again finds read-only where it expects writable, and
answers AlreadyExists. The specification says both calls MUST be idempotent.

**Fix.** Expect read-only when the access mode, `readonly` or the mount flag
`ro` asks for it.

## Medium

### 6. A repeated ControllerPublishVolume relies on an unrecorded reply

**Where.** `impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach`,
and what must hold at line 1744.

**What happens.** The driver attaches with LUN 0
(`pkg/driver/iscsi_driver.go:640`). The recorded attach of the same volume
again sends LUN 1 (jdss-rest-api-spec,
`empirical/hurl/v4/crude/iscsi-lun.hurl`, case `attach-same-volume-again`), and
is answered "Volume … is already used", which reads as ResourceBusy. A repeat
with LUN 0 was not recorded. If JovianDSS answers it "LUN 0 is already used",
the module reads ResourceExists (`pkg/rest/error_catalogue.go:800`). The new
busy path is then not taken, and the call answers AlreadyExists
(`controllerplugin.go:933-940`). csi-sanity's idempotent controller lifecycle
publishes ten times, and would show it.

The busy path also compares the LUN's name alone, not its `mode`. A repeat
with another `readonly` flag answers OK, where the specification answers
ALREADY_EXISTS. The record declares no such departure.

**Fix.** Treat ResourceExists as busy, and compare the mode of the LUN. Or
record the repeat with LUN 0 before relying on its answer.

### 7. The lab pool holds volumes with Proxmox names

**Where.** Risk 14, and what Testing cannot reach (lines 2844-2846).

**Evidence.** The plugin logs of cycle `20261123-231354` warn of 20 volume
names the plugin does not read. The planned name reader, `CSINameOf` of the
diff of `impl_plugin_driver_names_in_the_proxmox_format`, was run on them. It
takes 9 of them as the plugin's own, all of the form `vh_vm-…`.

**What happens.** From stage 3, ListVolumes on the lab returns these volumes,
and a call with such an ID acts on the volume, DeleteVolume included. Testing
says that a pool shared with a Proxmox cluster cannot be reached, but risk 14
applies to the lab pool.

**To decide.** Clean the lab pool, or accept the volumes there and say so in
Testing.

### 8. A mount that cannot be checked can no longer be unstaged

**Where.** `impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up`,
diff lines 8900-8907.

**What happens.** The unmount answers Internal when `IsMountPoint` fails for
any reason but a missing path. The library returns the error of its check of
the path (k8s.io/mount-utils v0.30.0, `mount_linux.go:805-820`), for example
an I/O error of a file system that shut down. NodeUnstageVolume and
NodeUnpublishVolume then fail on every retry. Today the error is ignored
(`pkg/node/host.go:217`), and the call answers success and leaves the mount.

**Fix.** Take an error for which `mount.IsCorruptedMnt` is true as a mount, and
unmount it.

## Low

### 9. The name segment lacks the base32 check

The segment "A name from a CSI name" (lines 5555-5567) does not check that the
name encodes back to the base32 it was read from. Its item asks for that check
(lines 1289-1292), and its diff has it (line 5968). The segments are what an
implementation keeps (lines 5485-5486). The diff's comment names what the
check refuses: `=` in place of `-`, line breaks and trailing bits.

### 10. A capability without an access type is accepted

The check of a capability judges one with neither `mount` nor `block` by its
access mode alone (diff, lines 7265-7269). CreateVolume,
ControllerPublishVolume, NodeStageVolume and NodePublishVolume accept it. The
specification says of the access type: "One of the following fields MUST be
specified". The record declares no such departure.

### 11. Table 8 leaves out two test files that break

Table 8 (line 2535) names five test files. The merged code breaks two more:

- `pkg/driver/lists_test.go`, from the new names: `TestListAllVolumes`,
  `TestListAllNASVolumes`, `TestListAllSnapshotsDropsTheOtherKind`,
  `TestListVolumeSnapshots` and `TestListMergesTheEntriesOfOneName`;
- `pkg/rest/errors_test.go`, which needs a recorded reply for `SetVolumeSize`,
  `SetNASVolumeQuota` and `GetTargetLuns`. The notes of the diffs say so.

## What holds

- `check_record.py` passes, and `check_names.py` exits 0.
- All 54 diffs apply alone to `03fc012` with `git apply --check`.
- Stage 1 and the leftovers merge without conflict. The leftovers remove 163
  lines in seven files.
- The merged trees after stages 2 to 6 build. From stage 4 this follows
  `go mod tidy` for the Kubernetes client.
- `go vet` on the final tree reports nothing new. Two older reports in
  `pkg/node/targetapi.go` remain.
- In the final tree the tests fail for the new names, the missing recorded
  replies, the capability without an access mode, the new clone rule and the
  example `idletimeout`. `pkg/driver/lunid_test.go` uses the old signatures,
  and was left out of the runs that reach the rest of `pkg/driver`. With the
  old prefixes rewritten in the other tests of `pkg/driver` and
  `pkg/controller`, three tests still fail: two for intended changes
  (`TestISCSIDeleteSnapshotCloneDeleteErrors`,
  `TestCreateVolumeWhenTheVolumeCannotBeRead`), and `TestIsIntermediate`
  because its inputs are not full names of the new format.

## Notes for the implementer

- Merged in order, 15 of the 39 item diffs conflict and need resolving by
  hand: those of `impl_plugin_driver_names_in_the_proxmox_format`,
  `impl_plugin_driver_snapshot_id_is_its_name`,
  `impl_plugin_ctrl_ids_read_in_one_order`,
  `impl_plugin_ctrl_clone_refused_when_its_snapshot_name_is_too_long`,
  `impl_plugin_pool_name_checked_at_start`,
  `impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot`,
  `impl_plugin_ctrl_capabilities_checked_per_build`,
  `impl_plugin_ctrl_create_volume_answers_source_and_size`,
  `impl_plugin_ctrl_lock_per_volume_taken`,
  `impl_plugin_node_stage_finds_session_waits_for_device_and_mounts`,
  `impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up`,
  `impl_plugin_node_commands_bound_by_their_call`,
  `impl_plugin_node_lock_per_volume_taken`,
  `impl_plugin_node_log_names_no_mount_flags` and
  `impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths`.
- The diff of the node's commands adds `iscsiadm(ctx, …)` and leaves the
  `iscsiadm(…)` of stage 1. Remove the older one.
- `growFileSystem` still runs without the call's context after the merge. The
  item asks for the call's command runner (lines 1850-1851), and no diff
  passes it.
- After the merge, `pkg/controller/controllerplugin.go` and
  `pkg/driver/snapid.go` need `gofmt`.

## Another review of the same day

`review/2026-11-29-adr-0003-readiness-review.md` was written while this review
ran, and is not part of it. Only its opening and headings were seen, after the
findings above were reached. Its first two headings match findings 9 and 6.
The blockers its verdict names do not include findings 1 to 5. Its other
points were not assessed.
