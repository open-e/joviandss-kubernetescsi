# ADR 0003: readiness to be implemented, ninth review

Date: 2026-12-01, on the record as committed at `a6722fc` with the uncommitted changes of 2026-11-30 and 2026-12-01 (13,638 lines, questions 1 to 111 decided, none open). This is a report only: nothing in the record was changed.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **Three independent checks**, each ending with a go or no-go:
  - the diffs, alone and merged, and whether copying one gives behaviour its item forbids;
  - the record's consistency since the eighth review, with a walk-through of stages 1, 4 and 5;
  - the behaviour changed since the eighth review, against the code, CSI v1.9.0, k8s.io/mount-utils v0.30.0, util-linux, the JovianDSS plugin for Proxmox at `29c3e9c`, and the kernel as known.
- **Scope:**
  - Findings of earlier reviews are not repeated, unless their correction is wrong or incomplete.
  - Testing step 15 (the node lock before stage 5) waits for the user, and is left out.
  - Questions 110 and 111 are decided, and are not argued again.
- **Checked by hand here:** the Proxmox plugin's size check, which finding 1 is about.

## Verdict

**Go: the record and its diffs can be the basis of the implementation.** All three checks say so. No blocker.
- One finding is major for later work, not for this record: finding 1, the Proxmox plugin's method as question 111 states it.
- One is major for the diffs: the stage diff's note leaves out a check (finding 2).
- The rest are minor. Findings 2 to 4 should be fixed before the commits of the node in stages 1 and 5.

What holds:
- **The diffs:**
  - All 55 apply alone to `03fc012`. Merged in order, 37 apply, 3 merge cleanly and 15 conflict, the same set as before, each explained.
  - Only the two comments of the stage diff changed since the eighth review.
- **The walk-through:** every item of stages 1, 4 and 5 codes as written, but for those below.
- **Questions 110 and 111** are carried into every place they touch. Nothing still calls them open, or presents the read of 4 KiB as making a format safe.
- **The departures** still agree: seven from a MUST and two from a SHOULD.
- **The sizes of a volume made from a source** agree with CSI v1.9.0 and with the provisioner.
- **The sysfs path of the owner check,** `…/session<N>/target…/<H>:0:0:<L>`, holds as known, and the node sees it through its mount of the host's root. A target of two portals has two sessions with one target name, so the right disk is not refused.

## Major

### 1. The Proxmox plugin checks a non-zero size, not the volume's size

Question 111's Decision and the section "Future work: the identity and the size of a disk" say that the Proxmox plugin takes the disk "only when it reports the volume's size". kub-testing T24 says the same. It does not:
- its only stage call passes no expected size, `$size = undef` (`OpenEJovianDSS/Common.pm:4871`);
- `_iscsi_capacity_ok` then takes any non-zero size (`:2990-2999`), and the exact comparison (`:3002`) is not used on that path;
- the plugin's comment (`:4859-4870`) gives the reason, decided on 2026-07-05 as its review finding F-04: an exported snapshot keeps the size the snapshot had, so an exact size was wrong for snapshots.

So "the same way as the Proxmox plugin" means:
- the disk found by its SCSI ID;
- a fresh read of its capacity;
- a size that is not 0.

The record's claim that the later check catches a disk that still shows its size from before a grow does not follow from that method.

**Fix:** state the plugin's method as its code shows it, in question 111's Decision, the Future work section and T24. Leave to the later work whether this plugin compares the exact size. It publishes volumes, never snapshots, whose size is final at the publish.

### 2. The stage diff's note leaves out the owner check

The item takes the device only when it belongs to the volume's session and LUN. The diff's `waitForDevice` takes the link as soon as it exists. The note lists every other gap, ending with the read of 4 KiB, so it reads as complete.

Copying the diff mounts, or formats, the disk a stale link points to. Risk 23's guard and question 111 rely on that check. No "What must hold" and no Testing step names it.

**Fix:**
- name the check in the note, in a "What must hold" and among the cases unit tests show;
- name it in Table 8's row for `iscsi_stage.go`.

## Minor

3. **Stage 1's read-only rule** for an ext4 that remounted itself read-only after errors:
   - **The field it reads.** The kernel sets that read-only flag on the superblock, so mountinfo's per-mount options still read `rw`, and only its super options, or `/proc/mounts`, show `ro`. A rule that reads the per-mount options never fires, and a unit test with a made-up mountinfo still passes. **Fix:** name the super options.
   - **Flags.** "No mount flag is `ro`" reads whole flags, so a healthy `ro,noatime` answers Internal until stage 5. **Fix:** read the options inside a flag, as stage 5 does.
4. **The owner check's mismatch.** The item does not say what a device that belongs to another volume gives.
   - **Fix:** keep waiting until the deadline, as for a missing link, since udev corrects a stale link.
   - **Also:**
     - say the context's `iqn`, since its `target` key holds only the hash;
     - trim sysfs's newline;
     - compare the LUN as the last field of `H:C:T:L`, not as a suffix.
5. **The ext4 rule from stage 5 on.** From stage 5 on, the damaged ext4 answers AlreadyExists through the comparison of read-only. CSI v1.9.0 gives AlreadyExists to a capability that does not fit, and the caller "MUST fix the arguments". Here the capability fits and the mount is damaged. Stage 5 also never says that stage 1's Internal ends.
   - **Fix:** keep Internal from stage 5 on. Take a mount that is read-only as a whole, under a writable request, as damaged, before the comparison. Question 78 still covers a mount read-only by its flags.
6. **The read of 4 KiB "under the call's deadline" has no direct form in Go.** A block device cannot be polled: `SetReadDeadline` answers `ErrNoDeadline`, and `Close` does not stop a read in progress. A read during a session's recovery can hang for `replacement_timeout`, 120 s by default, past the kubelet's deadline.
   - **Fix:** say how. Either run the read in a goroutine of its own, and answer the context's error at the deadline, leaving the read behind; or run it as a command through the call's runner, as `blkid` runs.
   - **Also:**
     - a call without a deadline gets 60 s (question 73);
     - a stage whose time ran out runs no logout.
7. **Risk 23.**
   - Its "Guard" names checks that do not stop its failure, a read error near the disk's end. The README asks for the guard, or a plain statement that there is none.
   - Today's code formats on blkid's status 2 too, so the risk is "as today".
   - Its trigger is narrower than "a session that drops for a moment": open-iscsi holds I/O while it recovers a session, so the read fails only past `replacement_timeout`.
8. **The section "Future work: the decision to format a disk"** gives the design as settled, in the present tense. The README rules out the design of future work, and the user said to consider it later.
   - **Fix:** write "would".
   - **Also:** say that `Mount` skips the library's `fsck -a`.
9. **The Rationale and Relationship to other designs.**
   - The Rationale's list of what stays without a guard does not name risk 23, or T24 and T25.
   - Relationship to other designs' list of later work in kub-testing lacks T24 and T25.
10. **The size note's summary** says the item "calls `volumeSize` only for a volume made without a source". It drops the refusal above `maxVolumeSize` for a source, which also keeps the rounding from overflowing.

## Nits

- **Stage 1's look again:**
  - "asks `PathExists` again each time it looks" should say "each later look";
  - the loop's bound does not say what is answered past it.
- **Stage 5's step 2:** "Internal … when `PathExists` found it corrupted" should say "a corrupted mount of the volume's own device", as the paragraph above does.
- **"The size chosen for the request":** line 1845 and question 99's Decision still say it for a repeated create's grow.
- **The 16 MiB limit:** the first size bullet still applies its refusal to every request.
- **The `iscsiErrSessExists` comment** says flatly that the node record's command "does not answer" status 15. Say open-iscsi 2.1.10's.
- **Question 111's "Decided by"** says "neither choice now", where the record does what the second choice says.
- **Metadata** dates the writing to 2026-11-30, and kub-testing's change log has no entries for T24 and T25.

## Follow-up, 2026-12-04

The user asked for the issues that need no answer of theirs to be addressed. All of them were such; none became a question.

**Corrected in the record:**
- **Finding 1, the Proxmox plugin.** The section on the identity and size of a disk, question 111's Decision and "Decided by", and kub-testing T24 now say what its code does:
  - it finds the disk by its SCSI ID;
  - it reads the disk's capacity again;
  - it takes any size that is not 0, with no exact size since its review F-04.

  Whether this plugin compares the exact size is left to the later work.
- **Finding 2, the owner check.** The stage diff's note names it, and so do stage 5's "What must hold", Testing's list of the cases unit tests show, and Table 8.
- **Finding 3.** A file system turned read-only by itself is read from mountinfo as `rw` in its mount options and `ro` in its super options, and answered Internal in stages 1 and 5. A mount made read-only by its flags or its access mode is not taken for damaged, so a healthy `ro,noatime` passes.
- **Finding 4, the owner check's terms.** It compares the context's `iqn`, without sysfs's newline, and the last field of `H:C:T:L`, and keeps waiting while the device is another volume's.
- **Finding 5.** The rule above holds from stage 5 on as well, before the comparison, so CSI's AlreadyExists stays for a capability that does not fit.
- **Finding 6, the read of 4 KiB.** It runs in a goroutine of its own, until the call's deadline or 60 s without one. At the deadline the stage answers the context's error, runs no logout, and leaves the read behind.
- **Finding 7, risk 23.**
  - It says "as today" and "Guard: none in this document".
  - Its trigger is a session down past `replacement_timeout`.
  - It moved to the risks this document does not bring.
- **Finding 8.** The Future work section of the format is in the conditional, and names `Mount`'s skipped `fsck -a`.
- **Finding 9.** The Rationale and Relationship to other designs name risk 23, T24 and T25.
- **Finding 10.** The size note keeps the refusals above the limit and above `maxVolumeSize` for a source, and decides its OutOfRange where `sourceFits` runs.
- **The nits:**
  - "each later look", and what is answered past the loop's bound;
  - the 16 MiB limit for a volume made without a source;
  - "the required size" for a repeated create's grow;
  - the `iscsiErrSessExists` comment;
  - question 111's "Decided by";
  - Metadata's date;
  - kub-testing's change log.
- **Testing step 15,** held back from the eighth review: its Aborted holds from stage 5 on.

All 40 item diffs still apply alone to `03fc012`. The changed diff comment keeps its line count. Both checkers pass, and no question is open.
