# ADR 0003: readiness to be implemented, third review

Date: 2026-11-30, on the record as committed in `8ab5fbd` (12,876 lines, questions 1 to 101 decided, none open). This is a report only: nothing in the record was changed.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **Three independent checks:**
  - the 40 item diffs and the 15 Dead code diffs, alone and merged in the order of What changes;
  - the record's consistency after the edits of 2026-11-30;
  - the behaviour of questions 86 to 101 and of the fixes of that day, against the code, CSI v1.9.0, csi-test v5.6.0, external-provisioner v2.1.2, k8s.io/mount-utils v0.30.0 and the recordings.
- **Scope:** findings of the two earlier reviews are not repeated, unless their correction is wrong or incomplete.
- **Nothing was built.** There is no Go toolchain here, and the build machine is read only.

## Verdict

**Close, but not ready.** Two of the day's decisions need a correction before stage 4 (findings 1 and 2), and three points need the user's answer (findings 3 to 5). The rest are corrections of text and notes.

What holds:

- All 55 diffs apply alone to `03fc012`. Merged in order, 37 apply directly, 3 merge cleanly three-way, and 15 conflict. The conflicts are listed under "Merge" below, and each is resolved by the notes, apart from findings 6, 14 and 15.
- The diffs of 2026-11-30 read as correct Go: `volumeSize`, `sourceFits`, `sizeFixedAtCreate`, `intermediate.go`, `deleteLUN` with `removeSourceSnapshot`, and `growFileSystem`. They have not been built.
- The departures agree across the Decision, Consequences and What "compliant" means: five from a MUST and two from a SHOULD. Two more need listing (findings 2 and 7).
- Every decision from 86 to 101 reaches the item that builds it.

## Needs a correction (major)

### 1. A retry grows a volume that the first call left as it should be

**Where.** Question 99 (5634) and the CreateVolume item (1711-1715) grow an existing volume of the right source when it is "smaller than the size chosen for the request". The first call grows only when `required > srcSize` (diff, 8447).

**What happens.** Take a clone or restore without a required size. The chosen size is 1 GiB (question 63).
- The first call makes the volume at the source's size, say 512 MiB, and answers 512 MiB.
- An identical retry finds 512 MiB smaller than 1 GiB, grows the volume and answers 1 GiB.

That breaks `rule_csi_repeated_call_answers_as_the_first` and Testing step 4 ("A repeated call answers the same"). The rounding to whole MiB, and the 16 MiB floor, do the same for a source that is not a whole MiB. The retry path also skips question 88: a SINGLE_NODE_READER_ONLY retry would be grown, where the first call answers OutOfRange.

**Fix, following question 99's intent.**
- Grow on a retry only when the required size exceeds the volume's size, to the chosen size, as the first call does.
- Apply `sizeFixedAtCreate` on that path.
- Narrow "made from the source the request names" to a volume whose origin is its own intermediate snapshot (`IsIntermediateSnapshotOf`), or the requested snapshot. VolumeComply compares only `OriginVolume` today (`controllerplugin.go:464-470`), so a volume restored from a snapshot of S would count as "made from volume S".

### 2. Question 99 departs from a MUST that no list names

Take CreateVolume(N, S, 2 GiB) answered OK, then CreateVolume(N, S, 3 GiB). Under question 99 the second call is grown and answered OK. CSI v1.9.0 says the plugin "MUST return" ALREADY_EXISTS for a volume "incompatible with the specified `capacity_range`" (`spec.md:1239`, `:1246`).

The plugin cannot tell this case from an interrupted call. That is inherent in question 99. **Fix:** list it as a sixth departure from a MUST.

## Needs the user's answer

### 3. A restore into a claim of the same decimal size is refused

- A PVC of `1G` gets a zvol of 1,000,341,504 bytes (question 98).
- CreateSnapshot answers `size_bytes` as the zvol's size (`pkg/controller/controllerplugin.go:723`), so the snapshot's restore size is 1,000,341,504.
- external-provisioner v2.1.2 refuses a restore PVC of `1G` before any CreateVolume: "requested volume size 1000000000 is less than the size 1000341504" (`pkg/controller/controller.go:1078-1079`).
- Today the zvol is 999,948,288 bytes, and this restore works. Clones are not affected: there the provisioner compares PVC sizes (`:950-955`). Testing step 29 has no restore.

Choices:
- **Answer `size_bytes` 0 from CreateSnapshot and ListSnapshots.** The spec reads 0 as "unspecified" (`spec.md:1959-1965`). Not yet checked: whether csi-snapshotter v6.2.3 then leaves `restoreSize` unset, and whether csi-sanity accepts 0.
- **Keep the size, and document it.** A restore needs a claim at least as large as the snapshot's restore size, such as `1001M` or a size in `Gi`.

### 4. A stale mount at the staging path answers AlreadyExists forever

Question 100's check answers OK when the staging mount's device is the volume's device. Otherwise it answers AlreadyExists, which was the author's reading. The staging path is per volume, so a mount of another device there is this volume's own stale mount:
- the session was logged out and its device removed; or
- the session came back under a new device (`sdc`, with the mount still on `sdb`).

AlreadyExists is final to the kubelet, which retries forever. NodeUnstageVolume is not sent while a pod wants the volume, so nothing clears the mount. Today the login makes a new session and mounts the fresh device on top.

Choices:
- **Unmount the stale mount and stage again.** The stage recovers by itself. A pod that still holds the old mount keeps failing until it restarts.
- **Answer a retryable error that names the stale mount.** An operator unmounts it.
- **Keep AlreadyExists.**

### 5. The grow on a mount made read-only by the mount flag `ro`

A StorageClass with `mountOptions: [ro]` reaches CreateVolume's capability and the stage. The stage mounts read-only, as the fix of 2026-11-30 expects. But:
- `sizeFixedAtCreate` looks at the access mode alone, so a restore larger than its snapshot is made and grown;
- the stage then runs `resize2fs` or `xfs_growfs` on the read-only mount. `NeedResize` checks only the device's read-only bit (mount-utils v0.30.0, `resizefs_linux.go:108-116`), which is 0 for a LUN attached `wt`;
- the grow fails with EROFS, the stage answers Internal, and every retry repeats it. The pod never starts.

Choices:
- **Refuse at CreateVolume,** as question 88 does for SINGLE_NODE_READER_ONLY: count `ro` among the mount flags in `sizeFixedAtCreate`, and skip the grow for any read-only mount. This follows question 88's reason.
- **Skip the grow, and list a departure:** the pod sees the source's size.

## Corrections of text and notes (minor)

6. **Stage 5's steps.**
   - Stage 5 lists "compare it … grow" before "Read the publish context" (2029-2034). After question 100, stage 1 reads the context first, and its device check needs it.
   - "Adds three steps in stage 5" (1255, 2027) is stale.
   - The stage diff compares no device, and its note (9477) does not say so.
7. **Question 94 is an undeclared departure.** GetCapacity's 0 contradicts `rule_csi_missing_or_unsupported_field_answers_invalid_argument` (12741). The rule's exceptions ("Two calls answer otherwise", though it names three) should add GetCapacity, citing GetCapacityRequest's `volume_capabilities`. The note under Table 9 (10860-10864) still lists GetCapacity among calls with no finding.
8. **Question 100's wording.**
   - "Device number" must be the link target's `st_rdev`. Its `st_dev` is devtmpfs's own, and never matches, so every repeated stage would answer AlreadyExists.
   - btrfs shows an anonymous device (0:N) in mountinfo and never matches either. The image has no btrfs-progs (`deploy/container/centos.Dockerfile:6-8`), yet `growFileSystem` lets btrfs through, where `NeedResize` would fail after the mount. Drop btrfs, or add the tools and compare btrfs by its source path.
9. **The lock and question 97.** A clone's DeleteVolume deletes a snapshot on its source without the source's lock. It is harmless, and the record should say why: the one that comes second is told the snapshot does not exist. `removeSourceSnapshot` takes that as done, and so does the cleanup (`pkg/driver/iscsi_driver.go:220-227`).
10. **A stage 3 item relies on stage 4.** The intermediate-snapshot item expects ListVolumes to report the clone's source (1506-1510), and uses the name in the stage 4 retry (1494-1496). Say "from stage 4 on".
11. **"What must hold" naming Testing steps that do not cover the case.**
    - 1,000,341,504 bytes and the OutOfRange of question 98 cite step 4. The first is in step 29; the second is shown by unit tests.
    - Another device at the staging path cites steps 14, 15 and 23.
    - The grow on retry cites steps 15 and 28.
12. **Step 5's GetCapacity sentence** says "such a capability", which points to the one without an access type, not an unsupported mode.
13. **Time (question 95).** No risk records that a call can outlast its sidecar's timeout. Step 19 asserts that DeleteVolume does not outlast the provisioner. Question 97 adds a read and a delete to a clone's DeleteVolume. Relationship does not name ADR 0002's "Future work: request deadlines".
14. **The retry and the intermediate snapshot.**
    - The note at 7599 has the merge order backwards.
    - The retry diff's note (8672) is empty, though it conflicts in `CreateVolumeFromVolume`.
    - `deleteIntermediateSnapshot` takes a snapshot as the clone's own only when `clones[0] == sds` (`iscsi_driver.go:126-128`). With a hash-form name that is never true, so it needs the clone's name beside the snapshot's.
15. **A merge that compiles and is wrong.** `listedSource` keeps `osnapshot == name` after the intermediate-snapshot diff. Only that diff's note says to call `IsIntermediateSnapshotOf`. The ListVolumes diff's note should say it too.
16. **`volumeSize`** overflows when the required size is near `MaxInt64`. Check against a maximum first.
17. **Question 98's text.** "Without a required size, the size is 1 GiB, or the limit" (1663) reads unrounded, where the code rounds every path. Consequences do not say that a volume can be up to 1 MiB larger than asked.
18. **Question 101's reading.** The current code already reads `v_`, the Proxmox plain volume form, as a legacy form (`pkg/driver/lunid.go`). So `Pool-3` is needed from the run before stage 1 (Testing step 14), not from stage 3. Steps 19 and 22 want pools of several hundred objects, and a new pool gives their weaker result unless it is filled.
19. **Risk 14** does not follow questions 93 and 97. Also, "as the Proxmox plugin does" (1159, 5586) overstates the match: Proxmox deletes origin snapshots more broadly, with `recursively_children=True`.
20. **The closing paragraph of Testing and the confidence paragraph.**
    - Two cases have no lab step: question 99's interrupted call (unit tests only), and the ResourceExists branch of question 87.
    - "Confidence is high for the controller. csi-sanity shows its faults" is too strong after question 98.
21. **Future work on the NFS build** misses two gaps the day left:
    - a NAS clone of two long names answered Internal;
    - a NAS clone's intermediate snapshot left on delete.
22. **Stale sentences.**
    - Metadata says 39 item diffs; there are 40.
    - The Code segments intro says both "none … built" and "the merged trees … built". That build predates the diffs of 2026-11-30, and the set of conflicting diffs has changed. Dead code says the same.
    - Stage 7 and question 96 still have the user commit `docs/architecture/`. It is committed (`e8ca217`).
    - The REST row of Table 7 names the read of a target's LUNs for "busy" alone.
    - Terms says an intermediate snapshot "is named like the new volume", without the `vs_` form.
    - The note of the ListSnapshots-by-ID diff does not name `jcom.CSINameOf`, which it calls.

## Merge

Merged in the order of What changes on 2026-11-30, these diffs conflict:
- the names diff, the snapshot-ID diff and the ids diff, all in `lunid.go` and `snapid.go`;
- the pool-name diff;
- the ListSnapshots-by-ID diff;
- the capabilities diff and the CreateVolume size diff;
- the clone retry diff;
- the controller lock diff;
- the stage diff, the publish diff and the commands diff;
- the node lock diff and the log diff;
- the `iscsiadm` script.

The file and function of each are in the diff check's notes, in `/home/user/.claude/jobs/69e7dd34/tmp/rr-diffs/conflicts/`. Findings 6, 14 and 15 are the only resolutions the notes do not already explain.

## Follow-up, 2026-11-30

- **Question 94, finding 7, answered by the user** ("use Ok for this case with GetCapacity"). GetCapacity's 0 is now one of the calls that answer otherwise in the rule on InvalidArgument, not a departure.
- **Corrected in the record:** findings 1, 2, 6 and 8 to 22.
  - Question 99 grows only below the required size, with question 88's refusal on that path and a narrower match of the source. It is listed as a sixth departure from a MUST.
  - The size diff gained `maxVolumeSize`.
  - The stage diff drops btrfs from the grow.
  - All 40 item diffs still apply alone to `03fc012`.
- **Questions 102 to 104 are open:** findings 3 (a snapshot's size), 4 (a stale staging mount) and 5 (the grow on an `ro` mount).
- **kub-testing T7:** `Pool-3` is needed from the run before any change.
- **Question 102, finding 3, decided:** a snapshot reports its volume's size. The guides say to ask for sizes that the block size divides, and risk 21 records that a restore into a decimal-sized claim is refused.
- **Question 105 decided:** the iSCSI build gains the setting `blocksize` in its `iscsi` section, 64 KiB by default. It is sent with every volume create, and the size is rounded up to whole blocks of it, in place of question 98's whole MiB. The setup refuses a value JovianDSS does not take. The size diff follows and still applies to `03fc012`.
- **Still open:** questions 103 and 104.
- **Question 104, finding 5, decided:** the stage grows no read-only mount, whether the access mode or the mount flag `ro` makes it read-only. A volume larger than its source whose mount flags hold `ro` is made, and its pod sees its source's size. That is listed as a seventh departure from a MUST. Question 88's refusal stands for the access mode. The stage diff's `growFileSystem` skips `ro`, and still applies to `03fc012`.
- **Still open:** question 103.
- **Question 103, finding 4, decided:** a mount at the staging path with no block device behind it, with no `/host/sys/dev/block/<major>:<minor>`, is the volume's stale mount. NodeStageVolume unmounts it and stages again. A mount whose device still exists answers AlreadyExists. The rule is in stage 1 with question 100's check, and Testing step 30 covers it.
- **No question is open.** Every finding of this review is corrected or decided.
