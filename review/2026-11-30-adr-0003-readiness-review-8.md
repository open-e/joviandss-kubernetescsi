# ADR 0003: readiness to be implemented, eighth review

Date: 2026-11-30, on the record as committed at `a6722fc` (13,475 lines, questions 1 to 109 decided, none open). This is a report only: nothing in the record was changed.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **Three independent checks:**
  - the diffs: alone, merged, and each note read against its item. This round asks where copying a diff would give what its item forbids;
  - the record's consistency since the seventh review, with a walk-through of stages 1, 4 and 5 as the implementing agent;
  - the behaviour changed since the seventh review, against the code, CSI v1.9.0, external-provisioner v2.1.2, k8s.io/mount-utils v0.30.0, open-iscsi 2.1.10, util-linux and libblkid v2.37.4, and the recordings.
- **Severity:**
  - blocker: the implementer cannot proceed, or would write wrong code that no test catches;
  - major: wrong code is likely, or a test fails;
  - minor: clarity;
  - nit: wording.
- **Checked by hand here:** the path from a read error in libblkid to blkid's exit status 2.

## Verdict

**Close. No blocker. One major point in the behaviour, one in Testing.** Neither needs a new choice from the user, but finding 1 corrects how question 108's answer was read, so the user should see it.

What holds:
- **The diffs are ready.**
  - All 55 apply alone to `03fc012`. Merged in order, 37 apply, 3 merge cleanly and 15 conflict, the same set as before, each explained.
  - Every call across diffs agrees with its signature. The only name the merged tree lacks is `cp.blockSize`, which a note leaves to its item.
- **The walk-through:** of the 26 items of stages 1, 4 and 5, 21 can be coded file by file as written. The other five are findings 3 to 6 below.
- **CreateVolume with a source, against CSI v1.9.0:**
  - a clone with no capacity range;
  - a required size below, equal to or above the source's;
  - a limit below the source;
  - a retry after a change of `blocksize`.

  No MUST breaks outside the listed departures, and csi-sanity's test of a different capacity still gets AlreadyExists.
- **`BlockSize`, with its 1 MiB fallback,** is read only by the two grows, so no other caller gets a wrong size.
- **`-o new`** rewrites the record, but a live session keeps its negotiated values, and the plugin sets no key of its own.
- **The departures** still agree: seven from a MUST and two from a SHOULD.

## Major

### 1. Question 108's read of 4 KiB does not stop a format of a disk that holds data

The read at offset 0 succeeds, and the library's own `blkid` then probes the device. libblkid probes Linux RAID first, near the device's end (`superblocks.c:93`, `linux_raid.c:223-227`), and stops at a read error (`superblocks.c:404-417`). `blkid` then exits with status 2 (`misc-utils/blkid.c:533-534`, `:563-578`), which the library reads as an empty disk, and it formats. Two cases reach this:
- a zvol with one unreadable block near its end;
- a session that drops between the plugin's read and `mkfs`.

ZFS writes copy-on-write, so the format succeeds. `FormatAndMount` runs `blkid` and `mkfs` in one call, so no check before it closes the window. Question 108's "Decided by" says that once the disk opens, status 2 means no file system. That is not so.

**Fix, which the user's "proper check" asks for:** the plugin decides whether to format, and the library no longer does.
- Run `blkid` once.
- When it finds a file system, mount with `Mount`, never `FormatAndMount`.
- When it finds none, format only when the first 1 MiB of the device reads back as zeros, as every new zvol does. Otherwise answer Internal, and format nothing.
- An empty new volume still formats.
- Run the read under the call's deadline (question 67), and take a short read as a failure.

### 2. Testing step 15 expects the node lock before stage 5

Step 15 says a second NodeStageVolume sent while the first runs is answered Aborted, and stage 1's "What must hold" cites it. The node lock comes in stage 5 (`impl_plugin_node_lock_per_volume_taken`). The seventh round's "from stage 5 on" missed this step.

## Minor

3. **Stage 1's step 2, and what reaches the loop.**
   - `PathExists` runs in `nodeplugin.go`, and the look again in `iscsi_stage.go`. Say how its result reaches the stage, and that it runs again on each look. Otherwise the corrupted flag of an unmounted top mount answers Internal for a live mount below it.
   - Bound the loop by the entries at the path.
4. **Stage 5's step 2 drops the Internal for a corrupted mount** of the volume's own device. It says only "When it matches, grow … and answer OK", and the stage diff's note does not warn. Copying it brings the seventh review's finding 5 back from stage 5 on.
5. **The size of a volume made from a source.**
   - **The bullet says the wrong block.** It reads "grow the new volume to the size chosen above, rounded to whole blocks", where the size chosen above is rounded to the configured block. The later paragraph rounds to the source's own block.
   - **The size note states the diff's behaviour as the rule:** "`volumeSize` rounds the size up to whole blocks of `cp.blockSize`, and the grow takes that size". The diff does the opposite of its item in three places:
     - it refuses a range before it compares an existing volume;
     - it refuses a range with no whole block for a source too;
     - it grows to the configured block.

     The note lists them only as "left out". Write them as plainly as the note's sentence on `VolumeComply`.
   - **The OutOfRange of a source's grow** with no whole source block in its range is to be decided before the clone, with nothing made. The checks of `required > limit` and `maxVolumeSize` stay on that path.
   - **The 16 MiB floor,** and the refusal of a limit below it, belong to a volume made without a source.
6. **The read of question 108 is not bound to the call.** It is not a command, so the item of commands bound to their call does not cover it. A device that hangs holds the read past the deadline, with the lock held. This is part of finding 1's fix.
7. **A stale by-path link passes the wait.** After an unstage frees `sdb` and another volume takes it, the old link can resolve to the other volume's disk until udev removes it. Today's code has this race too.

   **Fix:** in stage 5, take the device only when its sysfs entry lies under a session of the volume's target, with its LUN.
8. **An ext4 mount remounted read-only after errors** answers OK in stages 1 to 4, and AlreadyExists from stage 5 on. Unlike XFS, ext4 still answers `stat` after its journal aborts.

   **Fix:** in stage 1's step 2, take a matched mount that the kernel lists read-only, under a writable request, as damaged: Internal.
9. **The stage 5 diff looks at the staging path before it reads the publish context.** The item reads the context first, and the note does not say so.
10. **The window of question 108 before stage 5** is in no Testing step, and not in Consequences. Step 30 at stages 1 to 4 logs in again under a volume in use, which is that window's path.
11. **Release wording.**
    - The Rationale still argues from how soon a fix reaches the deployed plugin, beside question 109.
    - Stage 3's "Ship its commits in one release" and "These commits ship together" read as a release at stage 3.
12. **NFS, for its future work:**
    - a NAS snapshot reads size 0, so every restore with a required size grows its quota;
    - a quota below the used space is refused, and answers Internal;
    - a request whose required size equals its limit, in decimal units, is refused.

## Nits

- **`-o new`:**
  - Line 1311 names stage 5's device step only as a wait.
  - "Should a release answer it" means an open-iscsi release: say so, since question 109 uses "release" for the plugin's.
  - The constant's comment in the stage diff still states status 15 flatly.
  - It resets an operator's `-o update`: name that in stage 5, and keep it in mind for CHAP per node (kub-testing T14).
- **Question 108's Code line** cites `iscsi_stage.go:108-109`, where the format is at `:111-112`.
- **The Code segments introduction** says one comment of the stage diff changed since review 6's build. Two did.
- **Metadata** lists reviews up to the sixth, and says the diffs are "not built as they stand".
- **Line 976** says "between the stages". Question 109 also rules out a release right after the implementation.

## Follow-up, 2026-11-30

The user asked for the minor findings to be addressed.

**Corrected in the record:** findings 3 to 12 and the nits.
- **Stage 1's step 2:**
  - NodeStageVolume passes the result of `PathExists` to the stage, and the step asks it again on each look;
  - the loop is bounded by the entries the path held at its start;
  - until stage 5, a matched mount that the kernel lists read-only under a writable request answers Internal.
- **Stage 5:**
  - a corrupted mount of the volume's own device answers Internal before any comparison or grow, and the stage diff's note says so;
  - the note also says the diff looks at the path before it reads the context.
- **CreateVolume with a source:**
  - the grow goes to whole blocks of the source's own block size;
  - its OutOfRange comes before the clone;
  - the refusals above the limit and above `maxVolumeSize` hold for a source;
  - the 16 MiB floor belongs to a volume made without a source;
  - the size diff's note says in plain words where the diff departs from its item.
- **Question 108's read** runs under the call's deadline, and a short read fails.
- **The device** is taken only when its sysfs entry lies under a session of the volume's target, with its LUN.
- **The window of question 108** is in Consequences and in step 30.
- **Release wording:** the Rationale reads under question 109, and stage 3's commits "stay together".
- **NFS:** three notes added to its future work.
- **Nits:** `-o new`, stage 5's count, question 108's Code line, the Code segments introduction and Metadata.

All 40 item diffs still apply alone to `03fc012`. The two changed diff comments keep their line counts.

**Waiting for the user:** finding 1, the format decided by the plugin's own code, and finding 2, step 15's Aborted from stage 5 on.

**2026-12-01:** finding 1 became open question 110 (who decides the format), and the size check proposed after it became open question 111. Question 108's wrong sentence on `blkid` is corrected, with a forward note. Finding 2, step 15's Aborted from stage 5 on, still waits for the user.

**Question 111, decided 2026-12-01:** the disk's size is not checked in ADR 0003. It is left for later, with the disk's SCSI ID checked as the JovianDSS plugin for Proxmox does: a new section, "Future work: the identity and the size of a disk", and kub-testing T24. Question 110 is open.

**Question 110, finding 1, decided 2026-12-01:** the mount library keeps the decision to format for today. A format after a read error is the new risk 23. The node's own decision is left for later: a new section, "Future work: the decision to format a disk", and kub-testing T25. No question is open. Finding 2, step 15's Aborted from stage 5 on, still waits for the user.
