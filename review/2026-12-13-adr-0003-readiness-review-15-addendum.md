# ADR 0003: readiness to be implemented, fifteenth review, addendum

Date: 2026-12-13. Record: the working tree, `f80937e` and the uncommitted text of questions 137 to 148 (17,394 lines, blob `4f04253`, questions 1 to 148 decided, none open). Code: `03fc012`; `pkg/`, `cmd/`, `deploy/` and `go.mod` have not changed since. This is a report only: nothing in the record, the code or kub-testing was changed.

Line numbers without a file name refer to the record at that blob.

## Why an addendum

A second session wrote `review/2026-12-13-adr-0003-readiness-review-15.md` on the same blob while this review ran. That file is not changed here. Its six findings are not repeated. Each was checked again, and the result is under [Its findings checked again](#its-findings-checked-again).

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass. Every one of the 352 anchors resolves, and every "question N" link points to question N.
- **Diffs:** the 41 item diffs and the 16 diffs of Dead code were applied alone to a clean export of `03fc012` with `git apply --check`. None fails. The 16 of Dead code also apply together: 8 files, 9 lines added and 174 removed, as stage 2 says. No diff block changed since `f80937e`, so nothing was built again.
- **Five independent readings,** each against the sources of its part:
  - A: names, IDs and snapshots (stage 3, the snapshot items of stage 4, questions 115 to 146 on snapshots);
  - B: the node (stages 1, 5 and 6, questions 110 to 148 on the node), against mount-utils v0.30.0 and open-iscsi 2.1.10;
  - C: the controller's other calls, the Decision, the Consequences and What "compliant" means, against CSI v1.9.0;
  - D: counts, links, Advice, Terms, kub-testing and the wording rules on the new text;
  - E: the order of the commits and of the Testing steps, and the diffs of stages 1, 2, 6, 7 and Dead code.
- **Checked by hand here:** the findings marked as verified below, against the record, the code at `03fc012`, csi-test v5.6.0 and the uncommitted diff.
- **Sources:** CSI v1.9.0 `spec.md` from the Go module cache; csi-test v5.6.0 `pkg/sanity/*.go`; k8s.io/mount-utils v0.30.0; jdss-rest-api-spec and kub-testing, read only. kub-testing has uncommitted changes of another session, and its working tree was read.
- **Limits:** nothing ran against an appliance or a cluster. The diffs were not built.

## Verdict

**Go for stages 1, 2, 6 and 7 as written. Stages 3, 5 and 8 can start once text corrections are made and a few answers are given. Stage 4 needs the decisions on question 148 first.**

- **One finding is major:** finding 1. Testing names seven steps at a stage that cannot pass them, among them step 35 of the verification's correction 1.
- **Eight findings need the user,** findings 2 to 9. Each changes an answer of the plugin, the code, a guide's means, or how two decided questions relate.
- **Findings 10 to 24 change only the text,** as question 134 reads such a request. They change no answer of the plugin and no decided question. Finding 10 takes back an edit of a decided question.
- **Nits** are listed at the end.

## Major

### 1. Seven Testing steps are named at a stage that cannot pass them (verified in part)

**What the record says.** Step 35 (4524-4546) runs "From stage 3 on" csi-sanity's test of CreateVolume from a snapshot, 20 times, "and each run passes". It runs the test of ListSnapshots by snapshot ID 20 times too. A failed run is filed under kub-testing T29 as list lag (4540-4541). The stage 3 items name the step at 1675 and 1707.

**What is true.**
- The create test fails on a nil `ContentSource` (csi-test v5.6.0, `pkg/sanity/controller.go:503-505`). Only the stage 4 item `impl_plugin_ctrl_create_volume_answers_source_and_size` sets it (2020-2028). This is the verification's correction 1. The text has not changed, and the other review 15 has it as finding 6.
- **New:** the list test fails at stage 3 too. It expects one entry (`controller.go:1011`, `HaveLen(1)`). Today ListSnapshots by ID adds an entry only inside `if rErr != nil`, and a snapshot that is found falls through to `return nil, nil` (`pkg/controller/controllerplugin.go:833-846`, `:870`; verified here). The stage 3 diff keeps that branch, and its note says so (11096). The stage 4 item at 1875-1890 is the one that answers one entry.
- **New:** the same pattern holds for six more steps.

| Step | Named by stage | What needs a later stage | Stage that brings it |
|---|---|---|---|
| 2 | 3 (1602, 1675) | an empty list for another volume's source; an error, not a crash, for a failed read | 4 (1875-1893) |
| 4 | 3 (1602) | the content source in the reply and in ListVolumes; the default of 1 GiB | 4 (2020-2030) |
| 8 | 1 (1471) | the target path gone after NodeUnpublishVolume; the read-only remount of question 123 | 5 (2848) |
| 22 | 3 (1620, 1675, 1707) | two concurrent creates of one name end with one snapshot | 4, the lock (2483-2491) |
| 23 | 1 (1442-1443) | the wrapper finds `iscsiadm` with the variable unset; the manifests set it | 6 (3067-3088) |
| 24 | 5 (2881) | the staging mount on the host survives a restart of the container | 6 (3054-3065) |
| 34 | 3 (1677) | a DeleteSnapshot of a clone's intermediate snapshot answers FailedPrecondition | 4 (2304) |

**What goes wrong.**
1. Stage 3 is merged, and the lab runs step 35.
2. Every run of both tests fails, even when the snapshot is found at once.
3. The step tells the lab to file the runs under T29 as list lag. Two gaps of stage 4 are then recorded as a fault of the appliance. Question 145 reads such a run as "no fault of stage 3", which makes that more likely.

**Correction.**
- Step 35: in stage 3, test the search and its tries directly. The unit tests of the step (4541-4546) already list those cases. Run the two csi-sanity tests 20 times from stage 4 on.
- The other steps: one sentence in the Testing intro, such as "An item that names a step shows the cases that its own stage brings. The step runs in full from the latest stage among the items that name it." Line 1834 already reads that way for step 26 ("from stage 4 on").

**Needs the user?** No.

## Need the user

### 2. Question 148's reading of the MUST makes a case that Kubernetes sends an undeclared departure

**What the record says.**
- The ninth departure (17188-17202; Decision 941-945): CreateVolume with [ext4, xfs] makes an ext4 volume. The record counts that as breaking "SP MUST provision a volume that will satisfy ALL of the capabilities specified in this list" (spec.md:813-815). It adds that Kubernetes "sends no such request" (17201-17202).
- ValidateVolumeCapabilities and GetCapacity confirm several supported types together (2002-2009, question 148 at 9125-9128). Their reason is that the stage mounts a disk with the type that it holds (question 141).
- Testing step 4 (4054-4057) has an xfs source made into a new volume "whose storage class names ext4 or no type: it is mounted as xfs".

**What is true.** The two readings do not fit together.
- Under the ninth departure's reading, the source case breaks the same MUST. CreateVolume with one capability of `fs_type: ext4` answers OK and makes a volume that holds xfs. Kubernetes sends this request, and step 4 is built on it. Neither the Consequences nor What "compliant" means declare it.
- Under question 141's reading, the stage satisfies any supported type, so [ext4, xfs] is no departure, and the count is eight.
- The other review 15's finding 3 is the ValidateVolumeCapabilities and GetCapacity half of this.

**What goes wrong.**
1. A claim with fstype xfs is formatted xfs, and a snapshot of it is made.
2. A new claim with fstype ext4 is made from the snapshot.
3. CreateVolume answers OK. The PersistentVolume says ext4, the stage mounts xfs, and the pod sees xfs.
4. Nothing declares it. The [ext4, xfs] request, which no CO sends, is declared.

**Choices.**
- A disk's type does not satisfy a capability of another type: widen the ninth departure to the source case and to the two confirmations, still as one departure, so the count stays nine;
- the stage satisfies every supported type: the ninth is no departure, the count is eight, and the source case needs no line.

Either way, What "compliant" means states the reading once.

### 3. The shipped CLI's `controller createvolume` stops working at stage 4 (verified)

**What the record says.** From stage 4, a capability with neither a mount nor a block access type answers InvalidArgument (1934-1937; Testing step 5). Dead code keeps `GetVolumeCapability` because "the CLI calls it, and `make container` ships the CLI" (16483-16490). The record says the `cmd/controller` tools keep working (2361-2362).

**What is true.**
- `GetVolumeCapability` (`pkg/controller/controllerplugin.go:1094-1106`) builds capabilities with an access mode and no access type.
- `cmd/controller/createVolume.go:76` sends them on every create.
- `Makefile:71` builds the CLI into the image (`container: plugin cli`).
- So after stage 4 every `jdss-csi-cli controller createvolume` answers InvalidArgument. Nothing in the record names the break.

**Choices.**
- give `GetVolumeCapability` a mount access type, `&csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}}`: two lines in the commit of the capability item;
- accept the break, and name it in the changelog list of the guides item (3211-3218).

### 4. The guides tell an operator to rename a snapshot, and the REST API has no way to do it (unconfirmed for the web interface)

**What the record says.** Stage 8 (3195-3196): "An operator must rename a snapshot or volume whose physical name exceeds 128 bytes on the appliance before using it through CSI." Testing step 34 (4517): "Have the operator rename it on JovianDSS to `hand-short`". Question 142 says the operator renames the object outside the plugin. The user's own words there name a volume only.

**What is true.**
- `PUT pools/<pool>/volumes/<volume>` documents a key `name` (`jdss-rest-api-spec/v4/d/pools/+poolname+/volumes/+volumename+/PUT-doc`), and no recording has sent it.
- Under `volumes/<volume>/snapshots/<snapshot>` there is no PUT at all, in `v4/d` or in `v4/typespec`: only GET, DELETE, `clones` and `rollback`. The NAS path is the same.
- Whether the web interface or the appliance's console can rename a snapshot was not checked.

**What goes wrong.** The writer of the guide cannot say how to rename a snapshot, and step 34 cannot set up its fixture.

**Choices.**
- the user names the tool that renames a snapshot on JovianDSS, and the guide and step 34 name it;
- if there is none, the guide says that such a snapshot cannot be used through CSI, and step 34 makes a second snapshot with a short name instead.

Question 142 stays as decided either way.

### 5. Question 142 overrides part of question 145, whose number is higher

**What the record says.**
- Question 142 (8779): "This decision supersedes ... the references to that fallback in questions 135 and 145."
- Question 145 (8972-8974): "For an ID `sx_` and a hash, the empty search of question 118 still follows."
- The body follows question 142: no empty search is left outside the decisions and the history (1675: "No call supplies an empty search to resolve an ID").

**What is true.** The user's rule is that a later question, with a higher number, wins over an earlier one. Question 145 was numbered after question 142 but decided before it. By the rule, question 145's sentence stands, and the body contradicts it. The user's own words in question 142 show what they meant. The rule still does not cover a lower number that overrides a higher one.

**Choices.**
- a new question 149 states that question 142's lookup by the exact name holds, and that no call reads the whole pool for an ID: the rule then holds as written, and nothing else changes;
- the user states that a decision may override a higher-numbered one when it says so, and the record's conventions say it.

### 6. A mount whose disk is gone blocks every unstage of that path

**What the record says.**
- The stage takes a mount with a major number and no `/sys/dev/block` entry for the volume's own stale mount, and unmounts it (question 103; 1385-1400, 2582).
- The unstage answers an error and unmounts nothing when "the node cannot establish ownership" (2776-2778; question 147, 9048-9051).
- Risk 30 (3843-3850) and Testing step 32 (4480-4485) declare the stuck path after the unstage's own logout of question 124, and have the operator clear it.

**What is true.** An iSCSI logout removes the disk, and the mount stays. The unstage's check reads the device's session in sysfs. A mount without a device has no session, so the check always fails. Any logout that the plugin did not make leaves the same path: an operator's, or a restart of the host's `iscsid` that logs out. Before question 147, question 124's unstage unmounted such a path and answered OK.

**What goes wrong.**
1. Volume A is staged on node N, and a pod uses it.
2. An operator logs A's session out on N. The disk goes, and the mount stays.
3. The pod is deleted, and NodeUnpublishVolume removes the bind.
4. NodeUnstageVolume finds a mount without a device, and answers an error on every retry.
5. A stays attached to N. A pod of the same ReadWriteOnce claim on another node waits for an operator.

**Choices.**
- take a mount at the requested path without a block device for the volume's own stale mount, as the stage does under question 103: unmount it and go on. This narrows question 147's "cannot determine";
- keep question 147, and widen risk 30 to any logout that the plugin did not make. In step 32, tie "If the mount is still identifiable" to a logout that failed. Text only.

### 7. After a stage fails past the login, the node records of the other addresses stay

**What the record says.**
- Step 3.1 makes the node record of every address (2622-2629).
- Step 4 deletes the records made only when no login succeeds (2675-2677).
- A failed read, type check or mount logs out "as a failed mount does" (2578, 2637-2638). Today that logs out of the one portal and deletes its one record (`pkg/node/iscsi_stage.go:113-114`).
- Question 136's reading: "The records of the other addresses stay until the unstage deletes them" (8348-8350).

**What is true.** An unstage follows a stage that succeeded. After a stage that failed, nothing deletes the other addresses' records.

**What goes wrong.**
1. A target has the addresses P1 and P2. The stage makes both records.
2. P1 logs in. The disk holds btrfs, so the stage answers FailedPrecondition.
3. The stage logs out of P1 and deletes P1's record. P2's record stays.
4. The pod moves elsewhere, and no unstage comes to this node. That the kubelet sends none after a final stage error is unconfirmed.
5. Where `iscsid.conf` sets `node.startup = automatic`, the host logs in to P2 at its next boot. The default differs by distribution, and this is unconfirmed too.

**Choices.**
- a failure after the login deletes every record that the stage made, as step 4 does: one more step, which question 136 did not decide;
- declare that the records stay until a later stage and unstage of the volume on that node: text only.

### 8. The record no longer says what an earlier release's snapshot handle does in the usual case

**What the record says.** The uncommitted text removed the old sentences on snapshot IDs of an earlier release from the Decision (920-922), the rationale (1056-1059), risk 15 (3648-3677) and What "compliant" means. What is left says only that "a saved handle can select a different snapshot whose physical name equals that handle". Risk 15 lost "A DeleteVolume or a DeleteSnapshot of one would answer OK ... the volume or the snapshot would stay on the appliance". Testing step 6 (4145-4148) still says that an earlier release's ID "is answered as a made-up one, with no request", with the example `sp_x_dnBfYQ==`.

**What is true.**
- An earlier release's handle is `<snapshot>_<base64 of the volume's name>` (`pkg/driver/snapid.go:57-59`). For a claim the volume's name is `vp_pvc-<uuid>`, 43 bytes, whose base64 ends in `==`. `ReadSnapshotID` refuses `=`, so such a handle is refused as made up, with no request. DeleteSnapshot then answers OK and leaves the snapshot, and CreateVolume answers NotFound. That is the usual case on Kubernetes, and no body text says it any more.
- A handle whose base64 has no `=`, `+` or `/`, such as `sp_daily_dnBfYWJj` of question 146, is searched for as a name. Step 25 (4393-4397) tests that. So step 6's general sentence and step 25 ask for unit tests that cannot both pass.

**Correction.**
- In risk 15, the rationale and the upgrade notes: an earlier release's handle that is no snapshot's name is answered as a snapshot that does not exist. DeleteSnapshot answers OK and the snapshot stays; CreateVolume answers NotFound.
- In the changelog line (3212-3213): "the volumes, and the snapshot handles, of an earlier release".
- In step 6: "a snapshot ID of an earlier release that holds `=`, `+` or `/`"; one without them is searched for as a name (question 146, step 25).

**Needs the user?** Only to confirm the reading. Question 146 already decides the answer.

### 9. A successful last unmount of a stack, and the code of the ownership error

The other review 15's finding 5 holds (see below). With it goes a gap in the same step. Unstage step 1 says "return an error naming the path" (2777), and question 147 says "returns an error" (9049). No text names the gRPC code. Step 4 answers Internal for "a step that fails" (2813-2814), which suggests Internal. **Needs the user?** No if it is Internal; yes if another code is wanted.

## Text only

### 10. Decided question 124 was edited (verified)

The uncommitted diff added a paragraph to the Decision of question 124 (7820): "For iSCSI, question 147 limits the attempts and the logout after refusal ...". Decided questions are not changed, not even with notes. Question 147 already says it (9050-9051). Of the decided questions, only 124 differs from `f80937e`.

**Correction.**
- Take the paragraph out of question 124.
- Give the summary bullet of question 124 (1262) its text of `f80937e`, followed by "Question 147 later limits the attempts and the logout to a mount verified as the requested volume."
- In the note above the unstage diff (13927), write "when every attempt on a verified mount has failed".

### 11. The missing-volume departure still gives all four node calls Internal (the verification's correction 4)

The sentence stands in four places: the Decision (935-940), the Consequences (3303-3305), What "compliant" means (17182-17187) and the rule `rule_csi_call_on_missing_object_answers_not_found` (17309). The node items answer otherwise:
- NodeStageVolume: Internal;
- NodePublishVolume: FailedPrecondition, since the staging path is no mount (2838, question 32);
- NodeUnstageVolume: OK when nothing of the volume is at the path (2818-2819). CSI requires it: "the Plugin MUST reply `0 OK`" (spec.md:2345);
- NodeUnpublishVolume: OK for a path that does not exist (2846-2847).

Correct the four places, and not question 130. The count stays nine. The other review 15 does not have this one.

### 12. The Consequences are behind the Decision

- They say that csi-sanity's "test of a snapshot name taken on another volume" passes (3267-3270). Question 145, risk 34 and step 36 accept that it can fail. This is the second half of the verification's correction 1. Add an exception: a call sent before the pool's list shows a new snapshot (risk 34, question 145), with csi-sanity's tests of DeleteSnapshot, of ListSnapshots by ID and of a name taken on another volume.
- The headline says nine departures (3261-3263), and the list below it names eight. Question 148's bullet is missing.
- The ListSnapshots bullet (3309-3313) names risks 2, 14 and 15, and not risk 28 (question 139: a snapshot named in a volume's form goes with the last volume made from it).

### 13. The order of the commits in stages 3 and 5 does not build (verified for stage 3)

Lines 1306-1308 ask each commit to build on its own.
- **Stage 3.** The second item, `impl_plugin_driver_snapshot_id_is_its_name` (1565-1605), uses `SnapshotListed`, `ReadSnapshotID` and `IDOK` from the segment "A snapshot from its ID". The sixth item, `impl_plugin_ctrl_ids_read_in_one_order` (1712-1777), puts them in `pkg/common/ids.go`. No text says which commit adds the file. Say that the snapshot-ID commit adds it, or move the ids item to second place.
- **Stage 5.** The stage item (2529) needs `TargetName`, `TargetNameHash`, the prefix check and `--iqnprefix` from the unstage item (2744-2757), and the runner of the call from the commands item (2899-2912). Both come later in the list. The intro gives one rule only, publish after commands (1496). Add: commands first, and the names of the target before the stage item.

### 14. Two places still describe the unmount from before question 147

- The note of the commands diff (14247) does not say that the iSCSI unstage must not use `callMounter.UnmountWithForce`, which runs `umount` and `umount -f` with nothing between them (14356-14366).
- The publish item says that `UmountVolume`, with its minute, "is also the unmount of NodeUnstageVolume" (2845-2847). Since questions 124 and 147, the iSCSI unstage runs its own attempts in `holders.go`, with the ownership check between the two commands.

### 15. "One login attempt" in two summaries (the portal half of correction 5)

The stage item is right: an address that does not answer gives up after one `login_timeout` (2624-2628). The Decision's bullet of question 136 (1274) and the note of the stage diff (13568) still say "one login attempt". open-iscsi 2.1.10 counts elapsed time, `initial_login_retry_max × login_timeout`, not tries (`usr/initiator.c`, `iscsi_retry_initial_login`). An address that refuses the connection is tried again about every 3 s within those 15 s. Write "gives up after one `login_timeout`, 15 s by default". Question 136's own words stay.

### 16. "Within the time of the call" says more than the code gives (the REST half of correction 5)

The search item (1653-1654), the CreateSnapshot item (1705-1706) and the comment of `SleepWithin` (10339) say that the tries end with the call's time. `SleepWithin` watches the context only while it sleeps. Each search is sent with `http.NewRequest`, without the context (`pkg/rest/rproxy.go`), and only `idletimeout` bounds it. Risk 20 (3711-3722) says so in general, and no item points to it. Write "the sleeps end with the time of the call; a search already sent ends within `idletimeout` (risk 20)".

### 17. The note of the snapshot search diff, and the descriptor it builds

The note at 11096 says that the diff "holds the code of the segment". The diff (11098-11226) holds an earlier `findSnapshot` and has none of `SnapshotByID`, `SleepWithin`, `SearchOfName`, `ReadSourceVolumeID` or `DeletableSnapshot`. No diff calls `DeletableSnapshot`, and no note says that question 126's FailedPrecondition is missing. No text says which descriptor DeleteSnapshot, CreateVolume and ListSnapshots by ID build from the entry they find. Write "an earlier form of the segment", name the two missing checks (questions 126 and 144), and say in the item that the three calls build `NewSnapshotDescOfNames(entry.Parent.Name, entry.Name)`.

### 18. The NFS guard states the wrong mechanism

The search item (1665-1666) and the comment of `DeletableSnapshot` (10352-10353) say that "the NFS driver deletes the clones of a snapshot by their names". The driver sends the DELETE first (`pkg/driver/nfs_driver.go:589`) and reads clones only on a busy answer (`:600-613`). JovianDSS answers 204 and deletes the clone with the snapshot, and the clone's share too unless `keep_shares` is sent (jdss-rest-api-spec `empirical/hurl/notes/jdss1-v4.md:519-526`; kub-testing D15). Give the real mechanism there, and in Future work: the NFS build (9336-9340) name D15 and a hand-made snapshot in the `s_` form. The other review 15's finding 2 asks for the same scope statement. Whether the guard should change is that finding's question, not this one.

### 19. Question 139's loss of a source snapshot is not where a user reads

The loss is in the Decision (1277), the create item (2061-2067), the delete item (2271-2273), risk 28 (3812-3815) and Testing (4588). The stage 8 guide tells users to import a snapshot by its exact name (3196-3198, 3240-3243), and does not warn that one named in a volume's form, such as `vm_daily`, is deleted with the last volume made from it. Risk 28's guard names no document, so the guides item's own check (3237-3238) cannot catch it. Add the warning next to the import advice, and make risk 28's guard point to it.

### 20. Risks 35 and 36, and risk 27

- The risk intro (3446-3448) lists the risks that the decision brings and those it does not. Risks 35 and 36 are in neither. Both come with this document's deadlines, lock and group kill. Add them to the first list.
- Risk 27 (3803-3804) is in a form of its own: its title ends with a period, it has no link line, its paragraph is one long line, and it has no "Guard:" sentence. The guard exists: the error names the setting, `pkg/rest/rproxy.go:120-122`, tested by `TestReplySizeLimit` (`rproxy_test.go:536-560`).

### 21. Work left for later is counted differently in four places

- The Decision's second price (1036-1053) stops at questions 117 and T27. It does not name questions 137 and 138 (T32, T33), or the accepted risks of question 145 (T29).
- Table 12 (16660) says "T14 to T27". The record cites T28 to T33.
- The Relationship section (9187) says "four later records". The Terms row "later record" (17082) also counts T23 and T29. The row "later work" (17083) stops at T26.
- The README asks for a Future work subsection for each thing left to a later record. T23, T27 and T29 have none.

Make the counts agree, and add the subsections or say where those records are kept.

### 22. kub-testing is behind questions 142, 146 and 147

kub-testing T27 (`ISSUES.md:716`) still gives a long name the ID `sx_` and its hash. `issues/design-items.md:38` does not say that names over 128 bytes are left out. Row 63 has nothing of questions 124, 132 or 147. Nothing names question 146. The Advice still says "The comparison against the separate `kub-testing/issues` files is pending" (9920). kub-testing has uncommitted changes of another session. Check it before you change it.

### 23. Stage 8

- The paragraph on saved handles (3240-3245) comes after the item's "What must hold", speaks to "you", and names no document. Open it with "Say in the upgrade notes of the install guides:" and move it up. "Pre-provisioned" is "made by hand".
- Both configuration guides are asked to correct "the section on the sidecars' timeouts" (3163-3166). Only `docs/configuration.md` has one; `docs/configuration-nfs.md:33` links to it.
- Stage 2 says the Dead code diffs "were built only merged with the diffs of the items (review 6)" (1485-1488). Review 14 built the 16 together, alone. Cite review 14.

### 24. Bookkeeping of the newest answers

- The cost (735-759) stops at questions 135 and 136. Questions 140, 141, 144, 147 and 148 add code, and question 142 removes some.
- Table 8: the node row (3992) names neither question 141, 147 nor 148, and no row names the file of question 147's check. The controller row (3985) does not name the volume context's key of question 148.
- The Advice: three entries (9947-9949) begin "On 2026-12-13 the user ..." where all others begin "The user (2026-12-13): ...". The entries of questions 146 and 147 do not name every place that changed. The entry at 9914-9920 says "Question 131 supplies the first-format decision", and the entry at 9871-9879 says the `ro` flag is "not carried out yet". The second is right; see the other review 15's finding 4.

## Nits

1. **"Restore" came back** at 3243 ("for subsequent restores or deletes") and 4034 ("Restore from the short hand-made snapshot's exact name"). Write "to make volumes from it, or to delete it", and "Make a volume from the short hand-made snapshot, by its exact name". It is also in question 146 (9015, "restore uses it"), which is decided: it stays unless the user says otherwise.
2. **Coined terms of the new text not in Terms:** "physical name" (1057, 1284, 3244, 3654, 3919, 4386), "addressable" (1253, 3309, 4026), "eligible" (3310, 4033), "trailing-space exclusion" (3309), "verified mount" (1262, 2780, 2795, 2812, 3843). Write "its name on JovianDSS", or add them to Terms.
3. **Mood of the new text.** Testing steps 2, 25, 32 and 34 (4033-4034, 4386-4397, 4490-4499, 4517-4518) and the Decision's bullet of question 147 (1285) are in the imperative. The bullets of 137 and 138 (1275, 1276) say "The record leaves", where the rule asks for "This document".
4. **The Decision at 1005** says "An operator must rename ...". The Decision states what happens elsewhere.
5. **The ninth departure** (17198-17201) names only the stage's answer to a type that the build does not support. ControllerPublishVolume answers InvalidArgument first (1941-1944).
6. **What "compliant" means** (17199-17202): "and sends no such request" follows a sentence on the stage, and reads as if Kubernetes sent no stage with another type. Step 4 shows that it does. Write "sends no CreateVolume with several types".
7. **Testing step 28** (4438-4441) formats a new reader-only volume "with the capability's type, or ext4". Write "the context's type, else the capability's, else ext4", as the item does (2723-2725).
8. **The note of the stage diff** (13568) names the failed read as logging out without deleting the record. The failed type check does the same (13864-13867).
9. **The Decision's bullet of question 53** (1177-1178) says "no call handles two snapshots of one name" and has no "later" pointer to questions 118, 143 and 145.

## Its findings checked again

The other review 15, `review/2026-12-13-adr-0003-readiness-review-15.md`:

| Its finding | Checked again |
|---|---|
| 1. The chosen type can change for one volume ID | Holds. Also, a repeated CreateVolume compares no capabilities: `VolumeComply` checks the size and the source only (`controllerplugin.go:424-491`). The specification counts the capabilities among what makes a repeat compatible (spec.md:760, `:1246`). No csi-test test sends such a repeat, and What "compliant" means declares neither case. |
| 2. The NFS name guard still lets a clone and its share go | Holds. Finding 18 above adds that the record gives the wrong mechanism. |
| 3. ValidateVolumeCapabilities and GetCapacity confirm both types | Holds. Finding 2 above adds the source case, which Kubernetes sends. |
| 4. A writer with `ro` cannot stage an empty disk | Holds: `mount_linux.go:519-534`, `:550-554`. Question 131 chose to format a new volume "whatever its mode", so the user only has to confirm that this covers a writer whose flags hold `ro`. |
| 5. A last unmount attempt that succeeds has no outcome | Holds, against 2780-2800. See finding 9 above. |
| 6. Step 35 needs stage 4 | Holds. Finding 1 above widens it to the list test and to six more steps. |

## The verification of `f80937e`

| Its item | Now |
|---|---|
| Correction 1, step 35 and the Consequences | Not settled: findings 1 and 12. |
| Correction 2, an old handle deleting another snapshot | Settled by question 146, risk 15, stage 8 and step 25. The usual old handle is no longer described: finding 8. |
| Correction 3, a writer with `ro` | Not settled: the other review 15's finding 4. |
| Correction 4, the missing volume on the node | Not settled: finding 11. |
| Correction 5, timings | The 6 s of an `sx_` name is settled, and question 142 removes the long-name case. The REST half is finding 16, the portal half finding 15. |
| Earlier: the unstage removes the top mount before checking | Settled by question 147, unstage step 1 and step 32. Leftovers: findings 6 and 14. |
| Earlier: the NFS delete of `s_daily` | Partly: the other review 15's finding 2 and finding 18. |
| Earlier: an ext4 and xfs pair checked one at a time | Settled for CreateVolume by question 148. Not for the two confirmations: finding 2. |

## What holds

- All 57 diffs apply alone to `03fc012`. The 16 of Dead code apply together, with the counts of stage 2.
- Eighteen diffs are behind their items, as 10449 says: d02, d05, d07 to d10, d13, d15, d16, d23, d25 and d26 to d32. The notes that the Advice promises for questions 140, 141, 142, 147 and 148 exist.
- The diffs of stages 1, 2, 6 and 7 and of Dead code match their items, or differ where a note says so.
- The Decision's list has one bullet for each of questions 1 to 148. Later answers show in the earlier bullets: 141 in 78 and 106, 142 in 115 and 118, 145 in 135, 148 in 125 and 141.
- Nine departures at 913, 3262 and 17132, with nine bullets in the Decision and in What "compliant" means. Risks 1 to 36 and Testing steps 1 to 36 are complete.
- Question 148 is the same in the Decision, the question, the item, step 5 and node step 3.4. The key is made in stage 4 and read in stage 5. csi-sanity sends no type and gets ext4 without a key.
- Questions 135, 140, 143, 144, 145 and 146 are carried into the items, the segment, risks 14, 27 and 34, steps 22, 25, 35 and 36, and kub-testing T29 to T31.
- Escaping only `.` in `^name$` is enough for every character that `ReadSnapshotID` lets through: `_`, `:`, `-` and a space are literal, and no name holds a newline.
- Seven searches 1 s apart fit the provisioner's 10 s before stage 6 and its 150 s after. CreateSnapshot's seven reads fit the snapshotter's minute.
- Questions 129, 137 and 138 agree with risks 35 and 36 and step 27. The plugin is PID 1 (`centos.Dockerfile:18`), so a killed command's children stay zombies, as question 138 says.
- The csi-test, CSI and mount-utils lines that the new text cites are right.
