# ADR 0003: readiness to be implemented, sixth review

Date: 2026-11-30. Record:
`docs/adr/0003-iscsi-csi-operational-compliance.md`, uncommitted working copy.
Reviewed: the copy saved at 15:18 (13,251 lines, SHA-256 `02d4cf13…`),
questions 1 to 106 decided. The record was saved again at 16:56 (13,315 lines,
SHA-256 `6cf79d43…`), and the status of each finding against that copy is
noted.

Code: `03fc012`; the commits and the working tree since then change no code.
Read only: `../jdss-rest-api-spec` at `d10f693`. Also read: the CSI
specification v1.9.0, csi-test v5.6.0, k8s.io/mount-utils v0.30.0,
external-provisioner v2.1.2, external-attacher v3.1.0, open-iscsi 2.1.11 and
mount(8) of util-linux 2.41.5.

Line numbers without a file name refer to the 15:18 copy. Code lines refer to
`03fc012`.

## Method

- What changes was read in full, with the later edits up to 15:18 read as
  differences. Also read: the Decision, Consequences, Risks, Affected systems
  and files, Testing, the opening of What "compliant" means, and the questions
  that the findings touch. The Appendix and most questions below 100 were not
  read again.
- `check_record.py` and `check_names.py` were run on the record.
- The 40 item diffs of the 15:18 copy were applied one at a time to
  `03fc012`. They were then merged in stage order in a scratch repository,
  reusing the resolutions of review 2's merge for the unchanged diffs and
  resolving the new conflicts by the diffs' notes. The merged tree was built,
  vetted, format-checked and tested with Go 1.26.10 on a second machine.
- The record was edited while this review ran. Findings 1, 2, 4 and 5 were
  formed before review 5 was read.

Limits: no appliance was used, csi-sanity was not run and no node code was run.
The NFS build was not tested on its own. XFS behaviour was not checked. The
16:56 changes were read once as a difference, to find the state of the
findings, and were not reviewed.

## Verdict

**Nearly ready. Finding 1 needs a decision before stage 1 starts.** In the
16:56 copy, findings 1 and 4 are open.

| Stage | Open at 16:56 |
|---|---|
| 1 | finding 1 |
| 2, 3 | nothing found here |
| 4 | nothing found here |
| 5 | finding 4 |
| 6, 7 | nothing found here |

## Summary

| # | Severity | Finding | At 16:56 |
|---|---|---|---|
| 1 | High | From stage 1 until stage 5, a volume cannot be staged again on a node that holds its sessions | open |
| 2 | Medium | Stage 5 has the refusal of question 88 read the mount flag `ro`, against question 104 | fixed |
| 3 | — | A volume attached read-only fails the repeat checks | withdrawn |
| 4 | Low | The unstage item does not limit the logout to the iSCSI build | open |
| 5 | Low | Two decision notes are outdated | fixed |

## Findings

### 1. A volume cannot be staged again until stage 5

**Where.** `impl_plugin_node_stage_fails_when_no_address_logs_in`, steps 3.2
and 4 (lines 1271-1283; 1279-1291 at 16:56) and its diff. Exit status 15
counts as success only from stage 5 (lines 2086 and 2127; 2112 and 2156), and
only stage 5 logs out at unstage (line 2176; 2210).

**What happens.** Stage 1 counts a refused login as a failed address.
open-iscsi refuses the login of a node record that has its session already,
with exit status 15 (`usr/session_mgmt.c:180-188`), and refuses to delete such
a record (`usr/iscsiadm.c`, `delete_node`). The unstage of stages 1 to 4 is
today's: it unmounts and does not log out. A session left after its target is
deleted tries to recover for ever (line 12690; 12754). So once a node holds a
session on every portal of a volume, which with one portal is after the first
stage, each later NodeStageVolume of that volume that finds no mount answers
Internal, retries included. That happens when a pod comes back to a node after
its volume was unstaged there, and when a volume is staged again after the node
container restarted.

Today those calls answer OK with nothing mounted
(`pkg/node/iscsi_stage.go:101-106`, `:122`), so the pod runs on the node's
disk. Stage 1 turns that into a pod that does not start until someone removes
the session on the node. No data is newly at risk.

**Why it matters.** The Decision has each fix reach the plugin on its own (line
973), and only stage 3 must ship in one release (line 1184). No node test of
csi-sanity stages a volume again after unstaging it, and no Testing step before
stage 5 does, so neither would show the case. The user's answer to question 100
asked to check whether the volume was "mounted/attached already" (line 5839;
5892). The record covers the mounted case. Finding 4 of review 2 offered the
check of an existing mount or the case of exit status 15, and did not see that
the first alone leaves this.

**Fix.** Recommended: move stage 5's handling of exit status 15, and its wait
for the device, into stage 1. The other way is to ship stages 1 to 5 in one
release. In both, add a Testing step that deletes a pod and, once its volume is
unstaged, starts another on the same node.

### 2. Question 88's refusal does not read the mount flags

Fixed at 16:56.

**Where.** Stage 5, lines 2106-2107: "The grow of step 3.5, the comparison of a
publish and the refusal of question 88 read the flags the same way."

**What happens.** The refusal looks at the access mode alone: the CreateVolume
item (lines 1709-1712), question 104 (line 5933: "The refusal of question 88
stands for the access mode") and the comment in the diff (lines 8696-8697). An
implementer who followed the sentence would answer OutOfRange to the volume
with the mount flag `ro` that question 104 decided to make.

**Fix.** Drop "and the refusal of question 88".

### 3. Withdrawn: a volume attached read-only

This review first reported that a publish with `readonly` gives the node a
read-only device that the repeat checks of stage 5 do not expect, and that a
PersistentVolume with `csi.readOnly: true` would bring it about. The second
statement is wrong, and the case does not arise with a CO that follows the
specification. The plugin does not advertise PUBLISH_READONLY
(`pkg/controller/controllerplugin.go:74`). CSI v1.9.0 then has the CO send
`readonly` as false, and external-attacher v3.1.0 does
(`pkg/controller/csi_handler.go:481-485`). A later change that advertises the
capability would have to take a read-only device into the node's comparisons.

### 4. The unstage item does not name the iSCSI build

**Where.** `impl_plugin_node_unstage_logs_out` (line 2176; 2210) and question
61.

**What happens.** NodeUnstageVolume serves both builds. The diff logs out only
when `jcom.PluginProtocol == jcom.ISCSI`; neither the item nor the question
says so. Followed as written, an NFS unstage would run `iscsiadm`, and would
answer Internal on a node without open-iscsi.

**Fix.** Say that the logout belongs to the iSCSI build.

### 5. Two decision notes are outdated

Fixed at 16:56.

- Question 103, "Decided by" (line 5917): "The unmount is that of
  NodeUnstageVolume." The stage 1 item says to unmount without the mount check
  that `UmountVolume` makes today, because that check's error is ignored.
- Question 105, "Decided by" (line 5966): "the guides say to set the block size
  before the first volume". Stage 7 no longer asks for that.

## Review 5

Review 5 was saved while this review ran. It reports findings 2 and 5 too, and
not findings 1 or 4. Two of its findings that this review had missed were
checked against the 15:18 copy, and held. Both are addressed at 16:56.

- Its finding 2: the controller reads a source volume through the driver's
  `GetVolume`, whose `GeneralVolume` holds no block size
  (`pkg/driver/general_volume.go:20-25`). So the read of the source did not
  give `volblocksize`, as the CreateVolume item said it did.
- Its finding 4: the mount library puts the plain options before the sensitive
  ones (k8s.io/mount-utils v0.30.0, `mount_linux.go:327-331`). The log item
  passes the capability's flags as sensitive options, and its note kept the
  `ro` of a reader-only stage among the plain ones. So a flag `rw` came later
  and won. It takes a CO that sends SINGLE_NODE_READER_ONLY with that flag;
  Kubernetes never sends that mode.

Its other findings were not checked.

## Seen in the 16:56 copy

- The list of the risks that the decision brings (Risks, lines 2666-2668 of
  that copy) does not name the new risk 22.
- Metadata (line 93 of that copy) names no fifth review.

## What holds

These are results for the 15:18 copy, except where said.

- `check_record.py` passes, and `check_names.py` reports every name of the
  record as registered. Both exit 0 on the 16:56 copy too.
- The 11 findings of review 2 are addressed in the text: 1 by question 105, 2
  by question 99, 3 by the grow of an existing mount, 4 by questions 100 and
  103 but for finding 1 above, 5 by the reading of `ro`, 6 by question 87,
  which the recordings now support (a repeated attach is answered 409 "already
  used", which the plugin reads as busy), 7 by question 101, 8 by the unmount
  of a corrupted mount, 9 by question 86, 10 by the refusal of a capability
  without an access type, and 11 by the table of affected files.
- All 40 item diffs apply alone to `03fc012`, on the 16:56 copy too.
- Merged in stage order, the diffs build once `ControllerPlugin` gets the field
  `blockSize`, which a diff's note leaves to its item.
- `go vet` on the merged tree reports only the two older reports in
  `pkg/node/targetapi.go`. This run left out `pkg/driver/lunid_test.go`, which
  uses the old signatures, and rewrote the old name prefixes in the other
  tests.
- The tests that fail on the merged tree are ones the record names.
- `gofmt` also reports an empty line that the merge leaves in
  `pkg/driver/snapid.go`.

## Notes for the implementer

The items ask for these, and no diff of the 15:18 copy holds them, so none of
them has been compiled:

- stage 1: the check of a mount at the staging path, the unmount of a stale
  mount and the pass of a corrupted path;
- stage 4: the grow of a volume left at its source's size, the block size
  setting and the rounding of a source's grow, the read of a target's LUNs on
  ResourceExists with the comparison of the mode, a restore's lock, and the
  clone's name passed to `deleteIntermediateSnapshot`;
- stage 5: the grow of an existing mount; the reading of the mount flag `ro`
  where a repeated stage or publish is compared, and inside a flag of several
  options; `nouuid`; and the unmount of a corrupted mount at publish and
  unpublish.
