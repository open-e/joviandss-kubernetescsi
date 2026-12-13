# ADR 0003: readiness to be implemented, fourteenth review, addendum

Date: 2026-12-13. Record: the version committed at `0df1105` (15,881 lines, questions 1 to 134 decided, none open). Code: `03fc012`. This is a report only: nothing in the record or the code was changed.

Line numbers without a file name refer to the record.

## Why an addendum

Two sessions were given the same request at the same time. The other one finished first and wrote `review/2026-12-13-adr-0003-readiness-review-14.md`, called "review 14" below. This file does not repeat it. It holds:

- what this second pass found that review 14 does not have;
- which findings of review 14 this pass checked on its own, and how they came out;
- the candidates this pass looked into and dropped, so that a later review need not raise them again.

## Method

- **Checkers:** `check_record.py` and `check_names.py` pass with the working tree's `check_record.py`.
- **Built.** Go 1.26.12, offline, on a plain copy of `03fc012`.
  - Each of the 57 diffs (41 of the items, 16 of Dead code) was applied alone with `git apply`, then built, vetted and unit tested.
  - The 41 item diffs were merged in the order of What changes, one git branch for each diff.
  - The 16 diffs of Dead code were applied together, then built and tested.
- **Read by hand:**
  - the Decision; the snapshot items of stage 3; the delete items of stage 4; the stage, unstage, publish and commands items of stage 5;
  - risks 12 to 14 and 25 to 32; Testing steps 24 to 34; questions 53, 118, 121, 122, 124, 129 and 131;
  - the segments "An ID from a request" and "A snapshot from its ID"; the note above each of the 41 diffs; the diffs d10, d16, d19, d32 and d41;
  - the code at `03fc012`, k8s.io/mount-utils v0.30.0, CSI v1.9.0 and v1.14.0, and the recordings of jdss-rest-api-spec, which were only read.
- **Limits:**
  - Four checking agents were started and were stopped before any reported, when the usage limit came near. They were not started again, since review 14's four checks cover the same ground.
  - Not read in this pass: Context, Options, Consequences, risks 1 to 11 and 15 to 24, Testing steps 1 to 23, Relationship, Advice, the compliance matrix, Dead code, Name prefixes, Terms, and the questions not named above.
  - Nothing ran against an appliance or a cluster.
  - The merged tree did not build: `go.sum` lacks the entries that the node-lookup diff leaves out, and the conflicts were settled mechanically.
  - What a kubelet or csi-sanity does is given as known, and was not checked against their source.

## Verdict

**This pass agrees with review 14: go for stages 1, 2, 6, 7 and 8 as written, and for stages 3 to 5 once review 14's findings are settled.**

- Both major findings of review 14 hold against the code and the recordings (see the table below).
- This pass adds one minor finding (A1), for stage 3, which needs a decision of the user.
- A2 is about how much of the decided code the diffs still show. A3 and the nits are bookkeeping.
- Nothing found here blocks a stage.

## Minor

### A1. A repeated DeleteSnapshot of an ID that two snapshots share deletes the second one too

**What the record says.**
- A snapshot's ID is its name alone, so two snapshots of one name on two volumes share an ID (question 118).
- A call with such an ID "acts on the first that the search returns" (1640-1641; risk 14, 3408-3415; the Decision, 912-915).
- `FindSnapshot` returns the first entry that fits, and nothing counts the others (8884-8891).

**What goes wrong.**
1. The pool holds `v_a@daily` and `v_b@daily`. A VolumeSnapshotContent made by hand names the ID `daily`, with the deletion policy Delete.
2. Its VolumeSnapshot is deleted. DeleteSnapshot finds `v_a@daily` first and deletes it.
3. The CO does not get the reply: the call timed out, or the sidecar restarted. csi-snapshotter keeps its default timeout (question 92, kub-testing T23).
4. The CO sends the same DeleteSnapshot again. The search now returns `v_b@daily` first, and the call deletes it and answers OK.

Each repeat deletes one more snapshot of that name, until none is left. A repeated call should find its work done and answer OK (`rule_csi_repeated_call_answers_as_the_first`). Here it cannot tell "done" from "one more of that name".

**How far it reaches.**
- Only snapshots that the plugin did not make: CreateSnapshot refuses a name that another volume has.
- Examples are the disks of one Proxmox virtual machine, and any tool that snapshots several volumes under one name.
- Kubernetes sends such a delete only for a VolumeSnapshotContent made by hand.

**Why it is raised though the shared ID is declared.**
- Question 53 was answered with "plugin makes sure that only one name of snapshot is present". Since questions 115 and 118 the plugin gives IDs to snapshots that it did not make, and for them that does not hold.
- Question 118's reading records that the departure is wider. Neither it nor risk 14 says what a repeat does.
- The record ranks a call on the wrong one of two snapshots as priority 1 (1037-1038).

**Correction.** One of:
- DeleteSnapshot answers FailedPrecondition, names the volumes and deletes nothing, when the search returns more than one snapshot of the build's kind with that ID. This is the first choice of question 53, for DeleteSnapshot alone. It costs no request, since the one reply holds every match.
- Or add the repeat to risk 14 and to What "compliant" means, as part of the departure.

Either way it is a new question for the user, since it touches what questions 53 and 118 decided. Testing step 25 already makes two such snapshots (4097-4099), and can send the delete twice.

## Bookkeeping

### A2. Seventeen of the 41 diffs are behind their items, and the node's newest code is in no diff and no segment

**What the notes say.** The note above each of these diffs says that the diff differs from its item, and that the implementation follows the item (the segment, for d07):

d02, d05, d07, d08, d09, d10, d13, d15, d16, d23, d25, d26, d27, d28, d29, d30, d32.

Together the notes name 29 such places. The stage diff, d27, has seven.

**Decisions that no diff holds.**
- Questions 118 and 122, the IDs: only the segment has `ReadSnapshotID`, `SnapshotByID`, `SourceVolumeID` and `pkg/common/ids.go`.
- Question 124: the unmount in attempts, the lookup of the processes that hold a mount, and `--unmountattempts`.
- Question 129: `Setpgid`, the kill of the group, and the node's own runner for the mount library.
- Question 131: the node's own `mkfs` before a read-only mount.
- Question 132: `--iqnprefix`, `TargetName`, and the stage's check of the target's name.
- Questions 100 and 103, in stage 1's item, "which no diff holds" (12075).

No diff changes `app/joviandssplugin/main.go` for the two new flags.

**Why it matters for readiness.**
- Nothing is hidden: each case is in a note, and "the implementation follows the item" is a clear rule.
- But the note above the diffs still says "A diff shows the code its item describes" (8958). The builds and merges it quotes, and the figures in Metadata, are of code that the items have since moved away from.
- For questions 124, 129, 131 and 132 there is neither a diff nor a segment. The record gives a segment to code "where an exact rule or the order of the steps decides what a caller gets" (8588-8589). The unstage's attempts and the command runner are such code, and they are the least reviewed part of the record.

**Correction.** One of:
- Say at 8958 how many diffs are behind and that their notes list where. Accept that this code is first compiled when it is implemented.
- Or redraw d28, d29 and d32 with the two flags, or add a segment for the unstage of question 124 and one for the runner of question 129.

### A3. Small differences from review 14's build figures

- **Diffs that build alone.** As extracted, 28 build alone, not 29.
  - d22, the node-lookup diff, stops at missing `go.sum` entries for `k8s.io/apimachinery` and `k8s.io/client-go`. Its note says that it leaves `go.sum` out (11552).
  - Review 14's figure holds once `go.sum` is supplied.
- **The merge in the order of What changes.** Ten of the 41 diffs conflict: d05, d09, d13, d17, d25, d27, d30, d32, d33 and d39.
  - The notes say how to merge nine of them.
  - The note of d33, the node's lock, does not (12974). Its hunks are in `pkg/node/nodeplugin.go`, in the four calls that the diffs of the node's checks, the unstage and the commands change too. The item gives the place: "once it is checked, before any other action" (2778).

## Nits

1. **Risk 30 does not say what a publish does that comes before a new stage.**
   - After the logout of question 124, the staging path still holds the mount of a device that is gone.
   - NodePublishVolume binds it, since the check of the staging mount is left to kub-testing T26 (2690-2694, risk 25). The pod then starts on a file system that answers I/O errors.
   - CSI asks a CO to stage again only "for the first time since a `NodeUnstageVolume` call for the specified volume was called and returned success" (spec v1.14.0, `spec.md:2738`; v1.9.0 has the same sentence). So a CO may publish without a new stage.
   - A recent kubelet is believed to stage again after an unstage that failed, and the stage then unmounts the stale mount (question 103). That was not checked here.
   - Add one sentence to risk 30, and name T26 as its guard.
2. **Two more places say that a snapshot of an earlier release answers as one that does not exist** (the Decision, 910-912; its rationale, 1034-1036). Since question 118 that holds only for the ID that the earlier release gave. Under its name the snapshot is listed, and the iSCSI build deletes it. The Decision says so itself at 986-988. This is review 14's nit 2, at two more places.
3. **The rationale names only a pool that a Proxmox cluster uses** (1037-1038) for a call that acts on the wrong one of two snapshots. Question 118 widened that to any pool, as 912-915 has it.
4. **The search could be anchored, once a probe shows that it works.**
   - Risk 27 already names a search for a short name, such as `daily`, whose reply grows with every name that holds it (3610-3611).
   - The recordings show that `search` takes `^`: `^hurltest` matched all 500 names. They add: "`^name$` is not tested yet" (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp:126-130`).
   - A search for `^name$`, with each `.` escaped, would return only the snapshots of that name, and the short-name case of risk 27 would go.
   - The probe that review 14's finding 1 asks of the owner of jdss-rest-api-spec could record this too.
5. **Question 128's References call question 127 "the open question 127"** (7616). Question 127 is decided. The text is inside a decided question, which is not edited, so nothing is to do. It is noted so that a later review does not raise it.

## Findings of review 14 that this pass checked

| Finding of review 14 | Checked here against | Result |
|---|---|---|
| 1, a snapshot just made may be missing from the search | jdss-rest-api-spec `empirical/hurl/notes/jdss1-v4.md:330-337`, `:423-428`; `GET.tsp` of the route; the item (1628-1631) | Holds as written: the lag is recorded for the two sibling lists, not for the route itself. ListSnapshots by ID and CreateVolume from a snapshot go through the same search, so a call right after the create meets the same lag; csi-sanity is known to send both right after a create. |
| 2, a first address that does not answer stops every stage | the stage item (2508-2536); `pkg/node/iscsi_stage.go:81-121` | Holds: today a failed login goes on to the next address, and nothing in the item bounds the time of one address. open-iscsi's and the kubelet's defaults were not checked. |
| 3, d19 does not apply; the committed checker fails | `git apply` on a copy of `03fc012`; `git show --stat 0df1105` | Holds. Plain `git apply` refuses the last hunk, and `--unidiff-zero` takes it. The commit holds the record and the README only. |
| 4, a grow that fails can delete the source snapshot | d16 (lines 192-199 of the diff); `removeSourceSnapshot` and `IsIntermediateSnapshotName` in d19 and d10 | Holds: the cleanup calls the driver's DeleteVolume, which deletes an origin named `^v[a-z]*_`. |
| 5, a name that ends in a space | `.../volumes/+volumename+/snapshots/POST.tsp:43-45`; `SnapshotName` (8759) | Holds: the appliance makes such a snapshot and cannot read or delete it by name, and the pattern takes it. The catalogue's mapping was not checked again. |
| 6, the cleanup that the item promises | `isIntermediate` (`pkg/driver/restwrappers.go:40-46`); d10 | The promise part holds: the source's cleanup takes only names that the plugin reads, so `v_out:daily` or `vm_daily` is never removed by it. The part on `recursively_children` was not checked again. |
| 7, a disk of another supported type | mount-utils v0.30.0, `mount_linux.go:545-548`, `:585-588` | Holds: the library warns and mounts with the capability's type. Today's code does the same, so the fault is not new; the sentence of question 125 reads as a promise. |
| 10, the Decision lists seven of eight | the Decision (903-926) | The first part holds: the node's Internal for a volume that does not exist is missing. The part on risk 27 was not checked again. |
| 8, 9, 11 to 16, and the nits | | Not checked again in this pass. |

## Candidates looked into and dropped

- **A lookup by a short or common name returns a large reply.** Risk 27 already says so (3610-3611). Nit 4 above is what is left.
- **The unstage's `UnmountWithForce` runs outside the call's context.** It does in the library (`mount_linux.go:377-387`, `:845-872`, where the forced unmount has no time limit at all). The commands diff gives the call's mounter an `UnmountWithForce` of its own, under the call's context (12863-12873), and the item's "mount and unmount" covers it (2752-2754).
- **The `mkfs` of a reader-only stage meets a LUN attached read-only.** The driver attaches a LUN read-only only when the request's `readonly` is set (`pkg/driver/iscsi_driver.go:631-634`; `pkg/controller/controllerplugin.go:892`). The plugin does not offer PUBLISH_READONLY (`:74`), so a CO that follows CSI sends false, and the LUN is writable.
- **The node could read the prefix from the configuration in place of `--iqnprefix`.** The node reads no configuration file: the manifest leaves `--config` and its mount commented out (`deploy/joviandss/iscsi/joviandss-csi-node.yaml:103`, `:115-116`). A flag fits, as for `--diskreadtimeout`.
- **Stage 7's diff alone leaves a `go vet` report** at `pkg/node/iscsi_stage.go:117`. The reader-only diff of stage 5 rewrites that line, and stage 7 comes after it, as the item says.
- **The NFS node cannot read the host's processes.** Its manifest mounts the host's `/` at `/host` too, so question 124's lookup works in both builds.
