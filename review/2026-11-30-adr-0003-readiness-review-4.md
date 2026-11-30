# ADR 0003: readiness to be implemented, fourth review

Date: 2026-11-30, on the uncommitted working copy of the record (13,169 lines, questions 1 to 105 decided, none open). This is a report only: nothing in the record was changed.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **Three independent checks:**
  - the 40 item diffs and the 15 Dead code diffs, alone and merged in the order of What changes;
  - the record's consistency since the third review;
  - the behaviour of questions 99 and 102 to 105, against the code, CSI v1.9.0, csi-test v5.6.0, external-provisioner v2.1.2, k8s.io/mount-utils v0.30.0 and the recordings.
- **Scope:** findings of the three earlier reviews are not repeated, unless their correction is wrong or incomplete.
- **Nothing was built.** The kernel and ZFS behaviour cited in findings 2 and 3 comes from their sources as the checks know them. It was not read here.

## Verdict

**Not ready yet, by a short list.**
- One correction from the third review breaks the build of stage 4 (finding 1).
- Two of the latest decisions fail in cases the record does not handle: a clone whose source has a larger block size (finding 2), and XFS (finding 3).
- One point needs the user's answer (finding 3b).
- The rest are corrections of text, notes and small guards.

What holds:
- All 55 diffs apply alone to `03fc012`. Merged in order, 37 apply, 3 merge cleanly and 15 conflict, the same set as in the third review. The notes explain every conflict.
- The 19 calls across diffs each name their source in their note. None needs a later stage, and every signature matches.
- The departures agree across the Decision, Consequences and What "compliant" means: seven from a MUST and two from a SHOULD. Questions 102, 103 and 105 are rightly not departures.
- `volumeSize`'s branches, the rounding, the limit and the overflow cap are right. `1G` gives 1,000,013,824 bytes.

## Needs a correction (major)

### 1. `maxVolumeSize` uses `tib`, which the leftover commit removes

The size diff adds `maxVolumeSize = 1024 * 1024 * tib` (8536). Dead code removes `tib` with `gib` and `tib100` (12331-12334). Merged in order, stage 4 does not build: "undefined: tib".

**Fix:** `maxVolumeSize = 1 << 60`, the same value.

### 2. A clone whose source has a larger block size is grown to a size its blocks do not divide

A clone keeps its source's block size. Volumes made before question 105 have the appliance's default, 64 KiB on JovianDSS 1. Take an install that sets `blocksize: 16384`, and a restore into a claim of `2G`:
- the grow goes to 2,000,011,264 bytes, a multiple of 16 KiB but not of the clone's 64 KiB;
- JovianDSS either rounds the grow down below the required size, or refuses it. The PUT was recorded only for a grow from 1 to 2 GiB, so which is not known;
- if it rounds down, the answer is below `required_bytes`, which the specification forbids ("MUST be at least this big"). The provisioner then deletes the volume and tries again, for ever. Question 99's retry would grow it and answer OK below the request;
- if it refuses, question 74 deletes the clone, and every retry does the same.

"Set the block size before the first volume" cannot be followed by an install that has volumes already.

**Fix, following question 105's purpose (no volume smaller than its claim):** round the grow, and the limit check with it, to the larger of the configured block size and the source's `volblocksize`. `ResourceVolume.Volblocksize` exists (`pkg/rest/types.go:131`), and the size diff already reads the source volume. For a snapshot source, read the snapshot's volume.

### 3. Question 103's repair does not run for a stale XFS mount

**(a) The stage fails before the check.** NodeStageVolume calls `mount.PathExists` on the staging path, and answers Internal on any error (`pkg/node/nodeplugin.go:118-122`), before the check of questions 100 and 103 runs. On a broken mount, `PathExists` returns an error that `IsCorruptedMnt` recognises (mount-utils v0.30.0, `mount_helper_unix.go:184-203`). XFS answers EIO to `stat` once its device is gone. ext4 normally still answers, which is why Testing step 30 on the default ext4 would not show this. **Fix:** take an `IsCorruptedMnt` error from `PathExists` as a mount, and go on to the check.

**(b) Needs the user's answer: XFS refuses a second mount with the same UUID.** The pod that still holds the stale mount keeps the old superblock alive. So the fresh mount fails with "Filesystem has duplicate UUID", the stage logs out, and every retry logs in and out again.

The same cause hits a path that already exists: an XFS clone or restore cannot be staged on a node where its source is staged. This affects questions 66 and 81, and no earlier review named it. Other CSI drivers mount XFS with `nouuid`.
- Choices: mount XFS with `nouuid`; or leave it, and say that an XFS clone and its source cannot be staged on one node, and that question 103 covers ext4.

## Corrections of text, notes and small guards (minor)

4. **Stage 1's stale-mount path and stage 5.**
   - A session that came back under another device: after the unmount, the node record or the login exits with status 15, which only stage 5 takes as success. Say that this case stages again from stage 5 on. Testing step 30 shows the logged-out case, which stage 1 covers.
   - "Unmount it, as the unmount of NodeUnstageVolume does" means today's `UmountVolume`. That ignores an error of `IsMountPoint`, and leaves a corrupted mount in place until stage 5's fix. Step 2 has read the mount from mountinfo already, so the unmount must not ask again.
5. **A mount of major 0 always counts as stale.** `/sys/dev/block/0:N` never exists, so a btrfs mount whose source comparison misses would be unmounted. Never unmount a mount of major 0: answer AlreadyExists when it is not the volume's.
6. **`ro` is recognised only as a whole flag.** A PersistentVolume's `mountOptions: ["ro,noatime"]` arrives as one flag, and the mount is read-only. The grow then runs and fails, which is question 104's case, and the comparisons misread it. Split each flag on commas, with the last of `ro` and `rw` winning.
7. **`volumeSize` divides by the block size, which can be 0.** `pkg/controller/volumes_test.go:97` builds the plugin without setup, and the NFS build needs its 64 KiB set. Take a block size of 0 or less as 64 KiB.
8. **The size diff's note.**
   - It cites question 98 where question 105 is meant.
   - Its "left out" list lacks two things: the NFS build's 64 KiB, and the commented key in the example configurations.
   - It does not say how the driver learns the block size. `NewJovianDSSCSIISCSiDriver` takes only the REST section (`pkg/driver/iscsi_driver.go:428`, called at `pkg/controller/controllerplugin.go:186`). The item and Table 8's row for `iscsi_driver.go` should say it.
   - Its list of proposed names lacks `maxVolumeSize` and `sizeFixedAtCreate`.
9. **The stage 1 note and the stage diff's note** do not name question 103's unmount. They should say that the device check is stage 1's item, not something "the merge keeps".
10. **`growFileSystem`'s comment** gives "the types the library grows alone" as its reason. The library grows btrfs too. The real reason is the image's missing btrfs-progs (`deploy/container/centos.Dockerfile:7-8`).
11. **The comment that question 88 asks for** does not say why the mount flag `ro` is not refused (question 104). Otherwise an implementer could add it to `sizeFixedAtCreate`.
12. **Stage 5's "What must hold"** leaves out the grow (question 81) and question 104's skipped grow, and does not name step 4. Step 4's node half needs stage 5, so say "from stage 5 on".
13. **The CreateVolume item's "What must hold"** names steps 4 and 29 for the `blocksize` setup refusal, which is step 26. No step shows the value sent: step 29 uses 64 KiB, which is also JovianDSS 1's own default. Step 26's heading names the pool alone.
14. **Small block sizes nearly double a thick volume's reservation.** A 1 GiB thick zvol reserves 1.95 times its size at 4 KiB, against 1.065 times at 64 KiB (run `20261126-151339`). On JovianDSS 2, new volumes go from 16 KiB to 64 KiB. Say both in the configuration guide and the changelog.
15. **NFS:** the size of a clone's or restore's source reads 0 (`pkg/rest/types_methods.go:387-389`). Future work on the NFS build should name it.
16. **Notes that point forward.**
    - Questions 98 and 100 carry no note that questions 105 and 103 replace part of them; questions 25, 39, 47 and 79 have such notes.
    - Consequences says "the sizes of question 98, which step 29 shows", where step 29 shows question 105.
    - Question 100's references lack question 103.
17. **The rule on InvalidArgument** says that four calls answer otherwise "as their own sections of the specification give". For GetCapacity that is a reading of its request's fields, which question 94 itself says.
18. **Counts and order.**
    - Stage 5 "changes one and adds two": it changes steps 2, 3.1 and 3.2, and adds steps 3.3 and 3.5.
    - The closing paragraph of Testing names two cases no step brings about, and there are more now.
    - The Decision's summary list runs 101, 103, 104, 102, 105.
    - Metadata names two reviews of What changes; there are three.
    - The Decision's sentences on stage 1, and the stage 1 introduction, do not name question 103's unmount.
    - Table 7 omits the `blocksize` check and the guides' advice on sizes.

## Disputed, not changed

The consistency check reported that a freed device number, such as `sdb`'s 8:16, could be given to another disk, and so make a stale mount look live. The behaviour check found that a removed disk's number stays held while a file system on it is mounted. If so, no other disk can take it, and question 103's check cannot be fooled this way. That reading matches the kernel as known. It was not verified here.

## Follow-up, 2026-11-30

The user asked for the simple findings to be corrected, and for an open question where one is needed.

**Corrected in the record:** findings 1, 2, 3a and 4 to 18.
- `maxVolumeSize = 1 << 60`.
- A block size of 0 is taken as 64 KiB.
- A source's grow is rounded to the larger of its own `volblocksize` and the configured block size.
- The driver takes the block size at its setup.
- A stale XFS mount goes past `PathExists`.
- The unmount does not ask `IsMountPoint` again, and a session that came back is staged again from stage 5 on.
- No mount of major 0 is taken as stale.
- `ro` is read inside a flag of several options.
- The guides cover small block sizes and JovianDSS 2.
- Notes, Testing references and counts are corrected.

All 40 item diffs still apply alone to `03fc012`.

**Open:** question 106, whether the node mounts XFS with `nouuid` (finding 3b).

**Left unchanged:** the disputed reuse of a device number.

**Question 106, finding 3b, decided:** the node mounts an XFS file system with `nouuid`. That is in stage 5's mount, with Testing steps 4 and 30 and a note on the reader-only diff. No question is open.
