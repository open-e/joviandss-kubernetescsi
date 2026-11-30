# ADR 0003: readiness to be implemented, seventh review

Date: 2026-11-30, on the uncommitted working copy of the record (13,370 lines, questions 1 to 107 decided, none open). This is a report only: nothing in the record was changed.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **Three independent checks:**
  - the diffs: alone, merged, and each note read against its item;
  - the record's consistency since the fifth review, including review 6's fixes and question 107;
  - the behaviour changed since the fifth review, against the code, CSI v1.9.0, csi-test v5.6.0, external-provisioner v2.1.2, k8s.io/mount-utils v0.30.0, open-iscsi 2.1.10, util-linux v2.37.4 and the recordings.
- **Scope:** findings of the six earlier reviews are not repeated, unless their correction is wrong or incomplete.
- **Checked by hand here:**
  - blkid's exit status when it cannot open a device;
  - the library's reading of that status;
  - today's stage, which has no wait for the device.

## Verdict

**Two points need the user's answer** (findings 1 and 2). The rest are corrections that follow from decisions already taken.

What holds:
- **The diffs:**
  - All 55 apply alone to `03fc012`. Merged in order, 37 apply, 3 merge cleanly and 15 conflict, the same set as in the fifth review.
  - Every conflict is explained by a note, and every note agrees with its item.
  - No diff contradicts questions 99 to 107.
- **The departures** still agree in the Decision, Consequences and What "compliant" means: seven from a MUST and two from a SHOULD. Questions 106 and 107 add none.
- **Reader-only mounts:** the command lines for `xfs` and SINGLE_NODE_READER_ONLY end in `ro`:
  - flags `["rw"]` give `-o nouuid,defaults,rw,ro`;
  - flags `["ro,noatime"]` give `-o nouuid,defaults,ro,noatime,ro`;
  - no flags give `-o nouuid,defaults,ro`.

  The library neither formats nor repairs such a device.
- **Block sizes:**
  - No answer falls below `required_bytes` or above `limit_bytes`.
  - A snapshot cannot outlive its volume on JovianDSS, so the read of a snapshot's volume finds it.
- **Question 107 holds.** At stages 1 to 4, a second stage on a node that keeps the session answers Internal, and leaves nothing behind:
  - `-o new` exits 0;
  - `--login` exits 15;
  - `-o delete` exits 15 and keeps the record.

  Stage 5's unstage finds the session and logs it out.

## Needs the user's answer

### 1. In stages 1 to 4, a stage can format a volume that holds data

The stage formats and mounts straight after the login, with no wait for the device (`pkg/node/iscsi_stage.go:108-109`). A wait helper exists (`pkg/node/host.go:54`), but only dead code calls it. When the by-path link does not exist yet:
- `blkid` cannot open it and exits with status 2 (util-linux `misc-utils/blkid.c:517-520`);
- the library reads status 2 as "unformatted" (mount-utils v0.30.0, `mount_linux.go:639-646`), and runs `mkfs.ext4 -F` or `mkfs.xfs -f` (`:550-575`).

If udev makes the link between the two calls, the volume is formatted. If it is slower, `mkfs` fails, and the stage answers Internal and logs out.

The window is narrow, and today's plugin has it at every stage. The record fixes it in stage 5 (`bug_plugin_node_device_not_waited_for_after_login`). That bug's Effect says only "fails now and then", and the data loss is not named.

Stage 1 adds a new way to reach it: the stale-mount path of question 103 logs in again under a volume whose pod is using it.

**The choices:**
- move the wait for the device into stage 1;
- keep it in stage 5, and name the data loss in the bug's Effect and in a risk until then.

Either way, the bug's Effect should name the format.

### 2. A release between stage 1 and stage 5

The record lets each fix reach the plugin on its own, and asks for one release only for stage 3. Question 107 accepts that a pod cannot start again on its node from stage 1 to stage 4. The changelog and the upgrade notes are written in stage 7, after stage 5 has closed that gap. A release cut between the two would ship the gap, and finding 1, with no note.

**The choices:**
- no release goes to users between stage 1 and stage 5;
- a release between them names the gap and the manual logout in its changelog.

## Corrections that follow from decisions taken

3. **The rounding refuses requests the plugin could meet.** `volumeSize` runs before the source is read and before `VolumeComply`, so:
   - a clone or a restore that needs no grow is refused with OutOfRange, when its range holds the source's size but no whole configured block. An example is a restore of a JovianDSS 2 volume made at 16 KiB, under the 64 KiB default;
   - a retry after a change of `blocksize` is refused, though its volume fits the range. CSI v1.9.0 asks for OK there, and the record lists no departure for it.

   Both need `limit_bytes`, which external-provisioner v2.1.2 does not send.

   **Fix:**
   - Compare an existing volume before the refusal of a range with no whole block.
   - For a source, round and refuse only when a grow is needed, and round to the source's own block size. A clone always keeps it, so the configured block size adds nothing. Keep 1 MiB only when the source's block size cannot be read.
4. **The read of the block size.** "As for `volsize`" reads as a required key, whose absence fails `GetVolume` and every page of ListVolumes.
   - Say the read is optional.
   - Say the iSCSI driver's `GetVolume` sets 1 MiB when it cannot read it, and the NFS driver leaves 0.
   - Add the fallback to Consequences ("up to one block larger") and to the cases the unit tests show.
5. **A corrupted mount of the volume's own device now answers OK.** After an appliance failover longer than `replacement_timeout`, XFS shuts down. The session can come back under the same device, so the major and minor numbers match. The pass of `PathExists` then lets step 2 answer OK, and a new pod gets a mount that returns EIO.
   - **Fix:** answer Internal when `PathExists` reported a corrupted mount and the device is still there, as the stage answered before the pass. That keeps question 103's rule of unmounting only a mount with no device behind it.
6. **Stage 1's step 2.**
   - It does not say what a failed `Unmount` answers, so the look again could loop: an unmount fails with EBUSY while a process works under the path. **Fix:** answer Internal with the command's output.
   - It does not say how "the staging path is a mount" is decided. **Fix:** say that the entry in mountinfo decides, not `IsMountPoint`.
   - The pass of `PathExists`, which runs before step 1, sits inside step 2.
7. **Testing before stage 5.**
   - Step 14 expects no session after the unstage, which holds from stage 5 on. Its rerun on the same claim and node meets question 107's gap.
   - Step 21's end-to-end suite starts its reader pod on the writer's node after deleting the writer, so it meets the gap too.
   - Step 4's grow and XFS clone hold from stage 5 on.
   - Step 31 holds with one address: with two, the second stage logs in on the next portal and answers OK, leaving two sessions. Nor does step 31 say that a run before stage 5 ends with a manual logout.
8. **`-o new`** never exits 15: it exits 0 and writes the record again from the defaults (open-iscsi `iscsiadm.c:1068-1090`). Stage 5's text and the diff's comment ("the record is kept") say otherwise. The code is harmless.
9. **"Each fix stands alone"** (lines 759, 973 and 2562-2565) now has question 107 as an exception. The Decision's stage 1 paragraph, and the stage 1 introduction, say only "breaks no repeat".
10. **Question 103's Decision and summary** still say a stale mount always stages again. An `xfs` mount and a session that came back do so from stage 5 on. Its references lack question 107.
11. **"Not built."** Three places still say the diffs are not built (lines 1343, 6926 and 11743): review 6 built the merged diffs, with the results it records. Its `gofmt` result, a blank line the merge leaves in `pkg/driver/snapid.go`, is in no note. `gofmt` will also realign the comments of the size diff's constants.
12. **Table 8's row for `pkg/node/nodeplugin.go`** lacks the unstage's logout in the iSCSI build.

## What the implementer writes without a diff

The diff check confirmed the list of the fifth review. It adds:
- **Stage 4:**
  - the new parameters of `VolumeComply` (the capabilities and the block size);
  - the size read back after `ResizeVolume`.
- **Stage 5:**
  - the removal of the old `Debugf` of the capability;
  - the removal of `ISCSiUnStageVolume`, `UnStageVolume` and `UMountDevice`;
  - the unmount of a corrupted mount at unstage.

## Follow-up, 2026-11-30

The user asked for the corrections, and for open questions on findings 1 and 2.

**Corrected in the record:** findings 3 to 12.
- **The size of a volume made from a source:**
  - a source's grow rounds to the source's own block size, and only when it grows; one that needs no grow is checked by `sourceFits` alone;
  - an existing volume is compared with the request before any refusal of its range;
  - questions 99 and 105, Consequences and the guides follow.
- **The block size's read** is optional, outside `checkRequired`. The iSCSI driver's `GetVolume` sets 1 MiB when it cannot read it.
- **Stage 1's step 2:**
  - the `PathExists` pass comes first;
  - mountinfo decides whether the path is a mount;
  - a corrupted mount of the volume's own device answers Internal;
  - a failed unmount answers Internal with its output.
- **Testing:**
  - steps 4, 14 and 21 hold their node checks from stage 5 on;
  - step 31 holds for one address, and ends with a manual logout.
- **The rest:**
  - `-o new` in stage 5's text, its diff's comment and its note;
  - the exceptions to fixes that stand alone, in the Rationale, Consequences, the Decision and the stage 1 introduction;
  - question 103;
  - the build of review 6 in place of "not built";
  - Table 8's row for `nodeplugin.go`.
- **The bug's Effect:** `bug_plugin_node_device_not_waited_for_after_login` now names the format of a volume that holds data.

All 40 item diffs still apply alone to `03fc012`. The changed diff comment keeps its line count.

**Open:**
- question 108, whether stage 1 waits for the device (finding 1);
- question 109, whether a release can go to users between stage 1 and stage 5 (finding 2).

**Question 109, finding 2, decided:** no release goes to users while the stages are implemented, nor right after. The Rationale, the stage plan, Consequences and question 107 say so. Question 108 was put again in plainer words, and is open.

**Question 108, finding 1, decided:** the node waits for the disk from stage 5 on, as planned. After the wait, it reads the device's first 4 KiB before the library decides whether to format; a device that does not read answers Internal and is not formatted. Until stage 5 the window stays, on the lab alone (question 109). No question is open.
