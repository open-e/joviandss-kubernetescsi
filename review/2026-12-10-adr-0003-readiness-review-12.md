# ADR 0003: readiness to be implemented, twelfth review

Date: 2026-12-10. Record: the version committed at `8781047` (14,376 lines, SHA-256 `ead91167ecbd2325…`, questions 1 to 115 decided, none open). Code: `03fc012`. This is a report only: nothing in the record or the code was changed.

Line numbers without a file name refer to the record.

A file `review/2026-12-09-adr-0003-readiness-review-11.md` appeared while this review ran. Another session wrote it, on the same version of the record, so this review is numbered 12. Its findings were checked here one by one: the last section says how each came out.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **Built, for the first time.** Go 1.26.12 was put into the session's scratch folder, since the machine has no Go toolchain. The module asks for `go 1.26`.
  - All 55 diffs (40 item diffs, 15 of Dead code) apply alone to `03fc012`.
  - Each of the 40 item diffs was applied alone, then built, vetted and unit tested.
  - The diffs that do not build alone were built in the groups that their notes name.
  - The 15 diffs of Dead code were built and tested together.
  - The node-lookup diff was built after `go mod tidy`.
  - The four segments were compiled word for word on top of the search diff, and tested with about 2 million random names and 3,499 made-up snapshots.
- **Read here:** Metadata to Options considered, the Decision, What changes, Consequences, Risks, Affected systems and files, Testing, questions 2, 53 and 109 to 115, Relationship to other designs with the Future work sections, the four segments, the compliance matrix and What "compliant" means.
- **Four independent checks**, each ending with a go or no-go:
  - A: the names, the IDs and the snapshots of stage 3 with question 115, their segments and diffs;
  - B: the controller's answers of stage 4 and their diffs, against CSI v1.9.0 and the sidecars;
  - C: the node path of stages 1 and 5 and their diffs, against CSI v1.9.0 and k8s.io/mount-utils v0.30.0;
  - D: decisions 1 to 115 against the body, the counts, the findings against the items, the risks, Testing, Table 8 and Advice.
- **Checked by hand here:** every finding below, against the record, the code at `03fc012`, the diffs, the text of CSI v1.9.0, mount-utils v0.30.0, and the recordings of jdss-rest-api-spec, which were only read.
- **Scope:** findings of reviews 1 to 10 are not repeated, unless their correction is incomplete.
- **Limits:**
  - Nothing ran against an appliance or a cluster.
  - The diffs of stage 3 were not regenerated for question 115, as their notes say. So no tree with the whole of stage 3 as decided was built.
  - The appliance's answer to a `search` that is no valid pattern is not recorded (finding 5).

## Verdict

**Go, once finding 1 is corrected in the items of stage 3 and of CreateVolume.** The four checks say the same, and none found a blocker. Stages 1, 2, 6 and 7 can start as written.

**After this review:** on 2026-12-11 the user left finding 1 to a different ADR (see the note under finding 1). The stages of ADR 0003 no longer wait on it.

- **One finding is major:** finding 1. A CreateVolume from a snapshot that the plugin did not name succeeds once, and its retry answers AlreadyExists. Question 115 added such snapshots as sources, and no item changed the comparison of a repeated request.
- **Question 115 is the weak place.** Findings 1 to 5, 10 and 11 all come from it: it was worked into the items of the lists, and not into every place that reads a snapshot's name. They should be settled before the commits of the snapshot IDs.
- **Findings 6 to 9 and 14 are on the node,** and should be settled before the commits of stage 5. Finding 13 should be settled before the first node commit of stage 1, since it decides how the node's unit tests run.
- **Finding 15** is three small answers, for the commits of stage 4.
- **The rest is bookkeeping** that can go with the documents.

What holds:
- **The diffs apply and build.** 27 of the 40 item diffs build alone. The other 13 fail only on names that another diff or the item supplies, as their notes say, and build in those groups: the names with the intermediate snapshot, the search with the lookup and the create check, the capabilities with the node's checks, the two stage diffs, the unstage, and the size once `ControllerPlugin` has its `blockSize`.
- **`go vet`:** no diff adds a report to the three that `03fc012` has in `pkg/node`.
- **The unit tests** pass with every diff alone, but for the diffs whose notes say which tests they break, and for two notes that are incomplete (nit 1).
- **Dead code:** the 15 diffs together build and pass the tests. They remove 163 lines in seven files, as stage 2 says.
- **The node lookup:** `k8s.io/client-go`, `api` and `apimachinery` v0.37.3 exist. `go mod tidy` writes `go 1.26.0`, raises `golang.org/x/net`, `google.golang.org/protobuf`, `k8s.io/utils` and `k8s.io/klog/v2`, and adds about 35 indirect requirements, as the item says (2144-2149). The tree builds and its tests pass.
- **The names of stage 3:**
  - about 2 million random names of 1 to 128 bytes round-trip or take the hash form, and no two CSI names give one name on JovianDSS;
  - the limits 128, 113, 12 and 255 hold, and so do the figures of Testing step 20;
  - the forms of an earlier release, `vp_`, `vb_`, `sp_` and `sb_`, are read as no name of the plugin.
- **Question 115's IDs:** for 3,499 made-up snapshots, the ID that `SnapshotID` gives leads `ReadSnapshotID` and `SnapshotByID` back to the same snapshot. No ID passes 128 bytes. No two snapshots share an ID of the form `<volume>@<snapshot>` or `sx_`.
- **The counts,** recounted by script: 115 questions, 42 items in stages of 3, 1, 8, 14, 9, 6 and 1, 60 findings split 35, 20, 2 and 3, 25 risks, 31 testing steps, 22 rules, seven departures from a MUST and two from a SHOULD, the same at 893-915, 2798-2838 and 14142-14196.
- **Reciprocity:** every finding has one Assigned to row, every item names the findings assigned to it, and each item's rules are those its findings break in Table 10.
- **Table 8** lists every file that a diff touches, under a matching stage.
- **Decisions 110 to 114** are carried as decided in the items, the risks, Testing and Future work. The successor links that review 10 asked for are in place.
- **The controller's answers** match the tables of CSI v1.9.0 or a declared decision, but for finding 15: InvalidArgument for a missing field, NotFound, OK or an empty list for a made-up ID, AlreadyExists and OutOfRange for the size, FailedPrecondition for an object in use, Aborted for a held lock, and NotFound, Unavailable and AlreadyExists in the publish.
- **The size of a new volume,** run on the create diff: no range gives 1 GiB; 1,000,000,000 bytes give 1,000,013,824; a required size and a limit of 1,000,000,000 answer OutOfRange; a limit of 15 MiB answers OutOfRange; 1 byte gives 16 MiB.
- **The node's answers** match the tables of CSI v1.9.0, but for the one of finding 15. Stage 1 and stage 5 agree on questions 100, 103, 107 and 108.
- **The wait and the read of the stage diff,** run with stage 1's helpers stubbed in: a read that hangs in a call without a deadline answers DeadlineExceeded at the limit, a canceled call answers Canceled, a short read answers Internal, and a device that never appears answers DeadlineExceeded. A command that the context kills has exit status -1, so a stopped `blkid` is not read as an empty disk, and no format follows.
- **Citations:** the file and line citations of stage 3, stage 4 and the node items hold against `03fc012`, and those of k8s.io/mount-utils v0.30.0 hold against its source. Nit 14 is the exception.

## Major

### 1. A repeated CreateVolume from a snapshot that the plugin did not name answers AlreadyExists

Question 115 lets CreateVolume take a snapshot ID of the form `<volume>@<snapshot>` or `sx_` (6649). Risk 15 (3159-3161) and Testing steps 2 and 25 (3350-3351, 3648-3650) promise that "a volume can be made from it".

The comparison of a repeated request was not changed with it:
- the snapshot-ID item keeps `NewSnapshotDescFromSDS` for "the source that `VolumeComply` compares with a repeated request" (1482-1485), and moves only the entries of ListSnapshots to `NewSnapshotDescOfNames` (1498-1515);
- the create item says only "that its origin is the requested snapshot" (1967);
- `pkg/controller/controllerplugin.go:473-481` reads the origin with `NewVolumeDescFromVDS` and `NewSnapshotDescFromSDS`, and answers AlreadyExists when either fails. No diff changes those lines;
- with the names diff applied, `NewVolumeDescFromVDS("vp_pvc-1")` fails, and so does `NewSnapshotDescFromSDS` for `autosnap_…` or for a clone's intermediate snapshot.

So the first call makes the volume, and every retry of the same request is answered AlreadyExists. That breaks `rule_csi_repeated_call_answers_as_the_first`, and the create item's own "on a repeated call too" (1985-1986). The grow of question 99 cannot recognise such a source either. Testing steps 2 and 25 send one call, so they do not show it. ListVolumes reports no source for such a volume (1773-1778), which is consistent but should be said in question 115.

A snapshot of an earlier release, `vp_x@sp_y`, is the case question 115 was decided for.

**Fix:**
- in the snapshot-ID item and the create item, compare `SnapshotID(origin volume, origin snapshot)` with the requested ID, and build no descriptor of the origin;
- add a unit test of a repeated restore from an ID of each new form, and a repeated call to Testing step 2 or 25;
- see finding 4: the comparison needs the origin's whole names.

**Decided on 2026-12-11:** not corrected in ADR 0003. The user found the problem more complex than first estimated, and left it to a different ADR. ADR 0003 records that as question 117, with the finding `bug_plugin_ctrl_repeated_create_from_snapshot_not_named_by_plugin_answers_already_exists` among those left for later, risk 26, and kub-testing T27. No item, diff or test of the record changed. The cut of an origin at `:` or a space, finding 4, is part of that work.

## Minor

### 2. The paged read that can skip a snapshot now breaks a rule, and the record still counts three faults

Question 115 added `rule_csi_list_snapshots_returns_every_snapshot`: ListSnapshots "lists every snapshot of the storage system that its filters take" (14371-14376). The finding left for later says "ListSnapshots can leave a snapshot out" of a list of more than 100 (12630).

The record still counts that finding as one that breaks no rule:
- 14211-14217 names it among "five" that break none;
- Table 10's row of the rule (12336) names only the new finding, and "a finding in no row breaks no rule" (12275-12276);
- the Decision (885-890) and Consequences (2798-2801) say "three faults";
- the snapshot-ID item's "What must hold" says "lists every snapshot of the pool" (1519), beside Consequences' "could still skip a snapshot" (2889).

Question 115 also makes the lists longer, since every snapshot of the pool is now in them, so the skip becomes likelier.

**Fix:** add the finding to the rule's row, as left for later; count four faults at 885-890 and 2798, and four and three at 14211-14220; qualify 1519. Or take kub-testing T20 into this work.

### 3. A volume restored under the name of its source snapshot takes that snapshot with it

`IsIntermediateSnapshotOf` tells a clone's intermediate snapshot by its name alone: the clone's name on JovianDSS, or the hash form of its CSI name (8936-8942 of the diff, 1673-1675). Three places rest on it, and on `isIntermediate`, which takes any snapshot whose name reads as a volume's (`pkg/driver/restwrappers.go:40-46`):
- DeleteVolume of a clone deletes its origin snapshot when that is its intermediate one (2044-2048). The item says "the CSI snapshot that a volume was restored from has another name, and stays". Since question 115 that is no longer always so: a snapshot `v_src@v_out` is listed under that ID, and a volume named `out` restored from it has it as its origin. DeleteVolume of `out` then deletes the snapshot;
- a first clone of `src` named `out` deletes a snapshot `v_src@v_out` that is there already and has no clone, and takes a new one (2005-2010);
- DeleteVolume of the source removes every such snapshot without a clone (1679-1680).

Before question 115 no CO could hold an ID of such a snapshot. Now ListSnapshots gives one, and a VolumeSnapshotContent can be made from it by hand. Under Kubernetes the names do not meet by chance, since a new volume is named after its claim's UID. csi-sanity and an operator choose their names.

**Fix:** say in question 115 and in risk 14 that a listed snapshot whose name reads as a volume's is the plugin's to remove. Refuse a CreateVolume from a snapshot that `IsIntermediateSnapshotOf` would take for the new volume's own, and add the case to the unit tests of the delete item.

### 4. The origin of a volume is read only up to `:` or a space

The REST module reads an origin with the pattern `[\w\-\.]+` for each part, not anchored (`pkg/rest/types_methods.go:34`, `:205-210`). JovianDSS takes `:` and a space in a snapshot's name (jdss-rest-api-spec, `…/volumes/+volumename+/snapshots/POST.tsp:43-44`). So `Pool-0/v_a@snap:1` reads as the snapshot `snap`, and `Pool-0/v_src@v_x:backup` as `v_x`.

The plugin's own names hold neither character, so this did not matter before question 115. Now such a snapshot is a source:
- a volume restored from it never matches its request, even after the fix of finding 1;
- in the second example the cut name is the name of a volume, so ListVolumes and the cleanup of DeleteVolume can take it for an intermediate snapshot.

**Fix:** read the snapshot's part as everything behind `@`, with the pattern anchored at both ends. Name the change in the REST module's part of Table 8.

### 5. An ID with `@` reaches the appliance as a search pattern

`zfsName` refuses only an empty part, `.`, `..`, `/` and `@` (7575-7577). The snapshot's part of an ID `<volume>@<snapshot>` is then sent as `search` (7588-7592), which JovianDSS reads as "a case-insensitive regular expression" (jdss-rest-api-spec, `…/pools/+poolname+/snapshots/GET.tsp:126`). The segment's text says that "a name that ZFS takes holds no character that breaks such a pattern" (7529-7531). That is true of a name on the appliance, and not of an ID in a request: the compiled segment takes `a@b[`, `a@*` and `a@b(` as IDs the plugin can have made.

What JovianDSS answers to a pattern that is not valid is not recorded. An ID that no snapshot can have should be answered as a made-up one (1620-1623), without a request.

**Fix:** let `zfsName` take only what JovianDSS takes in a name: letters, digits, `_`, `-`, `.`, `:` and a space. Answer any other ID as one the plugin cannot have made. The same closes odd bytes in a source volume ID of ListSnapshots, which goes into a REST path.

**Also:** a snapshot whose name ends in a space is listed with an ID, but "reading or deleting it by name failed" on the appliance (`POST.tsp:44-45`). Name it as a known limit.

### 6. A read-only publish that stops between its two mounts leaves a writable bind

A read-only bind is two commands: the bind, then a remount with `ro`. The library does it so (k8s.io/mount-utils v0.30.0, `mount_linux.go:133-138`), and so does the mount interface of the commands diff (`MountSensitive`, 11506 on). When the second command fails, or the call's time is up between the two, which stage 5 makes possible, the target path is a writable bind.

The record's cleanup does not undo it:
- stage 1 removes the target path "if this call created it" (1378-1379), and `os.Remove` fails on a mount;
- the retry finds a mount that is not read-only under a request that asks for one, and answers AlreadyExists (2506-2515).

So the same request answers AlreadyExists on every retry until someone unmounts the path, against `rule_csi_repeated_call_answers_as_the_first`. The pod stays stuck until it is deleted.

**Fix:** when the mount of a publish fails and the target path is a mount that was not there before the call, unmount it before the path is removed. Add a unit test that fails the second command.

### 7. The unstage unmounts once, and then logs out

Stage 1 expects mounts stacked at a staging path, "as today's code can leave them" (1280-1282). The unstage of stage 5 unmounts the staging path once (2462-2463; `UmountVolume`, `pkg/node/host.go:217-220`, calls `UnmountWithForce` once) and then logs out (2464-2472). With two mounts of the volume at the path, one stays, and the logout takes the disk from under it.

Only code before stage 1 makes such a stack, so the case is a node that was not drained before the upgrade ([risk 13](../docs/adr/0003-iscsi-csi-operational-compliance.md#risks)). The stage of question 103 later cleans such a mount, but what the file system had not yet written is lost.

**Fix:** in step 1 of the unstage, unmount until the path is no mount, and answer Internal, without a logout, when a mount stays. Add the case of two mounts to the unit tests.

### 8. A larger volume whose file system the stage does not grow is a departure that is not declared

The stage grows only ext3, ext4 and xfs, and for another type logs at Info and goes on (2384-2391). The controller refuses a volume larger than its source only for SINGLE_NODE_READER_ONLY (1866 on). So a clone or a restore that asks for more than its source, with a file system type such as ext2, is made, grown on the appliance, and shown to its pod at the size of its source.

That is the case of question 104, which the record declares for a mount with the flag `ro` only (14180-14186).

The stage also decides by the wrong name. It reads the type from the capability (10984-10989 of the diff), and the library's `NeedResize` reads the format from the disk, and answers an error for any format but ext3, ext4, xfs and btrfs (k8s.io/mount-utils v0.30.0, `resizefs_linux.go:108-150`). The library mounts a disk whose format differs from the type asked for, with a warning only (`mount_linux.go:585-589`). So an ext2 disk staged with the type ext4, or with none, answers Internal after its mount, and again on every retry, which is the outcome the item set out to prevent (2387-2391).

**Fix:**
- widen the declared departure to a file system type that the stage does not grow, or answer OutOfRange in `sourceFits` for such a type, as for the reader-only mode;
- decide the grow by the disk's format, or take that error of `NeedResize` as "not grown".

### 9. The departure of question 78 is wider than the stage item

The Decision (899), its summary (1165), question 78 (5740, 5750: "The mount flags are not compared") and the declared departure (14149-14153) say that a repeated stage that differs only in "the mount flags of a stage" answers OK. The stage item compares read-only, and takes a request as read-only "for a capability whose mount flags hold `ro`" (2342-2348). So a repeat that differs only in `ro` answers AlreadyExists. Testing step 28 (3677-3678) can be read either way.

**Fix:** write "the mount flags, but for `ro` and `rw` among them" in the four places, and say in step 28 that the first stage had the same flag.

### 10. In the NFS build, DeleteSnapshot now reaches every snapshot of a NAS volume

Question 115 holds for both builds, and says that a DeleteSnapshot of a listed snapshot deletes it "unless a clone keeps it" (6661). The NFS driver's DeleteSnapshot does not stop at a clone: it sorts the clones by their first letter, and deletes each whose name starts with `s` (`pkg/driver/nfs_driver.go:599-625`; `IsSDS`, `pkg/driver/snapid.go:26-28`). The record knows that fault and leaves it to the NFS record (6810-6811). Until now it could reach only a snapshot that the plugin named. With the new IDs it reaches any snapshot of any NAS volume of the pool.

**Fix:** until the NFS record, let the NFS build's DeleteSnapshot answer FailedPrecondition to a snapshot that has a clone, or keep the IDs of question 115 out of that call in the NFS build. Say which in Future work: the NFS build.

### 11. What questions 110 to 115 did not reach in the body

- **The findings left for later.** Question 2 ends with "so five are left" (3783), its summary with "five since question 75" (1033-1034), and question 56 with five (5190). The body has seven (933, 2853).
- **Consequences** has no entry for question 115: every snapshot of the pool is listed, the snapshots of an earlier release and of other tools among them, and each can be restored from and deleted by its ID. Risks 2, 14 and 15 carry it, and Consequences does not.
- **"No volume in an ID".** The Decision (966-967) and Consequences (2904-2906) say that a snapshot's ID holds no name of its volume. `<volume>@<snapshot>` does.
- **Earlier outcomes without a note of question 115:**
  - question 28, question 53 (5096), the create-snapshot item (1583) and risk 14 (3120-3121) answer AlreadyExists to a name "a snapshot of another volume has", where the search item says that one on a volume the plugin does not read "does not stop it" (1564-1567);
  - questions 21, 40 and 86 and Testing step 6 (3423-3432) send no request for an ID with a known prefix and bad content, where the source volume ID of ListSnapshots is read as any name and sent (1623-1635);
  - question 46 (4882) narrows ListSnapshots "to the forms the plugin reads", where risk 14 says "every snapshot of the pool" (3115-3117);
  - question 82 (5846) calls an intermediate snapshot "no CSI object", where it is now listed under an ID (1676-1678);
  - risk 12 (3092) says "a search returns fewer snapshots than that", where a lookup of `sx_` or `vx_` reads the whole pool (1556-1560).
- **Relationship to other designs** lists the later work up to T25 (6678-6700), and not T26 of question 112.
- **Risk 15's guard** says that the changelog and the upgrade notes tell "how to bring such a snapshot back under its new ID" (3162-3165). Stage 7 puts that in the naming guide alone (2743-2746), and not in the changelog (2757-2759) or the upgrade notes (2776-2780).
- **Advice:** the entry of 2026-12-09 (7247-7249) names risk 24 only, and not risk 25, T26, the two new findings, the new rule or `--diskreadtimeout`.

**Fix:** continue the three chains with "six since question 110, seven since question 112"; add the Consequences entry; add a sentence "Question 115 later…" to each earlier entry; add T26, the two document texts and the Advice entry.

### 12. Tests that the record does not name

- **A repeated restore** from an ID of question 115 (finding 1).
- **DeleteSnapshot by an ID `<volume>@<snapshot>` or `sx_`,** and the FailedPrecondition for a clone's intermediate snapshot (1678-1680). Testing lists such IDs and restores from them (3343-3351, 3648-3650), and deletes by none.
- **Question 74's delete of a volume that fails to grow** (1863-1864). It is in no "What must hold", in no list of unit tests of its item, and not among the cases that no step brings about (3731-3743).

### 13. The unit tests of `pkg/node` do not run as the repository runs its tests

What changes asks that each commit build "with nothing new from `go vet`", and that "the unit tests of an item are written with it" (1221-1224). For the node that does not work as written:
- `pkg/node` has no test file at `03fc012`, so the node items write its first ones;
- `go test ./pkg/node/` fails there before any test runs: the vet that `go test` runs reports a format string that is not constant at `pkg/node/iscsi_stage.go:117` and `pkg/node/targetapi.go:516`, `:524`. The module asks for `go 1.26`, where that check is on. No diff removes the three;
- `make test` and `make vet` leave `pkg/node` out, and `make vet` leaves `pkg/common` out too (`Makefile:82-86`).

**Fix:** in the first node commit of stage 1, repair the three lines and add `./pkg/node/...` to both targets, and `./pkg/common/...` to `vet`. Or say in What changes that the node's tests run with `go test -vet=off`.

### 14. `fsck` keeps a child after the call's time is up

The commands item promises that "when a call's time is up, no command of it is left running" (2573-2575). The library runs `fsck -a <device>` (k8s.io/mount-utils v0.30.0, `mount_linux.go:497-498`). The `fsck` of util-linux runs the checker of the file system, `fsck.ext4`, as a child, and a kill of `fsck` does not reach it. The library's runner has no `WaitDelay` (2549-2550), so the call waits until the child closes its output: it ends after its deadline, and keeps the volume's lock until then. Nothing overlaps, but the item's sentence does not hold for this command, and a runner with a `WaitDelay` would let a retry run beside the checker.

Check C ran it in the tree of the commands diff, with a command that starts a child and a deadline of 0.5 s. The runner given to the library returned after 8 s, when the child ended. The node's own command, with its `WaitDelay`, returned after 5.5 s. A command started with a context that is done fails at once, so no mount follows the stopped `fsck`.

**Fix:** name `fsck` in the item and in Testing step 27, beside the read of 4 KiB, as a command whose child the call waits for, and keep the library's runner without a `WaitDelay` for it. Or start the commands in a process group of their own and stop the group.

### 15. Three answers that the record's rules do not cover

- **Four calls answer Unimplemented with an empty message** (`pkg/controller/controllerplugin.go:1042`, `:1047`, `:1052`; `pkg/node/nodeplugin.go:263`). `rule_csi_error_status_message_describes_the_failure` (14238-14243) asks a message of every answer other than OK. The matrix says that the calls that answer Unimplemented "have no finding of their own" (12304-12306), and only the diff of NodeExpandVolume adds a message.
- **A CreateVolume whose content source is neither a snapshot nor a volume** answers Unimplemented (`pkg/controller/controllerplugin.go:382`), and no item changes it. CSI says of the source that "one of the type fields MUST be specified", and gives InvalidArgument to a missing required field, as question 114 decided for the node.
- **The node answers Internal for a volume that does not exist,** where the tables of the four node calls give NotFound under a MUST. The rule argues it (14291), and the list of the seven departures (14142-14186), which the Decision counts from, does not hold it.

**Fix:** give the four calls a message and the source InvalidArgument, in the items of stage 4. Add the node's answer to the departures, as an eighth, or say at 14291 why it is not counted.

## Nits

1. **Two diff notes are incomplete.** The snapshot-ID diff alone makes `TestSnapshotIDFromACSIRequest` panic at `pkg/driver/lunid_test.go:64`, which stops the other tests of `pkg/driver`, and its note names no test. The names diff breaks that test too (`lunid_test.go:57-84`), and its note cites only `:16-20` and `:121-125`.
2. **Stage 5, step 3.3** (2376) still reads "wait for the device, and check that it reads", without the owner check. Review 10's nit is open.
3. **The IDs item:**
   - the source volume ID of ListSnapshots answers an empty list for `/`, `@` or more than 128 bytes (1625-1626); the segment's `zfsName` also refuses an empty name, `.` and `..`;
   - step 3 gives InvalidArgument to "an ID with a prefix the plugin reads" and a rest that does not fit (1628-1629), where the segment reads `s_a@b` as an ID with `@`. Write "a snapshot ID without `@`".
4. **The intermediate snapshot:**
   - the comment of the diff says that ListSnapshots takes it "for no CSI snapshot" (8905-8907), against the item (1675-1678), and the diff's note does not name the comment;
   - the item says it is listed under `<source>@<name>` (1677). In the hash form the ID is always `sx_`: that form is taken only for a source name of 114 characters or more, which with the 67 of the hash passes 128 bytes.
5. **Metadata** (95) says of the diffs that "none is built alone". This review built each alone.
6. **The departure at 14162-14165** begins "On a pool that a Proxmox cluster also uses". One ID names two snapshots wherever someone other than the plugin makes two snapshots of one name in the plugin's forms.
7. **The size of a new volume:**
   - a capacity range with a negative bound, or with neither bound, is taken as no range by `volumeSize` (9565 on), and the volume gets 1 GiB. CSI says the fields "MUST NOT be negative" and that one "MUST be specified". No CO sends such a range;
   - the item names "the refusals of a required size above the limit or above `maxVolumeSize`" (1910), and its bullets on the size (1844-1880) state neither that refusal nor its value. Only the diff has them: OutOfRange above 1 EiB.
8. **ListSnapshots with a snapshot ID** reads no `starting_token` (`pkg/controller/controllerplugin.go:825-848`), so a token that is not valid is answered OK there, and Aborted without the ID. No CO sends both.
9. **Wording:**
   - 5305 says "two things" above three bullets;
   - question 2's choice says "the eight" (3780), where the Scope (685) and Table 6 (726) say seven;
   - 7221-7222 says that questions 110 and 111 "are open", against "Open: none";
   - question 91 (6059) says "Question 97 asks about it", as if 97 were open;
   - question 72's bullets (5599-5605) give the outcome from before questions 83, 86 and 87.
10. **Links to later questions that are missing:** questions 67 and 73 to 113, question 81 to 104, question 24 to the `sx_` of 115, and question 115's References to question 46.
11. **Diffs that differ from their items where their notes say nothing:**
    - the stage diff runs only the logout after a read that fails (11075-11079), where the item says "log out as a failed mount does" (2333-2334), and a failed mount also deletes the node record (`pkg/node/iscsi_stage.go:113-114`);
    - the `umount` of the commands diff returns every failure (11543-11548), where the library takes "not mounted" as done (`mount_linux.go:875-889`). A race with another unmount then answers Internal, and the retry heals it;
    - the publish diff looks for the volume among the target's LUNs by its name alone, where the item says "as LUN 0" (2181);
    - the create diff keeps `VolumeComply`'s comparison of a volume source by the origin's volume alone, where the item asks that the origin be the volume's own intermediate snapshot (1964-1966);
    - the note of the delete-snapshot diff says that it leaves the read of the error "as it is" (10098), and the diff changes `err.GetCode()` to `jrest.ErrCode(err)`, which matters for its merge with stage 1's diff.
12. **The order of two checks of NodePublishVolume** is not stated: the FailedPrecondition for a missing staging path, and the InvalidArgument for a missing access type or mode. "Once its capability is checked" (2270-2272) does not say whether the mode is part of that. In the diffs a publish that lacks both answers FailedPrecondition.
13. **A publish "can run up to 120 s past the attacher's 60 s"** (2203). It sends up to four requests one after another, and each can take `idletimeout`. Risk 20 says only "can run past".
14. **One citation is off by one:** the `SafeFormatAndMount` of `pkg/node/host.go:92-95` (2554, 5309) is at `:93-96`.
15. **"Restore" is not defined.** The record writes "restore" or "restored" 48 times for a CreateVolume whose content source is a snapshot, and Table 15 defines neither that word nor "clone". In its plain sense the word says that the source volume is put back into the state of the snapshot, which no call of the plugin does. The word is Kubernetes' (`restoreSize`, "ready to be used to restore a volume", `deploy/joviandss/crdt/volumesnapshotcontents.yaml:24`, `:146`). CSI v1.9.0 does not use it: the new volume is "pre-populated with data from" its source. Risk 10 has "After a rollback, the restore and the delete of such a snapshot" (3071), where the rollback is of the plugin's release. Add both words to Table 15, or write "a volume made from a snapshot". This nit was added on 2026-12-10, after the user asked what the word means. On the user's request the record was then changed the same day: the word is written out as "a volume made from a snapshot" or "a CreateVolume from a snapshot". That change came after this review, and so did two new Appendix parts, JovianDSS-Proxmox and Name prefixes, whose tables moved the tables behind them: Terms is now Table 17. So the line numbers and the table numbers of this report hold for the version at `8781047` only. Later the same day the record also renamed the hash form of a name, on the user's decision (question 116): where this report says `vs_` and `ss_` for the format after stage 3, the record now says `vx_` and `sx_`. Finding 1 is not changed by that.

## The eleventh review's findings

Each was checked against the record and the code. Its priorities are its own.

| Its finding | Outcome here |
|---|---|
| 1, a restored volume's delete removes its source snapshot | Confirmed, with the name that must meet: finding 3. |
| 2, two listed snapshots with one ID | Not carried. Question 53 decided it, and the record declares it (14162-14165). Question 115 does not widen it: such snapshots were listed before. Nit 6 is what remains. |
| 3, a retry of a restore fails, and the origin is cut | Confirmed: findings 1 and 4. |
| 4, the NFS build's delete path | Confirmed as a wider reach of a fault the record leaves for later: finding 10. |
| 5, a target path that holds another volume's bind | Not carried. CSI asks no check of what a target path holds, and the kubelet's target path holds the pod's UID and the volume's name. |
| 6, a failed read-only publish leaves a writable bind | Confirmed: finding 6. |
| 7, unstage logs out over a second mount | Confirmed: finding 7. |
| 8, `fsck` outlives the deadline | Confirmed for the child. With the library's runner the call waits for it, so no retry overlaps: finding 14. |
| The paged list and the rule | Confirmed: finding 2. |
| An empty or negative capacity range | Nit 7. |
| A larger clone with a file system that is not grown | Confirmed: finding 8. |
| The token of ListSnapshots by ID | Nit 8. |
| `volume_context` in CreateVolume and not in ListVolumes | Not carried. The field is optional, the code is today's, and no item changes it. |
| Relative staging and target paths | Not carried. The absolute path is a duty of the CO. |

## Outside the record

- **The code at `03fc012`:** the three `go vet` reports in `pkg/node` (finding 13), and the two unanchored patterns of `pkg/rest/types_methods.go:32-34` (finding 4).
- **This machine** has no Go toolchain and no container runtime. The builds of this review used a Go 1.26.12 downloaded into the session's scratch folder, which does not last.
- **jdss-rest-api-spec:** nothing to report. It was only read.
