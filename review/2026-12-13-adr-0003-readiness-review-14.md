# ADR 0003: readiness to be implemented, fourteenth review

Date: 2026-12-13. Record: the version committed at `0df1105` (15,882 lines, questions 1 to 134 decided, none open). Code: `03fc012`. This is a report only: nothing in the record or the code was changed.

Line numbers without a file name refer to the record.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass with the working tree's `check_record.py`. The committed one does not (finding 3).
- **Built.** Go 1.26.12, the toolchain that the twelfth review put in a scratch folder, offline with its module cache.
  - Each of the 57 diffs (41 of the items, 16 of Dead code) was applied alone to `03fc012` with `git apply`, then built, vetted and unit tested.
  - The node package was vetted and tested with the stage 5 and stage 7 diffs that fix its three reports.
  - The 16 diffs of Dead code were applied together, in reverse order, then built, vetted and tested.
  - The temporary volume ran out of quota during the first run. The results below are from a second, complete run.
- **Four independent checks,** each ending with a go or no-go:
  - A: the names, the IDs and the snapshots: stage 3, the snapshot items of stage 4, questions 115 to 122, 126 and 133, with the segments and diffs, and Go programs over about 600,000 random names.
  - B: the controller's answers (stages 1 and 4) against CSI v1.9.0 and the REST error catalogue.
  - C: the node (stages 1, 5 and 6) against CSI v1.9.0, k8s.io/mount-utils v0.30.0 and Go's `os/exec`, with a test of a group kill.
  - D: decisions 1 to 134 against the body, the counts, the findings against the items, the risks, Testing, the tables and the links.
- **Checked by hand here:** every finding below, against the record, the code at `03fc012`, the diffs, mount-utils v0.30.0 and the recordings of jdss-rest-api-spec, which were only read.
- **Scope:** findings of reviews 1 to 13 are not repeated, unless their correction is incomplete. The last section says how those of reviews 12 and 13 came out.
- **Limits:**
  - Nothing ran against an appliance or a cluster.
  - The diffs were not merged into one tree, since they are drafted against `03fc012` alone and conflict by design.
  - Two figures in finding 2, open-iscsi's login time and the kubelet's deadline, are known defaults and were not checked here.

## Verdict

**Go for stages 1, 2, 6, 7 and 8 as written, and for stages 3 to 5 once their findings below are settled.** None of the four checks found a blocker.

- **Two findings are major.**
  - Finding 1: the search of the pool may not yet show a snapshot that was just made, so a DeleteSnapshot sent right after the create answers OK and leaves the snapshot. It should be settled before the commits of the pool search in stage 3.
  - Finding 2: once commands stop with their call, a first address that does not answer stops every stage of a target with two or more addresses. It should be settled before the commands item of stage 5.
- **Findings 3 to 10** change code or a risk, each in one stage: finding 3 before the first commit, findings 4 to 6 with stages 3 and 4, findings 7 to 9 with stage 5, and finding 10 with the documents.
- **Findings 11 to 16** are bookkeeping, for the record and kub-testing. They change no answer of the plugin.

What holds is listed at the end. The short form:
- 56 of 57 diffs apply alone.
- 29 item diffs build alone, and the other 11 fail only on names that another diff supplies, as their notes say.
- Every failing unit test is one that its diff's note names. No diff adds a `go vet` report.
- The counts, the assignments, the table of files and the links agree.

## Major

### 1. A snapshot just made may be missing from the search, and its delete then answers OK

**What the record says.** DeleteSnapshot, ListSnapshots by ID and CreateVolume from a snapshot find the snapshot only through the pool's list, `GET pools/<pool>/snapshots?search=…` (1607-1631). When the search finds nothing, DeleteSnapshot answers OK (1629-1630). Today these calls read the snapshot at its own path.

**What the recordings show.** This lag is recorded for the two sibling lists, not yet for the route itself, so the finding is not confirmed there:
- The two sibling lists hold the same MongoDB entries and page as `pools/<pool>/snapshots` does. Both lag behind a create:
  - a zvol snapshot made just before was missing from `pools/<pool>/volumes/snapshots` at one read and there 0.07 s later;
  - a dataset snapshot was missing from the NAS list for up to 0.24 s.

  (jdss-rest-api-spec `empirical/hurl/notes/jdss1-v4.md:330-337`, `:423-428`.)
- No probe reads `pools/<pool>/snapshots` right after a create. Its `GET.tsp:36` records only that it is right at the next read after a delete.
- The record says nothing of a lag.

**What goes wrong.**
1. A CO makes a snapshot and deletes it within a fraction of a second. csi-sanity's DeleteSnapshot test does this in its cleanup.
2. The search misses, DeleteSnapshot answers OK, and the snapshot stays.
3. The DeleteVolume of its volume then answers FailedPrecondition on every retry, since the volume has a snapshot.

That breaks `rule_csi_call_not_completed_answers_an_error`, and the leak is lasting.

**Correction.**
- Record how long `pools/<pool>/snapshots` lags after a create: a probe in jdss-rest-api-spec, run by its owner.
- Then either have CreateSnapshot answer only once the search shows the new snapshot, within a bounded wait, or have a lookup that finds nothing search once more after that time.
- Add a Testing step: CreateSnapshot, an immediate DeleteSnapshot, then DeleteVolume answers OK.

### 2. With two or more addresses, a first address that does not answer stops every stage

**What the record says.**
- Stage 5 tries the target's addresses in their order (2508-2536).
- Its commands item binds every command, the login among them, to the call's context (2729-2772; questions 60 and 129).
- The device wait lasts as long as the call (question 67).
- Nothing bounds the share of the call that one address takes.

**What goes wrong.**
1. The first address drops packets, for example on an interface that is down. Its login then waits for open-iscsi's own timeouts: with the defaults, 8 attempts of 15 s.
2. That uses up the call, whose deadline from the kubelet is 2 minutes. The call answers DeadlineExceeded before it reaches the second address.
3. The CO's retry starts again at the first address. The volume never stages while that address is dead.

Today the login has no deadline, so the loop goes on to the second address after the first fails. The kubelet's retry then finds the mount. So stage 5 brings this in.

The record does not name it:
- no risk mentions it;
- Testing step 31 covers a target of one address (4170-4176);
- Future work names the address loop as where multipath would begin (7989-7990).

**Correction.** Keep decisions 60 and 67, and bound each address:
- set the login's own timeouts in the node record the stage makes (`node.conn[0].timeo.login_timeout`, `node.session.initial_login_retry_max`) so that a dead address fails within a known share of the call;
- or start a retry from the address after the one that last failed.

Add a risk and a unit test with two addresses, the first of which hangs.

## Minor

### 3. Diff d19 does not apply, and the committed checker fails

**d19 does not apply.**
- Its last hunk, `@@ -32,3 +32,6 @@` in `pkg/rest/types_methods.go` (11365), has two lines of context before the change and none after.
- `git apply` then takes the hunk for the end of the file, and refuses it: "patch does not apply".
- The record says each diff "applies there with `git apply`" (8958).
- **Correction:** with the empty line 35 as context after, `@@ -32,4 +32,7 @@`, the diff applies. That was checked.

**The committed checker fails.**
- Commit `0df1105` says "check_record.py skip quoted words", but `docs/adr/tools/check_record.py` is not in it and is still modified in the working tree.
- The committed checker reports `wording 'this ADR': 1`, the user's own words in question 125's Original decision (7509).
- The README already exempts quotations (`docs/adr/README.md:1166-1169`).
- **Correction:** commit `check_record.py`.

### 4. A grow that fails can delete the snapshot the volume was made from

**What the record says.**
- When a volume made from a source fails to grow, CreateVolume deletes it so that "a retry starts from nothing" (1966-1968, question 74).
- The diff does this with the driver's DeleteVolume (d16, record 10812 on, lines 193-199 of the diff).
- Since question 121, that delete also deletes the origin snapshot when its name has a volume's form, `^v[a-z]*_` (d19).

**What goes wrong.**
1. A VolumeSnapshotContent made by hand names `v_golden@v_base`. Under question 118, its ID is `v_base`.
2. A claim from it asks for more than the snapshot holds, and the grow fails.
3. The cleanup deletes the new volume and, with it, `v_base`.
4. Every retry answers NotFound, and a snapshot that no one asked to delete is gone.

Risk 28 (3615-3629) names this cost only for DeleteVolume.

**Correction.**
- Either let this cleanup leave the origin when the source is a snapshot, while a volume source's own intermediate snapshot still goes; or add the path to risk 28 and to the create item.
- Add the case to the unit test of question 127 (1968).
- The diff's Warn "Unable to delete volume %s that failed to grow" should say that the cleanup failed. With d19, the volume may be gone and only the snapshot left.

### 5. A snapshot whose name ends in a space gets an ID that cannot be acted on

**What the appliance does.** JovianDSS makes such a snapshot and lists it, but a read or delete by its name answers 500 errno 1 "not found in this collection" (jdss-rest-api-spec `empirical/hurl/notes/fields/datasets.md:586-588`, `fields/zvols.md:443-444`).

**What the plugin does with it.**
- `ReadSnapshotID("a ")` reads it, and the search finds it.
- The catalogue maps that refusal to ResourceDNE (`pkg/rest/error_catalogue.go:695`), and DeleteSnapshot answers ResourceDNE with OK (`pkg/controller/controllerplugin.go:759-762`).

**What goes wrong.**
- DeleteSnapshot answers OK and the snapshot stays.
- CreateVolume from it fails on every retry.
- `removeSourceSnapshot` takes it as already gone.

Review 12's finding 5 named it, and question 122 did not carry it; the record has no word on it.

**Correction.**
- Answer FailedPrecondition, naming the appliance's limit, when a found snapshot's name ends in a space; or declare the case under risk 14.
- Add a unit test.

### 6. Question 121's text: the wrong guard, a promise the cleanup does not keep, and a narrow risk

**The wrong guard.**
- The item and risk 28 say the delete is safe because it sends no `recursively_children` (2158, 3626-3627, the comment of d19 at 11332).
- They say the Proxmox plugin's `recursively_children` "takes the other volumes made from it too" (2178-2181).
- The recordings show otherwise. On a snapshot delete, `recursively_children` "changed nothing seen", and `recursively_dependents` is the only flag that deletes the clones (`fields/zvols.md:730-737`).
- The code sends neither, so it is safe. Only the stated reason is wrong.

**The promise.**
- The item and risk 28 say that the cleanup of the source's DeleteVolume removes a snapshot left behind once it has no clone (2163-2165, 3628-3629).
- That cleanup tests `isIntermediate`, which takes only names the plugin reads (`pkg/driver/restwrappers.go:40-46`, through `CSINameOf` after d04).
- `IsIntermediateSnapshotName`, which question 121 uses, also takes `v_out:daily`, `vb_x`, `vp_x` and `vm_daily`.
- Take a volume made from `v_src@v_out:daily`, Testing step 12's own case. If the snapshot's delete fails, the snapshot stays, and every DeleteVolume of `v_src` answers FailedPrecondition until someone deletes it by hand.

**Risk 28.**
- It names only `v_…` and `vh_…`, and only the DeleteVolume of a volume made from the snapshot.
- The rule also takes `vm_daily` or `vacation_2026`.
- The clone retry (d17) deletes such a snapshot too. Its comment "only an earlier try of this request can have left it" no longer holds.
- So does the source's cleanup of questions 82 and 91.

**Correction.**
- Write `recursively_dependents` in the three places, and correct the Proxmox sentence.
- Say which names the source's cleanup removes, and how an operator removes another: by DeleteSnapshot with its listed ID.
- Widen risk 28 to every name in a volume's form and every path that deletes one.

### 7. A disk of a supported type other than the capability's never mounts

**What the record says.**
- Question 125 says that a volume made from a source "keeps the file system of its source, whatever its capability names" (7517).
- Stage 5's step 3.4 refuses only a type outside ext3, ext4 and xfs (2514-2515), and d27's `checkDiskFileSystem` checks only that.

**What the library does.** mount-utils mounts with the capability's type, and with ext4 when the capability names none (`mount_linux.go:545-548`). When the disk holds another type, it logs a warning and mounts anyway (`:585-588`, `:600-602`).

**What goes wrong.** An xfs volume made from a snapshot, staged through a StorageClass that names no type, is mounted `-t ext4`. It fails on every retry, with `fsck` and a logout each time. The option `nouuid` is chosen by the capability's type as well (2518), so it is missed in the same case.

**Correction.**
- Either mount with the disk's type; or answer FailedPrecondition, naming both types, when they differ (ext3 under ext4 can stay allowed).
- Add the case to Testing step 4.

### 8. A process that dies between the bind and the read-only remount leaves a writable publish

**What the record says.** Question 123 and the publish item clean up a failed bind (2696-2704), but only within the call.

**What goes wrong.**
1. The node process dies in that window. It may panic (`crash_plugin_grpc_server_has_no_panic_recovery` is left for later), be killed for memory, or be restarted by a roll of the DaemonSet.
2. A writable bind stays at the target path.
3. Every later read-only publish compares it with the request and answers AlreadyExists (2683-2689).

That is review 12's finding 6, narrowed to a crash. No risk declares it.

**Correction.** Declare it among the risks, with how an operator recovers.

### 9. The process group: two limits that the record does not state

**A command that SIGKILL cannot stop.**
- The commands item and Testing step 27 say that only the read of the device's first 4 KiB may outlive its call (2765-2766, 4126-4127).
- A command in uninterruptible sleep outlives it too, with the volume's lock held, for example:
  - `umount` writing to a device whose session is recovering;
  - `mount` replaying a journal;
  - `mkfs` flushing.
- `WaitDelay` bounds only the wait for the pipes, not the process.
- **Correction:** say so beside the read, in the item, in question 113's risk and in step 27.

**Zombies.**
- The plugin is process 1 of its container: the image's entrypoint is in exec form (`deploy/container/centos.Dockerfile:18`), and the pod shares no process namespace.
- When a group is killed, its grandchildren are handed to the plugin, which never reaps them. Examples are `fsck`'s checker and the wrapper's subshells.
- Check C saw a killed child stay a zombie. Nothing is left running, so question 129's promise holds, but the zombies pile up on every timeout.
- Whether a SIGKILLed `iscsiadm` leaves its lock behind was not checked.
- **Correction:** set `shareProcessNamespace: true` on the node pod, or run the plugin under a small init, and say so in the commands item.

### 10. The departures: the Decision lists seven of eight, and risk 27 breaks a MUST that no list counts

**The Decision's list.**
- The Decision says "Eight answers depart from a MUST", and then lists seven (903-926).
- The missing one is the node's Internal for a volume that does not exist (question 130). What "compliant" means lists it (15684-15689), and so do the Consequences (3103-3105).
- **Correction:** add one bold sentence after the one on question 104.

**Risk 27.** On a pool too large for one reply, risk 27 accepts that a lookup that reads the whole pool answers Internal, naming `maxreplysize` (3595-3614). That case is:
- the DeleteSnapshot of an `sx_` ID that is already gone, which MUST answer OK;
- a CreateVolume from it, which should answer NotFound.

What "compliant" means does not count it among the departures (15637-15691).
- **Correction:** add it as a departure that holds only on such a pool, or say there why it is not one.

## Bookkeeping

### 11. Question 130 is carried only in part

- **The diffs.**
  - No diff gives the controller's answers of question 130: the Unimplemented messages of ControllerExpandVolume, ControllerModifyVolume and ControllerGetVolume, and the InvalidArgument for a source of neither type. `pkg/controller/controllerplugin.go:382`, `:1042`, `:1047` and `:1052` stay as they are.
  - d31 gives NodeExpandVolume a message but not NodeGetVolumeStats.
  - The notes before d15, d16 and d31 do not say so, as the rule of 8958 asks.
- **Testing.** Step 4 runs the source of neither type (3785-3787). The closing paragraph lists it among the cases that no step brings about (4246-4248). Keep one.
- **The rules.** Three items name a rule that only question 130 brings, and that none of their findings breaks in Table 10:
  - `impl_plugin_ctrl_capabilities_checked_per_build` and `impl_plugin_node_expand_unimplemented_and_capabilities_listed` name `rule_csi_error_status_message_describes_the_failure`;
  - `impl_plugin_ctrl_create_volume_answers_source_and_size` names `rule_csi_missing_or_unsupported_field_answers_invalid_argument`.

  The note under Table 9 names questions 23 and 94 as such cases, not 130. Add 130 there, or file the two faults as findings.

### 12. The Decision's list of decided questions keeps four answers that later ones changed

Question 119 asks that the list of the Decision follow a later decision, as it does for 43, 47, 90, 97, 99 and 115. Four entries have no such note:
- **40** (1122-1123): an ID with a known prefix and bad content answers InvalidArgument. Question 118 keeps that for volume IDs only.
- **86** (1200): any other answers InvalidArgument. The same change applies.
- **93** (1207): the snapshot list never points a call to the wrong volume. Question 133 and risk 14 name a promote made by someone else.
- **61** (1169): the target is found by the hash. Question 132 matches the whole name, with the node's prefix.

### 13. Metadata, Advice and the cost stop before questions 118 to 134

- **Metadata** (95-100) has not caught up with questions 118 to 134:
  - it says "written down 2026-11-24 to 2026-12-11";
  - its Implementation line ends at questions 116 and 117;
  - it counts "the diffs of 40 items", where there are 41;
  - its build figures, "27 build alone, and the other 13", are the twelfth review's. Commit `0df1105` changed the diffs of six items and added two. Today 29 build alone, 11 build in the groups their notes name, and d19 does not apply (finding 3).
- **Advice** ends with the thirteenth review (8446-8453). It has no dated entry for the answers to questions 118 to 134, the sources they read, or "No question is open". The README asks for one.
- **The cost of the work as decided** (739-749) adds up to question 115. Questions 121 to 132 add code: the unmount attempts and the holders, the process groups, the type check and the node's own `mkfs`, `--iqnprefix` with `TargetName`, and `pkg/common`'s IDs. Question 128 adds a stage of unit tests.

### 14. T28 is missing from the lists of later work

Question 125 and risk 29 leave other file system types to kub-testing T28 (3638, 7519). Three lists of later work omit it:
- Work left for later (7815-7846) lists T14 to T27;
- the Terms row "later record" lists T14, T15, T23 and T27;
- Future work, which names raw block volumes (T22), says nothing of other types.

### 15. kub-testing's design-items.md is behind the record

Every item has a row there, but three rows are stale:
- `impl_plugin_node_stage_mounts_reader_only_volume_read_only` says "never formatted"; question 131 formats an empty disk.
- `impl_plugin_leftover_code_removed` says 15 diffs; there are 16.
- `impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot` predates question 121.

Only the stage 7 and stage 8 rows name their stage.

### 16. Order of the commits in stage 5

- The publish item's diff calls `withCall` of the commands item (12578), which comes later in the stage (2657, 2729).
- The record asks that each commit build on its own (1268-1269).
- **Correction:** say that the commands item goes first, or that the publish item waits for it.

## Nits

1. **Names and IDs:**
   - The stage 3 item on the intermediate snapshot (1737-1770) does not name `IsIntermediateSnapshotName`, which its diff adds and stage 4 calls "of" that item (2156-2157).
   - The "Assigned to" row of `bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes` (15374) says the name "has at most 113 characters". That holds for the plugin's own names; every snapshot ID is bounded at 128 bytes (question 118).
2. **The upgrade notes** (3040-3044) and the Consequences (3174-3177) say the release no longer serves snapshots named `sp_`, `sb_` or `ss_`. Since question 118 they are listed and usable under their names. Only their old IDs stop working.
3. **The search's encoding (unconfirmed).** d06 sends a space in `search` as `+` (`url.QueryEscape`). The recordings never sent a space, a `+` or a `:` there. Add a name with a space and a `:` to step 34, or send `%20`.
4. **The appendix entry of the repeated CreateVolume** (`bug_plugin_ctrl_repeated_create_from_snapshot_not_named_by_plugin_answers_already_exists`, about 14013) still gives "reads an origin whole" as T27's work. Question 121 moved that read here.
5. **The comment of `sourceFits`** in d16 (lines 64-65 of the diff) says a grow "would write to a volume the CO asked to be read-only". Since question 131 the first stage of a reader-only volume writes, since it runs `mkfs`. The item's reason, that the stage grows no read-only mount (1976-1982), is the one to give.
6. **The format after question 131:**
   - Line 2467 still says "the library keeps the decision to format".
   - Step 3.4 (2516-2517) reads as if every format used the node's own `mkfs`.
   - A writer capability whose mount flags are exactly `ro` gets `UnformattedReadOnly` from the library on a new disk, and answers Internal on every retry. Line 1245 says a new empty volume "stages whatever its mode", so say what this case answers.
7. **The refusal of a disk's type** (step 3.4) does not say whether the stage logs out. d27 logs out and keeps the node record: say "as a failed mount does".
8. **The wrapper's `nsenter` strategy** looks for `iscsid` with `pgrep -o` (2892, d39). That finds it only when the pod shares the host's process namespace, which the shipped pod does not (7486). Say that the strategy needs `hostPID: true`.
9. **Review 13 asked for a test of one target at two portals.** Step 33 tests only another prefix.
10. **Table 8 and the Decision:**
    - Table 8 lists `pkg/node/holders.go` (3713), which no item names.
    - The `pkg/common/common.go` row (3694) and the Decision's list for `pkg/common` (933-934) give the target's hash, not `TargetName`, the moved prefix check or the IDs of question 122.
    - The Decision's list for `pkg/rest` (930-933) omits the whole read of an origin.
11. **Undefined terms.** "Origin" is used at 1235 and 1553 before it is defined at 1858, and is not in Terms. `VolumeSnapshotContent` (first at 3007) is not in Terms either.
12. **Two dated Advice entries** call the documents "stage 7" (8271-8272, 8393). Add "(stage 8 since question 128)".

## What holds

**The diffs.**
- 56 of the 57 diffs apply alone to `03fc012`; d19 is finding 3.
- Of the 41 item diffs, 29 build alone. The other 11 fail only on names that another diff supplies, and the note above each says which:
  - `SearchSnapshots` (d07);
  - `FindSnapshot` (d08, d13);
  - `CSINameOf`, `NotPlain`, `PlainName`, `HashName` and `ErrNotOurs` of the names diff (d09, d10, d13, d20);
  - the field `blockSize` that d16 leaves to its item;
  - `UnsupportedCapability` and `SupportedFsType` of the capabilities diff (d26, d27);
  - `iscsiadm` of stage 1 (d27, d29);
  - `withCall` and the mount helpers (d30).

**The tests and vet.**
- Every unit test that fails with a diff alone is one its note names:
  - d04 breaks 20 tests in the files its note lists;
  - d05 breaks `TestSnapshotIDFromACSIRequest`;
  - d15 breaks `TestCreateVolumeWhenTheVolumeCannotBeRead`;
  - d16 and d23 break the fixtures check of the catalogue, for `SetVolumeSize`, `SetNASVolumeQuota` and `GetTargetLuns`.
- No diff that builds alone adds a `go vet` report to the three of `03fc012`.
- d28 removes the one at `pkg/node/iscsi_stage.go:117`, and d41 the two in `targetapi.go`. With both, `go vet` of the five packages is clean, and `make test` reaches `pkg/node`, as question 128 says.

**Dead code.** The 16 diffs applied together in reverse order remove 174 lines in eight files, as 1445-1446 says. The tree builds, vets clean and passes its tests.

**Names and IDs.**
- About 400,000 random CSI names of 1 to 128 bytes round-trip or take the hash form, never pass 128 or 113 characters, and never give two names one name on the appliance.
- For 200,000 appliance names of 1 to 250 bytes, `SnapshotID` gives an ID of at most 128 bytes that `ReadSnapshotID` reads back and that `SnapshotByID` matches to that snapshot alone (but for finding 5).
- d19's anchored pattern reads `v_out:daily` whole, so review 13's finding 1 is closed.
- Earlier-release names are read as the record says.

**The controller.**
- Every answer of the iSCSI build's controller calls matches CSI v1.9.0's tables or a declared departure: InvalidArgument, NotFound, AlreadyExists, OutOfRange, FailedPrecondition, Aborted, Unavailable, OK for what is gone, and the REQUIRED fields.
- A repeated call after a partial failure answers as the first did: a clone not grown, a lost reply, a leftover intermediate snapshot, a failed read-back, a repeated publish.
- No interleaving under d25's locks lets one call delete what another makes.

**The node.**
- The target name of question 132 is the controller's, and its prefix check fits the appliance's pattern and limit (`targets/POST.tsp:45-49`).
- An unstage killed between its steps retries to OK.
- The wrapper's `exec` keeps `iscsiadm` as the leader of its group.
- A failed or short read formats nothing, and a killed `blkid` is not read as an empty disk.
- One check of the access type serves every call.

**The record's consistency.**
- 134 questions, none open, and a Decision entry for each; no date in a Decided by.
- 43 items in eight stages (3, 1, 8, 14, 9, 6, 1 and 1).
- 41 item diffs and 16 of Dead code.
- 32 risks, each covered once by the preamble, and 34 Testing steps.
- 61 findings (47 bug, 9 crash, 3 data loss, 2 security) and 8 gaps; Table 9's 36, 20, 2 and 3 agree with Options considered and Table 6.
- 22 rules, each with a row in Table 10.
- Each finding has one Assigned to, and each item names exactly its findings.
- The eight left for later agree in every place.
- What "compliant" means lists eight MUST and two SHOULD, as the Consequences do.
- Table 8 lists every file that a diff touches, under the right stage.
- The table of contents and the list of tables match the headings and captions.
- Every link's text names its target.
- "Stage 7" means the unit tests and "stage 8" the documents throughout the body, but for nit 12.

## Findings of reviews 12 and 13

| Review, finding | Now |
|---|---|
| 12.1, a repeated CreateVolume from a snapshot not named by the plugin | Left to T27 on purpose (question 117, risk 26, step 25) |
| 12.2, the paged list | Closed (question 120) |
| 12.3, a volume made from a snapshot takes the snapshot | Made the rule (question 121, risk 28); its text: findings 4 and 6 |
| 12.4, an origin read up to `:` | Closed (d19) |
| 12.5, names the appliance takes | Closed (question 122), but for a name that ends in a space (finding 5) |
| 12.6, a failed read-only remount | Closed within the call (question 123); a crash in that window is finding 8 |
| 12.7, stacked mounts at unstage | Closed (question 124, step 32) |
| 12.8, file systems not grown | Closed (question 125); a disk of another supported type is finding 7 |
| 12.10, the NFS delete of a snapshot | Closed (question 126) |
| 12.12, answers without a test | Closed (question 127) |
| 12.13, the Makefile skips `pkg/node` | Closed (question 128, d41; d28 fixes line 117) |
| 12.14, `fsck`'s child | Closed (question 129); zombies are finding 9 |
| 12.15, answers the rules did not cover | Decided (question 130); the diffs carry part of it (finding 11) |
| 13.1, DeleteVolume removes an unrelated snapshot | Closed (question 121, d19) |
| 13.2, a new reader-only volume cannot be staged | Closed (question 131); a mount flag of exactly `ro` is nit 6 |
| 13.3, an `sx_` lookup over `maxreplysize` | Declared (question 118, risk 27); the MUST it breaks is finding 10 |
| 13.4, an unstage logs out of another volume's target | Closed (question 132); the two-portal test is nit 9 |
| 13, the promote row | Closed (question 133, risk 14) |
| 13, the import of `<volume>@<snapshot>` | Closed: IDs are names |
