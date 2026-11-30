# ADR 0003: consistency, coherence, correctness and readiness

Date: 2026-11-29, on the uncommitted working copy of the record (11,854 lines, 85 decided questions, no open ones). This is a report only: nothing in the record, the spec or the code was changed. Line numbers refer to the record as it is now. Code lines refer to the working tree, whose code is identical to `03fc012`.

## Method

- `python3 -I docs/adr/tools/check_record.py` passes.
- The main body was read in full: Context, Priorities, Options, Decision, What changes, Consequences, Risks, Affected files, Testing, Relationship.
- Five checks ran in parallel, each on one part:
  - the four code segments and the diffs of stages 1–3 and Dead code;
  - the diffs of stages 4–6;
  - every finding, Table 3 and about 250 file:line citations, against the code;
  - every `rule_csi_…`, every claim about the spec, and the csi-sanity and sidecar citations, against CSI v1.9.0 (`git show v1.9.0:spec.md`; the spec repository is checked out at v1.14.0), csi-test v5.6.0, external-attacher v3.1.0 and external-provisioner v2.1.2;
  - the 85 tactical decisions, against their summaries, the items, the scope sentences and Testing.
- The main findings were checked again against the sources before going in here.
- Nothing was compiled: there is no Go toolchain on this machine.

## Verdict

The record is coherent and nearly ready.

- **What holds:**
  - Each item follows the live answer of its question, never a superseded one: 42 not 25, 54 not 20, 48 not 44, 55 not 39/47, 70 not 62, 80 not 79, 49/50 not 45, 51 not 24/27.
  - Scope agrees across Decision, Consequences, Risks, Table 7 and Relationship: the five findings left for later, the seven stages, and what is and is not preserved.
  - All 54 diffs apply to `03fc012` with `git apply --check`. Stage 1 and the 15 Dead code diffs do not conflict, and the Dead code count of 163 lines in 7 files holds.
  - Every crash and data-loss finding is real at the lines it cites. Table 3 matches the switches row by row, and the stated counts hold.
  - Every rule quotes v1.9.0 word for word, with the right MUST or SHOULD. Every csi-sanity and sidecar citation holds.
- **What blocks:**
  - Two faults would make an implementer build the wrong thing: findings 1 and 2.
  - One answer breaks a MUST of the spec that the record does not declare: finding 3.
  - Three findings need a ruling from you: 3, 5 and 6. The rest are corrections of text.

Stages 1, 2, 6 and 7 can start as written. Stage 3 can start once finding 1 is fixed, and stage 4 once finding 2 is settled. Stage 5 rests on the run with a real volume before any change (Testing step 14), as the record itself says.

## High

### 1. The segment "A name from a CSI name" lacks the check that the base32 encodes back

- **Where:** the segment's read of a `vh_`/`sh_` name (5555–5567). It checks the decode error, an empty name, `PlainName` and the sanitized form. It never checks that the name's base32 is the text it was read from.
- **Against:**
  - The item requires that check (1289–1292: "encodes back to the same base32").
  - So does the s04 diff, which has it (5968: `JBase32FromStr(name) != rest[i+1:] ||`).
  - The segment's preface tells the implementer to keep the segment's rules (5485–5486).
- **Effect:** `vh_a_b_MEXGF---` reads as the CSI name `a.b`, beside the real name `vh_a_b_MEXGE---`, because the decoder drops unused bits (`pkg/common/common.go:202-206`).
  - Today, `vh_a_b_MEXGE===` and an ID with a line break would be refused by the character check of `checkApplianceName` (`pkg/driver/lunid.go:177-187`). The ids diff takes that check out of the read of an ID (6784), so in the planned code they too reach `CSINameOf`.
  - No two IDs reach one object. The descriptor keeps the ID as its name on the appliance (`vds: id`, about 6762), and JovianDSS finds nothing under a malformed name.
  - The harm is the answer: such an ID is answered as a missing object, NotFound or OK for a delete, after a request to JovianDSS. Question 40 asks for InvalidArgument with no request.
- **Fix:** copy the diff's line into the segment. No decision is needed.
- **Done 2026-11-30**, at the user's word: the segment now has the check and the diff's comment. The checker passes.

### 2. A repeated ControllerPublishVolume rests on an answer of the appliance that was never recorded

- **Where:** `impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach` (1728–1734, "What must hold" at 1744) and question 72. They say that when the attach is answered busy, the driver reads the target's LUNs and goes on, so "a publish of a volume that is attached already answers the same context again".
- **Against:**
  - A repeated publish sends the same volume to the same target, again as LUN 0 (`pkg/driver/iscsi_driver.go:636-643`).
  - The recorded busy reply, "Volume … is already used", comes from a case that sends `"lun": 1` (jdss-rest-api-spec `empirical/hurl/v4/crude/iscsi-lun.hurl:80-86`).
  - A LUN number already in use gives 409 `ItemConflictErrorLunIsAlreadyUsedIn`. The module reads that as ResourceExists (`pkg/rest/error_catalogue.go:800`).
  - The driver passes ResourceExists on (`iscsi_driver.go:654-655`), and ControllerPublishVolume answers it AlreadyExists.
- **Effect:**
  - If the appliance checks the LUN number before the volume, every repeated publish answers AlreadyExists. That covers each attacher retry and csi-sanity's idempotency test.
  - The diff also does not compare the LUN's `mode`, so a repeat with another `readonly` flag answers OK.
- **Fix:**
  - Record that exact repeat in jdss-rest-api-spec: same volume, same target, LUN 0. Or handle ResourceExists the way the item handles busy: read the target's LUNs, and go on when the volume is there with the same mode.
  - Add an evidence gap, or extend Testing step 16, so that the answer is shown either way.
- **Note:** jdss-rest-api-spec belongs to its own sessions, and the test uses a real appliance.

## Medium

### 3. A read-only volume made from a larger source is not grown, which breaks a MUST

- **Where:**
  - CreateVolume grows a clone or a restore to the size asked for (1561–1566, question 66). NodeStageVolume grows its file system (1847–1852, question 81). But "A reader-only volume, whose mount is read-only, is not grown" (1851–1852).
  - The departures the record lists (886–895, 2141–2165, 11669–11692) do not include this one.
- **Against:** spec v1.9.0, section CreateVolume, the paragraph after the list of content sources (`git show v1.9.0:spec.md`, lines 772–773; lines 826–827 of the working tree, which is v1.14.0): "the Plugin can either refuse such a call with `OUT_OF_RANGE` error or MUST provide a volume that, when presented to a workload by `NodePublish` call, has both the requested (larger) size …", and "it's the responsibility of the Plugin to resize the filesystem … at (or before) the `NodePublish` call".
- **Reach:**
  - Kubernetes never sends SINGLE_NODE_READER_ONLY. Its access modes map to SINGLE_NODE_WRITER, MULTI_NODE_* or SINGLE_NODE_SINGLE_WRITER.
  - A pod that mounts a ReadWriteOnce claim with `readOnly: true` stages it writable, so it is grown.
  - The case comes only from csi-sanity or another CO.
- **Your decision:** should a read-only volume that is restored into a larger size show the larger size?
  - Refuse the create with OUT_OF_RANGE when a capability of the request is reader-only and the size asked for is larger than the source. The spec allows this, and the controller knows both at create.
  - Grow the file system before the read-only mount. This needs a check of the file system on the unmounted device first, which writes to it.
  - Leave it, and list it as a departure.

### 4. The departures from the spec are counted differently in three places

- **Where:**
  - The Decision (886–895) and Consequences (2141–2142) say "four answers depart … on purpose". What "compliant" means also says four (11669), then adds question 85 (11688–11692).
  - Question 85 calls its answer a departure from a SHOULD (5010). Its summary (1129) and Consequences do not.
- **Also missing from every list:**
  - ValidateVolumeCapabilities fills in SINGLE_NODE_WRITER for a capability that lacks its access mode (1527–1531). The spec makes `access_mode` and `mode` REQUIRED. The lists name only "a request [that] gives none" (887–889, 2155–2158, 11670–11672). Question 31 itself does declare it (3583).
  - Question 82's reading that removing the intermediate snapshots "alters the volume in no way" (1126). The spec's words are "the volume MUST NOT be altered in any way by the request".
  - The SHOULD of DeleteVolume, "treat volumes independent from their snapshots", which `rule_csi_delete_volume_with_snapshots…` itself says the plugin does not follow.
  - A publish with no node lookup set, outside a cluster, answers OK for a node that does not exist (1683–1684, 1702). Only the command-line tools reach it.
  - Finding 3 above.
- **Fix:** keep one list of departures, MUST and SHOULD apart, in What "compliant" means. The Decision and Consequences give its count and link to it.

### 5. Question 31, its Testing step and its item answer a block capability without an access mode differently

- **Where:** question 31 (3583) and Testing step 5 (2581–2582) take "the default volume capability" for a capability without an access mode. The item (1527–1531) puts in SINGLE_NODE_WRITER, and keeps the capability's access type.
- **Effect:**
  - For a block capability that has no access mode, question 31 checks a mount and confirms it. The item checks block and confirms nothing.
  - Question 31's "Decided by" says "the second reading" (3592). In its Choices (3577–3580), the second item is the one that was not taken.
  - The stage 3 diff (s09) keeps InvalidArgument for a missing capability (`controllerplugin.go:1002-1004`). Stage 3's order lists question 31 (1395–1396), but neither the item nor the diff note says that the default comes only in stage 4.
- **Your decision:** should ValidateVolumeCapabilities confirm a block capability that names no access mode?
  - Confirm it as the default mount, as question 31 reads. The answer then confirms something other than what was asked.
  - Refuse to confirm it, as the item does. Block is not supported.

### 6. A long clone name is refused on the author's reading of question 55

- **Where:**
  - Your answer to question 55 reads "clone --- allow clone have up to 128 char names" (4275).
  - The refusal of a clone whose source name and new name together pass 241 characters stands only in question 55's "Decided by" (4282), not in its Decision field (4268).
  - The item (1410–1427) and Testing step 20 (2742–2745) refuse a clone between two volumes of 128 characters each.
  - The Decision's bold sentences (935–948) give the limits of 113 and 12, but neither the 128 of question 48 nor this refusal.
- **Reach:** Kubernetes names a volume `pvc-<uuid>`, 42 characters with `v_`, so no Kubernetes clone hits this.
- **Your decision:** should a clone be refused when its name and its source's name together are too long for the name of its intermediate snapshot?
  - Keep the refusal, and write it into question 55's Decision and into the Decision.
  - Give the intermediate snapshot a short name of its own, such as a hash of the new volume's name, so that no clone is refused. ListVolumes' test for a clone (1495–1496) and DeleteVolume's cleanup then read that name.

### 7. Calls can outlast their sidecar's timeout, and the items do not say so

- **Where:**
  - The waits for a target and for a device "until the time of the call is up" (1735–1741, 1817–1821).
  - The timeouts of stage 6 (2026–2045).
- **Against:**
  - Each REST request is built without the call's context (`pkg/rest/rproxy.go:94`), and is bounded only by `idletimeout`, 120 s. The target wait checks the deadline between reads.
  - So a publish can run up to about 120 s past the attacher's 60 s, holding its volume's lock, and every retry meanwhile answers Aborted.
  - DeleteVolume's busy path sends the DELETE twice, with list reads between (`iscsi_driver.go:262`, `:277`, `:297`). The longest recorded delete took 111.9 s, so one call can pass the provisioner's 150 s.
- **What the record says:** question 11 says this (3108), but question 9's "a retry rarely overlaps" does not hold for a target that never becomes active.
- **Two more gaps:**
  - csi-snapshotter gets no `--timeout`. Its default is, as far as I know, one minute; this was not checked here.
  - The file-system grow runs `resize2fs` through the runner given to `mount.NewResizeFs`. Diff 15 passes `kexec.New()`, and no diff passes the call's runner, so the grow does not stop with its call. That goes against question 60 and against the item's claim (1978).
- **Fix:**
  - State the real bound in the publish item and the timeouts item: a call ends when its slowest REST request ends.
  - Decide on the snapshotter's timeout, and wire the call's runner into the grow.

### 8. FindSnapshot can address a snapshot under a volume it has left

- **Where:** the segment "A snapshot from its ID" and `impl_plugin_ctrl_snapshot_found_by_search_of_the_pool` (1345–1363) trust `parent.name` of the pool's snapshot list.
- **Against:**
  - After a clone is promoted, that list keeps each moved snapshot under its parent from before the promote, until that parent is deleted (jdss-rest-api-spec `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp:35-36`, `:158-159`).
  - The Proxmox plugin promotes on delete (`JovianDSS-Proxmox/jdssc/jdssc/jovian_common/driver.py:146-182`). Question 46 shares pools with it on purpose. This plugin never promotes.
- **Effect:** in that window, DeleteSnapshot addresses the old volume, is told it does not exist, and answers OK while the snapshot stays. That is a false success (priority 1).
- **Fix:** add it to risk 14. Or, when the snapshot is not found where the list puts it, answer an error instead of OK.

### 9. Smaller gaps in the items of stage 4

- **The REST setup error of the controller is still dropped.**
  - The item (1455–1457) says to return the REST client's setup error in `SetupControllerPlugin`.
  - The diff changes only the driver's setup. `jrest.SetupEndpoint(&cp.re, …)` (`controllerplugin.go:221`) still drops its error.
  - The iSCSI build fails anyway, on the driver's own setup. The NFS build keeps starting on a bad configuration.
  - `cp.re` is used nowhere, so the call can go.
- **A restore takes no lock on its snapshot's volume.**
  - The lock item (1771) locks only the new volume's name for a restore. So CreateVolume from snapshot S runs beside DeleteSnapshot(S), which locks S's volume, and beside DeleteVolume of that volume.
  - The appliance refuses then, so no data is lost. But it goes against "every call that changes a volume or a snapshot of it" (1766).
- **The grow can fail a stage after its mount succeeded.** On mount-utils v0.35.4, `NeedResize` answers true for every ext3, ext4 and xfs file system, and an error for any other type (`resizefs_linux.go:108-152`). `growFileSystem` would then fail a stage with Internal after the mount succeeded, and the retry finds the mount and answers OK without growing. v0.30.0 could not be checked here.
- **Busy for another reason answers FailedPrecondition, "as today"** (1732–1734). In ControllerPublishVolume's table, that code means "published to another node", so it points the CO at the wrong cause.
- **Two answers change with no decision behind them:**
  - GetCapacity answers 0 for a capability the build does not support (1532–1534).
  - The 16 MiB floor, with OutOfRange for a limit below it (1554–1557).

  Neither is in question 72's list, and Table 9 says GetCapacity has no finding. "As the specification asks it" is a reading: the spec prescribes no value. Confirm both, or add them to question 72.

## Low

- **Scope wording:** "named in today's forms" (891–893, 977–979, 11675–11677) also takes in `vs_`, which keeps working (2267–2268). Say `vp_`, `vb_`, `sp_` and `sb_`, as question 52 does.
- **Superseded answers without a note:**
  - The summary of question 62 (1103–1104) has no "Question 70 later …" note, unlike every other superseded summary.
  - Question 56's Decision field states a check as a fact (4301) that question 71 drops.
- **"What must hold" lines that name a Testing step that does not cover them:**
  - The 1 GiB default (question 63) and the failed grow (question 74) are not in step 4 (1598–1601).
  - An ID with a source volume that is not its own (question 35) is not in step 2 (1480–1485).
  - An unsupported mode at the node cites steps 8 and 9, and is in step 5 (1801–1803).
  - "each of the three calls sends one search" is observed only in step 22, not in steps 2 and 25 (1361–1363).
  - The controller lock names no step, though step 22 tests question 83 (1777–1778).
  - Step 6 cites question 27 (2591), whose answer 43, 44 and 49 replaced.
- **The rule for a repeated stage or publish asks for more than the spec** (11743–11749). The spec's AlreadyExists is for an "incompatible" capability. NodePublishVolume also says "If this happens, the Plugin SHOULD return `FAILED_PRECONDITION`". And for an unsupported capability at the node, the spec's node tables give FailedPrecondition where its Error Scheme gives InvalidArgument. Name the conflict where the record picks a code (1795–1799).
- **Names:**
  - The empty CSI name gives `vh__` or `sh__`, which does not read back. "Every CSI name of up to 128 bytes" (1297) should say non-empty, and `NewSnapshotDescFromName` has no guard.
  - Question 80 understates how the two plugins differ. Python's `\w` also takes digits outside ASCII, and `$` takes a trailing newline (`jdss_common.py:25`).
- **Leftovers that stage 3 creates:**
  - `checkApplianceName`, `applianceNameRegexp` and `maxApplianceName` are used only by a test after stage 3. s04 rewrites the last as 131 (6094), with a comment of a margin, against question 48's 128.
  - `allowedSymbolsPattern` and `allowedSymbolsRegexp` (`lunid.go:34-36`) lose their last users. Question 29's rule would remove all of them.
- **Tests:**
  - s04 breaks `pkg/driver/lunid_test.go`, `pkg/driver/lists_test.go` and `pkg/driver/delete_test.go`, and its note names none of them, against 5702.
  - Table 8 (2535) leaves out `pkg/driver/lists_test.go`.
- **The Appendix against the code:**
  - The Crashes introduction (9958–9959) puts `crash_plugin_ctrl_main_ignores_setup_error` at start, outside any call. Its nil driver panics inside a call (`controllerplugin.go:182-200`, then `:589` or `:910`).
  - `gap_jdss_rest_snapshot_creation_time_zone` (11220) says ListSnapshots by ID answers the time from the date. Line 842 is reached only on the path that crashes, so only CreateSnapshot answers it today.
  - `bug_plugin_driver_iscsi_publish_target_wait_does_not_wait` (9916–9917) says "fails with a timeout". The CO gets Internal "Unknown internal error" (`controllerplugin.go:947-949`).
  - `iscsi_stage.go:104` ignores the result of the record delete, so "deletes the node record" (11273) most likely does not happen with a live session.
- **A behaviour no finding records:** after DeleteSnapshot deletes the clones whose names start with `s`, it never sends the snapshot delete again. It answers FailedPrecondition and the snapshot stays (`iscsi_driver.go:542-576`). The plan fixes this (1646), so add it to the data-loss finding.
- **Smaller slips:**
  - Stage 7 edits `docs/architecture/04-request-flows.md`, which is not committed yet.
  - The Decision's list of `pkg/common` changes (901) leaves out `accessmodes.go`.
  - "`go 1.26.0` … the same version" (1706): it is the same language version, but not the same version string.
  - Table 4 is right row by row but leaves out:
    - the enum values that v1.13.0 removes;
    - v1.13.0's MUST on block capacity;
    - `group_snapshot_id`, GA in v1.11.0;
    - v1.14.0's enum values.

    None changes a rule, but "No later release … changes what such a call must do" (438) is slightly too strong.
  - Three citations are one to three lines short: `types_methods.go:195`, `controllerplugin.go:167-223`, `iscsi_driver.go:72-85`.
  - Table 6 weighs the options at a scope the Decision no longer has: about 1,250 lines, where the decided work is about 2,250 (725–736). The record says so, but the comparison was not redone.

## Not a defect, but stated too mildly

Questions 51 and 52 end support for today's forms, and risk 15 says what that costs. It reads as if some volumes were affected. Kubernetes names every volume `pvc-<uuid>` and every snapshot `snapshot-<uuid>`, which are plain names, so an earlier release stored every one of them as `vp_…` or `sp_…`. After the upgrade, then:

- no volume or snapshot that Kubernetes made before it is served;
- a delete of any of them answers OK and leaves it on the appliance.

The guard is the upgrade notes alone. One sentence in risk 15 saying "every volume and snapshot made by an earlier release in a Kubernetes cluster" would make the price plain.

## For the implementer

The record says this itself, and it bears on readiness:

- **The diffs must be merged by hand.** Each diff is made against `03fc012` alone, and none has been built or run through `gofmt`. After stages 1 and 2, four stage 3 diffs no longer apply as they are: s04, s05, s09 and s11. So the diffs of `controllerplugin.go`, `lunid.go`, `snapid.go` and `iscsi_stage.go` have to be merged, which is real work.
- **Build on the remote.** There is no Go here. Build on the remote machine once its files match the local ones.

## Follow-up, 2026-11-30

The user answered findings 1, 2, 3 and 5 and asked for an open question on finding 6. The record now holds:

- **Question 86** (finding 1): a `vh_` or `sh_` name is read only when its base32 is exactly the base32 of the name it decodes to. The segment has the check.
- **Question 87** (finding 2): a repeated ControllerPublishVolume of an attached volume answers OK with the same context, on busy and on ResourceExists alike. With the other `readonly` flag it answers AlreadyExists.
  - The item and Testing step 16 follow. The diff's note says it shows the busy case alone.
  - The user records the repeated attach in jdss-rest-api-spec.
- **Question 88** (finding 3): in the iSCSI build, CreateVolume answers OutOfRange to a volume larger than its source when a capability is SINGLE_NODE_READER_ONLY.
  - The item, the stage's grow step and Testing step 4 follow.
  - The diff now has `sizeFixedAtCreate` and the check in `sourceFits`, with the reason in their comments. It still applies to `03fc012`.
- **Question 89** (finding 5): ValidateVolumeCapabilities fills in only a missing access mode, so a block capability is not confirmed.
  - Question 31's summary, the item, Testing step 5 and Relationship follow.
  - Block support is kub-testing T22.
- **Question 90** (finding 6), open: whether a clone of two long names is refused, or its intermediate snapshot takes a shorter name. The user checks and tests it first.

Both checkers pass. Still open from this review: findings 4 and 7 to 9, and the low ones.

## Second follow-up, 2026-11-30

The user asked for the items that need no decision to be fixed, and for open questions on the rest.

**Fixed in the record:**

- **Finding 4.** One list of the departures in What "compliant" means: five from a MUST, two from a SHOULD. The Decision and Consequences count from it.
- **Finding 7.**
  - The publish item and the timeouts item state the limit of a call that waits on a REST request.
  - The grow takes the call's runner. It grows only ext3, ext4, xfs and btrfs, as mount-utils v0.30.0 does, which was read on kubgate-xfce; the stage diff carries the guard.
- **Finding 9.**
  - The restore locks the volume of its snapshot.
  - The REST setup error at `controllerplugin.go:221` was not a gap: stage 2 removes the controller's own REST client and its setup, so the stage 4 diff is right. The item's wording now says so.
- **Low items:**
  - the Testing references;
  - the "later" notes on questions 56 and 62;
  - the repeated-stage rule and the two codes the spec gives;
  - the empty name;
  - question 80's claim;
  - the leftovers of stage 3 and the tests the names diff breaks, with the Table 8 row;
  - the Appendix wording, the data-loss finding and question 31's wording;
  - the citations: `types_methods.go:195` was right, and the other two are corrected;
  - Table 4 and the sentence above it;
  - risk 15.

**Not changed:**

- "today's forms" is defined in Terms to leave the hash forms out, so that low item was not a defect. The Decision now names the four forms anyway.
- Table 6 stays: the record already says its scope is older.
- The 16 MiB floor is today's behaviour, which question 63 records.

**Open questions:**

- 91: question 82 against "MUST NOT be altered".
- 92: a timeout for csi-snapshotter.
- 93: the stale parent after a Proxmox promote (finding 8).
- 94: GetCapacity's 0.
- 95: longer timeouts for the attacher and the provisioner.
- 96: the uncommitted `docs/architecture/04-request-flows.md`.

Both checkers pass.

## Third follow-up, 2026-11-30

- **Question 90 (finding 6) decided: no clone is refused.** A clone's intermediate snapshot takes the clone's name while `<pool>/<source>@<name>` fits in 255 characters, and otherwise `vs_` and the SHA-256 of the clone's CSI name.
  - The item is renamed `impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long`, and kub-testing's `issues/design-items.md` marks the old name superseded.
  - Its new diff adds `pkg/driver/intermediate.go` and changes `CreateVolumeFromVolume`. It applies to `03fc012`.
  - ListVolumes, the clone retry, Testing step 20, the Consequences, risk 2, Table 8, the finding on snapshot name length and question 39's summary follow.
- **Question 87:** the user's run `manual/20261130-070923` shows that a repeated attach is answered busy. The item and Testing step 16 now say so.

## Fourth follow-up, 2026-11-30

- **Finding 8 was wrong.** The current Proxmox plugin, JovianDSS-Proxmox at `29c3e9c`, never promotes a clone. Its promote code has no caller, and `delete_volume` refuses a volume that has clones. So the snapshot list cannot point a call to the wrong volume.
- **Question 93, decided by the user:** DeleteVolume of a volume that has a clone or a snapshot answers FailedPrecondition, names what keeps it, and deletes neither, as the Proxmox plugin does. The plan already does this. Its item and Testing step 12 now say so.
- **Question 92:** left to a later record (kub-testing T23).
- **Question 94:** GetCapacity answers OK with 0 for an unsupported capability.
- **Still open:** questions 91, 95 and 96.

## Fifth follow-up, 2026-11-30

- **Question 91:** an intermediate snapshot without a clone is removed, and that does not alter its volume. "What compliant means" says why.
- **Question 96:** the user commits `docs/architecture/` before stage 7. Stage 7 also updates `03-naming-and-identifiers.md`.
- **Question 97:** DeleteVolume of a clone also deletes the intermediate snapshot it was made from, as the Proxmox plugin does.
  - New stage 4 item `impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot`, registered in kub-testing `issues/design-items.md`.
  - Its diff reads the volume's origin before the delete in `deleteLUN`, and removes the snapshot when `IsIntermediateSnapshotOf` says it is the clone's own. It applies to `03fc012`.
- **Still open:** question 95.

## Sixth follow-up, 2026-11-30

- **Question 95:** the attacher keeps 60 s and the provisioner 150 s, and the items state the limit.
- **Question 96:** stage 7 also adds a line to `docs/architecture/README.md` saying which notes still describe `11ffbfd`.
- **No question is open in the record.** Every finding of this review is either corrected or answered.

## Seventh follow-up, 2026-11-30: the second review

The user asked for a check of `review/2026-11-29-adr-0003-readiness-review-2.md`. That review was written on 2026-11-29 and merged and built the diffs.

**Already handled before it was read:** its findings 6 (question 87), 9 (question 86), half of 11, and the note on the grow's command runner.

**Corrected in the record, as following from decisions taken:**
- 3: the stage grows the file system on the path of an existing mount too.
- 5: read-only is expected from the mount flag `ro` as well.
- 8: a corrupted mount counts as a mount, and is unmounted.
- 10: a capability without an access type answers InvalidArgument outside ValidateVolumeCapabilities.
- 11: `pkg/rest/errors_test.go` is in Table 8.
- The merge notes, the old `iscsiadm(…)` helper, and `TestIsIntermediate`.
- The lab's pool is `Pool-2`, not `Pool-0`.

**Open questions:**
- 98: rounding a size up to whole megabytes (its blocker, finding 1).
- 99: growing a too-small volume on retry (finding 2).
- 100: the repeated NodeStageVolume in stage 1 (finding 4).
- 101: the Proxmox volumes on the lab's pool (finding 7).

This review missed findings 1 to 5, 7, 8 and 10 of the second review.

## Eighth follow-up, 2026-11-30

- **Question 98, the second review's blocker, decided:** CreateVolume rounds a size up to whole MiB, before the create and before the grow. When the rounded size passes the limit, it takes the largest whole MiB within it, and answers OutOfRange when that is below the required size.
- The item, the size diff (`volumeSize` and the grow) and the new Testing step 29, a claim of `1G`, follow. The diff still applies to `03fc012`.
- **Still open:** questions 99 to 101.
- **Question 99 decided:** a repeated CreateVolume grows a volume of the requested source that is still too small, and answers OK. VolumeComply compares the source before the size. The item, its diff note and Testing step 4 follow.
- **Still open:** questions 100 and 101.
- **Question 100 decided:** from stage 1 on, NodeStageVolume starts by checking whether its staging path holds its volume. It compares the mount's device number with that of the volume's by-path device. If they match, it answers OK and runs no command. If the path holds another device, it answers AlreadyExists.
- **Question 101 decided:** the lab works on `Pool-3`, a pool of its own. kub-testing T7 is noted.
- **No question is open.** Every finding of the second review is either corrected or answered.
