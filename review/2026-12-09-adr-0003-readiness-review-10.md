# ADR 0003: readiness to be implemented, tenth review

Date: 2026-12-09. Record: the version committed at `a6722fc`, plus the uncommitted corrections of 2026-12-04 (13,674 lines, SHA-256 `ffbffcecc86341c0…`, questions 1 to 111 decided, none open). Code: `03fc012`. This is a report only: nothing in the record was changed.

Line numbers without a file name refer to the record.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass.
- **The diffs:** all 55 (40 item diffs, 15 of Dead code) apply alone to `03fc012`.
- **Read here in full:**
  - What changes stages 1 and 5, Consequences, Risks, Affected systems and files, and Testing;
  - the corrections of 2026-12-04, checked against the code, k8s.io/mount-utils v0.30.0 and the kernel as known.
- **Three independent checks, each ending with a go or no-go:**
  - stages 2, 3, 6 and 7 read as the implementing agent reads them, with their diffs (earlier reviews walked only stages 1, 4 and 5);
  - every answer the record prescribes, against CSI v1.9.0 `spec.md`, and against what the sidecars, the kubelet and csi-sanity do with it. The sidecars are external-provisioner v2.1.2, external-attacher v3.1.0 and csi-snapshotter v6.2.3; csi-sanity is csi-test v5.6.0;
  - decisions 1 to 111 against the body, the reciprocity of the findings' Assigned to rows and the items, and the citations of questions 86 to 111, the Future work sections, risk 23 and the node items.
- **Checked by hand here:**
  - every finding of the three checks, against its source;
  - the publish diff's reading of read-only (finding 2).
- **Scope:** findings of reviews 1 to 9 are not repeated, unless their correction is wrong or incomplete.
- **Limits:**
  - Nothing was built: there is no Go toolchain here.
  - `../kub-spec` is not on this machine. CSI v1.9.0 was fetched from its tag.
  - `../jdss-rest-api-spec` is in the middle of a sync (Outside the record).

## Verdict

**Go: the record and its diffs can be the basis of the implementation.** All three checks say so, and none found a blocker.

- **One finding is major:** finding 1, the static-volume examples that stage 3 breaks. It concerns the examples and the guides, not the code.
- **The corrections of 2026-12-04 hold:**
  - mountinfo's super options;
  - the owner check through sysfs, with the context's `iqn` and the last field of `H:C:T:L`;
  - the read of 4 KiB in a goroutine of its own.

  One of them is applied to the stage only, and not to the publish (finding 2).
- **The rest are minor.** Findings 2 to 5 should be fixed before the commits of stage 5. The others can be fixed with the documents.

What holds:
- **The diffs:** all 55 apply alone to `03fc012`. The note of the stage diff names the owner check.
- **The corrections of 2026-12-04, against the kernel and the code:**
  - **A file system that turned read-only by itself.** mountinfo's per-mount options read `rw` and its super options `ro`. `/proc/mounts` reads `ro`, since it ORs the two. mount-utils' `MountInfo` carries `SuperOptions`.
  - **The node container sees the host's sysfs.** It mounts the host's `/` at `/host` (`deploy/joviandss/iscsi/joviandss-csi-node.yaml:111-112`, `:136-138`).
  - **The context's keys.** `target` holds the hash and `iqn` the whole IQN (`pkg/driver/iscsi_driver.go:660-662`).
  - **No stale mount can collide with a reused device.** A held bdev keeps the sd index, so `/sys/dev/block/<M:m>` of a stale mount is gone while no other disk can take that number.
- **Reciprocity:** 42 items and 57 findings, with no mismatch in either direction. Every finding has one Assigned to row. The five findings left for later are held in kub-testing (T14, T15, T19, T20, T21).
- **Decisions 86 to 111** are carried as decided. Question 108, as narrowed by 110 and 111, survives nowhere in its older form.
- **The departures:** seven from a MUST and two from a SHOULD agree at 889-890, 2601 and 13448. Each is argued at its question. Every `spec.md#` anchor exists, and every quote of the spec is found word for word in v1.9.0.
- **The names of stage 3:**
  - a model of the build and the read made 200,000 random names round-trip without a failure;
  - the prefixes are disjoint;
  - the limits 128, 113, 12 and 255 hold.
- **Citations:**
  - questions 86 to 111, the node items, the Future work sections and risk 23 hold against `03fc012`;
  - JovianDSS-Proxmox at `29c3e9c`, util-linux v2.37.4, open-iscsi 2.1.10 and mount-utils v0.30.0 hold too;
  - the exception is nit 3.

## Major

### 1. The static-volume examples and the README's walkthrough keep `vp_`

Stage 3 stops reading `vp_` (questions 51 and 52). No item changes the places that tell a user to use that form:
- `deploy/example/pv-test.yaml:17`, `deploy/dev/pv-test.yaml:17` and `deploy/example/nfs/pv-test.yaml:17` all say `volumeHandle: vp_pv-test`;
- `README.md:50-81`, "NGINX app with PV", tells the user to rename a zvol to `vp_pv-test`, apply that example, and take a snapshot of it;
- `docs/architecture/03-naming-and-identifiers.md:30-31` says the same. So does the section "Using a volume that already exists" of `docs/volume-and-snapshot-naming.md`.

The record names none of these. Table 8 (3086) does not list `README.md`.

After stage 3, such a volume answers as for a made-up ID:
- ControllerPublishVolume and ValidateVolumeCapabilities answer NotFound;
- CreateSnapshot answers InvalidArgument;
- DeleteVolume answers OK and leaves the zvol.

The NFS build is hit too, since the controller is shared. The stage 6 item's "each example of the iSCSI build is provisioned as shipped" (2537) does not hold for `pv-test.yaml`.

**Fix:**
- in stage 6, set the three `volumeHandle` values to `v_pv-test`;
- in stage 7, rewrite README's "NGINX app with PV" and the guide's section on an existing volume: rename the zvol to `v_<name>`, where the name is ASCII letters, digits, `-` and `_`, and the whole name has at most 128 characters;
- add `README.md` to the item and to Table 8.

## Minor

### 2. The publish does not take the stage's rule for a damaged staging mount

Review 9's finding 5 was corrected for the stage alone (2199, 2225-2227). The publish item (2344-2368) answers FailedPrecondition only for a staging path that is not a mount. Its comparison of an existing target reads read-only from `List`, which is `/proc/mounts`. Diff 30 does this through `mountOf` and `mountIsReadOnly`.

This has two effects:
- **A first writable publish** binds a staging file system that turned read-only by itself, and answers OK. CSI asks that the CO "can use the published volume".
- **A repeated writable publish** of that bind reads `ro` in `/proc/mounts`, and answers AlreadyExists. CSI gives that code to a capability that does not fit, and the caller "MUST fix the arguments". The kubelet takes it as final.

**Fix:**
- before the bind and before the comparison, look at the staging mount as stage 1 does;
- answer Internal for a corrupted mount, or for one whose super options read `ro` under a writable request;
- add both cases to the unit tests at 3480-3481.

### 3. The read of 4 KiB in a call without a deadline

Stage 5 (2190-2193) waits for the read until the call's deadline, "or 60 seconds for a call that carries none; then it answers the context's error". A call without a deadline has no context error after 60 s.
- An implementer who keeps the call's context and adds a timer of 60 s gets a nil `ctx.Err()`.
- `status.FromContextError(nil).Err()` is nil, so the stage answers OK.
- csi-sanity's node tests are such calls.

The diff's `waitForDevice` (10271-10276) avoids this only because it makes a context of its own.

**Fix:**
- say that one context, derived once at the start of the stage with 60 s when the call has none, bounds both the wait for the device and the read;
- add a unit test of a read that hangs under a call without a deadline.

**Also:**
- say that the goroutine closes the device when its read returns;
- question 60's Decision says "Nothing of a call outlives it" (5043), and the commands item says "no command of it is left running" (2413-2415). The read left behind does outlive its call. Name it there, and in Testing step 27, as the one thing that does, and say that the retry does not wait for it.

### 4. Two departures from a MUST are not declared

- **A node call whose capability has no access mode** answers FailedPrecondition.
  - The node item lists what answers InvalidArgument (2139-2142), and the access mode is not among them. The accessmodes diff then answers mode UNKNOWN as unsupported (8865).
  - `access_mode` is a REQUIRED field (`spec.md:984-985`), and a missing required field is InvalidArgument (`spec.md:496`). The record's argument of "two codes" (2147-2150) is about an unsupported field, not a missing one.
  - The kubelet always sends a mode, so no caller is harmed.
  - **Fix:** add "or its access mode" at 2142, before the check of support, and add the case to Testing step 5.
- **ListSnapshots leaves out a snapshot whose name the plugin does not read** (question 40, 4468; risk 14).
  - CSI says that the plugin "SHALL return the information about all snapshots on the storage system within the given parameters regardless of how they were created" (`spec.md:2067`). ListVolumes has the looser "all the volumes that it knows about" (`spec.md:1515`).
  - **Fix:** declare it as an eighth departure from a MUST, with question 40's reason: no ID that the other calls refuse. Update the counts at 889-890, 2601 and 13448.

### 5. A REST timeout answered Internal is final to the provisioner and the snapshotter

Testing step 11 (3225-3226) and question 18 answer an appliance that cannot be reached, or a timeout, with Internal. Two callers take that code as final:
- **external-provisioner v2.1.2** counts it as ProvisioningFinished (`pkg/controller/controller.go:1657-1691`). A claim deleted before the next try then gets no CreateVolume and no DeleteVolume.
- **csi-snapshotter v6.2.3** drops the annotation `VolumeSnapshotBeingCreated` on Internal (`snapshot_controller.go:326-331`, `:657-679`).

So a create that the appliance finishes after the REST request timed out can leave a volume or a snapshot on the appliance. This is not a regression, since today's Unknown counts the same. The record says which codes the attacher treats as final (question 54), but not the provisioner's or the snapshotter's.

**Fix:** add a risk, and name kub-testing T18 as the later fix. That fix could answer Unavailable or DeadlineExceeded for a timeout, as question 54 does for the Kubernetes API.

### 6. Risk 23's fault has no finding, so the count of what is left leaves it out

The format after a read error is a data-loss fault of the current code, which review 8 found. The record handles it as risk 23 alone:
- the Appendix has no `dataloss_` finding for it;
- the Decision says that the repair "takes every finding of the Appendix but five" (928);
- Consequences says "Five findings would remain" (2652).

The Rationale (996-999) still counts it, and the missing check of the SCSI ID and size, among the faults that stay. The README's model is a finding whose Assigned to row names the later work.

**Fix:** add a finding, assigned to question 110 and kub-testing T25. Name it among what stays in the Decision and Consequences. Or say in both places why a risk stands for it.

### 7. Two notes of a diff name too few tests

- **The idletimeout note (11156)** says that `TestGuideExamplesAreReadAsWritten` reads `30s` in `deploy/cfg/cfg.yaml`. It also reads the first example of `docs/configuration.md` and of `docs/configuration-nfs.md`, with one expectation for all three (`pkg/common/common_test.go:57-100`). Stage 6 changes the example file, and stage 7 the guides, so the test fails between them. **Fix:** change the guides' examples in the commit of stage 6, or expect a value per source.
- **The names note (7404)** does not name `pkg/controller/lists_test.go`. Its cases send `vp_a` (`:110-170`), which the names commit refuses. Only the note of the IDs item names the file. **Fix:** add the file to the note of the names diff.

### 8. The IDs item and diff 09 order ValidateVolumeCapabilities differently until stage 4

Step 1 of the item (1530-1535) says that, until stage 4, ValidateVolumeCapabilities "keeps answering InvalidArgument to a request without capabilities". Diff 09 keeps today's order:
1. read the ID;
2. `GetVolume`;
3. check the capabilities.

So a request with a made-up ID and no capabilities answers NotFound, and the readable form makes a REST request first. **Fix:** move the check before `GetVolume` in the diff, or say in the item that the order holds from stage 4.

### 9. Stage 7 does not name its install guides, and its changelog leaves out risk 15

- **The install guides** appear twice (2551, 2580) but are not named. At `03fc012` the candidates are `docs/install.md`, `docs/install-nfs.md`, `docs/talos.md` and README's "Plugin installation".
  - `ISCSIADM_HOST_PATH` belongs to the iSCSI guides.
  - The notes on `vp_` and `sp_` (risk 15) hold for both builds, since the controller is shared.

  **Fix:** list the files, and say which notes go into which.
- **The changelog** list (2562-2567) has no risk 15, whose guard names the changelog. **Fix:** add it.

### 10. Questions replaced later do not link their successors (question 37's rule)

Question 37 keeps an old decision "with … reference to a new name as development". These entries do not have that reference:
- **Questions 39, 47 and 55** give question 39's refusal of a clone as standing. None of them names question 90, which replaces that refusal with the hash form.
- **Question 31** does not name question 89, which "changes the answer of question 31".
- **Question 98** names question 105 in plain text, and not in its References.

**Fix:** add the links.

### 11. Question 111's case cannot happen as written

Question 111 (6276) speaks of a disk "left from a session made before the volume grew". The Future work section (6417-6420) says that an exact size "would catch a disk that still shows its size from before a grow". Neither case can happen as written:
- a volume grows only inside CreateVolume, before any publish;
- question 111 itself says "The size does not change after the volume is made".

The real case is probably a session left to the same target IQN, which is the hash of the volume's name, from an earlier volume of that name. That reading is not checked.

**Fix:** state the case so that it can happen, or drop it.

### 12. The record predates the README's new References section

The README's uncommitted References section (lines 865, 950-958) asks for two things that the record lacks:
- **The rules an item meets.** None of the 42 items names a `rule_`. Through the Compliance matrix, 22 of them can be tied to at least one rule.
- **A link from the item to its diff.** Only 7 of the 42 items link to Code segments or Dead code, though every diff's bold line links back to its item.

**Fix:** add the rules and the links, or keep the README's rule for later records only. The sentence of README line 954 is garbled (Outside the record).

## Nits

- **997:** "From questions [question 110] and [question 111]" repeats "question".
- **95, Metadata:** Implementation stops at "a second to an eighth such review". It does not name the ninth, or the corrections of 2026-12-04.
- **1327:** "as today (`:111-118`)" reads as `pkg/node/host.go`, the last file named before it. The lines meant are `pkg/node/iscsi_stage.go:111-118`.
- **2237:** stage 5's step 3.3, "wait for the device, and check that it reads", leaves out the owner check. Add "that it is the volume's".
- **The owner check's answer:** a wait that ends while the link points at another volume's disk answers the context's error. Have the answer, or a Warn line, say so.
- **The util-linux citations** (6271, 13258) name no version. They hold at v2.37.4.
- **Risk 23:** a session that is down past `replacement_timeout` fails the `mkfs` too. Say that its case needs the session back before the format.
- **The node ID (145, 13637):** a name over 128 bytes departs from the size CSI calls RECOMMENDED (`spec.md:2750-2752`), which RFC 2119 reads as SHOULD. Count it among the departures from a SHOULD, or say why it does not count.

## Outside the record

- **`../jdss-rest-api-spec` is in the middle of a sync.** Its `empirical/`, `v3/`, `v4/` and `.git` exist only as `.unison.*.unison.tmp` folders, dated 19:41-19:43 today.
  - The record's citations of `empirical/jdss1/v4/…` (risk 19, questions 87, 93, 98 and 105) cannot be checked against a committed state.
  - Read in the temporary copies, the blocksize values, "rounded down to whole blocks", the list after a promote, the repeated attach, and the `search` and `per_page=0` of the snapshot list say what the record says.
  - Question 28's `pools/<pool>/volumes/snapshots` is not checked: that folder is empty there.
  - Nothing there was changed.
- **`docs/adr/README.md` (uncommitted), line 954:** "It isser should include code, diff, alorithm in mermaid format or reference one in Appendix under Code segments." The sentence after it has no verb either.
- **kub-testing:**
  - T24 and T25, and their lines in the change log, are not committed (` M ISSUES.md`).
  - T24 cites `Common.pm:2957-2997`, where the record has the right `:2957-2999`.
  - T24 also counts "a stale link can point to another volume's disk" as open, where stage 5's owner check closes it.
