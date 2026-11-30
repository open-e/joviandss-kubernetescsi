# ADR 0003: readiness to be implemented, fifth review

Date: 2026-11-30, on the uncommitted working copy of the record (13,252 lines, questions 1 to 106 decided, none open). This is a report only: nothing in the record was changed.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **Three independent checks:**
  - the diffs, alone and merged, with a search of the merged tree for identifiers that no file defines any more;
  - the record's consistency since the fourth review, and one reading of What changes as an implementer reads it;
  - the behaviour changed since the fourth review, against the code, CSI v1.9.0, csi-test v5.6.0, external-provisioner v2.1.2, k8s.io/mount-utils v0.30.0 and the recordings.
- **Scope:** findings of the four earlier reviews are not repeated, unless their correction is wrong or incomplete.

## Verdict

**Close. No finding needs the user's answer.** Three corrections of the fourth round are wrong or incomplete (findings 1 to 3), and should be fixed before stages 4 and 5. The rest are small.

What holds:
- All 55 diffs apply alone to `03fc012`. Merged in order, 37 apply, 3 merge cleanly and 15 conflict, the same set as before, and the notes explain every conflict.
- In the merged tree, no identifier that a diff uses lacks a definition, but for `cp.blockSize`, which a note leaves to the item. No later diff uses a name an earlier one removes.
- No call across diffs disagrees with the signature it calls.
- The departures agree everywhere: seven from a MUST and two from a SHOULD. Question 106 adds none.
- `nouuid` works with the library's format and mount, a read-only mount, the grow, the comparison of a repeated stage and the masking of flags in the log.

## Corrections of the fourth round (major)

### 1. Stage 5 says that question 88's refusal reads the mount flags

Stage 5 (2106-2107): "The grow of step 3.5, the comparison of a publish and the refusal of question 88 read the flags the same way." Against it stand question 104 (5933, "The refusal of question 88 stands for the access mode"), the Decision (903-905) and `sizeFixedAtCreate`'s comment (8696-8698). Read as written, an implementer would refuse the volume question 104 decided to make.

**Fix:** drop "and the refusal of question 88". Say that the refusal reads the access mode alone, and put the reason in the comment list of question 88 (1716-1719), as the diff already does.

### 2. The source's block size is not in what the plan reads

The item (1739-1745) says the read of the source gives its `volblocksize`. It does not:
- the controller reads a volume through `cp.d.GetVolume`, whose `GeneralVolume` holds only `Name`, `OVolume`, `OSnapshot` and `Size` (`pkg/driver/general_volume.go:20-25`, filled at `pkg/driver/iscsi_driver.go:451-456`);
- `ResourceVolume.Volblocksize` is an undecoded `json.RawMessage` (`pkg/rest/types.go:131`), which the recordings give as a string of digits;
- a snapshot has no `volblocksize` (`…/snapshots/+snapshotname+/GET.tsp:163`), so a snapshot source needs a read of the snapshot's volume.

**Fix:**
- Name the three changes: a typed read in `pkg/rest`, as for `volsize`; a field of `GeneralVolume`, which both drivers fill; and the read of a snapshot's volume.
- Say what an unknown block size gives: 1 MiB, which every block size JovianDSS takes divides.
- Add the files to Table 8, and to the Decision's list of what `pkg/rest` changes.

### 3. Question 99's retry grow still rounds to the configured block size

The retry grows a volume left at its source's size "to the size chosen for the request" (1771-1775, 5812). In the diff that size is `volumeSize(capr, cp.blockSize)`. The larger-block rule of the fourth review holds for the first call alone, so its finding 2 comes back on the retry. That review named this path itself.

**Fix:** round the retry's grow to the larger of the configured block size and the existing volume's own, which VolumeComply reads.

## Small corrections (minor)

4. **A reader-only stage is mounted writable when the capability's flags hold `rw`.** The library builds `-o <plain>,defaults,<sensitive>` (mount-utils v0.30.0, `mount_linux.go:327-331`). So the access mode's `ro` comes before the capability's flags, and a later `rw` wins. That breaks `rule_csi_stage_honours_the_volume_capability`.
   - **Fix:** pass the access mode's `ro` as the last sensitive option. Correct the log diff's note (10679), which keeps it among the plain options.
   - Also: line 2103 says the library mounts a flag `ro` read-only, where it is the kernel. The library's own check of read-only, for its format, reads whole flags only.
5. **Setup order and the form of `blocksize`.**
   - `NewJovianDSSCSIISCSiDriver` runs at `controllerplugin.go:186`, before the `iscsi` section is read (`:190-198`). So the default and the check come first.
   - The driver sends `blocksize` only when it is above 0: a 0 is refused with 400.
   - `blocksize: 64K` fails the YAML parse (`pkg/common/common.go:150`) with an error that names no value. The guides say bytes only.
6. **Stacked mounts.** Today's code can stack a new mount on a stale one. Stage 1 does not say which mountinfo entry of the staging path it reads.
   - **Fix:** take the last entry, as the stage diff's `mountOf` does, and look again after an unmount.
7. **The NFS build and `PathExists`.** The pass of an `IsCorruptedMnt` error is in `nodeplugin.go`, which both builds share. The NFS stage would then mount over a stale NFS mount and answer OK, where it answered Internal.
   - **Fix:** limit the pass to the iSCSI build, and name the NFS case in its future work.
8. **XFS in stages 1 to 4.**
   - A stale XFS mount stages again only from stage 5 on, with `nouuid`. Stage 1's "What must hold" names only the session that came back.
   - "XFS" should say "the capability's type `xfs`".
9. **Notes and tables.**
   - The stage diff's note does not list `nouuid`, or the rule that the last of `ro` and `rw` wins.
   - The stage 1 diff's note does not list the `PathExists` change.
   - Table 8's rows for `host.go` and `nodeplugin.go` lack `nouuid` and `PathExists`.
   - Table 7's Docs row lacks the small block sizes, JovianDSS 2 and a clone's block size.
   - `growFileSystem`'s comment overstates the image: it holds `exfatprogs` and `dosfstools` too. Say "of the types the library grows, these alone".
   - `maxVolumeSize` is an untyped constant; type it `int64`.
10. **Step counts.** Stage 5 now changes step 3.4 too, for `nouuid` (1285, 2114-2115).
11. **Testing.**
    - "A volume made from a source with a larger block size is grown to whole blocks of its own" cites steps 4 and 29, which do not bring it about. The same goes for three more cases: the session that came back, a mount of major 0, and `ro` inside a flag of several options. List all four among the cases unit tests show.
    - Stage 5's "What must hold" does not state `nouuid`.
    - Two items name no step though one shows them: the failed setup (step 26) and DeleteVolume's FailedPrecondition (step 12).
12. **Question 105.**
    - Its "Decided by" still says that the guides tell users to set the block size before the first volume, and its Decision and summary do not carry the larger-block rule.
    - Stage 7 reads "say to say that a clone keeps" (2448-2449).
    - Consequences' "up to one block larger" leaves out a source's larger block.
    - The reservation figure of 1.065 at 64 KiB comes from one pool, and another gave 1.006. Give it as an example that depends on the pool.
    - The small-block reservation, and the change of JovianDSS 2's block size, have no risk.
13. **Question 103.**
    - Its "Decided by" still says "The unmount is that of NodeUnstageVolume", which the item now forbids.
    - Its Decision and summary leave out the rule that a mount of major 0 is never stale, under which a stale btrfs mount answers AlreadyExists.
    - Its references lack question 106.
14. **Metadata** names three reviews of What changes; there are four.

## What the implementer writes without a diff

The diff check listed what the items require and no diff holds:
- **Stage 1, the stage** (questions 100 and 103):
  - the device check after step 1;
  - the comparison of major 0 by source;
  - the sysfs check of a stale mount;
  - the unmount without `IsMountPoint`;
  - the pass of `PathExists`.
- **Stage 4, CreateVolume:**
  - question 99's VolumeComply: the source compared before the size, the narrow match of the source, and question 88's check before the grow;
  - question 105's setting, its check at setup, the driver's argument, the `Blocksize` of a create, and the commented key;
  - the source's block size and its plumbing (finding 2).
- **Stage 4, the publish and the lock:**
  - question 87's read of the LUNs on ResourceExists, and the comparison of the mode;
  - a restore's lock of its snapshot's volume.
- **Stage 5, the node:**
  - the order of the device check before the comparison;
  - `ro` read inside a flag of several options, in the comparison, the grow and the publish;
  - the grow of an existing mount;
  - `nouuid` among the plain options;
  - a corrupted mount unmounted at publish and unpublish.

## Follow-up, 2026-11-30

The user asked for the simple findings to be corrected, and for an open question where one is needed. None was needed.

**Corrected in the record:** findings 1 to 14.
- Question 88's refusal reads the access mode alone, and its comment says why the flag `ro` is not counted.
- **The source's block size:**
  - it is read into a new field `BlockSize` of `GeneralVolume`, from `volblocksize`, and from the snapshot's volume for a snapshot source;
  - an unreadable block size rounds to 1 MiB;
  - Tables 7 and 8 and the Decision name the files.
- Question 99's retry rounds to the larger block.
- **Reader-only `ro`:** it goes after the capability's flags, last among the sensitive options. The log diff's note says so. That diff needed no change, since it already appends `ro` after the flags.
- **Setup:** `blocksize` is read and checked before the driver is made, is sent only above 0, and is given in bytes.
- **Stage 1's stale-mount path:**
  - it reads the last mount at the staging path, and looks again after an unmount;
  - it passes over `PathExists` in the iSCSI build alone, and the NFS case is in that build's future work;
  - a stale mount of `xfs` stages again from stage 5 on.
- `growFileSystem`'s comment is fixed, and `maxVolumeSize` is `int64(1 << 60)`, keeping the diff's alignment.
- **Questions 103 and 105:** forward notes, the rule on major 0, and the larger-block rule.
- **Risk 22:** the reservation of small block sizes and JovianDSS 2's change, with the figures as an example that depends on the pool.
- Testing, step counts, notes, tables and Metadata are corrected.

**Not changed:** six "What must hold" passages name neither a step nor unit tests. The format spec (`docs/adr/README.md`) asks no such reference: that criterion came from the review's brief, not from the spec.

**Check:** `check_record.py` and `check_names.py` pass. All 40 item diffs still apply alone to `03fc012`. Risks now number 22, and no question is open.
