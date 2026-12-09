# 0003 — Operational CSI compliance of the iSCSI plugin

## Table of Contents
[Table_of_Contents](#table-of-contents)

- [List_of_Tables](#list-of-tables)
- [Metadata](#metadata)
- [Status](#status)
- [Problem_statement](#problem-statement)
- [Context](#context)
  - [The_calls_the_iSCSI_build_serves](#the-calls-the-iscsi-build-serves)
  - [How_a_call_travels_through_the_plugin](#how-a-call-travels-through-the-plugin)
  - [How_the_plugin_names_volumes_and_snapshots](#how-the-plugin-names-volumes-and-snapshots)
  - [What_the_live_cycles_show](#what-the-live-cycles-show)
  - [How_the_controller_reads_REST_errors](#how-the-controller-reads-rest-errors)
  - [The_node_path](#the-node-path)
  - [What_the_iSCSI_build_exposes](#what-the-iscsi-build-exposes)
  - [Time_and_connections_of_the_appliance](#time-and-connections-of-the-appliance)
  - [The_CSI_release_and_the_sidecars](#the-csi-release-and-the-sidecars)
  - [What_we_do_not_know](#what-we-do-not-know)
  - [Key_observations](#key-observations)
- [Priorities](#priorities)
- [Options_considered](#options-considered)
- [Decision](#decision)
- [What_changes](#what-changes)
  - [Stage_1_the_urgent_fixes](#stage-1-the-urgent-fixes)
  - [Stage_2_the_leftovers](#stage-2-the-leftovers)
  - [Stage_3_names_and_IDs](#stage-3-names-and-ids)
  - [Stage_4_the_controller](#stage-4-the-controller)
  - [Stage_5_the_node](#stage-5-the-node)
  - [Stage_6_time_and_deployment](#stage-6-time-and-deployment)
  - [Stage_7_documents](#stage-7-documents)
- [Consequences](#consequences)
- [Risks](#risks)
- [Affected_systems_and_files](#affected-systems-and-files)
- [Testing](#testing)
- [Tactical_concerns](#tactical-concerns)
  - [Open_questions](#open-questions)
  - [Tactical_decisions](#tactical-decisions)
- [Relationship_to_other_designs](#relationship-to-other-designs)
  - [Future_work_target_access](#future-work-target-access)
  - [Future_work_panic_recovery](#future-work-panic-recovery)
  - [Future_work_the_identity_and_the_size_of_a_disk](#future-work-the-identity-and-the-size-of-a-disk)
  - [Future_work_the_decision_to_format_a_disk](#future-work-the-decision-to-format-a-disk)
  - [Future_work_the_NFS_build](#future-work-the-nfs-build)
  - [Future_work_features_the_plugin_does_not_offer](#future-work-features-the-plugin-does-not-offer)
- [Advice](#advice)
- [Appendix](#appendix)
  - [Code_segments](#code-segments)
  - [Compliance_matrix](#compliance-matrix)
  - [Connections_and_time](#connections-and-time)
  - [Crashes](#crashes)
  - [CSI_answers](#csi-answers)
  - [Data_loss_and_corruption](#data-loss-and-corruption)
  - [Dead_code](#dead-code)
  - [Evidence](#evidence)
  - [Evidence_gaps](#evidence-gaps)
  - [False_success](#false-success)
  - [ID_sources](#id-sources)
  - [Leftovers_and_concurrent_calls](#leftovers-and-concurrent-calls)
  - [Measurements](#measurements)
  - [Names_and_IDs](#names-and-ids)
  - [Node](#node)
  - [Security_findings](#security-findings)
  - [Terms](#terms)
  - [What_compliant_means](#what-compliant-means)

## List of Tables
[List_of_Tables](#list-of-tables)

1. `tbl_id_forms` — **The forms of names and IDs**
2. `tbl_live_results` — **Cycle `20261123-231354` by preset**
3. `tbl_rest_codes_read` — **REST codes each controller call reads**
4. `tbl_csi_releases` — **CSI releases after v1.9.0**
5. `tbl_sidecars` — **Sidecars shipped and current**
6. `tbl_option_costs` — **What each option costs, by part**
7. `tbl_systems_affected` — **Affected systems**
8. `tbl_files_changed` — **Files that change**
9. `tbl_compliance_by_call` — **Findings by part and call**
10. `tbl_compliance_by_rule` — **Findings by rule**
11. `tbl_evidence_sources` — **Evidence sources**
12. `tbl_id_sources` — **Where the names and IDs come from**
13. `tbl_package_sizes` — **Size of the packages**
14. `tbl_appliance_request_times` — **Request times of the appliance**
15. `tbl_terms` — **Terms**

## Metadata
[Metadata](#metadata)

Date: decision taken 2026-11-24 ([question 4](#4-td_plugin_option_repair_each_call_in_place)); written down 2026-11-24 to
2026-12-09
Driver: Andrei Perepiolkin
Approver: andrei.perepiolkin
Code: commit `03fc012`, called "the current code" below; line numbers refer to it. The commits after `03fc012` change no code, only documents and the ADR tools
Implementation: the [What changes](#what-changes) section, in seven stages. It was drafted on 2026-11-29, and corrected the same day after a review of whether it is ready to be implemented, on 2026-11-30 after a second to an eighth such review, on 2026-12-04 after a ninth, and on 2026-12-09 after a tenth. The diffs of 40 items, under Code segments, were drafted on 2026-11-29 and 2026-11-30 against `03fc012`; the sixth review built them merged, and none is built alone
Formerly: [`docs/design/0003-controller-crash-fixes-design.md`](../design/0003-controller-crash-fixes-design.md), reworked into this document on 2026-11-24

## Status
[Status](#status)

Proposed

## Problem statement
[Problem_statement](#problem-statement)

The JovianDSS CSI plugin for Kubernetes has gone without maintenance for a
long time. Implementing [ADR 0002](0002-api-v4-compliance-jdss1.md) may have
broken it, and the work also brought to light a significant number of bugs in
the plugin itself. The iSCSI build has to be fixed until it reaches the
operational stage, and it should be compatible with release v1.9.0 of the CSI
specification.

## Context
[Context](#context)

### The calls the iSCSI build serves
[The_calls_the_iSCSI_build_serves](#the-calls-the-iscsi-build-serves)

**The iSCSI build serves CSI's identity, controller and node services: 3
identity calls, 14 controller calls and 8 node calls.** One controller package
serves both builds of the plugin, iSCSI and NFS. The build is chosen at compile
time (`Makefile:14-18`, `pkg/common/common.go:214-224`). kub-testing can run a
live cycle of the iSCSI build only (its TOOL10). So a live cycle shows a change
to the shared controller on one build only. The identity service answers
GetPluginInfo, Probe and GetPluginCapabilities
(`pkg/identity/identityplugin.go:17-58`). Probe always answers that the plugin
is ready. GetPluginCapabilities lists the controller service and nothing else.
The controller advertises seven capabilities
(`pkg/controller/controllerplugin.go:64-75`). It also keeps a list of two
supported access modes, SINGLE_NODE_WRITER and SINGLE_NODE_READER_ONLY
(`:80-88`). Both builds share this one list of modes. No call refuses a mode
that the list lacks
([bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked),
[bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability)).
ControllerExpandVolume, ControllerModifyVolume and ControllerGetVolume
(`:1040-1053`) and NodeGetVolumeStats (`pkg/node/nodeplugin.go:262-263`) answer
Unimplemented. The node ID is the Kubernetes node name. The node manifests pass
`spec.nodeName` and start the node plugin with `--nodeid` set to it
(`deploy/joviandss/iscsi/joviandss-csi-node.yaml:99`, `:105-109`, and the NFS
and dev manifests). `GetNodeId` makes a hash of its own only when the flag is
missing (`pkg/node/host.go:26-52`). A node name is a DNS subdomain of up to 253
characters
([Kubernetes object names](https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#dns-subdomain-names)).
That length is within the 256 bytes the specification allows for a node ID. It
is over the 128 bytes the specification recommends
([NodeGetInfo](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodegetinfo)).
The [compliance matrix](#compliance-matrix) gives the findings of each call.
[What "compliant" means](#what-compliant-means) gives the rules a call is held
to.

### How a call travels through the plugin
[How_a_call_travels_through_the_plugin](#how-a-call-travels-through-the-plugin)

**The one step all CSI calls share is the gRPC server's interceptor, which
only logs. Each call checks its request, reads its IDs and chooses its answer
in code of its own.** A controller call goes through four steps:

- The gRPC server (`pkg/pluginserver/pluginserver.go:70`) hands the request to
  its one interceptor, `grpcErrorHandler` (`:121-134`). The interceptor calls
  the handler and logs a failed answer at Warn. It is the only code every call
  runs.
- The call's own handler in `pkg/controller/controllerplugin.go` runs next.
  CreateVolume's handler is one example (`:494-564`). The handler sets up its
  logger, runs its own checks on the request, reads the volume or snapshot ID,
  and calls the driver. It reads the ID with a parser of its choice:
  `NewVolumeDescFromName`, `NewVolumeDescFromCSIID` or
  `NewVolumeDescFromVDS` for a volume, `NewSnapshotDescFromCSIID` for a
  snapshot.
- The driver makes the REST requests and returns a `RestError`. The handler
  reaches it through the `CSIDriver` interface (`pkg/driver/driver.go:32-61`).
- Back in the handler, a switch of its own turns the REST code into the gRPC
  answer (Table 3).

A node call goes through no driver and makes no REST request. Its handler in
`pkg/node/nodeplugin.go` calls the iSCSI and mount code of
`pkg/node/iscsi_stage.go`, `pkg/node/publish.go` and `pkg/node/host.go`. That
code runs `iscsiadm` and mount. Of the controller and node calls, all but the
capability calls and those that answer Unimplemented do work. So each of the
16 calls that do work has its own checks and its own answers. NodeExpandVolume
counts among the 16. It does nothing, and answers OK all the same
([bug_plugin_node_expand_volume_answers_success_without_expanding](#bug_plugin_node_expand_volume_answers_success_without_expanding)).

### How the plugin names volumes and snapshots
[How_the_plugin_names_volumes_and_snapshots](#how-the-plugin-names-volumes-and-snapshots)

**A volume's CSI ID is its name on the appliance. A snapshot's CSI ID is its
name, an underscore and the base64 of its volume's name. Each name comes in
three forms, told apart by a prefix.** The name on the appliance is the CSI
name behind a prefix. The CSI name stays plain when it holds only the
characters the appliance allows and is short enough. Otherwise the plugin
writes it in base32 when its base32 form is short enough, and as a SHA-256 hash
when it is not. The limit is 125 characters for a volume. For a snapshot it is
239 characters, or 240 in base32 (`pkg/driver/lunid.go:56-92`,
`pkg/driver/snapid.go:30-61`). A hash cannot be turned back into the CSI name.
So the plugin's descriptor of a volume or snapshot in the hash form holds an
empty name
([crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty)).
The plugin also reads a fourth prefix of each kind: `v_` for a volume and `s_`
for a snapshot (`lunid.go:138-140`, `snapid.go:86-88`). No code writes them.
These legacy forms still count as the plugin's own
([question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). To clone a
volume, the plugin makes an intermediate snapshot of the source and names it
like the new volume. The code tells a snapshot from a volume by the first
letter of its name, `s` or `v` (`snapid.go:26-28`, `lunid.go:108-110`).
DeleteSnapshot relies on that test when it deletes clones
([dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots)).

**Table 1 — The forms of names and IDs** · `tbl_id_forms`

| Object | Plain | Base32 | Hash | Legacy, read only | CSI ID |
|---|---|---|---|---|---|
| volume (zvol) | `vp_<name>` | `vb_<base32 of the name>` | `vs_<SHA-256 of the name>` | `v_…` | the zvol's name |
| snapshot | `sp_<name>` | `sb_<base32 of the name>` | `ss_<SHA-256 of the name>` | `s_…` | the snapshot's name, `_`, and the base64 of its volume's name |

The plugin cannot have made an ID that matches none of these forms, the legacy
ones included.

**A call answers InvalidArgument to such a volume ID before it asks the
appliance. When an ID is in a form the plugin reads (Table 1) but its
volume does not exist, the calls csi-sanity tests this way answer NotFound,
and a delete answers OK (Table 3).** csi-sanity makes up `fake-vol-id-…` and expects the
answer for a volume that does not exist. It gets InvalidArgument instead, and
four of its tests fail on it (Table 2). The call graph below shows both paths.
It gives the line in `pkg/controller/controllerplugin.go` where each call
parses the ID, and the lines of the parsers in `pkg/driver/lunid.go`.
The graph leaves out two cases. An ID with the prefix `vb_` whose base32 does
not decode is answered Unknown by the calls that pass the parser's error on
(`lunid.go:131-132`). CreateVolume reads the new volume from the appliance
before it parses its source (`controllerplugin.go:541`, `:556`).
Questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok), [40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument), [42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument) and [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id) decide what each call should answer.

```mermaid
flowchart TD
    S["csi-sanity sends an ID it made up:<br/>fake-vol-id-…"]
    S --> P["ControllerPublishVolume :888<br/>ValidateVolumeCapabilities :986"]
    S --> D["DeleteVolume :584<br/>CreateVolume, its source volume :373"]
    P --> A["NewVolumeDescFromCSIID<br/>lunid.go:158"]
    A --> N{"characters and length<br/>the appliance allows?<br/>lunid.go:177"}
    N -- "no" --> E1["InvalidArgument<br/>lunid.go:160"]
    N -- "yes" --> V
    D --> V["NewVolumeDescFromVDS<br/>lunid.go:112"]
    V --> F{"a prefix vp_, vb_, v_ or vs_?<br/>lunid.go:117-146"}
    F -- "no, as in fake-vol-id-…" --> E2["InvalidArgument<br/>lunid.go:119 or :146;<br/>DeleteVolume answers its own at :603,<br/>CreateVolume at :378"]
    E2 --> FAIL["csi-sanity expects NotFound,<br/>or OK from DeleteVolume:<br/>four tests fail"]
    F -- "yes, as in vp_missing" --> R["the driver asks the appliance"]
    R --> X{"does the zvol exist?"}
    X -- "no" --> NF["NotFound, or OK from DeleteVolume:<br/>what csi-sanity expects"]
    X -- "yes" --> GO["the call goes on"]
```

**The plugin checks a snapshot ID less than a volume ID.** DeleteSnapshot,
ListSnapshots and CreateVolume from a snapshot (`controllerplugin.go:749`,
`:826`, `:361`) parse it with `NewSnapshotDescFromCSIID`
(`pkg/driver/snapid.go:118-147`). The parser answers InvalidArgument to an ID
of fewer than three parts. It answers the same to an ID whose last part is not
the base64 of a volume name with a volume prefix. Every snapshot ID that
csi-sanity makes up has one part, as `reallyfakesnapshotid` does. The parser
answers it InvalidArgument, where csi-sanity expects the answer for a snapshot
that does not exist
([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument)).
The parser ignores the error when it parses the snapshot part
(`snapid.go:145`). It checks neither part against the appliance's name rules.
So it takes an ID such as `zz_x_dnBfYQ==` as the snapshot `zz_x` of the volume
`vp_a`. DeleteSnapshot and ListSnapshots then send the appliance a request
for that snapshot. The snapshot's descriptor has no name. CreateVolume
crashes on the missing name before it sends any request for the snapshot
([crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty)).

**The names themselves have three faults.** Snapshots keep the thresholds of
240 characters that volumes had before ADR 0002 lowered theirs to 125. So a
snapshot ID can be longer than the 128 bytes CSI allows for an ID
([bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes)).
A snapshot name can also reach a length that JovianDSS refuses. JovianDSS
takes a snapshot only when its full name, `pool/volume@snapshot`, has at most
255 characters
([bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit)).
A plain name loses its underscores when the plugin reads it back
([bug_plugin_driver_plain_name_read_back_drops_underscores](#bug_plugin_driver_plain_name_read_back_drops_underscores)).
[`docs/volume-and-snapshot-naming.md`](../volume-and-snapshot-naming.md)
describes the names for users.

**A snapshot's name is unique only within its volume.** The plugin makes the
name on JovianDSS from the CSI name alone. It creates the snapshot under its
source volume. ZFS names a snapshot within its volume, as
`pool/volume@snapshot` (`pkg/rest/types_methods.go:34`). CSI allows only one
snapshot per name, whatever its volume. So CreateSnapshot has to refuse a name
that another volume's snapshot already uses. Today it makes a second snapshot
([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok)).

### What the live cycles show
[What_the_live_cycles_show](#what-the-live-cycles-show)

**On the current code, controller B runs until the first successful snapshot
delete, which crashes the controller. Almost the whole node preset fails on one
directory that a failed node publish left behind.** Table 2 gives cycle
`20261123-231354`. Cycle `20261123-110200` ran the same code on commit
`5961a80`, which `03fc012` merges without change. Its counts differ only in
which tests csi-sanity's random order put after the crash. kub-testing names
the presets.

**Table 2 — Cycle `20261123-231354` by preset** · `tbl_live_results`

| Preset | Result | The failures and their findings |
|---|---|---|
| identity | 3 pass | |
| controller A: volumes and publish | 20 pass, 8 fail, 5 skipped, 1 pending | 4 tests: a made-up ID is answered InvalidArgument, where csi-sanity expects NotFound, or success from DeleteVolume ([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument)); 1 test: an empty confirmation ([bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability)); 1 test: a publish to a node that does not exist succeeds ([bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked)); 2 lifecycle tests: a request answered "connection reset by peer" ([bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request)). The 5 skipped are two tests of volume attribute classes, one of a node's volume limit, one of a publish incompatible with an earlier one, and one of the group controller service. The pending one is pending in csi-sanity itself |
| controller B: snapshots | 0 pass, 18 fail, 3 skipped | the 18 are 1 test and the 17 after the crash. 1 test: CreateVolume from a snapshot answers no content source ([bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source)); then the crash at the first successful snapshot delete ([crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error)); 17 tests: answered Unavailable, as no controller runs after the crash. The 3 skipped are the tests of GetSnapshot. The plugin does not advertise the capability of that call. In cycle `20261123-110200`, ListSnapshots by snapshot ID ran before the crash. It answered an empty list for a snapshot that exists, because of the inverted check of [crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot) |
| controller capacity | 1 pass | |
| node | 2 pass, 25 fail | 2 tests: a NodePublishVolume without its volume ID or its target path is answered Internal ([bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated)); 1 test: a NodePublishVolume without a capability creates the target path, fails the bind mount with Internal and leaves the path behind ([bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path)); 22 tests: csi-sanity cannot create its target directory, which still holds that path |

The counts come from the cycle's summary (kub-testing
`tmp/cycles/20261123-231354-v1.1.0-84-g03fc012-iscsi/summary.txt`).

**No cycle on the current code stages a real volume on a node.** csi-sanity
has two node lifecycle tests, "should work" and "should be idempotent"
(csi-test v5.6.0, `pkg/sanity/node.go:885`, `:892`). They publish through the
controller and stage against a real target (`:103`, `:121`). In cycle
`20261123-231354` they
failed before that, on the directory a failed node publish left behind
(Table 2). Even when they run, csi-sanity does not look at what is mounted. So
it cannot show a stage that answers success with nothing mounted. A test with a
real volume in a real pod is still missing
([gap_lab_iscsi_node_stage_with_a_real_volume](#gap_lab_iscsi_node_stage_with_a_real_volume)).

### How the controller reads REST errors
[How_the_controller_reads_REST_errors](#how-the-controller-reads-rest-errors)

**Each controller call reads a few of the REST module's codes and answers all
the others with one default.** ADR 0002 gives the REST module nineteen failure
codes (`pkg/rest/errors.go:35-56`). Each code says what the failure means for
its caller. That ADR leaves the CSI answer to the callers
([ADR 0002, question 70](0002-api-v4-compliance-jdss1.md#decisions)). Table 3
gives the codes each call of `pkg/controller/controllerplugin.go` reads,
without their `RestError` prefix. No controller call has a case for eleven
codes: RequestMalfunction, UnableToConnect, RPM, StorageFailureUnknown,
RequestTimeout, ArgumentIncorrect, ResourceBusyVolumeHasSnapshots,
ResourceDNEShare, ResourceDNEPool, ResourceDNELun and AuthFailed. RPM is the
code of a reply the module cannot use: one that does not decode, one over
`maxreplysize`, or a GET answered without data on every try. The driver reads
ResourceBusyVolumeHasSnapshots. When the driver waits for a new target, it
compares the error with ResourceDNE. The recorded reply for a missing target
no longer gives that code. It gives ResourceDNETarget
(`pkg/rest/error_catalogue.go:762-767`,
[bug_plugin_driver_iscsi_publish_target_wait_does_not_wait](#bug_plugin_driver_iscsi_publish_target_wait_does_not_wait)).

**Table 3 — REST codes each controller call reads** · `tbl_rest_codes_read`

| Call | Codes read, and their answer | Any other code |
|---|---|---|
| CreateVolume, when it checks for an existing volume (`controllerplugin.go:437-448`) | ResourceDNE: NotFound | Internal, which CreateVolume turns into Unknown (`:553`) |
| CreateVolume, when it creates the volume (`:398-415`) | ResourceBusy: FailedPrecondition; ResourceDNE: NotFound; ResourceExists: AlreadyExists; OutOfSpace: ResourceExhausted | Internal |
| DeleteVolume (`:592-600`) | ResourceBusy: FailedPrecondition; ResourceDNE: OK | Internal |
| CreateSnapshot (`:684-712`) | ResourceBusy: Aborted; ResourceDNE: FailedPrecondition; ResourceExists: the call reads the snapshot back; OutOfSpace: ResourceExhausted | Internal |
| DeleteSnapshot (`:758-767`) | ResourceBusy and ResourceBusySnapshotHasClones: FailedPrecondition; ResourceDNE: OK | Internal |
| ListVolumes (`:637-639`) | none | Internal |
| ListSnapshots of one volume (`:805-812`) | ResourceDNE of the volume's snapshots: an empty list | Internal |
| ListSnapshots of all snapshots (`:857-858`) | none | Internal |
| ListSnapshots by snapshot ID (`:833-847`) | ResourceDNE: InvalidArgument | the call builds an entry from a nil snapshot and crashes |
| ControllerPublishVolume (`:912-950`) | ResourceBusy: FailedPrecondition; FailureUnknown: Internal; ResourceExists: AlreadyExists; ResourceDNE and ResourceDNEVolume: NotFound | Internal with the message "Unknown internal error", without the cause |
| ControllerUnpublishVolume (`:967-972`) | ResourceDNE and ResourceDNETarget: OK | Internal |
| ValidateVolumeCapabilities (`:992-999`) | ResourceDNE and ResourceDNEVolume: NotFound | Internal |
| GetCapacity (`:1067-1070`) | none | Internal |

### The node path
[The_node_path](#the-node-path)

**NodeStageVolume answers success when it could log in to none of the
target's addresses. NodeUnstageVolume never logs out.** For each address of
the publish context, the stage runs discovery, creates the node record and
logs in. When any of these steps fails, it moves on to the next address
(`pkg/node/iscsi_stage.go:81-122`). Its discovery passes the target's IQN
where `iscsiadm` expects a discovery type (`:85`). What that does is not known
([gap_lab_iscsi_discovery_with_target_name_as_discovery_type](#gap_lab_iscsi_discovery_with_target_name_as_discovery_type)).
The unstage only unmounts (`pkg/node/nodeplugin.go:156`). The Kubernetes CSI
project offers [`csi-lib-iscsi`](https://github.com/kubernetes-csi/csi-lib-iscsi),
a library with Connect and Disconnect on top of `iscsiadm`. It has no release.
Its last change is a dependency update. The project's own
[csi-driver-iscsi](https://github.com/kubernetes-csi/csi-driver-iscsi) does not
use it. Findings:
[bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored),
[bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout), and the other node rows of the
[compliance matrix](#compliance-matrix).

### What the iSCSI build exposes
[What_the_iSCSI_build_exposes](#what-the-iscsi-build-exposes)

**As far as the recordings show, a published target admits any initiator. The
node logs mount flags at Debug, the level its manifest sets.** No recording
shows what an empty allow list admits
([gap_jdss_rest_target_empty_allow_list_meaning](#gap_jdss_rest_target_empty_allow_list_meaning)).
Findings:
[security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator),
[security_plugin_node_debug_log_prints_volume_capability](#security_plugin_node_debug_log_prints_volume_capability).

### Time and connections of the appliance
[Time_and_connections_of_the_appliance](#time-and-connections-of-the-appliance)

**The appliance is slower than the timeouts around it. Requests sent soon
after a slow publish were reset.** At the median times of Table 14, creating a
target takes 10.5 s and attaching a LUN 14.3 s. So a ControllerPublishVolume
takes about 25 s. With the longest create, attach and read of Table 14, it
takes about 32 s. Unless `--timeout` says otherwise, the shipped attacher
gives each call 15 s and the shipped provisioner 10 s
([external-attacher](https://github.com/kubernetes-csi/external-attacher)
v3.1.0, `cmd/csi-attacher/main.go:59`;
[external-provisioner](https://github.com/kubernetes-csi/external-provisioner)
v2.1.2, `cmd/csi-provisioner/csi-provisioner.go:70`). The provisioner's
README gives 15 s, but its code sets 10 s.
The manifests do not set that flag
(`deploy/joviandss/iscsi/joviandss-csi-controller.yaml:146-175`).

About one volume delete in five took longer than 30 s. All of them were in
one run, on one pool of 100 to 500 volumes ([Measurements](#measurements)).

The REST module limits each whole request to the time set by the
configuration key `idletimeout`. The key has no default
(`pkg/rest/rproxy.go:185-188`, `:223`). The configuration example sets it to
30 s (`docs/configuration.md:25`). Despite its name, the key does not set how
long an idle connection stays open. That time is a fixed 30 s
(`pkg/rest/rproxy.go:40`). Without the key, the plugin does not set up the
REST client. The plugin starts all the same. Every request then fails with an
error that names the key
([crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error)).
The REST module's `Send` receives the CSI call's context but builds the
request without it (`pkg/rest/rproxy.go:73`, `:94`). This is
`bug_plugin_rest_request_built_without_context_csi_deadline_not_applied`.
[ADR 0002](0002-api-v4-compliance-jdss1.md#bug_plugin_rest_request_built_without_context_csi_deadline_not_applied)
leaves it to a later design of the REST module.

In cycle `20261123-231354`, three requests were answered
`connection reset by peer`. The cause is not known
([gap_jdss_rest_connection_reset_cause](#gap_jdss_rest_connection_reset_cause)). Findings: [Connections and time](#connections-and-time).

### The CSI release and the sidecars
[The_CSI_release_and_the_sidecars](#the-csi-release-and-the-sidecars)

**The plugin is built against CSI v1.9.0. It ships with sidecars from releases
far older than the Kubernetes it runs on.** The CSI release is the module
requirement in `go.mod:6`. Table 4 gives what each later release changes, from
its release notes. No later release removes a call the plugin serves, or
changes what such a call must do for a mount volume. v1.13.0 adds a MUST
for the capacity of a block volume, which the plugin does not serve. The one field they take out of a call the
plugin serves is the alpha `volume_condition` of ListVolumes, which the
plugin does not fill. The plugin offers none of the alpha features they add. Release v1.10.0 regenerates the Go code that every message
goes through. So does every release after it.

**Table 4 — CSI releases after v1.9.0** · `tbl_csi_releases`

| Release | What changes |
|---|---|
| v1.10.0 | the generated Go structs, with the protobuf update; an alpha SnapshotMetadata service |
| v1.11.0 | VolumeGroupSnapshot becomes GA, a service the plugin does not offer, and with it the field `group_snapshot_id` of a snapshot, which the plugin does not fill |
| v1.12.0 | ControllerModifyVolume becomes GA, and so do the `mutable_parameters` of CreateVolume and ValidateVolumeCapabilities; an alpha GetSnapshot call |
| v1.13.0 | alpha calls of volume health, which take the place of the alpha `volume_condition` of ListVolumes, ControllerGetVolume and NodeGetVolumeStats; alpha snapshot topology; corrections of the text, such as the code of RESOURCE_EXHAUSTED in CreateSnapshot's errors, 8 where it was 13; the alpha capability values VOLUME_CONDITION of the controller and of the node taken out; a MUST that a block volume matches the capacity range of its request |
| v1.14.0 | an alpha ControllerGetNodeInfo call, with an alpha field of NodeGetInfoRequest and the alpha capability values GET_NODE_INFO and NODE_INFO_FROM_CONTROLLER; an alpha `reason` field of ControllerUnpublishVolumeRequest |

The iSCSI manifests (`deploy/joviandss/iscsi/`,
`deploy/joviandss/snapshot-controller/`) ship the sidecars of Table 5. The lab
cluster runs Kubernetes 1.37 (kub-testing `ISSUES.md`). The shipped snapshot
CRDs (`deploy/joviandss/crdt/`) still serve the deprecated v1beta1 beside v1.
The current csi-snapshotter needs at least CSI v1.11.0. The last release that
the documentation lists with a minimum of v1.9.0 is v8.0.2. The documentation
lists nothing after v8.2.0, though the project's changelogs go on to v8.7.0
([gap_lab_shipped_sidecars_on_current_kubernetes](#gap_lab_shipped_sidecars_on_current_kubernetes);
[sidecar pages](https://kubernetes-csi.github.io/docs/), [external-snapshotter changelogs](https://github.com/kubernetes-csi/external-snapshotter/tree/master/CHANGELOG)).

**The attacher holds a VolumeAttachment until its detach answers OK.** The
shipped csi-attacher is v3.1.0. It marks a VolumeAttachment before it calls
ControllerPublishVolume. When the VolumeAttachment is deleted, it calls
ControllerUnpublishVolume whether or not the attach succeeded. On any error
from that call, the attacher keeps the VolumeAttachment and retries the call.
NotFound and InvalidArgument count as errors here too. The PersistentVolume is
not deleted while a VolumeAttachment of it remains
([external-attacher v3.1.0](https://github.com/kubernetes-csi/external-attacher/blob/v3.1.0/pkg/controller/csi_handler.go), `syncDetach`, `csiDetach`,
`SyncNewOrUpdatedPersistentVolume`).

**Table 5 — Sidecars shipped and current** · `tbl_sidecars`

| Sidecar | Shipped | Latest the documentation lists | Minimum Kubernetes of that release | Minimum CSI of that release |
|---|---|---|---|---|
| csi-provisioner | v2.1.2 | v5.2.0 | 1.20 | v1.0.0 |
| csi-attacher | v3.1.0 | v4.8.0 | 1.17 | v1.0.0 |
| csi-snapshotter | v6.2.3 | v8.2.0 | 1.25 | v1.11.0 |
| snapshot-controller | v7.0.1 | v8.2.0, released with csi-snapshotter | 1.25 | does not call the plugin |
| csi-node-driver-registrar | v1.2.0 | v2.13.0 | 1.13 | v1.0.0 |
| livenessprobe | not shipped | v2.15.0 | 1.13 | v1.0.0 |
| csi-resizer | not shipped: no expansion | v1.13.0 | 1.16 | v1.5.0 |

The shipped releases are those of the manifests. The latest releases and their
minimums come from the sidecar pages of the
[Kubernetes CSI documentation](https://kubernetes-csi.github.io/docs/).

### What we do not know
[What_we_do_not_know](#what-we-do-not-know)

**Seven things are not known, because no source shows them.** Each is an
[evidence gap](#evidence-gaps): whether a real volume stages, what the wrong
discovery argument does, why connections are reset, what an empty allow list
admits, how the shipped sidecars work on Kubernetes 1.37, the time zone of a
snapshot's creation time read by name, and how the plugin fares in the
end-to-end storage tests of Kubernetes. An eighth gap is closed. The
recordings give the longest snapshot name JovianDSS accepts
([gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit)). The wrong discovery argument no longer
bears on the work, because [question 77](#77-td_plugin_node_stage_discovery_dropped) drops the discovery.

### Key observations
[Key_observations](#key-observations)

1. **Each defect hides what follows it.** One crash hides the rest of
   controller B
   ([crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error)).
   One directory left behind hides the node preset
   ([bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path)).
   Until those two are fixed, csi-sanity cannot show what else is wrong
   there. Reading the code shows two faults that the crash hides. The plugin
   answers csi-sanity's made-up snapshot IDs InvalidArgument
   ([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument)).
   CreateSnapshot answers OK to a snapshot name that another volume already
   uses
   ([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok)).
2. **The most serious fault is the one no test sees.** A stage that answers
   success with nothing mounted lets a pod write to the node's own disk
   ([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored)).
   Only a real volume in a real pod can show it
   ([gap_lab_iscsi_node_stage_with_a_real_volume](#gap_lab_iscsi_node_stage_with_a_real_volume)).
3. **Most wrong answers come from three habits that each call's own handler
   repeats** ([How a call travels through the plugin](#how-a-call-travels-through-the-plugin)).
   Seven of the fourteen [CSI answers](#csi-answers) show them, and so do three
   findings of other catalogues:
   1. A default branch answers a REST code, or the call passes the code on as
      its answer
      ([bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer),
      [bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists),
      [bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal)).
   2. A call does not check an ID, or judges it by its form alone
      ([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument),
      [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser),
      [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked)).
      When the code judges a name by its first letter, it also destroys data
      ([dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots)).
   3. A call acts on a request before it checks it
      ([bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured)).
      The node does the same
      ([bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated),
      [bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path)).

   The other seven answers are faults of one call each, or of the paged read
   that two calls share
   ([bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source),
   [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability),
   [bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size),
   [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok),
   [bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition),
   [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot),
   [bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok)).
4. **Calls to the appliance take longer than the sidecars wait for them.**
   The request that followed a slow publish was answered "connection reset
   by peer". The cause is not known
   ([Time and connections of the appliance](#time-and-connections-of-the-appliance)).
5. **The sidecars are far behind the cluster. The CSI release is old but
   enough.** No later release changes what a call the plugin serves must do.
   What the later releases add is alpha or optional. ControllerModifyVolume
   has been GA since v1.12.0. In the plugin it stays Unimplemented. So CSI
   v1.9.0 is enough for what the Problem statement asks. What newer sidecars
   do beside this plugin is not known
   ([gap_lab_shipped_sidecars_on_current_kubernetes](#gap_lab_shipped_sidecars_on_current_kubernetes)).

## Priorities
[Priorities](#priorities)

These are the project values that weigh on this document, in the order they
weigh here. The author proposed the order, and the user confirmed it
([question 1](#1-td_plugin_priorities_order_as_proposed)). The user also
widened priority 6
([question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)).

1. **No false success and no data loss.** A call answers success only for a
   state that exists. No call destroys what it was not asked to destroy.
2. **The plugin stays up.** No request crashes the controller or the node.
3. **Answers as the specification gives them.** The sidecars read the status
   code of an answer to decide whether to retry, wait or give up. A wrong
   code makes them do the wrong thing.
4. **Security.** The plugin exposes no more in its logs or on its targets
   than its use needs.
5. **Evidence over reading.** A change is shown on the lab, not by reading
   the code alone.
6. **The REST module keeps its contract.** ADR 0002 gives the codes. This
   document decides what the callers do with them. It changes the REST
   module where the module's own behaviour is the fault. It also changes the
   module where a caller needs a call or a parameter that the module lacks.
   One such case is the `search` of the pool's snapshot list
   ([question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)).
   Another is the read of a target's volumes
   ([impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach)),
   and a third the calls that set the size of a volume and of a NAS volume
   ([impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size)).
   The codes and the calls the module already has keep their behaviour.
7. **Smallest change for the paths that work, in commits that can be
   reverted alone.**

## Options considered
[Options_considered](#options-considered)

**The options differ in how much of today's call structure they keep, and so
in where a call's checks and answers live:**

- [aopt_plugin_iscsi_repair_each_call_in_place](#aopt_plugin_iscsi_repair_each_call_in_place) keeps all of
  it. The checks and the answers stay in each handler.
- [aopt_plugin_iscsi_repair_in_place_with_one_answer_table](#aopt_plugin_iscsi_repair_in_place_with_one_answer_table)
  keeps all of it but the answers. One shared function gives the answers.
- [aopt_plugin_iscsi_calls_through_one_csi_path](#aopt_plugin_iscsi_calls_through_one_csi_path) keeps the
  handlers' signatures and the driver's interface. It does not keep the
  inside of each call, because every call goes through one path.
- [aopt_plugin_rewrite_controller_node_and_driver](#aopt_plugin_rewrite_controller_node_and_driver) keeps
  none of it. A new layout decides where the checks and the answers go.

This difference is what makes the options exclude one another.

**The Problem statement asks for two things, and each is shown in its own
way.** **The operational stage** is read here as a PVC that goes through
provision, attach, mount, snapshot, restore and delete in a real pod on the
lab. The run uses the shipped sidecars, or the ones that replace them if
those fail ([question 19](#19-td_plugin_shipped_sidecars_kept)).
**Compatibility with CSI v1.9.0** is read as three things together:
csi-sanity's presets pass, the end-to-end storage tests of Kubernetes pass,
and a user who operates the plugin finds no issue
([question 22](#22-td_lab_user_operation_shown_by_sign_off_and_check_after_release)).
These tests check each call against the rules of
[What "compliant" means](#what-compliant-means)
([question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation)).

**What all four options share follows from the Problem statement and the
tactical decisions:**

- **The CSI release.** Each builds against CSI v1.9.0. The plugin is already
  built against that release, so the generated code stays as it is. The
  rules of [What "compliant" means](#what-compliant-means) are those of that
  release.
- **The sidecars.** Each ships sidecars that support CSI v1.9.0 on the lab's
  Kubernetes. The shipped ones stay as long as the lab shows them working
  ([question 19](#19-td_plugin_shipped_sidecars_kept)). If they had to be
  replaced, the replacements would be the current provisioner, attacher,
  node driver registrar and livenessprobe, which name v1.0.0 as their
  minimum. The snapshotter would be no newer than v8.0.2. That is the last
  release the Kubernetes CSI documentation lists with v1.9.0 as its minimum.
- **The REST module.** Each keeps its contract (priority 6). The module's
  timeout and its request log line change. Its connections stay kept alive
  ([question 10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later)).
  It also gains one call that the controller needs: a search of the pool's
  snapshots by name
  ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)).
  What changes later adds three more calls: the read of a target's volumes
  ([impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach))
  and the calls that set the size of a volume and of a NAS volume
  ([impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size)).
  It adds two methods to the driver's interface: the search for a snapshot
  ([impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool)) and
  the grow of a volume ([question 76](#76-td_plugin_driver_volume_resize_method_added)).
  The CSI call's deadline is left to the later REST client design of
  [ADR 0002](0002-api-v4-compliance-jdss1.md#future-work-request-deadlines).
- **The NFS build.** Each changes the NFS build's answers where the two
  builds share the controller
  ([question 13](#13-td_plugin_shared_code_changes_both_builds)). No NFS
  cycle can show that change. The options differ in how much of that shared
  code they change.

**Every option first runs a PVC in a pod on the current code.** ADR 0002 may
have broken the node, and none of the evidence covers the node. The live
cycles show the controller after ADR 0002: what it fixed and what is still
wrong
([the review of the current code](../../review/2026-11-24-master-review-and-live-cycles.md)).
No cycle has staged a real volume
([gap_lab_iscsi_node_stage_with_a_real_volume](#gap_lab_iscsi_node_stage_with_a_real_volume)).
So that run comes before any change to the node. In every option, the two
most urgent fixes can land in place before the rest. They are the
DeleteSnapshot crash
([crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error))
and NodeStageVolume's false success
([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored)).
The options below assume this, so any delay an option causes falls on the
other findings.

**Scope.** Table 6 gives each option's cost by part. The controller with the
iSCSI driver holds 35 findings, the node 20, the REST module 2 and the
deployment 3. Table 9 shows which finding is in which part. Seven findings
break no rule of CSI v1.9.0, destroy no data, and stop no step of a PVC's run
in a pod. They could move to the next record. Even so,
[question 2](#2-td_plugin_scope_every_finding_but_later_work) keeps six of
them in. The finding that a target admits any initiator goes to a later
record ([question 7](#7-td_plugin_target_access_per_node_later_record)). The
seven findings are
[bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn](#bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn),
[bug_plugin_node_errors_not_grpc_status](#bug_plugin_node_errors_not_grpc_status),
[bug_plugin_node_capabilities_list_unknown](#bug_plugin_node_capabilities_list_unknown),
[bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline),
[bug_plugin_driver_plain_name_read_back_drops_underscores](#bug_plugin_driver_plain_name_read_back_drops_underscores), and the two security findings,
[security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator) and
[security_plugin_node_debug_log_prints_volume_capability](#security_plugin_node_debug_log_prints_volume_capability).
Later questions brought more findings, some of them of that kind, and this
document fixes them too
([question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount),
[question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths),
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)).
Table 6 also gives each option's cost without them. Leaving the whole node to
the next record is not weighed, because the operational stage needs a volume
mounted in a pod. The Decision sets the scope
([question 2](#2-td_plugin_scope_every_finding_but_later_work)).

The costs are rough estimates, made from the size of the findings and of the
code (Table 13). They count commits, lines written or changed outside the
tests, lab cycles, and the working days of one implementer. They do not count
review, the user's time at the lab, or the special runs of
[Testing](#testing) that every option needs.
[Question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal) decides which answer each REST code gets,
whichever option holds the answers.

**Table 6 — What each option costs, by part** · `tbl_option_costs`

| Part | Repair in place | Repair in place, one answer function | One CSI path | Rewrite |
|---|---|---|---|---|
| controller and driver, 35 findings | 23 small commits, 750 lines; 1.5 days; 1 cycle | 24 commits, 950 lines; 2.5 days; 1 cycle | 14 commits, 8 of them larger, 1,850 lines; 4 days; 2 cycles | 2,500 lines, in place of 3,200; with the NFS driver, 3,200 in place of 4,000; 12 days; 4 cycles |
| node, 20 findings | 10 commits, 500 lines; 1 day; 2 cycles, one with a real pod | the same | 6 larger commits, 700 lines; 3 days; 2 cycles | 800 lines, in place of the 1,400 of the iSCSI node, 590 of them in the two unused files; 5 days; 3 cycles |
| REST module, 2 findings | 1 or 2 commits, 60 lines, the `search` of the pool's snapshot list among them ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)); a quarter of a day; no cycle of its own | the same | the same | the same |
| deployment, 3 findings | 3 or 4 commits, the manifests and the image's `iscsiadm` wrapper; new sidecars only if the shipped ones fail ([question 19](#19-td_plugin_shipped_sidecars_kept)); half a day; 1 cycle | the same | the same | the same |
| in all | about 1,350 lines; 3 days; 4 cycles | about 1,550 lines; 4 days; 4 cycles | about 2,650 lines; 8 days; 5 cycles | about 3,400 lines for the iSCSI build; 18 days; 8 cycles |
| in all, without the seven findings that neither the operational stage nor compatibility needs | about 1,200 lines; 2.5 days; 4 cycles | about 1,400 lines; 3.5 days; 4 cycles | about 2,550 lines; 7.5 days; 5 cycles | as in all: a rewrite takes them in |

The [Decision](#decision) takes every finding but seven, which it leaves for
later. Two of the seven came after the costs were counted, and add no work. At that scope, repairing each call in place costs about
1,250 lines, 3 days and 4 cycles. That figure is without the node check of
[question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) and without the new names and IDs of questions 43 to 57,
which the Decision took in afterwards. A rough count of the items of
[What changes](#what-changes) puts the work as decided at about 2,250
lines, 6 days and 5 cycles. Stage 3, the names and IDs, adds about 550
lines, a day and a half and a cycle of its own. The node check adds about
150 lines and half a day. The answers of questions 59 to 67 and 78 add
about 300 lines and a day: the grow, the real source of a listed volume,
the waits, the commands that stop with their call, and the check of a
repeated stage or publish. The answers of questions 113 to 115 add about
150 lines and half a day: the IDs of the snapshots that the plugin did not
name, the wait context and its flag, and the node's check of the access
mode.

#### aopt_plugin_iscsi_repair_each_call_in_place

**Repair each call where it fails.** Most findings are a fault at one place in
one call's own handler. The way a call travels today
([How a call travels through the plugin](#how-a-call-travels-through-the-plugin))
serves the paths that csi-sanity passes. This option fixes each finding where
it lies. Each controller call's switch gains the codes it lacks. The node
calls gain the checks, the logout and the cleanup they lack. The option
changes `pkg/controller`, the iSCSI driver, `pkg/node`, `app/joviandssplugin`
for the crashes, `pkg/rest` and the manifests. In the REST module it changes
`rproxy.go` and adds the `search` of the pool's snapshot list to
`entrielisters.go`. It keeps the structure of the calls, the driver's
interface and the NFS driver. Of all the options, it changes the least of the
controller code that both builds share.

Cost: Table 6, repair in place: about 1,350 lines, 3 days, 4 cycles.

Advantages: it is the shortest way to the operational stage. The diffs are
small, and each is a commit that can be reverted alone (priority 7). Each fix
is shown by the test it turns green (priority 5). Each fix reaches the plugin
on its own (priorities 1, 4).
Disadvantages: each call keeps its own checks and answers. So a fault of a
kind already fixed can come back in another call. A crash on a missing field
is one such fault. The next REST code would be missed in some switches
(priorities 1, 2, 3). The NFS build's answers change in the switches it
shares with the iSCSI build. This option changes the fewest of them. No NFS
cycle shows the change (priority 5).

#### aopt_plugin_iscsi_repair_in_place_with_one_answer_table

**Repair each call where it fails, but let every controller call turn its REST
code into a CSI answer through one shared function, with a table per call.**
The first habit of [key observation 3](#key-observations) is a default branch
in each switch. It is the habit that spreads furthest. This option repairs
every call in place, as the first one does. It also replaces the switches
with one function. The function takes the call and the REST error, answers
from that call's table, and keeps the cause. Each handler still checks its
own request and reads its own IDs. The option changes what the first option
changes, and also the switch of every controller call. It is an option of its
own and not a way of carrying out the first. The reason is that where the
answers live is what separates the options. The one CSI path of the next
option holds such a function too. There the function comes after the path's
checks.

Cost: Table 6, repair in place with one answer function: about 1,550 lines,
4 days, 4 cycles.

Advantages: every controller answer comes from one place. A new REST code is
one row in the tables of the calls it can reach (priority 3). The other
commits stay small and can be reverted (priority 7). Fixes reach the plugin
almost as early as in the first option (priorities 1, 4).
Disadvantages: each handler still checks its own request and reads its own
IDs. So the second and third habits can come back. A crash on a missing field
can come back with them (priorities 1, 2, 3). The node does not use the
function and keeps its own answers. The commit that brings the function
changes the answers of every controller call at once, in both builds
(priorities 5, 7).

#### aopt_plugin_iscsi_calls_through_one_csi_path

**Send every call through one shared path that checks it and answers it.**
Today the only step all calls share is the interceptor, and it only logs
([How a call travels through the plugin](#how-a-call-travels-through-the-plugin)).
The three habits of [key observation 3](#key-observations) repeat in every
handler. This option adds a shared path and moves those steps into it. The
path is code in `pkg/controller` and `pkg/node` that each handler runs first
and last. Both builds go through it. The path checks the request against the
rules of [What "compliant" means](#what-compliant-means) and reads its IDs
with one parser. It turns the result into the CSI answer through one
function, which has a table per call. The function keeps the cause. For a
node call, the path also checks that the state the answer claims exists.
Where the call answers that a volume is mounted, the path checks for the
mount. The lock per volume of
[question 9](#9-td_plugin_lock_per_volume_taken) sits in the path too. A
recovery from panics would sit there as well, but
[question 8](#8-td_plugin_panic_recovery_later_record) leaves it to a later
record. Each handler keeps what is particular to its call. The driver keeps
speaking REST. The option rewrites the inside of the 16 calls that do work.
In the node, that is the handlers and their mount code. The iSCSI steps of
`pkg/node/iscsi_stage.go` stay. The option keeps the handlers' signatures,
the driver's interface and the NFS driver.

Cost: Table 6, one CSI path: about 2,650 lines, 8 days, 5 cycles.

Advantages: each rule lives in one place and applies to every call
(priority 3). The path refuses a request that lacks a field before any
handler reads it, so no call crashes on a missing field (priority 2). A node
call cannot answer success unless the path has checked the state it claims
(priority 1). The habits cannot come back one call at a time
(priorities 1, 3).
Disadvantages: every call changes in one series, the paths that work today
included (priority 7). Apart from the two urgent fixes, a fix reaches the
plugin only once the path for its part is in place (priorities 1, 4). More of
the shared code changes than in the options above, the NFS build's node calls
included. No NFS cycle shows that change (priority 5).

#### aopt_plugin_rewrite_controller_node_and_driver

**Write the controller, the node and the driver anew on the REST module.**
The plugin went unmaintained for a long time. The current code shows it in
three ways. First, there is [dead code](#dead-code). Second, three checks are
written the wrong way round: one in ListSnapshots
([crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot))
and two in ListVolumes
([crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source](#crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source)).
Third, the NFS build has faults of the same kind as the iSCSI build's. Its
DeleteSnapshot data loss is one of them
([Future work: the NFS build](#future-work-the-nfs-build)). A new
controller, node and driver hold every rule of
[What "compliant" means](#what-compliant-means) from the start, in a layout
designed for them. The CSI project offers no driver to copy. Its example
driver is
[csi-driver-host-path](https://github.com/kubernetes-csi/csi-driver-host-path).
That driver warns that it "should not be used as an example of how to write a
real driver". This option replaces `pkg/controller`, `pkg/node` and
`pkg/driver` in both builds
([question 13](#13-td_plugin_shared_code_changes_both_builds)). It keeps
`pkg/rest` and the names of the objects on the appliance, so existing volumes
keep working. The option that was chosen kept them as well when the options
were weighed. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later ended the reading of today's names.

Cost: Table 6, rewrite: about 3,400 lines for the iSCSI build, 18 days,
8 cycles.

Advantages: nothing of the habits or the dead code is carried over. That
includes the missing checks that crash a call (priorities 2, 3). Because both
builds are rewritten, the NFS build's own faults go along with the iSCSI
build's (priority 1).
Disadvantages: the paths that pass today are replaced and must pass again
(priority 7). Apart from the two urgent fixes, no fix reaches the plugin
until the rewrite is done. That includes the fix for the target that admits
any initiator (priorities 1, 4). The NFS build is either rewritten with no
cycle to test it, or kept on the old code beside the new (priority 5).

## Decision
[Decision](#decision)

**The iSCSI build is brought to the operational stage by repairing each call
where it fails
([aopt_plugin_iscsi_repair_each_call_in_place](#aopt_plugin_iscsi_repair_each_call_in_place)).**

**The repair makes the iSCSI build compatible with CSI v1.9.0 except for three
faults, which are left for later.** **One is that a request sent soon
after a slow publish can be answered "connection reset by peer".** **Another
is that a volume published to one node can be published to a second
node ([question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later)).** **The third is that a publish binds a staging mount
that is corrupted or turned read-only by itself ([question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later)).**
**ControllerPublishVolume looks its node up among the cluster's Node objects,
and answers NotFound when there is none
([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)).** **Seven answers depart
from a MUST of CSI v1.9.0 on purpose, and two from a SHOULD.
[What "compliant" means](#what-compliant-means) lists them.** **ValidateVolumeCapabilities uses the default volume
capability where a request gives none, and the access mode SINGLE_NODE_WRITER
where a capability gives none
(questions [31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) and [89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type)).** **A repeated NodeStageVolume or
NodePublishVolume that differs from what is mounted only in what the node does not compare: the mount flags of a stage, and anything but read-only for a publish,
answers OK ([question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)).** **A call on a volume or a snapshot that an earlier
release named `vp_`, `vb_`, `sp_` or `sb_` answers as for one that does not exist, so a
delete of it answers OK and leaves it on the appliance ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)).** **On a pool
that a Proxmox cluster also uses, one snapshot ID can name two snapshots,
and a call acts on the first ([question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose), [question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check)).** **Outside a
Kubernetes cluster, where the plugin has no lookup of its nodes,
ControllerPublishVolume does not check its node ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)).** **A repeated
CreateVolume grows a volume of its source that is smaller than required,
where a request for another size should answer AlreadyExists
([question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size)).** **A volume made from a source and asked to be larger,
whose mount flags hold `ro`, shows its pod the size of its source, since
the stage grows no read-only mount ([question 104](#104-td_plugin_node_read_only_mount_not_grown)).** **A volume of a
single-node mode is published to every pod of its node that shares its claim
([question 85](#85-td_plugin_node_single_node_volume_published_to_every_pod_of_its_node)), and DeleteVolume refuses a volume that has snapshots, where the
specification asks a plugin to treat volumes as independent of their
snapshots.**

**The repair changes `pkg/controller`, the iSCSI driver and the driver code it
shares with the NFS build, `pkg/node`, `app/joviandssplugin` (the failed setup, and the node's flag
`--diskreadtimeout`), `pkg/rest` (its
request timeout, its request log line, the search of the pool's snapshot
list, the read of a target's volumes and of a volume's block size, the calls that set the size of a
volume and of a NAS volume), `pkg/common` (the configuration, the names of volumes and snapshots,
the lists of access modes, and the hash of a target's name), the manifests, `go.mod`, the image's
`iscsiadm` wrapper and the
documentation.** **The repair keeps the structure of the calls, the driver's
interface but for two new methods, the gRPC server of `pkg/pluginserver` but
for how it reports a failed setup, the REST module's contract,
the CSI release, the shipped sidecars while they work, and the NFS build's own
code but for the two new methods of the driver's interface ([question 76](#76-td_plugin_driver_volume_resize_method_added)).** **The repair also removes the code that nothing uses and that
[Dead code](#dead-code) marks as a leftover
([question 29](#29-td_plugin_leftover_unused_code_removed)).**

**The repair takes every finding of the Appendix but seven, which are left for
later: the target that admits any initiator
([security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator)), the missing
panic recovery ([crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery)), the paged read of a snapshot
list that can skip a snapshot
([bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot)), the fix of
the connection reset ([bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request)), the publish to
a second node ([bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok)), the format of a disk after a
read error ([dataloss_plugin_node_stage_formats_disk_after_read_error](#dataloss_plugin_node_stage_formats_disk_after_read_error)), and the publish over
a damaged staging mount ([bug_plugin_node_publish_binds_damaged_staging_mount](#bug_plugin_node_publish_binds_damaged_staging_mount)).** **A cycle at
Debug records the cause of the connection reset.**
For [bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer), the repair puts the cause
in the message and answers Internal in place of Unknown. Mapping the REST
codes to answers by kind of failure is left for later
([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal), kub-testing T18).

**The repair begins by running a real volume in a pod on the current code.**
**Stage 1 of the repair fixes the DeleteSnapshot crash
([crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error)) and
NodeStageVolume's false success
([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored)).** **It also removes the directory
that a failed node publish leaves behind
([bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path),
[question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)).** **It also answers a repeated NodeStageVolume from the mount
of its volume, so that the fix of the false success breaks no repeat
([question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage)), and unmounts a stale mount that no block device is behind
([question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)).** **Until stage 5, a pod does not start again on the node it
ran on, since the unstage leaves its session there ([question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)).**

**New volumes and snapshots take the names of the JovianDSS plugin for Proxmox:
`v_<name>` and `s_<name>`. A name with another character is written as `vh_` or
`sh_`, the sanitized name, a `_` and the base32 of the name (questions
[43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)).** **The hash forms stay: `ss_` for a snapshot and `vs_`
for a volume.** **A snapshot's ID is its name on JovianDSS, with no name of its volume
([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)).** **The plugin no longer reads the volumes and snapshots
named in the forms `vp_`, `vb_`, `sp_` and `sb_`, nor the snapshot IDs of an
earlier release
([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)).** **The name that CreateSnapshot gives a snapshot on JovianDSS has at most
113 characters, and one whose readable name would be longer takes the hash
form
([question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)).** **The pool's name has at most 12 characters. The plugin
checks it at start, and does not start with a longer one
([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)).**

**The manifests set the sidecars' timeout
([bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete)) to
60 s for the attacher and 150 s for the provisioner.**

Rationale: the options differ most in how soon a fault leaves the deployed
plugin. That is how this document reads priorities 1 and 2. No release goes
to users during the implementation, nor right after it ([question 109](#109-td_plugin_no_release_during_or_right_after_implementation)), so the
fixes reach the deployed plugin together. In this option, each fix reaches
the lab's plugin on its own, as soon as its stage is applied, the crash and
the false success first (priorities 1, 2). The fix of the false success leaves a gap that stage 5
closes ([question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)). The test that a fix turns green shows it (priority 5). The
fixes come in small commits that can be reverted alone. They take the
shortest way to the operational stage, which the Problem statement asks for
after a long time without maintenance (priority 7). The REST module keeps its
contract, as in every option (priority 6). The price this document accepts is
that the fixes hold less well over time. Each handler keeps its own checks
and its own switch from REST codes to answers. So a fault of a kind fixed in
one call can come back in another. A REST code added later needs a case in
every switch that can meet it (priorities 1, 2, 3). Only review and
csi-sanity guard against this. A second price comes from questions [7](#7-td_plugin_target_access_per_node_later_record), [8](#8-td_plugin_panic_recovery_later_record), [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later), [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) and [75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later).
Until the work those questions leave is done, these faults stay. A published
target admits any initiator (priority 4). A panic still ends the process
(priority 2). A request
sent soon after a slow publish can be answered "connection reset by peer"
(priority 3). A list of more than 100 snapshots can leave one out
(priority 3). A volume can be published to two nodes at once, and an
unpublish for one of them cuts the other off (priority 1). From questions
[110](#110-td_plugin_node_format_left_to_mount_library_for_now) and [111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later), a disk that holds data can be formatted after a read
error near its end, as today ([risk 23](#risks), priority 1), and the node
checks neither a disk's SCSI ID nor its size. From [question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later), a
publish binds a staging file system that turned read-only by itself, and
a repeat of it answers AlreadyExists ([risk 25](#risks), priority 3).
Nothing guards against them
until then. They are tracked in kub-testing as T14, T15, T19, T20, T21,
T24, T25 and T26. A third price comes from questions
[51](#51-td_plugin_driver_todays_name_forms_no_longer_read), [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id) and [53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check).
The plugin stops serving the volumes and snapshots that an earlier release
named in today's forms. A delete of one answers OK and leaves it on the
appliance, so the answer is a success for a state that does not exist
(priority 1). On a pool that a Proxmox cluster also uses, a call can act on
the wrong one of two snapshots of one name (priority 1). The new names also
change paths that work today (priority 7). The user chose them so that the
plugin names its objects as the Proxmox plugin does
([question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose)). The NFS build's answers change where it
shares the controller's switches and the node's handlers. No NFS cycle shows
that change (priority 5). Nothing guards against it until kub-testing can run
an NFS cycle. A reader who cares more about how long a fix holds than about
how soon it arrives would choose
[aopt_plugin_iscsi_calls_through_one_csi_path](#aopt_plugin_iscsi_calls_through_one_csi_path). A reader who
wants the controller's answers in one place while keeping small commits would
choose
[aopt_plugin_iscsi_repair_in_place_with_one_answer_table](#aopt_plugin_iscsi_repair_in_place_with_one_answer_table).

The decided questions shape the delivery:

- [question 1](#1-td_plugin_priorities_order_as_proposed): the priorities keep the order in which the author proposed them.
- [question 2](#2-td_plugin_scope_every_finding_but_later_work): every finding but those left for later. They were four, three
  after question 54, four again since question 56, and five since question 75.
- [question 3](#3-td_plugin_csi_release_v1_9_0_kept): CSI v1.9.0 is kept.
- [question 4](#4-td_plugin_option_repair_each_call_in_place): each call is repaired where it fails.
- questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects): an ID the plugin cannot have made is answered as an object that does not exist, after the call checks for missing fields.
- [question 6](#6-td_plugin_node_id_is_kubernetes_node_name): the Kubernetes node name stays the node ID.
- questions [7](#7-td_plugin_target_access_per_node_later_record) and [8](#8-td_plugin_panic_recovery_later_record): access to the target and recovery from panics are left to later records.
- [question 9](#9-td_plugin_lock_per_volume_taken): the plugin takes a lock per volume.
- [question 10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later): connections stay kept alive. The reset's cause is recorded at Debug. Its fix is left for later.
- [question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags): the request timeout `idletimeout` defaults to 120 s. The attacher gets a `--timeout` of 60 s, and the provisioner one of 150 s.
- [question 12](#12-td_plugin_failed_setup_ends_process): the process ends when its setup fails.
- [question 13](#13-td_plugin_shared_code_changes_both_builds): both builds change where they share code.
- [question 14](#14-td_plugin_node_iscsi_code_kept): the node keeps its own iSCSI code.
- [question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation): compatibility is shown by csi-sanity, by the end-to-end storage tests of Kubernetes and by a user operating the plugin.
- [question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage): stage 1 fixes the DeleteSnapshot crash.
- [question 17](#17-td_lab_debug_cycle_allowed): a cycle at Debug is allowed.
- [question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal): a REST failure that the specification names no code for is answered Internal, with the cause.
- [question 19](#19-td_plugin_shipped_sidecars_kept): the shipped sidecars stay while they work.
- [question 20](#20-td_plugin_ctrl_publish_node_not_checked): this document adds no check that the node of a publish exists. That check is left for later.
  Question 54 later takes the check in.
- [question 22](#22-td_lab_user_operation_shown_by_sign_off_and_check_after_release): a user's operation is shown by the user's sign-off after using
  the plugin, and by an ongoing check after release, outside Testing.
- [question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok): ControllerUnpublishVolume answers OK to a volume that does
  not exist. CreateSnapshot keeps InvalidArgument for a made-up source, and
  reads its source before its name.
- [question 24](#24-td_plugin_driver_snapshot_id_within_128_bytes): a snapshot ID is never longer than 128 bytes.
  Question 51 later ends the parsing of today's IDs.
- [question 25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok): ControllerUnpublishVolume answers OK to a request without a node
  ID. Question 42 later answers InvalidArgument to one without a volume ID.
- [question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes): each build has its own list of supported access modes.
  So the NFS build goes on accepting ReadWriteMany, while the iSCSI build
  refuses it.
- [question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own): the plugin reads the legacy prefixes `v_` and `s_` as its
  own. So a call on an ID with either prefix asks the appliance.
  Questions 43 and 44 later make them the forms of new names.
- [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool): CreateSnapshot checks the exact name against the pool's
  snapshots with one search. It answers AlreadyExists when another volume
  already has that name.
- [question 29](#29-td_plugin_leftover_unused_code_removed): the leftover code that nothing uses is removed, in a commit of its
  own.
- [question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need): the REST module may gain a call or a parameter that a caller
  needs. The `search` of question 28 is one of them.
- [question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default): ValidateVolumeCapabilities no longer crashes on a capability
  without an access mode. It uses the default volume capability where a
  request gives none, and one csi-sanity test fails as a result.
  Question 89 later keeps the access type of a capability that has no
  access mode.
- [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount): the node manifests mount the kubelet's directory into the node
  container, so that a staged mount is on the host. NodePublishVolume checks
  that the staging path is a mount.
- [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths): the node manifests carry the path of the host's `iscsiadm` as a
  variable. Without it, the image's wrapper tries the usual paths. Where it
  finds no `iscsiadm`, NodeStageVolume fails.
- [question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later): the plugin keeps reading the snapshot lists page by page. A read
  that skips no snapshot is left for later.
  Question 56 later counts the skip as a finding left for later.
- [question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here): five smaller faults that earlier reviews found are fixed too.
- [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage): stage 1 also removes the directory that a failed node publish
  leaves behind.
- [question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept): the answer that replaced question 25 has a name and a number of its
  own, question 42. Question 25 keeps its name and its first answer.
- [question 38](#38-td_plugin_dev_example_claim_changed_to_read_write_once): the dev example asks for ReadWriteOnce.
- [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused): a request whose snapshot name would be too long for JovianDSS
  answers InvalidArgument. After question 47 that holds for a clone only.
  Question 90 later names a clone's intermediate snapshot so that no clone
  is refused.
- [question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument): an ID with a known prefix and bad content behind it is answered
  InvalidArgument, with no request to JovianDSS.
- [question 41](#41-td_docs_dead_code_list_holds_other_unused_items): Dead code also lists the other items that nothing uses.
- [question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument): ControllerUnpublishVolume answers InvalidArgument to a
  request without a volume ID and OK to one without a node ID. Both answers
  are as today.
- [question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names): new snapshots take the names of the Proxmox plugin's format,
  `s_` and `sh_`. The hash forms `ss_` and `vs_` stay. Question 51 later ends
  the reading of `sp_` and `sb_`.
- [question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names): new volumes take the same format, `v_` and `vh_`, and a volume's name has
  fewer than 131 characters. Question 48 later holds a new name to 128.
- [question 45](#45-td_plugin_driver_snapshot_id_takes_proxmox_forms_else_sj_hash): set aside. The author misread the answer, and questions 49 and 50 hold
  what the user decided.
- [question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose): the plugin does not tell its volumes and snapshots from those of a
  Proxmox cluster. The same names are the goal.
- [question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form): a snapshot whose readable name would be too long for JovianDSS takes
  the hash form `ss_`. Question 55 later sets the length at 113 characters.
- [question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes): a new volume's name has at most 128 characters, so that its ID stays
  within CSI's limit.
- [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name): a snapshot's ID is its name on JovianDSS, and holds no name of its
  volume. A call finds that volume by a search of the pool's snapshots.
- [question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot): the forms `se_`, `shv_` and `sj_` name the clones made to attach a
  snapshot. The plugin makes none.
- [question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read): today's format is deprecated. The plugin no longer reads the forms
  `vp_`, `vb_`, `sp_` and `sb_`, nor a snapshot ID of an earlier release.
- [question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id): an ID of an earlier release with a prefix the plugin no longer reads is
  answered as any ID the plugin cannot have made. The plugin keeps no
  backward compatibility with today's format.
- [question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check): no call handles two snapshots of one name. The plugin keeps each
  name single in the pool by the check of question 28.
- [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes): ControllerPublishVolume looks its node up among the cluster's Node
  objects, and answers NotFound when there is none.
- [question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form): the name that CreateSnapshot gives a snapshot has at most 113 characters. A
  longer readable name takes the hash form on every volume, so one CSI name
  gives one name.
- [question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding): the snapshot that a paged list can skip is a finding of the Appendix,
  left for later. Its fix compares the entries it has read with `results`.
  Question 71 later keeps that comparison out of this document.
- [question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start): the pool's name has at most 12 characters. The plugin checks it at
  start, and fails with a longer one.
- [question 58](#58-td_plugin_example_configurations_set_idletimeout_120s): the shipped example configurations set `idletimeout` to 120 s.
- [question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source): ListVolumes reports the real source of a volume: its snapshot, or the volume it
  was cloned from.
- [question 60](#60-td_plugin_node_every_command_stops_with_its_call): the node stops every command with its call.
- [question 61](#61-td_plugin_node_unstage_finds_target_by_hash_of_volume_id): NodeUnstageVolume finds its target by the hash of the volume ID.
- [question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only): DeleteSnapshot deletes the attach clones `se_`, `shv_` and `sj_` with their
  snapshot. Any other clone keeps the snapshot, and the call answers FailedPrecondition.
  Question 70 later deletes the attach clones first, even when another clone
  keeps the snapshot.
- [question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib): a volume made without a size has 1 GiB.
- [question 64](#64-td_plugin_driver_repeated_clone_replaces_leftover_snapshot): a repeated clone replaces the intermediate snapshot that its first try left.
- [question 65](#65-td_docs_stages_after_first_keep_drafted_order): the stages after stage 1 keep the order of the draft.
- [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero): a volume made from a source is grown to the size asked for. No reply of the
  iSCSI build gives a volume a capacity of 0.
- [question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call): the waits for a new target and for its device last as long as their call.
- [question 68](#68-td_plugin_node_shipped_manifests_set_talos_iscsiadm_path): the shipped node manifests set `ISCSIADM_HOST_PATH` to the path on Talos.
- [question 69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only): the NFS build reads the new name format only, as the iSCSI build does.
- [question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails): DeleteSnapshot deletes the attach clones first, and fails when another clone
  keeps the snapshot.
- [question 71](#71-td_plugin_driver_no_check_for_lost_snapshot_in_paged_list): this document adds no check for a snapshot that a paged list loses.
- [question 72](#72-td_plugin_smaller_fixes_accepted_as_drafted): the twelve smaller fixes stand as the draft has them.
- [question 73](#73-td_plugin_waits_without_call_deadline_last_60_seconds): a call that carries no deadline waits 60 seconds at most for its target or its device.
- [question 74](#74-td_plugin_ctrl_volume_that_fails_to_grow_deleted_and_error_answered): a new volume that CreateVolume cannot grow is deleted, and the call answers the error.
- [question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later): a publish to a second node is left for later, with the later record on target access (kub-testing T21).
- [question 76](#76-td_plugin_driver_volume_resize_method_added): the driver gains a method that sets a volume's size, and CreateVolume grows a volume made from a source with it.
- [question 77](#77-td_plugin_node_stage_discovery_dropped): NodeStageVolume runs no discovery. What changes lists the commands that a stage and an unstage run.
- [question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists): a repeated NodeStageVolume or NodePublishVolume that differs from what is mounted answers AlreadyExists, unless it differs only in what the node does not compare: the mount flags of a stage, and anything but read-only for a publish.
- [question 79](#79-td_plugin_driver_plain_name_takes_proxmox_plugin_test): a name is plain by the Proxmox plugin's test, which takes the letters of any script. Question 80 later sets this aside.
- [question 80](#80-td_plugin_driver_plain_name_ascii_only): a name is plain when it holds only ASCII letters and digits, `_` and `-`, and is sanitized as in the Proxmox plugin.
- [question 81](#81-td_plugin_node_stage_grows_file_system_to_device): NodeStageVolume grows a file system that is smaller than its device, so that a volume made from a source shows its size.
- [question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first): DeleteVolume removes the intermediate snapshots before it answers FailedPrecondition; that alters the volume in no way.
- [question 83](#83-td_plugin_ctrl_create_snapshot_locks_its_name): CreateSnapshot also locks the snapshot's name, so two creates of one name at once make one snapshot.
- [question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode): ControllerPublishVolume, NodeStageVolume and NodePublishVolume check the access mode against the build's list too.
- [question 85](#85-td_plugin_node_single_node_volume_published_to_every_pod_of_its_node): a volume of a single-node mode is published to every pod on its node that shares its claim.
- [question 86](#86-td_plugin_driver_sanitized_name_read_only_with_its_exact_base32): a name in the form `vh_` or `sh_` is read only when its base32 is exactly the base32 of the name it gives. Any other answers InvalidArgument.
- [question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok): a ControllerPublishVolume repeated for a volume that is attached already answers OK with the same context, whichever refusal JovianDSS gives the repeated attach. With the other `readonly` flag it answers AlreadyExists.
- [question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range): in the iSCSI build, CreateVolume answers OutOfRange to a volume that is made from a source and asked to be larger, when a capability of the request is SINGLE_NODE_READER_ONLY. A comment in the code gives the reason.
- [question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type): ValidateVolumeCapabilities fills in only a missing access mode, and keeps the access type. So a block capability is not confirmed. Block is left for later (kub-testing T22).
- [question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long): no clone is refused for the length of its names. Its intermediate snapshot takes the new volume's name while the full name fits, and otherwise `vs_` and the SHA-256 of the new volume's CSI name.
- [question 91](#91-td_plugin_ctrl_intermediate_snapshot_without_clone_removed_no_alteration): removing an intermediate snapshot that has no clone does not alter its volume. Such a snapshot serves only to make a clone, and is removed once no clone uses it.
- [question 92](#92-td_plugin_csi_snapshotter_timeout_left_to_later_record): this document sets no timeout for csi-snapshotter. A later record sets it (kub-testing T23).
- [question 93](#93-td_plugin_ctrl_volume_with_clone_or_snapshot_not_deleted): DeleteVolume deletes no volume that has a clone or a snapshot, as the Proxmox plugin does, and answers FailedPrecondition. Neither plugin promotes a clone, so the snapshot list never points a call to the wrong volume.
- [question 94](#94-td_plugin_ctrl_get_capacity_of_unsupported_capability_answers_zero): GetCapacity answers OK with an available capacity of 0 for a capability the build does not support.
- [question 95](#95-td_plugin_sidecar_timeouts_of_question_11_kept): the attacher keeps 60 s and the provisioner 150 s, as question 11 sets them. The items state that a call ends only when its slowest REST request ends.
- [question 96](#96-td_docs_architecture_notes_committed_before_stage_7): the user commits the notes of `docs/architecture/` before stage 7, which corrects two of them and says in their README which still describe `11ffbfd`.
- [question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone): DeleteVolume of a clone also deletes the intermediate snapshot the clone was made from, as the Proxmox plugin does.
- [question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib): CreateVolume rounds a volume's size up to whole MiB, so that JovianDSS, which rounds down to whole blocks, makes no volume smaller than its claim. Question 105 later rounds to the configured block size.
- [question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size): a repeated CreateVolume grows a volume made from the source it names that is still smaller than asked, and answers OK.
- [question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage): from stage 1 on, NodeStageVolume starts by checking whether its staging path holds its volume mounted already, and answers OK with no command run. Question 103 later unmounts a mount whose device is gone, and stages again.
- [question 101](#101-td_lab_plugin_works_on_pool_of_its_own): the lab works on `Pool-3`, a pool of its own, so that no volume of a Proxmox cluster is listed or deleted there.
- [question 102](#102-td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented): a snapshot reports its volume's size, as today. The guides say to ask for sizes that the block size divides, since a restore of a snapshot of a decimal-sized claim needs a larger claim.
- [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device): a mount at the staging path with no block device behind it is the volume's stale mount; NodeStageVolume unmounts it and stages again, from stage 5 on for `xfs` and for a session that came back. A mount of another device that exists answers AlreadyExists, and so does a mount of major 0, as of btrfs, that is not the volume's.
- [question 104](#104-td_plugin_node_read_only_mount_not_grown): the stage grows no read-only mount, by the access mode or by the mount flag `ro`; a volume larger than its source whose mount flags hold `ro` is made, and its pod sees the size of its source.
- [question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size): the iSCSI build gains the setting `blocksize`, 64 KiB by default, sends it with every volume create, and rounds a volume's size up to whole blocks of it, or, when a volume made from a source grows, of the source's own block.
- [question 106](#106-td_plugin_node_xfs_mounted_with_nouuid): the node mounts an XFS file system with `nouuid`, so that a clone or a restore stages beside its source, and a stale mount's volume stages again.
- [question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5): stage 1 keeps counting a login refused for a session that exists as a failure. Until stage 5 logs out at unstage, a pod that starts again on its node is not staged there; the gap is accepted, since every stage is tested once it is applied.
- [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5): the node waits for the disk, and checks that it reads before the format, from stage 5 on; until then the window of a format stays on the lab.
- [question 109](#109-td_plugin_no_release_during_or_right_after_implementation): no release goes to users while the stages are implemented, nor right after; the gaps between the stages stay on the lab.
- [question 110](#110-td_plugin_node_format_left_to_mount_library_for_now): the mount library keeps deciding whether a disk is formatted, after the node's checks; a format after a read error is risk 23, and the node's own decision is left for later (kub-testing T25).
- [question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later): the node's check of a disk's SCSI ID and size is left for later; the later work checks the SCSI ID as the JovianDSS plugin for Proxmox does (kub-testing T24).
- [question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later): the publish's check of a staging mount that is corrupted, or turned read-only by itself, is left for later (kub-testing T26), with risk 25.
- [question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag): one wait context, the call's or one of 60 seconds, bounds the wait for the device and the read of its first 4 KiB; the read also stops being waited for after the node's flag `--diskreadtimeout`, 60 seconds by default.
- [question 114](#114-td_plugin_node_capability_without_access_mode_answers_invalid_argument): NodeStageVolume and NodePublishVolume answer InvalidArgument to a capability without an access mode, before the check of support.
- [question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool): ListSnapshots lists every snapshot of the pool on a volume of the build's kind; one that the plugin did not name has the ID `<volume>@<snapshot>`, or `sx_` and a hash.

## What changes
[What_changes](#what-changes)

Deliver the work as one series of commits, in seven stages. Before the first
commit, run a real volume in a pod on the current code ([Testing](#testing) step 14), so
that what ADR 0002 left on the node is on record. Stage 1 makes the three
urgent fixes, and csi-sanity's node preset runs from it on. Stage 2 removes
the leftovers while their diffs still apply. Stage 3 changes the names and
the IDs. Keep its commits together: a release cut later holds all of them
or none, since the lookup of a snapshot rests on the search of the pool,
and a release with only some of them strands what it made ([risk 10](#risks)). Stages 4 and 5 repair the controller and the node,
one finding or one call to a commit. Stage 6 sets the timeouts and the
manifests. Stage 7 writes the documents. No release goes to users while
the stages are implemented, nor right after them ([question 109](#109-td_plugin_no_release_during_or_right_after_implementation)).

Stages 1, 5 and 6 serve the operational stage. Stages 3 and 4 serve
compatibility with CSI v1.9.0. Stages 2 and 7 serve neither goal alone
([Options considered](#options-considered)). Make each commit build on its
own in both builds, with nothing new from `go vet`. Each item ends with what
must hold once it is done, and names the Testing step that shows it on the
lab, where the lab has one. The unit tests of an item are written with it. Stage 1 is decided
([question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage), [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)), and [question 65](#65-td_docs_stages_after_first_keep_drafted_order) confirms the order of the stages after
it.

The code of four parts is written out under [Code segments](#code-segments):
a name from a CSI name, an ID from a request, a snapshot from its ID, and the
node of a publish. Each item but the leftovers and the documents also has a
diff there, under its name, made against `03fc012`.

### Stage 1: the urgent fixes
[Stage_1_the_urgent_fixes](#stage-1-the-urgent-fixes)

Three fixes that the rest waits for: a crash on every snapshot delete, a stage that answers success with nothing mounted, and the directory that stops csi-sanity's node preset. The stage also answers a repeat from the mount of its volume, so that its fix breaks no repeat ([question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage)), and unmounts a stale mount ([question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)). Until stage 5 the stage of a volume whose session an unstage left on the node answers Internal ([question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)).

#### impl_plugin_driver_delete_snapshot_checks_error_before_its_code

**Check the error of a snapshot delete before reading its code**
([crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error); [question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage)).
In `DeleteSnapshot` of the iSCSI driver (`pkg/driver/iscsi_driver.go:517-524`),
return at once when the delete returns no error. Read the code of the error
only after that. Why: a delete that succeeds returns no error, and reading
its code crashes the controller. What must hold: DeleteSnapshot of a snapshot
without clones answers OK, the snapshot is gone, and the controller keeps
running ([Testing](#testing) step 1).

[rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_stage_fails_when_no_address_logs_in

**Fail NodeStageVolume when no address of the target logs in**
([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored); questions [33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths), [36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage) and [100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage)).
Today `ISCSiStageVolume` (`pkg/node/iscsi_stage.go:81-122`) goes on to the
next address when the discovery, the node record or the login of one fails,
and returns success when no address is left (`:122`). Drop the discovery
command (`:85`) ([question 77](#77-td_plugin_node_stage_discovery_dropped)). Keep the error of each address that
fails. When the loop ends without a mount, return Internal with the last
command that failed and its output. Leave no path out of the function that
answers success without a mount. An `iscsiadm` that cannot be run at all
fails the same way. After this item the stage does these steps:

1. Read the publish context: the addresses `addrs`, the `port`, 3260 when
   it has none, the target's `iqn`, and the `lun`, 0 when it has none. A
   context without addresses or without an IQN answers InvalidArgument, as
   today (`:46-79`).
2. NodeStageVolume asks `mount.PathExists` of the staging path before
   step 1, and answers Internal on its error (`pkg/node/nodeplugin.go:118-122`).
   A stale XFS mount answers that check with an I/O error. In the iSCSI
   build, take an error that `mount.IsCorruptedMnt` recognises as a path
   that exists, so that this step sees the stale mount. The NFS build's
   stage runs the same check, and is left as it is
   ([Future work: the NFS build](#future-work-the-nfs-build)). NodeStageVolume passes to
   `ISCSiStageVolume` whether it found the path corrupted, and this step asks
   `PathExists` again at each later look at the path. When the staging path is a mount
   already, by an entry of `/proc/self/mountinfo` at that path and not by
   `IsMountPoint`, find whether it holds this volume, and run no command. Read the major and minor numbers of the mount
   from `/proc/self/mountinfo` (the mount library's `ParseMountInfo`,
   k8s.io/mount-utils v0.30.0, `mount_helper_unix.go:96`). Where mounts are
   stacked at the path, as today's code can leave them, take the last entry,
   the one on top. Compare them with
   the `st_rdev` of the device that
   `/host/dev/disk/by-path/ip-<portal>-iscsi-<iqn>-lun-<lun>` points to, for
   each address of the context; that link exists only while the volume is
   attached. The link's own `st_dev` is that of devtmpfs, and never matches.
   A file system whose mount shows no block device, major 0, is compared by
   the mount's source instead: the device name the link resolves to. When
   one matches, answer OK, unless `PathExists` found the mount corrupted:
   then answer Internal, and name the mount and its error, since
   [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device) unmounts only a mount with no block device behind it.
   So does a match whose file system turned read-only by itself: its
   mountinfo entry reads `rw` in its mount options and `ro` in its super
   options. An ext4 that met I/O errors remounts itself so, and still
   answers `stat`; the kernel sets the read-only flag on the superblock
   alone (the kernel as known, not checked). A mount made read-only by its
   flags or its access mode reads `ro` in its mount options, and is not
   taken for damaged. Stage 5 keeps this answer, before its comparison.
   A mount of major 0 is never taken as stale: when
   its source is not the volume's device, answer AlreadyExists. When none
   matches, look whether a block device is still behind the mount:
   `/host/sys/dev/block/<major>:<minor>`, the host's sysfs, exists for each
   block device there is. When none is, the mount is the volume's own stale
   one: its session was logged out while it was mounted, or came back under
   another device. Unmount it with the mounter's `Unmount`, without asking
   `IsMountPoint` again: today's `UmountVolume` (`pkg/node/host.go:217-220`)
   ignores an error of that check, which a stale mount answers. When the
   unmount fails, answer Internal with its output. Then look at
   the staging path again from the start of this step, until it holds the
   volume's mount, another device's, or none. Each look unmounts at most one
   mount, so the step looks at most once more than the entries the path held
   at its start; past that, it answers Internal and names the path, since
   another call has mounted there meanwhile. With none, go on with step 3
   ([question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)). A session that came back under another device
   logs in again only from stage 5 on, which takes exit status 15 as
   success; until then such a stage answers Internal. A stale mount of the
   type `xfs` stages again only from stage 5 on, which mounts it with
   `nouuid` while a pod still holds the old one ([question 106](#106-td_plugin_node_xfs_mounted_with_nouuid)).
   When a block device is still behind the mount, answer AlreadyExists, and
   name it. Today a stage sent again after
   one that succeeded answers OK only because a login refused for an
   existing session is passed over ([question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage)). Until stage 5, the
   unstage leaves the session logged in, so a stage of the same volume on
   the same node after its unstage finds no mount, has its login refused
   with exit status 15, and answers Internal, as do its retries. That gap
   is accepted ([question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)); stage 5 closes it.
3. For each address, with the portal `<address>:<port>`:
   1. make the node record:
      `iscsiadm -m node -p <portal> -T <iqn> -o new`. When this fails, go
      on to the next address;
   2. log in: `iscsiadm -m node -p <portal> -T <iqn> --login`. When the
      login fails, delete the node record
      (`iscsiadm -m node -p <portal> -T <iqn> -o delete`), and go on to the
      next address, as today;
   3. format the device
      `/host/dev/disk/by-path/ip-<portal>-iscsi-<iqn>-lun-<lun>` where it
      holds no file system, and mount it at the staging path
      (`pkg/node/host.go:90-125`). Until stage 5 the stage does not wait
      for the device, so it can format a disk that appears between the
      check of its file system and the format ([question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5)); that stays
      on the lab ([question 109](#109-td_plugin_no_release_during_or_right_after_implementation)). When that fails, log out
      (`iscsiadm -m node -p <portal> -T <iqn> --logout`), delete the node
      record and answer Internal, as today (`:111-118`). When it succeeds,
      answer OK.
4. When no address is left, answer Internal with the last command that
   failed and its output.

[impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts) changes steps 2, 3.1 and 3.2 and the mount, and adds the wait for the device, its check before a format, and the grow, in stage 5. Why: the
pod of a volume that was not staged writes to the node's own disk. What
must hold: no discovery command runs; when the node record or the login
fails for every address, NodeStageVolume answers an error that names the
command, and the staging path holds no mount; a stage sent again after one
that succeeded answers OK and runs no `iscsiadm` command ([Testing](#testing)
steps 14, 15 and 23); a staging path that holds a mount whose device is
gone is unmounted and staged again ([Testing](#testing) step 30), from stage 5 on
for the type `xfs`, and for a session that came back under another device,
which the unit tests of stage 5 show; one that holds another device that
exists, or a mount of major 0 that is not the volume's, answers
AlreadyExists, which the item's unit tests show, as they show the Internal of a corrupted mount of the volume's own device, of a file system turned read-only by itself, and of a failed unmount; a volume staged again on
a node after its unstage is staged from stage 5 on ([Testing](#testing) step 31).

[rule_csi_call_not_completed_answers_an_error](#rule_csi_call_not_completed_answers_an_error) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_publish_checks_before_it_makes_the_target_path

**Check a node publish before making its target path**
([bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path); [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)).
In `NodePublishVolume` (`pkg/node/nodeplugin.go:181-205`), check the volume
ID, the target path and the capability first, and answer InvalidArgument
when one is missing. Check the staging path next, and answer
FailedPrecondition when it is missing. The specification gives that code to
a plugin that stages volumes and gets no staging path
([NodePublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodepublishvolume-errors),
"Staging target path not set"). The capability comes first because
csi-sanity's test of a publish without a capability sends no staging path
either, and expects InvalidArgument (csi-test v5.6.0,
`pkg/sanity/node.go:409-419`). Create the target path only after these
checks. When the bind mount then fails, remove the path if this call
created it.
Why: a failed publish leaves `…/mount/target` behind, and 22 tests of the
node preset fail on it. What must hold: a NodePublishVolume that fails leaves
no directory, and the node preset runs to its end ([Testing](#testing) step 8).

[rule_csi_unpublish_removes_what_publish_created](#rule_csi_unpublish_removes_what_publish_created) is the rule it meets. Its diff is under [Code segments](#code-segments).

### Stage 2: the leftovers
[Stage_2_the_leftovers](#stage-2-the-leftovers)

One commit, placed here so that its diffs meet the code they were made against.

#### impl_plugin_leftover_code_removed

**Remove the code that nothing uses** (questions [29](#29-td_plugin_leftover_unused_code_removed) and [41](#41-td_docs_dead_code_list_holds_other_unused_items)).
Apply the 15 diffs of [Dead code](#dead-code) in one commit. They take out
163 lines in seven files, and every item marked *a leftover*. Leave the items
marked *used by the repair* and *for later work*. The diffs are made against
`03fc012`, and were built only merged with the diffs of the items
(`review/2026-11-30-adr-0003-readiness-review-6.md`), so build both builds, run `go vet` and
`gofmt`, and run the unit tests before the commit. Why here: stage 1 leaves
the lines of the diffs alone, and the later stages do not. What must hold:
both builds compile, the unit tests pass, and no call answers differently.

It closes no finding of its own.

### Stage 3: names and IDs
[Stage_3_names_and_IDs](#stage-3-names-and-ids)

The new format of names, the snapshot ID that is a name, the search of the pool for a snapshot and the name check that uses it, the one order in which an ID is read, the name of a clone's intermediate snapshot, and the limit of the pool's name. These commits stay together: a release holds all of them or none.

#### impl_plugin_driver_names_in_the_proxmox_format

**Build and read names in one format**
([bug_plugin_driver_plain_name_read_back_drops_underscores](#bug_plugin_driver_plain_name_read_back_drops_underscores),
[bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit);
questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names), [48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes), [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)).
Rewrite `NewVolumeDescFromName` and `NewVolumeDescFromVDS`
(`pkg/driver/lunid.go:56-92`, `:112-150`), and `NewSnapshotDescFromName` and
`parseSDS` (`pkg/driver/snapid.go:30-61`, `:64-98`), as the segment
[A name from a CSI name](#code-segments) sets out. Put the code of the
segment into the new file `pkg/common/names.go`, beside the base32 it
uses, and export its names. The driver then calls it from its own
package, and so can any other.

To build a name: for a CSI name of letters, digits, `_` and `-`, write
`v_<name>` or `s_<name>`. For any other name, write `vh_` or `sh_`, then the
sanitized name, a `_` and the base32 of the name. Use the plugin's own
base32, `JBase32FromStr` (`pkg/common/common.go:195`), which writes its
padding as `-`. When the result has more than 128 characters for a volume,
or more than 113 for a snapshot, write `vs_` or `ss_` and the SHA-256 of the
CSI name in upper-case hexadecimal, as today.

Take a name as plain when it holds only ASCII letters and digits, `_` and
`-`: `^[A-Za-z0-9_-]+$` ([question 80](#80-td_plugin_driver_plain_name_ascii_only)). Sanitize a name with the Proxmox plugin's
`[^A-Za-z0-9_-]`, which writes `_` for each other character. The Proxmox
plugin's own test, `^[-\w]+$` (JovianDSS-Proxmox,
`jdssc/jdssc/jovian_common/jdss_common.py:25`), takes the letters and the
digits of any script in Python, until it is compiled with `re.ASCII`. Its
`$` also matches before a final line break. Until then, a name with a
letter or a digit outside ASCII, or one that ends in a line break, is
written `vh_` or `sh_` here, and `v_` or `s_` by the Proxmox plugin, which
JovianDSS refuses ([risk 19](#risks)).

To read a name: behind `v_` or `s_`, take the rest as the CSI name, with its
underscores. Behind `vh_` or `sh_`, decode the part after the last `_`, and
check that it sanitizes to the part before it and encodes back to the same
base32. The decoder ignores the last unused bits, and takes `=` and line
breaks, so a part that decodes to a name without being its base32 is a bad
form ([question 86](#86-td_plugin_driver_sanitized_name_read_only_with_its_exact_base32)). Behind `vs_` or `ss_`, expect
64 hexadecimal digits, and take no CSI name. Read no other prefix, and no
name of more than 128 characters. Both builds share this code, so the NFS
build writes and reads the same format ([question 69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only)).

An empty CSI name gives `vh__` or `sh__`, which reads back as no name. No
call builds one: each answers InvalidArgument to an empty name first.

In the same commit, set the static volume of the three examples,
`volumeHandle: vp_pv-test` in `deploy/example/pv-test.yaml:17`,
`deploy/dev/pv-test.yaml:17` and `deploy/example/nfs/pv-test.yaml:17`, to
`v_pv-test`. No call reads `vp_` after this commit: such a volume would be
answered as one with a made-up ID, so ControllerPublishVolume would answer
NotFound and DeleteVolume OK, and leave the zvol. The NFS build shares the
controller. Stage 7 rewrites the guides that tell a user to name a volume
`vp_`.

What must hold: every CSI name of 1 to 128 bytes gives a name that reads
back as that CSI name, or a hash form; `vp_`, `vb_`, `sp_` and `sb_` are
read by no call, and no example names a volume in those forms ([Testing](#testing) steps 20 and 25).

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_driver_snapshot_id_is_its_name

**Make a snapshot's ID its name on JovianDSS, and list every snapshot**
([bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes),
[crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty),
[bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin](#bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin); [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), [question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)).
Build the ID as the name alone in `NewSnapshotDescFromName`, and in
`NewSnapshotDescFromSDS` (`pkg/driver/snapid.go:100-114`), which builds it
today's way as well (`:109-111`). `NewSnapshotDescFromSDS` makes the
descriptor of every snapshot that the plugin reads back from JovianDSS: the
entries of ListSnapshots (`pkg/controller/listers.go:59`, `:89`, `:126`,
`:150`), the source of a listed volume (`:196`, `:242`), the source that
`VolumeComply` compares with a repeated request
(`pkg/controller/controllerplugin.go:477-481`), and the filter of the
snapshot lists (`pkg/driver/lists.go:48`). Read an ID in
`NewSnapshotDescFromCSIID` (`pkg/driver/snapid.go:118-147`) as a name,
through [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order). A descriptor made
from an ID has no volume until
[impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool) gives it one.
Make `Name`, `SDS` and `CSIID` (`:153-172`) return a value in every case.
Where the CSI name is not known, as for a hash form, `Name` returns the name
on JovianDSS, as a volume's descriptor does already. Why: today the ID can
reach 416 characters, and the accessors panic on a descriptor without a
name. A snapshot read back with an ID of today's form would also fail the
comparison of `VolumeComply`, and every repeated restore would answer
AlreadyExists.

List every snapshot of the pool whose volume is of the build's kind,
whatever its name and its volume's name ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). Take
`ownSnapshotName` and `ownSnapshotNames` (`pkg/driver/lists.go:46-64`) out
of the filters of `ListAllSnapshots` and `ListVolumeSnapshots`
(`pkg/driver/iscsi_driver.go:373`, `:399`; `pkg/driver/nfs_driver.go:453`,
`:480`), and keep the check of the volume's kind. Give the driver one
constructor of a snapshot's descriptor from names that the plugin need not
read, `NewSnapshotDescOfNames(volume, name)`, with a descriptor of its
volume that holds the volume's name alone. Its `CSIID` is `SnapshotID` of
the segment [A snapshot from its ID](#code-segments), which gives a snapshot the plugin named,
on a volume it named, its name, as above. Any other snapshot takes
`<volume>@<snapshot>`, ZFS's own notation, which neither name can hold, or
`sx_` and the SHA-256 of that when it passes 128 bytes. Build the entries
of ListSnapshots (`pkg/controller/listers.go:59`, `:89`, `:126`, `:150`)
through that constructor, and give each the source volume ID that
`SourceVolumeID` gives: the volume's name, or `vx_` and its SHA-256 for a
name of more than 128 bytes or of that form. `ListVolumeSnapshots` keeps
its signature and takes such a descriptor of its volume.

What must hold: every snapshot ID the plugin answers for a snapshot it
named, on a volume it named, is the snapshot's name, in CreateSnapshot and
in ListSnapshots alike; ListSnapshots lists every snapshot of the pool on a
volume of the build's kind, each under one ID of at most 128 bytes that
the other calls read; no accessor of a descriptor panics ([Testing](#testing) steps 2, 4, 20 and 25).

[rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status), [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit), [rule_csi_list_snapshots_returns_every_snapshot](#rule_csi_list_snapshots_returns_every_snapshot) and [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_rest_pool_snapshots_searched_by_name

**Give the REST module the search of the pool's snapshots**
(questions [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) and [30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)). Add a call that sends `search=<name>` and
`per_page=0` to the list of a pool's snapshots, beside `GetSnapshotsEntries`
(`pkg/rest/entrielisters.go:51`). Send it to `pools/<pool>/snapshots`, the
path of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool). That list holds the entries of `GetSnapshotsEntries`,
and the recordings answer a missing pool on it as on that call's path
(jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET-scenarios.json`).
So give it that call's table of errors. Return the entries as that call
does. Add
nothing else to the module. Why: JovianDSS has no route to one snapshot by
its name, and one reply with `per_page=0` holds each match once. What must
hold: the request log line shows the `search` that was sent
([Testing](#testing) step 22).

It closes no finding of its own. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_snapshot_found_by_search_of_the_pool

**Find a snapshot and its volume by the snapshot's name**
(questions [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), [53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check) and [115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). Add one function to the driver, as the
segment [A snapshot from its ID](#code-segments) sets out. The driver's
interface gains this method and `ResizeVolume` of
[impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size), and its other methods keep their
signatures. The function sends the
search of [impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name), and
returns the first entry whose parent is of the build's own kind, a zvol in
the iSCSI build, a NAS volume in the NFS build, and that the caller's test
takes, with the name of its volume. The calls look for the snapshot whose
ID, as `SnapshotID` gives it, is the ID asked for (`SnapshotByID`). They
search for the ID itself in the name form, for the part behind the `@` in
the form `<volume>@<snapshot>`, and for nothing in the form `sx_`, which
reads every snapshot of the pool in the same one reply. ListSnapshots
finds the volume of a source volume ID `vx_` the same way
(`VolumeOfSourceID`). Call it
from DeleteSnapshot, from ListSnapshots with a snapshot ID, and from
CreateVolume with a snapshot as its source, before each acts. When it finds
nothing, DeleteSnapshot answers OK, ListSnapshots an empty list, and
CreateVolume NotFound. A snapshot of the name asked for on a volume whose
name the plugin does not read has the ID `<volume>@<snapshot>`, and so is
not the one asked for ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). CreateSnapshot looks for the
ID it would answer, so such a snapshot does not stop it. What must hold: each of the three calls
sends one search, and then addresses the snapshot under the volume the
search gave ([Testing](#testing) steps 2, 22 and 25).

It closes no finding of its own. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_create_snapshot_checks_name_in_pool

**Refuse a snapshot name that another volume has**
([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok),
[crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty), for an empty name;
questions [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) and [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)). In `CreateSnapshot`
(`pkg/controller/controllerplugin.go:675-712`), read the source volume ID
first, then answer InvalidArgument to a missing name. Build the name on
JovianDSS and look for it with
[impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool). When a snapshot
of another volume has it, answer AlreadyExists and make nothing. When the
source volume has it, answer with that snapshot. Otherwise make the
snapshot. What must hold: [Testing](#testing) step 22.

[rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists](#rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists), [rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status) and [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_ids_read_in_one_order

**Read every ID in one order**
([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument),
[bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser);
[bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked), for the missing node ID;
questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok), [40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument), [42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument) and [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)).
Give every call one function, `readID`, for a volume ID and a snapshot ID
alike, through `NewVolumeDescFromCSIID` and `NewSnapshotDescFromCSIID`, as
the segment [An ID from a request](#code-segments) sets out, and the snapshot IDs of
the forms `<volume>@<snapshot>` and `sx_` through `ReadSnapshotID` of the
segment [A snapshot from its ID](#code-segments). Send DeleteVolume
and the source of CreateVolume through it as well
(`pkg/controller/controllerplugin.go:373`, `:584`). The order of a call's
checks:

1. A required field that is missing answers InvalidArgument: the ID, the
   node ID of a publish, the capability of a CreateVolume or a publish or
   its access type, the name of a create. ValidateVolumeCapabilities checks the default
   capability in place of a missing one ([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)) from stage 4 on,
   with [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build). Until then it keeps
   answering InvalidArgument to a request without capabilities, after it
   has read the ID and found the volume, as today: a made-up ID without
   capabilities answers NotFound. The order of this list holds for the
   call from stage 4 on.
   ControllerUnpublishVolume needs its volume ID and no node ID.
2. An ID whose prefix the plugin does not read is one it cannot have made.
   DeleteVolume, DeleteSnapshot and ControllerUnpublishVolume answer OK and
   log a Warn line that names the ID. ValidateVolumeCapabilities,
   ControllerPublishVolume and CreateVolume with such a source answer
   NotFound. ListSnapshots answers an empty list. CreateSnapshot answers
   InvalidArgument. A snapshot ID with an `@` is one the plugin cannot have
   made when a part is empty, `.` or `..`, or holds `/` or `@`, or when
   `SnapshotID` would give its two names another ID, such as `v_a@s_b`
   ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). ListSnapshots reads its source volume ID as the
   name of any volume, or as `vx_` and a hash, since it lists the
   snapshots of volumes the plugin did not name; one with `/` or `@`, or
   longer than 128 bytes, answers an empty list. A name that no volume has
   answers an empty list as well, after the request for its snapshots.
3. An ID with a prefix the plugin reads, and a rest that does not fit that
   prefix or more than 128 bytes in all, answers InvalidArgument. So does
   a snapshot ID `sx_` whose rest is not 64 hexadecimal digits in upper
   case. The source volume ID of ListSnapshots is not read this way: it is
   any name (step 2).

Send the appliance no request in the last two cases, but for a source
volume ID of ListSnapshots that may name a volume.

Once every ID is read through `CSINameOf`, nothing but a test reads
`checkApplianceName`, `applianceNameRegexp` and `maxApplianceName`
(`pkg/driver/lunid.go:165-187`, `pkg/driver/lunid_test.go:105`), and the
names diff and Dead code take out the last users of
`allowedSymbolsPattern` and `allowedSymbolsRegexp` (`lunid.go:34-36`).
Remove them in this commit, with the test, as leftovers
([question 29](#29-td_plugin_leftover_unused_code_removed)). The names diff then no longer needs to rewrite
`maxApplianceName`. What must hold:
[Testing](#testing) step 6.

[rule_csi_call_on_missing_object_answers_not_found](#rule_csi_call_on_missing_object_answers_not_found), [rule_csi_delete_of_missing_object_answers_ok](#rule_csi_delete_of_missing_object_answers_ok), [rule_csi_list_snapshots_by_missing_id_answers_empty](#rule_csi_list_snapshots_by_missing_id_answers_empty) and [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long

**Name a clone's intermediate snapshot so that it always fits**
([bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit);
questions [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form) and [90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long)). To clone a volume,
`CreateVolumeFromVolume` (`pkg/driver/iscsi_driver.go:152-182`) takes a
snapshot of the source named after the new volume, `<pool>/<source>@<new>`
(`:160`), and makes the clone from it. JovianDSS takes a snapshot only when
that full name has at most 255 characters, and counts only `<pool>/<clone>`
for the clone's own name (jdss-rest-api-spec, run `20261130-095011`). A
pool name of 12 characters and two volume names of 128 make 270.

Add the new file `pkg/driver/intermediate.go`, as the diff of this item
under [Code segments](#code-segments) sets out. `IntermediateSnapshotName` gives
the snapshot the new volume's name while the full name fits, and otherwise
`vs_` and the SHA-256 of the new volume's CSI name in upper-case
hexadecimal: the name that volume would take in the hash form, 67
characters, which always fits. A new volume named in the hash form already
always fits, so its CSI name is known whenever the hash is taken. Use that
name wherever `CreateVolumeFromVolume` names the snapshot: the create, the
clone and the cleanup after a failure, and, from stage 4 on, in the retry
of [impl_plugin_driver_clone_retry_makes_the_clone](#impl_plugin_driver_clone_retry_makes_the_clone). `deleteIntermediateSnapshot`
takes a leftover snapshot as the clone's own when its one clone is
`sds` (`pkg/driver/iscsi_driver.go:126-128`), which a hash-form name never
is: give it the clone's name beside the snapshot's. `IsIntermediateSnapshotOf` tells
whether a snapshot is the one a given volume was cloned from, for
[impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source). The name starts with `v`, so it is
read as no snapshot that the plugin names: ListSnapshots lists it under
the ID `<source>@<name>`, as any snapshot that the plugin did not name
([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). A DeleteSnapshot of that ID answers FailedPrecondition
while the clone keeps it, and the cleanup of DeleteVolume removes it as it
removes today's intermediate snapshots. Write
the reason in a comment of the new file. The NFS driver names its
intermediate snapshot as today (`pkg/driver/nfs_driver.go:226`), as its own
code ([question 13](#13-td_plugin_shared_code_changes_both_builds)): a NAS clone of two long names is refused by
JovianDSS and answered Internal, as today. No such rule is needed for
CreateSnapshot: a pool name of 12 characters, a volume name of 128 and a
snapshot name of 113 give 255. What must hold: a clone between two volumes
whose names have 128 characters each answers OK, its intermediate snapshot
takes the hash form, and, from stage 4 on, ListVolumes reports the clone
with its source volume; a clone of short names keeps today's name for that snapshot
([Testing](#testing) step 20).

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_pool_name_checked_at_start

**Check the pool's name at start** ([bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)). In the setup of the
controller (`pkg/controller/controllerplugin.go:223`), refuse a `pool` of
more than 12 characters with an error that names the pool and the limit.
The setup then fails, and
[impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process) ends the process. What must
hold: the setup refuses such a pool with an error that names it and the
limit. [Testing](#testing) step 26 shows it from stage 4 on, once that item ends
the process on the error.

Its findings break no rule. Its diff is under [Code segments](#code-segments).

### Stage 4: the controller
[Stage_4_the_controller](#stage-4-the-controller)

The controller's remaining crashes, then its answers, call by call.

#### impl_plugin_failed_setup_ends_the_process

**End the process when its setup fails**
([crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error),
[crash_plugin_ctrl_setup_reads_nil_config_without_config_flag](#crash_plugin_ctrl_setup_reads_nil_config_without_config_flag);
questions [12](#12-td_plugin_failed_setup_ends_process) and [35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `handleArgs`
(`app/joviandssplugin/main.go:97-120`), refuse a controller started without
`--config`. In `routine` (`:122-127`), pass on the errors of
`GetPluginServer` and of `Run` to `main` (`:39-60`), which exits with
status 0 today (`:59`). In the driver's setup
(`pkg/driver/iscsi_driver.go:430`), return the error of the REST client's
setup, and in `SetupControllerPlugin` (`pkg/controller/controllerplugin.go:167-226`)
return the error of the driver's setup. The controller's own REST client,
which nothing reads, goes with the leftovers of stage 2, its setup
(`:221`) with it. Return an error as well when the iSCSI build
finds no `iscsi` section. Log the error once in `main`, and exit with a
status other than 0. So does a failure of `InitVars` (`app/joviandssplugin/main.go:51-54`),
which exits with status 0 today. To log the error once, take out the Warn
lines of `GetPluginServer` and `Run` (`pkg/pluginserver/pluginserver.go:58`,
`:66`, `:90`, `:98`, `:113-115`), and wrap the error there instead. Take
out the Error line of a bad IQN prefix (`pkg/controller/controllerplugin.go:196`)
for the same reason. The REST module's setup writes a line of its own
(`pkg/rest/rest.go:63`), which stays. The
NFS driver's setup drops the same error of the REST client
(`pkg/driver/nfs_driver.go:512`). It is the NFS build's own code, and stays
as it is ([question 13](#13-td_plugin_shared_code_changes_both_builds)). What must hold: each of these faults ends the process with a line
that names the setting, and no start ends in the trace of a panic
([risk 11](#risks); [Testing](#testing) step 26 for the pool and the block size).

[rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot

**Answer ListSnapshots by an ID with the snapshot, or with an empty list**
([crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot),
[bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `ListSnapshots`
(`pkg/controller/controllerplugin.go:830-870`), find the snapshot with
[impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool). Answer one
entry when it exists. Answer an empty list when it does not, and when the
request also names a source volume that is not the snapshot's own. Answer
the error of a search that fails. Answer the entry with the IDs that
ListSnapshots without a filter gives it, `SnapshotID` and
`SourceVolumeID`, and compare the source volume of a request with the
latter, whatever the name of the snapshot's volume ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)).
What must hold: [Testing](#testing) step 2.

[rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status) and [rule_csi_list_snapshots_by_missing_id_answers_empty](#rule_csi_list_snapshots_by_missing_id_answers_empty) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_list_volumes_source

**Report the real source of a listed volume**
([crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source](#crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source);
[question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source)). Rewrite the code that fills in the content source of a listed
volume (`pkg/controller/listers.go:193-216`, `:239-262`). Read the volume's
origin, `<origin volume>@<snapshot>`:

- when the snapshot is the one the listed volume was cloned from, report
  the volume as cloned from the origin volume. That snapshot has the listed
  volume's own name, or the hash form of its CSI name ([question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long)), which
  `IsIntermediateSnapshotOf` of [impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long) tells;
- when the snapshot's name is one the plugin reads as a snapshot, report
  the volume as made from that snapshot, whose ID is its name;
- otherwise report no source.

Report a source only when the plugin reads the name of the origin volume
too. Build no descriptor from a read that failed. What must hold:
ListVolumes crashes on no volume. It reports a restored volume with the ID
of its snapshot, a clone with the ID of its source volume, and no volume as
cloned from itself ([Testing](#testing) step 4).

[rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_capabilities_checked_per_build

**Check capabilities against the build's own list**
([crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode),
[bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability),
[bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked);
questions [26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes) and [31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)). Give each build a list of the access modes
it supports, in place of the one list both share
(`pkg/controller/controllerplugin.go:80-88`). Put the lists and the check of a
capability in the new file `pkg/common/accessmodes.go`, so that the
controller and the node check one list ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)). The iSCSI build's list holds
SINGLE_NODE_WRITER and SINGLE_NODE_READER_ONLY. The NFS build's list holds
those and the multi-node modes. A capability of the block type is supported
in neither build. A capability with neither a mount nor a block access type
answers InvalidArgument in CreateVolume, ControllerPublishVolume,
NodeStageVolume and NodePublishVolume, as a missing required field: the
specification says of the access type, "One of the following fields MUST be
specified". ValidateVolumeCapabilities keeps the default of questions
[31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) and [89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type).

In CreateVolume (`:523-527`), answer InvalidArgument to a capability that is
not supported, and name it. So does ControllerPublishVolume (`:874-910`),
before it calls the driver ([bug_plugin_publish_and_stage_access_mode_not_checked](#bug_plugin_publish_and_stage_access_mode_not_checked)). In ValidateVolumeCapabilities (`:984-1035`),
check each capability the same way. Confirm the capabilities of the request
when all are supported. Otherwise confirm nothing, and name the first
unsupported one in the message. In ValidateVolumeCapabilities only, check a
capability without an access mode with the access mode SINGLE_NODE_WRITER,
and keep its access type. So a block capability without an access mode is
refused like any block capability, and confirmed by neither build
([question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type)). Where it has no access type either, or the
request has no capability, check the default volume capability: a mount
with the access mode SINGLE_NODE_WRITER. Confirm the list that was checked,
with the default in place of what was missing. In GetCapacity, answer OK
with an available capacity of 0 to a capability that the build does not
support ([question 94](#94-td_plugin_ctrl_get_capacity_of_unsupported_capability_answers_zero)). The specification has the plugin report "the capacity
of the storage that can be used to provision volumes that satisfy ALL of the
specified `volume_capabilities`", and no storage of the build makes such a
volume. Remove the field `vCap`
(`pkg/controller/controllerplugin.go:112`) and the variable `supported`
(`:984`), which the list of each build replaces. What must hold:
[Testing](#testing) step 5.

[rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status), [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) and [rule_csi_validate_confirms_only_supported_capabilities](#rule_csi_validate_confirms_only_supported_capabilities) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_create_volume_answers_source_and_size

**Answer a new volume's source and its real size**
([bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source),
[bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured),
[bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size)).
In `CreateVolume` and `createNewVolume`
(`pkg/controller/controllerplugin.go:529-561`, `:384-396`), set the content
source of the request in both replies. Choose the size in one place. Pass
it to the driver's `CreateVolume` (`pkg/driver/iscsi_driver.go:72-88`) as
`requiredBytes`, with the request's limit as `limitBytes`, so that the
method keeps its signature. The iSCSI driver then makes a volume of that
size. The NFS driver reserves it (`pkg/driver/nfs_driver.go:98-101`). The
size:

- a required size above the limit answers OutOfRange, and so does a limit
  below 16 MiB for a volume made without a source;
- with a required size, the size is the larger of the required size and
  16 MiB, rounded up to whole blocks of the block size below
  ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size), in place of the whole MiB of [question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib)). JovianDSS
  gives a zvol the size it is asked for rounded down to whole blocks
  (jdss-rest-api-spec,
  `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST.tsp:131`), and
  a volume smaller than required makes the provisioner delete it and try
  again. With blocks of 64 KiB, a claim in decimal units such as `1G` gets
  1,000,013,824 bytes. When the rounded size passes the limit, take the
  largest whole block within the limit, and answer OutOfRange when that is
  below the required size;
- without a required size, the size is 1 GiB, or the limit where that is
  smaller ([question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib)), rounded to whole blocks in the same way. Name that size by a constant of its own, because the
  leftover commit removes `gib`;
- a volume made from a source starts with the size of its source. When the
  request requires more, grow the new volume to the required size,
  rounded to whole blocks of the source's own block size, as below ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero)), with the driver's new method `ResizeVolume`
  (below). When the grow fails, delete the volume this call made, and
  answer the error ([question 74](#74-td_plugin_ctrl_volume_that_fails_to_grow_deleted_and_error_answered)). When the request limits the size to
  less than the source holds, answer OutOfRange and make nothing;
- in the iSCSI build, a volume made from a source that the request requires
  to be larger answers OutOfRange, and nothing is made, when a capability
  of the request has the access mode SINGLE_NODE_READER_ONLY
  ([question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range)). The node stages such a volume read-only and does
  not grow its file system, so its pod would see the size of the source.
  CSI v1.9.0 allows a refusal or the larger size, and nothing between. One
  such capability is enough, because a later stage may use any capability
  of the request. Write the reason in full in a comment beside the check:
  the rule of the specification, why the node does not grow a read-only
  file system, why the NFS build needs no refusal, that Kubernetes never
  sends this access mode, and why the mount flag `ro` is not counted
  ([question 104](#104-td_plugin_node_read_only_mount_not_grown));
- answer the size that the appliance holds for the volume, read back after
  the create, in every reply that names a volume. No reply of the iSCSI
  build gives a capacity of 0.

The block size is the new key `blocksize` of the `iscsi` section of the
configuration (`ISCSIEndpointCfg`, `pkg/common/common.go:82-89`), 65536
bytes, 64 KiB, when it is not set ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)). The setup of the controller
refuses a value that JovianDSS does not take, any but 4096, 8192, 16384,
32768, 65536, 131072, 262144, 524288 and 1048576, with an error that names
the key and those values, and
[impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process) ends the process. The iSCSI
driver sends it as `blocksize` with every volume create, a field the REST
module has already (`pkg/rest/reqtypes.go:113`). Without it JovianDSS takes
its own default, 64 KiB on JovianDSS 1 and 16 KiB on JovianDSS 2. Show the
key, commented, in `deploy/cfg/cfg.yaml` and `deploy/dev/cfg.yaml`. The NFS
build has no block size, and rounds to 64 KiB. The driver learns the block
size at its setup: `NewJovianDSSCSIISCSiDriver`
(`pkg/driver/iscsi_driver.go:428`) takes it as an argument, from
`SetupControllerPlugin` (`pkg/controller/controllerplugin.go:186`). The setup
makes the driver before it reads the `iscsi` section (`:190-198`), so read
the key, give it its default and check it before. The driver sends
`blocksize` only when it is above 0: JovianDSS refuses 0 with 400. The key
takes a number of bytes: `64K`, which JovianDSS takes, fails the parse of
the configuration (`pkg/common/common.go:150`). A clone
keeps its source's block size, which can differ from the configured one,
as in a volume made before this setting with JovianDSS's default. So the
configured block size, and the refusal of a range that holds no whole
block of it, apply to a volume made without a source. A volume made from a
source is rounded only when it grows, when the required size passes the
source's size: to whole blocks of the source's own block size, the
largest such size within the limit, and OutOfRange when that is below the
required size. That answer comes before the clone, and nothing is made;
the refusals of a required size above the limit or above `maxVolumeSize`
hold for a source too. One that needs no grow is checked against the limit
as it is, by `sourceFits`. The floor of 16 MiB, and the refusal of a limit
below it, belong to a volume made without a source. A volume that exists already is compared with the
request before any refusal of its range, so that a retry after a change of
`blocksize` answers as its first call did. The source's
block size is the `volblocksize` of the source volume, a string of digits
such as `"65536"`, which the REST module does not read today: it keeps
`ResourceVolume.Volblocksize` as raw JSON (`pkg/rest/types.go:131`). Add
its read to `pkg/rest/types_methods.go`, beside that of `volsize`, and a field
`BlockSize` to `GeneralVolume` (`pkg/driver/general_volume.go:20-25`), which
the iSCSI driver's `GetVolume` fills (`pkg/driver/iscsi_driver.go:451-456`)
and the NFS driver leaves at 0. A snapshot has no `volblocksize`
(jdss-rest-api-spec, `.../volumes/+volumename+/snapshots/+snapshotname+/GET.tsp`),
so for a snapshot source read the snapshot's volume too. The read is
optional, outside the keys a volume must have (`checkRequired`,
`pkg/rest/types_methods.go:228-234`), so that a volume without it still
lists. When the iSCSI driver's `GetVolume` cannot read it, it sets
`BlockSize` to 1 MiB, which every block size JovianDSS takes divides. The
NFS build rounds to 64 KiB, as for any volume.

Add `ResizeVolume(ctx, pool, vd, size)` to the driver's interface
(`pkg/driver/driver.go:32-61`), in both drivers
([question 76](#76-td_plugin_driver_volume_resize_method_added)). It sets the size of a volume that exists, and the
controller calls it only to grow one. The REST module gains a call for each
driver ([question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)):

- the iSCSI driver sends `PUT pools/<pool>/volumes/<volume>` with the body
  `{"size": "<bytes>"}`, the size as a string of digits. JovianDSS takes
  one key in each such request, and refuses `size` together with
  `provisioning` with 400. It answers 201, and `volsize` reads back the new
  size. A thin volume stays thin, and the reservation of a thick one grows
  with it (jdss-rest-api-spec,
  `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/+volumename+/PUT.tsp`);
- the NFS driver sends `PUT pools/<pool>/nas-volumes/<dataset>` with
  `{"quota": "<bytes>"}`, as its `CreateVolume` sets the quota
  (`pkg/driver/nfs_driver.go:103-106`). JovianDSS answers 201, and a
  refused value changes nothing (`.../nas-volumes/+datasetname+/PUT.tsp`).

Both calls answer a volume that does not exist with 500
`ZfsResourceError` errno 1, which the module reads as ResourceDNE, as for
its `GET` (`pkg/rest/error_catalogue.go:584`, `:829`). Give each call its
own table of errors from the recorded answers of its `PUT`. Only a grow was
recorded, and the plugin sends no other.

In `VolumeComply` (`pkg/controller/controllerplugin.go:454`, `:458`), print the size of the existing volume
where the message names it. A volume that exists already, made from the
source the request names and smaller than the required size, is grown to
the required size with `ResizeVolume`, rounded as for a
first call to whole blocks of the volume's own block size, and the call answers
OK ([question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size)). That is the rule of the first call, which grows only when
the required size passes the source's size: a request without a required
size, or one that a volume of the source's size already meets, finds its
volume as the first call left it, and answers as the first call did. The
refusal of [question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range) holds on this path too. "Made from the source the
request names" means, for a volume source, that the volume's origin is its
own intermediate snapshot, by `IsIntermediateSnapshotOf`, on that volume;
for a snapshot source, that its origin is the requested snapshot. A volume
restored from a snapshot of the source volume is not made from that volume.
Such a volume is left by a call that stopped between the clone
and the grow, by a clone request that failed in the plugin after JovianDSS
made the clone, or by a failed delete of a volume that failed to grow. So
compare the source in `VolumeComply` (`:461-486`) before the size
(`:452-460`), and grow in place of answering AlreadyExists. A volume from
another source, or from none, still answers AlreadyExists. What must hold: no request asks the appliance
for 0 bytes, and no reply of the iSCSI build names a volume with a
capacity of 0; a CreateVolume without a capacity range makes a volume of
1 GiB; a CreateVolume of 1,000,000,000 bytes makes a volume of
1,000,013,824 bytes with the default block size and answers that size, and
one whose required size and limit hold no whole block between them answers
OutOfRange; a create sends the configured `blocksize`, which the item's
unit tests show, and a setup with another value than JovianDSS takes ends
the process ([Testing](#testing) step 26); a restore
into a larger size has that size; in the iSCSI build, the same restore with
a capability of SINGLE_NODE_READER_ONLY answers OutOfRange and leaves
nothing on the appliance; a clone or a restore answers the content source of the
request and its real size, on a repeated call too ([Testing](#testing) steps 4
and 29). The OutOfRange of a request with no whole block in its range, the
grow of a volume left at its source's size, the grow of a volume to whole
blocks of its source's block size, a clone that needs no grow under
another configured block size, a retry after a change of `blocksize`, and
the block size of 1 MiB of a volume that does not give its own, are shown
by the item's unit tests.
The NFS build reads the size of a NAS volume from its quota, and its
`CreateVolume` sets a quota only with a limit (`pkg/driver/nfs_driver.go:103-106`).
So a NAS volume made without a limit still reads as size 0. That is
`bug_plugin_driver_nas_quota_null_size_zero`, which the later record on the
NFS build takes ([Future work: the NFS build](#future-work-the-nfs-build)).

[rule_csi_create_volume_capacity_range_honoured](#rule_csi_create_volume_capacity_range_honoured), [rule_csi_error_status_message_describes_the_failure](#rule_csi_error_status_message_describes_the_failure) and [rule_csi_volume_from_source_reports_its_source](#rule_csi_volume_from_source_reports_its_source) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_driver_clone_retry_makes_the_clone

**Make a repeated clone succeed**
([bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists);
[question 64](#64-td_plugin_driver_repeated_clone_replaces_leftover_snapshot)). In `CreateVolumeFromVolume`
(`pkg/driver/iscsi_driver.go:160-170`), stop returning the "exists" error
when the intermediate snapshot is there already. Delete that snapshot, take
a new one under the same name, the one of
[impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long), and make the clone from it. When JovianDSS
refuses to delete the snapshot that was left, return its error and make
nothing. What must hold: a CreateVolume from a volume that is sent again
after a failed first try answers OK with the clone, and the clone holds the
source's data as of that second call.

[rule_csi_repeated_call_answers_as_the_first](#rule_csi_repeated_call_answers_as_the_first) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition

**Answer FailedPrecondition for a volume that has snapshots**
([bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `DeleteVolume`
(`pkg/controller/controllerplugin.go:592-600`), give
ResourceBusyVolumeHasSnapshots the case that ResourceBusy has. What must
hold: DeleteVolume of a volume with a snapshot of its own answers
FailedPrecondition, whether the cleanup of intermediate snapshots succeeds
or fails. DeleteVolume of a volume that has a clone answers
FailedPrecondition and names the clone, and the volume and the clone stay:
the clone keeps the intermediate snapshot it was made from, which the
cleanup leaves, and the message names the clones of what it left
(`pkg/driver/restwrappers.go:52-81`; [question 93](#93-td_plugin_ctrl_volume_with_clone_or_snapshot_not_deleted); [Testing](#testing) step 12).

[rule_csi_delete_volume_with_snapshots_answers_failed_precondition](#rule_csi_delete_volume_with_snapshots_answers_failed_precondition) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot

**Remove a clone's intermediate snapshot with the clone**
([question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone); [question 91](#91-td_plugin_ctrl_intermediate_snapshot_without_clone_removed_no_alteration)). Today DeleteVolume of a clone deletes
the clone, and leaves the snapshot it was made from on the source, with no
clone, until DeleteVolume of the source removes it ([question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first)). The
Proxmox plugin deletes that snapshot with the clone (JovianDSS-Proxmox,
`jdssc/jdssc/jovian_common/driver.py:252-262`). In `deleteLUN`
(`pkg/driver/iscsi_driver.go:250-308`), read the volume before the delete,
for its origin: a volume that does not exist answers OK, as today, and
another failure of the read answers its error. Once the volume is deleted,
when its origin is its intermediate snapshot, by `IsIntermediateSnapshotOf`
of [impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long), delete that snapshot,
without `recursively_children`. The CSI snapshot that a volume was restored
from has another name, and stays. A snapshot that another clone still uses
is refused by JovianDSS, and stays. The volume is deleted either way, so a
failed delete of the snapshot is logged at Warn and the call answers OK:
the cleanup of the source's DeleteVolume removes the snapshot later. The
delete takes no lock of the source volume. A DeleteVolume of the source at
the same time can remove the same snapshot in its cleanup, and the one that
comes second is told it does not exist: `removeSourceSnapshot` takes that
as done, and so does the cleanup (`pkg/driver/iscsi_driver.go:220-227`).
The Proxmox plugin deletes an origin snapshot more broadly, any whose name
marks it as a volume's or as hidden, with `recursively_children`
(JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/driver.py:252-262`). This
plugin deletes only the clone's own, without that flag. The NFS
driver keeps its own DeleteVolume ([question 13](#13-td_plugin_shared_code_changes_both_builds)). The tests of
`pkg/driver/delete_test.go` that fake a delete answer the read too. What
must hold: after DeleteVolume of a clone, its source holds no snapshot named
after the clone; after DeleteVolume of a volume restored from a snapshot,
that snapshot is still there ([Testing](#testing) step 12).

It closes no finding of its own. Its diff is under [Code segments](#code-segments).

#### impl_plugin_driver_delete_snapshot_judges_clones_by_their_form

**Delete only the attach clones of a snapshot**
([dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots);
[question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only)). In `DeleteSnapshot` of the driver
(`pkg/driver/iscsi_driver.go:500-577`), replace `IsSDS` and `IsVDS`. When
JovianDSS refuses the delete because the snapshot has clones, read the
clones and sort them. An attach clone has a name in the form `se_`, `shv_`
or `sj_` ([question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot)). Any other clone keeps the snapshot.

Delete the attach clones first, in every case ([question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails)). When another
clone keeps the snapshot, return the busy error with the names of those
clones, which the controller answers FailedPrecondition
(`pkg/controller/controllerplugin.go:759-760`). Otherwise delete the
snapshot in the same call. An attach clone that JovianDSS refuses to delete
keeps the snapshot as well, and is named.

The other callers of the two tests change too. The content source of a
listed volume (`pkg/controller/listers.go:195`, `:205`, `:241`, `:251`)
is rewritten by [impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source). `isCSISnapshot`
(`pkg/driver/restwrappers.go:50`), which sorts the snapshots that
DeleteVolume names in its message, reads the name with the code of
[impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format). The NFS driver's DeleteSnapshot keeps its own
tests (`pkg/driver/nfs_driver.go:605-607`), as its own code
([question 13](#13-td_plugin_shared_code_changes_both_builds)). So `IsSDS` and `IsVDS` stay.

What must hold: a clone made by hand and a volume made from the snapshot
stay on the appliance, and DeleteSnapshot answers FailedPrecondition and
names them. An attach clone of such a snapshot is deleted even so. A
snapshot whose only clones are attach clones is deleted with them
([Testing](#testing) step 12).

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_rest_failure_answers_internal_with_its_cause

**Answer Internal with the cause where the specification names no code**
([bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer); [question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)).
In each switch of the controller (Table 3), make the default branch answer
Internal with the text of the REST error. Change the two places that differ:
the Unknown of CreateVolume (`pkg/controller/controllerplugin.go:553`), and
the "Unknown internal error" of ControllerPublishVolume (`:948`). Keep every
case a switch already has. What must hold: [Testing](#testing) step 11.

[rule_csi_error_status_message_describes_the_failure](#rule_csi_error_status_message_describes_the_failure) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_publish_looks_its_node_up

**Look the node of a publish up among the cluster's Node objects**
([bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked); [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)).
Add `pkg/controller/nodes.go`, as the segment
[The node of a publish](#code-segments) sets out. Keep the lookup in a new
field of `ControllerPlugin`, where nil means no check. In
`SetupControllerPlugin`, build the lookup when the process runs in a
cluster, and log once at Info that the check is on. Outside a cluster,
leave the field nil and log a warning, so that the command line tools of
`cmd/controller` keep working. When the process runs in a cluster and the
client cannot be built, return the error, so that the setup fails. Use the
context of the request for the lookup. Add no cache, no informer, no retry
and no new flag. Log no token and nothing of the client's configuration.
The controller's role allows `get` on `nodes` already
(`deploy/joviandss/iscsi/joviandss-csi-controller.yaml:64-66`), so no
manifest changes.

In `ControllerPublishVolume` (`pkg/controller/controllerplugin.go:874-910`),
after the volume ID and the capability are checked and before the driver is
called, ask the lookup:

- a node ID that cannot be the name of a Node answers NotFound, with no
  request to the API;
- no Node of that name answers NotFound, and the message names the node;
- an API that fails or refuses answers Unavailable with the cause. A
  refusal says that the controller's service account needs `get` on
  `nodes`;
- with no lookup set, the call goes on unchecked.

Add `k8s.io/client-go`, `k8s.io/api` and `k8s.io/apimachinery` to `go.mod`
at one version, and keep its language version. Release v0.37 of these
modules asks for `go 1.26.0`, which `go mod tidy` writes in place of
`go 1.26`, the same language version. Tidy also raises `golang.org/x/net`,
`google.golang.org/protobuf`, `k8s.io/utils` and `k8s.io/klog/v2`, and adds
about thirty indirect requirements. Leave
ControllerUnpublishVolume as it is. The task brief of this change holds its
unit test cases
([`review/2026-11-28-node-check-brief.md`](../../review/2026-11-28-node-check-brief.md)).

What must hold: a publish to a node the cluster does not have answers
NotFound and sends the appliance nothing. A publish without a node ID
answers InvalidArgument. When the lookup fails, the driver is not called. A
node ID such as `Worker_1`, `a/b` or `-x` sends the API no request. With no
lookup set, the publish goes on as today ([Testing](#testing) step 7).

[rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) and [rule_csi_publish_to_missing_node_answers_not_found](#rule_csi_publish_to_missing_node_answers_not_found) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach

**Repair the three faults of the driver's publish**
([bug_plugin_driver_iscsi_publish_target_wait_does_not_wait](#bug_plugin_driver_iscsi_publish_target_wait_does_not_wait),
[bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn](#bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn),
[bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `PublishVolume` (`pkg/driver/iscsi_driver.go:594-681`):

- when the attach fails because the volume does not exist, delete the
  target by its IQN, the name it was made under;
- when the attach is answered busy, or answered that its LUN number is in
  use (ResourceExists), read the volumes of the target. The REST module
  gains that call, `GET …/targets/<target>/luns`
  ([question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)). A repeated publish sends the same attach again, and
  JovianDSS answers it busy: a zvol is on one LUN of one target at a time,
  and every other attach of it, the same one repeated included, gets 409
  "Volume … is already used" (jdss-rest-api-spec `e453e73`, run
  `manual/20261130-070923`, `empirical/hurl/v4/crude/iscsi-lun-combinations.hurl`,
  case 01). Read the LUNs on ResourceExists as well
  ([question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok)). When the volume is among them as LUN 0 with the mode of
  the request, go on, and the publish answers OK with the same context.
  When it is there with the other mode, return a ResourceExists error that
  names both modes, which ControllerPublishVolume answers AlreadyExists, as
  CSI gives for a volume published but "incompatible with the specified
  `volume_capability` or `readonly` flag". When it is not among them, return
  the error of the attach, which ControllerPublishVolume answers
  FailedPrecondition for busy and AlreadyExists for ResourceExists, as
  today (`pkg/controller/controllerplugin.go:927-938`);
- wait for the target: read it once a second while it is missing or not
  yet active, until the time of the call is up ([question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call)). Take
  `ResourceDNETarget` as missing, the code that JovianDSS gives for a
  target that does not exist (`pkg/rest/error_catalogue.go:762-767`). Today
  the wait looks for `ResourceDNE` (`pkg/driver/iscsi_driver.go:671`). A
  call that carries no deadline waits for its target 60 seconds at most
  ([question 73](#73-td_plugin_waits_without_call_deadline_last_60_seconds)). Any other failure ends the wait with its own
  error.

The wait checks the time of the call between two reads only. A REST
request does not carry the call's deadline, and ends within `idletimeout`,
120 s (`bug_plugin_rest_request_built_without_context_csi_deadline_not_applied`,
left to the later design of the REST client in ADR 0002). So a publish can
run up to 120 s past the attacher's 60 s, and holds the volume's lock all
that time. The attacher's retry meanwhile answers Aborted
([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)), and the attacher sends it again.

What must hold: a publish of a volume that is attached already, with the
same `readonly` flag, answers OK with the same context, whichever of the
two refusals JovianDSS gives the repeated attach; one with the other
`readonly` flag answers AlreadyExists; a publish whose attach is refused
for another reason answers an error; a publish to a volume that does not exist leaves no target
behind. [Testing](#testing) step 16 shows the publish under the attacher's
timeout.

[rule_csi_call_not_completed_answers_an_error](#rule_csi_call_not_completed_answers_an_error) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_publish_port_defaults_to_3260

**Send port 3260 when the configuration names none**
([bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset](#bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `ControllerPublishVolume`
(`pkg/controller/controllerplugin.go:917`), write 3260 into the publish
context when `iscsi.port` is 0. What must hold: no publish context holds
the port 0.

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_ctrl_lock_per_volume_taken

**Take the controller's lock per volume**
([bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken); [question 9](#9-td_plugin_lock_per_volume_taken)). Make the map
that `lockVolume` writes to (`pkg/controller/controllerplugin.go:97`,
`:228-260`) in the setup, and let `lockVolume` make it when it is nil: a
unit test builds the plugin without setup (`pkg/controller/volumes_test.go:97`). Take the
lock in every call that changes a volume
or a snapshot of it, and release it on every path out of the call. Key
each lock by the volume's name on JovianDSS, which is its ID, so that a
create and a delete of one volume take the same lock. The calls and their
locks:
CreateVolume on the new volume's name, and, for a clone, on its source
volume ([question 72](#72-td_plugin_smaller_fixes_accepted_as_drafted)), and, for a restore, on the volume of its
snapshot once the search has found it;
DeleteVolume, ControllerPublishVolume and ControllerUnpublishVolume on the
volume; CreateSnapshot on its source volume, and on the snapshot's name on
JovianDSS before the check of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) ([question 83](#83-td_plugin_ctrl_create_snapshot_locks_its_name)); DeleteSnapshot on the
snapshot's volume, once the search has found it. A restore makes a clone of
its snapshot, so it changes a snapshot of that volume, and would otherwise
run beside a DeleteSnapshot of that snapshot or a DeleteVolume of that
volume. Answer Aborted when the
lock is taken. What must hold: of two calls on one volume at the same time,
one answers Aborted and the other runs alone ([Testing](#testing) step 22, for two
creates of one snapshot name).

[rule_csi_concurrent_calls_on_a_volume_handled](#rule_csi_concurrent_calls_on_a_volume_handled) is the rule it meets. Its diff is under [Code segments](#code-segments).

### Stage 5: the node
[Stage_5_the_node](#stage-5-the-node)

The node's calls after stage 1: the checks of a request, the stage, the read-only stage, the unstage, publish and unpublish, NodeExpandVolume and the capabilities, the commands that stop with their call, the lock, and the mount flags kept out of the log.

#### impl_plugin_node_requests_checked_before_any_action

**Check each node request before acting on it**
([bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated),
[crash_plugin_node_stage_reads_nil_volume_capability](#crash_plugin_node_stage_reads_nil_volume_capability),
[dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume)). In each node call
(`pkg/node/nodeplugin.go:99-232`), answer InvalidArgument when the volume
ID, a path the call needs, or the capability of a stage or a publish, its
access type or its access mode, is missing. The mode UNKNOWN is the empty
value of a required field, so it counts as missing ([question 114](#114-td_plugin_node_capability_without_access_mode_answers_invalid_argument)). A NodePublishVolume without its staging path answers
FailedPrecondition instead, once its capability is checked
([impl_plugin_node_publish_checks_before_it_makes_the_target_path](#impl_plugin_node_publish_checks_before_it_makes_the_target_path)). In NodeStageVolume and NodePublishVolume, answer FailedPrecondition to a
capability that the build does not support, a block capability among them,
with the reason of the check of `pkg/common/accessmodes.go`. Those are the
calls' own codes for "capabilities not supported by the volume". The
specification's Error Scheme gives InvalidArgument to an unsupported field
as well, so it names two codes for the case, and the plugin takes the one
of the calls' tables
([bug_plugin_publish_and_stage_access_mode_not_checked](#bug_plugin_publish_and_stage_access_mode_not_checked); [question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)). Run no command and make no directory before
these checks. What must hold: a NodeStageVolume without a capability,
or with one without an access mode, answers InvalidArgument; one with a block capability, or with a mode that
the build does not support, answers FailedPrecondition; neither logs in to
anything or formats anything ([Testing](#testing) steps 5, 8 and 9).

[rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status), [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) and [rule_csi_stage_honours_the_volume_capability](#rule_csi_stage_honours_the_volume_capability) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_stage_finds_session_waits_for_device_and_mounts

**Carry a stage on to its mount, with or without an earlier session**
([bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted),
[bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login),
[bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured), for the size of a volume made from a source,
[bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok); [question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)). In
`ISCSiStageVolume` (`pkg/node/iscsi_stage.go:101-122`), keep the node record
and go on when the login is refused because a session exists: `iscsiadm`
then exits with status 15, `ISCSI_ERR_SESS_EXISTS`. The command that makes
the node record exits 0 then, and writes the record again from the
defaults (open-iscsi 2.1.10, `usr/iscsiadm.c:1068-1090`); take a status 15
of it as success too, should another release of open-iscsi answer it.
The rewrite also resets what an operator set in the record with
`-o update`, which matters once targets take CHAP per node (kub-testing
T14). So the error
of an `iscsiadm` command keeps its exit status. At the start of the stage,
derive one wait context from the call's: the call's own deadline, or, for
a call that carries none, 60 seconds ([question 73](#73-td_plugin_waits_without_call_deadline_last_60_seconds), [question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag)). It
bounds the wait for the device and the read of it below. A timer of 60
seconds beside a context without a deadline would not do: that context's
error stays nil, and `status.FromContextError(nil)` answers OK. Wait for
the device path, looking once a second with the check of
`waitForPathToExist` (`pkg/node/host.go:54`), until the wait context is
done ([question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call)). Answer the error of the wait
context when the device has not appeared by then. Take the device only when it is the
volume's: its sysfs entry, `/host/sys/dev/block/<major>:<minor>/device`,
resolves under a `session<N>` whose
`/host/sys/class/iscsi_session/session<N>/targetname`, without its
trailing newline, is the context's `iqn` (its key `target` holds only the
hash), and the last field of its SCSI address, `H:C:T:L`, is the volume's
LUN. After an unstage frees a device and another volume takes it, the old
link can point to the other volume's disk until udev removes it, so while
the device is another's, keep waiting, as for a missing link. Once the path is there, check that the
device reads before the library decides whether it holds a file system:
open it read-only and read its first 4 KiB, in a goroutine of its own. A
read of a block device takes no deadline in Go, and can hang while
open-iscsi recovers the session, up to its `replacement_timeout`. The stage
waits for the read until the wait context is done, and for no longer than
the node's flag `--diskreadtimeout`, 60 seconds when it is not set or is
not above 0 ([question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag)); then it answers DeadlineExceeded, or
Canceled when the CO canceled the call, runs no logout, and leaves the
read behind. The goroutine closes the device when its read returns. The
read left behind is the one thing of a stage that outlives its call; its
retry does not wait for it, and takes the lock of the volume as any retry
does. A short read
counts as a failure. When the read fails, answer Internal with the error,
log out as a failed mount does, and format nothing. `blkid` answers a device it cannot open as it answers an empty
one, and the library then formats it. The library keeps the decision to format, and a format after a read error stays a risk ([risk 23](#risks)); the disk's SCSI ID and size are left for later ([question 110](#110-td_plugin_node_format_left_to_mount_library_for_now), [question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later)) ([bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login), [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5)).

Before any command, look at the staging path, as stage 1 does: a mount of
another device that exists answers AlreadyExists, a stale one is unmounted ([question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)), and a corrupted mount of the volume's own device, or one whose file system turned read-only by itself, answers Internal, before any comparison or grow. When it is a mount of the volume's
device, compare that mount with the request as well, as the node's mounter
lists it (`List`, `/proc/mounts`). Compare its file system type with the
capability's, ext4 where the capability names none, as the library formats.
Compare whether it is read-only with the request: read-only for
SINGLE_NODE_READER_ONLY
([impl_plugin_node_stage_mounts_reader_only_volume_read_only](#impl_plugin_node_stage_mounts_reader_only_volume_read_only)), and for a
capability whose mount flags hold `ro`, which the kernel mounts read-only;
writable otherwise. A flag may hold several options, as `ro,noatime`, which
the library joins with commas: read each option of each flag, with the last
of `ro` and `rw` winning, as the kernel does. The grow of step 3.5 and the
comparison of a publish read the flags the same way. The refusal of
[question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range) reads the access mode alone ([question 104](#104-td_plugin_node_read_only_mount_not_grown)). The
library's own check of read-only, which decides whether it formats or
repairs, takes a whole flag `ro` alone, and stays as it is. Answer OK
when both match, and AlreadyExists, with what differs, when one does not.
Leave the mount flags out of the comparison: the kernel lists a mount's
options in its own form, and leaves out flags such as `defaults`, so a
comparison of flags would refuse a repeat that is identical.

The stage then does the steps of stage 1
([impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in)), changes steps 2,
3.1 and 3.2 and the mount, its step 3.4, and adds steps 3.3 and 3.5:

1. Read the publish context, as stage 1 does.
2. When the staging path is a mount already, look at its device, as stage 1
   does, and answer Internal, as stage 1 does, for a mount of the volume's
   own device that `PathExists` found corrupted, or whose file system turned
   read-only by itself. When it is the volume's device, compare the mount with the
   request as well. When it differs, answer AlreadyExists. When it matches,
   grow its file system as step 3.5 does, and answer OK. Run no `iscsiadm`
   command. A stage whose grow failed, or whose time ran out after the
   mount, is grown by its retry
   ([question 81](#81-td_plugin_node_stage_grows_file_system_to_device)).
3. For each address:
   1. make the node record;
   2. log in, and take a login refused because a session exists as one
      that succeeded;
   3. wait for the device, and check that it reads;
   4. format it where it holds no file system, and mount it. When the
      capability's type is `xfs`, mount with the option `nouuid`: a clone or a restore holds its
      source's UUID, and XFS refuses a second mount of one UUID ([question 106](#106-td_plugin_node_xfs_mounted_with_nouuid));
   5. grow the file system to the size of the device when the device is
      larger. A volume made from a source and grown under
      [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero) has a file system of its source's size ([question 81](#81-td_plugin_node_stage_grows_file_system_to_device)).
      Use the mount library's `ResizeFs` (`NeedResize`, then `Resize`), with
      the command runner of the call ([question 60](#60-td_plugin_node_every_command_stops_with_its_call)). Grow only ext3, ext4 and
      xfs. The library grows btrfs too, but the image holds no btrfs-progs
      (`deploy/container/centos.Dockerfile:6-8`). For another type, log at Info
      that its file system is not grown, and go on: `NeedResize` answers
      an error for any other type (k8s.io/mount-utils v0.30.0,
      `resizefs_linux.go`), which would fail a stage after its mount
      succeeded, and its retry would find the mount and answer OK without
      the grow. A read-only mount is not grown, whether the access mode
      SINGLE_NODE_READER_ONLY or the mount flag `ro` makes it read-only:
      `NeedResize` looks only at whether the device is read-only
      (k8s.io/mount-utils v0.30.0, `resizefs_linux.go:108-116`), and the
      grow would fail on the mount every time. CreateVolume refuses a
      reader-only volume larger than its source ([question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range)). One whose
      mount flags hold `ro` is made, and its pod sees the size of its source
      ([question 104](#104-td_plugin_node_read_only_mount_not_grown)).
4. When no address is left, fail as in stage 1.

What must hold: NodeStageVolume answers success only when the staging path
is a mount; a second stage after a first that succeeded leaves one session
and one mount; a second stage with another file system type or another
access mode answers AlreadyExists and changes nothing ([Testing](#testing)
steps 15 and 28); the retry of a stage whose grow failed grows the file
system, which the item's unit tests show; a volume made from a source and
grown has a file system of its size, and a read-only mount is not grown
([question 104](#104-td_plugin_node_read_only_mount_not_grown), [Testing](#testing) step 4); a capability of the type `xfs` is
mounted with `nouuid`, so that a clone stages on the node of its source,
which step 4 shows too; a flag of several options is read for `ro`, the
last of `ro` and `rw` winning, a device whose sysfs entry belongs to
another volume is not taken, a device that does not read answers Internal
and is not formatted, a read that hangs in a call without a deadline
answers DeadlineExceeded after 60 seconds, as it does after the time of
`--diskreadtimeout` in a call with a longer deadline, and a mount whose
file system turned read-only by itself answers Internal, which the item's
unit tests show; a pod
that starts again on the node it ran on, after its volume's unstage, has
its volume staged ([Testing](#testing) step 31).

[rule_csi_call_not_completed_answers_an_error](#rule_csi_call_not_completed_answers_an_error), [rule_csi_create_volume_capacity_range_honoured](#rule_csi_create_volume_capacity_range_honoured) and [rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists](#rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_stage_mounts_reader_only_volume_read_only

**Stage a reader-only volume read-only**
([bug_plugin_node_reader_only_volume_staged_read_write](#bug_plugin_node_reader_only_volume_staged_read_write)). In
`FormatMountVolume` (`pkg/node/host.go:90-125`), for the access mode
SINGLE_NODE_READER_ONLY, add `ro` to the mount options after the
capability's mount flags, so that a flag `rw` among them cannot make the
mount writable: the kernel takes the last of `ro` and `rw`. Mount without
formatting or repairing. When the device holds no file system, answer
FailedPrecondition and say so. `ISCSiStageVolume` answers every error of
`FormatMountVolume` with Internal today (`pkg/node/iscsi_stage.go:115-117`).
Keep the code of the error there, so that the CO sees FailedPrecondition.
What must hold: a reader-only volume is never formatted, and its staging
mount is read-only, whatever its mount flags hold.

[rule_csi_stage_honours_the_volume_capability](#rule_csi_stage_honours_the_volume_capability) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_unstage_logs_out

**Log out of the target at unstage**
([bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout); [question 61](#61-td_plugin_node_unstage_finds_target_by_hash_of_volume_id)). After the unmount in
NodeUnstageVolume (`pkg/node/nodeplugin.go:155-158`), take the SHA-256 of
the volume ID in lower-case hexadecimal, as the driver does when it names
the target. The driver takes that hash in `TargetIQN`
(`pkg/driver/targetid.go:27-35`), which UnpublishVolume calls
(`pkg/driver/iscsi_driver.go:691`), and a second time in PublishVolume
(`:607-608`). Move the hash into one function in `pkg/common`, which
`TargetIQN`, PublishVolume and the node call. `pkg/node` does not import
`pkg/driver`, and both import `pkg/common`. Write the logout in place of
`ISCSiUnStageVolume` (`pkg/node/iscsi_stage.go:126-194`), which nothing
calls today and which [Dead code](#dead-code) keeps for this item. It reads
the target from the publish context, which an unstage does not carry, so
take the target from the hash instead. Remove what only the old function
used: `UnStageVolume` (`pkg/node/stage.go:50-67`) and `UMountDevice`
(`pkg/node/host.go:163-185`). The logout is the iSCSI build's alone: the
NFS build shares NodeUnstageVolume, and its unstage only unmounts, as
today, so it runs no `iscsiadm`. The unstage of the iSCSI build then does
these steps:

1. Unmount the staging path. A path that is not a mount, or that does not
   exist, counts as unmounted.
2. List the node's sessions, `iscsiadm -m session`, and its node records,
   `iscsiadm -m node`. Take an answer of no sessions, or of no records,
   as an empty list.
3. For each target whose name ends with `:` and the hash, portal by
   portal:
   1. log out, `iscsiadm -m node -p <portal> -T <iqn> --logout`, where a
      session to that portal exists;
   2. delete the node record,
      `iscsiadm -m node -p <portal> -T <iqn> -o delete`.
4. Answer OK. A step that fails answers Internal with its command and its
   output.

What must hold: once a volume
is unstaged, the node holds no session to its target and no node record of
it, and an unstage of a volume that is not staged answers OK
([Testing](#testing) step 14).

[rule_csi_unstage_undoes_stage](#rule_csi_unstage_undoes_stage) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up

**Check mounts and clean up in publish and unpublish**
([bug_plugin_node_unpublish_leaves_target_path](#bug_plugin_node_unpublish_leaves_target_path),
[bug_plugin_node_mount_check_errors_ignored](#bug_plugin_node_mount_check_errors_ignored),
[bug_plugin_node_errors_not_grpc_status](#bug_plugin_node_errors_not_grpc_status),
[bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok),
[bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host), for the check of the staging path;
[question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)). In
`PublishVolume` (`pkg/node/publish.go:52`), answer Internal when the mount
check of the target path fails for a reason other than a missing path.
Answer FailedPrecondition when the staging path is not a mount, and bind
nothing. In `UnpublishVolume` (`:60-75`) and `UmountVolume`
(`pkg/node/host.go:217-220`), answer Internal on such a failed mount check
and on a failed unmount. A mount that the check finds corrupted
(`mount.IsCorruptedMnt`), such as a file system that hit I/O errors, counts
as a mount, and is unmounted: otherwise NodeUnstageVolume and
NodeUnpublishVolume would fail on every retry, where today they answer OK
and leave the mount. `UmountVolume` is also the unmount of
NodeUnstageVolume (`pkg/node/nodeplugin.go:156`), so the unstage changes
with it. In both calls a path that does not exist counts as unmounted, and
the call answers OK. Remove the target path after the unmount.

When the target path of a publish is a mount already, compare it with the
request, as the stage does
([impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts);
[question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)). Compare only whether it is read-only: a bind
mount shows the file system of the staging mount. The bind mount is
read-only when the
request's `readonly` is set, its access mode is SINGLE_NODE_READER_ONLY, or
its mount flags hold `ro`, since a bind of a read-only mount is read-only,
and writable otherwise. Answer OK when the mount matches, and AlreadyExists,
with what differs, when it does not. Today the call answers OK to any
mount at the target path (`pkg/node/publish.go:52-54`). The publish does
not look at the state of the staging mount: one that is corrupted, or
whose file system turned read-only by itself, is bound as it is. That
check is left for later ([question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later), kub-testing T26,
[risk 25](#risks)).

What must hold: after NodeUnpublishVolume the target path does not exist; a
publish with nothing staged binds nothing; a second publish to one target
path with another `readonly` flag answers AlreadyExists; no node call
returns an error without a gRPC status ([Testing](#testing) steps 8, 24
and 28).

[rule_csi_call_not_completed_answers_an_error](#rule_csi_call_not_completed_answers_an_error), [rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists](#rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists) and [rule_csi_unpublish_removes_what_publish_created](#rule_csi_unpublish_removes_what_publish_created) are the rules it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_expand_unimplemented_and_capabilities_listed

**Answer Unimplemented to NodeExpandVolume, and advertise only what the
node does** ([bug_plugin_node_expand_volume_answers_success_without_expanding](#bug_plugin_node_expand_volume_answers_success_without_expanding),
[bug_plugin_node_capabilities_list_unknown](#bug_plugin_node_capabilities_list_unknown)). In `NodeExpandVolume`
(`pkg/node/nodeplugin.go:69-74`), answer Unimplemented. Take UNKNOWN out of
the list of capabilities (`:37`). What must hold: NodeGetCapabilities lists
STAGE_UNSTAGE_VOLUME alone, and no CO is told that a file system grew.

[rule_csi_call_not_completed_answers_an_error](#rule_csi_call_not_completed_answers_an_error) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_commands_bound_by_their_call

**Stop the node's commands with their call**
([bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline); [question 60](#60-td_plugin_node_every_command_stops_with_its_call)). Run every
`iscsiadm` command with `exec.CommandContext` and the context of its call
(`pkg/node/iscsi_stage.go:85-114`), and the commands of the unstage
([impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out)). Set each command's `WaitDelay`, so that
a process that keeps the command's output open cannot hold the call. The
runner of the mount library (`k8s.io/utils/exec`) has no `WaitDelay`, so
its commands stop with the context only. In the
image's wrapper (`deploy/container/scripts/iscsiadm:11`, `:22`), start the
host's tool with `exec`. Today the wrapper runs it as a child of `bash`.
The context then stops `bash` alone, and `iscsiadm` goes on running. Give
`SafeFormatAndMount` (`pkg/node/host.go:92-95`) a command runner whose
commands carry that context, so that `blkid`, `fsck` and `mkfs` end with
the call. The library runs `mount` and `umount` itself, outside that runner
and with no context (k8s.io/mount-utils v0.30.0, `doMount`, `Unmount`,
`UnmountWithForce`). So give the library and the node's mounter a mount
interface whose mount and unmount run their command with the call's
context, and whose other methods are the library's. That covers the mount
of a stage (`host.go:116`), the bind mount of a publish (`host.go:199`) and
the unmount (`host.go:218`). The grow of a stage's file system
([question 81](#81-td_plugin_node_stage_grows_file_system_to_device)) runs `resize2fs` or `xfs_growfs` through the runner given
to the library's `ResizeFs`, not through the mount interface, so give
`ResizeFs` the call's runner too. A stage whose time is up then
runs no cleanup. Its retry finds the session, and goes on as after a
login that exit status 15 refused ([impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts)). When
the context ends first, answer its error, DeadlineExceeded or Canceled, and
release the volume's lock. The read of a device's first 4 KiB is not a command: Go gives it no
deadline, and the stage leaves it behind
([impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts)). It is the one thing of a call
that outlives it. It holds no lock, and the retry does not wait for it.
What must hold: when a call's time is up, no
command of it is left running, and a retry runs alone
([Testing](#testing) step 27).

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_lock_per_volume_taken

**Take a lock per volume on the node**
([bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock); [question 9](#9-td_plugin_lock_per_volume_taken)). In NodeStageVolume,
NodeUnstageVolume, NodePublishVolume and NodeUnpublishVolume, take a lock on
the volume ID once it is checked, before any other action, and release it on every path out of the
call. Answer Aborted when the lock is taken. Two publishes of one volume
to two pods on one node then answer Aborted to one of them, and the
kubelet sends it again. What must hold: a second
NodeStageVolume sent while the first runs answers Aborted, and the first
ends with one session and one mount ([Testing](#testing) step 15).

[rule_csi_concurrent_calls_on_a_volume_handled](#rule_csi_concurrent_calls_on_a_volume_handled) is the rule it meets. Its diff is under [Code segments](#code-segments).

#### impl_plugin_node_log_names_no_mount_flags

**Keep the volume capability out of the node's log**
([security_plugin_node_debug_log_prints_volume_capability](#security_plugin_node_debug_log_prints_volume_capability)). In
NodeStageVolume (`pkg/node/nodeplugin.go:113`), log the access mode and the
type of the capability, as the controller does
(`pkg/controller/controllerplugin.go:881-885`). The mount library's error
for a failed mount holds the mount arguments, the flags among them
(k8s.io/mount-utils v0.30.0, `doMount`: "Mounting arguments: …").
FormatMountVolume puts that error into its answer
(`pkg/node/host.go:117-118`). The stage logs the answer at Error
(`pkg/node/iscsi_stage.go:115-116`), and the server's interceptor at Warn
(`pkg/pluginserver/pluginserver.go:128-131`). Pass the capability's mount
flags to the library as sensitive options, through `FormatAndMountSensitive`.
The library writes `<masked>` for each of them in its error and in its own
log. Mask them the same way in the mount interface of
[impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call). Set the log level of the
node manifests to Info
(`deploy/joviandss/iscsi/joviandss-csi-node.yaml:102`, and the NFS and dev
manifests). What must hold: no mount flag reaches the node's log at any
level.

Its findings break no rule. Its diff is under [Code segments](#code-segments).

### Stage 6: time and deployment
[Stage_6_time_and_deployment](#stage-6-time-and-deployment)

The timeouts, the request log line that the Debug cycle needs, the manifests, and the image's `iscsiadm` wrapper.

#### impl_plugin_rest_idletimeout_defaults_to_120s

**Give `idletimeout` a default of 120 s, and set it in the examples**
([bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete);
questions [11](#11-td_plugin_timeouts_config_key_and_sidecar_flags) and [58](#58-td_plugin_example_configurations_set_idletimeout_120s)). Where the REST client takes its timeout
(`pkg/rest/rproxy.go:185-188`), use 120 s when the key is not set, and keep a
value that is set. Today an empty key fails the parse there, before the
timeout reaches the client (`:223`). Set `idletimeout: 120s` in `deploy/cfg/cfg.yaml` and
`deploy/dev/cfg.yaml`, and in the same commit in the first example of
`docs/configuration.md` and of `docs/configuration-nfs.md`:
`TestGuideExamplesAreReadAsWritten` (`pkg/common/common_test.go:57-100`)
reads the three with one expectation, which changes to `120s` with them.
What must hold: a controller whose configuration has
no `idletimeout` serves its requests, and a volume delete in a large pool
ends in success ([Testing](#testing) step 19).

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_deploy_sidecar_timeouts_set

**Set the sidecars' timeouts**
([bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete);
[question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)). Add `--timeout=60s` to the attacher and `--timeout=150s` to the
provisioner (`deploy/joviandss/iscsi/joviandss-csi-controller.yaml:146-175`),
in the controller manifests of both builds and of `deploy/dev`. A call
still ends only when its slowest REST request ends, within `idletimeout`
each. So a publish can pass the attacher's 60 s. A DeleteVolume that is
refused, removes the intermediate snapshots and deletes again sends two
deletes (`pkg/driver/iscsi_driver.go:262`, `:297`), and could pass the
provisioner's 150 s; a DeleteVolume of a clone also reads the volume
first and deletes its intermediate snapshot after ([question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone)). The longest recorded delete took 111.9 s
([Measurements](#measurements)). The timeouts stay as question 11 sets them
([question 95](#95-td_plugin_sidecar_timeouts_of_question_11_kept)). A timeout for csi-snapshotter is left to a
later record ([question 92](#92-td_plugin_csi_snapshotter_timeout_left_to_later_record), kub-testing T23). What must
hold: [Testing](#testing) steps 16 and 19.

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_rest_request_log_line_shows_duration_port_and_reuse

**Show each request's duration, local port and reuse in its log line**
([question 17](#17-td_lab_debug_cycle_allowed)). In the request log line of the REST module
(`pkg/rest/rproxy.go:111`), add how long the request took, the local port
of its connection, and whether the connection was reused. Write the line
for a request that got no reply as well, with its error in place of the
status. Today `Send` returns before the line when no reply came
(`:102-103`), so a request that is reset leaves no line. Keep the query
string in the path. Keep the line at Debug. Why: the cycle at Debug records
the cause of the connection reset with it, for the later fix
([bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request)). What
must hold: [Testing](#testing) steps 13 and 22.

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_deploy_kubelet_directory_shared_with_host

**Mount the kubelet's directory into the node container**
([bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host); [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)). In
the node manifests, mount `/var/lib/kubelet` with
`mountPropagation: Bidirectional`, in place of `/var/lib/kubelet/pods`
(`deploy/joviandss/iscsi/joviandss-csi-node.yaml:117-119`, `:148-151`, and
the NFS and dev manifests). The check of the staging path at publish is in
[impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up).
What must hold: [Testing](#testing) step 24.

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths

**Find the host's `iscsiadm`**
([bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path); [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths)).
In the wrapper (`deploy/container/scripts/iscsiadm:3-4`), drop the default
of `ISCSIADM_HOST_PATH`. When the variable is set, run that path. When it
is not, try `/usr/sbin/iscsiadm`, `/sbin/iscsiadm` and
`/usr/local/sbin/iscsiadm` in turn, and run the first that the host has.
The last is the path on Talos. Test a path under `/host` for the `chroot`
strategy, and in the namespace of the oldest `iscsid` process (`pgrep -o`)
for `nsenter`. When the host has
none of them, print the paths that were tried and exit with a failure. In
the node manifests of the iSCSI build and of `deploy/dev`, set the
variable of the node container to
`/usr/local/sbin/iscsiadm`, the path on Talos ([question 68](#68-td_plugin_node_shipped_manifests_set_talos_iscsiadm_path)), with a comment
that says what it is for. What must hold:
[Testing](#testing) step 23.

Its findings break no rule. Its diff is under [Code segments](#code-segments).

#### impl_plugin_deploy_examples_ask_for_single_node_access

**Make the examples of the iSCSI build ask for ReadWriteOnce**
([question 38](#38-td_plugin_dev_example_claim_changed_to_read_write_once), [risk 7](#risks)). Change `deploy/example/nginx-pvc.yaml:7` and
`deploy/dev/nginx-pvc.yaml:7` to ReadWriteOnce. Leave
`deploy/example/nfs/nginx-pvc.yaml` as it is. Why:
[impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build) has the iSCSI build
refuse a claim for ReadWriteMany. What must hold: each example of the iSCSI
build is provisioned as shipped.

It closes no finding of its own. Its diff is under [Code segments](#code-segments).

### Stage 7: documents
[Stage_7_documents](#stage-7-documents)

What a user has to read before and after the upgrade.

#### impl_docs_guides_changelog_and_upgrade_notes

**Write what a user has to know** (Table 7, Docs). Rewrite
`docs/volume-and-snapshot-naming.md` for the new names and for the snapshot
ID. In `docs/configuration.md` and `docs/configuration-nfs.md`, give the
default of `idletimeout`, whose example stage 6 sets to 120 s, give the limit of the
pool's name, and bring the section on the sidecars' timeouts in line with
the manifests. The install guides are `docs/install.md`,
`docs/install-nfs.md`, `docs/talos.md` and the section "Plugin
installation" of `README.md`. In those of the iSCSI build, all but
`docs/install-nfs.md`, name `ISCSIADM_HOST_PATH` and the node's flag
`--diskreadtimeout`, its default of 60 seconds, and that a node whose
sessions take longer to recover can raise it ([question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag)). In
`README.md`, rewrite "NGINX app with PV", and in
`docs/volume-and-snapshot-naming.md` its section "Using a volume that
already exists": a volume made on JovianDSS is renamed `v_<name>`, where
the name holds only ASCII letters and digits, `_` and `-`, and the whole
name has at most 128 characters, as the examples' `v_pv-test` is. In
the same guide, give the ID of a snapshot that the plugin did not name,
`<volume>@<snapshot>` or `sx_` and a hash, and say that a
VolumeSnapshotContent made by hand with such an ID imports the snapshot ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). The user
committed the notes of `docs/architecture/` in `e8ca217` ([question 96](#96-td_docs_architecture_notes_committed_before_stage_7)). In
`docs/architecture/04-request-flows.md`, replace the sentence that
`node_id` is ignored: a publish looks its node up, and an unpublish still
ignores it. In `docs/architecture/03-naming-and-identifiers.md`, describe
the new names and the snapshot ID, as in `docs/volume-and-snapshot-naming.md`.
In `docs/architecture/README.md`, add a line that says which notes this
stage updates and which still describe `11ffbfd`: 03 and 04 follow this
document where it changes them, and the others are as written on
2026-11-02, so 05 still shows the REST client on API v3, and 07 the status
of that day. In
`CHANGELOG.md`, list every answer that changes ([risk 2](#risks)), the new
names and IDs ([risk 10](#risks)), the volumes and snapshots of an
earlier release that are no longer served ([risk 15](#risks)), the start that fails
(risks 11 and 17), the publish that needs the Kubernetes API
([risk 16](#risks)), the claims for ReadWriteMany that the iSCSI build
refuses ([risk 7](#risks)), the restore into a claim of a decimal size
([risk 21](#risks)), and the block size of new volumes, 64 KiB, which on JovianDSS 2
replaces its default of 16 KiB ([risk 22](#risks)). In the configuration guide, give the key `blocksize` of the
`iscsi` section, its default of 64 KiB and the values it takes, in bytes,
such as `65536` and not `64K`. Say that a clone keeps its source's block
size, and that its grow is rounded to whole blocks of it
([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)). Say that a block below 16 KiB can nearly double what a
thick volume reserves, with the figures of [risk 22](#risks) as an example
that depends on the pool. In the configuration guide and
the install guides, say that a claim is to ask for a size that the volume
block size divides,
such as a size in `Mi` or `Gi`. A claim in decimal units, such as `1G`, gets
a larger volume. Its snapshot then reports that larger size, and a restore
needs a claim at least as large ([risk 21](#risks), [question 102](#102-td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented)).
Add upgrade notes to the install guides of both builds: how to find a pod that ran on a
node that never logged in to its target ([risk 1](#risks)); the release
no longer serves the volumes and snapshots that an earlier one named
`vp_`, `vb_`, `sp_` or `sb_`, and they stay on the appliance until someone
removes them there ([risk 15](#risks)); a node is drained, or its pods are
restarted, when the node plugin is upgraded ([risk 13](#risks)). What must
hold: every risk whose guard is a document finds its text there.

It closes no finding of its own. It has no diff; its changes are to the guides.

## Consequences
[Consequences](#consequences)

This section says what follows from the chosen option alone. The rest is
written with [What changes](#what-changes).

- **The plugin would work on a real cluster.** A PVC would go through its
  whole life in a real pod on the lab. When a connection reset fails a call,
  Kubernetes would retry the provision or the attach until it succeeds. The
  sidecars retry a failed call with backoff
  ([external-attacher](https://github.com/kubernetes-csi/external-attacher),
  [external-provisioner](https://github.com/kubernetes-csi/external-provisioner)).
- **The plugin would be compatible with CSI v1.9.0, except for three faults
  this document leaves unfixed, seven answers that depart from a MUST on
  purpose and two that do not follow a SHOULD**
  ([What "compliant" means](#what-compliant-means)).
  csi-sanity's presets and the end-to-end
  storage tests of Kubernetes would pass. Among them, csi-sanity's tests of
  made-up IDs would pass (questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)). So would its test of a
  snapshot name taken on another volume
  ([rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists](#rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists),
  [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)). So would its test of a publish to a node
  that does not exist
  ([rule_csi_publish_to_missing_node_answers_not_found](#rule_csi_publish_to_missing_node_answers_not_found),
  [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)). The exceptions:
  - csi-sanity's two lifecycle tests. csi-sanity does not send a failed call
    again, so these tests can still fail on a connection reset until the
    reset is fixed (kub-testing T19);
  - csi-sanity's test of a ValidateVolumeCapabilities without capabilities.
    It expects InvalidArgument, and the plugin would use the default volume
    capability there
    ([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)). A capability without an access mode is checked
    with SINGLE_NODE_WRITER ([question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type)), which no test sends;
  - a publish to a second node, which no test sends. It would answer
    success, where the specification asks for FailedPrecondition, until
    the later record on target access ([question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later), kub-testing T21);
  - a publish over a staging mount that turned read-only by itself, which
    no test sends. It would answer OK, and its repeat AlreadyExists, until
    kub-testing T26 ([question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later));
  - four answers that no test sends: a repeated stage or publish that
    differs only in what the node does not compare ([question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)), a call on an
    object of an earlier release ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)), a snapshot ID that names two
    snapshots ([question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check)), and a publish outside a cluster, which checks no node
    ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes));
  - a repeated CreateVolume that asks a larger size of the same source, which
    no test sends: it is grown, where the specification asks for
    AlreadyExists ([question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size));
  - a volume made from a source, asked to be larger, whose mount flags hold
    `ro`, which no test sends: its pod sees the size of its source
    ([question 104](#104-td_plugin_node_read_only_mount_not_grown));
  - two answers that do not follow a SHOULD: a single-node volume published
    to every pod of its node ([question 85](#85-td_plugin_node_single_node_volume_published_to_every_pod_of_its_node)), and DeleteVolume refused for a
    volume that has snapshots.
- **Each fix would stand alone.** Each would be a commit of its own that can
  be reverted without the others. The new names and IDs are the exception.
  The lookup of [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) rests on the search of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), and a revert
  strands what was made since ([risk 10](#risks)). The fix of the false success is another: until
  stage 5, a volume is not staged again on a node that keeps its session
  ([question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)), and a revert of stage 5's stage item opens that gap again.
- **The calls would keep their structure.** The Decision says what that
  costs.
- **The NFS build would answer differently** where it shares the controller's
  switches and the node's handlers (`pkg/node/nodeplugin.go`). It shares the
  code that names a volume as well. So its new volumes would take the new
  names, and its volumes that an earlier release named `vp_` or `vb_`
  would no longer be served
  (questions [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names), [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only)).
- **Seven findings would remain until the work that fixes them is done.**
  The Decision names the seven.
- **Between stage 1 and stage 5, a pod could not start again on the node
  it ran on.** Its stage would answer Internal until the volume's session
  is logged out on the node, where today it answers OK with nothing
  mounted ([question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5), [Testing](#testing) step 31). It would happen
  on the lab alone, since nothing is released in between ([question 109](#109-td_plugin_no_release_during_or_right_after_implementation)).
- **Until stage 5, a stage could format a disk that holds data**, when the
  disk appears just between the check of its file system and the format
  ([question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5)). It would happen on the lab alone ([question 109](#109-td_plugin_no_release_during_or_right_after_implementation)).
- **From stage 5 on, a disk that holds data could still be formatted** when
  a read near its end fails at the stage, since the mount library decides
  the format ([question 110](#110-td_plugin_node_format_left_to_mount_library_for_now), [risk 23](#risks)).
- **A volume could be up to one block larger than its claim asks**, 64 KiB
  by default, rounded up to whole blocks of the configured `blocksize`, or, for
  a grow from a source, of the source's own block, 1 MiB where that cannot
  be read, so that JovianDSS makes none smaller ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)).
- **The plugin would not start with a pool whose name has more than 12
  characters** ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start), [risk 17](#risks)).
- **A publish would need the Kubernetes API.** ControllerPublishVolume
  would ask it for the node before it asks the appliance, and the plugin
  would gain the Kubernetes client libraries
  ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes), [risk 16](#risks)).
- **The node could find `iscsiadm` on the common distributions, not on
  Talos alone, once its user changes one value.** The shipped manifests set
  the path on Talos
  ([question 68](#68-td_plugin_node_shipped_manifests_set_talos_iscsiadm_path)),
  and the wrapper runs a path that is set without trying another. On a host
  of another distribution, a user changes that value or takes the variable
  out, and the wrapper then tries the usual paths. Where it finds none,
  NodeStageVolume would fail and say so
  ([question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths)).
  The lab runs Talos, so it cannot show another host.
- **A staged mount would be on the host and outlive a restart of the node
  container.** A publish with nothing staged would answer an error
  ([question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)).
- **ListSnapshots could still skip a snapshot in a list of more than 100.**
  The plugin would keep reading the snapshot lists page by page, and a read
  that skips none is left for later
  ([bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot),
  questions [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) and [56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding), kub-testing T20).
- **New volumes and snapshots would carry names in the Proxmox plugin's
  format.** Those made before would keep their names on the appliance
  (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)).
- **The volumes and snapshots that an earlier release named `vp_`, `vb_`,
  `sp_` or `sb_` would stop working after the upgrade.** The plugin would
  no longer read their names or their IDs
  ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read), [risk 15](#risks)).
- **A delete of such a volume or snapshot would answer OK and leave it on
  the appliance**
  ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id), [risk 15](#risks)).
- **A call with a snapshot ID would search the pool for its snapshot.**
  The ID would hold the snapshot's name and no volume
  ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), [risk 12](#risks)).
- **On a pool that a Proxmox cluster also uses, the plugin would take that
  cluster's volumes and snapshots as its own**
  ([question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose), [risk 14](#risks)).
- **A snapshot whose readable name has more than 113 characters would be
  made under a hashed name** (questions [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)). A clone whose intermediate
  snapshot would have too long a name would be made all the same: that
  snapshot would take the hash form ([question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long)).
- **A sidecar would still not be able to tell a fault that a retry cures
  from one that needs an operator.** That would last until REST codes are
  mapped by kind of failure ([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal),
  kub-testing T18).
- **Code that no call reaches today would be put to use where a fix
  needs it** ([Dead code](#dead-code)). The leftovers would be removed
  ([question 29](#29-td_plugin_leftover_unused_code_removed)). The code kept for a later record would stay.

Confidence is high for the controller. csi-sanity shows its faults, and
would show them fixed, but for the cases no csi-sanity test reaches: the
sizes of [question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size), which step 29 shows, and the retries of [question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size),
which unit tests show. It is lower for the new names and IDs (questions 43
to 57). No cycle has run them, and csi-sanity shows neither an upgrade nor a
pool that a Proxmox cluster also uses. Confidence is low for the node until a real volume
has been staged on the lab
([gap_lab_iscsi_node_stage_with_a_real_volume](#gap_lab_iscsi_node_stage_with_a_real_volume)).
It is low as well for the end-to-end storage tests and the shipped sidecars
until they have run there
([gap_lab_kubernetes_end_to_end_storage_tests](#gap_lab_kubernetes_end_to_end_storage_tests),
[gap_lab_shipped_sidecars_on_current_kubernetes](#gap_lab_shipped_sidecars_on_current_kubernetes)).
Whether a user's operation of the plugin shows an issue is known only after
release ([question 22](#22-td_lab_user_operation_shown_by_sign_off_and_check_after_release)).

Re-evaluate this document when any of these happens:

- the run with a real volume shows faults that the Appendix does not list;
- the cycle at log level Debug shows a cause of the reset that rules out
  keeping connections alive;
- a fault fixed in one call comes back in another;
- the check after release finds an issue in a user's operation of the
  plugin.

## Risks
[Risks](#risks)

**Backward compatibility.** Preserved: the names of the volumes, snapshots and
targets that exist on the appliance; the REST module's contract; the CSI release;
the shipped sidecars, while they work; the NFS driver, except for the code
it shares with the iSCSI build and the two new methods of the driver's
interface. Those names stay on the appliance, and the
plugin stops reading some of them. New volumes and snapshots get names in
another format (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and
[44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)), and the plugin reads that format only
([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)). So a volume named `vp_` or `vb_`, a snapshot named
`sp_` or `sb_` and a snapshot ID of an earlier release stop working with
the upgrade ([risk 15](#risks)). A volume named in the hash form `vs_`
keeps working, because both formats have that form. The prefixes `v_` and
`s_` were legacy forms that the plugin only read
([question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). They become the forms of new names. Today the
plugin starts on a configuration without `idletimeout`, and then fails every
request to the appliance. Such a configuration would work, with a default of
120 s ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)).
A configuration that sets the key keeps its value. Not preserved: the
decision brings risks 1, 2, 4, 7, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 20, 21, 22 and 25. Risk 3 comes only if the
shipped sidecars fail on the lab. This document does not bring risks 5, 6,
8, 19, 23 and 24; the current code has risks 23 and 24 as well.

1. **A stage that fails where it answered success**
   ([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored)).
   Today a pod can run on a node that never logged in to its target. Such a
   pod writes to the node's disk. After the upgrade it would fail to start,
   and its data would be on the node, not on the volume. Guard: none in the
   code, but the upgrade notes would say how to find such pods.
2. **Answers that change for the same request** ([bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer),
   [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability)).
   The fixes would change answers that a sidecar acts on.
   ValidateVolumeCapabilities would refuse a capability it confirmed before.
   To a request without capabilities it would answer for the default volume
   capability, where it answered InvalidArgument
   ([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)).
   A volume ID `vb_` whose base32 does not decode got Unknown. The plugin
   would no longer read `vb_`, and would answer such an ID as one it cannot
   have made (questions [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)).
   CreateSnapshot would make a snapshot whose name is too long for
   JovianDSS under a hashed name, where it answered Internal
   (questions [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)). A clone whose intermediate snapshot would have
   too long a name would be made, where it got Internal
   ([question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long)).
   CreateVolume would answer Internal where it answered Unknown
   ([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)).
   To an ID the plugin cannot have made, the calls of questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)
   would answer NotFound, an empty list or OK where they answered
   InvalidArgument. So would ControllerUnpublishVolume
   ([question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok)).
   CreateSnapshot would answer AlreadyExists to the name of another volume's
   snapshot, where it made a second snapshot before
   ([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok)).
   ListSnapshots would answer an empty list where a snapshot ID and a
   source volume ID together match no snapshot, where it answered
   FailedPrecondition. DeleteVolume of a volume that has snapshots would
   answer FailedPrecondition in every case, where it could answer Internal
   ([question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)).
   ControllerPublishVolume would answer NotFound to a node that the
   cluster does not have, where it made a target before
   ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)).
   A repeated NodeStageVolume or NodePublishVolume that differs from what
   is mounted, in what the node compares, would answer AlreadyExists, where
   it answered OK ([question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)).
   ControllerPublishVolume would answer InvalidArgument, and NodeStageVolume
   and NodePublishVolume FailedPrecondition, to a mode the build does not
   support, where they went on ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)). The node calls would answer
   InvalidArgument to a capability without an access mode ([question 114](#114-td_plugin_node_capability_without_access_mode_answers_invalid_argument)).
   ListSnapshots would list the snapshots that the plugin did not name,
   under IDs of the form `<volume>@<snapshot>` or `sx_`, where it left them
   out ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)).
   The items of [What changes](#what-changes) name the other answers that
   change, such as that of NodeExpandVolume, which would be Unimplemented.
   The sidecar's retries would change with these answers. Guard: every
   changed answer is tested call by call and listed in the changelog.
3. **Sidecars that change the cluster.** This risk arises only if the
   shipped sidecars fail on the lab
   ([question 19](#19-td_plugin_shipped_sidecars_kept)). The newer sidecars
   would then bring RBAC rules and snapshot CRDs of their own
   ([Kubernetes CSI documentation](https://kubernetes-csi.github.io/docs/)).
   These would replace the shipped ones in a cluster that may hold
   snapshots. Guard: the upgrade follows the sidecars' own release notes,
   and runs on the lab first.
4. **A mistyped ID taken as unknown**
   ([question 5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok)).
   Suppose someone mistypes the volume handle of a static volume. When its
   PersistentVolume is deleted, DeleteVolume would delete nothing and answer
   success. The real volume would stay on the appliance. A pod that uses the
   PersistentVolume with the mistyped handle would fail to attach with
   NotFound
   ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)).
   Guard: a Warn line that names the ID.
5. **A panic that no longer restarts the process.** This document does not
   bring it. Panic recovery is left to a later record
   ([question 8](#8-td_plugin_panic_recovery_later_record)).
6. **A target restricted to its node.** This document does not bring it.
   Which initiators a target admits is left to a later record
   ([question 7](#7-td_plugin_target_access_per_node_later_record)).
7. **Multi-node writer claims refused**
   ([bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked)).
   The iSCSI build would no longer provision a claim that asks for
   ReadWriteMany. The examples ask for it
   (`deploy/example/nginx-pvc.yaml:7`, `deploy/dev/nginx-pvc.yaml:7`). The
   check sits in the controller that both builds share, with a list of modes
   for each build. The NFS build goes on provisioning such a claim, and its
   example (`deploy/example/nfs/nginx-pvc.yaml:7`) stays as it is
   ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)).
   Guard: the two examples named here are changed to ReadWriteOnce, and the
   changelog records the change. [Question 38](#38-td_plugin_dev_example_claim_changed_to_read_write_once)
   confirms it for the dev example.
8. **A new form of the node ID.** This document does not bring it. The node
   ID stays the Kubernetes node name that the manifests already pass
   ([question 6](#6-td_plugin_node_id_is_kubernetes_node_name)).
9. **NFS answers that change**
   ([question 13](#13-td_plugin_shared_code_changes_both_builds)). Both builds
   share the controller and the node's handlers (`pkg/node/nodeplugin.go`).
   That code would answer the NFS build's calls in the new way too. No lab
   run of the NFS build could show the change. Guard: none until kub-testing
   can run an NFS cycle.
10. **A rollback that cannot read a new snapshot ID**
    (questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)). After the upgrade, the ID of a
    new snapshot is its name alone. A plugin of an earlier release could
    not read it, because it looks for the volume's name behind the
    snapshot's. After a rollback, the restore and the delete of such a
    snapshot would fail. A plugin of an earlier release serves a volume
    named `v_<name>` as a legacy form ([question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). It does not read `vh_` or
    `sh_` at all (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)). Guard: the changelog names the forms, and
    a rollback is checked against the volumes and snapshots made since the
    upgrade.
11. **A plugin that no longer starts on a configuration it cannot use**
    ([crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error), [question 12](#12-td_plugin_failed_setup_ends_process)).
    A controller's `endpoint` section is unusable when its `idletimeout` is
    not a duration or it holds no address, among other faults. Today a
    controller with such a section starts, and answers every call that needs
    the appliance with the setup error. It would exit at start instead, and
    its pod would restart in a loop. No volume worked on such a configuration
    before. Guard: the error that ends the process names the setting, and the
    change is in the changelog.
12. **A snapshot create that waits on a search of the pool**
    ([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok),
    [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)).
    Every CreateSnapshot would send one more request before it makes the
    snapshot. That request searches the pool's snapshots by name. In the
    recordings, the appliance returned the whole list of 920 snapshots in 50
    to 110 ms. A search returns fewer snapshots than that. Still, a slow
    appliance would slow every snapshot create with it. A failed search would
    fail the create. Two creates of one name on two volumes at the same
    moment meet on the lock of that name, and the second answers Aborted
    ([question 83](#83-td_plugin_ctrl_create_snapshot_locks_its_name)). Kubernetes does not send such a pair. DeleteSnapshot, ListSnapshots by a
    snapshot ID and CreateVolume from a snapshot would send the same
    search, to find the volume of their snapshot ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)).
    Guard: the search is one request
    with `per_page=0`, and never walks the list page by page.
    [Testing](#testing) step 22 records the time in a pool of several
    hundred snapshots.
13. **A volume staged before the upgrade has no staged mount on the host**
    ([question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)).
    The upgrade restarts every node container. A volume staged before it
    goes on serving the pods that use it. Its staged mount is gone, as
    after any restart of the node container today. Until that volume is
    unstaged and staged again, a second pod on the same claim and node
    would not start, and its publish would answer the error of the new
    check. Guard: the upgrade notes say to drain a node, or to restart the
    pods that use volumes, when the node plugin is upgraded.
14. **A pool that a Proxmox cluster also uses**
    ([question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose)).
    Both plugins would name volumes and snapshots the same way, on purpose.
    ListVolumes would show the Proxmox cluster's volumes that are named in
    the forms the plugin reads, and ListSnapshots every snapshot of the
    pool, whatever its name ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). A DeleteVolume or a DeleteSnapshot with the ID of one of
    them would delete it, unless a clone or a snapshot keeps a volume
    ([question 93](#93-td_plugin_ctrl_volume_with_clone_or_snapshot_not_deleted)). A DeleteVolume of a clone would also delete the snapshot it was
    made from, when that snapshot is named after it ([question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone)). CreateSnapshot would answer AlreadyExists to a
    name that a snapshot of the Proxmox cluster has. The disks of one
    virtual machine each have a snapshot of the same name there, and an ID
    that is only that name does not say which one is meant. A call with
    such an ID would act on the first one that the search returns
    ([question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check)). A snapshot of that cluster can
    also have a clone named `se_` or `shv_` ([question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot)). Today
    DeleteSnapshot deletes every clone whose name starts with `s`, such a
    clone among them
    ([dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots)).
    After the fix of that finding DeleteSnapshot would still delete such a
    clone with its snapshot, and a virtual machine that uses it would lose
    it ([question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only)). It would delete the clone even when another clone keeps
    the snapshot, and then fail ([question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails)). No Testing step runs on such a pool.
    Kubernetes names its
    volumes and snapshots with UUIDs, so it would not hit a Proxmox name by
    chance. The same holds for a snapshot that any other tool made on the
    pool: Kubernetes sends a DeleteSnapshot of it only for a
    VolumeSnapshotContent made by hand with its ID. Guard: none in the code.
15. **Volumes and snapshots of an earlier release that stop working**
    (questions [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). After the upgrade the plugin would
    read the new format only. Kubernetes still holds the ID of every volume
    and snapshot that an earlier release made. Those named `vp_`, `vb_`,
    `sp_` or `sb_` would no longer be served. In a Kubernetes cluster that
    is every volume and every snapshot an earlier release made: Kubernetes
    names them `pvc-<uuid>` and `snapshot-<uuid>`, which are plain names,
    stored as `vp_…` and `sp_…`. A volume in the hash form
    `vs_` would keep working. A pod that runs on a volume that is no longer
    served would keep running. The volume could not be published again, so
    a pod that starts later, or on another node, would not get it. Such a
    snapshot could not be restored. A DeleteVolume or a DeleteSnapshot of
    one would answer OK. Kubernetes would then remove its own object, and
    the volume or the snapshot would stay on the appliance. A
    ControllerUnpublishVolume would answer OK and leave the volume attached
    to its target. A CreateVolume that is repeated across the upgrade would
    make a second volume under the new name. The NFS build shares the code
    that names a volume, so the same would hold for its volumes
    ([question 69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only))
    ([question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)). Guard: the Warn line of risk 4, which names the ID, and
    nothing else in the code. ListSnapshots lists such a snapshot under the
    ID `<volume>@<snapshot>` ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)), so a VolumeSnapshotContent made
    by hand with that ID brings it back, and a volume can be made from it.
    The changelog and the upgrade notes say that
    the release no longer serves these volumes and snapshots, that they
    stay on the appliance until someone removes them there, and how to
    bring such a snapshot back under its new ID.
16. **A publish that depends on the Kubernetes API**
    ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)). Every ControllerPublishVolume would ask the
    Kubernetes API for its node before it sends the appliance a request.
    While the API does not answer, each publish would answer Unavailable,
    and no volume would be published. A node plugin that is started
    without `--nodeid` answers a hash for its node ID
    (`pkg/node/host.go:26-52`). A publish to such a node worked before,
    and would answer NotFound. Guard: the shipped manifests pass the
    node's name as `--nodeid`, the message of the answer names the node
    and the cause, and the attacher sends a failed publish again.
17. **A plugin that no longer starts with a long pool name**
    ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)). A plugin whose configuration names a pool of
    more than 12 characters would exit at start, and its pod would restart
    in a loop. Before, it served such a pool. The pool of the shipped
    example, `Pool-0`, and that of the lab, `Pool-3` ([question 101](#101-td_lab_plugin_works_on_pool_of_its_own)), have 6 characters each. Guard: the error
    that ends the process names the pool and the limit, and the change is
    in the changelog.
18. **A format that is cut short**
    ([question 60](#60-td_plugin_node_every_command_stops_with_its_call)). The node would stop the format of a new volume when the
    time of its NodeStageVolume is up. Before, a format ran to its end,
    whatever the call's deadline. A format that is cut short can leave a
    file system half made, and the next stage then meets what the cut
    left. Guard: none in the code. The CO sets the deadline of the call.
19. **A CSI name that JovianDSS refuses**
    ([question 79](#79-td_plugin_driver_plain_name_takes_proxmox_plugin_test), [question 80](#80-td_plugin_driver_plain_name_ascii_only)). This document does not bring it. Under question
    79 a CSI name with a letter outside ASCII would have gone to JovianDSS
    as it is, and JovianDSS refuses such a volume or snapshot with 500
    `UnicodeDecodeError` (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST-scenarios.json` and `.../volumes/+volumename+/snapshots/POST-scenarios.json`, the cases
    `char-unicode-latin-create` and `char-unicode-cjk-create`). Question 80
    keeps the ASCII test, so such a name takes the form `vh_` or `sh_`, which
    JovianDSS takes. The Proxmox plugin still sends such a name as it is,
    until its test is compiled with `re.ASCII`.

20. **A call that outlasts its sidecar's timeout**
    ([question 95](#95-td_plugin_sidecar_timeouts_of_question_11_kept)). REST requests carry no deadline of the call, and
    each ends within `idletimeout`, 120 s. A publish can run past the attacher's
    60 s, with the volume's lock held. A DeleteVolume that is refused,
    removes the intermediate snapshots and deletes again sends two deletes,
    and a DeleteVolume of a clone reads the volume first and deletes its
    intermediate snapshot after ([question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone)); the longest recorded delete took
    111.9 s. The sidecar then sends the call again, and the lock answers it
    Aborted until the first call ends. Guard: none in the code until the
    later design of request deadlines in
    [ADR 0002](0002-api-v4-compliance-jdss1.md#future-work-request-deadlines); the call
    succeeds on a retry.
21. **A restore into a claim of a decimal size refused** ([question 102](#102-td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented),
    [question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)). A claim of `1G` gets a volume rounded up, larger than
    1,000,000,000 bytes. CreateSnapshot reports a snapshot's size as its
    volume's size (`pkg/controller/controllerplugin.go:723`), and Kubernetes
    takes it as the snapshot's restore size. external-provisioner v2.1.2
    refuses a restore claim smaller than that before it calls the plugin
    (`pkg/controller/controller.go:1078-1079`), so a restore claim of `1G`
    fails, where today it is provisioned. A clone is not affected. Guard:
    the guides say to ask for sizes that the block size divides, and the
    changelog names the change.
22. **More space reserved, or another block size, for new volumes**
    ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)). The block size sets what a thick volume reserves beyond
    its size. On one of the lab's pools, a thick volume of 1 GiB reserved
    1.95 times its size at 4 KiB and 1.065 times at 64 KiB
    (jdss-rest-api-spec, run `20261126-151339`); other pools reserved as
    little as 1.006 times at their default block size
    (`empirical/hurl/notes/fields/pools-system.md:66`). So a `blocksize`
    below 16 KiB can fill a pool with half as many volumes. On JovianDSS 2,
    whose default is 16 KiB, new volumes take 64 KiB, so the volumes of one
    install differ in block size from those made before the upgrade. Guard:
    the configuration guide gives the figures as an example, and the
    changelog names the change.
23. **A disk that holds data formatted after a read error** ([question 110](#110-td_plugin_node_format_left_to_mount_library_for_now)).
    The mount library decides whether to format, as today: it runs
    `blkid`, and formats when `blkid` finds no file system. `blkid` also
    reads near the end of the disk, and a read error there makes it report
    none. So a disk with an unreadable block near its end, or one whose
    session stays down past open-iscsi's `replacement_timeout` at that
    moment, can be formatted, and its data is lost. The current code has
    the same risk. Guard: none in this document. Stage 5's checks, the wait,
    the disk's session and LUN, and the read of its first 4 KiB, close
    other cases, not this one ([question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5)). The node's own decision is left for later ([Future work: the decision to format a disk](#future-work-the-decision-to-format-a-disk),
    kub-testing T25), and so is the check of the disk's SCSI ID and size
    ([question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later)). The finding is
    [dataloss_plugin_node_stage_formats_disk_after_read_error](#dataloss_plugin_node_stage_formats_disk_after_read_error).
24. **A create whose request timed out, answered Internal**
    ([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)). A REST request that times out, or an appliance that
    cannot be reached, is answered Internal ([Testing](#testing) step 11).
    Two sidecars take Internal as final. external-provisioner v2.1.2 counts
    the call as finished (`pkg/controller/controller.go:1657-1691`), so a
    claim deleted before the next try gets no CreateVolume and no
    DeleteVolume. csi-snapshotter v6.2.3 drops the annotation
    `VolumeSnapshotBeingCreated` on Internal (`snapshot_controller.go:326-331`,
    `:657-679`). A create that the appliance finishes after its request timed
    out can then leave a volume or a snapshot on the appliance that no
    Kubernetes object holds. Today's answer, Unknown, counts the same, so
    the risk is not new. Guard: none in the code. The later fix is
    kub-testing T18, which can answer Unavailable or DeadlineExceeded to a
    timeout, as [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) does when the Kubernetes API does not answer.
25. **A writable publish over a staging file system turned read-only**
    ([question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later)). From stage 5 on, a publish to a target
    path that is a mount compares it with the request ([question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)).
    When the staging file system has turned read-only by itself, the bind
    reads `ro`, and a repeated writable publish answers AlreadyExists, a
    code after which CSI tells the caller to fix its arguments, though the
    fault is the mount's. Today such a repeat answers OK. A first publish
    binds such a staging mount and answers OK, today as after the change
    ([bug_plugin_node_publish_binds_damaged_staging_mount](#bug_plugin_node_publish_binds_damaged_staging_mount)). Guard: none in the code; the message of
    the answer names what differs. The fix is left to kub-testing T26.

## Affected systems and files
[Affected_systems_and_files](#affected-systems-and-files)

**Table 7 — Affected systems** · `tbl_systems_affected`

| System | Effect of this document | Where |
|---|---|---|
| Controller | crashes, answers; CreateSnapshot checks its name against the snapshots of the other volumes ([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok)); Internal, with the cause, for a REST failure the specification names no code for ([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)); the mapping of such failures by kind left for later (T18); a list of supported access modes for each build ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)), in `pkg/common`, which the publish and the node calls check too ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)); the lookup of a publish's node among the cluster's Node objects, with the Kubernetes client libraries as new dependencies ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)); the check of the pool's name at start ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)), and of the block size `blocksize` ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)) | `pkg/controller`, `app/joviandssplugin`, `go.mod` |
| iSCSI driver | crashes, clones, publish, the form of a snapshot ID (questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)), the names new volumes and snapshots get (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)), today's forms no longer read ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)), how plain names are read back, which clones DeleteSnapshot deletes | `pkg/driver`, the iSCSI driver and the helpers it shares with NFS; `pkg/common/names.go`, the names |
| Node, iSCSI | stage, unstage, publish, the checks of requests | `pkg/node` |
| REST module | a default of 120 s for the request timeout `idletimeout` ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)); the request log line, showing each request's duration, its local port and whether its connection was reused ([question 17](#17-td_lab_debug_cycle_allowed)); the `search` of the pool's snapshot list ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)); the read of a target's volumes, which a publish needs when its attach is answered busy or its LUN number in use ([impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach)); the calls that set the size of a volume and of a NAS volume, for a volume that is made from a source and asked to be larger ([impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size)), and the read of a volume's block size for its grow | `pkg/rest/rproxy.go`, `pkg/rest/entrielisters.go`, `pkg/rest/storageapi.go`, `pkg/rest/nas_volumes.go`, `pkg/rest/targets.go`, `pkg/rest/error_catalogue.go` and its types, `pkg/rest/types_methods.go`, `pkg/common` |
| Manifests | the node's log level, the examples, `idletimeout: 120s` in the example configurations ([question 58](#58-td_plugin_example_configurations_set_idletimeout_120s)), a `--timeout` of 60 s for the attacher and of 150 s for the provisioner; the sidecars themselves only if the shipped ones fail on the lab ([question 19](#19-td_plugin_shipped_sidecars_kept)); the path of the host's `iscsiadm` as a variable of the node manifests, and a wrapper in the image that tries the usual paths when the variable is not set ([question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths)); the kubelet's directory mounted into the node container, with its mounts passed on to the host ([question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)) | `deploy/`, `deploy/container/scripts/iscsiadm` |
| Docs | install guides, upgrade notes, changelog; in the configuration guide, the section on the sidecars' timeouts, which exists and has to follow the manifests once they set the flags, and the default of `idletimeout`, and the limit of the pool's name ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)); the form of a snapshot ID (questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes), [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) and [115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)), the flag `--diskreadtimeout` ([question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag)) and the names of new volumes and snapshots (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)); that the volumes and snapshots an earlier release named in today's forms are no longer served ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)); the key `blocksize`, and the advice to ask for sizes that the block size divides (questions [102](#102-td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented) and [105](#105-td_plugin_volume_size_rounded_to_configured_block_size)); the space a small block size reserves, the block size of new volumes on JovianDSS 2, and a clone's block size ([risk 22](#risks)) | `docs/`, `docs/configuration.md`, `docs/volume-and-snapshot-naming.md`, `CHANGELOG.md` |
| Lab | beside csi-sanity, a test with a real volume and the end-to-end storage tests of Kubernetes | kub-testing |
| Unused code | the leftovers of [Dead code](#dead-code) removed in a commit of their own ([question 29](#29-td_plugin_leftover_unused_code_removed)) | `pkg/controller`, `pkg/driver`, `pkg/pluginserver`, `app/joviandssplugin` |
| Not affected | the appliance's API and the names of the objects that exist on it; the NFS driver and the NFS node code, except the code they share with the iSCSI build and the two new methods of the driver's interface ([question 13](#13-td_plugin_shared_code_changes_both_builds)); panic recovery in the gRPC server and which initiators a target admits, both left to later records (questions [8](#8-td_plugin_panic_recovery_later_record) and [7](#7-td_plugin_target_access_per_node_later_record)) | |

**Table 8 — Files that change** · `tbl_files_changed`

| File | Change | Stage |
|---|---|---|
| `pkg/driver/iscsi_driver.go` | the error of a snapshot delete; the leftovers; the search for a snapshot of [impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool); `ResizeVolume`; the name of a clone's intermediate snapshot and its delete with the clone, the `blocksize` sent with a create and taken at setup, the block size that `GetVolume` reads, the retried clone, the clones of a snapshot and the publish; the REST client's error in the driver's setup; the shared hash of a target's name | 1, 2, 3, 4, 5 |
| `pkg/driver/restwrappers.go` | `isCSISnapshot`, for [impl_plugin_driver_delete_snapshot_judges_clones_by_their_form](#impl_plugin_driver_delete_snapshot_judges_clones_by_their_form) | 4 |
| `pkg/driver/general_volume.go` | the field `BlockSize`, for [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size) | 4 |
| `pkg/rest/error_catalogue.go`, `pkg/rest/reqtypes.go`, `pkg/rest/types.go`, `pkg/rest/types_methods.go` | the tables of errors, the bodies and the types of the new calls of the REST module; the read of a volume's `volblocksize` | 4 |
| `pkg/driver/lunid.go`, `pkg/driver/snapid.go` | the leftovers; [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format), [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name) | 2, 3 |
| `pkg/driver/targetid.go`, `pkg/pluginserver/pluginserver.go` | [impl_plugin_leftover_code_removed](#impl_plugin_leftover_code_removed); in `pluginserver.go`, the error of a failed setup logged once; in `targetid.go`, the shared hash of a target's name | 2, 4, 5 |
| `pkg/common/accessmodes.go` (new) | the lists of access modes of each build and the check of a capability, for [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build) | 4 |
| `pkg/common/common.go` | the hash of a target's name that the driver and the node share, for [impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out); the comment of `idletimeout`; the key `blocksize` of the `iscsi` section | 4, 5, 6 |
| `pkg/common/names.go` (new), `pkg/driver/ids.go` (new) | the code of the segments "A name from a CSI name" and "An ID from a request", and the IDs of the segment "A snapshot from its ID", under [Code segments](#code-segments) | 3 |
| `pkg/driver/intermediate.go` (new) | the name of a clone's intermediate snapshot, for [impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long) | 3 |
| `pkg/driver/nfs_driver.go` | [impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool); `ResizeVolume` of [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size) | 3, 4 |
| `pkg/rest/entrielisters.go` | [impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name) | 3 |
| `pkg/rest/targets.go` | the read of a target's volumes, for [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach) | 4 |
| `pkg/rest/storageapi.go`, `pkg/rest/nas_volumes.go` | the calls that set the size of a volume and of a NAS volume, for [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size) | 4 |
| `pkg/driver/driver.go` | the two new methods of the interface, `FindSnapshot` and `ResizeVolume` | 3, 4 |
| `pkg/driver/lists.go` | the filters of the snapshot lists, which keep the volume's kind alone, for [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name) | 3 |
| `pkg/rest/rproxy.go` | [impl_plugin_rest_idletimeout_defaults_to_120s](#impl_plugin_rest_idletimeout_defaults_to_120s), [impl_plugin_rest_request_log_line_shows_duration_port_and_reuse](#impl_plugin_rest_request_log_line_shows_duration_port_and_reuse) | 6 |
| `pkg/controller/controllerplugin.go` | the leftovers; the IDs, the name check of CreateSnapshot and the pool's name; the items of stage 4 that change a call of the controller | 2, 3, 4 |
| `pkg/controller/listers.go` | the IDs of the entries of ListSnapshots, for [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name); [impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source) | 3, 4 |
| `pkg/controller/nodes.go` (new), `go.mod`, `go.sum` | [impl_plugin_ctrl_publish_looks_its_node_up](#impl_plugin_ctrl_publish_looks_its_node_up) | 4 |
| `app/joviandssplugin/main.go` | the leftovers; [impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process); the flag `--diskreadtimeout`, for [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts) | 2, 4, 5 |
| `pkg/common/vars.go` | `DiskReadTimeout` and its default of 60 seconds, for [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts) | 5 |
| `pkg/node/nodeplugin.go` | [impl_plugin_node_publish_checks_before_it_makes_the_target_path](#impl_plugin_node_publish_checks_before_it_makes_the_target_path); the pass of a corrupted staging path, for [impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in); the checks of a request, NodeExpandVolume, the capabilities, the lock and the log; the unstage's logout, in the iSCSI build alone | 1, 5 |
| `pkg/node/iscsi_stage.go` | [impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in); the earlier session, the wait context, the wait for the device, the check of its session and LUN and the check that it reads, and the commands; the logout in place of `ISCSiUnStageVolume`; the code of a failed read-only stage kept | 1, 5 |
| `pkg/node/host.go`, `pkg/node/publish.go`, `pkg/node/stage.go` | the read-only stage, `nouuid` for `xfs`, the mount checks, the unpublish and the unstage; the mount and the format that stop with their call; the mount flags masked in the library's error | 5 |
| `pkg/node/callmount.go` (new) | the command and the mounter of a call, for [impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call) | 5 |
| `pkg/rest/rproxy_test.go`, `pkg/rest/calls_test.go` | the unit tests that two items of stage 6 change | 6 |
| `pkg/driver/lunid_test.go`, `pkg/driver/lists_test.go`, `pkg/rest/errors_test.go`, `pkg/controller/lists_test.go`, `pkg/controller/volumes_test.go`, `pkg/driver/delete_test.go`, `pkg/common/common_test.go` | the unit tests that items of stages 3, 4 and 6 break, which the implementing agent changes in the same commit | 3, 4, 6 |
| `deploy/joviandss/iscsi/joviandss-csi-controller.yaml`, `deploy/joviandss/nfs/joviandss-csi-controller.yaml`, `deploy/dev/controller.yaml` | [impl_plugin_deploy_sidecar_timeouts_set](#impl_plugin_deploy_sidecar_timeouts_set) | 6 |
| `deploy/joviandss/iscsi/joviandss-csi-node.yaml`, `deploy/joviandss/nfs/joviandss-csi-node.yaml`, `deploy/dev/node.yaml` | the log level; the kubelet's directory and the variable for `iscsiadm` | 5, 6 |
| `deploy/container/scripts/iscsiadm` | `exec` for the host's tool, for [impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call); [impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths](#impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths) | 5, 6 |
| `deploy/cfg/cfg.yaml`, `deploy/dev/cfg.yaml` | `idletimeout: 120s`; the key `blocksize`, commented | 4, 6 |
| `docs/configuration.md`, `docs/configuration-nfs.md` | `idletimeout: 120s` in the first example, for [impl_plugin_rest_idletimeout_defaults_to_120s](#impl_plugin_rest_idletimeout_defaults_to_120s); the rest in stage 7 | 6, 7 |
| `deploy/example/pv-test.yaml`, `deploy/dev/pv-test.yaml`, `deploy/example/nfs/pv-test.yaml` | the static volume `v_pv-test`, for [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format) | 3 |
| `deploy/example/nginx-pvc.yaml`, `deploy/dev/nginx-pvc.yaml` | [impl_plugin_deploy_examples_ask_for_single_node_access](#impl_plugin_deploy_examples_ask_for_single_node_access) | 6 |
| `docs/volume-and-snapshot-naming.md`, `docs/configuration.md`, `docs/configuration-nfs.md`, `docs/architecture/README.md`, `docs/architecture/03-naming-and-identifiers.md`, `docs/architecture/04-request-flows.md`, `docs/install.md`, `docs/install-nfs.md`, `docs/talos.md`, `README.md`, `CHANGELOG.md` | [impl_docs_guides_changelog_and_upgrade_notes](#impl_docs_guides_changelog_and_upgrade_notes) | 7 |

## Testing
[Testing](#testing)

1. **A successful snapshot delete**
   ([crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error)).
   DeleteSnapshot answers OK, the controller keeps running, and the
   controller B preset runs to its end.
2. **A snapshot asked for by its ID**
   ([crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot)).
   ListSnapshots with the ID of a snapshot that exists answers one entry
   with that ID. With the ID of a snapshot that does not exist, it answers
   an empty list. With the ID of a snapshot and, as its source, the ID of
   another volume, it answers an empty list too
   ([question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). When the appliance cannot be read, it answers an error and
   does not crash. ListSnapshots without a filter lists every snapshot of
   the pool on a zvol ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)): a snapshot made by hand on the
   appliance with a name the plugin does not give, under the ID
   `<volume>@<snapshot>`; the intermediate snapshot of a clone, under
   `<source>@<clone>`; and a snapshot made by hand on a zvol whose name has
   more than 100 characters, whose two names together pass 128 bytes, under
   `sx_` and a hash. ListSnapshots by each of these IDs answers that
   snapshot, ListSnapshots by its source volume ID lists it, and a volume
   can be made from the first.
3. **The creation time of a snapshot**
   ([gap_jdss_rest_snapshot_creation_time_zone](#gap_jdss_rest_snapshot_creation_time_zone)).
   CreateSnapshot, ListSnapshots by the snapshot's ID and ListSnapshots of
   its volume answer the same creation time for one snapshot, within a second
   of the appliance's clock in UTC.
4. **A volume made from a source**
   ([bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source)).
   CreateVolume from a snapshot and from a volume answers the content source
   of the request and the volume's real size. A repeated call answers the
   same. ListVolumes reports each of the two volumes with that source, and
   no volume as cloned from itself ([question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source)). A CreateVolume without a capacity
   range makes a volume of 1 GiB ([question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib)). A volume made from a source
   with a larger size asked for has that size, and no reply gives a
   capacity of 0 ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero)). Staged in a pod, from stage 5 on, such a volume shows the
   larger size in its file system ([question 81](#81-td_plugin_node_stage_grows_file_system_to_device)). From stage 5 on, an XFS clone or restore stages
   on the node where its source is staged ([question 106](#106-td_plugin_node_xfs_mounted_with_nouuid)). In the iSCSI build, a
   CreateVolume from a source with a larger size asked for and a capability
   of SINGLE_NODE_READER_ONLY answers OutOfRange, and nothing is made on the
   appliance ([question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range)). A volume made from a source and left at
   the source's size, as a call that stopped between the clone and the
   grow leaves it, is grown by the next CreateVolume of the same request,
   which answers OK ([question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size)). The lab cannot stop a call at that point,
   so the unit tests of the item show it. A restore into a larger size
   whose capability's mount flags hold `ro` is made, and staged read-only
   without a grow: its file system keeps the size of the snapshot, and the
   stage answers OK, on a repeated stage too ([question 104](#104-td_plugin_node_read_only_mount_not_grown)).
5. **Capabilities to validate**
   ([bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability)).
   ValidateVolumeCapabilities confirms the supported capabilities asked for,
   and no others. An unsupported capability gets no confirmation and a
   message that names it. In the iSCSI build, a multi-node writer is such a
   capability. CreateVolume refuses the same capability
   ([bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked)),
   and so does ControllerPublishVolume, with InvalidArgument. NodeStageVolume
   and NodePublishVolume refuse it with FailedPrecondition ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)).
   A capability with neither a mount nor a block access type answers
   InvalidArgument in CreateVolume, ControllerPublishVolume, NodeStageVolume
   and NodePublishVolume. NodeStageVolume and NodePublishVolume answer
   InvalidArgument as well to a capability without an access mode, before
   they check its support ([question 114](#114-td_plugin_node_capability_without_access_mode_answers_invalid_argument)).
   GetCapacity with a capability of a mode the build does not support
   answers OK with an available capacity of 0 ([question 94](#94-td_plugin_ctrl_get_capacity_of_unsupported_capability_answers_zero)).
   The NFS build confirms a multi-node writer and provisions a claim for it
   ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)). The lab cannot run that case yet.
   A mount capability without an access mode is checked with
   SINGLE_NODE_WRITER, and confirmed. A block capability without an access
   mode is not confirmed, and the message names block. One without an access
   type either is checked as the default volume capability. The controller
   keeps running in each case
   ([crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode),
   questions [31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) and [89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type)).
   A request without capabilities is checked the same way and is not
   refused. csi-sanity's test of that request expects InvalidArgument and
   fails.
6. **An ID the plugin cannot have made**
   ([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument),
   [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser),
   questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok), [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)). To a made-up ID such as `fake-vol-id`:
   - ValidateVolumeCapabilities, ControllerPublishVolume and CreateVolume from
     a made-up source volume or snapshot answer NotFound;
   - ListSnapshots by a made-up snapshot ID or source volume answers an empty
     list;
   - DeleteVolume and DeleteSnapshot answer OK;
   - ControllerUnpublishVolume answers OK;
   - CreateSnapshot from a made-up source volume answers InvalidArgument.

   For a delete of such an ID the controller logs a Warn line that names
   the ID ([risk 4](#risks)).

   A snapshot ID such as `zz_x_dnBfYQ==` is in none of the forms the plugin
   reads. Such an ID is answered as a
   made-up one, and no request goes to the appliance for it. An ID with a
   known prefix and bad content behind it is answered InvalidArgument, and
   no request goes to the appliance for it either
   ([question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument)). `s_` has nothing behind its prefix, and
   the last part of `sh_a_1` does not decode. The last part of
   `vh_a_b_MEXGF---` decodes to `a.b`, but the base32 of `a.b` is `MEXGE---`
   ([question 86](#86-td_plugin_driver_sanitized_name_read_only_with_its_exact_base32)). The
   controller keeps running on all three. An ID with a prefix that the plugin no longer reads, such
   as `vp_x` or `sp_x_dnBfYQ==`, is answered as a made-up one
   (questions [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). The
   plugin asks the appliance for a volume ID such as `v_missing` and for a
   snapshot ID such as `s_missing`. Neither exists there, so each is
   answered as a missing object. DeleteSnapshot of such a snapshot answers OK, and the
   controller keeps running. Every call that requires a volume ID answers
   InvalidArgument when the ID is empty. ListSnapshots treats its two IDs as
   filters that a request may leave out. With both empty, it lists every
   snapshot. A ControllerPublishVolume without a node ID or a capability is
   answered InvalidArgument, whatever the volume ID. A CreateSnapshot without
   a name is answered InvalidArgument. The call reads its source volume ID
   before it checks the name. ControllerUnpublishVolume answers
   InvalidArgument to a request without a volume ID, as csi-sanity's test of
   it expects (csi-test v5.6.0, `pkg/sanity/controller.go:931`). It answers
   OK to a request without a node ID
   ([question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument)).
7. **A node the plugin does not know**
   ([bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked),
   [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)). A ControllerPublishVolume to a node ID that no
   Node of the cluster has, such as csi-sanity's `fake-node-id-…`, answers
   NotFound, and no request goes to the appliance for it. The csi-sanity
   test of a publish to a node that does not exist passes. A publish to a
   node of the cluster works as before. The answers to an API that fails
   and to a plugin outside a cluster are shown by unit tests with a
   stand-in for the API, not by a cycle.
8. **Publish and unpublish on the node**
   ([bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path),
   [bug_plugin_node_unpublish_leaves_target_path](#bug_plugin_node_unpublish_leaves_target_path),
   [bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated)).
   A NodePublishVolume without its volume ID, its target path or its
   capability is answered InvalidArgument and creates nothing. One that has
   all three and lacks its staging path is answered FailedPrecondition and
   creates nothing. After a
   failed node publish and after NodeUnpublishVolume, the target path does
   not exist. The node preset runs and leaves no directory behind.
9. **A block capability at stage**
   ([dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume)).
   NodeStageVolume refuses it with FailedPrecondition before any device is
   formatted, and NodePublishVolume refuses it the same way. A
   NodeStageVolume without a capability answers InvalidArgument.
10. **A handler that panics**
    ([crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery)). This case is left to
    the later record on panic recovery ([question 8](#8-td_plugin_panic_recovery_later_record)).
11. **Each kind of REST failure, from each call**
    ([bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer),
    [question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)). An appliance that cannot be reached, a refused login, a missing pool and a
    timeout each reach the CO as Internal, with the cause in the message.
    This holds wherever the specification names no code for the case.
12. **A clone named like a snapshot**
    ([dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots)).
    A clone made by hand from a plugin snapshot has a name that starts with
    `s`, such as `staging-db`. It is still on the appliance after
    DeleteSnapshot of that snapshot, and the call answers FailedPrecondition
    and names the clone. So it does for a volume that was made from the
    snapshot. A snapshot whose only clone is named in the form `se_` is
    deleted with that clone ([question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only)). Where a snapshot has such a clone
    and a clone made by hand, the first is deleted, the second stays, and
    the call answers FailedPrecondition ([question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails)). DeleteVolume of a
    volume that has a clone, or a snapshot, answers FailedPrecondition and
    names it, and nothing of the two is deleted ([question 93](#93-td_plugin_ctrl_volume_with_clone_or_snapshot_not_deleted)). DeleteVolume of a
    clone removes the intermediate snapshot it was made from, so its source
    holds no snapshot named after it. DeleteVolume of a volume restored from
    a snapshot leaves that snapshot ([question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone)).
13. **The request after a slow publish**
    ([bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request),
    [gap_jdss_rest_connection_reset_cause](#gap_jdss_rest_connection_reset_cause)). A cycle at log level Debug
    records each request's duration, its local port and whether its
    connection was reused. That record gives the later fix of the reset
    (kub-testing T19) its cause. csi-sanity's lifecycle tests may still fail
    on a reset. The step depends on a request log line that carries those
    three. Today's log line does not carry them. It is also written only once
    a reply has come, so a request that is reset leaves no such line
    (`pkg/rest/rproxy.go:102-111`). The step depends on that line for a
    request without a reply too. The step also depends on the
    Debug cycle that [question 17](#17-td_lab_debug_cycle_allowed) allows.
14. **A real volume in a real pod**
    ([gap_lab_iscsi_node_stage_with_a_real_volume](#gap_lab_iscsi_node_stage_with_a_real_volume),
    [gap_lab_iscsi_discovery_with_target_name_as_discovery_type](#gap_lab_iscsi_discovery_with_target_name_as_discovery_type),
    [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored),
    [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout)).
    The case runs once on the current code before the node is changed. That
    run records what ADR 0002 left. The case runs again after the change. The
    stage runs no discovery. Its commands, the node record and the login, are
    answered without an error, and their output is recorded. After NodeStageVolume, the staging path is a mount of the LUN's
    device. Once the pod is gone and the volume is unstaged, the node holds
    no session to the target and no node record of it, from stage 5 on. A
    run before stage 5 logs that session out by hand, or uses a new claim,
    since a stage of the same volume on that node meets the gap of
    [question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5). When the node cannot
    log in to any address of the target, NodeStageVolume fails and nothing is
    mounted. An unstage of a volume that is not staged answers OK.
15. **A stage sent twice**
    ([bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted),
    [bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock)).
    From stage 5 on, a second NodeStageVolume sent while the first runs is
    answered Aborted ([question 9](#9-td_plugin_lock_per_volume_taken)): the node's lock comes in stage 5. One sent after the first succeeded answers success, and runs
    no `iscsiadm` command, from stage 1 on ([question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage)). Both
    cases end with one session and one mount. No call answers success with
    nothing mounted.
16. **A publish under the attacher's timeout**
    ([bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete)).
    A PVC is attached on its first ControllerPublishVolume, or on a retry that
    ends with one target and one LUN on the appliance. A ControllerPublishVolume
    sent again for a volume that is attached answers OK with the same
    context, though JovianDSS answers the repeated attach busy. Sent again
    with the other `readonly` flag, it answers AlreadyExists
    ([question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok)).
17. **A target seen from another node**
    ([security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator),
    [gap_jdss_rest_target_empty_allow_list_meaning](#gap_jdss_rest_target_empty_allow_list_meaning)). The step runs as part of this work, for the
    later record on target access ([question 7](#7-td_plugin_target_access_per_node_later_record)). It shows the answer a node
    gets when it logs in to a published target whose volume is not published
    to that node.
18. **The shipped sidecars on the lab's Kubernetes**
    ([gap_lab_shipped_sidecars_on_current_kubernetes](#gap_lab_shipped_sidecars_on_current_kubernetes)).
    A PVC is provisioned, attached, mounted, snapshotted, restored and deleted
    with the shipped sidecars on CSI v1.9.0 ([question 19](#19-td_plugin_shipped_sidecars_kept)). This step is the
    evidence for the first goal of the Problem statement. If the shipped
    sidecars fail, the case is recorded with what fails. The step then runs
    again with the sidecars that replace them.
19. **A volume delete in a pool of several hundred volumes**
    ([bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete),
    [bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete)).
    DeleteVolume ends in success, not in a timeout of the REST request: on
    its first call, or on a retry of the provisioner where the call outlasts
    the provisioner's 150 s ([risk 20](#risks)). If the lab cannot bring
    the case about, the case is recorded as such. A controller whose
    configuration has no `idletimeout` takes 120 s, and serves its requests.
20. **A long snapshot name**
    ([bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes), [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit), [gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit)). A CreateSnapshot request
    carries a name of 128 characters. That is the longest name CSI lets a CO
    send. One of those characters is a dot, which the plain form does not
    take.
    The source volume's CSI name has 125 characters. In the readable form
    `sh_`, that snapshot's name would have 340 characters, more than the
    113 that a snapshot's name may have. So the snapshot takes the hash
    form `ss_`. CreateSnapshot answers OK, the ID is that name, and
    JovianDSS takes it
    (questions [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)). A snapshot name of 112 letters
    takes the hash form too, because `s_<name>` would have 114 characters.
    A name of 111 letters keeps the readable name `s_<name>`, and its ID
    has 113 bytes. It does so on a volume whose name is short and on one
    whose name has 128 characters alike. In each case
    JovianDSS takes the snapshot name the plugin makes for it. Where
    JovianDSS refuses a name the plugin let through, the result is the
    longest name it takes. A clone between two volumes whose names on
    JovianDSS have 128 characters each answers OK. Under the clone's name
    the full name of its intermediate snapshot would pass the limit, so that
    snapshot takes the hash form of the clone's CSI name, and ListVolumes
    reports the clone with its source volume ([question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long)). On the current code the first name has 211
    characters on JovianDSS and its ID has 384, and JovianDSS refuses it
    ([gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit)).
21. **The end-to-end storage tests of Kubernetes**
    ([gap_lab_kubernetes_end_to_end_storage_tests](#gap_lab_kubernetes_end_to_end_storage_tests), [question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation)). The suite passes against the
    iSCSI build deployed on the lab cluster with the shipped sidecars. A test
    that fails is traced to a fault this document fixes, or to one it leaves
    for later. Before stage 5, a test that starts a pod on the node where
    its volume's last pod ran, as the provisioning tests do with their
    reader pod, meets the gap of [question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5), and is traced to it.
22. **A snapshot name taken on another volume**
    ([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok), [risk 12](#risks),
    [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)).
    Take a snapshot of one volume. CreateSnapshot with that snapshot's name
    and another volume as its source answers AlreadyExists, and nothing is
    made under the second volume. The same request with the first volume as
    its source answers OK with the snapshot that exists. A name that only
    contains another snapshot's name is not taken for it. Neither is a name
    that matches it in another case. The search finds both, and the exact
    check keeps neither. A NAS volume's snapshot of the same name does not
    make the iSCSI build answer AlreadyExists. The time CreateSnapshot takes
    is recorded in a pool of several hundred snapshots, and so is the time
    of a DeleteSnapshot, which sends the same search
    ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)). Where the lab cannot
    bring about such a pool, the time in the largest pool it holds is the
    result. The case depends on the request log line keeping its query
    string. The query string shows the `search` that was sent. That line is
    written at Debug (`pkg/rest/rproxy.go:110-111`), so the case needs a
    cycle at that level. Two CreateSnapshot calls of one name on two
    volumes at the same moment end with one snapshot: one call makes it, and
    the other answers Aborted or AlreadyExists ([question 83](#83-td_plugin_ctrl_create_snapshot_locks_its_name)).
23. **A host without `iscsiadm` at the path given**
    ([bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path),
    [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths)).
    With the variable `ISCSIADM_HOST_PATH` set to a path that holds no
    `iscsiadm`, NodeStageVolume answers an error and nothing is mounted. With
    the variable not set, the wrapper finds the tool on the lab's hosts, and
    the volume stages. The shipped manifests set the variable to the path
    on Talos ([question 68](#68-td_plugin_node_shipped_manifests_set_talos_iscsiadm_path)), and a volume stages with them as shipped. The lab's
    hosts run Talos, so no step shows a host of another distribution.
24. **A node container that restarts while a volume is staged**
    ([bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host),
    [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)).
    After NodeStageVolume, the staging path is a mount of the LUN's device
    on the host too. After a restart of the node container it still is,
    on the host and in the new container. A second pod that uses the same
    claim on that node then starts ([question 85](#85-td_plugin_node_single_node_volume_published_to_every_pod_of_its_node)), and NodeUnstageVolume later unmounts
    the staging path. A NodePublishVolume whose staging path is not a
    mount answers an error and binds nothing.
25. **The names of new volumes and snapshots, and the IDs of old ones**
    (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)).
    A volume made after the change is named `v_<name>` on JovianDSS. One
    whose name holds another character is named `vh_`, the sanitized name,
    a `_` and the base32 of the name. One whose name is too long for those
    forms is named `vs_` and the SHA-256 of the name. A plain name of 127
    characters is one, because a volume's name has at most 128
    ([question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes)). Each is published,
    snapshotted and deleted. A volume made before the change in the form
    `vp_` or `vb_` keeps its name on the appliance, and ListVolumes no
    longer shows it ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)).
    A snapshot made after the change is named `s_<name>` on JovianDSS. One
    whose name holds another character, such as a dot, is named `sh_`, the
    sanitized name, a `_` and the base32 of the name. One whose name is too
    long for those forms is named `ss_` and the SHA-256 of the name.
    ListSnapshots answers all three, a volume can be made from each, and
    DeleteSnapshot deletes each. The ID of each is its name on JovianDSS,
    and a call with such an ID finds its snapshot and the volume it is on
    ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)).
    A snapshot made before the change in the form `sp_` or `sb_` is
    listed under the ID `<volume>@<snapshot>`, and a volume can be made
    from it under that ID ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). A call with the ID that the
    earlier release gave such a volume or snapshot is answered as one with
    a made-up ID. DeleteVolume of
    `vp_<name>` answers OK, and that volume is still on the appliance
    ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). A volume that an earlier release named `vs_` is still
    listed, published and deleted. A volume whose CSI name holds a letter
    outside ASCII, such as `ą`, is named `vh_`, the sanitized name, a `_` and
    the base32 of the name, and JovianDSS takes it ([question 80](#80-td_plugin_driver_plain_name_ascii_only)).
26. **A pool name or a block size that the plugin refuses**
    ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)). A controller whose configuration names a pool
    of 13 characters ends at start with an error that names the pool and
    the limit of 12 characters. With the lab's pool, `Pool-3`, the
    controller starts as before. A controller whose `blocksize` is 5000 ends
    at start with an error that names the key and the values JovianDSS
    takes ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)).
27. **A stage whose time runs out**
    ([bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline),
    [question 60](#60-td_plugin_node_every_command_stops_with_its_call)). A NodeStageVolume whose deadline passes while it logs in
    answers DeadlineExceeded, and no `iscsiadm` of that call is left
    running. Only a read of the device's first 4 KiB that hangs may outlive
    the call ([question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag)); the step's stage does not reach it. The same
    stage sent again ends with one session and one mount.
28. **A stage or a publish repeated with another capability**
    ([bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok),
    [question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)). After a NodeStageVolume that succeeded, a second one with
    another file system type answers AlreadyExists, and so does one with
    SINGLE_NODE_READER_ONLY in place of SINGLE_NODE_WRITER. The mount
    stays as it was. The same second stage with the same capability answers
    OK, and so does it for a capability whose mount flags hold `ro`. After a
    NodePublishVolume that succeeded, a second one to the same target path
    with another `readonly` flag answers AlreadyExists, and an identical one
    answers OK.
29. **A claim in decimal units**
    ([impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size), [question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)). A
    PersistentVolumeClaim of `1G` is provisioned on its first try, and its
    PersistentVolume holds 1,000,013,824 bytes, the next whole block of
    64 KiB, the default `blocksize`. JovianDSS holds the
    same size for the volume. A snapshot of it reports that size, and a
    restore of the snapshot into a claim of `1G` is refused by the
    provisioner, as the guides say; one into a claim of that size or larger
    is provisioned ([question 102](#102-td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented)). csi-sanity and the claims of the lab ask for
    sizes in `Gi`, which no rounding changes, so only this step shows it.
30. **A stale mount at the staging path**
    ([impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in), [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)). A volume is staged and in use, and
    its session is logged out on the node while it is mounted, so that its
    device goes and its mount stays. A NodeStageVolume sent again, as the
    kubelet sends it after its restart, unmounts the stale mount, logs in
    and mounts the volume's device again, and answers OK. The pod that held
    the old mount gets I/O errors until it is restarted. Before stage 5 the
    run logs in again under a volume in use, which is the window of
    [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5), so it uses a volume whose data the lab can lose. The same holds for
    XFS from stage 5 on, which mounts it with `nouuid` ([question 106](#106-td_plugin_node_xfs_mounted_with_nouuid)). Where
    the lab cannot bring the case about, the case is recorded as such.
31. **A pod that starts again on its node**
    ([impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out), [question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)). A pod of a claim is deleted, and once its volume
    is unstaged, another pod of the same claim starts on the same node. From
    stage 5 on, its volume is staged, the pod sees the volume's data, and
    the node holds one session to the volume's target. From stage 1 to
    stage 4, its stage answers Internal and the pod does not start, which
    the run of each stage records as the gap that question 107 accepts, and
    ends by logging the session out by hand, so that later runs on the node
    start clean. The step holds for a target of one address. With two or
    more, a second stage before stage 5 logs in on the next address and
    answers OK, and the node holds two sessions to the target.

Two things outside these steps show whether the plugin works in a user's
operation: the user's sign-off after using the plugin, and an ongoing check
after release
([question 22](#22-td_lab_user_operation_shown_by_sign_off_and_check_after_release)).

What these steps cannot reach: a node whose initiator name changes, a
failover of the appliance during a call, a host that is not Talos, a pool
that a Proxmox cluster also uses ([risk 14](#risks)): the lab works on `Pool-3`, a pool of
its own ([question 101](#101-td_lab_plugin_works_on_pool_of_its_own)); a rollback to an
earlier release ([risk 10](#risks)), and the NFS build. The later record
on target access deals with a changed initiator name. No cycle of
kub-testing can run the NFS build yet (TOOL10). When a step closes a gap and
shows a fault, the gap becomes a finding, and this document's work fixes it
([question 2](#2-td_plugin_scope_every_finding_but_later_work)). A gap that a
step closes without a fault is only recorded. The findings without a step
have no case that only the lab can show. The unit tests of their
implementation items cover them. So do the cases no step brings about: a
CreateVolume stopped between its clone and its grow ([question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size)); an attach
answered ResourceExists ([question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok)), which the recordings show JovianDSS does
not answer to a repeated attach; a request with no whole block in its
range; a source whose block size differs from the configured one, or cannot be read; a device whose sysfs entry belongs to another volume; a file system turned read-only by itself; a retry after a change of `blocksize`; a
staging path that holds another device that exists, or a mount of major 0
that is not the volume's; a session that came back under another device;
the retry of a stage whose grow failed; a read of the device that hangs,
in a call without a deadline and in one whose deadline is longer than
`--diskreadtimeout`, and a value of that flag of 0 or less; `ro` inside a flag of several
options, and a reader-only capability whose flags hold `rw`; and the value
of `blocksize` sent, which step 29 cannot tell from JovianDSS 1's own
default.

## Tactical concerns
[Tactical_concerns](#tactical-concerns)

### Open questions
[Open_questions](#open-questions)

Open: none. The numbers are kept, so that "question 75" means the same thing
everywhere. The decided questions follow.

### Tactical decisions
[Tactical_decisions](#tactical-decisions)

#### 1 `td_plugin_priorities_order_as_proposed`

**Question**
Is the order of the priorities right? The author proposed them. This document weighs the options against them.

**Decision**
Yes, the order stays as written.

**Original decision**
> 1 +

**Decided by**
the user

**References**
[Priorities](#priorities)

#### 2 `td_plugin_scope_every_finding_but_later_work`

**Question**
Which findings does this document fix? The choices:

- fix every finding;
- fix all but the eight that neither the operational stage nor compatibility needs.

**Decision**
This document fixes every finding of the Appendix but four. Questions [7](#7-td_plugin_target_access_per_node_later_record), [8](#8-td_plugin_panic_recovery_later_record), [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later) and [20](#20-td_plugin_ctrl_publish_node_not_checked) leave those four for later. [Question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) later takes the node check of question 20 in, so three are left. [Question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) later counts the paged read of [question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) as a finding left for later, so four are left again. [Question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later) later leaves the publish to a second node for later, so five are left.

**Original decision**
> 2 all for repair in palace

**Decided by**
the user

**References**
[Options considered](#options-considered)

#### 3 `td_plugin_csi_release_v1_9_0_kept`

**Question**
Which CSI release does the plugin build against? The choices:

- the latest, v1.14.0;
- v1.11.0, the minimum of the current snapshotter;
- v1.9.0.

**Decision**
v1.9.0, the release the plugin already builds against.

**Original decision**
> Compatibility with Kuernetes CSI spec 1.9 should be achieved.

**Decided by**
the user, in the first version of the Problem statement

**References**
[Problem statement](#problem-statement); [The CSI release and the sidecars](#the-csi-release-and-the-sidecars)

Code: `go.mod:6`, the specification at v1.9.0

#### 4 `td_plugin_option_repair_each_call_in_place`

**Question**
How does this document fix the plugin? The choices:

- repair each call in place;
- repair in place with one answer function;
- pass the calls through one CSI path;
- rewrite the controller, the node and the driver.

**Decision**
This document repairs each call where it fails: [aopt_plugin_iscsi_repair_each_call_in_place](#aopt_plugin_iscsi_repair_each_call_in_place).

**Original decision**
> as decision lets go with #### aopt_plugin_iscsi_repair_each_call_in_place

**Decided by**
the user

**References**
[Decision](#decision); [Options considered](#options-considered)

#### 5 `td_plugin_ctrl_delete_volume_unknown_id_answers_ok`

**Question**
What does a call answer when it gets an ID the plugin cannot have made? The choices:

- answer InvalidArgument for every such ID, as today;
- answer InvalidArgument only for an ID the appliance refuses, and otherwise answer as for a missing object;
- answer as for a missing object for every such ID.

**Decision**
DeleteVolume answers OK. Such an ID names a volume that does not exist, and for that case the specification requires OK ([DeleteVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume)). The specification gives DeleteVolume one error only, for a volume in use. Such an ID does not name a volume in use ([DeleteVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume-errors)). What the other calls answer is decided in [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects). [Question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) later answers InvalidArgument to an ID with a known prefix and bad content.

**Original decision**
> regarding question 5, for this specific case plugin should respond with Ok according to specification  
> If a volume corresponding to the specified  volume_id  does not exist or the artifacts associated with the volume do not exist anymore,  
> the Plugin MUST reply  0 OK .  
> specification defines only a single error for this call  
> [the DeleteVolume Errors table of the specification: Volume in use, 9 FAILED_PRECONDITION]  
> and particular case does not match 'in use' case, so plugin will return code 0 OK

**Decided by**
the user

**References**
[bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser)

Code: `pkg/controller/controllerplugin.go:567` (DeleteVolume), its own parse of the ID answering at `:603`

#### 6 `td_plugin_node_id_is_kubernetes_node_name`

**Question**
How can the controller tell that a node does not exist? Should the node ID take another form? The choices:

- give the node ID a new form, which the controller checks;
- keep the current form, and check only that an ID has that form;
- leave publish as it is.

**Decision**
The node ID stays the Kubernetes node name, which the manifests already pass. Whether publish checks the node is decided in [question 20](#20-td_plugin_ctrl_publish_node_not_checked), and later in [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes). The user's request is already met. The node manifest sets `KUBE_NODE_NAME` from `spec.nodeName` and passes it as `--nodeid` (`deploy/joviandss/iscsi/joviandss-csi-node.yaml:99`, `:105-109`). No manifest needs a change. `GetNodeId` (`pkg/node/host.go:26-52`) falls back to a hash only when no node ID is passed.

**Original decision**
> 6 plugin yaml files have to be changed to provide application with kubernetes physical node name  
> that can be done by  
> env: - name: NODE_NAME valueFrom: fieldRef: fieldPath: spec.nodeName  
> node plugin should be started with this --nodeid

**Decided by**
the user. The author reads the manifests as already meeting the request.

**References**
[The calls the iSCSI build serves](#the-calls-the-iscsi-build-serves)

Code: `deploy/joviandss/iscsi/joviandss-csi-node.yaml:99`, `:105-109`; `pkg/node/host.go:26-52`

#### 7 `td_plugin_target_access_per_node_later_record`

**Question**
Is a target reachable only from the node it is published to? The choices:

- give the target an allow list with the node's address;
- set up CHAP per node;
- leave it as it is.

**Decision**
A target should be reachable only from its node, through CHAP per node and one target per node. That rework takes a record of its own (kub-testing T14). This document leaves the target as it is.

**Original decision**
> 7 this is a valid concern, but it is a complex rework, because I would prefere separate chap per node and one target per node  
> please add apropriate note to ussues so we can get back to it later, it deserves separate adr

**Decided by**
the user

**References**
[security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator)

Code: `pkg/driver/iscsi_driver.go:614-619`, the target made with no allow list

#### 8 `td_plugin_panic_recovery_later_record`

**Question**
Does the gRPC server recover a panic? The choices:

- recover it, so that a panic fails only one call;
- do not recover it, so that the process restarts.

**Decision**
A record of its own decides it (kub-testing T15). This document leaves the server as it is.

**Original decision**
> 8 this thing deserves separate adr

**Decided by**
the user

**References**
[crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery)

Code: `pkg/pluginserver/pluginserver.go:70`, the server with no recovery

#### 9 `td_plugin_lock_per_volume_taken`

**Question**
Does the plugin answer Aborted to a second call on a volume while the first call on it is still running? The choices:

- take the lock and answer Aborted;
- take it and wait for the first call;
- leave the order of calls to the sidecars.

**Decision**
The controller and the node take the lock per volume. The plugin answers Aborted to a second call on a volume while the first is still running. With the sidecars' new timeouts, a retry rarely overlaps its first call. When one does, the lock answers it. A later change may replace the lock.

**Original decision**
> 9 there will be no concurrent calls, locking is fine, later will be reworked

**Decided by**
the user. The author reads "locking is fine" as the lock that answers Aborted, the first of the two choices that take the lock.

**References**
[bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken), [bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock)

Code: `pkg/controller/controllerplugin.go:228-260` (`lockVolume`, `unlockVolume`, unused today, as is the map they keep the volumes in, `volumesInProcess`, `:97`, which nothing makes); `pkg/node/nodeplugin.go:99-232`

#### 10 `td_plugin_rest_connections_kept_alive_reset_fix_later`

**Question**
What does the REST module do when a reused connection is reset? The choices:

- keep no connections alive;
- send a request again on a new connection after a reset;
- both.

**Decision**
Connections stay kept alive. A cycle at Debug records the cause of the resets ([question 17](#17-td_lab_debug_cycle_allowed)). The fix is left for later (kub-testing T19).

**Original decision**
> 10 keep connections alive  
> 1 the reset fix goes to later work, add an issue

**Decided by**
the user. The "1" answered the author's question of where the fix of the reset goes.

**References**
[bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request)

Code: `pkg/rest/rproxy.go:222`, the transport with kept-alive connections

#### 11 `td_plugin_timeouts_config_key_and_sidecar_flags`

**Question**
How long may one REST request take, and how long one CSI call? The choices, which do not exclude each other:

- give `idletimeout` a default;
- set a timeout per kind of request;
- use the deadline of the CSI call;
- set a `--timeout` for the attacher and the provisioner.

**Decision**
The key `idletimeout` already sets how long a whole REST request may take (`pkg/rest/rproxy.go:223`). It gets a default of 120 s. That is longer than the slowest volume delete recorded, 112 s. No new key is added. The manifests set the `--timeout` of the attacher to 60 s and that of the provisioner to 150 s. A single request that hangs then fails in the plugin before the provisioner gives up. The timeout bounds each request alone, so a call that sends several slow requests can still outlast the provisioner's wait. At the median, a publish's requests take about 10 s and 14 s (Table 14), so 60 s covers a normal publish. A request that hangs outlives the attacher's call. Until that request ends, the lock of [question 9](#9-td_plugin_lock_per_volume_taken) answers the attacher's retry Aborted. The REST requests do not get the deadline of the CSI call. ADR 0002 leaves that to a later design of the REST client. [Question 58](#58-td_plugin_example_configurations_set_idletimeout_120s) later sets the shipped example configurations to 120 s as well.

**Original decision**
> 11  there should be dedicated property in config, that will be regulating this issue  
> 2 go with your values  
> also there is a document on configuration, please provide a note there, maybe be create a separate section for configuration of a sidecar with description of timeout issue  
> 3 give 120

**Decided by**
the user. The "2" took the timeouts the author proposed. The "3" chose a default of 120 s for `idletimeout` over a new key.

**References**
[bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete), [bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete)

Code: `pkg/rest/rproxy.go:185-188` (`idletimeout` read, no default) and `:223`; the sidecars' arguments in `deploy/joviandss/iscsi/joviandss-csi-controller.yaml:146-175`

#### 12 `td_plugin_failed_setup_ends_process`

**Question**
What does the plugin do at start when its setup fails or is incomplete? The choices:

- end the process with the error;
- start and answer every call with it.

**Decision**
The process ends with the error. This holds for each setup fault the plugin passes over today: the server's error, a missing `iscsi` section, for which setup returns no error at all, and the REST client's error. Today the plugin starts in spite of the REST client's error.

**Original decision**
> 12 ends process with error

**Decided by**
the user. The author counts the REST client's setup error among them, because ADR 0002 leaves it to this document to make the start fail on that error. The NFS driver's setup drops the same error (`pkg/driver/nfs_driver.go:512`), in code that the NFS build keeps ([question 13](#13-td_plugin_shared_code_changes_both_builds)).

**References**
[crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error); [ADR 0002, Relationship to other designs](0002-api-v4-compliance-jdss1.md#relationship-to-other-designs)

Code: `app/joviandssplugin/main.go:124-126`; `pkg/controller/controllerplugin.go:182-200`, `:221`; `pkg/driver/iscsi_driver.go:430`

#### 13 `td_plugin_shared_code_changes_both_builds`

**Question**
Does the NFS build stay as it is when the code both builds share changes? The choices:

- change both builds where the code is shared;
- change the iSCSI build only.

**Decision**
Both builds change where they share code. Elsewhere the NFS paths stay as they are. [Question 76](#76-td_plugin_driver_volume_resize_method_added) later has the NFS driver implement the two new methods of the driver's interface.

**Original decision**
> 13 change both

**Decided by**
the user

**References**
[Options considered](#options-considered)

Code: the code both builds share in `pkg/controller` and `pkg/driver`

#### 14 `td_plugin_node_iscsi_code_kept`

**Question**
Does the node keep its own iSCSI code? The choices:

- keep it and fix it;
- replace it with `csi-lib-iscsi`.

**Decision**
The node keeps its own iSCSI code, and this document fixes it. An entry in the tracker proposes a move to `csi-lib-iscsi` (kub-testing T16).

**Original decision**
> 14 please keep current code, but create issue with proposition to migrate to kubernates natic csi lib iscsi

**Decided by**
the user

**References**
[The node path](#the-node-path)

Code: `pkg/node/iscsi_stage.go`, its 194 lines

#### 15 `td_lab_compatibility_shown_by_sanity_e2e_and_operation`

**Question**
What shows that the plugin complies? The choices:

- csi-sanity and one real pod;
- also the end-to-end storage tests of Kubernetes.

**Decision**
Three things show that the plugin is compatible with CSI v1.9.0: csi-sanity's presets pass, the end-to-end storage tests of Kubernetes pass, and a user runs the plugin without any issue. [Question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) later has the plugin fail one csi-sanity test on purpose, and [question 10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later) leaves a connection reset that can fail two.

**Original decision**
> 15 leave it open  
> compatibility means that sanity pass, storage tests pass, and there are no issues with operation by user

**Decided by**
the user. Their second answer settled what the first left open.

**References**
[Options considered](#options-considered); [gap_lab_kubernetes_end_to_end_storage_tests](#gap_lab_kubernetes_end_to_end_storage_tests)

#### 16 `td_plugin_delete_snapshot_crash_fix_in_first_stage`

**Question**
Is the DeleteSnapshot crash fixed before the work of this document starts? The choices:

- fix it in one commit before the first stage, so that ADR 0002 can be accepted first;
- fix it inside this document's first stage.

**Decision**
Stage 1 of this document fixes the crash. ADR 0002 is accepted without waiting for that fix.

**Original decision**
> 16 Please mark adr 0002 as accepted(it is impleented already), fix of delete snapshot will go in implementation of 0003

**Decided by**
the user

**References**
[Relationship to other designs](#relationship-to-other-designs)

Code: `pkg/driver/iscsi_driver.go:524` (DeleteSnapshot)

#### 17 `td_lab_debug_cycle_allowed`

**Question**
May a lab cycle run the plugin at log level Debug? The choices:

- yes, once the request log line shows each request's duration, its local port and whether its connection was reused;
- no, and the cause of the resets stays unknown.

**Decision**
Yes, once the request log line shows each request's duration, its local port and whether its connection was reused.

**Original decision**
> 17 yes, debug is accepted

**Decided by**
the user

**References**
[gap_jdss_rest_connection_reset_cause](#gap_jdss_rest_connection_reset_cause)

Code: `pkg/rest/rproxy.go:111`, the request log line

#### 18 `td_plugin_ctrl_rest_failure_without_spec_code_answers_internal`

**Question**
What does a call answer when its REST request fails and the specification gives no code for that failure? The choices:

- answer Internal, with the cause in the message;
- answer a code chosen for each kind of failure.

**Decision**
The call answers Internal, with the cause of the REST error in the message. Mapping the REST codes to gRPC codes by kind of failure is left for later, under kub-testing T18.

**Original decision**
> 18 problem statement was update, this question have to be reconsidered  
> regarding question 18, please go with Internal error  
> and create an issue describing the problem and the fact that later mapping between rest errors and grpc response codes have to be restored

**Decided by**
the user. The first answer reopened the question, and the later answers settled it.

**References**
[How the controller reads REST errors](#how-the-controller-reads-rest-errors); [bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer); [Risks](#risks), risk 24

Code: the switches from REST codes to answers in `pkg/controller/controllerplugin.go`, one per call (Table 3)

#### 19 `td_plugin_shipped_sidecars_kept`

**Question**
Which csi-snapshotter does the plugin ship? The choices:

- ship v8.0.2: the documentation lists it as the last release with v1.9.0 as its minimum;
- ship a later release: it names a minimum above v1.9.0;
- keep the shipped v6.2.3.

**Decision**
The plugin keeps shipping its current sidecars as long as the lab shows them working. Among them is csi-snapshotter v6.2.3.

**Original decision**
> 19 if current settup is working --- let it be

**Decided by**
the user

**References**
[The CSI release and the sidecars](#the-csi-release-and-the-sidecars)

Code: the sidecar images in `deploy/joviandss/iscsi/joviandss-csi-controller.yaml:146`, `:156`, `:170` and `deploy/joviandss/iscsi/joviandss-csi-node.yaml:69`

#### 20 `td_plugin_ctrl_publish_node_not_checked`

**Question**
Does ControllerPublishVolume check that the node exists? csi-sanity tests it in one test, "should fail when the node does not exist" (csi-test v5.6.0, `pkg/sanity/controller.go:833-863`). That test creates a volume and publishes it to a node ID that csi-sanity makes up. It expects NotFound. The made-up ID is `fake-node-id-` and the first ten characters of a UUID (`pkg/sanity/util.go:63-65`). It holds only lower-case letters, digits and hyphens, as a Kubernetes node name does. So a check of the ID's form cannot refuse it, and the plugin has to know which nodes exist. The csi-sanity binary has no flag that changes the made-up ID (`cmd/csi-sanity/main.go:74-95`). Only a program that uses csi-sanity as a library can replace it (`pkg/sanity/sanity.go:160-163`).

The other publish tests do not test the node. They send no node ID, a made-up node ID with a made-up volume ID, or the node ID that the plugin's own NodeGetInfo answers (`controller.go:740-831`, `:1784-1826`). The test of a publish without a node ID sends no capability either (`:751-761`). After a publish that succeeds, csi-sanity's cleanup sends ControllerUnpublishVolume with the node ID of that publish (`pkg/sanity/resources.go:279-289`). Today the publish to the made-up node succeeds, so the cleanup unpublishes with the made-up node ID.

The choices:

- look the node's name up among the cluster's Node objects;
- check nothing.

**Decision**
This document does not make ControllerPublishVolume check that the node exists. That check is left for later, under kub-testing T17. One csi-sanity test keeps failing as a result. Under [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), ControllerPublishVolume answers InvalidArgument to a request without a node ID. Today it checks no node ID at all. [Question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) develops this decision: the check is made by this document after all. The name of this decision stays, and says what was decided on 2026-11-24 ([question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept)).

**Original decision**
> 20 check nothing, it will be reworked later, you can mark it for issues

**Decided by**
the user

**References**
[bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked)

Code: `pkg/controller/controllerplugin.go:884`, `pkg/driver/iscsi_driver.go:594`

#### 21 `td_plugin_ctrl_unknown_ids_answered_as_missing_objects`

**Question**
Do the calls other than DeleteVolume answer an ID the plugin cannot have made as they answer an object that does not exist? The choices:

- answer it so in every call that takes an ID;
- answer it so in DeleteVolume only.

**Decision**
Yes. ValidateVolumeCapabilities and ControllerPublishVolume answer NotFound to such an ID, and so does CreateVolume when its source has one. ListSnapshots answers an empty list, and DeleteSnapshot answers OK, as DeleteVolume does ([question 5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok)). These calls answer InvalidArgument to an empty volume ID, a missing node ID or a missing capability. They check for these before they read the ID. For ValidateVolumeCapabilities, [question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) later decides otherwise on a missing capability: that call uses the default volume capability. An ID that the appliance's name rules refuse is one the plugin cannot have made. The calls answer it the same way, and send no request to the appliance. The same goes for a snapshot ID whose snapshot part is in none of the forms the plugin reads (Table 1). [Question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) later decides an ID with a known prefix and bad content: it is answered InvalidArgument. [Question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) later makes a snapshot's ID its name alone, and [question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later changes the forms the plugin reads. [Question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) later keeps InvalidArgument for a CreateSnapshot whose source has such an ID.

**Original decision**
> grate, so we gona reply with notfound for requests with volume_id that is not valid  
> if volume_id is emply node id and no capability we will reply with invalid argument

**Decided by**
the user, on the csi-sanity expectations the author listed. The author takes the user's "not valid" to include two kinds of ID: an ID the appliance's name rules refuse, and a snapshot ID whose snapshot part is in none of the forms the plugin reads (Table 1).

**References**
[How the plugin names volumes and snapshots](#how-the-plugin-names-volumes-and-snapshots); [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument)

Code: `pkg/controller/controllerplugin.go:977` (ValidateVolumeCapabilities), `:874` (ControllerPublishVolume), `:361` and `:373` (the source of CreateVolume), `:773` (ListSnapshots), `:730` (DeleteSnapshot); the parsers `pkg/driver/lunid.go:158-163` and `pkg/driver/snapid.go:118-147`

#### 22 `td_lab_user_operation_shown_by_sign_off_and_check_after_release`

**Question**
What shows that the plugin runs without issues when a user operates it? Compatibility with CSI v1.9.0 needs a user to operate the plugin without issues ([question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation)). Nothing in the code or the evidence says what counts as an issue, how long the plugin is watched, or who judges. No step of [Testing](#testing) covers it. The choices:

- run a fixed workload on the lab for a set number of days, with no failed event on any PVC;
- take the user's sign-off after they have used the plugin;
- keep checking the plugin after release, outside Testing.

**Decision**
Two things show it: the user's sign-off after using the plugin, and an ongoing check after release, outside Testing. This document adds no lab run with a fixed workload.

**Original decision**
> on question 22
> - your own sign-off after using the plugin;
> - an ongoing check after release, outside Testing.

**Decided by**
the user

**References**
[Options considered](#options-considered), [Testing](#testing)

#### 23 `td_plugin_ctrl_unpublish_of_missing_volume_answers_ok`

**Question**
What do ControllerUnpublishVolume and CreateSnapshot answer to an ID the plugin cannot have made? Both answer InvalidArgument today (`pkg/controller/controllerplugin.go:963`, `:675`). They are not among the calls [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) lists. csi-sanity has no test of either call with such an ID. Its test of a CreateSnapshot without a name does send a made-up source, though (`pkg/sanity/controller.go:1346`). Following question 21, ControllerUnpublishVolume would answer NotFound, while the specification says the plugin SHOULD answer OK when the volume can be regarded as unpublished. Following question 21, CreateSnapshot would answer NotFound for the missing source, while [question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal) gives Internal where the specification names no code. The choices:

- answer OK from ControllerUnpublishVolume and NotFound from CreateSnapshot;
- answer NotFound from both;
- keep InvalidArgument from both, as today.

**Decision**
ControllerUnpublishVolume answers OK to a volume that does not exist. It treats an ID the plugin cannot have made as such a volume. [Question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) later takes an ID with a known prefix and bad content out of that, and answers it InvalidArgument. The attacher keeps the VolumeAttachment until the call answers OK, even after a failed attach. The PersistentVolume stays with it ([The CSI release and the sidecars](#the-csi-release-and-the-sidecars)). As [question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument) decides, ControllerUnpublishVolume answers InvalidArgument to a request without a volume ID and OK to one without a node ID. CreateSnapshot answers InvalidArgument to an ID the plugin cannot have made, as today. It reads the source volume ID before the name. It answers InvalidArgument to a missing source, to a source ID the plugin cannot have made, and to a missing name. csi-sanity's test of a request with no name and a made-up source (csi-test v5.6.0, `pkg/sanity/controller.go:1346`) therefore gets the InvalidArgument it expects. When the source ID is in a form the plugin reads but its volume does not exist, CreateSnapshot still answers FailedPrecondition, as today (Table 3). CreateSnapshot does not check the name today, so that check is new ([crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty)).

**Original decision**
> on 23, yes, missing names get checked first  
> source ID first then name, go with invalid argument  
> 1 reply with Ok for unpublish for volumes that do not exists or shows id is empty

**Decided by**
the user. The first answer was InvalidArgument for both calls. After the author showed how the attacher handles a failed detach, the user answered "1" again for ControllerUnpublishVolume, and that answer replaced the first one.

**References**
[bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty); [ControllerUnpublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerunpublishvolume), [CreateSnapshot Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createsnapshot-errors), [external-attacher v3.1.0](https://github.com/kubernetes-csi/external-attacher/blob/v3.1.0/pkg/controller/csi_handler.go)

Code: `pkg/controller/controllerplugin.go:954-974` (ControllerUnpublishVolume), `:654-727` (CreateSnapshot)

#### 24 `td_plugin_driver_snapshot_id_within_128_bytes`

**Question**
What does the plugin answer when a snapshot's ID would be longer than 128 bytes? The ID is the snapshot's name, then `_`, then the base64 of its volume's name on JovianDSS. It can reach 416 characters, while CSI allows 128 ([bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes)). The names Kubernetes generates give an ID of 113: a snapshot named `snapshot-<UUID>` of a volume named `pvc-ns-<UUID>`. Those names come from the prefixes the manifests set (`deploy/joviandss/iscsi/joviandss-csi-controller.yaml:150`) and from the snapshotter's default. The choices:

- refuse such a snapshot with an error that names the limit;
- give only the long IDs a shorter form that has its own prefix, and keep parsing the existing IDs.

**Decision**
The code changes so that a snapshot's ID is never longer than 128 bytes, whatever names the CO gives. An ID that would be longer takes a shorter form with a prefix of its own. This is the second choice. The plugin still parses an ID in today's form, as [Backward compatibility](#risks) requires. With the prefixes the manifests set, the names Kubernetes generates give an ID of 113 bytes in today's form. What changes describes the shorter form. [Question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) later makes the ID the snapshot's name alone, and the shorter form is then the hash form `ss_`. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later ends the parsing of an ID in today's form.

**Original decision**
> 2 code have to be changed to make sure that snapshot name will not exceed 128 bytes

**Decided by**
the user: "2" answered the author's question on IDs over 128 bytes. The author read the user's "snapshot name" as the snapshot's ID, which is what CSI limits to 128 bytes. Backward compatibility led the author to add that existing IDs keep parsing.

**References**
[bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes), [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit), [Testing](#testing) step 20

Code: `pkg/driver/snapid.go:30-61` (`NewSnapshotDescFromName`)

#### 25 `td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok`

**Question**
What does ControllerUnpublishVolume answer to a request without a volume ID? The answer to [question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) mentions an empty ID, and a request can lack the volume ID, the node ID, or both. An empty node ID is allowed. The specification then asks the plugin to unpublish the volume from every node ([ControllerUnpublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerunpublishvolume)). Since a volume has one target whatever the node, the plugin does that today and answers OK. An empty volume ID is a missing required field. The specification's Error Scheme gives InvalidArgument for it. csi-sanity's one test of the call itself sends an empty volume ID and expects InvalidArgument (csi-test v5.6.0, `pkg/sanity/controller.go:931`). Its cleanup also sends the call after every publish, with the real IDs, and fails the test on any error (`pkg/sanity/resources.go:279-289`). The choices:

- answer InvalidArgument, as today: csi-sanity's test passes;
- answer OK: csi-sanity's test fails.

**Decision**
ControllerUnpublishVolume answers OK to a request without a volume ID, and OK to a request without a node ID. [Question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument) develops this decision. It answers InvalidArgument to a request without a volume ID, and it keeps OK for a request without a node ID. This decision keeps its name, which says what was decided here ([question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept)).

**Original decision**
> 25 if volume_id is missing return Ok, for node id --- Ok regarding the node

**Decided by**
the user, with the failing csi-sanity test named in the choices

**References**
[question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument), which develops this decision; the specification's [ControllerUnpublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerunpublishvolume)

Code: `pkg/controller/controllerplugin.go:963`, where the request's volume ID is read

#### 26 `td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes`

**Question**
Does the NFS build keep accepting a claim for ReadWriteMany? Such a claim asks for a volume that several nodes can use. This document makes CreateVolume and ValidateVolumeCapabilities refuse an access mode that is not in the controller's list of supported modes. The iSCSI and the NFS build share that controller and that list. The list holds only the two single-node modes. The check would therefore also refuse ReadWriteMany in the NFS build. The NFS build accepts it today, and its example claim asks for it. Going by its code, the NFS build lets several nodes use one volume. Its publish sends nothing to the appliance and only answers the path of the share. Each node mounts that share. No run has shown this, because the lab cannot run the NFS build yet (kub-testing TOOL10). The choices:

- refuse it in both builds: the NFS build no longer provisions a claim for ReadWriteMany, and the NFS example changes to ReadWriteOnce;
- refuse it in the iSCSI build only: the NFS build gets its own list with the multi-node modes in it and keeps provisioning such a claim.

**Decision**
The NFS build accepts ReadWriteMany. It gets its own list of supported access modes. That list holds the two single-node modes and the multi-node modes. The NFS build keeps provisioning a claim for ReadWriteMany. The iSCSI build keeps the two single-node modes and refuses the rest. The NFS build does not work at present. Its list is there for when the build is repaired ([Future work: the NFS build](#future-work-the-nfs-build)).

**Original decision**
> nfs should accept readwritemany  
> currently nfs is broke, but soon it will be fixed

**Decided by**
the user. The author reads the choice the user took as also putting the two other multi-node modes in the NFS list: MULTI_NODE_READER_ONLY and MULTI_NODE_SINGLE_WRITER.

**References**
[bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked), [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability); [Risks](#risks), risk 7; [question 13](#13-td_plugin_shared_code_changes_both_builds)

Code: `pkg/controller/controllerplugin.go:80-88`, the one list of both builds; `pkg/driver/nfs_driver.go:712-718` and `pkg/node/nfs_stage.go:69`, the publish and the mount of the NFS build; `deploy/example/nfs/nginx-pvc.yaml:7`

#### 27 `td_plugin_driver_legacy_prefixes_read_as_own`

**Question**
Does a call ask the appliance about a volume ID with the prefix `v_` or a snapshot ID with the prefix `s_`, or does it answer such an ID as a missing object without asking? The parsers read both prefixes, and no code writes either. Table 1 listed only the plain, base32 and hash forms. Going by that table, [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) answers such an ID as a missing object, without a request to the appliance. A volume that has such a name could then no longer be published or deleted. The code and its tests read `v_` as the plugin's own (`pkg/driver/lunid_test.go:19`, `pkg/driver/delete_test.go:394`). No commit in the history of the current code writes either prefix. The branch `helm` once held code that wrote `s_` (commit `1ac1b2c`, removed by `f452e1c`). Neither commit is an ancestor of the current code. That does not rule out a release from before the repository's history. The choices:

- treat them as the plugin's own legacy forms, read and never written: a call asks the appliance, as today;
- treat them as IDs the plugin cannot have made: a call answers them as missing objects, without asking the appliance.

**Decision**
The prefixes `v_` and `s_` are legacy forms of the plugin's own. The plugin reads them and never writes them, and Table 1 lists them. A call on an ID in such a form asks the appliance, as today. If the volume or snapshot does not exist there, the call answers as [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) answers a missing object. A descriptor in the form `s_` holds an empty name, as one in the hash form does. The fix of [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty) therefore covers it too. [Question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) later makes `s_<name>` the form of a new snapshot, with its name behind the prefix. [Question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) does the same for `v_<name>` and a new volume. [Question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) later answers InvalidArgument to an ID with nothing behind such a prefix.

**Original decision**
> yes, add it as question 27

**Decided by**
the user. The author set out what each choice accepts and refuses and proposed the first one, and the user took it.

**References**
[How the plugin names volumes and snapshots](#how-the-plugin-names-volumes-and-snapshots), Table 1; [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects); [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty); [Backward compatibility](#risks); [Testing](#testing) step 6

Code: `pkg/driver/lunid.go:138-140` and `pkg/driver/snapid.go:86-88`, the two prefixes read; `pkg/driver/lunid_test.go:19`, `pkg/driver/delete_test.go:394`

#### 28 `td_plugin_ctrl_create_snapshot_name_checked_on_pool`

**Question**
Should CreateSnapshot refuse a snapshot name that another volume already uses? The finding is [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok). Today CreateSnapshot makes a second snapshot under the new volume and answers OK. The specification and csi-sanity (csi-test v5.6.0, `pkg/sanity/controller.go:1388`) expect AlreadyExists. The question was open for two reasons:

- Kubernetes never sends such a request. csi-snapshotter names each snapshot `snapshot-<UID>` of its VolumeSnapshot, and a VolumeSnapshot's source cannot change.
- The fix costs every snapshot create, since JovianDSS keeps a snapshot's name within its volume.

The choices:

- fix it: CreateSnapshot answers AlreadyExists, and csi-sanity's test passes;
- leave it for later, as a third exception to compatibility with CSI v1.9.0.

**Decision**
Fix it. Before CreateSnapshot makes a snapshot, it checks the exact name it would give it against every snapshot of the pool. If another volume has a snapshot of that name, CreateSnapshot answers AlreadyExists and makes nothing. If the same volume has a snapshot of that name, CreateSnapshot reads it back and answers with it, as today. [Question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) later makes the name depend on the volume, and question 55 asks what the check then looks for. [Question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form) later answers it: the name depends on the snapshot's name alone again.

The check is one request. `GET pools/<pool>/snapshots` takes a `search` parameter, so JovianDSS sends only the snapshots whose name matches. `per_page=0` gets them all in one reply. The recordings show three things the check has to allow for:

- JovianDSS treats `search` as a pattern, matches it anywhere in the name and ignores case. The reply can hold other names, so the plugin keeps only the entries whose name is exactly its own.
- The list holds the snapshots of zvols and of NAS volumes (datasets) together. The implementation has to tell them apart by the parent's type in each entry: 4 for a zvol, 1 for a NAS volume. Only a snapshot of the build's own kind counts as having the same name: a zvol's snapshot for the iSCSI build, and a NAS volume's for the NFS build. The NFS build's CreateSnapshot runs in the same controller.
- Reading the list page by page can skip or repeat a snapshot. One reply with `per_page=0` returns each snapshot once.

The plugin's names hold only letters, digits, `_` and `-`. `search` treats none of them as special. The plugin already reads the same list at `pools/<pool>/volumes/snapshots`. The recordings show that this path takes the same `search`. The REST module gains one call, on `pools/<pool>/snapshots`, and `GetSnapshotsEntries` stays as it is ([impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name)).

**Original decision**
> regarding question 28, I believe that exact snapshot name have to be checked before completing operation
> I joviandss there is a rest api pools/+poolname+/snapshots/GET

and, for the implementation:

> please add to adr question 28 that during implementation, nas-volumes(datasets) snapshots have to be destinguished from zvols snapshot

**Decided by**
the user, who chose the fix, named the call to use, and asked the implementation to tell the snapshots of NAS volumes apart from those of zvols. The author reads two things from the recordings in jdss-rest-api-spec and from that request: how `search` and `per_page=0` behave, and that only a snapshot of the build's own kind counts.

**References**
[bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok), [rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists](#rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists), [risk 12](#risks), [Testing](#testing) step 22; jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp` and `.../pools/+poolname+/volumes/snapshots/GET.tsp`

Code: `pkg/controller/controllerplugin.go:675-712` (CreateSnapshot); `pkg/rest/entrielisters.go:51`, the list of the pool's snapshots, read today without `search`

#### 29 `td_plugin_leftover_unused_code_removed`

**Question**
Should this document delete the leftover code that nothing uses? These are the items that [Dead code](#dead-code) marks *a leftover*: four functions, an interface, nine fields, eleven constants, two variables and three checks. Live code does the job of each, or nothing needs it. Neither goal of the Problem statement needs them removed, and no call answers differently with or without them. Leaving them keeps code that looks live and is not.

**Choices**

- remove them in a commit of their own;
- leave them for later, so that the list stays as information.

**Decision**
This document removes them, in a commit of their own. Every item that [Dead code](#dead-code) marks *a leftover* goes. The diffs there remove 163 lines in seven files. The items marked *used by the repair* and *for later work* stay. With a configuration the plugin cannot use, the log then shows one REST setup error, not two. In the iSCSI build without an `iscsi` section no driver is built, and the log then shows none.

**Original decision**
> 29 yes, mark it for deleteion

**Decided by**
the user

**References**
[Dead code](#dead-code); [question 41](#41-td_docs_dead_code_list_holds_other_unused_items), which put more items on that list

#### 30 `td_plugin_rest_priority_6_allows_calls_callers_need`

**Question**
Does priority 6 let the REST module gain the `search` that [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) needs? Priority 6 said the module changes only where its own behaviour is the fault. The `search` of the pool's snapshot list is not a fault of the module. It is a parameter the controller needs and the module lacks. The choices:

- keep the wording, and accept that question 28 goes beyond it;
- widen it to the calls and parameters a caller needs.

**Decision**
Widen it. This document also changes the REST module where a caller needs a call or a parameter the module lacks, such as the `search` of question 28. The module's codes and its existing calls keep their behaviour.

**Original decision**
> please whiden priority 6, so that search call can be implemented

**Decided by**
the user

**References**
[Priorities](#priorities), priority 6; [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)

#### 31 `td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default`

**Question**
Should ValidateVolumeCapabilities refuse a capability that has no access mode? Today such a request crashes the controller once the volume is found to exist (`pkg/controller/controllerplugin.go:1008`, `:1011`). A request with no capabilities at all is answered InvalidArgument today (`:1003-1005`). The specification makes the capabilities, and the access mode of each, required fields.

**Choices**

- fix the crash and answer InvalidArgument to both requests, as the specification gives for a missing required field;
- fix the crash and use the default volume capability for a capability without an access mode only;
- fix the crash and use the default volume capability for both requests;
- leave the crash to the later record on panic recovery.

**Decision**
This document fixes the crash ([crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode)). ValidateVolumeCapabilities uses the plugin's default volume capability where a request gives none. It does so for a capability without an access mode, and for a request with no capabilities at all. It checks the default as it checks a capability that the request gives. It refuses neither request. The other calls keep answering InvalidArgument to a request without a capability ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)).

Two things follow from the decision. csi-sanity's test "should fail when no volume capabilities are provided" expects InvalidArgument (csi-test v5.6.0, `pkg/sanity/controller.go:664-683`). It passes today, and it fails once the default is used. In this one call the plugin also departs on purpose from [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument). What changes describes the default capability.

**Original decision**
> regarding issue 31  
> crash is unaceptable it have to be fixed  
> if no capability is provided default volume capability should be used

and, on which request gets the default:

> Also no capabilities

**Decided by**
the user, twice. The first answer chose the fix and the default. The author then put three readings of it: the default for a missing access mode only, the default also for a request with no capabilities, and InvalidArgument for both. The choices named the csi-sanity test that fails and the fields the specification requires. The user took the second of these readings, the third choice. The author reads the default capability as a single node writer, the first mode of the build's list. [Question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type) later changes the answer for a capability without an access mode: the call fills in the mode alone, and keeps the capability's access type.

**References**
[crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode), [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument), [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type), [Testing](#testing) step 5; the specification's [Error Scheme](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#error-scheme), "Missing required field", and the `volume_capabilities` of `ValidateVolumeCapabilitiesRequest`, "This field is REQUIRED"; [Risks](#risks), risk 2; [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability)

Code: `pkg/controller/controllerplugin.go:1001-1019`, the check for capabilities and the loop over them; `:80-88`, the list of supported modes

#### 32 `td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount`

**Question**
Should the node container share the kubelet's staging directory with the host? The finding is [bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host). Of the kubelet's directories, the container shares only that of the pods today. NodeStageVolume mounts the volume at a staging path that exists only inside the container. A restart of the node container loses that mount, while the kubelet still counts the volume as staged.

**Choices**

- mount the kubelet's directory into the node container and pass its mounts on to the host, and check in NodePublishVolume that the staging path is a mount;
- decide after the first run with a real volume;
- leave the manifests as they are.

**Decision**
The node manifests mount the kubelet's directory into the node container and pass its mounts on to the host. The staged mount is then on the host and outlives a restart of the node container. NodePublishVolume checks that the staging path is a mount before it binds from it. A publish with nothing staged answers an error and binds nothing.

**Original decision**
> 32 mount kubelet dir and add the check

**Decided by**
the user, after the author set out what a restart of the node container loses. The author reads "kubelet dir" as `/var/lib/kubelet`, which holds the directory of the pods and the staging paths. What changes says whether that mount takes the place of today's mount of the pods' directory.

**References**
[bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host); [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout); [bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted); [Testing](#testing) steps 14 and 24; [Risks](#risks), risk 13

Code: `deploy/joviandss/iscsi/joviandss-csi-node.yaml:117-119`, and the same mount in the NFS and dev manifests; `pkg/node/nodeplugin.go:118-131`; `pkg/node/publish.go:52-57`

#### 33 `td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths`

**Question**
Should the node find `iscsiadm` on a host that is not Talos? Today it does not. The image holds no `iscsiadm` of its own. It holds a wrapper that runs the host's tool at `/usr/local/sbin/iscsiadm`, the path on Talos, unless the variable `ISCSIADM_HOST_PATH` names another (`deploy/container/scripts/iscsiadm:3-4`, `:11`). No manifest sets that variable. On a host that keeps the tool elsewhere, every `iscsiadm` command of NodeStageVolume fails, and NodeStageVolume answers success with nothing mounted.

**Choices**

- set the variable in the node manifests and describe it in the install guide;
- make the wrapper try the usual paths in turn;
- leave it, so that the plugin works as shipped on Talos only.

**Decision**
Both of the first two choices. The node manifests carry the variable `ISCSIADM_HOST_PATH`, so that a user gives the path of the host's `iscsiadm` there. When the variable is not set, the wrapper tries the usual paths in turn. When the host has no `iscsiadm` at the path given, or at any usual path, NodeStageVolume fails. The fix of [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored) brings that failure: NodeStageVolume no longer answers success when its `iscsiadm` commands fail. What changes lists the usual paths, and says which value the shipped manifests give the variable.

**Original decision**
> regarding issue 33  
> bug_plugin_node_iscsi_login_failure_ignored should be addressed, if iscsiadm is not present, nodestagevolume should fail  
> make variable to node manifest  
> and if no variable is provided try usual path

**Decided by**
the user. The author reads the usual paths as the path on Talos, which the wrapper uses today, and those of the common distributions, such as `/usr/sbin/iscsiadm` and `/sbin/iscsiadm`. The user did not say which value the shipped manifests give the variable. [Question 68](#68-td_plugin_node_shipped_manifests_set_talos_iscsiadm_path) later sets it to the path on Talos.

**References**
[bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path), [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored), [Testing](#testing) steps 14 and 23; [Risks](#risks), risk 1

Code: `deploy/container/scripts/iscsiadm:3-11`, the wrapper; `deploy/joviandss/iscsi/joviandss-csi-node.yaml:105-109`, the variables of the node container

#### 34 `td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later`

**Question**
Should the plugin read each list of snapshots in one request? Today it reads every list in pages of 100 (`pkg/driver/common.go:41-61`). It does so for the snapshots of the pool, for those of one volume, and for the cleanup before a volume delete (`pkg/driver/iscsi_driver.go:366-368`, `:393-395`, `:412-414`). JovianDSS orders these lists by creation time in whole seconds. Nothing orders the snapshots made in one second, and the recordings show their order change with `per_page`. So a walk of the pages can return one snapshot twice and skip another. The plugin drops the repeat (`common.go:78-99`). Nothing brings back the snapshot that was skipped. The fault needs a list of more than 100 snapshots.

**Choices**

- read the three lists with `per_page=0`, one request for each list;
- leave it for a later record on the REST client.

**Decision**
This document leaves it for later, under kub-testing T20. The plugin keeps reading these lists page by page. The user prefers paging to one request for a whole list, though paging takes more time. Until the later work is done, ListSnapshots can skip a snapshot in a list of more than 100, and the cleanup before a volume delete can miss an intermediate snapshot. [Question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) later counts this fault as a finding of the Appendix, and records how the fix can tell that a snapshot was lost.

**Original decision**
> 34 leave it for later  
> I prefere paging, even thow it is time consuming

**Decided by**
the user. The author reads the preference for paging as one about these three lists. The check of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) stays as decided there: it reads, in one request, a list that `search` has narrowed.

**References**
[question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool); [ADR 0002, question 49 and risk 28](0002-api-v4-compliance-jdss1.md#decisions); jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp` and `.../pools/+poolname+/volumes/+volumename+/snapshots/GET.tsp`; [question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding); [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot); kub-testing T20

Code: `pkg/driver/common.go:41-61`, `:78-99`; `pkg/driver/iscsi_driver.go:366-368`, `:393-395`, `:412-414`

#### 35 `td_plugin_five_smaller_faults_of_reviews_fixed_here`

**Question**
Should the plugin also fix these five smaller faults? Earlier reviews found them, and they are still in the current code:

- a. ControllerPublishVolume takes an attach that JovianDSS answers as busy for "already attached". It answers success without checking the target.
- b. ListSnapshots answers FailedPrecondition when its snapshot ID belongs to another volume than its source volume ID.
- c. A controller started without `--config` crashes in its setup.
- d. DeleteVolume answers Internal for a volume with snapshots when the read of those snapshots fails.
- e. The controller sends the port `0` to the node when the configuration has no `iscsi.port`.

**Choices**

- fix all five;
- fix some of them, and send the others to kub-testing's tracker;
- leave all five for later.

**Decision**
This document fixes all five. Each is now a finding of the Appendix:

- a. [bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached);
- b. [bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition);
- c. [crash_plugin_ctrl_setup_reads_nil_config_without_config_flag](#crash_plugin_ctrl_setup_reads_nil_config_without_config_flag);
- d. [bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal);
- e. [bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset](#bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset).

**Original decision**
> 35 please fix them all

**Decided by**
the user. The user decided that the five are fixed, not what each fix answers. The author reads the fixes this way, and What changes sets them out: for b an empty list, as for a snapshot ID that does not exist; for c an error at start that names the missing flag ([question 12](#12-td_plugin_failed_setup_ends_process)); for d FailedPrecondition, as for a volume that is busy; for e the port 3260, which the node already takes when it is given none.

**References**
the five findings; [question 2](#2-td_plugin_scope_every_finding_but_later_work); [question 12](#12-td_plugin_failed_setup_ends_process); [Risks](#risks), risk 2

Code: `pkg/driver/iscsi_driver.go:651-654` and `:279-286`; `pkg/controller/controllerplugin.go:830-832`, `:170`, `:592-600` and `:917`; `app/joviandssplugin/main.go:111-119`; `pkg/node/iscsi_stage.go:60-66`

#### 36 `td_plugin_node_publish_leftover_directory_fixed_in_first_stage`

**Question**
Should the first stage also remove the directory that a failed node publish leaves behind? Before this decision, stage 1 held two fixes: the DeleteSnapshot crash and NodeStageVolume's false success. The leftover directory makes 22 of the 27 tests of the node preset fail before they start (Table 2).

**Choices**

- add the fix to stage 1;
- keep stage 1 to the two most urgent faults.

**Decision**
Stage 1 also fixes [bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path). A node publish that fails leaves no directory behind. The node preset of csi-sanity then runs from stage 1 on.

**Original decision**
> 36 please remove dir that laft after failure

**Decided by**
the user. The author reads the answer as the first choice: the fix joins stage 1.

**References**
[bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path); [Key observations](#key-observations), key observation 1; [Decision](#decision); [Testing](#testing) step 8; [question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage); [crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error); [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored)

#### 37 `td_docs_changed_decision_gets_new_name_old_name_kept`

**Question**
Should the decision on a ControllerUnpublishVolume without a volume ID carry a name that says InvalidArgument? Its name was `td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok`. The decision under that name had come to answer InvalidArgument to a request without a volume ID. `docs/adr/README.md` asks for a new name when the understanding changes, with the old name marked superseded. kub-testing's tracker cites the old name.

**Choices**

- give the decision a new name and mark the old one superseded;
- keep the name.

**Decision**
The new meaning gets a new name. The old name stays, with its description and a reference to the new name as the development of that decision. So [question 25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok) keeps its name and its first answer, OK. The answer that replaced it stands under a name and a number of its own, [question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument).

**Original decision**
> 37 for new meaning create a new name, but leave old name with description and reference to a new name as development of this issue

**Decided by**
the user. The author gave the new name the next question number, 42, because two decisions cannot share one number.

**References**
[question 25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok), [question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument)

#### 38 `td_plugin_dev_example_claim_changed_to_read_write_once`

**Question**
Should the dev example keep asking for ReadWriteMany? [Risk 7](#risks) counts `deploy/dev/nginx-pvc.yaml` among the examples of the iSCSI build and changes it to ReadWriteOnce. That claim names the class `joviandss-sc` (`:11`). In `deploy/dev` that class belongs to the NFS build (`deploy/dev/sc.yaml:5`, `deploy/dev/controller.yaml:6`), and the NFS build goes on accepting ReadWriteMany ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)). Nothing says which build `deploy/dev` is for. Its volumes and its snapshot class name the iSCSI driver (`deploy/dev/pv.yaml:14`, `deploy/dev/pv-test.yaml:16`, `deploy/dev/snapshot-sc.yaml:5`). `deploy/dev/controller.yaml:13-18` holds a second snapshot class of the same name, and that one names the NFS driver.

**Choices**

- keep ReadWriteMany there, as an example of the NFS build;
- change it to ReadWriteOnce, as risk 7 says.

**Decision**
The dev example asks for ReadWriteOnce. `deploy/dev/nginx-pvc.yaml` changes together with `deploy/example/nginx-pvc.yaml`, as [risk 7](#risks) says.

**Original decision**
> 38 no, it should read write once

**Decided by**
the user

**References**
[Risks](#risks), risk 7; [question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)

Code: `deploy/dev/nginx-pvc.yaml:7`, `:11`; `deploy/dev/sc.yaml:5`

#### 39 `td_plugin_ctrl_snapshot_full_name_over_limit_refused`

**Question**
What should the plugin do when a snapshot's full name on JovianDSS would pass 255 characters? The finding is [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit). Today the plugin sends the name, JovianDSS refuses it, and the CO gets Internal. The limit is on `<pool>/<zvol>@<name>`, so the room for a snapshot's name depends on its pool and its volume. CSI lets a CO send a name of 128 bytes. The intermediate snapshot of a clone meets the same limit, because it carries the new volume's name.

**Choices**

- give the snapshot the hash form whenever its plain or base32 name would pass the limit;
- refuse such a request with InvalidArgument and a message that names the limit;
- leave it, so that such a request keeps getting Internal.

**Decision**
The plugin fails a request whose snapshot name would be too long. CreateSnapshot answers InvalidArgument when the full name of the snapshot on JovianDSS would pass 255 characters, and its message names the limit. A name that CSI allows is then refused on a volume with a long name. csi-sanity's test of a snapshot name of 128 characters still passes, because the volume it uses has a short name (csi-test v5.6.0, `pkg/sanity/controller.go:1405-1419`). [Question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) later has CreateSnapshot give such a snapshot the hash form. The refusal then holds for a clone only. [Question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long) later ends it for a clone too: the clone's intermediate snapshot takes the hash form.

**Original decision**
> 39 please fail requests with name too long

**Decided by**
the user. The author reads "fail" as the second choice: InvalidArgument with a message that names the limit, before any request for the snapshot goes to JovianDSS. The author also reads the decision to cover a clone. CreateVolume from a volume fails the same way when the full name of its intermediate snapshot would pass the limit.

**References**
[bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit); [question 24](#24-td_plugin_driver_snapshot_id_within_128_bytes); [question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long); [Testing](#testing) step 20; [Risks](#risks), risk 2

Code: `pkg/controller/controllerplugin.go:675-712` (CreateSnapshot); `pkg/driver/snapid.go:30-61`; `pkg/driver/iscsi_driver.go:160-162`, the intermediate snapshot of a clone

#### 40 `td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument`

**Question**
What should a call answer to a snapshot ID that has a known prefix and no usable name behind it? Two kinds of ID are meant. In one, nothing stands behind the prefix, as in `sb__dnBfYQ==`, which the plugin makes today for an empty CSI name. In the other, the text behind the prefix does not decode, as in `sb_1_dnBfYQ==`. Today the parser takes both kinds and reads no name from them. The call sends JovianDSS its request, and then crashes when it puts the snapshot's name into a message ([crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty)). [Question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) covers only an ID whose prefix the plugin does not read. Under [question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) the same question holds for the new forms `s_` and `sh_`.

**Choices**

- serve an ID with nothing behind its prefix by its name on JovianDSS, and answer one that does not decode as an ID the plugin cannot have made;
- answer both kinds at once as snapshots that do not exist;
- send JovianDSS a request for both kinds;
- answer InvalidArgument to both kinds.

**Decision**
A call answers InvalidArgument to an ID that has a known prefix when the rest of it does not match the form of that prefix, or does not decode. It sends JovianDSS no request for such an ID. An ID whose prefix the plugin does not read stays with [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects). It is answered as an object that does not exist, which is what csi-sanity expects of the IDs it makes up. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later ends the reading of today's forms, `sb_` and `vb_` among them. The rule then holds for the forms `sh_` and `vh_`, for an ID with nothing behind `s_` or `v_`, and for an ID `ss_` or `vs_` whose rest is not a hash.

**Original decision**
> 40 it should give invalid argument if format does not match or there is a decoding error

**Decided by**
the user. The author reads four things into the answer:

- "Format does not match" is said of an ID with a known prefix. Questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) already decide an ID without one, and csi-sanity's tests of made-up IDs depend on them ([Testing](#testing) step 6).
- The rule holds for a volume ID as well, such as `vb_` or `vh_` with text that is not base32.
- ListSnapshots leaves out a snapshot whose name fails the same test, so that it hands out no ID the other calls refuse. A snapshot `sb_` that an empty name left on the appliance is then removed by hand. [Question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool) later lists such a snapshot too, under the ID `<volume>@<snapshot>`, which the other calls read; a DeleteSnapshot of that ID removes it.
- The plugin reads the prefix of an ID first. So an ID with a known prefix and a character that JovianDSS refuses falls under this rule, and not under that of [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects).

**References**
[crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty); [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument); questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) and [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names); [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument); [Testing](#testing) step 6; [Risks](#risks), risk 2

Code: `pkg/driver/snapid.go:64-98`, `:118-147`; `pkg/driver/lunid.go:112-150`; `pkg/driver/lists.go:47-53`

#### 41 `td_docs_dead_code_list_holds_other_unused_items`

**Question**
Should the list of unused code hold the other items that nothing uses? A check of every Go file found more items that only their own definition names: an interface, three fields, two checks that cannot trip, ten constants and two variables, and in the NFS build two functions and one file.

**Choices**

- add them to Dead code, each with its code or the diff that removes it;
- leave the list as it is and say that it is not complete.

**Decision**
[Dead code](#dead-code) holds them. Each has its code, or the diff that removes it. The items of the NFS build are marked *for later work*. The others are marked *a leftover*, and [question 29](#29-td_plugin_leftover_unused_code_removed) removes them.

**Original decision**
> 41 add them to dead code

**Decided by**
the user. The author marked what becomes of each item.

**References**
[Dead code](#dead-code); [question 29](#29-td_plugin_leftover_unused_code_removed); [Future work: the NFS build](#future-work-the-nfs-build)

#### 42 `td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument`

**Question**
Should ControllerUnpublishVolume answer InvalidArgument to a request without a volume ID, where [question 25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok) decided OK? An empty volume ID is a missing required field. The specification's Error Scheme makes InvalidArgument a MUST for it, in v1.9.0 and v1.14.0 alike. csi-sanity's test of the call sends an empty volume ID and expects InvalidArgument (csi-test v5.6.0, `pkg/sanity/controller.go:931`).

**Choices**

- answer InvalidArgument, as the plugin does today, so that csi-sanity's test passes;
- keep the OK of question 25, so that csi-sanity's test fails.

**Decision**
ControllerUnpublishVolume answers InvalidArgument to a request without a volume ID, as it does today. That is what [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) requires, and csi-sanity's test of it passes. To a request without a node ID, it unpublishes the volume from every node and answers OK, as today and as question 25 decided. This decision develops question 25 and replaces its answer for a missing volume ID.

**Original decision**
> change question 25 to invalid argument for empty volume id

**Decided by**
the user, after the author showed that the Error Scheme makes InvalidArgument a MUST for a missing required field. Under [question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept) the answer has a name and a number of its own, and question 25 keeps its name.

**References**
[question 25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok); [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument); [Testing](#testing) step 6; the specification's [Error Scheme](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#error-scheme), "Missing required field", and the `volume_id` of `ControllerUnpublishVolumeRequest`, "This field is REQUIRED"

Code: `pkg/controller/controllerplugin.go:963`, where the request's volume ID is read

#### 43 `td_plugin_driver_new_snapshots_take_proxmox_plugin_names`

**Question**
Which names should new snapshots get on JovianDSS? Today the plugin writes three forms: `sp_<name>`, `sb_<base32 of the name>` and `ss_<SHA-256 of the name>` (Table 1). The JovianDSS plugin for Proxmox names a snapshot `s_<name>` when the name holds only letters, digits, `_` and `-`. It names any other snapshot `sh_<sanitized name>_<base32 of the name>`. The sanitized name is the name with every other character replaced by `_` (JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py``:214-261`; `docs/Volume-and-Snapshot-Naming-Conventions.md` there). That format has no hash form.

**Choices**

- keep today's forms;
- take the forms of the Proxmox plugin.

**Decision**
New snapshots take the names of the Proxmox plugin's format. A snapshot whose CSI name holds only letters, digits, `_` and `-` is named `s_<name>`. Any other snapshot is named `sh_<sanitized name>_<base32 of the name>`. The hash form stays beside them: `ss_<SHA-256 of the name>` for a snapshot, and `vs_<SHA-256 of the name>` for a volume. A name that is too long for the other forms takes it. Questions [79](#79-td_plugin_driver_plain_name_takes_proxmox_plugin_test) and [80](#80-td_plugin_driver_plain_name_ascii_only) later set the test of a plain name: ASCII letters and digits, `_` and `-`.

The plugin goes on reading a snapshot named in today's forms, `sp_`, `sb_` and `ss_`, with today's meaning. So the snapshot IDs that Kubernetes holds keep working ([Backward compatibility](#risks)). [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later ends this: the plugin stops reading `sp_` and `sb_`, and the IDs of an earlier release. The prefix `s_` stops being a legacy form that is only read ([question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). A name read back from `s_<name>` is the text behind the prefix, with its underscores.

With the names Kubernetes generates, a new snapshot is named `s_snapshot-<UUID>`, and under [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) that name is its ID, with 47 bytes. A name that holds another character gets long in the form `sh_`: 128 characters with one dot make 340 characters, more than JovianDSS takes on any volume ([question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused)). [Question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) has such a name take the hash form.

**Original decision**
> I see, and this will lead to inability to search for snapshot names that should return fauilure for duplicate snapshot names  
> we gona change snapshot naming format, please use proxmox one described in [JovianDSS-Proxmox, `docs/Volume-and-Snapshot-Naming-Conventions.md`] and [`jdssc/jdssc/jovian_common/jdss_common.py`]

and, on the hash form, which the Proxmox format lacks:

> I want you to maintain hash variant with ss for snaps and vs for volumes

**Decided by**
the user, twice. The first answer took the Proxmox plugin's format. The second kept the hash forms. The author reads five things into the answers:

- The first is about the names of snapshots. [Question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) later gives volumes the same format, and their hash form `vs_` stays.
- The hash form is for a name too long for the other forms. Questions [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form) later say when a snapshot's name is too long, and [question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes) when a volume's is.
- The forms are the two that the Proxmox plugin gives a snapshot of its own, `s_` and `sh_`. Its other forms name clones and the snapshots of Proxmox volumes, and the CSI plugin does not write them.
- The answer says nothing of a snapshot's ID. [Question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) later makes the ID the snapshot's name.
- Today's forms stay readable. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later decides otherwise.

The search of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) finds a name in either format, because the plugin makes the name on JovianDSS from the CSI name. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later leaves one format. [Question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) later makes the form of a name depend on its volume, which that search does not allow for. [Question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form) later ends that.

**References**
Table 1, in [How the plugin names volumes and snapshots](#how-the-plugin-names-volumes-and-snapshots); questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes), [27](#27-td_plugin_driver_legacy_prefixes_read_as_own), [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) and [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused); [Risks](#risks), risk 10; [Testing](#testing) steps 20 and 25; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py` and `docs/Volume-and-Snapshot-Naming-Conventions.md`; [bug_plugin_driver_plain_name_read_back_drops_underscores](#bug_plugin_driver_plain_name_read_back_drops_underscores)

Code: `pkg/driver/snapid.go:30-61` (`NewSnapshotDescFromName`), `:64-98` (`parseSDS`)

#### 44 `td_plugin_driver_new_volumes_take_proxmox_plugin_names`

**Question**
Should volumes take the Proxmox plugin's names too? Today a volume is named `vp_<name>`, `vb_<base32 of the name>` or `vs_<SHA-256 of the name>` (Table 1). The Proxmox plugin names a volume `v_<name>`, or `vh_<sanitized name>_<base32 of the name>` when the name holds another character (JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py``:124-134`). [Question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) gave snapshots that format and kept the hash forms.

**Choices**

- keep the volumes' names, so that volumes and snapshots follow two formats;
- change them too.

**Decision**
New volumes take the names of the Proxmox plugin's format. A volume whose CSI name holds only letters, digits, `_` and `-` is named `v_<name>`. Any other volume is named `vh_<sanitized name>_<base32 of the name>`. A volume's name on JovianDSS has fewer than 131 characters. A name that would be longer takes the hash form `vs_<SHA-256 of the name>` ([question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names)). Questions [79](#79-td_plugin_driver_plain_name_takes_proxmox_plugin_test) and [80](#80-td_plugin_driver_plain_name_ascii_only) later set the test of a plain name, as for a snapshot.

The volumes that exist keep their names, and the plugin goes on reading today's forms `vp_`, `vb_` and `vs_`. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later ends the reading of `vp_` and `vb_`. The prefix `v_` stops being a legacy form that is only read ([question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). The controller that names a volume serves both builds, so the NFS build's volumes take the new names too ([question 13](#13-td_plugin_shared_code_changes_both_builds)).

With the names Kubernetes generates, a new volume is named `v_pvc-ns-<UUID>`, with 45 characters. A plain CSI name of 128 characters gives a volume name of 130 characters. That is under 131. It is also 2 bytes over the 128 that CSI allows for an ID, and a volume's name is its ID. [Question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes) later holds a new name to 128 characters.

**Original decision**
> 44 yes, volumes take proxmox names, and yes volume names should be less then 131 chars

**Decided by**
the user. The author reads "less than 131" as the length of the name on JovianDSS, which the plugin holds to 131 characters today (`pkg/driver/lunid.go:169`). The author reads the hash form as the form of a name over that length, as question 43 keeps it.

**References**
questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [27](#27-td_plugin_driver_legacy_prefixes_read_as_own) and [13](#13-td_plugin_shared_code_changes_both_builds); [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit); [Testing](#testing) step 25; [Risks](#risks), risks 10 and 15; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py` and `docs/Volume-and-Snapshot-Naming-Conventions.md`

Code: `pkg/driver/lunid.go:56-92` (`NewVolumeDescFromName`), `:112-150` (`NewVolumeDescFromVDS`), `:165-171`, the two limits

#### 45 `td_plugin_driver_snapshot_id_takes_proxmox_forms_else_sj_hash`

**Question**
Should a snapshot's ID keep today's construction under the new names? Today the ID is the snapshot's name on JovianDSS, a `_`, and the base64 of its volume's name. The Proxmox plugin has forms that hold a snapshot and its volume in one name: `se_<name>_<base32 of the volume>`, and `shv_<sanitized name>_<base32 of the name>_<base32 of the volume>` for a name with another character (JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py``:236-256`). It gives them to clones. [Question 24](#24-td_plugin_driver_snapshot_id_within_128_bytes) holds an ID to 128 bytes, with a shorter form for one that would be longer.

**Choices**

- keep today's construction;
- use the forms `se_` and `shv_` as IDs.

**Decision**
Set aside on the day it was written. The author read the answer as a form of a snapshot's ID: `se_` or `shv_`, and `sj_` with a hash for an ID over 128 bytes. The user meant the names of clones. [Question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) says what a snapshot's ID is: its name on JovianDSS, with no name of its volume. [Question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot) says what the forms `se_`, `shv_` and `sj_` name: the clones made to attach a snapshot. The name of this decision stays as it was written, as [question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept) has it for a decision that changes.

**Original decision**
> 45 if shv does not feet, use sj --  sj_< hash of (snapshot name hash + volume name hash) >

**Decided by**
the user. The author misread the answer, and asked questions 49 and 50 on that reading. The user's answers to them corrected it.

**References**
questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes), [37](#37-td_docs_changed_decision_gets_new_name_old_name_kept), [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names), [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) and [50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot); [bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes); [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit); [Testing](#testing) step 25; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py`

Code: `pkg/driver/snapid.go:56-59`, where an ID is built; `:118-147`, where it is parsed

#### 46 `td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose`

**Question**
Should the plugin tell its own volumes and snapshots from those of a Proxmox cluster on the same pool? With questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) both plugins name a volume `v_<name>` and a snapshot `s_<name>`. Nothing in such a name says which plugin made it. No source says whether a pool is ever shared between a Kubernetes cluster and a Proxmox cluster.

**Choices**

- say in the guides that a pool is not shared with a Proxmox cluster;
- leave it, so that on a shared pool each plugin sees the other's volumes and snapshots.

**Decision**
No. The two plugins name volumes and snapshots the same way on purpose: that is the goal of questions 43 and 44. This document adds nothing that keeps them apart, and no guide forbids a shared pool. On a pool that a Proxmox cluster also uses, the plugin takes that cluster's volumes and snapshots as its own. ListVolumes and ListSnapshots show them. Questions [50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot) and [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) later narrow this to the forms the plugin reads: `v_`, `vh_`, `vs_`, `s_`, `sh_` and `ss_`. It does not read that cluster's clones `se_` and `shv_`, nor its snapshots named `sp_`. Nor does it read a name of more than 128 characters ([question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes)). The name check of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) refuses a snapshot name that one of its snapshots has ([risk 14](#risks)).

**Original decision**
> 46 no, the goal is to make them same

**Decided by**
the user. The author reads the answer as the second choice, and as the purpose of the new names.

**References**
questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names), [27](#27-td_plugin_driver_legacy_prefixes_read_as_own) and [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool); [Risks](#risks), risk 14

#### 47 `td_plugin_driver_snapshot_name_too_long_takes_hash_form`

**Question**
Should a snapshot take the hash form when its readable name would be too long, or be refused? A snapshot's full name on JovianDSS, `<pool>/<zvol>@<name>`, has at most 255 characters. [Question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused) refuses a request whose snapshot name would pass that limit. [Question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) keeps the hash form `ss_`, and a hashed name has 67 characters, which fits under every volume of up to 128 characters on a pool whose name has at most 58 characters. [Question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start) later holds the pool's name to 12 characters.

An example, in a pool whose name has 6 characters. A snapshot name of 80 characters with one dot, on a volume that Kubernetes named, gets the readable name `sh_…` with 212 characters. Its full name has 265, ten more than JovianDSS takes. A plain snapshot name of 128 characters on a volume whose CSI name has 120 characters gives a full name of 260. Today the plugin turns to the hash form only at 240 characters of the snapshot's own name (`pkg/driver/snapid.go:37-41`).

**Choices**

- take the hash form whenever the readable name would pass the limit;
- take the hash form only for a name over a fixed length, as today, and refuse what still passes the limit.

**Decision**
A snapshot takes the hash form `ss_<SHA-256 of the name>` whenever its readable name, `s_` or `sh_`, would make its full name pass 255 characters. CreateSnapshot refuses no request for the length of its name. [Question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) later holds a snapshot's name to 128 characters as well, because that name is the snapshot's ID. The form of a name then depends on its volume. [Question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form) later replaces this test by a fixed length: a readable name of more than 113 characters takes the hash form, on every volume.

**Original decision**
> 47 yes, use hash form

**Decided by**
the user. The author reads the answer as the first choice. The author adds that the refusal of [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused) stays for a clone. Its intermediate snapshot is named like the new volume and takes no hash form. [Question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long) later gives that snapshot the hash form when its name would not fit, and ends the refusal.

**References**
questions [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) and [90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long); [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [Testing](#testing) step 20; [Risks](#risks), risk 2

Code: `pkg/driver/snapid.go:30-61` (`NewSnapshotDescFromName`)

#### 48 `td_plugin_driver_new_volume_name_held_to_128_bytes`

**Question**
Should a new volume's name be held to 128 bytes, because it is also the volume's ID? A volume's CSI ID is its name on JovianDSS, and CSI holds an ID to 128 bytes ([rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit)). [Question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) gave a volume's name fewer than 131 characters. A plain CSI name of 127 or 128 characters then gives the ID `v_<name>` with 129 or 130 bytes.

**Choices**

- hold a new name to 128 characters;
- allow 130 characters, and pass CSI's limit by 1 or 2 bytes on purpose.

**Decision**
A new volume's name on JovianDSS has at most 128 characters, so that its ID stays within CSI's limit. A name that would be longer takes the hash form `vs_`. That holds for a plain CSI name of 127 or 128 characters. It also holds for a name with another character of more than 45 characters. For the names the plugin makes, this takes the place of the 131 of [question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names).

**Original decision**
> 48 hold to 128 limit

and, on 2026-11-29, when the author asked whether the limit holds for every volume the plugin serves:

> new volume limit is 128 chars

**Decided by**
the user. The author reads the limit as one for every name the plugin takes as its own, whether it made the name or reads it. A volume's name is its ID, and no ID has more than 128 bytes ([rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit)). So the plugin does not serve a volume of another plugin whose name is longer. ListVolumes leaves it out, and a call with such an ID answers InvalidArgument ([question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument)). Today the plugin reads a name of up to 131 characters (`pkg/driver/lunid.go:169`). The author first wrote that it goes on doing so, and corrected that on 2026-11-29. The user's second answer confirmed the limit of 128 characters.

**References**
[question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names); [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit); [Testing](#testing) step 25

Code: `pkg/driver/lunid.go:65-70`, `:165-171`

#### 49 `td_plugin_driver_snapshot_id_is_its_name_without_volume_name`

**Question**
Which name of its volume should a snapshot's ID carry? The author asked this after reading the answer to [question 45](#45-td_plugin_driver_snapshot_id_takes_proxmox_forms_else_sj_hash) as a form of ID that holds the volume. Such an ID could carry the volume's CSI name or its name on JovianDSS, and its length depended on which.

**Choices**

- carry the volume's CSI name;
- carry the volume's name on JovianDSS;
- carry no name of the volume.

**Decision**
A snapshot's ID carries no name of its volume. The ID is the snapshot's name on JovianDSS and nothing else: `s_<name>`, `sh_<sanitized name>_<base32 of the name>` or `ss_<SHA-256 of the name>`. With the names Kubernetes generates it is `s_snapshot-<UUID>`, with 47 bytes. A call that takes a snapshot ID finds the snapshot's volume by a search of the pool's snapshots for that name. [Question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool) later gives a snapshot that the plugin did not name, or one on a volume whose name it does not read, the ID `<volume>@<snapshot>`, which carries the volume's name, so that ListSnapshots lists every snapshot. The plugin's own snapshots keep the ID of this answer.

**Original decision**
> snapshot names will not include volume names in them

> 49 snapshot will not cary volume name

and, to the author's question what a snapshot's ID should be:

> snapshot id I can be of s_ sh_ ss_

**Decided by**
the user, in three answers. The author reads three things into them:

- "s_ sh_ ss_" is the whole name on JovianDSS, prefix included.
- The 128 bytes of [question 24](#24-td_plugin_driver_snapshot_id_within_128_bytes) now limit the snapshot's name, because the name is the ID. A name on JovianDSS that would have more than 128 characters takes the hash form `ss_`, which has 67. That holds for a plain CSI name of 127 or 128 characters, and for a name with another character of more than 45 characters. [Question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes) holds a volume's name the same way. [Question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form) later lowers the snapshot's length to 113 characters.
- JovianDSS reaches a snapshot only through its volume, and has no route for one snapshot by name. So DeleteSnapshot, ListSnapshots by a snapshot ID and CreateVolume from a snapshot first search the pool's snapshots for the exact name. They use the request of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool): one `GET pools/<pool>/snapshots` with `search` and `per_page=0`. They keep the entries of the build's own kind, as that check does.

The answers do not say what a call does when two volumes each have a snapshot of that name. [Question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check) later decides that no call handles the case.

**References**
questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes), [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [45](#45-td_plugin_driver_snapshot_id_takes_proxmox_forms_else_sj_hash), [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) and [48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes); [bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes); [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit); [Risks](#risks), risks 10 and 12; [Testing](#testing) steps 20 and 25; jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp`; [Testing](#testing) step 22

Code: `pkg/driver/snapid.go:56-59`, where an ID is built; `:118-147`, where it is parsed

#### 50 `td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot`

**Question**
How should a call find the snapshot that an `sj_` ID names? The author asked this after reading `sj_` in the answer to [question 45](#45-td_plugin_driver_snapshot_id_takes_proxmox_forms_else_sj_hash) as a form of a snapshot's ID. A hash cannot be turned back, so the plugin would have had to read the pool's snapshots and work out the ID of each.

**Choices**

- read the pool's snapshots page by page for each call with such an ID;
- read them in one request with `per_page=0`;
- search for nothing, because `sj_` is no snapshot's ID.

**Decision**
No call searches for a snapshot behind `sj_`, because `sj_` is no snapshot's ID. The forms `se_`, `shv_` and `sj_` name volumes: the clones that are made of a snapshot so that it can be attached. Such a clone is named `se_<snapshot name>_<base32 of the volume's name>` when the snapshot's name is plain. It is named `shv_<sanitized snapshot name>_<base32 of the snapshot name>_<base32 of the volume's name>` when that name holds another character. When such a name does not fit, the clone is named `sj_` and a hash. The hash is taken over two hashes put together: that of the snapshot's name, then that of the volume's name.

**Original decision**
> 45 if shv does not feet, use sj --  sj_< hash of (snapshot name hash + volume name hash) >

> 50 there is no need to search for snapshot behind sj, because it will be used for volumes

and, to the author's question what the plugin uses the three forms for:

> se_ shv_ sj_ are used for clones that are made to make snapshot attachment possible

**Decided by**
the user, in three answers. The author reads four things into them:

- "Does not fit" is said of the length that a volume's name may have.
- The hash is SHA-256, as in the forms `ss_` and `vs_`. A name in the form `sj_` then has 67 characters.
- The CSI plugin makes no such clone. CSI has no call that attaches a snapshot, and CreateVolume from a snapshot names its clone after the CSI name of the new volume (`pkg/driver/iscsi_driver.go:91`). So the changes of this document write none of the three forms. The Proxmox plugin makes `se_` and `shv_` (JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/driver.py``:781`), and has no form `sj_` yet.
- The CSI plugin does not read the three forms as volumes of its own. ListVolumes leaves such a clone out, and a volume ID in one of them is answered as an ID the plugin cannot have made. [Question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only) later has DeleteSnapshot delete such a clone with its snapshot ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)).

**References**
questions [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [45](#45-td_plugin_driver_snapshot_id_takes_proxmox_forms_else_sj_hash), [46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name); [dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots); [Risks](#risks), risk 14; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py``:236-256`; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/driver.py``:781`

Code: `pkg/driver/iscsi_driver.go:90-93`, the clone that CreateVolume makes of a snapshot

#### 51 `td_plugin_driver_todays_name_forms_no_longer_read`

**Question**
Should a create look for an object named in today's forms before it makes one in the new format? After the change, CreateVolume makes the name `v_<name>` from a CSI name and looks for that volume. A volume that an earlier release made for the same CSI name is called `vp_<name>`. A CreateVolume that is repeated across the upgrade would not find it, and would make a second volume. Questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) kept today's forms readable.

**Choices**

- look for the name in today's form first;
- leave it, and go on reading today's forms;
- stop reading today's forms.

**Decision**
No. Today's format is deprecated, and the plugin stops reading it. After the change the plugin reads and writes one format:

- a volume is named `v_<name>`, `vh_<sanitized name>_<base32 of the name>` or `vs_<SHA-256 of the name>`, and that name is its ID;
- a snapshot is named `s_<name>`, `sh_<sanitized name>_<base32 of the name>` or `ss_<SHA-256 of the name>`, and that name is its ID ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)).

The plugin no longer reads a volume named `vp_` or `vb_`, nor a snapshot named `sp_` or `sb_`. It no longer reads a snapshot ID of an earlier release, which holds the base64 of the volume's name behind the snapshot's. So a create does not look for an object in today's forms. The volumes and snapshots that an earlier release made stay on the appliance under their names, and the plugin no longer serves them. The PersistentVolume and VolumeSnapshotContent objects that hold their IDs stop working with the upgrade ([risk 15](#risks)). [Question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool) later lists such a snapshot under the ID `<volume>@<snapshot>`: a volume can be made from it, and a DeleteSnapshot deletes it, under that ID. The ID that Kubernetes holds for it stays unserved. [Question 69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only) later says the same of the NFS build.

This sets aside what questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes), [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) said of today's forms, and the part of [Backward compatibility](#risks) that kept them.

**Original decision**
> 51 todays format is deprecated

and, to the author's question what the plugin still does with the volumes and snapshots that exist in today's format, with the choices "still reads them" and "stops reading them":

> Stops reading them

**Decided by**
the user, in two answers. The second choice was put to the user with its cost: the volumes and snapshots made before the upgrade, and the PersistentVolumes that point at them, stop working until they are made again. The author reads two things into the answers:

- "Today's format" is the forms `vp_`, `vb_`, `sp_` and `sb_`, and today's construction of a snapshot ID. The hash forms `vs_` and `ss_` are in both formats. A volume that an earlier release named `vs_` keeps working. A snapshot that it named `ss_` keeps its name, and only the ID that Kubernetes holds for it is no longer read.
- The answers do not say what a call answers to an ID in today's format. [Question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id) later decides it.

**References**
questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [24](#24-td_plugin_driver_snapshot_id_within_128_bytes), [27](#27-td_plugin_driver_legacy_prefixes_read_as_own), [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name); [Risks](#risks), risks 10 and 15; [Testing](#testing) steps 6 and 25; risk 2

Code: `pkg/driver/lunid.go:112-150` (`NewVolumeDescFromVDS`); `pkg/driver/snapid.go:64-98` (`parseSDS`), `:118-147` (`NewSnapshotDescFromCSIID`)

#### 52 `td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id`

**Question**
What should a call answer to the ID of a volume or a snapshot that an earlier release made? After [question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) the plugin no longer reads today's forms. Kubernetes still holds the IDs of the volumes and snapshots that an earlier release made, such as `vp_pvc-ns-<UUID>`.

**Choices**

- answer it as an ID the plugin cannot have made;
- answer InvalidArgument with a message that names the old format.

**Decision**
The plugin keeps no backward compatibility with today's format, and no code that knows it. So an ID of an earlier release gets no answer of its own. An ID with a prefix that the plugin no longer reads, `vp_`, `vb_`, `sp_` or `sb_`, is an ID the plugin cannot have made. It is answered as questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) and [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) answer one. DeleteVolume and DeleteSnapshot answer OK and leave the volume or the snapshot on the appliance. ControllerUnpublishVolume answers OK and leaves the volume attached to its target. ControllerPublishVolume answers NotFound, and so does CreateVolume from such a source.

**Original decision**
> 52 --- there will be no backward compatibiulity, old format is deprecated

**Decided by**
the user. The author reads the answer as the first choice. A message that names the old format would need code that knows it, and that would be a kind of backward compatibility. The author adds what follows for the two hash forms, which both formats have ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)):

- A volume ID `vs_` of an earlier release is the same in the new format. The plugin goes on serving that volume, and DeleteVolume deletes it.
- A snapshot ID `ss_` of an earlier release holds the base64 of its volume's name behind the hash. Its prefix is one the plugin reads, and the rest no longer matches the form. So it is answered InvalidArgument ([question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument)), and Kubernetes keeps its object. An earlier release gives a snapshot the hash form only for a name longer than CSI allows, so no such ID is expected.

**References**
questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok), [40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) and [51](#51-td_plugin_driver_todays_name_forms_no_longer_read); [Risks](#risks), risk 15; [Testing](#testing) steps 6 and 25

#### 53 `td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check`

**Question**
What should a call answer when two volumes each have a snapshot with the name in its ID? A snapshot's ID is its name on JovianDSS ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)), and JovianDSS keeps a snapshot's name within its volume. So two volumes can each have a snapshot of one name, and the ID does not say which of the two is meant. An example is a pool that holds `v_vm-100-disk-0@s_before-upgrade` and `v_vm-100-disk-1@s_before-upgrade`, and a DeleteSnapshot with the ID `s_before-upgrade`.

**Choices**

- refuse the call with an error that names the volumes;
- act on the first snapshot that the search returns;
- handle no such case, because the plugin keeps each name single.

**Decision**
No call handles two snapshots of one name. The plugin makes sure that a snapshot's name is present once in the pool: CreateSnapshot refuses a name that a snapshot of another volume has ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)). The calls that take a snapshot ID rely on that.

**Original decision**
> 53 but plugin makes sure that only one name of snapshot is present

**Decided by**
the user. The author reads the answer as the third choice. "Present once" is said of the snapshots of the build's own kind: a zvol's snapshot and a NAS volume's snapshot may share a name ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)). Two cases stay outside the plugin's check, and the answer leaves them as they are:

- A Proxmox cluster on the same pool. The Proxmox plugin checks a new snapshot's name against the snapshots of its own volume only (JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/driver.py``:747-759`). So the disks of one virtual machine each get a snapshot of the same name ([risk 14](#risks)).
- Two creates of one name on two volumes at the same moment. Both can pass the check ([risk 12](#risks)). [Question 83](#83-td_plugin_ctrl_create_snapshot_locks_its_name) later closes this case with a lock on the name.

In either case a call with that ID would act on the first snapshot that the search returns. A third case, a name that took the hash form on one volume and a readable form on another, is closed by [question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form). Kubernetes holds the ID of a snapshot only when the plugin made that snapshot, or when someone gave Kubernetes the ID by hand.

**References**
questions [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), [46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name); [Risks](#risks), risks 12 and 14; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/driver.py`

#### 54 `td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes`

**Question**
Should ControllerPublishVolume check that its node exists in this document after all? [Question 20](#20-td_plugin_ctrl_publish_node_not_checked) left the check for later, because the plugin has to know which nodes exist. Three things are in place already. Each node plugin reports its Kubernetes node name as its ID, as [question 6](#6-td_plugin_node_id_is_kubernetes_node_name) keeps it. The controller's role may read the cluster's Node objects (`deploy/joviandss/iscsi/joviandss-csi-controller.yaml:64-66`, and the same rule in the NFS and dev manifests). The controller's pod runs under the service account of that role (`:142`). What the plugin lacks is a Kubernetes client: `go.mod` holds `k8s.io/utils` and `k8s.io/mount-utils`, and no `k8s.io/client-go`.

**Choices**

- look the node up among the cluster's Node objects, in this document;
- leave the check for later, as question 20 did.

**Decision**
ControllerPublishVolume looks the node of its request up among the cluster's Node objects, through the Kubernetes API. When no Node has that name, the call answers NotFound and sends the appliance no request. csi-sanity's test "should fail when the node does not exist" then passes ([rule_csi_publish_to_missing_node_answers_not_found](#rule_csi_publish_to_missing_node_answers_not_found)). ControllerUnpublishVolume checks no node, as today ([question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument)). This develops [question 20](#20-td_plugin_ctrl_publish_node_not_checked), which keeps its name ([question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept)).

**Original decision**
> I found that it will be realatively easy to get node names to address issues 20  
> agent drafted [the task brief for the change, kept as `review/2026-11-28-node-check-brief.md`]

**Decided by**
the user. The author reads the answer as the first choice: the check is made by this document, and kub-testing T17 is no longer left for later. The user pointed to a task brief for the change, which is kept as [`review/2026-11-28-node-check-brief.md`](../../review/2026-11-28-node-check-brief.md). The brief settles five things that the answer does not name, and the author takes them from it. [impl_plugin_ctrl_publish_looks_its_node_up](#impl_plugin_ctrl_publish_looks_its_node_up) and the segment [The node of a publish](#code-segments) hold them in full:

- A node ID that cannot be a Kubernetes node name is answered NotFound, without a request to the API.
- When the API does not answer, or refuses the request, the call answers Unavailable with the cause in its message. [Question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal) answers Internal where the appliance fails. The attacher takes Unavailable as a publish that may still be going on, and Internal as one that failed. It sends the call again after either (external-attacher v3.1.0, `pkg/attacher/attacher.go:106-127`, `pkg/controller/csi_handler.go:227`).
- A plugin that does not run in a cluster checks no node. The command line tools of `cmd/controller` run that way.
- A controller that runs in a cluster and cannot build its client ends at start ([question 12](#12-td_plugin_failed_setup_ends_process)).
- The plugin gains `k8s.io/client-go`, `k8s.io/api` and `k8s.io/apimachinery` as dependencies. Both builds share the call, so the NFS build gets the check too ([question 13](#13-td_plugin_shared_code_changes_both_builds)).

**References**
questions [6](#6-td_plugin_node_id_is_kubernetes_node_name), [12](#12-td_plugin_failed_setup_ends_process), [13](#13-td_plugin_shared_code_changes_both_builds), [18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal), [20](#20-td_plugin_ctrl_publish_node_not_checked), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) and [42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument); [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked); [rule_csi_publish_to_missing_node_answers_not_found](#rule_csi_publish_to_missing_node_answers_not_found); [Risks](#risks), risk 16; [Testing](#testing) step 7; csi-test v5.6.0, `pkg/sanity/controller.go:833-863`; [Risks](#risks), risk 2; kub-testing T17; [`review/2026-11-28-node-check-brief.md`](../../review/2026-11-28-node-check-brief.md)

Code: `pkg/controller/controllerplugin.go:874-910` (`ControllerPublishVolume`), `:167` (`SetupControllerPlugin`); `pkg/pluginserver/pluginserver.go:84`; `pkg/node/host.go:26-52` (`GetNodeId`); `deploy/joviandss/iscsi/joviandss-csi-node.yaml:99`

#### 55 `td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form`

**Question**
Should a long volume name make a snapshot take a hashed name? Under [question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) it did. A snapshot got the hash form `ss_<hash>` when the names of its pool, its volume and the snapshot would together pass the 255 characters that JovianDSS takes. So the same snapshot name could be stored in two ways: as `s_<name>` on a volume with a short name, and as `ss_<hash>` on a volume with a long one. CreateSnapshot refuses a name that another volume already uses ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)), and to do so it looks for the name it is about to give. After a snapshot on the first volume, a CreateSnapshot of the same name on the second would have looked for `ss_<hash>` and found nothing. It would have made a second snapshot and answered OK, where CSI expects AlreadyExists ([rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists](#rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists)).

A pool's name has at most 12 characters ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)), and a volume's name at most 128 ([question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes)). Under such a volume 113 characters are left for a snapshot's name: 12 + 1 + 128 + 1 + 113 is 255.

**Choices**

- let the snapshot's own name decide, by a fixed length;
- keep question 47 and look for both names in every create;
- keep question 47 as it is.

**Decision**
The name that CreateSnapshot gives a snapshot on JovianDSS has at most 113 characters. A snapshot whose readable name would be longer takes the hash form `ss_<SHA-256 of the name>`, on every volume. So the form depends on the snapshot's name alone, and one CSI name always gives one name on JovianDSS. This takes the place of the test of [question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form).

**Original decision**
> lets fix 113 as max snapshot name length

and, on the name of a clone:

> clone --- allow clone have up to 128 char names

**Decided by**
the user. The author reads the answer as the first choice, and reads four things into it:

- The 113 characters are those of the name on JovianDSS, prefix included. A plain CSI name of up to 111 characters stays readable as `s_<name>`. A name with another character stays readable as `sh_` up to 40 characters.
- A longer name is not refused. It takes the hash form, because CSI lets a CO send a name of 128 characters, and csi-sanity sends one (csi-test v5.6.0, `pkg/sanity/controller.go:1405-1419`).
- The limit is for the snapshots that CreateSnapshot makes. A clone is a volume, and its name has up to 128 characters, as the user's second answer has it. Its intermediate snapshot is named like it, so that snapshot's name has up to 128 characters too. The refusal of [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused) stays for the clone whose intermediate snapshot would pass the 255 characters: in a pool whose name has 12 characters, that takes a source name and a new name of more than 241 characters together. [Question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long) later ends that refusal as well.
- The plugin serves no volume whose name has more than 128 characters ([question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes)). Under every volume it serves, a snapshot name of 113 characters fits. So no CreateSnapshot is refused for the length of a name.

**References**
questions [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form), [48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes), [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), [53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check), [57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start) and [90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long); [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [Testing](#testing) steps 20 and 22

Code: `pkg/driver/snapid.go:30-61` (`NewSnapshotDescFromName`)

#### 56 `td_plugin_driver_paged_snapshot_list_skip_counted_as_finding`

**Question**
Should the snapshot that a list can leave out be counted among the faults that stay? Today the plugin reads a list of snapshots 100 at a time. JovianDSS keeps the snapshots made in one second in no fixed order. So between two pages one snapshot can come twice, and another not at all. ListSnapshots then leaves that snapshot out. This needs a list of more than 100 snapshots. [Question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) keeps it so for now, and has later work fix it (kub-testing T20). The Decision counted what this document does not fix: one fault against CSI v1.9.0, which is the connection reset, and three findings in all. The snapshot that is left out was in neither number, because the Appendix had no entry for it.

**Choices**

- count it, with an entry in the Appendix;
- do not count it, and name it in one sentence beside the numbers.

**Decision**
Count it. The Appendix gets the finding [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot). This document leaves four findings for later, not three: the open target, the missing panic recovery, the connection reset and this one. [Question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later) later adds the publish to a second node: five findings are left for later, and two faults against CSI v1.9.0. The fix has a way to tell that a snapshot was lost. Each reply to a list request holds the number of entries of the whole list in its field `results`. The plugin compares the number of entries it has read with that number.

**Original decision**
> 56 count it, if you are getting snapshot list , each request respons with total number of entries available at the moment  
> in the field results, you can check rest api spec , you can compare final number of entries with one provided there to see in any snapshot was lost in a process

**Decided by**
the user. The author checked the field against the recordings. `results` is the count of the list after `search` and before paging, on the list of the pool's snapshots and on that of one volume's. The REST module already reads it, and the code that calls it drops it (`pkg/rest/types_methods.go:108`, `:120`; `pkg/rest/storageapi.go:107`). The author reads four things into the answer:

- The comparison is how the later work of [question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) finds a lost snapshot. That work stays under kub-testing T20, and the plugin keeps reading page by page. [Question 71](#71-td_plugin_driver_no_check_for_lost_snapshot_in_paged_list) later decides that this document adds no check.
- The plugin compares after it has dropped the repeats, so that each snapshot counts once.
- The answer does not say what the plugin does when the two numbers differ. Reading the list again is one way. The later work decides it.
- The count of faults against CSI v1.9.0 stays at one. The skip needs a list of more than 100 snapshots, and csi-sanity's list tests make five (csi-test v5.6.0, `pkg/sanity/controller.go:1123-1150`). So it fails no test of compatibility, where the connection reset can fail two.

**References**
[question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later); [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot); kub-testing T20; jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp` and `.../pools/+poolname+/volumes/+volumename+/snapshots/GET.tsp`

Code: `pkg/driver/common.go:41-61` (`readList`), `:78-99` (`mergePages`); `pkg/rest/storageapi.go:107`; `pkg/rest/types_methods.go:108`, `:120`

#### 57 `td_plugin_pool_name_at_most_12_characters_checked_at_start`

**Question**
How long may the name of the pool be? Today the plugin takes any name from the `pool` key of its configuration and checks nothing about it (`pkg/common/common.go:100`, `pkg/controller/controllerplugin.go:223`). The pool's name is part of a snapshot's full name on JovianDSS, `<pool>/<zvol>@<name>`, which has at most 255 characters. So the room that is left for the names of a volume and its snapshot differs from pool to pool (questions [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)).

**Choices**

- leave the length open, so that the room for names depends on the pool;
- hold the name to a fixed length, and check it when the plugin starts.

**Decision**
The pool's name has at most 12 characters. The plugin checks the configured name when it starts. With a longer name the plugin fails: its setup ends with an error that names the pool and the limit, and the process ends ([question 12](#12-td_plugin_failed_setup_ends_process)).

**Original decision**
> please add mark to the adr that pool name size should not be longer then 12 chars  
> plugin should check it during the start and if name is longer plugin should fail

**Decided by**
the user. The author reads three things into the answer:

- "Size" is the number of characters of the `pool` key.
- "Fail" is the failed setup of [question 12](#12-td_plugin_failed_setup_ends_process). The process ends, and its pod restarts until the configuration is corrected.
- Both builds read the same configuration, so the check holds for the NFS build too ([question 13](#13-td_plugin_shared_code_changes_both_builds)).

The author adds what the limit gives. The room for names is then the same in every pool the plugin serves. A hashed snapshot name of 67 characters fits under every volume: 12 + 1 + 128 + 1 + 67 is 209. A readable snapshot name of up to 113 characters fits under the longest volume name the plugin makes: 12 + 1 + 128 + 1 + 113 is 255.

**References**
questions [12](#12-td_plugin_failed_setup_ends_process), [13](#13-td_plugin_shared_code_changes_both_builds), [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form); [Risks](#risks), risk 17; [Testing](#testing) step 26; `deploy/cfg/cfg.yaml:3`, the pool of the shipped example

Code: `pkg/common/common.go:100`, the `pool` key; `pkg/controller/controllerplugin.go:223` (`SetupControllerPlugin`)

#### 58 `td_plugin_example_configurations_set_idletimeout_120s`

**Question**
Should the shipped example configuration keep `idletimeout: 30s`? Today both example configurations set the key to 30 s (`deploy/cfg/cfg.yaml:14`, `deploy/dev/cfg.yaml:14`). A volume delete in a pool of a hundred volumes or more can take up to 112 s, so a request with that timeout fails ([bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete)). [Question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags) gives the key a default of 120 s. A default holds only where the key is not set, so a user who copies the example keeps 30 s.

**Choices**

- set the examples to 120 s;
- take the key out of the examples, so that the default applies;
- leave 30 s.

**Decision**
The shipped example configurations set `idletimeout` to 120 s. A configuration copied from an example then covers the slowest volume delete recorded.

**Original decision**
> 58 set the examples to 120s

**Decided by**
the user. The author reads "the examples" as the two files `deploy/cfg/cfg.yaml` and `deploy/dev/cfg.yaml`. The author adds that the configuration guides follow them: their example shows the same key with 30 s (`docs/configuration.md:25`, `docs/configuration-nfs.md:25`).

**References**
[question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags); [bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete); [Affected systems and files](#affected-systems-and-files), Table 7; [Testing](#testing) step 19

#### 59 `td_plugin_ctrl_list_volumes_reports_real_source`

**Question**
What should ListVolumes report as the source of a volume that was made from a snapshot or from another volume? Today the code that fills in the source is wrong in three ways ([crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source](#crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source)). It crashes on a clone of a snapshot whose name the plugin does not read. It never reports a snapshot as a source. It reports a clone of a volume as cloned from itself. In CSI the source of a listed volume is an optional field.

**Choices**

- report no source in ListVolumes;
- report the real source.

**Decision**
ListVolumes reports the real source of a volume, as the CSI specification has it: the ID of a snapshot for a volume made from a snapshot, and the ID of a volume for a volume cloned from one. A volume whose origin snapshot carries the volume's own name is reported as cloned from the origin's volume, because that snapshot is the intermediate snapshot of a clone. A volume whose origin snapshot is one the plugin reads is reported as made from that snapshot. Any other volume is reported without a source.

**Original decision**
> 59 report real source, according to csi spec

**Decided by**
the user. The author reads the answer as the second choice, with its three rules. The author adds one more: a source is reported only when the plugin reads the name of the origin volume too, so that the list holds no ID that another call refuses.

**References**
[crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source](#crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source); [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name); [rule_csi_volume_from_source_reports_its_source](#rule_csi_volume_from_source_reports_its_source); [impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source); [Testing](#testing) step 4

Code: `pkg/controller/listers.go:193-216`, `:239-262`; `pkg/driver/iscsi_driver.go:160-173`, the intermediate snapshot of a clone

#### 60 `td_plugin_node_every_command_stops_with_its_call`

**Question**
What should the node do with a command that is still running when its call's time is up? Today NodeStageVolume runs `iscsiadm`, the format and the mount without the deadline of its call ([bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline)). A command that hangs outlives its call, and runs beside the CO's retry. [Question 9](#9-td_plugin_lock_per_volume_taken) gives the node a lock per volume, so a retry answers Aborted while the first call still runs. A command that never ends would then hold the lock for good.

**Choices**

- stop `iscsiadm` with the call, and let a format or a mount finish;
- stop every command with the call;
- stop nothing, and rely on the lock.

**Decision**
The node stops every command with its call. `iscsiadm`, the format and the mount run with the context of the call, and end when the call's time is up or the CO cancels it. Nothing of a call outlives it, and the lock of [question 9](#9-td_plugin_lock_per_volume_taken) is free for the retry. A format that is cut short can leave a file system half made ([risk 18](#risks)).

**Original decision**
> 60 stop every command with the call

**Decided by**
the user. The author reads two things into the answer:

- The call then answers the error of its context, DeadlineExceeded or Canceled.
- "Nothing of a call outlives it" holds for its commands. The tenth review found one thing that does: the read of the device's first 4 KiB that stage 5 adds ([question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5)), which Go cannot stop. The stage leaves it behind, and its retry does not wait for it ([question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag); `review/2026-12-09-adr-0003-readiness-review-10.md`, finding 3).
- The format and the mount run through the mount library, which takes no context. The node gives the library a command runner whose commands carry the context of the call (`pkg/node/host.go:92-95`). The library runs `mount` and `umount` outside that runner, so the node also gives it a mount interface whose commands carry the context ([impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call)).

**References**
[bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline); [question 9](#9-td_plugin_lock_per_volume_taken); [impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call); [Risks](#risks), risk 18; [Testing](#testing) steps 15 and 27

Code: `pkg/node/iscsi_stage.go:85-114`; `pkg/node/host.go:90-125` (`FormatMountVolume`)

#### 61 `td_plugin_node_unstage_finds_target_by_hash_of_volume_id`

**Question**
How should NodeUnstageVolume find the iSCSI session it has to close? Today NodeUnstageVolume only unmounts, and each unstaged volume leaves a session and a device behind ([bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout)). The request of an unstage carries the volume ID and the staging path, and nothing of the target. The target's name ends with the SHA-256 of the volume's name (`pkg/driver/iscsi_driver.go:607-608`), and the volume ID is that name.

**Choices**

- work the target's name out from the volume ID;
- keep a record at stage, in a file beside the staging path;
- read the device behind the staging mount before the unmount.

**Decision**
NodeUnstageVolume works the target's name out from the volume ID. It takes the SHA-256 of the volume ID, and looks among the node's sessions and node records for the target whose name ends with that hash. It logs out of that target and deletes its node record, in the iSCSI build alone. Nothing is kept on disk, and the way holds after a restart of the node container.

**Original decision**
> 61 go with identification through hash

**Decided by**
the user. The author reads the answer as the first choice, and adds two things:

- The driver and the node take the hash from one function, so that the two cannot drift apart.
- An unstage that finds no session and no node record of the target answers OK.

**References**
[bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout); [impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out); [Testing](#testing) step 14

Code: `pkg/driver/iscsi_driver.go:607-608`, `pkg/driver/targetid.go:28`, the name of a target; `pkg/node/nodeplugin.go:156`, `pkg/node/stage.go:50-67`

#### 62 `td_plugin_driver_delete_snapshot_deletes_attach_clones_only`

**Question**
Which clones of a snapshot should DeleteSnapshot delete with it? Today, when JovianDSS refuses to delete a snapshot because it has clones, the driver deletes every clone whose name starts with `s` ([dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots)). A volume cloned by hand under such a name is lost. [Question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot) gives the forms `se_`, `shv_` and `sj_` to the clones made to attach a snapshot, and the CSI plugin makes none of them.

**Choices**

- delete none, and answer FailedPrecondition with the names of the clones;
- delete the clones named `se_`, `shv_` and `sj_`.

**Decision**
DeleteSnapshot deletes the clones of its snapshot that are named `se_`, `shv_` or `sj_`. Any other clone keeps the snapshot: a clone whose name starts with `v`, and a clone whose name is in none of the plugin's forms. DeleteSnapshot then answers FailedPrecondition, and its message names each clone that prevents the delete.

**Original decision**
> 62 delete se_ ,  shv_  and  sj_ , if snapshot have clone starting with v or its name is not formatted by plugin return failed precondition and return name or names of a clones that prevent removal

**Decided by**
the user. The choice was put with its cost: a clone that a virtual machine of a Proxmox cluster still uses is deleted under it ([risk 14](#risks)). The author reads three things into the answer:

- The call looks at all the clones first. When one of them keeps the snapshot, it deletes nothing, and no attach clone either. [Question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails) later decides otherwise: the attach clones go first, and the call then fails.
- A name counts as `se_`, `shv_` or `sj_` only when its rest fits that form. A clone with one of the three prefixes and another rest keeps the snapshot.
- An attach clone that JovianDSS refuses to delete keeps the snapshot as well, and is named in the message.

**References**
[dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots); [question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot); [impl_plugin_driver_delete_snapshot_judges_clones_by_their_form](#impl_plugin_driver_delete_snapshot_judges_clones_by_their_form); [Risks](#risks), risk 14; [Testing](#testing) step 12

Code: `pkg/driver/iscsi_driver.go:517-578` (`DeleteSnapshot`); `pkg/controller/controllerplugin.go:759-760`

#### 63 `td_plugin_ctrl_volume_without_a_size_gets_1_gib`

**Question**
What size should a volume get when the request names none? Today a CreateVolume without a capacity range asks JovianDSS for 0 bytes ([bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured)). CSI lets the plugin choose the size then. The smallest volume the plugin makes has 16 MiB (`pkg/controller/controllerplugin.go:61`).

**Choices**

- give it the smallest size, 16 MiB;
- give it 1 GiB.

**Decision**
A volume that is made without a size has 1 GiB.

**Original decision**
> 63 make it 1 GiB

**Decided by**
the user. The author reads two things into the answer:

- 1 GiB is 1024 MiB.
- A request that gives a limit and no required size gets 1 GiB as well, or its limit where that is smaller. A limit below 16 MiB answers OutOfRange, as today.

**References**
[bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured); [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size)

Code: `pkg/controller/controllerplugin.go:384-396`, `:529-535`; `pkg/driver/iscsi_driver.go:72-88`

#### 64 `td_plugin_driver_repeated_clone_replaces_leftover_snapshot`

**Question**
What should a repeated clone do with the snapshot that its first try left behind? Today, when the intermediate snapshot of a clone exists already, the driver deletes it and answers AlreadyExists ([bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists)). CSI gives that code for a volume that exists with other properties. The snapshot carries the new volume's name, so only an earlier try of the same request can have made it.

**Choices**

- use it, and make the clone from the snapshot that is there;
- replace it with a new snapshot.

**Decision**
The driver replaces it. It deletes the snapshot that the first try left, takes a new one and makes the clone from that. The clone then holds the source's data as of the retry.

**Original decision**
> 64 replace it

**Decided by**
the user. The author adds one thing: when JovianDSS refuses to delete the snapshot that was left, the call answers that error and makes nothing.

**References**
[bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists); [impl_plugin_driver_clone_retry_makes_the_clone](#impl_plugin_driver_clone_retry_makes_the_clone)

Code: `pkg/driver/iscsi_driver.go:160-170` (`CreateVolumeFromVolume`)

#### 65 `td_docs_stages_after_first_keep_drafted_order`

**Question**
In which order should the stages after stage 1 be done? The draft of [What changes](#what-changes) has them in this order: the leftovers (2), names and IDs (3), the controller (4), the node (5), time and deployment (6), documents (7). Only stage 1 has a decision behind it.

**Choices**

- keep the order of the draft;
- put the node and the deployment first, as 1, 2, 5, 6, 3, 4, 7.

**Decision**
The stages keep the order of the draft: the leftovers, names and IDs, the controller, the node, time and deployment, documents.

**Original decision**
> 65 go with current order

**Decided by**
the user

**References**
[What changes](#what-changes); [question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage); [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)

#### 66 `td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero`

**Question**
Should a volume made from a snapshot or from another volume be allowed to be larger than its source? Today such a volume gets the size of its source, and the plugin answers a capacity of 0 ([bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured)). A claim that is restored from a snapshot can ask for more than the snapshot holds. The plugin has no call that grows a volume. JovianDSS has one: a PUT of the volume with a new size (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/+volumename+/PUT.tsp`).

**Choices**

- refuse it with OutOfRange;
- grow the new volume to the size asked for.

**Decision**
The plugin grows it. It makes the volume from its source, and then grows it to the size the request requires. [Question 81](#81-td_plugin_node_stage_grows_file_system_to_device) later has NodeStageVolume grow the file system to the size of the device. The REST module gains the call that sets a volume's size. No reply of the iSCSI build gives a volume a capacity of 0, because every volume has a size: the plugin answers the size that JovianDSS holds for it.

**Original decision**
> 66 grow it + plugin should not return size 0, because every volume have a size

**Decided by**
the user. The author reads four things into the answer:

- The size answered is the one read back from JovianDSS, in every reply that names a volume: CreateVolume for a new volume, for one that exists and for one made from a source, and ListVolumes.
- When the grow fails, the plugin deletes the volume that this call made and answers the error. A retry then starts from nothing. [Question 74](#74-td_plugin_ctrl_volume_that_fails_to_grow_deleted_and_error_answered) later keeps it so.
- A request that limits the size to less than the source holds answers OutOfRange, because the plugin does not shrink a volume.
- The NFS build reads a NAS volume without a quota as size 0 (`bug_plugin_driver_nas_quota_null_size_zero`), in code of its own ([question 13](#13-td_plugin_shared_code_changes_both_builds)). So the rule of no capacity of 0 holds for the iSCSI build, and the later record on the NFS build takes the rest ([Future work: the NFS build](#future-work-the-nfs-build)).

**References**
[question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib); [bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured); [question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need); [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size); [Testing](#testing) step 4; jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/+volumename+/PUT.tsp`

Code: `pkg/controller/controllerplugin.go:384-396`, `:506`, `:548`, `:560`; `pkg/controller/listers.go:220`, `:266`

#### 67 `td_plugin_waits_for_target_and_device_last_as_long_as_the_call`

**Question**
How long should the plugin wait for a new target to become active, and for its device to appear on the node? Today the driver reads a new target three times with no pause between the reads ([bug_plugin_driver_iscsi_publish_target_wait_does_not_wait](#bug_plugin_driver_iscsi_publish_target_wait_does_not_wait)). The node does not wait for the device at all ([bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login)). The draft waits up to 10 seconds in each place.

**Choices**

- wait up to 10 seconds in each place;
- wait until the call's time is up.

**Decision**
Both waits last until the time of their call is up. The driver reads a new target once a second until it is active, and the node looks for the device once a second until it appears. The deadline that the CO gives the call decides when either gives up.

**Original decision**
> 67 weit untill request timeout

**Decided by**
the user. The author reads two things into the answer:

- "Request timeout" is the deadline of the CSI call, which the sidecar or the kubelet sets. It is not the `idletimeout` of one REST request.
- A call that carries no deadline, as csi-sanity and the command line tools send, waits 60 seconds at most, so that it cannot wait for ever. [Question 73](#73-td_plugin_waits_without_call_deadline_last_60_seconds) later keeps it so. The 60 seconds are the `--timeout` the manifests give the attacher ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)).

**References**
[bug_plugin_driver_iscsi_publish_target_wait_does_not_wait](#bug_plugin_driver_iscsi_publish_target_wait_does_not_wait); [bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login); [question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags); [question 60](#60-td_plugin_node_every_command_stops_with_its_call); [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts)

Code: `pkg/driver/iscsi_driver.go:664-680`; `pkg/node/iscsi_stage.go:111-112`

#### 68 `td_plugin_node_shipped_manifests_set_talos_iscsiadm_path`

**Question**
Which value should the shipped node manifests give `ISCSIADM_HOST_PATH`? Under [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths) the manifests carry the variable, and the wrapper tries the usual paths when it is not set. The path on Talos, `/usr/local/sbin/iscsiadm`, is one of the usual paths.

**Choices**

- leave the variable empty;
- set it to the path on Talos.

**Decision**
The shipped node manifests set `ISCSIADM_HOST_PATH` to `/usr/local/sbin/iscsiadm`, the path on Talos. They behave as today. A user on another distribution changes the value, or takes the variable out, and the wrapper then tries the usual paths ([question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths)).

**Original decision**
> 68 set it to the path of Talos

**Decided by**
the user

**References**
[question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths); [bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path); [impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths](#impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths); [Testing](#testing) step 23

#### 69 `td_plugin_driver_nfs_build_reads_new_name_format_only`

**Question**
Should the NFS build also stop serving the volumes that an earlier release named `vp_` or `vb_`? The two builds share the code that names a volume and reads its name ([question 13](#13-td_plugin_shared_code_changes_both_builds), [question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)). [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) ends the reading of today's forms. The NFS build does not work at present ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)).

**Choices**

- yes, both builds read the new format only;
- no, the NFS build goes on reading today's forms.

**Decision**
Both builds go with the new format. The NFS build writes and reads the names that the iSCSI build does, and it no longer serves a volume that an earlier release named `vp_` or `vb_`.

**Original decision**
> 69 both builds go with new format

**Decided by**
the user

**References**
[question 13](#13-td_plugin_shared_code_changes_both_builds); [question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes); [question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names); [question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read); [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format); [Risks](#risks), risk 15

#### 70 `td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails`

**Question**
When one clone keeps a snapshot, should DeleteSnapshot still delete the snapshot's attach clones? Under [question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only), DeleteSnapshot deletes the clones named `se_`, `shv_` and `sj_`, and answers FailedPrecondition when another clone keeps the snapshot. The draft deletes nothing in that case.

**Choices**

- delete nothing;
- delete the attach clones anyway.

**Decision**
DeleteSnapshot deletes the clones that carry a snapshot's naming, `se_`, `shv_` and `sj_`, and then fails. It answers FailedPrecondition and names the clones that keep the snapshot. The attach clones are gone when the call is sent again.

**Original decision**
> 70 delete clone with snapshot naming and then fail

**Decided by**
the user. The author reads "snapshot naming" as the three forms of [question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only). This sets aside the author's first reading there, that a call which fails deletes nothing.

**References**
[question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only); [dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots); [impl_plugin_driver_delete_snapshot_judges_clones_by_their_form](#impl_plugin_driver_delete_snapshot_judges_clones_by_their_form); [Risks](#risks), risk 14; [Testing](#testing) step 12

#### 71 `td_plugin_driver_no_check_for_lost_snapshot_in_paged_list`

**Question**
Should this document add the check that tells a lost snapshot, or leave it to later work? [Question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) keeps the paged read and leaves the fix of a skipped snapshot to later work (kub-testing T20). [Question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) gives the way to find one: compare the number of entries read with the `results` of the reply. The REST module reads that number already, and its caller drops it.

**Choices**

- leave the check to later work;
- add the check now.

**Decision**
This document adds no check. The user reads the specification as letting a list be incomplete; the author's note below says where it does.

**Original decision**
> 71 no need for additional check as csi spec allows incomplete lists

**Decided by**
the user. The author looked the rule up. The specification says of ListSnapshots that a CO pages through while snapshots are made or deleted: the CO "MAY either witness duplicate snapshots in the list, not witness existing snapshots, or both", and "SHALL NOT expect a consistent \"view\" of all snapshots" ([ListSnapshots](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#listsnapshots)). The author notes one difference: the plugin can also lose a snapshot in a list that does not change, when it reads the appliance's pages. The finding stays in the Appendix as [question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) has it, and kub-testing T20 holds what is left of it.

**References**
[question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding); [question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later); [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot); kub-testing T20

#### 72 `td_plugin_smaller_fixes_accepted_as_drafted`

**Question**
Are the smaller fixes right as the draft has them? No decision of the user covers these fixes. The author chose each, and the items of [What changes](#what-changes) hold them:

- a mount check that fails for a reason other than a missing path fails its call with Internal;
- a stage that meets a session from an earlier try goes on to the mount;
- a message names a snapshot without a CSI name by its name on JovianDSS;
- a reader-only volume is mounted read-only and never formatted, and a stage of one without a file system answers FailedPrecondition;
- NodeExpandVolume answers Unimplemented;
- when an attach is answered busy, the driver reads the target's volumes. It goes on when the volume is there, and the publish answers FailedPrecondition when it is not;
- a required size above the limit answers OutOfRange;
- the default volume capability is a mount with SINGLE_NODE_WRITER, and CreateVolume refuses a capability of the block type;
- the controller locks a new volume by its name, a clone also by its source, a snapshot create by its source volume, and a snapshot delete by the snapshot's volume;
- a node publish with nothing staged answers FailedPrecondition;
- a start that fails exits with a status other than 0;
- a name in the form `vh_` or `sh_` is read only when its sanitized part fits the name it decodes to.

**Choices**

- accept them as drafted;
- change some of them, each with a question of its own.

**Decision**
The twelve fixes stand as the draft has them.

**Original decision**
> 72 accept as drafted

**Decided by**
the user

**References**
[What changes](#what-changes)

#### 73 `td_plugin_waits_without_call_deadline_last_60_seconds`

**Question**
How long should a call wait for a target or a device when it carries no deadline? Under [question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call) both waits last until the time of their call is up. A call from a sidecar or from the kubelet carries a deadline. csi-sanity and the plugin's command line tools send calls without one, and such a call would wait for ever. The answer to question 67 speaks of the timeout of the request, and such a call has none. The choices:

- let it wait 60 seconds at most: a call without a deadline fails after a minute;
- set no limit: a call without a deadline waits until its sender gives up, and a csi-sanity test of a target that never comes up does not end.

**Decision**
A call that carries no deadline waits 60 seconds at most: the driver for its new target, and the node for its device. The 60 seconds are the `--timeout` that the manifests give the attacher ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)).

**Original decision**
> 73 wait for 60 seconds

**Decided by**
the user

**References**
[question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call); [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts)

#### 74 `td_plugin_ctrl_volume_that_fails_to_grow_deleted_and_error_answered`

**Question**
What should CreateVolume do with a new volume that it cannot grow? Under [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero) a volume made from a source is grown to the size asked for. The grow is a second request, sent when the new volume exists already. The answer to question 66 says to grow the volume, and not what follows when that fails. The choices:

- delete the new volume and answer the error: a call that fails leaves nothing behind, and a retry starts from nothing;
- keep the new volume and answer the error: a retry finds a volume smaller than asked for, and has to grow that one.

**Decision**
CreateVolume deletes the volume that it made, and answers the error of the grow. A retry starts from nothing.

**Original decision**
> 74 delete the new volume and answer with error

**Decided by**
the user

**References**
[question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero); [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size); [bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured)

#### 75 `td_plugin_ctrl_publish_to_second_node_left_for_later`

**Question**
Should ControllerPublishVolume refuse a volume that is already published to another node? Today the plugin makes one target for each volume and does not look at the node of a publish (`pkg/driver/iscsi_driver.go:594-680`). A publish to a second node finds that target and answers success, so both nodes can log in to it. A ControllerUnpublishVolume for either node deletes the target (`:683-716`), and the other node loses the volume. The specification expects FailedPrecondition to a publish of a volume that is published at another node and has no multi-node capability. It also asks an unpublish that names a node to unpublish the volume from that node. The iSCSI build offers the single-node modes only. The question was open for three reasons: no decision covered it; Kubernetes sends no such pair for a ReadWriteOnce claim, and csi-sanity has no test of it; and the plugin cannot tell today which node a target serves. The choices:

- leave it to the later record on target access (kub-testing T14), where one target per node takes the case away: no code changes here, and the Decision and Consequences count a second fault against CSI v1.9.0 until then;
- refuse it here: ControllerPublishVolume looks for a VolumeAttachment of the volume to another node, through the Kubernetes client of [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes), at the cost of two more requests to the Kubernetes API in every publish and about 100 lines.

**Decision**
This document leaves it for later. A publish to a second node goes on answering success, and an unpublish for one node goes on deleting the target that both use. The Decision and Consequences count it as a second fault against CSI v1.9.0. The Appendix holds it as [bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok), with the rule [rule_csi_publish_to_second_node_answers_failed_precondition](#rule_csi_publish_to_second_node_answers_failed_precondition). kub-testing T21 holds the work, beside the later record on target access of [question 7](#7-td_plugin_target_access_per_node_later_record).

**Original decision**
> 75 leave it for later, please create apropriate issues record

**Decided by**
the user. The author reads "issues record" as an entry in kub-testing's tracker, T21. The author counts the fault as a finding of the Appendix left for later, as [question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) did for the paged read, so that the count of findings left for later stays true.

**References**
[bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok); [rule_csi_publish_to_second_node_answers_failed_precondition](#rule_csi_publish_to_second_node_answers_failed_precondition); [question 7](#7-td_plugin_target_access_per_node_later_record); [question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes); [Future work: target access](#future-work-target-access); kub-testing T14 and T21; the specification's [ControllerPublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume-errors), "Volume published to another node"

Code: `pkg/driver/iscsi_driver.go:594-716`; `pkg/controller/controllerplugin.go:933-937`

#### 76 `td_plugin_driver_volume_resize_method_added`

**Question**
How should the driver grow a volume that CreateVolume made from a source? [Question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero) has CreateVolume grow such a volume to the size the request requires. The controller reaches the appliance through the driver's interface, `CSIDriver` (`pkg/driver/driver.go:32-61`), which has no call that grows a volume: its `ExpandVolume` is a comment (`:60`). `CreateVolumeFromSnapshot` and `CreateVolumeFromVolume` take no size (`:47-48`). The question was open because the Decision kept the driver's interface but for one new method, and because both builds share the interface. The choices:

- add a method that sets a volume's size: the controller calls it after it makes a volume from a source; both drivers implement it, the NFS one through the quota of its NAS volume; the Decision then names two new methods;
- give `CreateVolumeFromSnapshot` and `CreateVolumeFromVolume` the size the request requires: each driver grows the volume it made; two signatures change in both drivers.

**Decision**
The driver's interface gains a method that sets a volume's size, `ResizeVolume`. CreateVolume calls it after it makes a volume from a source, when the request requires more than the source holds. The iSCSI driver sends a `PUT` of the volume with its new size, and the NFS driver a `PUT` of the NAS volume with its new quota. [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size) gives the two calls as jdss-rest-api-spec records them. The Decision names two new methods of the interface.

**Original decision**
> 76 resize should be added, you can check jdss-rest-api-spec for detailed information on joviandss rest api

**Decided by**
the user. The author reads "resize should be added" as the first choice, a method of its own. From jdss-rest-api-spec the author takes four things. `PUT pools/<pool>/volumes/<volume>` takes `size` alone, as a string of digits, and answers 201. `PUT pools/<pool>/nas-volumes/<dataset>` takes `quota`, and a refused value changes nothing. Both answer a volume that does not exist with 500 `ZfsResourceError` errno 1. Only a grow was recorded.

**References**
[question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero); [question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need); [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size); jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/+volumename+/PUT.tsp` and `.../nas-volumes/+datasetname+/PUT.tsp`

Code: `pkg/driver/driver.go:32-61`; `pkg/rest/storageapi.go:135-151`; `pkg/rest/nas_volumes.go:7-20`

#### 77 `td_plugin_node_stage_discovery_dropped`

**Question**
Should stage 1 also correct the discovery command of NodeStageVolume? Today the stage runs `iscsiadm -m discovery -p <portal> -t <target IQN> -o new` (`pkg/node/iscsi_stage.go:85`). The option `-t` takes a type of discovery, such as `sendtargets`. What `iscsiadm` does with an IQN there is not known ([gap_lab_iscsi_discovery_with_target_name_as_discovery_type](#gap_lab_iscsi_discovery_with_target_name_as_discovery_type)). The question was open because stage 1 could turn every stage into one that fails, because [Testing](#testing) step 14 could decide it, and because a login does not need the discovery. The choices:

- send `-t sendtargets` in stage 1;
- drop the discovery in stage 1, and make the node record directly;
- decide after Testing step 14.

**Decision**
Stage 1 drops the discovery. For each address of the target, the stage makes the node record and logs in. What changes lists the commands that a stage and an unstage run, step by step.

**Original decision**
> 77 drop discovery step, and draft to adr steps that are actualy done

**Decided by**
the user. The author reads "steps that are actually done" as the commands that NodeStageVolume and NodeUnstageVolume run after the change. [impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in) lists them after stage 1, [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts) after stage 5, and [impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out) for the unstage. The gap of the discovery argument no longer bears on the work.

**References**
[gap_lab_iscsi_discovery_with_target_name_as_discovery_type](#gap_lab_iscsi_discovery_with_target_name_as_discovery_type); [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored); [Testing](#testing) step 14

Code: `pkg/node/iscsi_stage.go:81-122`

#### 78 `td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists`

**Question**
Should a repeated NodeStageVolume or NodePublishVolume with a different capability answer AlreadyExists? Today NodePublishVolume answers OK when its target path is a mount already, whatever it was asked (`pkg/node/publish.go:52-54`). The draft had NodeStageVolume answer OK when its staging path is a mount already. The specification answers OK only to a volume that is staged or published with the same capability, and with the same `readonly` flag for a publish, and AlreadyExists to one that is not. The question was open because no finding held it, because Kubernetes and csi-sanity send no such call, and because the check has to read what is mounted. The choices:

- check it: a stage or a publish that differs from what is mounted answers AlreadyExists, with about 60 lines in the node, a new finding and a Testing step;
- leave it: the node answers OK to such a call, and the plugin breaks CSI v1.9.0 in one more place.

**Decision**
NodeStageVolume and NodePublishVolume follow the specification. A call whose path is a mount already compares that mount with its request. It answers OK when they match, and AlreadyExists when they differ. Where the two differ only in what the node does not compare: the mount flags of a stage, and anything but read-only for a publish, the call answers OK: that departs on purpose from [rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists](#rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists). The Appendix holds the fault as [bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok), with the rule [rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists](#rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists) and [Testing](#testing) step 28.

**Original decision**
> 78 follow csi spec instructions

**Decided by**
the user. The author reads the answer as the first choice, and reads what is compared from what the node can see of a mount:

- For a stage, the file system type and whether the mount is read-only. The access mode SINGLE_NODE_READER_ONLY asks for a read-only mount.
- For a publish, whether the bind mount is read-only. The `readonly` flag or the access mode SINGLE_NODE_READER_ONLY asks for one.
- The mount flags are not compared. The kernel lists a mount's options in its own form, and leaves out flags such as `defaults`. A comparison of flags would refuse a repeat that is identical.

**References**
[bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok); [rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists](#rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up); [Testing](#testing) step 28; the specification's [NodeStageVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodestagevolume-errors) and [NodePublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodepublishvolume-errors)

Code: `pkg/node/publish.go:52-54`; `pkg/node/nodeplugin.go:99-135`

#### 79 `td_plugin_driver_plain_name_takes_proxmox_plugin_test`

**Question**
Should a CSI name with a letter outside ASCII be written plain, as the Proxmox plugin writes it? The draft took a name as plain when it holds only ASCII letters and digits, `_` and `-`. The Proxmox plugin takes a name as plain when it matches `^[-\w]+$` (JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py:25`). In Python that matches the letters and digits of any script. Both plugins sanitize a name with `[^A-Za-z0-9_-]`. So a name with a letter outside ASCII would be written `vh_` or `sh_` by this plugin, and `v_` or `s_` by the Proxmox plugin. No decision recorded the difference. Kubernetes generates ASCII names only. The choices:

- keep the ASCII test, and record the difference;
- take the Proxmox plugin's test.

**Decision**
The plugin takes the Proxmox plugin's tests, so that a plain name and a `vh_` or `sh_` name follow one standard in both plugins. A name is plain when it matches the Go form of `^[-\w]+$`, `^[\p{L}\p{N}_-]+$`. The sanitized name writes `_` for each character that `[^A-Za-z0-9_-]` matches, as the Proxmox plugin does. [Question 80](#80-td_plugin_driver_plain_name_ascii_only) develops this decision and sets its answer aside: the plugin's test takes ASCII only, as the user had read `^[-\w]+$`. Question 79 keeps its name and its first answer ([question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept)).

**Original decision**
> 33 put it as separate quesion and use proxmox regexp to have common standard for plan and vh_ names

**Decided by**
the user. The question was point 33 of a review of this document, and takes the next number here. The author reads "plan" as plain. The author adds what the recordings show. JovianDSS refuses a volume or a snapshot whose name holds a letter outside ASCII, sent as UTF-8, with 500 `UnicodeDecodeError` (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST-scenarios.json` and `.../volumes/+volumename+/snapshots/POST-scenarios.json`, the cases `char-unicode-latin-create` and `char-unicode-cjk-create`). So a CSI name with such a letter gets a name that JovianDSS refuses, as the Proxmox plugin's does. Under the ASCII test it would have taken a `vh_` or `sh_` name that JovianDSS takes ([risk 19](#risks)).

**References**
[impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format); questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) and [46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose); [Risks](#risks), risk 19; [Testing](#testing) step 25; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py`

Code: `jdssc/jdssc/jovian_common/jdss_common.py:25`, `:126-134` (JovianDSS-Proxmox); the segment [A name from a CSI name](#code-segments)

#### 80 `td_plugin_driver_plain_name_ascii_only`

**Question**
Should the plugin's test of a plain name take ASCII only? Under [question 79](#79-td_plugin_driver_plain_name_takes_proxmox_plugin_test) it takes the Proxmox plugin's `^[-\w]+$`. The user had read that pattern as ASCII only. In Python 3, `\w` in a pattern of a string takes the letters and digits of any script, and only `re.ASCII` holds it to ASCII: `zfaąb`, `café`, `Жук` and `名前` are plain as the Proxmox plugin compiles the pattern, and not with `re.ASCII`. JovianDSS refuses a name with a letter outside ASCII ([risk 19](#risks)). The choices:

- take ASCII in both plugins: `^[A-Za-z0-9_-]+$` here, and `re.ASCII` in the Proxmox plugin;
- take ASCII in this plugin only, and leave the Proxmox plugin as it is;
- keep question 79 as it stands.

**Decision**
A name is plain when it holds only ASCII letters and digits, `_` and `-`: `^[A-Za-z0-9_-]+$`. A name with any other character takes the form `vh_` or `sh_`, sanitized with the Proxmox plugin's `[^A-Za-z0-9_-]`. A name with a letter outside ASCII therefore gets a name that JovianDSS takes. The user changes the Proxmox plugin's test at another time. Until then the two plugins differ only for a name with a letter outside ASCII, which JovianDSS refuses from the Proxmox plugin.

**Original decision**
> regarding quesiont 79, I thought that ^[-\w]+$ will allow only ascii chars, no?

and, after the author showed what the pattern takes in Python 3:

> please use ASCII check and regexp check for CSI plugin
> I will update proxmox plugin other time

**Decided by**
the user. The author reads "ASCII check" as the test of a plain name, `^[A-Za-z0-9_-]+$`, and "regexp check" as the sanitizing `[^A-Za-z0-9_-]`, which both plugins share. Under [question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept) the changed answer has a number of its own, and question 79 keeps its name.

**References**
[question 79](#79-td_plugin_driver_plain_name_takes_proxmox_plugin_test); [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format); [Risks](#risks), risk 19; [Testing](#testing) step 25; JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/jdss_common.py:25`

Code: the segment [A name from a CSI name](#code-segments)

#### 81 `td_plugin_node_stage_grows_file_system_to_device`

**Question**
Should NodeStageVolume grow a file system that is smaller than its device? Under [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero) a volume made from a source is grown to the size asked for, but its file system keeps the size of the source. The plugin offers no expansion: NodeExpandVolume answers Unimplemented. The specification gives CreateVolume two answers to a larger size: "refuse such a call with `OUT_OF_RANGE` error", or "provide a volume that, when presented to a workload by `NodePublish` call, has both the requested (larger) size and contains data". It adds: "it's the responsibility of the Plugin to resize the filesystem of the newly created volume at (or before) the `NodePublish` call" ([CreateVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume)). The choices:

- grow the file system at stage, after the mount, when the device is larger;
- refuse a larger size with OutOfRange, which reverses question 66.

**Decision**
NodeStageVolume grows the file system to the size of its device, after the mount, when the device is larger. A volume made from a source and grown under question 66 then shows its size to the pod.

**Original decision**
> 1 grow at stage

**Decided by**
the user, on point 1 of a review of this document. The author reads three things into the answer:

- The grow uses the mount library's `ResizeFs`, which runs `resize2fs` for ext4 and `xfs_growfs` for XFS on the mounted file system.
- It runs with the context of the call, as every command of the node does ([question 60](#60-td_plugin_node_every_command_stops_with_its_call)).
- A reader-only volume is mounted read-only, and is not grown.

**References**
[Testing](#testing) step 4; [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero); [bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured)

#### 82 `td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first`

**Question**
Should DeleteVolume refuse a volume with snapshots before it removes the intermediate snapshots? Today, and after this document, DeleteVolume first removes the intermediate snapshots that clones left, and then answers FailedPrecondition when other snapshots remain. The specification says the volume "MUST NOT be altered in any way by the request" when the plugin answers FailedPrecondition for its snapshots ([DeleteVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume)). The choices:

- check first, and remove the intermediate snapshots only when the delete goes through;
- keep the order, and declare a departure.

**Decision**
The order stays. Removing the intermediate snapshots does not alter the volume, so DeleteVolume does not depart from the specification. [rule_csi_delete_volume_with_snapshots_answers_failed_precondition](#rule_csi_delete_volume_with_snapshots_answers_failed_precondition) reads it so.

**Original decision**
> 3 removal of intermediate snapshots does not affect volume, it does not contradicts spec

**Decided by**
the user, on point 3 of a review of this document. The author adds why it holds: an intermediate snapshot is the plugin's own, made for a clone, and no CSI object. Its removal changes neither the volume's data nor a snapshot that the CO knows.

**References**
[rule_csi_delete_volume_with_snapshots_answers_failed_precondition](#rule_csi_delete_volume_with_snapshots_answers_failed_precondition); [bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal); [impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition](#impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition)

#### 83 `td_plugin_ctrl_create_snapshot_locks_its_name`

**Question**
Should CreateSnapshot also lock the name of the snapshot? Two CreateSnapshot calls of one name on two volumes at the same moment can both pass the check of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), because each locks only its own volume. One snapshot ID then names two snapshots. The choices:

- take a lock on the snapshot's name as well, about one line;
- leave it, as [risk 12](#risks) had it: Kubernetes sends no such pair.

**Decision**
CreateSnapshot also takes the lock on the snapshot's name on JovianDSS, before the check of question 28, and answers Aborted while another call holds it. So a name is present once in the pool, as [question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check) has it, also for two creates at once.

**Original decision**
> 4 take the lock

**Decided by**
the user, on point 4 of a review of this document. The author adds that the one map of the controller's locks holds both keys: a snapshot's name, `s_`, `sh_` or `ss_`, never equals a volume's, `v_`, `vh_` or `vs_`.

**References**
[impl_plugin_ctrl_lock_per_volume_taken](#impl_plugin_ctrl_lock_per_volume_taken), for the lock on the name; [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool); [question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check); [Risks](#risks), risk 12; [Testing](#testing) step 22

#### 84 `td_plugin_publish_and_node_calls_check_the_access_mode`

**Question**
Should the plugin refuse to attach or mount a volume in an access mode it does not support? Under this document only CreateVolume and ValidateVolumeCapabilities look at the access mode. ControllerPublishVolume, NodeStageVolume and NodePublishVolume take any mode. A PersistentVolume made by hand with the access mode ReadWriteMany is then attached and mounted writable, on two nodes at once if Kubernetes asks. For both publish calls the specification says "SP MUST ensure the CO can use the published volume as described. Otherwise SP MUST return the appropriate gRPC error code" ([ControllerPublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume), `volume_capability`). The choices:

- check the mode in the three calls as well, with the build's list: ControllerPublishVolume answers InvalidArgument, and the node calls FailedPrecondition, about 30 lines;
- leave it: a volume described by hand with a mode the build does not support is attached and mounted as asked.

**Decision**
ControllerPublishVolume, NodeStageVolume and NodePublishVolume check the capability against the build's list, as CreateVolume does. ControllerPublishVolume answers InvalidArgument to a capability the build does not support. NodeStageVolume and NodePublishVolume answer FailedPrecondition, a block capability among them. The lists of the builds move to `pkg/common`, so that the controller and the node check one list.

**Original decision**
> 84 check the mode in this calls as well

**Decided by**
the user, twice in the same words. The author reads "this calls" as the three calls of the question, and takes the codes that the question named. InvalidArgument is the Error Scheme's code for a field the plugin does not support. FailedPrecondition is the code that the tables of the node calls give to "capabilities not supported by the volume". A block capability at NodeStageVolume therefore answers FailedPrecondition, where the draft answered InvalidArgument. The fault is the finding [bug_plugin_publish_and_stage_access_mode_not_checked](#bug_plugin_publish_and_stage_access_mode_not_checked). [Question 114](#114-td_plugin_node_capability_without_access_mode_answers_invalid_argument) later takes a capability without an access mode out of this answer: the field is missing, not unsupported, and the node calls answer InvalidArgument to it.

**References**
[bug_plugin_publish_and_stage_access_mode_not_checked](#bug_plugin_publish_and_stage_access_mode_not_checked); [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build); [impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action); [question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes); [question 114](#114-td_plugin_node_capability_without_access_mode_answers_invalid_argument); [Testing](#testing) steps 5 and 9; the specification's [NodeStageVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodestagevolume-errors) and [NodePublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodepublishvolume-errors)

#### 85 `td_plugin_node_single_node_volume_published_to_every_pod_of_its_node`

**Question**
Should a single-node volume be mounted into several pods on one node? A claim of ReadWriteOnce allows one node, not one pod. Two pods on that node can share it, and the kubelet then calls NodePublishVolume once for each pod, each with a target path of its own. For a volume of a single-node mode the specification suggests FailedPrecondition to a second publish at another target path, as a SHOULD ([NodePublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodepublishvolume)). Kubernetes relies on the second publish. The choices:

- allow it, as today, and record the departure from a SHOULD: two pods on one node share a ReadWriteOnce claim;
- refuse it, as the specification suggests: a second pod on the node waits until the first is gone.

**Decision**
The plugin allows it. NodePublishVolume binds a staged volume of a single-node mode into the target path of every pod on its node that shares the claim, as today. That departs from a SHOULD of the specification, and the opening of [What "compliant" means](#what-compliant-means) says so.

**Original decision**
> 85 yes

and, in the user's own words:

> 85 allow it, one node means that all pods on a node can have access to it

**Decided by**
the user. The two answers say the same, the first choice.

**References**
[impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up); [impl_plugin_node_lock_per_volume_taken](#impl_plugin_node_lock_per_volume_taken); [Testing](#testing) step 24

#### 86 `td_plugin_driver_sanitized_name_read_only_with_its_exact_base32`

**Question**
Should the plugin read a name in the form `vh_` or `sh_` whose last part decodes to a CSI name, but is not that name's base32? The base32 decoder ignores the unused bits at the end of its input, so `vh_a_b_MEXGF---` decodes to `a.b`, as the real name `vh_a_b_MEXGE---` does. It also takes `=` in place of the plugin's padding `-`, and skips line breaks (`pkg/common/common.go:202-206`). The character check of `checkApplianceName` (`pkg/driver/lunid.go:177-187`) refuses `=` and line breaks in a volume ID today, but the diff of [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order) takes that check out of the read of an ID. The segment "A name from a CSI name" did not check that the base32 encodes back, though the item and the diff of [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format) did. Such an ID reaches no other volume: the plugin sends the ID itself to JovianDSS, which finds nothing under it. But it would be answered as a missing object, after a request to JovianDSS, where [question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) asks for InvalidArgument and no request.

**Choices**

- refuse such a name as a bad form, by checking that the base32 of the name it decodes to is exactly its last part;
- keep the segment as it was, and rely on JovianDSS finding nothing.

**Decision**
The plugin reads a name in the form `vh_` or `sh_` only when the base32 of the name it decodes to is exactly its last part. Any other is a bad form: a call answers it InvalidArgument and sends JovianDSS no request ([question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument)). The segment "A name from a CSI name" holds the check, as the diff of [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format) does.

**Original decision**
> 1 the second case -- vh_a_b_MEXGE=== is not possible, because it will not pass regex check and will not be accepted for volume, because of symbol '='  
> but you can add additional check to make sure that collision will not happen

**Decided by**
the user, on 2026-11-30, after the review of 2026-11-29 (`review/2026-11-29-adr-0003-readiness-review.md`, finding 1). The user's first sentence holds for the current code, whose character check refuses `=`. The author added the check the user allowed. It also refuses `vh_a_b_MEXGF---`, which passes a character check.

**References**
[Code segments](#code-segments), "A name from a CSI name"; [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format); [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order); [question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument); [Testing](#testing) step 6

Code: `pkg/common/common.go:202-206` (`JBase32ToStr`); `pkg/driver/lunid.go:177-187` (`checkApplianceName`)

#### 87 `td_plugin_driver_repeated_publish_of_attached_volume_answers_ok`

**Question**
Should a ControllerPublishVolume sent again for a volume that is attached already answer OK, whatever JovianDSS says to the repeated attach? A retry sends the same attach again: the same volume, the same target, LUN 0 (`pkg/driver/iscsi_driver.go:636-643`). JovianDSS refuses it, but which refusal it gives is not recorded. "Volume … is already used" was recorded for the same volume under another LUN number (jdss-rest-api-spec, `empirical/hurl/v4/crude/iscsi-lun.hurl:80-86`). The REST module reads it as busy, and the draft went on. "LUN 0 is already used in …" was recorded for another volume on LUN 0. The module reads it as ResourceExists (`pkg/rest/error_catalogue.go:800`), and the draft answered AlreadyExists. CSI v1.9.0 makes ControllerPublishVolume idempotent: a volume "already published at the node" and "compatible with the specified `volume_capability` and `readonly` flag" gets OK. One published but incompatible gets ALREADY_EXISTS.

**Choices**

- read the target's volumes on either refusal, and answer OK when the volume is there;
- keep the draft, which reads them on busy alone.

**Decision**
A ControllerPublishVolume of a volume that is attached to its target already answers OK with the same publish context, whichever refusal JovianDSS gives the repeated attach. On busy and on ResourceExists alike, the driver reads the target's volumes. When the volume is there as LUN 0 with the mode of the request, the publish goes on. When it is there with the other mode, the call answers AlreadyExists. When it is not there, the error of the attach is answered as today.

**Original decision**
> 2 CSI spec says that ControllerPublishVolume should be idemponent, if volume published it should return Ok(success)  
> I will expand rest-api-spec with related tests for attaching same volume

**Decided by**
the user, on 2026-11-30, after the review of 2026-11-29 (finding 2). The author reads "published" as attached to its target as LUN 0, and takes the answer for the other `readonly` flag from the specification's "Volume published but is incompatible". The user records the repeated attach in jdss-rest-api-spec. Until then the plugin answers the same either way, and [Testing](#testing) step 16 records which refusal comes.

**References**
[impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach); [bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached); [question 72](#72-td_plugin_smaller_fixes_accepted_as_drafted); [Testing](#testing) step 16; jdss-rest-api-spec `e453e73`, run `manual/20261130-070923`, `empirical/hurl/v4/crude/iscsi-lun-combinations.hurl` case 01, recorded after the decision: the repeated attach is answered busy; the specification's [ControllerPublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume) and its errors

Code: `pkg/driver/iscsi_driver.go:636-656`; `pkg/rest/error_catalogue.go:799-801`; `pkg/controller/controllerplugin.go:927-938`

#### 88 `td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range`

**Question**
Should a read-only volume that is restored or cloned into a larger size show the larger size? CreateVolume grows a volume made from a source to the size asked for ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero)), and NodeStageVolume grows its file system ([question 81](#81-td_plugin_node_stage_grows_file_system_to_device)). A volume of SINGLE_NODE_READER_ONLY is staged read-only, and its file system is not grown. So its pod would see the size of the source, though CreateVolume answered the larger size. CSI v1.9.0 gives a plugin two ways with a volume asked to be larger than its source: "the Plugin can either refuse such a call with `OUT_OF_RANGE` error or MUST provide a volume that, when presented to a workload by `NodePublish` call, has both the requested (larger) size and contains data from the snapshot (or original volume)" ([CreateVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume)). Kubernetes never sends SINGLE_NODE_READER_ONLY: a claim's ReadOnlyMany is MULTI_NODE_READER_ONLY, which the iSCSI build does not support.

**Choices**

- answer OutOfRange at CreateVolume, and make nothing;
- grow the file system before the read-only mount, which writes to a volume the CO asked to be read-only;
- leave it, and list it as a departure from CSI v1.9.0.

**Decision**
In the iSCSI build, CreateVolume answers OutOfRange, and makes nothing, to a volume made from a source that the request requires to be larger than the source, when a capability of the request has the access mode SINGLE_NODE_READER_ONLY. A comment beside the check gives the reason in full.

**Original decision**
> 3 please reply out of range for this case and add detailed comments to the code itself regarding it

**Decided by**
the user, on 2026-11-30, after the review of 2026-11-29 (finding 3). The author reads three things into it. One capability of SINGLE_NODE_READER_ONLY is enough, because a later stage may use any capability of the request. The refusal is the iSCSI build's alone: the NFS build grows a NAS volume by its quota, which a read-only mount shows. "The code itself" is the code of the item: the item asks the implementer for the comment, and its diff under [Code segments](#code-segments) carries it.

**References**
[impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); questions [66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero) and [81](#81-td_plugin_node_stage_grows_file_system_to_device); [rule_csi_create_volume_capacity_range_honoured](#rule_csi_create_volume_capacity_range_honoured); [Testing](#testing) step 4

#### 89 `td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type`

**Question**
Should ValidateVolumeCapabilities confirm a block capability that has no access mode? [Question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) has the call use the default volume capability, a mount with SINGLE_NODE_WRITER, for a capability without an access mode. Read that way, a block capability without a mode is replaced by a mount and confirmed, though neither build supports block. [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build) fills in only the missing mode and keeps the access type, so the call refuses such a capability, as it refuses any block capability.

**Choices**

- fill in only the missing access mode, keep the access type, and refuse block;
- replace the whole capability with the default mount, and confirm it.

**Decision**
ValidateVolumeCapabilities checks a capability that has no access mode with the access mode SINGLE_NODE_WRITER and its own access type. A block capability is then not confirmed, and the message names block. A capability with neither an access mode nor an access type, and a request with no capabilities, are checked as the default volume capability, as question 31 has it. Support of block is later work (kub-testing T22).

**Original decision**
> 4 currently iscsi plugin goes as mount with single node swriter  
> add to issues that block capability have to be supported later, if it was not added already

and, on which of two readings the first line meant:

> A, block is not supported

**Decided by**
the user, on 2026-11-30, after the review of 2026-11-29 (finding 5). The first answer could be read as either choice. The author put both to the user, who chose the first. This changes the answer of question 31 for a capability without an access mode alone. Question 31 keeps its first answer, as [question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept) sets.

**References**
[question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default); [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build); [Testing](#testing) step 5; kub-testing `ISSUES.md` T22

#### 90 `td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long`

**Question**
Should the plugin refuse a clone whose name and its source's name are together too long? To clone a volume, the plugin first takes a snapshot of the source, named after the new volume: `<pool>/<source>@<new>` (`pkg/driver/iscsi_driver.go:160`). JovianDSS takes a snapshot only when that full name has at most 255 characters. A pool of 12 characters and two volume names of 128 make 270. The draft refused such a clone with InvalidArgument when the two names together had more than 241 characters. The user's answer to [question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form), "allow clone have up to 128 char names", read two ways, and the refusal stood only in its Decided by. The user's tests showed that only the intermediate snapshot stands in the way: a clone of up to 132 characters is made from a snapshot whose full name has exactly 255, and only `<pool>/<clone>` counts for the clone's own name (jdss-rest-api-spec, run `20261130-095011`).

**Choices**

- keep the refusal, as drafted: one check before the clone;
- name the intermediate snapshot after the new volume while the full name fits, and otherwise `vs_` with the SHA-256 of the new volume's CSI name, 67 characters, which always fits.

**Decision**
No clone is refused for the length of its names. The intermediate snapshot of a clone takes the new volume's name while `<pool>/<source>@<name>` has at most 255 characters, and otherwise `vs_` and the SHA-256 of the new volume's CSI name in upper-case hexadecimal, the name that volume would take in the hash form. ListVolumes takes either name as the mark of a clone.

**Original decision**
> 90 use vs_ short name for intermediate snapshot

**Decided by**
the user, on 2026-11-30, after the tests named above, which the user ran for the question. The author had explained the short name as `vs_` and the SHA-256 of the new volume's CSI name. The author reads two things into the answer. The rule is the iSCSI driver's: the NFS driver names its intermediate snapshot as today, as its own code ([question 13](#13-td_plugin_shared_code_changes_both_builds)), and a NAS clone of two long names is refused by JovianDSS and answered Internal, as today. This takes the place of the refusal of [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused) for a clone, and question 39 keeps its first answer, as [question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept) sets.

**References**
[impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long); [impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source); [impl_plugin_driver_clone_retry_makes_the_clone](#impl_plugin_driver_clone_retry_makes_the_clone); [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [Testing](#testing) step 20; jdss-rest-api-spec, run `20261130-095011`, `empirical/hurl/v4/name-length/volume-clone-name-length.hurl` and `volume-clone-chain-name-length.hurl`

Code: `pkg/driver/iscsi_driver.go:152-182` (`CreateVolumeFromVolume`); `pkg/driver/nfs_driver.go:226`

#### 91 `td_plugin_ctrl_intermediate_snapshot_without_clone_removed_no_alteration`

**Question**
Does removing a volume's intermediate snapshots count as altering the volume? DeleteVolume removes them, then answers FailedPrecondition when other snapshots remain ([question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first)). The specification says the volume "MUST NOT be altered in any way" in that case ([DeleteVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume)).

**Choices**

- keep question 82, and say why in What "compliant" means;
- count it as a departure from a MUST;
- remove nothing while other snapshots remain.

**Decision**
An intermediate snapshot that has no clone is removed, and that does not alter its volume. Such a snapshot serves only to make a volume from another volume, and once no clone uses it nothing needs it. Question 82 stands, and [What "compliant" means](#what-compliant-means) says why it is no departure.

**Original decision**
> 91 intermediate snapshots can be removed and should be removed if they have no clones  
>    they do not serve other purpouse but to support creation of volumes from other volumes  
>    if there is a 'single' 'hanging' intermediate snapshot --- it should be deleted

**Decided by**
the user, on 2026-11-30: the first choice. The author reads the last line as asking that a hanging intermediate snapshot be deleted wherever one is left. A deleted clone leaves one on its source, which no item removes until the source is deleted. Question 97 asks about it.

**References**
[question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first); [rule_csi_delete_volume_with_snapshots_answers_failed_precondition](#rule_csi_delete_volume_with_snapshots_answers_failed_precondition); [impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition](#impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition); [What "compliant" means](#what-compliant-means)

#### 92 `td_plugin_csi_snapshotter_timeout_left_to_later_record`

**Question**
Should the manifests give csi-snapshotter a timeout of its own? The manifests set `--timeout` for the attacher, 60 s, and for the provisioner, 150 s ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)), and none for csi-snapshotter v6.2.3, which then takes its default. CreateSnapshot and DeleteSnapshot now each search the pool first (questions [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)), and a delete can delete attach clones first ([question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails)).

**Choices**

- leave the default;
- set `--timeout`, for example 150 s as for the provisioner.

**Decision**
This document does not decide it. csi-snapshotter keeps its default timeout, and a later record sets one (kub-testing T23).

**Original decision**
> mark that 92 will not be decided here  
> add it to issues so it will be address in other adr

**Decided by**
the user, on 2026-11-30.

**References**
[impl_plugin_deploy_sidecar_timeouts_set](#impl_plugin_deploy_sidecar_timeouts_set); [question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags); kub-testing `ISSUES.md` T23

#### 93 `td_plugin_ctrl_volume_with_clone_or_snapshot_not_deleted`

**Question**
Should DeleteSnapshot answer an error when JovianDSS points it to the wrong volume? The plugin learns a snapshot's volume from the pool's snapshot list ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)). After a clone is promoted, the list names the old volume of a moved snapshot until that volume is deleted (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp:35-36`). The review of 2026-11-29 read the Proxmox plugin as promoting a clone when it deletes a volume that has clones, so that on a pool shared with it a DeleteSnapshot could answer OK and leave the snapshot.

**Choices**

- keep OK, and note the case under [risk 14](#risks);
- answer an error, such as Unavailable, when the snapshot is not under the volume the list names.

**Decision**
Neither plugin deletes a volume that has a clone, so no clone is promoted and the list never points a call to the wrong volume. DeleteSnapshot keeps its answers. DeleteVolume of a volume that has a clone, or a snapshot, answers FailedPrecondition, names what keeps it, and deletes neither.

**Original decision**
> 93 proxmox plugin does not remove volume that have clones  
>    same logic should aply csi plugin, if volume having a clone volume is requested to be deleted  
>    csi driver should reply with apropriate error  
>    if volume have snapshots it should not be deleted and reply failed_precondition

**Decided by**
the user, on 2026-11-30. The author checked JovianDSS-Proxmox at `29c3e9c`. `delete_volume` refuses a volume whose snapshots have clones, with an error that names them (`jdssc/jdssc/jovian_common/driver.py:471-483`). The code that promotes, `_promote_newest_delete` and `_promote_volume` (`:146-196`, `:2915-2949`), has no caller but itself and `_clean_garbage_resources`, which nothing calls. So the question rested on a wrong reading. This plugin already answers as the user asks. A clone keeps the intermediate snapshot it was made from, the cleanup of DeleteVolume leaves it, and the call answers FailedPrecondition with the names of the clones. The author takes FailedPrecondition as the "appropriate error" for a clone too: the specification gives it to a volume "in use by another resource" ([DeleteVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume-errors), "Volume in use").

**References**
[impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition](#impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition); [rule_csi_delete_volume_with_snapshots_answers_failed_precondition](#rule_csi_delete_volume_with_snapshots_answers_failed_precondition); [question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first); [Testing](#testing) step 12

Code: `pkg/driver/iscsi_driver.go:250-308` (`deleteLUN`); `pkg/driver/restwrappers.go:52-81` (`volumeHasSnapshots`)

#### 94 `td_plugin_ctrl_get_capacity_of_unsupported_capability_answers_zero`

**Question**
Should GetCapacity answer 0 when it is asked about a capability that the build does not support? Today GetCapacity ignores the capabilities of its request, and answers the pool's free space (`pkg/controller/controllerplugin.go:1073`). The draft answered 0 for such a capability ([impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build)), and no question had decided it. The specification's Error Scheme gives InvalidArgument to an unsupported field, which reads the other way. The shipped manifests do not turn on storage capacity tracking, so Kubernetes does not call GetCapacity.

**Choices**

- answer OK with 0, as drafted: a CO sees no room for such a volume;
- answer InvalidArgument: a CO sees a refused request;
- ignore the capability, as today: a CO sees room it cannot use.

**Decision**
GetCapacity answers OK with an available capacity of 0 for a capability that the build does not support. It answers the pool's free space for a supported one, as today.

**Original decision**
> 94  
> according to agent studying spec  
> ● It should answer 0 OK with available_capacity = 0. The spec doesn't say this word for word, but it follows from what the request fields mean.

and, after the review of 2026-11-30 found that the answer contradicts the rule that an unsupported field answers InvalidArgument:

> question 94 --- use Ok for this case with GetCapacity

**Decided by**
the user, on 2026-11-30, on the reading of another agent that studied the specification. The field that reading rests on is `volume_capabilities` of GetCapacityRequest: "If specified, the Plugin SHALL report the capacity of the storage that can be used to provision volumes that satisfy ALL of the specified `volume_capabilities`" ([GetCapacity](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#getcapacity)). No storage of the build provisions a volume with a capability it does not support. On the second answer, [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) counts GetCapacity among the calls that answer otherwise, as their own sections of the specification give, so the answer is no departure.

**References**
[impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build); [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument); [Testing](#testing) step 5

Code: `pkg/controller/controllerplugin.go:1073`

#### 95 `td_plugin_sidecar_timeouts_of_question_11_kept`

**Question**
Should the attacher and the provisioner get longer timeouts? [Question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags) gives the attacher 60 s and the provisioner 150 s. A REST request does not carry the call's deadline, and ends within `idletimeout`, 120 s. So a publish can outlast the attacher's 60 s by up to 120 s, with the volume's lock held, and the attacher's retries meanwhile answer Aborted. A DeleteVolume that is refused, removes the intermediate snapshots and deletes again sends two deletes, and the longest recorded delete took 111.9 s ([Measurements](#measurements)). A publish that does not hang takes about 25 s at the median times, and about 32 s at the longest.

**Choices**

- keep the timeouts of question 11, and state the limit in the items;
- raise them, for example the attacher to 180 s and the provisioner to 300 s.

**Decision**
The attacher keeps 60 s and the provisioner 150 s. The publish item and the timeouts item state that a call ends only when its slowest REST request ends. The deadline of a REST request stays with the later design of the REST client in [ADR 0002](0002-api-v4-compliance-jdss1.md#future-work-request-deadlines).

**Original decision**
> oh, yes, please keep timeouts of question 11...

**Decided by**
the user, on 2026-11-30: the first choice.

**References**
[ADR 0002](0002-api-v4-compliance-jdss1.md#future-work-request-deadlines), the later design of request deadlines; [question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags); [question 92](#92-td_plugin_csi_snapshotter_timeout_left_to_later_record); [impl_plugin_deploy_sidecar_timeouts_set](#impl_plugin_deploy_sidecar_timeouts_set); [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach)

#### 96 `td_docs_architecture_notes_committed_before_stage_7`

**Question**
Is `docs/architecture/` meant to be part of the repository? Stage 7 corrects one sentence in `docs/architecture/04-request-flows.md`, "`node_id` is ignored on both protocols" (`:161`), which [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) makes wrong. But git does not hold that folder: it is untracked: seven notes and a README, written on 2026-11-02 about `11ffbfd`, before ADR 0002. A commit of the series can change only a file that git holds.

**Choices**

- commit the folder before the series, and let stage 7 correct it;
- keep the folder out of git, and leave it out of stage 7.

**Decision**
The user commits the folder before stage 7. Stage 7 corrects the sentence of `04-request-flows.md`, and describes the new names and the snapshot ID in `03-naming-and-identifiers.md`. It adds a line to the folder's README that says which notes still describe `11ffbfd`.

**Original decision**
> on 96 I will commit folder

and, on the README, after the author found that the notes describe `11ffbfd`, before ADR 0002:

> yes, add that line to the README in stage 7

**Decided by**
the user, on 2026-11-30, who committed the folder the same day in `e8ca217`. The author adds `03-naming-and-identifiers.md` to stage 7: it describes today's forms `vp_` and `sp_`, which stage 3 replaces.

**References**
[impl_docs_guides_changelog_and_upgrade_notes](#impl_docs_guides_changelog_and_upgrade_notes); Table 8

#### 97 `td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone`

**Question**
Should DeleteVolume of a clone also delete the intermediate snapshot the clone was made from? Deleting a clone B leaves the snapshot `<A>@<B>` on its source A, with no clone (`pkg/driver/iscsi_driver.go:250-308`). It stays until DeleteVolume of A removes it ([question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first)), or until a clone of the same name is made again ([question 64](#64-td_plugin_driver_repeated_clone_replaces_leftover_snapshot)). The Proxmox plugin deletes that snapshot together with the clone (JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/driver.py:252-262`).

**Choices**

- delete it with the clone, when no other clone uses it: one read of the clone's origin and one more delete in each such call;
- leave it to DeleteVolume of the source, as today: the snapshot holds space on the source until then.

**Decision**
DeleteVolume of a clone deletes the intermediate snapshot that the clone was made from, as the Proxmox plugin does. The CSI snapshot that a volume was restored from stays.

**Original decision**
> 97 yes, intermediate snapshot that was used for clone creation should be removed with the clone, as proxmox does

**Decided by**
the user, on 2026-11-30: the first choice. The author reads three things into it. The snapshot goes only when its name marks it as the clone's own, so a CSI snapshot never goes with a restored volume. A failed delete of the snapshot does not fail the call, since the clone is gone and the source's DeleteVolume removes the snapshot later. The rule is the iSCSI driver's, and the NFS driver keeps its own code ([question 13](#13-td_plugin_shared_code_changes_both_builds)).

**References**
[impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot](#impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot); [impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long); [question 91](#91-td_plugin_ctrl_intermediate_snapshot_without_clone_removed_no_alteration); [Testing](#testing) step 12

Code: `pkg/driver/iscsi_driver.go:250-308` (`deleteLUN`); JovianDSS-Proxmox, `jdssc/jdssc/jovian_common/driver.py:198-262` (`_delete_vol_with_source_snap`)

#### 98 `td_plugin_ctrl_volume_size_rounded_up_to_whole_mib`

**Question**
Should CreateVolume round a size up to whole megabytes? JovianDSS gives a zvol the size it is asked for rounded down to whole blocks, 64 KiB as the plugin makes them (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST.tsp:131`). A claim of `1G` asks for 1,000,000,000 bytes, and the volume gets 999,948,288. The plan answers the size read back, and the provisioner takes a smaller volume as a failure, deletes it and tries again (external-provisioner v2.1.2, `pkg/controller/controller.go:767-783`), so such a claim is never provisioned. Every size in `Gi` or `Mi` is a multiple of the block, so neither csi-sanity nor the lab shows it.

**Choices**

- round the size up to a multiple of 1 MiB before the create and before the grow, and answer OutOfRange when no whole MiB fits the request;
- round it up to a multiple of 1 GiB: every volume at least 1 GiB, up to almost 1 GiB reserved more than asked, and more requests refused for their limit;
- answer the size asked for, as today: the volume is up to one block smaller than its claim says.

**Decision**
CreateVolume rounds a volume's size up to whole MiB, before the create and before the grow of a volume made from a source. When the rounded size passes the limit of the request, it takes the largest whole MiB within the limit, and answers OutOfRange when that is below the required size. Question 105 later rounds to the configured block size.

**Original decision**
> 98 use 1 MiB rounding, I thought we discussing issue with no size provided where 1G was decided to being allocated

**Decided by**
the user, on 2026-11-30: the first choice, after the author compared it with a rounding to 1 GiB. The 1 GiB of a request without a size ([question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib)) is 1,073,741,824 bytes, a whole number of blocks, and the rounding leaves it as it is. The review that found the fault is `review/2026-11-29-adr-0003-readiness-review-2.md`, finding 1.

**References**
[Testing](#testing) step 29; [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size); [question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib); [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero); [question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size); [rule_csi_create_volume_capacity_range_honoured](#rule_csi_create_volume_capacity_range_honoured)

#### 99 `td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size`

**Question**
Should a repeated CreateVolume grow a volume made from a source that is still too small? A volume made from a source is cloned at the source's size, then grown by a second request ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero)). Only a failed grow deletes it ([question 74](#74-td_plugin_ctrl_volume_that_fails_to_grow_deleted_and_error_answered)). It stays at the source's size when the controller stops between the two requests, when the clone request fails in the plugin after JovianDSS made the clone, or when the delete after a failed grow fails too. Every retry then finds the volume, and VolumeComply answers AlreadyExists because it is smaller than required (`pkg/controller/controllerplugin.go:453`). The claim is never provisioned.

**Choices**

- grow it: when the volume was made from the source the request names and is smaller than required, grow it and answer OK;
- make it again: delete such a volume and clone it once more;
- leave it: such a claim needs an operator, who deletes the volume by hand.

**Decision**
A repeated CreateVolume that finds a volume made from the source it names, and smaller than the required size, grows it to the required size and answers OK. VolumeComply compares the source before the size, and keeps AlreadyExists for a volume of another source or of none. The grow rounds as a first call's does, to whole blocks of the volume's own block size ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)).

**Original decision**
> 99 grow it

**Decided by**
the user, on 2026-11-30: the first choice, whose words are "smaller than required". The Decision first said "smaller than the size chosen for the request", which the review of 2026-11-30 found to grow a volume that the first call left as it should be (`review/2026-11-30-adr-0003-readiness-review-3.md`, finding 1). It now follows the choice. The author reads three things into it. Question 88's refusal applies on this path as well. A volume source matches only through the volume's own intermediate snapshot, and a snapshot source only through the requested snapshot. The grow departs from a MUST of CSI v1.9.0, which [What "compliant" means](#what-compliant-means) lists: a later request for a larger size from the same source is grown too, and the plugin cannot tell it from an interrupted call. The review that found the fault is `review/2026-11-29-adr-0003-readiness-review-2.md`, finding 2.

**References**
[question 74](#74-td_plugin_ctrl_volume_that_fails_to_grow_deleted_and_error_answered); [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size); [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero); [question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib); [Testing](#testing) step 4

Code: `pkg/controller/controllerplugin.go:424-486` (`VolumeComply`)

#### 100 `td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage`

**Question**
Should stage 1 already answer OK when a volume is staged a second time? Today a stage answers OK even when no login succeeds. By accident, that makes a repeated stage work: its login is refused because a session exists (`iscsiadm` exit status 15), it answers OK, and the mount of the first stage is in place. Stage 1 makes "no login succeeded" answer Internal, but does not yet know exit status 15, so a repeated stage answers Internal until stage 5. The kubelet repeats a stage after a timeout, and csi-sanity's node test "should be idempotent" stages a volume ten times (csi-test v5.6.0, `pkg/sanity/node.go:892-901`).

**Choices**

- move into stage 1 the check that the staging path is a mount already, answered OK with no command run;
- leave it: a repeated stage fails from stage 1 until stage 5.

**Decision**
From stage 1 on, NodeStageVolume starts by checking whether its staging path holds its volume mounted already. When it does, the call answers OK and runs no command. When the staging path holds another device, it answers AlreadyExists. Stage 5 adds the comparison of the file system type and of read-only, and the grow. Question 103 later unmounts a stale mount.

**Original decision**
> 100 start stage 1 by checking if proper volume was mounted/attached already

**Decided by**
the user, on 2026-11-30: the first choice, with the check made for the proper volume. The author reads "proper volume" as the device of the volume's target: the device number of the mount at the staging path, from `/proc/self/mountinfo`, against that of `/host/dev/disk/by-path/ip-<portal>-iscsi-<iqn>-lun-<lun>` for an address of the publish context. That link exists only while the volume is attached, which the author reads as "attached". A mount of another device answers AlreadyExists, the code that stage 5 gives a mount that differs. The review that found the fault is `review/2026-11-29-adr-0003-readiness-review-2.md`, finding 4.

**References**
[impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); questions [16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage) and [36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage); [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device); [Testing](#testing) step 15

Code: `pkg/node/iscsi_stage.go:81-122`; k8s.io/mount-utils v0.30.0, `mount_helper_unix.go:96` (`ParseMountInfo`)

#### 101 `td_lab_plugin_works_on_pool_of_its_own`

**Question**
What should the lab do with the Proxmox volumes on its pool? The plugin's pool on the lab, `Pool-2`, holds about 74 volumes of other users (kub-testing `.claude/CLAUDE.md`). In cycle `20261123-231354` the plugin logged 9 of them under names in the Proxmox plugin's format, such as `vh_vm-109-state-snap1_raw_OZWS2MJQHEWXG5DBORSS`. From stage 3 the plugin takes such names as its own ([question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose)): ListVolumes lists them, and a call with such an ID acts on them, DeleteVolume included. csi-sanity's paging test of ListVolumes deletes every volume of the first page it lists (csi-test v5.6.0, `pkg/sanity/controller.go:310-321`), though that test is pending in csi-test itself.

**Choices**

- give the lab a pool of its own, or move the Proxmox volumes off `Pool-2`;
- keep the pool as it is, and say in Testing that the lab's pool is one a Proxmox cluster also uses.

**Decision**
The lab works on `Pool-3`, a pool of its own. The run before any change and the cycles of this document's work run there, so that no volume of a Proxmox cluster is listed or deleted by them.

**Original decision**
> 101 lab will work with pool-3

and, on the name:

> Pool-3 is correct name, I've made a mistake

**Decided by**
the user, on 2026-11-30: the first choice. The pool's name is `Pool-3`, as the user confirmed. The author reads the answer as holding from the run of [Testing](#testing) step 14, before any change: the current code already reads `v_`, the Proxmox plugin's plain form of a volume, as a legacy form (`pkg/driver/lunid.go:138-140`), and stage 3 adds `vh_`. Steps 19 and 22 want pools of several hundred volumes or snapshots; on a new pool their result is the time in the largest pool the lab holds, as they allow, unless the pool is filled for them. Its name has 6 characters, within the limit of [question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start). The review that found the case is `review/2026-11-29-adr-0003-readiness-review-2.md`, finding 7. kub-testing T7 waited for such a pool.

**References**
[risk 14](#risks); [Testing](#testing), what the steps cannot reach; [question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose); kub-testing `ISSUES.md` T7

#### 102 `td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented`

**Question**
Should a snapshot report its size as 0? A claim of `1G` gets a volume rounded up, larger than 1,000,000,000 bytes ([question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib)). CreateSnapshot answers a snapshot's size as its volume's size (`pkg/controller/controllerplugin.go:723`), and Kubernetes takes it as the snapshot's restore size. external-provisioner v2.1.2 then refuses a restore claim of `1G` before it calls the plugin (`pkg/controller/controller.go:1078-1079`). Today the volume is smaller than 1,000,000,000 bytes, and that restore works. A clone is not affected.

**Choices**

- answer a snapshot's size as 0, which the specification reads as unspecified: a restore claim of any size reaches the plugin;
- keep the size, and say in the guides that a volume is to be asked for in a size the block size divides.

**Decision**
A snapshot reports its volume's size, as today. The configuration guide and the install guides say that a claim is to ask for a size that the volume block size divides, such as a size in `Mi` or `Gi`. A claim in decimal units gets a larger volume, and a restore of its snapshot needs a claim at least as large as the snapshot's restore size. The changelog names it.

**Original decision**
> please report snapshot size as is, document it that volumes have to be created of a size that is divisible by block size

**Decided by**
the user, on 2026-11-30: the second choice. The same message also asks to round a size to the configured block size, in place of whole MiB, which [question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size) records. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-3.md`, finding 3.

**References**
[risk 21](#risks); [impl_docs_guides_changelog_and_upgrade_notes](#impl_docs_guides_changelog_and_upgrade_notes); [Testing](#testing) step 29; [question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib)

Code: `pkg/controller/controllerplugin.go:723`

#### 103 `td_plugin_node_stage_unmounts_stale_mount_without_device`

**Question**
What should NodeStageVolume do when its staging path holds a mount that the volume's session no longer serves? From stage 1, a stage answers OK when the staging path's mount is the volume's device, and AlreadyExists otherwise ([question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage)). The staging path belongs to one volume, so a mount of another device there is that volume's own stale mount: its session was logged out while it was mounted and its device removed, or the session came back under a new device. Linux does not unmount a file system whose device goes away. AlreadyExists is final to the kubelet, which sends the stage again and again, and no NodeUnstageVolume comes while a pod wants the volume.

**Choices**

- unmount the stale mount and stage again;
- answer a retryable error that names the stale mount, for an operator to unmount it;
- keep AlreadyExists.

**Decision**
NodeStageVolume unmounts a mount at its staging path that is not the volume's device and has no block device behind it any more, and stages the volume again. A mount whose device still exists answers AlreadyExists, and names it. A mount of major 0, which shows no block device to check, is never taken as stale: it answers AlreadyExists when it is not the volume's, and a stale one needs an operator. A stale mount of `xfs`, and one whose session came back under another device, stage again from stage 5 on; until then the stage answers Internal ([question 106](#106-td_plugin_node_xfs_mounted_with_nouuid), [question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)).

**Original decision**
> 103 unmount stale mount and stage again, but check have to be made that ensures that there is no block device behind this mount

**Decided by**
the user, on 2026-11-30: the first choice, with the check. The author reads the check as the mount's major and minor numbers having no entry in the host's sysfs, `/host/sys/dev/block/<major>:<minor>`, which the node container sees through its mount of the host's root (`deploy/joviandss/iscsi/joviandss-csi-node.yaml:111-112`, `:136-139`). The unmount is the mounter's own, without the check of `IsMountPoint` that NodeUnstageVolume's makes today, which a stale mount fails. The first draft took NodeUnstageVolume's, which leaves the stale mount; the rule on major 0 came with that correction (`review/2026-11-30-adr-0003-readiness-review-4.md`, findings 4 and 5). It is stage 1's, with the check of question 100. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-3.md`, finding 4.

**References**
[Testing](#testing) step 30; [impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage); [question 106](#106-td_plugin_node_xfs_mounted_with_nouuid); [question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)

#### 104 `td_plugin_node_read_only_mount_not_grown`

**Question**
Should CreateVolume refuse a volume larger than its source when its mount flags hold `ro`? A StorageClass with `mountOptions: [ro]` puts `ro` among the mount flags of CreateVolume's capability and of the stage, and the stage mounts such a volume read-only. CreateVolume refuses a reader-only volume larger than its source ([question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range)), but looks at the access mode alone, so it makes and grows such a volume. The stage then runs `resize2fs` or `xfs_growfs` on the read-only mount, which fails, because `NeedResize` looks only at whether the device is read-only (k8s.io/mount-utils v0.30.0, `resizefs_linux.go:108-116`). Every retry fails the same way, and the pod never starts.

**Choices**

- refuse it, as question 88 does: count `ro` among the mount flags at CreateVolume, and skip the grow for any read-only mount;
- skip the grow for a read-only mount and make the volume: the pod sees the size of its source, which departs from a MUST of CSI v1.9.0.

**Decision**
The stage grows no read-only mount, whether the access mode SINGLE_NODE_READER_ONLY or the mount flag `ro` makes it read-only. CreateVolume makes a volume larger than its source whose mount flags hold `ro`, and its pod sees the size of its source. [What "compliant" means](#what-compliant-means) lists that as a departure from a MUST. The refusal of question 88 stands for the access mode.

**Original decision**
> 104 skip grow for ro volumes

**Decided by**
the user, on 2026-11-30: the second choice. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-3.md`, finding 5.

**References**
[impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range); [Testing](#testing) step 4

#### 105 `td_plugin_volume_size_rounded_to_configured_block_size`

**Question**
Where should the block size that a volume's size is rounded to come from? [Question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib) rounds to whole MiB, and the user asked to round to the configured block size instead. The plugin configures no block size: it sends no `blocksize` when it creates a volume, and JovianDSS takes its own default, 64 KiB on JovianDSS 1 and 16 KiB on JovianDSS 2 (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST.tsp:40-45`). JovianDSS takes 4 KiB to 1 MiB.

**Choices**

- a new setting of the plugin, `blocksize`, sent with every volume create and used for the rounding;
- a fixed 64 KiB, JovianDSS 1's default, with nothing sent;
- the volume's own block size, read back after the create, and a grow to the next whole block when the volume came out smaller.

**Decision**
The iSCSI build gains the setting `blocksize`, 64 KiB when it is not set. The plugin sends it with every volume create, and rounds a volume's size up to whole blocks of it, in place of the whole MiB of question 98. A volume made from a source rounds, when it grows, to whole blocks of its source's own block size, which a clone keeps.

**Original decision**
> instead of rounding down to 1MiB, round to block size that is configured

and, after the author asked where the block size comes from:

> add blocksize setting with 64 KiB default

**Decided by**
the user, on 2026-11-30: the first choice. Question 98 keeps its first answer, as [question 37](#37-td_docs_changed_decision_gets_new_name_old_name_kept) sets. The author reads five things into it. The key goes into the `iscsi` section, since only a zvol has a block size. The setup refuses a value JovianDSS does not take, as it refuses a long pool name ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)). The NFS build has no block size, and rounds to 64 KiB. A clone keeps its source's block size, so a volume made from a source rounds to its source's own block when it grows; the fourth review first took the larger of the two, which the seventh review found to refuse clones that need no grow (`review/2026-11-30-adr-0003-readiness-review-7.md`, finding 3). The first draft had the guides say to set the block size before the first volume, which an install with volumes cannot follow (`review/2026-11-30-adr-0003-readiness-review-4.md`, finding 2). A size in decimal units still makes a larger volume, which [question 102](#102-td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented) documents.

**References**
`pkg/rest/reqtypes.go:113`; [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size); [question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib); [Testing](#testing) steps 26 and 29

#### 106 `td_plugin_node_xfs_mounted_with_nouuid`

**Question**
Should the node mount XFS file systems with `nouuid`? XFS refuses to mount a file system whose UUID a mounted one already holds ("Filesystem has duplicate UUID"). A clone or a restore is a copy of its source, its UUID included, so it cannot be staged on a node where its source is staged ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero), [question 81](#81-td_plugin_node_stage_grows_file_system_to_device)). After [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device) unmounts a stale XFS mount, a pod that still holds the old mount keeps the old file system alive, so the fresh mount of the same volume fails until that pod is gone. Other CSI drivers mount XFS with `nouuid`. ext4 does not check the UUID.

**Choices**

- mount XFS with `nouuid`: one option in the stage's mount, for xfs alone;
- leave it, and say in the guides that an XFS clone and its source cannot be staged on one node, and that question 103 covers ext4 alone.

**Decision**
The node mounts an XFS file system with the option `nouuid`, at NodeStageVolume. A clone or a restore then stages on the node of its source, and a volume whose stale XFS mount question 103 unmounted stages again while a pod still holds the old mount.

**Original decision**
> 106 mount XFS with nouuid

**Decided by**
the user, on 2026-11-30: the first choice. The author puts the option in stage 5's mount, so it holds from stage 5 on. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-4.md`, finding 3b.

**References**
[Testing](#testing) steps 4 and 30; [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)

Code: `pkg/node/host.go:90-125` (`FormatMountVolume`)

#### 107 `td_plugin_node_stage_with_session_left_fails_until_stage_5`

**Question**
Should stage 1 already take a login refused because the session exists, so that a pod can start again on the node it ran on? Until stage 5, the unstage only unmounts, and leaves the volume's session logged in ([bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout)). When a pod of that volume starts again on the same node, the next NodeStageVolume finds no mount and logs in. open-iscsi refuses the login of a session that exists, with exit status 15, and refuses to delete its node record. Stage 1 counts that refusal as a failed address, so with one portal the stage answers Internal, and every retry does the same. Only stage 5 takes exit status 15 as success, and only stage 5 logs out at unstage. Today the same stage answers OK with nothing mounted (`pkg/node/iscsi_stage.go:101-122`), and the pod writes to the node's own disk. No data is at risk, but a pod that starts again on its node is common.

**Choices**

- move into stage 1 what stage 5 adds to the login: a login or a node record refused because the session exists counts as success, and the stage waits for the device before it mounts;
- leave stage 1 as it is, and ship stages 1 to 5 in one release.

**Decision**
Stage 1 stays as it is. From stage 1 to stage 4, a volume whose session is left logged in on a node is not staged there again, and its pod does not start until the session is logged out. That gap is accepted: every stage is tested on the lab once it is applied, and stage 5 closes it. [Testing](#testing) step 31 shows the case at each stage.

**Original decision**
> 107 testing will be done after each stage being applied, so leaving stage 1 as is --- acceptable

**Decided by**
the user, on 2026-11-30: stage 1 as it is, the first half of the second choice. The answer names no single release, and the author reads none into it: the stages stay as they are planned. [Question 109](#109-td_plugin_no_release_during_or_right_after_implementation) later decides that no release goes to users during the implementation or right after it. The author adds step 31 and a line in Consequences. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-6.md`, finding 1.

**References**
[Testing](#testing) step 31; [impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out); [question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage)

Code: `pkg/node/iscsi_stage.go:101-122` (the login of today's stage)

#### 108 `td_plugin_node_device_checked_before_format_from_stage_5`

**Question**
Should the node wait for the disk to appear before it formats and mounts it, already in the first fixes? After the node logs in to the target, the disk shows up a moment later. The node does not wait for it today. It checks at once whether the disk holds a file system. When the disk is not there yet, the check finds nothing, and the mount library takes the disk for an empty one and formats it ([bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login)). Mostly the disk is still missing when the format starts: the format fails, and the stage reports an error. But when the disk appears just between the check and the format, a disk that holds data is formatted, and its data is lost. Stage 5 fixes it: the node waits for the disk. Stage 1 adds one more way to get there, since its repair of a stale mount logs in again to a volume that a pod is still using ([question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)). Nothing is released before the work is done ([question 109](#109-td_plugin_no_release_during_or_right_after_implementation)), so until stage 5 this can only hit the lab's test volumes.

**Choices**

- wait for the disk from stage 1 on;
- wait only from stage 5 on, as planned. Until then, a lab volume can lose its data in this case.

**Decision**
The node waits for the disk from stage 5 on, as planned, and checks there that the disk is ready before the library decides whether it holds a file system. A disk that does not read answers Internal, and nothing is formatted. Until stage 5, the window stays, on the lab alone.

**Original decision**
> 108 implement proper check for volume incialization during stage 5 of implementation

**Decided by**
the user, on 2026-11-30: the second choice, with a proper check. The author reads "volume initialization" as the disk being there and readable: the wait of stage 5, then a read of its first 4 KiB. The eighth review found that this read is not enough: after it, the library's own `blkid` reads near the end of the disk, and a read error there makes it report no file system, so the library still formats a disk that holds data (`review/2026-11-30-adr-0003-readiness-review-8.md`, finding 1). [question 110](#110-td_plugin_node_format_left_to_mount_library_for_now) keeps the library's decision for now, with [risk 23](#risks); [question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later) leaves the disk's SCSI ID and size for later. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-7.md`, finding 1.

**References**
[bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device); [question 109](#109-td_plugin_no_release_during_or_right_after_implementation)

Code: `pkg/node/iscsi_stage.go:111-112` (the format right after the login); `pkg/node/host.go:54` (`waitForPathToExist`)

#### 109 `td_plugin_no_release_during_or_right_after_implementation`

**Question**
Can a release go to users between stage 1 and stage 5? This document lets each fix reach the plugin on its own, and asks for one release only for stage 3. From stage 1 to stage 4, a pod cannot start again on its node ([question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5)), and a stage can format a volume while the node does not wait for its disk ([question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5)). The changelog and the upgrade notes are written in stage 7, after stage 5. A release between the two would carry the gap with no note.

**Choices**

- no release goes to users between stage 1 and stage 5; the stages are still applied and tested one by one;
- a release between them names the gap, and the logout by hand that ends it, in its changelog.

**Decision**
No release goes to users while the stages are implemented, nor right after them. The stages are applied and tested on the lab one by one, so the gaps between them stay on the lab.

**Original decision**
> 109 no, it will not be released during implementation or right after

**Decided by**
the user, on 2026-11-30: the first choice, and no release right after the implementation either. The answer names no date for the release, and the author reads none into it. The rule of stage 3, to ship its commits in one release, stays for a release that a later decision may cut. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-7.md`, finding 2.

**References**
[question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5); [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5); [Testing](#testing) step 31; [Stage 7: documents](#stage-7-documents)

#### 110 `td_plugin_node_format_left_to_mount_library_for_now`

**Question**
Who decides whether a disk is formatted: the node's own code, or the mount library? Today the node hands a disk to the mount library's `FormatAndMount`. The library runs `blkid` on the disk, and formats it when `blkid` finds no file system, all in one call. The node's code cannot step in between. [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5) has the node read the disk's first 4 KiB before that call. That is not enough. `blkid` also reads near the end of the disk. When that read fails, for one bad block there or a session that stays down past open-iscsi's `replacement_timeout`, `blkid` reports no file system. The library then formats a disk that holds data.

**Choices**

- the node decides. It runs `blkid` once. A disk with a file system is mounted, and never formatted. A disk with none is formatted only when its first 1 MiB reads as zeros, as every new volume does; otherwise the stage answers Internal and formats nothing. The library then only mounts, or formats a disk the node found empty;
- the library keeps deciding, after the node's checks, and the rest is recorded as a risk: a disk with a bad block near its end, or one whose session drops at that moment, can be formatted.

**Decision**
The mount library keeps deciding whether a disk is formatted, after the node's checks of stage 5. A format after a read error is [risk 23](#risks). The node's own decision is left for later ([Future work: the decision to format a disk](#future-work-the-decision-to-format-a-disk)), which kub-testing T25 holds.

**Original decision**
> 110 format and mount library is fine for today
> please make an issues to concider it later

**Decided by**
the user, on 2026-12-01: the second choice, for today. The review that found the case is `review/2026-11-30-adr-0003-readiness-review-8.md`, finding 1.

**References**
[dataloss_plugin_node_stage_formats_disk_after_read_error](#dataloss_plugin_node_stage_formats_disk_after_read_error); [risk 23](#risks); [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5); [question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later); [Future work: the decision to format a disk](#future-work-the-decision-to-format-a-disk); kub-testing T25

Code: `pkg/node/host.go:90-125` (`FormatMountVolume`); k8s.io/mount-utils v0.30.0, `mount_linux.go:540-575`, `:636-646`; util-linux `misc-utils/blkid.c:533-578`

#### 111 `td_plugin_node_disk_scsi_id_and_size_checked_later`

**Question**
Should the node check the disk's size before it uses it? The node checks that the disk belongs to the volume's session and LUN. It does not check its size. A disk that is not ready yet reports a size of 0. The node does not know the volume's size today: the request of a stage carries none. The controller can add it to the publish context, which ControllerPublishVolume fills (`pkg/controller/controllerplugin.go:913-917`). The size does not change after the volume is made, since the plugin does not expand volumes.

**Choices**

- check it: the controller adds the volume's size to the publish context. The node reads the disk's size from sysfs, which does not touch the disk, and compares the two. On a mismatch it rescans the session once, and compares again. When they still differ, the stage answers Internal;
- do not check it: the owner check and the read of the disk stay alone.

**Decision**
This document does not check the disk's size. The check is important, and is left for later work, which kub-testing T24 holds. That work also checks the disk's SCSI ID, in the same way as the JovianDSS plugin for Proxmox does: it finds the disk by its SCSI ID, makes the kernel read its capacity again, and takes it only when its size is not 0; whether the size must equal the volume's is for that work ([Future work: the identity and the size of a disk](#future-work-the-identity-and-the-size-of-a-disk)).

**Original decision**
> regardign question 111, that is important
> it will not be addressed now
> please mark for the future implementation and create apropriate issue, it in and adr please mark that scsi id have to be checked in the same way as proxmox plugin does

**Decided by**
the user, on 2026-12-01: the second choice for now, with the check left for later. The author reads the method of the Proxmox plugin from its code, JovianDSS-Proxmox at `29c3e9c`; the Future work section gives it. The check of the disk's session and LUN, which stage 5 makes, stays in this document. The first reading said that the Proxmox plugin takes only a disk of the volume's exact size; the ninth review found that it takes any size that is not 0 (`review/2026-12-01-adr-0003-readiness-review-9.md`, finding 1). The review that led to the question is `review/2026-11-30-adr-0003-readiness-review-8.md`, after finding 1. The question first named a disk left from a session made before its volume grew, after questions [81](#81-td_plugin_node_stage_grows_file_system_to_device) and [107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5). The tenth review found that no such disk can be: a volume grows only inside CreateVolume, before its first publish ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero)), and the case is dropped (`review/2026-12-09-adr-0003-readiness-review-10.md`, finding 11).

**References**
[Future work: the identity and the size of a disk](#future-work-the-identity-and-the-size-of-a-disk); [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5); [question 110](#110-td_plugin_node_format_left_to_mount_library_for_now); kub-testing T24

Code: `pkg/controller/controllerplugin.go:913-917` (the publish context); `pkg/rest/types.go:47` (`default_scsi_id` of a volume)

#### 112 `td_plugin_node_publish_damaged_staging_mount_check_later`

**Question**
Should NodePublishVolume look at the state of the staging mount, as the stage does? Stage 1 and stage 5 answer Internal to a stage whose staging path holds a corrupted mount of the volume's device, or one whose file system turned read-only by itself ([question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)). The publish item answers FailedPrecondition only to a staging path that is not a mount. A first writable publish then binds a staging file system that turned read-only, and answers OK, where CSI asks that the CO "can use the published volume". From stage 5 on, a repeat of that publish reads `ro` on the bind in `/proc/mounts`, and answers AlreadyExists, the code of a capability that does not fit ([bug_plugin_node_publish_binds_damaged_staging_mount](#bug_plugin_node_publish_binds_damaged_staging_mount); `review/2026-12-09-adr-0003-readiness-review-10.md`, finding 2).

**Choices**

- look at the staging mount in the publish now, before the bind and before the comparison: Internal to a corrupted mount, or to one whose super options read `ro` under a writable request;
- leave the check for later, with a record of it in kub-testing.

**Decision**
Left for later. The publish keeps the checks of [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up), and kub-testing T26 holds the work. Its fix looks at the staging mount before the bind and before the comparison, and answers Internal to a corrupted mount, or to one whose super options read `ro` under a writable request.

**Original decision**
> 2 please create record in issues, so it can be addressed later

**Decided by**
the user, on 2026-12-09, on the second choice. The author reads "record in issues" as a row of kub-testing's `ISSUES.md`, T26, with the finding in the Appendix and its name in kub-testing's register. The author counts the finding among those left for later, and adds [risk 25](#risks) for the repeat that answers AlreadyExists from stage 5 on.

**References**
[bug_plugin_node_publish_binds_damaged_staging_mount](#bug_plugin_node_publish_binds_damaged_staging_mount); [question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists); [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device); [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up); [rule_csi_repeated_call_answers_as_the_first](#rule_csi_repeated_call_answers_as_the_first); [Risks](#risks), risk 25; kub-testing T26

Code: `pkg/node/publish.go:52-57` (`PublishVolume`)

#### 113 `td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag`

**Question**
Which context bounds the read of a disk's first 4 KiB, and how long may it take? Stage 5 reads the first 4 KiB of the device before the format, in a goroutine of its own, because Go gives a read of a block device no deadline ([question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5)). The stage item had the stage wait for the read "until the call's deadline, or 60 seconds for a call that carries none", and then answer the context's error. A call without a deadline has no context error after 60 seconds. An implementation that keeps the call's context beside a timer gets a nil error, and `status.FromContextError(nil)` answers OK. csi-sanity's node tests send such calls (`review/2026-12-09-adr-0003-readiness-review-10.md`, finding 3).

**Choices**

- derive one wait context at the start of the stage, the call's own or one of 60 seconds for a call without a deadline, for the wait for the device and the read;
- the same, and a setting of the node's own for the time of the read;
- a timer of 60 seconds beside the call's context.

**Decision**
At the start of NodeStageVolume the node derives one wait context: the call's own, or one of 60 seconds for a call that carries no deadline ([question 73](#73-td_plugin_waits_without_call_deadline_last_60_seconds)). It bounds the wait for the device and the read of its first 4 KiB. The read has a limit of its own too: the node's flag `--diskreadtimeout`, 60 seconds when it is not set or is not above 0. The stage waits for the read until the first of the two ends, then answers DeadlineExceeded, or Canceled when the CO canceled the call. It runs no logout and leaves the read behind. The goroutine closes the device when its read returns. That read is the one thing of a call that outlives it, and the retry does not wait for it ([question 60](#60-td_plugin_node_every_command_stops_with_its_call)).

**Original decision**
> 3 please add 60 second context, also create dedicated property for waiting for read

**Decided by**
the user, on 2026-12-09, on the second choice. The author reads two things into the answer:

- "Property" is read as a setting of the node. The node plugin reads no configuration file: its settings are the flags of its binary, as `--nodeid` is (`app/joviandssplugin/main.go:97-109`, `pkg/common/vars.go:43`). So the setting is the flag `--diskreadtimeout`, a Go duration, held in `jcom.DiskReadTimeout`. The manifests do not set it, and the install guides of the iSCSI build name it.
- The flag can make the read's wait shorter within a call's deadline, or keep it at 60 seconds within a longer one. It does not make a wait outlast the call's deadline, which the CO sets ([question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call)).

**References**
[question 60](#60-td_plugin_node_every_command_stops_with_its_call); [question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call); [question 73](#73-td_plugin_waits_without_call_deadline_last_60_seconds); [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5); [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts); [impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call); [Testing](#testing) step 27

Code: `pkg/node/host.go:54` (`waitForPathToExist`); `app/joviandssplugin/main.go:97-109` (the flags); `pkg/common/vars.go:43` (`NodeID`)

#### 114 `td_plugin_node_capability_without_access_mode_answers_invalid_argument`

**Question**
What should NodeStageVolume and NodePublishVolume answer to a capability without an access mode? Under [question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode) the node calls answer FailedPrecondition to a capability the build does not support, and the check of the capabilities diff takes the mode UNKNOWN, the empty value of the field, as one that no build supports. The field `access_mode` is REQUIRED, and the Error Scheme answers a missing required field with InvalidArgument. The tenth review counted the answer as a departure from a MUST that the record did not declare (`review/2026-12-09-adr-0003-readiness-review-10.md`, finding 4). The kubelet always sends a mode, so no caller meets the case.

**Choices**

- keep FailedPrecondition, and declare it as a departure from a MUST;
- answer InvalidArgument to a capability without an access mode, before the check of support.

**Decision**
NodeStageVolume and NodePublishVolume answer InvalidArgument to a capability whose access mode is missing or UNKNOWN, as they do to one without an access type, before they check whether the build supports it. A capability that the build does not support still answers FailedPrecondition ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)).

**Original decision**
> please fix return code according to spec

**Decided by**
the user, on 2026-12-09, on the second choice. The user's answer to the review's finding 4 has two lines: the first, on the snapshots, is [question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool); the author reads this one as the other departure of the finding. "According to spec" is read as the Error Scheme's code for a missing required field. The mode UNKNOWN counts as missing: proto3 does not send a field's empty value, so the plugin cannot tell a mode left out from one set to UNKNOWN. ControllerPublishVolume answers InvalidArgument to such a capability already, through the check of the build's list, so the three calls agree.

**References**
[question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode); [question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type); [bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated); [impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action); [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument); [Testing](#testing) step 5; the specification's [Error Scheme](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#error-scheme), "Missing required field"

Code: `pkg/node/nodeplugin.go:99-232`

#### 115 `td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool`

**Question**
Should ListSnapshots list the snapshots that the plugin did not name? Under [question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) it leaves out a snapshot whose name the plugin does not read, and, by the ListSnapshots-by-ID item, one whose volume has a name the plugin does not read. The specification says that the plugin "SHALL return the information about all snapshots on the storage system within the given parameters regardless of how they were created" ([ListSnapshots](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#listsnapshots)). The tenth review counted the omission as a departure from a MUST that the record did not declare (`review/2026-12-09-adr-0003-readiness-review-10.md`, finding 4). Such a snapshot needs an ID that the other calls read: its name alone does not say which volume holds it, and a name that the plugin reads may stand on a volume of another tool.

**Choices**

- keep the omission, and declare it as a departure from a MUST, for the reason of question 40;
- list every snapshot, under an ID that the other calls read.

**Decision**
ListSnapshots lists every snapshot of the pool whose volume is of the build's kind, a zvol in the iSCSI build and a NAS volume in the NFS build, whatever its name and its volume's name. The intermediate snapshot of a clone and the snapshots of an earlier release are among them. A snapshot's ID is:

- its name, when the plugin reads its name as a snapshot's and its volume's name as a volume's ([question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name));
- otherwise `<volume>@<snapshot>`, ZFS's own notation, when that has at most 128 bytes. Neither name can hold `@`;
- otherwise `sx_` and the SHA-256 of `<volume>@<snapshot>` in upper-case hexadecimal, 67 characters.

A listed snapshot's source volume ID is its volume's name, or `vx_` and the SHA-256 of that name when the name has more than 128 bytes or is itself of that form. DeleteSnapshot, CreateVolume from a snapshot and ListSnapshots read the three forms of a snapshot ID, and act on the snapshot whose ID is the one asked for. ListSnapshots reads a source volume ID as the name of any volume, or as the hash form. A snapshot ID that the plugin would give in another form, such as `v_a@s_b`, is one it cannot have made ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)).

**Original decision**
> 4 regarding snapshots --- grate catch on your side, please list all snapshots as spec require

**Decided by**
the user, on 2026-12-09, on the second choice. The author reads five things into the answer:

- "All snapshots" is read as the snapshots of the configured pool on volumes of the build's kind, the storage system the plugin is given. Kubernetes sends ListSnapshots no parameter beyond its two IDs.
- The forms of the ID are the author's. The plugin's own snapshots keep the ID of [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name). The form `<volume>@<snapshot>` carries the volume's name, which question 49 kept out of an ID; it does so only for a snapshot that the plugin did not name, which its name alone does not find. An operator can write it by hand, to bring a snapshot of an earlier release back into Kubernetes ([risk 15](#risks)). Neither this plugin nor the Proxmox plugin uses the prefixes `sx_` and `vx_`.
- The search of the pool finds all three forms in one reply: an empty `search` gives every snapshot of the pool (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp`). Only an ID `sx_` or `vx_` needs it.
- The source volume ID of ListSnapshots is read as any name, and the InvalidArgument of question 40 does not hold for it: a volume named `v_a.b` by another tool has snapshots that the list shows under that ID. A name that no volume has gives an empty list, as a made-up ID does today. The volume calls keep reading only the plugin's forms: ListVolumes lists "all the volumes that it knows about", which leaves out the others ([question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source)).
- A DeleteSnapshot of a listed snapshot of another tool deletes it, as it deletes the plugin's own, unless a clone keeps it ([risk 14](#risks)). Kubernetes sends one only for a VolumeSnapshotContent made by hand with that ID.

**References**
[bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin](#bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin); [rule_csi_list_snapshots_returns_every_snapshot](#rule_csi_list_snapshots_returns_every_snapshot); questions [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument), [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), [51](#51-td_plugin_driver_todays_name_forms_no_longer_read), [53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check) and [59](#59-td_plugin_ctrl_list_volumes_reports_real_source); [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name); [impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool); [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order); [impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot](#impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot); [Risks](#risks), risks 14 and 15; [Testing](#testing) steps 2 and 25

Code: `pkg/driver/lists.go:46-64` (`ownSnapshotName`, `ownSnapshotNames`); `pkg/driver/iscsi_driver.go:373`, `:399`; `pkg/driver/nfs_driver.go:453`, `:480`; `pkg/controller/listers.go:53-62`

## Relationship to other designs
[Relationship_to_other_designs](#relationship-to-other-designs)

- [ADR 0002](0002-api-v4-compliance-jdss1.md): the REST module and its codes.
  This document turns those codes into CSI answers. ADR 0002 is accepted, and
  its series of commits is in the current code. Its snapshot preset waited on
  the fix of
  [crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error).
  Stage 1 of this document makes that fix
  ([question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage)).
- Work left for later, in kub-testing's tracker:
  - two later records: one on target access with CHAP per node and one target
    per node (T14, [question 7](#7-td_plugin_target_access_per_node_later_record)), and one on panic recovery in the
    gRPC server (T15, [question 8](#8-td_plugin_panic_recovery_later_record));
  - a proposal to move the node's iSCSI steps to `csi-lib-iscsi` (T16,
    [question 14](#14-td_plugin_node_iscsi_code_kept));
  - a mapping of REST codes to gRPC codes (T18,
    [question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal));
  - a fix for the connection reset (T19,
    [question 10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later));
  - a publish to a second node that is refused, with the later record on
    target access (T21, [question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later));
  - a read of the snapshot lists that skips no snapshot, with paging kept
    (T20, [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot),
    questions [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) and [56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding));
  - support of the block access type in the iSCSI build (T22,
    [question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type));
  - a timeout for csi-snapshotter in the manifests (T23, [question 92](#92-td_plugin_csi_snapshotter_timeout_left_to_later_record));
  - the node's check of a disk's SCSI ID and size (T24, [question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later));
  - the node's own decision to format a disk (T25, [question 110](#110-td_plugin_node_format_left_to_mount_library_for_now));
  - the deadline of a REST request, in the later design of the REST client
    ([ADR 0002, Future work: request deadlines](0002-api-v4-compliance-jdss1.md#future-work-request-deadlines)),
    which [question 95](#95-td_plugin_sidecar_timeouts_of_question_11_kept) and [risk 20](#risks) wait on.
- [Controller crash fixes](../design/0003-controller-crash-fixes-design.md):
  the earlier document, which this one reworks item by item:
  - D1, the `encryption` field of a volume's reply: ADR 0002 takes it;
  - D2, `VolumeComply`: in the current code;
  - D3, the logger of GetCapacity: in the current code;
  - D4, the snapshot delete:
    [crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error);
  - D5, the snapshot error branches: in the current code;
  - D6, unknown IDs: questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects);
  - D7, panic recovery: [question 8](#8-td_plugin_panic_recovery_later_record).
- [NFS support merge](../design/0001-nfs-support-merge-design.md): the merge the
  current node and driver code come from.
- [The review of the current code](../../review/2026-11-24-master-review-and-live-cycles.md)
  and items 58 to 74 of [the backlog](../../review/backlog.md): the open
  defects of the current code, with their evidence.
- [The code review of the merged code](../../review/2026-11-07-code-review.md):
  the node findings.
- kub-testing: the tracker `ISSUES.md` (T8 for this work, T10 for a real volume
  in a pod, F32 for the CSI answers of the REST codes), the registry of names
  in `issues/`, and the live cycles under `tmp/cycles/`.
- [Volume and snapshot names](../volume-and-snapshot-naming.md): the plugin's
  names and IDs, described for users.
- jdss-rest-api-spec: the appliance's recorded replies and request times, read
  only.
- JovianDSS-Proxmox, `docs/Volume-and-Snapshot-Naming-Conventions.md` and
  `jdssc/jdssc/jovian_common/jdss_common.py`: the names the Proxmox plugin
  gives volumes and snapshots. New volumes and snapshots take them
  (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)).
  That plugin does not have the form `sj_` of [question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot) yet.

### Future work: target access
[Future_work_target_access](#future-work-target-access)

Today a published target admits any initiator
([security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator)). The plugin creates
it with no allow list and no CHAP (`pkg/driver/iscsi_driver.go:614-619`).
What an empty allow list admits is not known
([gap_jdss_rest_target_empty_allow_list_meaning](#gap_jdss_rest_target_empty_allow_list_meaning)). The user prefers CHAP per
node and one target per node to an allow list of the node's address
([question 7](#7-td_plugin_target_access_per_node_later_record)). [Testing](#testing) step 17 records how the target answers a login from
another node. One target per node also lets a publish to a second node be
refused, and an unpublish leave the other node's target alone ([bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok),
[question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later), kub-testing T21). The node ID is the Kubernetes node name ([question 6](#6-td_plugin_node_id_is_kubernetes_node_name)). kub-testing
T14 holds the work.

### Future work: panic recovery
[Future_work_panic_recovery](#future-work-panic-recovery)

The gRPC server recovers no panic (`pkg/pluginserver/pluginserver.go:70`,
[crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery)). A panic ends the
process, and every call fails until the pod has restarted. This document fixes
the eight panics the Appendix lists, so any panic that remains is one not yet
known. The choice is between recovering and restarting. If the server
recovers, a panic costs one failed call, and the process keeps the state it
holds. If the process restarts, nothing of a broken call is kept
([question 8](#8-td_plugin_panic_recovery_later_record)). kub-testing T15 holds the work.

### Future work: the identity and the size of a disk
[Future_work_the_identity_and_the_size_of_a_disk](#future-work-the-identity-and-the-size-of-a-disk)

The node finds the disk of a volume by its by-path link, and from stage 5 on
checks that the disk belongs to the volume's session and LUN. It does not
check the disk's SCSI ID or its size ([question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later)). The JovianDSS plugin for
Proxmox checks both (JovianDSS-Proxmox at `29c3e9c`):

- at the publish, JovianDSS gives the SCSI ID of the volume's LUN, which the
  plugin passes on with the target, the LUN and the addresses
  (`OpenEJovianDSS/Common.pm:2313-2320`; `jdssc/jdssc/jovian_common/driver.py:1281-1300`);
- the node finds the disk by that ID, `/dev/disk/by-id/scsi-<scsi_id>`,
  which udev makes from the disk's own SCSI ID, and not by the by-path link
  (`OpenEJovianDSS/Common.pm:3252-3265`);
- it takes the disk only when it is present and reports a size that is not
  0. It first makes the kernel read the capacity again, by a write to
  `/sys/block/<sd>/device/rescan`, since `blockdev --getsize64` reads the
  size the kernel holds, and then reads it (`OpenEJovianDSS/Common.pm:2655-2668`,
  `:2908-2945`, `:2957-2999`). It waits for that up to 240 seconds. Its
  stage passes no expected size, so it compares no exact size: the plugin
  dropped that on 2026-07-05, its review finding F-04, since an exported
  snapshot keeps the size the snapshot had (`:4859-4871`).

For this plugin, the controller would add the SCSI ID, and the size if the
later work compares it, to the publish context (`pkg/controller/controllerplugin.go:913-917`). A volume's
reply holds `default_scsi_id` (`pkg/rest/types.go:47`), and a target's LUN
holds `scsi_id`. The node would find the disk by
`/host/dev/disk/by-id/scsi-<scsi_id>`, and check that it reports a size, in
the same way. Whether it also compares the volume's exact size is for the
later work: this plugin publishes volumes and never snapshots, and a
volume grows only inside CreateVolume, before its first publish, so a
volume's size is final at its publish. kub-testing T24 holds the work.

### Future work: the decision to format a disk
[Future_work_the_decision_to_format_a_disk](#future-work-the-decision-to-format-a-disk)

The node hands a disk to the mount library's `FormatAndMount`, which runs
`blkid` and formats the disk when `blkid` finds no file system, in one call
([risk 23](#risks)). The later work would let the node decide instead: it
would run `blkid` once; a disk with a file system would be mounted with
`Mount` and never formatted, which skips the library's `fsck -a`
(k8s.io/mount-utils v0.30.0, `mount_linux.go:593`) unless the node runs it;
a disk with none would be formatted only when its first 1 MiB reads as
zeros, as every new volume does, and otherwise the stage would answer
Internal and format nothing. The library would then only mount, or format
a disk the node found empty. A later record decides how. This document
keeps the library's decision ([question 110](#110-td_plugin_node_format_left_to_mount_library_for_now)). kub-testing T25 holds the work.

### Future work: the NFS build
[Future_work_the_NFS_build](#future-work-the-nfs-build)

The NFS build shares the controller and has its own node path. It also has
faults of its own. Its DeleteSnapshot deletes the clones of a NAS snapshot
(`dataloss_plugin_driver_nfs_delete_snapshot_destroys_volumes_cloned_from_it`).
A NAS volume without a quota reads as size 0
(`bug_plugin_driver_nas_quota_null_size_zero`). A NAS clone whose names are
together too long for its intermediate snapshot is refused by JovianDSS and
answered Internal ([question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long)), and a NAS clone's intermediate snapshot stays
on its source when the clone is deleted ([question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone)). The size of a NAS clone's or
restore's source reads 0 (`pkg/rest/types_methods.go:387-389`), so the check
of a limit below the source never refuses, and a quota below the data is
refused by JovianDSS and answered Internal. A stale NFS mount at a staging
path answers Internal at the stage, as today: the pass of a corrupted path
that this document adds is the iSCSI build's alone. A NAS snapshot reads
size 0 too, so every restore with a required size grows its quota; a quota
below the space used is refused and answered Internal, not OutOfRange; and
a request whose required size equals its limit in decimal units is refused,
since it holds no whole block of 64 KiB, though a quota could hold it. The test suite cannot run an
NFS cycle (kub-testing TOOL10). A record of its own takes these up once this
one is implemented. By the user's account, the NFS build does not work at
present. This document keeps the multi-node access modes for it, in a list of
its own ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)).

### Future work: features the plugin does not offer
[Future_work_features_the_plugin_does_not_offer](#future-work-features-the-plugin-does-not-offer)

The plugin does not offer volume expansion, raw block volumes, multipath,
topology, a volume limit per node, or the alpha features of the latest
releases (GetSnapshot, volume health, snapshot metadata,
ControllerGetNodeInfo). None of them is part of the problem. Raw block
volumes are to come later (kub-testing T22,
[question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type)). NodeStageVolume
tries each address of the target in turn with one session. That is where
multipath would begin.

## Advice
[Advice](#advice)

- The user (2026-11-24 to 2026-11-25): the answers to the decided questions,
  each quoted under its Tactical decision; the Problem statement as it
  stands; how Options considered reads its two goals; ADR 0002 accepted; and
  the user's format for the choices of a question, a list.
- The user (2026-11-26): the answer to
  [question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own), given after a review of this document for
  inconsistency found Table 1 and Terms at odds with the code's legacy
  prefixes and with Backward compatibility; the request to weigh whether
  CreateSnapshot should refuse a snapshot name that another volume already
  uses, put as question 28; and the new answer to
  [question 25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok), InvalidArgument for a request without a volume
  ID, given after the author compared the Error Scheme of v1.9.0 and v1.14.0.
- The user (2026-11-27): the answer to
  [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), with the call to use for it.
- jdss-rest-api-spec, the TypeSpec of `GET pools/<pool>/snapshots` and of
  `GET pools/<pool>/volumes/snapshots` in `empirical/jdss1/v4/typespec/`
  (read 2026-11-27, read only): `search`, `per_page=0`, the parent type
  of each entry, and how long one request for the whole list takes.
- A check of Dead code against every Go file of the repository at
  `03fc012`, the CLI and the tests included (2026-11-28), made when the user
  asked why the code is dead: each item marked with what becomes of it;
  `GetVolumeCapability` taken off the list, since the CLI calls it; and
  [question 29](#29-td_plugin_leftover_unused_code_removed), whether this document removes the leftovers.
- A review of this document for inconsistency (2026-11-28): Metadata on the
  commits after `03fc012`; the `search` of question 28 added to the scope of
  the option to repair each call in place and to Table 6; csi-sanity's node
  lifecycle tests in Context; the calls of Risk 2; and how Dead code reads
  CHAP, stated as a reading.
- The user (2026-11-28): priority 6 widened, [question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need).
- The user (2026-11-28): the answer to
  [question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default), in two steps. The crash is fixed, and
  ValidateVolumeCapabilities uses the default volume capability where a
  request gives none. With it came the finding
  [crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode),
  which the code reviews of 2026-10-02 and 2026-11-07 hold as C11.
- The user (2026-11-28): the answer to
  [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths). The node manifests carry the path of `iscsiadm`
  as a variable, the wrapper tries the usual paths without it, and
  NodeStageVolume fails where there is no `iscsiadm`. With it came the
  finding
  [bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path),
  which the code review of 2026-10-02 holds as B1 and kub-testing as MF9.
- The user (2026-11-28): the answers to questions
  [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later), [35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here) and
  [36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage). The snapshot lists stay paged, and a read that skips no
  snapshot is left for later (kub-testing T20). The five smaller faults of
  the reviews are fixed, each as a finding of its own. Stage 1 also removes
  the directory that a failed node publish leaves behind.
- The user (2026-11-28): the answers to questions
  [37](#37-td_docs_changed_decision_gets_new_name_old_name_kept), [38](#38-td_plugin_dev_example_claim_changed_to_read_write_once) and
  [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused). The decision that replaced question 25 gets a name and a
  number of its own, [question 42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument), and question 25 keeps its name. The dev example
  asks for ReadWriteOnce. CreateSnapshot refuses a name too long for
  JovianDSS.
- The user (2026-11-28): the answers to questions [41](#41-td_docs_dead_code_list_holds_other_unused_items) and
  [29](#29-td_plugin_leftover_unused_code_removed). Dead code also lists the other items that nothing uses: an
  interface, three fields, two checks, ten constants and two variables as
  leftovers, and two functions and a file of the NFS build for later work.
  The leftovers are removed. Their fifteen diffs were made from the files at
  `03fc012` and applied alone and in 122 orders, with one result.
- The user (2026-11-28): the answer to [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount), given after
  the author set out what a restart of the node container loses and what
  the change costs. The node manifests mount the kubelet's directory, and
  NodePublishVolume checks that the staging path is a mount. With it came
  the finding
  [bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host),
  [risk 13](#risks) and [Testing](#testing) step 24.
- The user (2026-11-28): new snapshots take the names of the Proxmox
  plugin's format, [question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names). JovianDSS-Proxmox,
  `docs/Volume-and-Snapshot-Naming-Conventions.md` and
  `jdssc/jdssc/jovian_common/jdss_common.py` (read 2026-11-28): the forms
  `s_` and `sh_`, and the forms the CSI plugin does not take. With the
  answer came [questions 44 to 46](#tactical-concerns) and
  [Testing](#testing) step 25.
- The user (2026-11-28): the hash forms stay, `ss_` for a snapshot and
  `vs_` for a volume, [question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names). With the answer came
  [question 47](#tactical-concerns), on when a snapshot takes the hash
  form.
- The user (2026-11-28): new volumes take the Proxmox plugin's format too,
  with a name of fewer than 131 characters, [question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names). With the
  answer came [question 48](#tactical-concerns), on CSI's 128 bytes for
  an ID.
- The user (2026-11-28): the plugin does not tell its volumes and
  snapshots from those of a Proxmox cluster, because the same names are the
  goal, [question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose). With the answer came [risk 14](#risks).
- The user (2026-11-28): the form `sj_`, for when `shv_` does not fit,
  [question 45](#45-td_plugin_driver_snapshot_id_takes_proxmox_forms_else_sj_hash). The author read it as the form of a snapshot's ID,
  and asked [questions 49 and 50](#tactical-concerns) on that reading.
- The user (2026-11-28): a snapshot's ID is its name and holds no name of
  its volume, [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name). The forms `se_`, `shv_` and `sj_` name
  the clones made to attach a snapshot, [question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot). Today's
  format is deprecated and no longer read, [question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read). With the
  answers came [risk 15](#risks), [question 52](#tactical-concerns) and
  [question 53](#tactical-concerns). JovianDSS-Proxmox,
  `jdssc/jdssc/jovian_common/driver.py` (read 2026-11-28): the names its
  snapshots and their clones get.
- The user (2026-11-29), on questions 65 to 72: the stages keep their
  order; a volume made from a source is grown to the size asked for, and no
  reply gives a capacity of 0; the waits for a target and for a device last
  as long as their call; the shipped manifests set the path of `iscsiadm`
  on Talos; both builds read the new format only; DeleteSnapshot deletes the
  attach clones and then fails; no check for a lost snapshot is added; the
  smaller fixes stand as drafted. CSI v1.9.0, `spec.md`, ListSnapshots
  (read 2026-11-29): what a CO may expect of a list it pages through.
- The author's own choices in the draft of What changes put to the user
  as [questions 65 to 72](#tactical-concerns) (2026-11-29), after the user
  said that what waits for an answer belongs there. The task brief of the
  node check copied into `review/`, and its content taken into What
  changes.
- The user (2026-11-29): a volume made without a size has 1 GiB,
  [question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib). A repeated clone replaces the snapshot that its first try
  left, [question 64](#64-td_plugin_driver_repeated_clone_replaces_leftover_snapshot).
- The user (2026-11-29): ListVolumes reports the real source of a volume,
  [question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source). The node stops every command with its call, [question 60](#60-td_plugin_node_every_command_stops_with_its_call).
  NodeUnstageVolume finds its target by the hash of the volume ID,
  [question 61](#61-td_plugin_node_unstage_finds_target_by_hash_of_volume_id). DeleteSnapshot deletes the attach clones and no other,
  [question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only). With the answers came [risk 18](#risks) and
  [Testing](#testing) step 27.
- The draft of What changes (2026-11-29), on the user's request: seven
  stages, 41 items, the table of files and four code segments. Stage 1 is
  as [question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage) and [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage) decide it. The order of the stages after it and the
  fixes of nine findings that no decision settles are the author's. Six more
  findings waited for [questions 59 to 64](#tactical-concerns). The code
  of the node lookup is that of `review/2026-11-28-node-check-brief.md`.
- A second review of this document for inconsistency, references and
  code, by three independent readings and mechanical checks (2026-11-29):
  every line reference resolves, and the diffs of Dead code apply in any
  order and leave no unused import. They are still not compiled. From it:
  the references completed, the limit of 128 characters read for every
  name the plugin serves, the scope of the list of Dead code, and
  [question 58](#tactical-concerns).
- A review of whether What changes is ready to be implemented, against the
  current code, CSI v1.9.0, csi-test v5.6.0 and k8s.io/mount-utils v0.30.0
  (2026-11-29). The user asked for its corrections, and for
  [questions 75 to 78](#tactical-decisions) on what it found and could not
  settle. The corrections: the snapshot ID that `NewSnapshotDescFromSDS`
  builds as well; the size of a new volume passed as `requiredBytes`; the
  length check of a clone made in the controller; the default of
  `idletimeout` where the key is parsed; the request log line of a request
  without a reply; the wrapper's `exec`, `WaitDelay`, and a mount that stops
  with its call; the mount flags masked in the library's error;
  FailedPrecondition for a node publish without its staging path; the
  logout built from `ISCSiUnStageVolume`; the target wait on
  `ResourceDNETarget`; the locks keyed by the volume's name; the search
  that keeps the snapshots of volumes the plugin reads; the Consequence on
  `iscsiadm`; Table 3, Table 4, two rules, and a rough cost of the work as
  decided; corrected line references. k8s.io/mount-utils v0.30.0,
  `mount_linux.go` and `mount.go` (read 2026-11-29): the library runs
  `mount` and `umount` itself, without a context, and writes `<masked>` for
  each sensitive option in its error.
- The user (2026-11-29): a call without a deadline waits 60 seconds at
  most, [question 73](#73-td_plugin_waits_without_call_deadline_last_60_seconds). A new volume that CreateVolume cannot grow is deleted,
  and the call answers the error, [question 74](#74-td_plugin_ctrl_volume_that_fails_to_grow_deleted_and_error_answered).
- The user (2026-11-29), on questions 75 to 78: a publish to a second node
  is left for later, with an entry in kub-testing's tracker, T21,
  [question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later); the driver gains a method that sets a volume's size,
  [question 76](#76-td_plugin_driver_volume_resize_method_added); NodeStageVolume runs no discovery, and the record lists the
  commands a stage and an unstage run, [question 77](#77-td_plugin_node_stage_discovery_dropped); a repeated stage or
  publish follows the specification, [question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists). With the answers came
  [bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok),
  [bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok), their two rules and
  [Testing](#testing) step 28. jdss-rest-api-spec at `68a30e5`, the TypeSpec
  of `PUT pools/<pool>/volumes/<volume>` and of
  `PUT pools/<pool>/nas-volumes/<dataset>` in `empirical/jdss1/v4/typespec/`
  (read 2026-11-29, read only): the body each call takes, its answers, and
  that only a grow was recorded.
- The diffs of the items under [Code segments](#code-segments) (2026-11-29), on
  the user's request that a reviewer see the planned code: 39 diffs, each made
  against `03fc012` alone and checked with `git apply --check`, none built.
  From them came corrections of the items: the path of the search, the
  InitVars failure and the Warn lines of the server, the default capability
  in ValidateVolumeCapabilities only, the size 0 of a NAS volume without a
  quota, the version of the Kubernetes client and what tidy raises, the map
  of the controller's lock in the unit tests, the exit status of `iscsiadm`,
  the code of a failed read-only stage, the package of the target's hash, the
  read-only comparison of a publish, the `WaitDelay` that the library's runner
  lacks, the Aborted of two publishes at once, the manifests that carry
  `ISCSIADM_HOST_PATH`, the exported states of `readID`, the method
  `FindSnapshot` exported, and two line ranges. `check_record.py` leaves the
  lines of a fenced code block out of its test of repeated sentences, as the
  README has it.
- The user (2026-11-29): the code of the names moves from `pkg/driver` into
  `pkg/common`, as `pkg/common/names.go`, with its names exported. The
  segments and the four diffs that use it follow.
- The user (2026-11-29): a name is plain by the Proxmox plugin's test, and
  is sanitized as there, [question 79](#79-td_plugin_driver_plain_name_takes_proxmox_plugin_test), put as point 33 of a review of this
  document. With the answer came risk 19 and a case of Testing step 25.
  jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST-scenarios.json` and `.../volumes/+volumename+/snapshots/POST-scenarios.json` (read 2026-11-29, read only): JovianDSS
  refuses a name with a letter outside ASCII.
- The user (2026-11-29): the plugin's test of a plain name takes ASCII only,
  [question 80](#80-td_plugin_driver_plain_name_ascii_only), after the author showed that `\w` takes the letters of any script
  in Python 3. The Proxmox plugin's test changes at another time. Risk 19
  is no longer brought.
- A second review of this document for inconsistency, code coherence and
  compliance with CSI v1.9.0, by five independent readings (2026-11-29). From it
  came the corrections that follow from decisions taken: four answers that
  depart on purpose, the rules of the node calls, Table 10, the seven findings
  that break no rule, Dead code, Terms, stale decisions, and ten diffs. Its
  points for the user became questions 81 to 85.
- The user (2026-11-29): the file system grows at stage, [question 81](#81-td_plugin_node_stage_grows_file_system_to_device); removing
  the intermediate snapshots alters no volume, [question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first); CreateSnapshot locks
  its name, [question 83](#83-td_plugin_ctrl_create_snapshot_locks_its_name).
- The user (2026-11-29): the publish and the node calls check the access
  mode too, [question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode); a single-node volume is published to every pod of its
  node, [question 85](#85-td_plugin_node_single_node_volume_published_to_every_pod_of_its_node). With the answers came the finding [bug_plugin_publish_and_stage_access_mode_not_checked](#bug_plugin_publish_and_stage_access_mode_not_checked)
  and the lists of access modes in `pkg/common`.
- A review of this document for inconsistency, by four independent
  readings and mechanical checks (2026-11-29), and its corrections, on the
  user's request: the NFS driver's two new methods, the path of the search
  that the user named, two answers that depart on purpose, the NFS
  exceptions under questions 12 and 66, the marks of Dead code, step 26
  from stage 4, the counts after question 75, Tables 7 and 8, the links
  between findings and items, a rule for DeleteVolume of a volume with
  snapshots, the name check over every snapshot of the build's kind, and
  ten diffs that disagreed with their items or with each other.
- A review of this document for consistency, coherence, correctness and
  readiness to be implemented, by five independent readings against the
  code, CSI v1.9.0, csi-test v5.6.0, the sidecars and the recordings
  (2026-11-29), kept as `review/2026-11-29-adr-0003-readiness-review.md`.
  Its points for the user became questions 86 to 90.
- The user (2026-11-30): a `vh_` or `sh_` name is read only with its exact
  base32, [question 86](#86-td_plugin_driver_sanitized_name_read_only_with_its_exact_base32); a repeated ControllerPublishVolume of an
  attached volume answers OK, [question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok), and the user records the
  repeated attach in jdss-rest-api-spec; a reader-only volume larger than
  its source answers OutOfRange, with the reason in a comment of the code,
  [question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range); a capability without an access mode keeps its access type,
  block is not supported, and its support is later work (kub-testing T22),
  [question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type). The user checks and tests the clone of two long
  names before answering [question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long).
- jdss-rest-api-spec, `empirical/hurl/v4/crude/iscsi-lun.hurl` and the
  attach's table of errors in `pkg/rest/error_catalogue.go` (read
  2026-11-30): the two refusals of an attach, [question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok).
- The corrections of that review which need no decision (2026-11-30, on
  the user's request):
  - one list of the departures from CSI v1.9.0, MUST and SHOULD apart, which
    the Decision and Consequences count;
  - the limit of a call that waits on a REST request, in the publish item
    and the timeouts item;
  - the call's runner and the types of file system in the grow;
  - the controller's REST client, which stage 2 removes;
  - the restore's lock on the volume of its snapshot;
  - the leftovers that stage 3 makes, and the tests the names diff breaks;
  - the Testing steps that the items name;
  - wording, citations and Table 4.

  The points that need the user became questions 91 to 96.
- k8s.io/mount-utils v0.30.0, `resizefs_linux.go`, read on kubgate-xfce
  (2026-11-30): `NeedResize` compares the sizes, and answers an error for a
  file system other than ext3, ext4, xfs and btrfs.
- jdss-rest-api-spec, the user's tests of 2026-11-30 (read only):
  - commit `e453e73`, run `manual/20261130-070923`: a zvol is on one LUN of
    one target at a time, and a repeated attach is answered busy,
    [question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok);
  - run `20261130-095011`, the clone name lengths and chains, not committed
    yet: a clone's name counts only `<pool>/<clone>`, and a clone of a
    snapshot whose full name has 255 characters is made,
    [question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long).
- The user (2026-11-30): a clone's intermediate snapshot takes the hash
  form `vs_` when its full name would be too long, and no clone is refused,
  [question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long). With it the item of the clone's length check became
  [impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long), registered in kub-testing
  `issues/design-items.md` with the old name marked superseded.
- The user (2026-11-30): this document sets no timeout for csi-snapshotter,
  and a later record does, [question 92](#92-td_plugin_csi_snapshotter_timeout_left_to_later_record) and kub-testing T23.
- The user (2026-11-30), on the reading of another agent that studied the
  specification: GetCapacity answers OK with 0 for a capability the build
  does not support, [question 94](#94-td_plugin_ctrl_get_capacity_of_unsupported_capability_answers_zero).
- The user (2026-11-30): the Proxmox plugin deletes no volume that has
  clones, and this plugin answers such a DeleteVolume FailedPrecondition,
  [question 93](#93-td_plugin_ctrl_volume_with_clone_or_snapshot_not_deleted). JovianDSS-Proxmox at `29c3e9c`, `jdssc/jdssc/jovian_common/driver.py`
  (read 2026-11-30): its promote code has no caller.
- The user (2026-11-30): an intermediate snapshot without a clone is
  removed, and that does not alter its volume, [question 91](#91-td_plugin_ctrl_intermediate_snapshot_without_clone_removed_no_alteration). With the answer
  came [question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone), on the snapshot a deleted clone leaves. JovianDSS-Proxmox,
  `jdssc/jdssc/jovian_common/driver.py:198-262` (read 2026-11-30): the
  Proxmox plugin deletes a clone's source snapshot with the clone.
- The user (2026-11-30): the notes of `docs/architecture/` are committed
  before stage 7, [question 96](#96-td_docs_architecture_notes_committed_before_stage_7).
- The user (2026-11-30): DeleteVolume of a clone deletes the intermediate
  snapshot the clone was made from, as the Proxmox plugin does, [question 97](#97-td_plugin_driver_clone_intermediate_snapshot_deleted_with_clone).
  With it came [impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot](#impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot).
- The user (2026-11-30): the attacher and the provisioner keep the
  timeouts of question 11, [question 95](#95-td_plugin_sidecar_timeouts_of_question_11_kept). No question is open.
- A second review of 2026-11-29, `review/2026-11-29-adr-0003-readiness-review-2.md`,
  which merged and built the diffs, read on 2026-11-30 at the user's
  request. Its corrections that follow from decisions taken: the grow on the
  path of an existing mount, read-only from the mount flag `ro`, a corrupted
  mount unmounted, a capability without an access type refused, the tests
  that break, the merge of the diffs, and the lab's pool `Pool-2`. Its points
  for the user became questions 98 to 101.
- The user (2026-11-30): CreateVolume rounds a size up to whole MiB,
  [question 98](#98-td_plugin_ctrl_volume_size_rounded_up_to_whole_mib).
- The user (2026-11-30): a repeated CreateVolume grows a volume left at
  its source's size, [question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size).
- The user (2026-11-30): NodeStageVolume starts, from stage 1 on, by
  checking whether its volume is mounted already, [question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage); the lab works on
  `Pool-3`, [question 101](#101-td_lab_plugin_works_on_pool_of_its_own). k8s.io/mount-utils v0.30.0, `mount_helper_unix.go`
  (read on kubgate-xfce, 2026-11-30): `ParseMountInfo` and the device numbers
  it gives. No question is open.
- A third review of readiness, by three independent readings of the diffs,
  the record's consistency and the behaviour of questions 86 to 101
  (2026-11-30), `review/2026-11-30-adr-0003-readiness-review-3.md`. Its
  corrections that follow from decisions taken: question 99's grow only
  below the required size, with question 88's refusal and a narrower match
  of the source, and its departure from a MUST; GetCapacity among the
  exceptions of the rule on InvalidArgument; stage 5's steps after question
  100; `st_rdev`, and btrfs out of the grow; the lock of question 97; stage
  3 and stage 4; the Testing steps; risk 20; the merge notes;
  `maxVolumeSize`; question 101 from the run before any change. Its points
  for the user became questions 102 to 104.
- The user (2026-11-30): a snapshot reports its volume's size, and the
  guides say to ask for sizes that the block size divides, [question 102](#102-td_plugin_ctrl_snapshot_size_kept_and_block_multiple_sizes_documented).
- The user (2026-11-30): the setting `blocksize`, 64 KiB by default, sent
  with every volume create and used for the rounding, [question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size).
  jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/POST.tsp`
  (read 2026-11-30): the block sizes JovianDSS takes, and its defaults.
- The user (2026-11-30): the stage grows no read-only mount, and a volume
  larger than its source whose mount flags hold `ro` is made, [question 104](#104-td_plugin_node_read_only_mount_not_grown).
- The user (2026-11-30): a stale mount at the staging path, with no block
  device behind it, is unmounted and the volume staged again, [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device).
- A fourth review of readiness, by three independent readings of the diffs,
  the record's consistency and the behaviour of the latest decisions
  (2026-11-30), `review/2026-11-30-adr-0003-readiness-review-4.md`. Its
  corrections: `maxVolumeSize` without `tib`, which the leftovers remove; a
  block size of 0 taken as 64 KiB; a source's grow rounded to the larger of
  its own and the configured block size; the driver's block size from its
  setup; a stale XFS mount past `PathExists`; the unmount without
  `IsMountPoint`, and the case of a session come back from stage 5 on; no
  mount of major 0 taken as stale; `ro` inside a flag of several options;
  the guides on small block sizes and JovianDSS 2; and notes, Testing
  references and counts. Its point for the user became question 106.
- The user (2026-11-30): the node mounts XFS with `nouuid`, [question 106](#106-td_plugin_node_xfs_mounted_with_nouuid).
- A fifth review of readiness, by the same three checks
  (2026-11-30), `review/2026-11-30-adr-0003-readiness-review-5.md`. Its
  corrections: question 88's refusal reads the access mode alone; the read
  of a source's block size, a field of `GeneralVolume` and a fallback of
  1 MiB; the larger block on question 99's retry; a reader-only `ro` after
  the capability's flags; the key read before the driver is made; the last
  mount at a staging path; the pass of `PathExists` in the iSCSI build
  alone; `xfs` from stage 5 on; risk 22; and notes, tables, Testing and
  questions 103 and 105.
- A sixth review of readiness, by another reader, which built the merged
  diffs (2026-11-30), `review/2026-11-30-adr-0003-readiness-review-6.md`.
  Its corrections: the logout of [impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out) in the iSCSI build alone, and
  [question 61](#61-td_plugin_node_unstage_finds_target_by_hash_of_volume_id); risk 22 in the list of the risks the decision brings; and
  Metadata. Its finding 1, a pod that cannot start again on its node
  between stages 1 and 5, became question 107.
- The user (2026-11-30): stage 1 stays as it is, and the gap until stage 5
  is accepted, since every stage is tested once it is applied,
  [question 107](#107-td_plugin_node_stage_with_session_left_fails_until_stage_5).
- A seventh review of readiness, by the same three checks (2026-11-30),
  `review/2026-11-30-adr-0003-readiness-review-7.md`. Its corrections: a
  source's grow rounded to the source's own block, and only when it grows;
  an existing volume compared before the refusal of a range; the read of a
  block size optional, with its 1 MiB in `GetVolume`; Internal for a
  corrupted mount of the volume's own device and for a failed unmount;
  mountinfo deciding a mount; Testing before stage 5; `-o new`; the
  exceptions to fixes that stand alone; question 103; the build of review
  6; Table 8; and the Effect of the bug of the device's wait. Its findings
  1 and 2 became questions 108 and 109.
- The user (2026-11-30): no release while the stages are implemented, nor
  right after, [question 109](#109-td_plugin_no_release_during_or_right_after_implementation). Question 108 was put again in plainer words at
  the user's request.
- The user (2026-11-30): the node checks that its disk is ready before the
  format, from stage 5 on, [question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5). No question is open.
- An eighth review of readiness, by the same three checks (2026-11-30),
  `review/2026-11-30-adr-0003-readiness-review-8.md`. Its minor findings
  and nits are corrected: stage 1's look again and its bound; Internal for
  a corrupted mount of the volume's device in stage 5 too; an ext4
  remounted read-only answered Internal until stage 5; the grow of a source
  to its own block, decided before the clone; the size diff's departures
  in plain words; the read of question 108 under the call; the device
  checked against its session; the window of question 108 in Consequences
  and step 30; the release wording; three NFS notes; `-o new`. Its two
  major findings wait for the user.
- Finding 1 of the eighth review, and the size check the author proposed
  after it, became questions 110 and 111, which are open (2026-12-01).
  Question 108 keeps its answer, as question 37 sets.
- The user (2026-12-01): the disk's size is not checked here; it is left for
  later with its SCSI ID, checked as the Proxmox plugin does, [question 111](#111-td_plugin_node_disk_scsi_id_and_size_checked_later),
  kub-testing T24.
- The user (2026-12-01): the mount library keeps the decision to format
  for today, [question 110](#110-td_plugin_node_format_left_to_mount_library_for_now), with risk 23; the node's own decision is left
  for later, kub-testing T25. No question is open.
- A ninth review of readiness, by the same three checks (2026-12-01),
  `review/2026-12-01-adr-0003-readiness-review-9.md`; corrected on
  2026-12-04: the Proxmox plugin's size check, which is a size that is not
  0; the owner check in the stage diff's note, What must hold, Testing and
  Table 8, with its `iqn`, its LUN field and its wait; a file system
  turned read-only by itself, read from mountinfo's super options and
  answered Internal in stages 1 and 5; the read of 4 KiB in a goroutine of
  its own; risk 23 with no guard, as today; the Future work of the format
  in the conditional; T24 and T25 in the Rationale and Relationship; the
  size note; step 15's Aborted from stage 5 on; and wordings.
- A tenth review of readiness (2026-12-09),
  `review/2026-12-09-adr-0003-readiness-review-10.md`; corrected the same
  day on the user's request: its findings 6 to 12, a finding for the
  format after a read error, the notes of two diffs, the order of
  ValidateVolumeCapabilities until stage 4, the install guides of stage 7,
  the links to later questions, question 111's case, and the rules and
  diffs of each item; and its finding 1, the static volume of the examples.
- The user (2026-12-09): findings 2 to 5 of that review became questions
  112 to 115 and [risk 24](#risks); `kub-spec` is now `csi-spec`. No question is
  open.
- jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp`
  (read 2026-12-09): `search` is a case-insensitive pattern, and an empty
  one gives every snapshot of the pool, [question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool).
- The user (2026-11-29): the shipped example configurations set
  `idletimeout` to 120 s, [question 58](#58-td_plugin_example_configurations_set_idletimeout_120s). The limit of 128 characters holds for
  a volume, and a clone may have a name of that length
  (questions [48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)).
- The user (2026-11-29): the snapshot that a paged list can skip is
  counted as a finding left for later, and its fix compares the entries it
  has read with the `results` of the reply, [question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding).
  jdss-rest-api-spec, the two TypeSpec files of the snapshot lists (read
  2026-11-29): what `results` counts.
- The user (2026-11-29): a snapshot's name on JovianDSS has at most 113
  characters, and a longer readable name takes the hash form,
  [question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form).
- The user (2026-11-29): the pool's name has at most 12 characters, and
  the plugin fails at start with a longer one,
  [question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start). With the answer came [risk 17](#risks) and
  [Testing](#testing) step 26.
- The user (2026-11-28): the plugin keeps each snapshot name single in the
  pool, so no call handles two snapshots of one name,
  [question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check).
- The user (2026-11-28): no backward compatibility with today's format,
  so an ID of an earlier release is answered as any unknown ID,
  [question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id).
- The user (2026-11-28): ControllerPublishVolume checks its node after
  all, by a lookup among the cluster's Node objects,
  [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes). The user pointed to a task brief for the change,
  drafted the same day and kept as
  `review/2026-11-28-node-check-brief.md`. From it: the answers to a name that cannot be a
  node name, to an API that fails and to a plugin outside a cluster.
  `deploy/joviandss/iscsi/joviandss-csi-controller.yaml`, `go.mod` and
  `pkg/node/host.go` (read 2026-11-28): the controller's role, the
  dependencies and the node ID of a node started without `--nodeid`. With
  the answer came [risk 16](#risks).
- The user (2026-11-28): a snapshot whose readable name would be too long
  takes the hash form, [question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form). A new volume's name is held to
  128 characters, [question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes).
- The user (2026-11-28): an ID with a known prefix and bad content is
  answered InvalidArgument, [question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument).
- A review of this document for inconsistency after the answers of
  2026-11-28, by three independent readings (2026-11-28): the carve-outs
  for the hash forms in what is said of an earlier release, the lengths in
  the examples of Testing step 20, the counts of key observation 3, the
  third price in the Rationale, and pointers from earlier decisions to later
  ones. With it came [questions 55 and 56](#tactical-concerns).
- A rewrite of this document's prose to the README's wording rules
  (2026-11-28), on the user's request: one point per sentence, actions as
  verbs, plain phrases. The user's own words, the Problem statement, the
  code and every link, name and number stay as they were.
- A review of the rewrite for inconsistency (2026-11-28): one phrase, "a form
  the plugin reads (Table 1)", for the ID forms, the legacy ones included;
  one phrase, "a fault in how the plugin runs", for a finding that breaks no
  rule, with the two Terms rows nobody used dropped; "a fix" and "the fixes"
  where "the work" meant this document's fixes; and the Scope's eight
  findings, which also destroy no data.
- A review of this document against the current code, csi-test v5.6.0, the
  sidecars' code and the recordings (2026-11-28): the provisioner's default
  of 10 s, from external-provisioner v2.1.2,
  `cmd/csi-provisioner/csi-provisioner.go:70`; the two further cases of a
  snapshot descriptor without a name; the runs behind Table 14; csi-sanity's
  cleanup calls of ControllerUnpublishVolume, csi-test v5.6.0,
  `pkg/sanity/resources.go`; the request log line, written only after a
  reply; the branch `helm`, which once wrote `s_`; corrected line
  references; and what the review could not settle, put as
  [questions 31 to 41](#tactical-concerns) on the user's request.
- jdss-rest-api-spec at `9537146`, the TypeSpec of
  `POST pools/<pool>/volumes/<volume>/snapshots` in
  `empirical/jdss1/v4/typespec/` (read 2026-11-28, read only): a snapshot is
  refused when `<pool>/<zvol>@<name>` has more than 255 characters, which
  closes
  [gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit).
- A check of this document against the current code, the logs of cycle
  `20261123-231354` and the documents it cites (2026-11-25): corrected line
  references; more detail in the findings on snapshot IDs and names,
  ListVolumes, the lock, the logout, the setup errors and the dead code;
  [risk 11](#risks); and [question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes).
- external-attacher v3.1.0, `pkg/controller/csi_handler.go` and `pkg/attacher/attacher.go` (read 2026-11-25): what the attacher does when a detach fails, [question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok).
- csi-test v5.6.0, `pkg/sanity/controller.go`, `util.go`, `sanity.go` and `resources.go`, and `cmd/csi-sanity/main.go` (read 2026-11-28), on the user's request: the node IDs csi-sanity sends to ControllerPublishVolume, and that a check of their form cannot tell the made-up one from a node name, [question 20](#20-td_plugin_ctrl_publish_node_not_checked).
- csi-test v5.6.0, `pkg/sanity/node.go` (read 2026-11-26): the node lifecycle tests stage a volume on a real target, through ControllerPublishVolume (`:103`, `:121`).
- csi-test v5.6.0, `pkg/sanity/controller.go` (read 2026-11-25): what csi-sanity expects of an ID it made up (`:518`, `:561`, `:722`, `:823`, `:1018`, `:1070`, `:1308`) and of a missing field (`:756`, `:768`, `:931`, `:1346`), questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) and [25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok); and of a snapshot name taken on another volume (`:1388`), [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok).
- A review of this document against the code, csi-test v5.6.0, the CSI
  specification and the results of cycle `20261123-231354` (2026-11-25):
  [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok)
  with its rule and [risk 12](#risks); and the snapshot IDs of
  [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument).
  Both showed up in tests of controller B that ran only after the crash.
- The user (2026-11-24, earlier): the problem of this document, the iSCSI
  plugin's operational compliance. The plugin is not integrated with the REST
  module, and it may be out of date against the latest CSI protocol.
- Live csi-sanity cycles `20261123-110200` on `5961a80` and `20261123-231354`
  on `03fc012`, kub-testing (2026-11-23): Table 2 and the findings that cite
  them.
- `review/2026-11-24-master-review-and-live-cycles.md` (2026-11-24): the open
  defects of the current code. The file holds the findings of the review of
  the branch `rest-api-v4` (2026-11-23).
- `review/2026-11-07-code-review.md` (2026-11-07) and
  `review/2026-10-02-code-review.md` (2026-10-02): the node and CSI-behaviour
  findings.
- `docs/design/0003-controller-crash-fixes-design.md` (written 2026-10-28,
  deferred 2026-11-02): the earlier document, which this one reworks.
- The CSI specification, `spec.md` of v1.9.0 from the Go module cache and of
  v1.14.0 from `csi-spec`, a clone of its repository at that tag, named `kub-spec` until 2026-12-09 (read
  2026-11-24): What "compliant" means, Table 4 and questions [6](#6-td_plugin_node_id_is_kubernetes_node_name) and [20](#20-td_plugin_ctrl_publish_node_not_checked).
- The CSI releases, from the Go module proxy and the
  [release notes](https://github.com/container-storage-interface/spec/releases)
  (read 2026-11-24): v1.9.0 on 2023-08-14, v1.10.0 on 2024-06-28, v1.11.0 on
  2024-10-22, v1.12.0 on 2025-10-08, v1.13.0 on 2026-07-22 and v1.14.0 on
  2026-11-05.
- The sidecar pages of the [Kubernetes CSI documentation](https://kubernetes-csi.github.io/docs/)
  and the [changelogs of external-snapshotter](https://github.com/kubernetes-csi/external-snapshotter/tree/master/CHANGELOG)
  (read 2026-11-24): Table 5 and [question 19](#19-td_plugin_shipped_sidecars_kept); and its page on
  [functional testing](https://kubernetes-csi.github.io/docs/functional-testing.html)
  (read 2026-11-24): [question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation).
- The READMEs of [external-attacher](https://github.com/kubernetes-csi/external-attacher)
  and [external-provisioner](https://github.com/kubernetes-csi/external-provisioner)
  at master, v3.1.0 and v2.1.2 (read 2026-11-24): a default `--timeout` of
  15 s, and a retry with backoff after a timeout.
- The README of [csi-driver-host-path](https://github.com/kubernetes-csi/csi-driver-host-path)
  (read 2026-11-24): the rewrite option.
- The repository [csi-lib-iscsi](https://github.com/kubernetes-csi/csi-lib-iscsi)
  and the `go.mod` of [csi-driver-iscsi](https://github.com/kubernetes-csi/csi-driver-iscsi)
  (read 2026-11-24): [question 14](#14-td_plugin_node_iscsi_code_kept).
- The doc comment of `Transport` in Go's
  [`net/http`](https://pkg.go.dev/net/http#Transport) (read 2026-11-24): after
  a network error on a reused connection, Go's client sends a request again
  only when it is idempotent in Go's sense. That means a GET, HEAD, OPTIONS or
  TRACE, or a request with an idempotency key. A DELETE and a POST are not.
- The request times of the appliance, from the hurl recordings of JovianDSS 1
  on API v4 in `jdss-rest-api-spec` (read 2026-11-24): Table 14.

## Appendix
[Appendix](#appendix)

### Code segments
[Code_segments](#code-segments)

The code of four parts of the work, where an exact rule or the order of the
steps decides what a caller gets. Each is written in Go and names the file it
goes into. Names that the current code does not have are proposals, and none
of this code is compiled yet. An implementation keeps the rules and the order
of the steps.

**A name from a CSI name**
([impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format)). In
the new file `pkg/common/names.go`, one function builds the name on the appliance of a volume or a
snapshot, and one reads it back. The read tells three cases apart: a name the
plugin reads, a name it cannot have made, and a name with a prefix it reads
whose rest does not fit.

```go
package common

// The longest names the plugin gives. A volume's name is its CSI ID, which
// CSI holds to 128 bytes. A snapshot's name of 113 fits under a volume's
// name of 128 in a pool whose name has 12: 12+1+128+1+113 = 255.
const (
	MaxVolumeName   = 128
	MaxSnapshotName = 113
	MaxReadName     = 128 // no name the plugin reads is longer
)

// PlainName takes ASCII letters and digits, _ and -, as JovianDSS takes
// them. NotPlain is the Proxmox plugin's [^A-Za-z0-9_-].
var (
	PlainName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	NotPlain  = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	HashName  = regexp.MustCompile(`^[0-9A-F]{64}$`)

	ErrNotOurs = errors.New("the plugin cannot have made this name")
	ErrBadForm = errors.New("the name does not fit the form of its prefix")
)

// ApplianceName gives the name on the appliance of a CSI name. kind is "v"
// for a volume and "s" for a snapshot. limit is the longest name of that
// kind. csiName is not empty: each call refuses an empty name before it
// builds one, since "vh__" would read back as no name.
func ApplianceName(kind, csiName string, limit int) string {
	n := kind + "_" + csiName
	if !PlainName.MatchString(csiName) {
		n = kind + "h_" + NotPlain.ReplaceAllString(csiName, "_") + "_" + JBase32FromStr(csiName)
	}
	if len(n) > limit {
		n = fmt.Sprintf("%ss_%X", kind, sha256.Sum256([]byte(csiName)))
	}
	return n
}

// CSINameOf reads a name on the appliance back. known is false for a hash
// form, which holds no CSI name.
func CSINameOf(kind, n string) (csiName string, known bool, err error) {
	var rest, form string
	switch {
	case strings.HasPrefix(n, kind+"_"):
		rest, form = n[len(kind)+1:], "plain"
	case strings.HasPrefix(n, kind+"h_"):
		rest, form = n[len(kind)+2:], "sanitized"
	case strings.HasPrefix(n, kind+"s_"):
		rest, form = n[len(kind)+2:], "hash"
	default:
		return "", false, ErrNotOurs
	}
	if len(n) > MaxReadName {
		return "", false, ErrBadForm
	}
	switch form {
	case "plain":
		if !PlainName.MatchString(rest) {
			return "", false, ErrBadForm
		}
		return rest, true, nil
	case "sanitized":
		// the sanitized name may hold underscores: the base32 is the
		// part behind the last one. It must be the one the name gives,
		// so = in place of -, line breaks and trailing bits are refused,
		// and no two names read as one CSI name
		i := strings.LastIndex(rest, "_")
		if i < 1 {
			return "", false, ErrBadForm
		}
		name, derr := JBase32ToStr(rest[i+1:])
		if derr != nil || name == "" || PlainName.MatchString(name) ||
			JBase32FromStr(name) != rest[i+1:] ||
			NotPlain.ReplaceAllString(name, "_") != rest[:i] {
			return "", false, ErrBadForm
		}
		return name, true, nil
	default:
		if !HashName.MatchString(rest) {
			return "", false, ErrBadForm
		}
		return "", false, nil
	}
}
```

**An ID from a request**
([impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order)). A volume's ID and
a snapshot's ID are their names on the appliance, so one function reads
both. It goes into the new file `pkg/driver/ids.go`, and reads a name with
`CSINameOf` of `pkg/common/names.go`. Its states are exported, because the
controller reads them. Each call turns the state it gets into its own
answer.

```go
type IDState int

const (
	IDOK      IDState = iota // the plugin reads this ID
	IDMissing                // the field is empty: InvalidArgument
	IDNotOurs                // the plugin cannot have made it: the answer for a missing object
	IDBadForm                // a prefix the plugin reads, a rest that does not fit: InvalidArgument
)

// readID reads the volume ID ("v") or the snapshot ID ("s") of a request.
func readID(kind, id string) (csiName string, known bool, st IDState) {
	if id == "" {
		return "", false, IDMissing
	}
	csiName, known, err := jcom.CSINameOf(kind, id)
	switch err {
	case nil:
		return csiName, known, IDOK
	case jcom.ErrNotOurs:
		return "", false, IDNotOurs
	default:
		return "", false, IDBadForm
	}
}
```

**A snapshot from its ID**
([impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool); [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name), for the IDs of a list).
The IDs of a snapshot and their reading go into `pkg/driver/ids.go`, beside
`readID`, and are exported, because the controller calls them. `FindSnapshot`
goes into the iSCSI driver, `pkg/driver/iscsi_driver.go`. `SearchSnapshots` is the new call of
[impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name). Its `search` is a
case-insensitive pattern matched anywhere in a name, and an empty one gives
every snapshot of the pool (jdss-rest-api-spec,
`empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp`). A name
that ZFS takes holds no character that breaks such a pattern: `.` matches
more, and the test of the caller drops what does not fit. The NFS
driver has the same `FindSnapshot` with `SnapshotParentNASVolume`.

```go
// In pkg/driver/ids.go.

// MaxID is the longest ID that CSI takes: 128 bytes.
const MaxID = 128

// SnapshotID gives the ID of the snapshot name on the volume volume. A
// snapshot that the plugin names, on a volume that it names, has its name as
// its ID (question 49). Any other has <volume>@<name>, ZFS's own notation,
// which neither name can hold, or sx_ and the SHA-256 of that when it is
// longer than CSI allows (question 115).
func SnapshotID(volume, name string) string {
	_, _, verr := jcom.CSINameOf("v", volume)
	_, _, serr := jcom.CSINameOf("s", name)
	if verr == nil && serr == nil {
		return name
	}
	id := volume + "@" + name
	if len(id) > MaxID {
		id = fmt.Sprintf("sx_%X", sha256.Sum256([]byte(id)))
	}
	return id
}

// SourceVolumeID gives the source volume ID of a listed snapshot: the name
// of its volume, or vx_ and the SHA-256 of the name when the name is longer
// than CSI allows or has that form itself.
func SourceVolumeID(volume string) string {
	if len(volume) <= MaxID && !isHashID("vx_", volume) {
		return volume
	}
	return fmt.Sprintf("vx_%X", sha256.Sum256([]byte(volume)))
}

func isHashID(prefix, id string) bool {
	return strings.HasPrefix(id, prefix) && jcom.HashName.MatchString(id[len(prefix):])
}

// zfsName says whether a part of an ID can be the name of a volume or of a
// snapshot: not empty, without / and @, and neither . nor .., which the
// REST module refuses.
func zfsName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/@")
}

// ReadSnapshotID reads a snapshot ID of a request. search is what to search
// the pool for: the ID itself in the name form, the snapshot's part of an
// @ ID, and nothing for sx_, which reads every snapshot of the pool. An ID
// that SnapshotID would not give is one the plugin cannot have made, so
// that one snapshot has one ID.
func ReadSnapshotID(id string) (search string, st IDState) {
	if id == "" {
		return "", IDMissing
	}
	if volume, name, ok := strings.Cut(id, "@"); ok {
		if !zfsName(volume) || !zfsName(name) || SnapshotID(volume, name) != id {
			return "", IDNotOurs
		}
		return name, IDOK
	}
	if strings.HasPrefix(id, "sx_") {
		if !isHashID("sx_", id) {
			return "", IDBadForm
		}
		return "", IDOK
	}
	if _, _, st = readID("s", id); st != IDOK {
		return "", st
	}
	return id, IDOK
}

// ReadSourceVolumeID reads the source volume ID of ListSnapshots, which
// lists the snapshots of every volume: the name of any volume, or vx_ and a
// hash. ok is false for an ID that no listed snapshot has, and the list is
// then empty.
func ReadSourceVolumeID(id string) (volume string, hashed, ok bool) {
	if isHashID("vx_", id) {
		return "", true, true
	}
	if !zfsName(id) || SourceVolumeID(id) != id {
		return "", false, false
	}
	return id, false, true
}

// SnapshotByID finds the snapshot whose ID is id, read by ReadSnapshotID,
// with one search of the pool. The entry names its volume in Parent.Name.
func SnapshotByID(ctx context.Context, d CSIDriver, pool, id string) (*jrest.ResourceSnapshotShort, bool, jrest.RestError) {
	search, _ := ReadSnapshotID(id)
	return d.FindSnapshot(ctx, pool, search, func(volume, name string) bool {
		return SnapshotID(volume, name) == id
	})
}

// VolumeOfSourceID finds the name of the volume whose source volume ID is
// the hash form id, among the volumes of the pool's snapshots: only a
// listed snapshot hands out such an ID.
func VolumeOfSourceID(ctx context.Context, d CSIDriver, pool, id string) (string, bool, jrest.RestError) {
	s, found, err := d.FindSnapshot(ctx, pool, "", func(volume, _ string) bool {
		return SourceVolumeID(volume) == id
	})
	if err != nil || !found {
		return "", false, err
	}
	return s.Parent.Name, true, nil
}

// In pkg/driver/iscsi_driver.go.

// FindSnapshot returns the first snapshot of a zvol in the pool, among those
// whose name matches search, for which match holds; an empty search reads
// every snapshot of the pool. It is a method of the driver's interface, so
// the controller can call it. The entry names the snapshot's volume in
// Parent.Name. found is false when no snapshot of a zvol fits.
func (d *CSIISCSiDriver) FindSnapshot(ctx context.Context, pool, search string, match func(volume, name string) bool) (snap *jrest.ResourceSnapshotShort, found bool, err jrest.RestError) {
	ents, err := d.re.SearchSnapshots(ctx, pool, search) // search=<search>, per_page=0
	if err != nil {
		return nil, false, err
	}
	for i := range ents {
		// the search ignores case and matches anywhere in a name, and the
		// list holds the snapshots of NAS volumes as well
		if ents[i].Parent.Type != jrest.SnapshotParentVolume || !match(ents[i].Parent.Name, ents[i].Name) {
			continue
		}
		return &ents[i], true, nil
	}
	return nil, false, nil
}
```

**The node of a publish**
([impl_plugin_ctrl_publish_looks_its_node_up](#impl_plugin_ctrl_publish_looks_its_node_up)). The new file
`pkg/controller/nodes.go`, and the check in ControllerPublishVolume. The
lookup uses the context of the request, and keeps no cache.

```go
// nodeLookup tells whether a Kubernetes Node of the given name exists. A
// name that cannot be a node name is reported as not existing.
type nodeLookup interface {
	nodeExists(ctx context.Context, name string) (bool, error)
}

type kubeNodes struct {
	client kubernetes.Interface
}

func (k *kubeNodes) nodeExists(ctx context.Context, name string) (bool, error) {
	if len(validation.IsDNS1123Subdomain(name)) > 0 {
		return false, nil
	}
	_, err := k.client.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
	switch {
	case err == nil:
		return true, nil
	case apierrors.IsNotFound(err):
		return false, nil
	default:
		return false, err
	}
}

// newKubeNodes returns nil, nil outside a Kubernetes cluster.
func newKubeNodes() (nodeLookup, error) {
	cfg, err := rest.InClusterConfig()
	if errors.Is(err, rest.ErrNotInCluster) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &kubeNodes{client: client}, nil
}

// in ControllerPublishVolume, before cp.d.PublishVolume
if cp.nodes != nil {
	exists, err := cp.nodes.nodeExists(ctx, req.GetNodeId())
	switch {
	case apierrors.IsForbidden(err):
		return nil, status.Errorf(codes.Unavailable,
			"node %q not checked: the controller's service account needs get on nodes: %s", req.GetNodeId(), err)
	case err != nil:
		return nil, status.Errorf(codes.Unavailable, "node %q not checked: %s", req.GetNodeId(), err)
	case !exists:
		return nil, status.Errorf(codes.NotFound, "node %q not found", req.GetNodeId())
	}
}
```

**The diffs of the items.** Each item of What changes has a diff below, in the order of What changes. The two items without one are the leftovers, whose diffs are under [Dead code](#dead-code), and the documents. A diff shows the code its item describes, so that a reviewer sees the planned work. Each is made against `03fc012` alone and applies there with `git apply`. So it holds its own item and not the items before it: a diff of stage 4 still reads today's names. The diffs of one stage touch the same functions, and are merged in order when they are applied one after another. The line above a diff names what it calls from another item, and what it leaves out. No diff has been formatted with `gofmt`. Two diffs of stage 6 change a unit test that their item breaks, and add a case to it. Other diffs break a test that their note names, and the implementing agent changes it in the same commit. The other unit tests are the implementing agent's ([Testing](#testing)). A merge of the diffs of 2026-11-29 in the order of What changes built for stages 2 to 6, and `go vet` reported nothing new (`review/2026-11-29-adr-0003-readiness-review-2.md`). A merge of the diffs as they stood at 15:18 on 2026-11-30 built with Go 1.26.10 once `ControllerPlugin` had the field `blockSize`, which the size diff's note leaves to its item; `go vet` reported only two older reports in `pkg/node/targetapi.go`, and the tests that failed are ones the notes name (`review/2026-11-30-adr-0003-readiness-review-6.md`). Since then a constant of the size diff and two comments of the stage diff changed. `gofmt` removes an empty line that the merge leaves in `pkg/driver/snapid.go`, and aligns the comments of the size diff's constants. Merged in that order on 2026-11-30, 37 apply, 3 merge cleanly and 15 conflict; `review/2026-11-30-adr-0003-readiness-review-3.md` lists them.

**[impl_plugin_driver_delete_snapshot_checks_error_before_its_code](#impl_plugin_driver_delete_snapshot_checks_error_before_its_code)**, stage 1.

```diff
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -516,4 +516,9 @@ func (d *CSIISCSiDriver) DeleteSnapshot(ctx context.Context, pool string, ld Lun
 
 	err := d.re.DeleteSnapshot(ctx, pool, ld.VDS(), sd.SDS(), deldata)
+	if err == nil {
+		// the snapshot is gone: a successful delete returns no error,
+		// and there is no code to read
+		return nil
+	}
 
 	var dvols []string
```

**[impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in)**, stage 1. The commands still run without the call's context, which [impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call) adds. Its helper `iscsiadm` keeps the exit status of a command in its error, which the stage and the unstage of stage 5 read through `iscsiadmExitCode`. The diff does not hold the check of a mount at the staging path that [question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage) adds to the item, nor the unmount of a stale mount of [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device), nor the pass of a corrupted staging path by `PathExists`, and the implementation follows the item.

```diff
--- a/pkg/node/iscsi_stage.go
+++ b/pkg/node/iscsi_stage.go
@@ -19,4 +19,5 @@ package node
 
 import (
+	"errors"
 	"fmt"
 	"os/exec"
@@ -34,5 +35,6 @@ import (
 )
 
-// StageVolume discovers iscsi target and attachs it
+// ISCSiStageVolume logs in to the iSCSI target and mounts its device at the
+// staging path. It answers success only when the device is mounted.
 func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error {
 	// Scan for targets
@@ -79,19 +81,15 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 	}
 
+	// lastErr is the last command that failed, with its output. The stage
+	// answers it when no address of the target logs in.
+	var lastErr error
+
 	for _, addr := range addrs {
 
 		fullPortal := addr + ":" + port
 
-		_, err := exec.Command("iscsiadm", "-m", "discovery", "-p", fullPortal, "-t", iqn, "-o", "new").Output()
-		if err != nil {
-			l.Warnf("Unable to discover target record for target  %s error: %s", iqn, err.Error())
-			continue
-			// msg := fmt.Sprintf("Unable to discover target record for target  %s error: %s", iqn, err.Error())
-			// return errors.New(msg)
-		}
-
-		_, err = exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "new").Output()
-		if err != nil {
-			l.Warnf("Unable to create target record for target  %s error: %s", iqn, err.Error())
+		if _, err := iscsiadm("-m", "node", "-p", fullPortal, "-T", iqn, "-o", "new"); err != nil {
+			l.Warnf("Unable to create target record for target %s: %s", iqn, err.Error())
+			lastErr = err
 			continue
 			// msg := fmt.Sprintf("Unable to create target record for target  %s error: %s", iqn, err.Error())
@@ -99,9 +97,9 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 		}
 
-		out, err := exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--login").Output()
-		if err != nil {
+		if _, err := iscsiadm("-m", "node", "-p", fullPortal, "-T", iqn, "--login"); err != nil {
 			// t.ClearChapCred()
-			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete").Run()
-			l.Warnf("Unable to togin into target %s error: %s (%v)", iqn, out, err.Error())
+			iscsiadm("-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete")
+			l.Warnf("Unable to log in to target %s: %s", iqn, err.Error())
+			lastErr = err
 			continue
 			// msg := fmt.Sprintf("Unable to togin into target %s error: %s (%v)", iqn, out, err.Error())
@@ -110,7 +108,7 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 
 		devicePath := strings.Join([]string{deviceIPPath, fullPortal, "iscsi", iqn, "lun", lun}, "-")
-		if err = FormatMountVolume(ctx, *req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath()); err != nil {
-			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--logout").Run()
-			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete").Run()
+		if err := FormatMountVolume(ctx, *req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath()); err != nil {
+			iscsiadm("-m", "node", "-p", fullPortal, "-T", iqn, "--logout")
+			iscsiadm("-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete")
 			msg := fmt.Sprintf("Failure in disk attaching procedure, err %s", err.Error())
 			l.Error(msg)
@@ -120,5 +118,31 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 	}
 
-	return nil
+	// No address logged in: nothing is mounted at the staging path, so the
+	// stage must not answer success.
+	msg := fmt.Sprintf("No address of target %s logged in, last failure: %s", iqn, lastErr.Error())
+	l.Error(msg)
+	return status.Error(codes.Internal, msg)
+}
+
+// iscsiadm runs iscsiadm with args, and returns what it printed. Its error
+// names the command, wraps the error of the run, so that iscsiadmExitCode
+// finds the exit status, and holds what the command printed. An iscsiadm that
+// cannot be run at all fails the same way.
+func iscsiadm(args ...string) ([]byte, error) {
+	out, err := exec.Command("iscsiadm", args...).CombinedOutput()
+	if err != nil {
+		return out, fmt.Errorf("iscsiadm %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
+	}
+	return out, nil
+}
+
+// iscsiadmExitCode returns the exit status in an error of iscsiadm, and -1
+// when the error holds none, as when iscsiadm could not be run.
+func iscsiadmExitCode(err error) int {
+	var exitErr *exec.ExitError
+	if errors.As(err, &exitErr) {
+		return exitErr.ExitCode()
+	}
+	return -1
 }
 
```

**[impl_plugin_node_publish_checks_before_it_makes_the_target_path](#impl_plugin_node_publish_checks_before_it_makes_the_target_path)**, stage 1. A publish that fails removes the target path only when this call made it, and only its last directory.

```diff
--- a/pkg/node/nodeplugin.go
+++ b/pkg/node/nodeplugin.go
@@ -181,4 +181,20 @@ func (np *NodePlugin) NodePublishVolume(
 	l.Debugf("Node Publish Volume %s", req.GetVolumeId())
 
+	// Check the request before anything is made on the node. The capability
+	// comes before the staging path: a request without a capability may
+	// carry no staging path either, and answers InvalidArgument.
+	if len(req.GetVolumeId()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
+	}
+	if len(req.GetTargetPath()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Target path missing in request")
+	}
+	if req.GetVolumeCapability() == nil {
+		return nil, status.Error(codes.InvalidArgument, "Volume capability missing in request")
+	}
+	if len(req.GetStagingTargetPath()) == 0 {
+		return nil, status.Error(codes.FailedPrecondition, "Staging target path not set")
+	}
+
 	var msg string
 	var err error
@@ -192,4 +208,5 @@ func (np *NodePlugin) NodePublishVolume(
 
 	// Some activity are taking place with target staging path
+	created := false
 	if exists == false {
 		l.Debugf("Target path do not exists, creating")
@@ -198,7 +215,14 @@ func (np *NodePlugin) NodePublishVolume(
 			return nil, status.Error(codes.Internal, msg)
 		}
+		created = true
 	}
 
 	if err := np.PublishVolume(ctx, req); err != nil {
+		// A failed publish leaves no directory that this call made.
+		if created {
+			if rErr := os.Remove(req.GetTargetPath()); rErr != nil {
+				l.Warnf("Unable to remove target path %s: %s", req.GetTargetPath(), rErr.Error())
+			}
+		}
 		return nil, err
 	}
```

**[impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format)**, stage 3. The code of the segment goes into the new file `pkg/common/names.go`, with its names exported, so that the driver calls it from another package. `PlainName` takes ASCII letters and digits, `_` and `-` ([question 80](#80-td_plugin_driver_plain_name_ascii_only)). The snapshot ID keeps today's form here, and the next diff changes it. `CSINameOf` checks that the base32 of a sanitized name encodes back to the same text ([question 86](#86-td_plugin_driver_sanitized_name_read_only_with_its_exact_base32)). The diff breaks tests that expect today's forms, which the implementing agent changes in the same commit: `pkg/driver/lunid_test.go:16-20`, `:121-125`; `pkg/driver/lists_test.go`, which uses `vp_` and `sp_` throughout; `pkg/driver/delete_test.go:40`, `:299`, and `TestIsIntermediate` (`:389`), whose inputs are not names of the new format; and `pkg/controller/lists_test.go:110-170`, whose cases send `vp_a`, which this commit no longer reads. The diff also sets the static volume of the three examples `pv-test.yaml` to `v_pv-test`.

```diff
--- a/deploy/dev/pv-test.yaml
+++ b/deploy/dev/pv-test.yaml
@@ -15,5 +15,5 @@ spec:
   csi:
     driver: iscsi.csi.joviandss.open-e.com
-    volumeHandle: vp_pv-test # This must be unique.
+    volumeHandle: v_pv-test # This must be unique.
     fsType: ext3
     readOnly: false
--- a/deploy/example/nfs/pv-test.yaml
+++ b/deploy/example/nfs/pv-test.yaml
@@ -15,4 +15,4 @@ spec:
   csi:
     driver: nfs.csi.joviandss.open-e.com
-    volumeHandle: vp_pv-test
+    volumeHandle: v_pv-test
     readOnly: false
--- a/deploy/example/pv-test.yaml
+++ b/deploy/example/pv-test.yaml
@@ -15,5 +15,5 @@ spec:
   csi:
     driver: iscsi.csi.joviandss.open-e.com
-    volumeHandle: vp_pv-test # This must be unique.
+    volumeHandle: v_pv-test # This must be unique.
     fsType: ext3
     readOnly: false
new file mode 100644
--- /dev/null
+++ b/pkg/common/names.go
@@ -0,0 +1,97 @@
+package common
+
+import (
+	"crypto/sha256"
+	"errors"
+	"fmt"
+	"regexp"
+	"strings"
+)
+
+// The names of volumes and snapshots on JovianDSS, in the format of the
+// JovianDSS plugin for Proxmox: v_<name> or s_<name> for a CSI name of
+// letters, digits, _ and -; vh_ or sh_, the sanitized name, _ and the base32
+// of the name for any other; vs_ or ss_ and the SHA-256 of the name for one
+// that would be too long. The NFS build shares this code.
+
+// The longest names the plugin gives. A volume's name is its CSI ID, which
+// CSI holds to 128 bytes. A snapshot's name of 113 fits under a volume's
+// name of 128 in a pool whose name has 12: 12+1+128+1+113 = 255.
+const (
+	MaxVolumeName   = 128
+	MaxSnapshotName = 113
+	MaxReadName     = 128 // no name the plugin reads is longer
+)
+
+// PlainName matches a CSI name that a name on the appliance holds as it is:
+// ASCII letters and digits, _ and -, as JovianDSS takes them. NotPlain
+// matches a character that the sanitized form writes as _, as the Proxmox
+// plugin's [^A-Za-z0-9_-] does. HashName matches the rest of a hash form.
+var (
+	PlainName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
+	NotPlain  = regexp.MustCompile(`[^A-Za-z0-9_-]`)
+	HashName  = regexp.MustCompile(`^[0-9A-F]{64}$`)
+
+	ErrNotOurs = errors.New("the plugin cannot have made this name")
+	ErrBadForm = errors.New("the name does not fit the form of its prefix")
+)
+
+// ApplianceName gives the name on the appliance of a CSI name. kind is "v"
+// for a volume and "s" for a snapshot. limit is the longest name of that
+// kind.
+func ApplianceName(kind, csiName string, limit int) string {
+	n := kind + "_" + csiName
+	if !PlainName.MatchString(csiName) {
+		n = kind + "h_" + NotPlain.ReplaceAllString(csiName, "_") + "_" + JBase32FromStr(csiName)
+	}
+	if len(n) > limit {
+		n = fmt.Sprintf("%ss_%X", kind, sha256.Sum256([]byte(csiName)))
+	}
+	return n
+}
+
+// CSINameOf reads a name on the appliance back. known is false for a hash
+// form, which holds no CSI name.
+func CSINameOf(kind, n string) (csiName string, known bool, err error) {
+	var rest, form string
+	switch {
+	case strings.HasPrefix(n, kind+"_"):
+		rest, form = n[len(kind)+1:], "plain"
+	case strings.HasPrefix(n, kind+"h_"):
+		rest, form = n[len(kind)+2:], "sanitized"
+	case strings.HasPrefix(n, kind+"s_"):
+		rest, form = n[len(kind)+2:], "hash"
+	default:
+		return "", false, ErrNotOurs
+	}
+	if len(n) > MaxReadName {
+		return "", false, ErrBadForm
+	}
+	switch form {
+	case "plain":
+		if !PlainName.MatchString(rest) {
+			return "", false, ErrBadForm
+		}
+		return rest, true, nil
+	case "sanitized":
+		// the sanitized name may hold underscores: the base32 is the
+		// part behind the last one. It must be the one the name gives,
+		// so = in place of -, line breaks and trailing bits are refused
+		i := strings.LastIndex(rest, "_")
+		if i < 1 {
+			return "", false, ErrBadForm
+		}
+		name, derr := JBase32ToStr(rest[i+1:])
+		if derr != nil || name == "" || PlainName.MatchString(name) ||
+			JBase32FromStr(name) != rest[i+1:] ||
+			NotPlain.ReplaceAllString(name, "_") != rest[:i] {
+			return "", false, ErrBadForm
+		}
+		return name, true, nil
+	default:
+		if !HashName.MatchString(rest) {
+			return "", false, ErrBadForm
+		}
+		return "", false, nil
+	}
+}
--- a/pkg/driver/lunid.go
+++ b/pkg/driver/lunid.go
@@ -2,9 +2,7 @@ package driver
 
 import (
-	"crypto/sha256"
 	"fmt"
 	"regexp"
 	"strconv"
-	"strings"
 
 	"google.golang.org/grpc/codes"
@@ -54,40 +52,12 @@ type VolumeDesc struct {
 }
 
+// NewVolumeDescFromName gives a new volume its name on the appliance. The
+// name is also the volume's CSI ID, so it has at most jcom.MaxVolumeName
+// characters, the 128 bytes CSI allows for an ID.
 func NewVolumeDescFromName(name string) (*VolumeDesc, error) {
-
-	// Get universal volume ID
-	var vid VolumeDesc
-
 	if len(name) == 0 {
 		return nil, status.Error(codes.InvalidArgument, "Name missing in request")
 	}
-
-	// The name on the appliance is also the CSI ID of the volume, and CSI
-	// limits a string field to 128 bytes: with the three characters of the
-	// prefix, a name of at most maxGeneratedName bytes fits, in its plain
-	// form or in its base32 form. A longer one takes the hash form, which is
-	// 67 characters. 128 is also within the 131 the appliance takes.
-	if len(name) <= maxGeneratedName {
-		if allowedSymbolsRegexp.MatchString(name) {
-			vid.vds = "vp_" + name
-			vid.idFormat = "vp"
-		} else if bname := jcom.JBase32FromStr(name); len(bname) <= maxGeneratedName {
-			vid.vds = "vb_" + bname
-			vid.idFormat = "vb"
-		} else {
-			preID := []byte(name)
-			rawID := sha256.Sum256(preID)
-			vid.vds = fmt.Sprintf("vs_%X", rawID)
-			vid.idFormat = "vs"
-		}
-	} else {
-		preID := []byte(name)
-		rawID := sha256.Sum256(preID)
-		vid.vds = fmt.Sprintf("vs_%X", rawID)
-		vid.idFormat = "vs"
-	}
-
-	vid.name = name
-	return &vid, nil
+	return &VolumeDesc{name: name, vds: jcom.ApplianceName("v", name, jcom.MaxVolumeName)}, nil
 }
 
@@ -110,42 +80,13 @@ func IsVDS(vds string) bool {
 }
 
+// NewVolumeDescFromVDS reads the name of a volume on the appliance: v_, vh_
+// or vs_, of at most jcom.MaxReadName characters. A hash form gives no CSI name,
+// and Name then returns the name on the appliance.
 func NewVolumeDescFromVDS(vds string) (*VolumeDesc, error) {
-
-	// Get universal volume ID
-	var vd VolumeDesc
-
-	parts := strings.Split(vds, "_")
-	if len(parts) < 2 {
-		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("Volume descriptor have bad format %s", vds))
-	}
-
-	vd.vds = vds
-
-	switch parts[0] {
-	// Volume name in plain form
-	case "vp":
-		vd.idFormat = "vp"
-		vd.name = strings.Join(parts[1:], "")
-	// Volume name in form of base52
-	case "vb":
-		if name, err := jcom.JBase32ToStr(strings.Join(parts[1:], "")); err != nil {
-			return nil, err
-		} else {
-			vd.name = name
-		}
-		vd.idFormat = "vb"
-	// Volume name, by default in sha512 hash
-	case "v":
-		vd.name = ""
-		vd.idFormat = "v"
-	// Volume name in form of sha512 hash
-	case "vs":
-		vd.name = ""
-		vd.idFormat = "vs"
-	default:
-		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("Unable to identify type of volume naming %s", vds))
+	name, _, err := jcom.CSINameOf("v", vds)
+	if err != nil {
+		return nil, status.Errorf(codes.InvalidArgument, "Volume name %q is not read: %s", vds, err.Error())
 	}
-
-	return &vd, nil
+	return &VolumeDesc{name: name, vds: vds}, nil
 }
 
@@ -166,8 +107,5 @@ func NewVolumeDescFromCSIID(csiid string) (*VolumeDesc, error) {
 // on the appliance. It refuses any other character, and a name of more than
 // 132; 131 keeps one character of margin.
-const (
-	maxApplianceName = 131
-	maxGeneratedName = 125 // the CSI name, or its base32 form, behind a prefix of three
-)
+const maxApplianceName = 131
 
 var applianceNameRegexp = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
--- a/pkg/driver/snapid.go
+++ b/pkg/driver/snapid.go
@@ -2,5 +2,4 @@ package driver
 
 import (
-	"crypto/sha256"
 	"encoding/base64"
 	"fmt"
@@ -34,24 +33,7 @@ func NewSnapshotDescFromName(lid LunDesc, name string) *SnapshotDesc {
 	sd.ld = lid
 	sd.name = name
-
-	if len(name) <= 240 {
-		if allowedSymbolsRegexp.MatchString(name) && len(name) < 240 {
-			sd.sds = "sp_" + name
-			sd.idFormat = "sp"
-		} else if bname := jcom.JBase32FromStr(name); len(bname) <= 240 {
-			sd.sds = "sb_" + bname
-			sd.idFormat = "sb"
-		} else {
-			preID := []byte(name)
-			rawID := sha256.Sum256(preID)
-			sd.sds = fmt.Sprintf("ss_%X", rawID)
-			sd.idFormat = "ss"
-		}
-	} else {
-		preID := []byte(name)
-		rawID := sha256.Sum256(preID)
-		sd.sds = fmt.Sprintf("ss_%X", rawID)
-		sd.idFormat = "ss"
-	}
+	// the form depends on the CSI name alone: one CSI name gives one name
+	// on the appliance, on every volume
+	sd.sds = jcom.ApplianceName("s", name, jcom.MaxSnapshotName)
 	// TODO: reconsider using base64
 	sd.csiID = fmt.Sprintf("%s_%s",
@@ -61,38 +43,13 @@ func NewSnapshotDescFromName(lid LunDesc, name string) *SnapshotDesc {
 }
 
-// parseSDS take sds string as
+// parseSDS reads the name of a snapshot on the appliance: s_, sh_ or ss_,
+// of at most jcom.MaxReadName characters. A hash form gives no CSI name.
 func (sd *SnapshotDesc) parseSDS(sds string) error {
-	parts := strings.Split(sds, "_")
-
-	if len(parts) < 2 {
-		return status.Error(codes.InvalidArgument, fmt.Sprintf("Snapshot descriptor have bad format %s", sds))
+	name, _, err := jcom.CSINameOf("s", sds)
+	if err != nil {
+		return status.Errorf(codes.InvalidArgument, "Snapshot name %q is not read: %s", sds, err.Error())
 	}
-
 	sd.sds = sds
-
-	switch parts[0] {
-	// Volume name in plain form
-	case "sp":
-		sd.idFormat = "sp"
-		sd.name = strings.Join(parts[1:], "")
-	case "sb":
-		if name, err := jcom.JBase32ToStr(strings.Join(parts[1:], "")); err != nil {
-			return err
-		} else {
-			sd.name = name
-		}
-		sd.idFormat = "sb"
-	// Volume name, by default in sha512 hash
-	case "s":
-		sd.name = ""
-		sd.idFormat = "s"
-	// Volume name in form of sha512 hash
-	case "ss":
-		sd.name = ""
-		sd.idFormat = "ss"
-	default:
-		return status.Error(codes.InvalidArgument, fmt.Sprintf("Unable to identify type of snapshot naming %s", sds))
-	}
-
+	sd.name = name
 	return nil
 }
```

**[impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name)**, stage 3. It reads an ID as a name through `NewSnapshotDescFromSDS`, which [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order) replaces. Alone it leaves a descriptor made from an ID without its volume. The diff of [impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool) gives it one, so the three ship together. Merged after the names diff, `snapid.go` no longer uses `fmt` and `strings`: remove the two imports in this commit. The diff keeps the filters of the snapshot lists and builds each entry of ListSnapshots from descriptors of names the plugin reads. The item lists every snapshot, with `NewSnapshotDescOfNames`, and `SnapshotID` and `SourceVolumeID` of the segment "A snapshot from its ID" ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)), and the implementation follows the item.

```diff
--- a/pkg/driver/snapid.go
+++ b/pkg/driver/snapid.go
@@ -3,5 +3,4 @@ package driver
 import (
 	"crypto/sha256"
-	"encoding/base64"
 	"fmt"
 	"strings"
@@ -19,7 +18,6 @@ type SnapshotDesc struct {
 	id       string  // that is sds without idFormat
 	idFormat string
-	// This id get formed by combining vds and sds encoded in base64 and separated by underscore
-	csiID                  string // this id provided to kubernetes
-	isIntermidiateSnapshot bool   // flag that indicate that this snapshot is intermediate snapshot to another volume
+	// The ID given to Kubernetes is sds, the name on JovianDSS alone.
+	isIntermidiateSnapshot bool // flag that indicate that this snapshot is intermediate snapshot to another volume
 }
 
@@ -54,8 +52,5 @@ func NewSnapshotDescFromName(lid LunDesc, name string) *SnapshotDesc {
 		sd.idFormat = "ss"
 	}
-	// TODO: reconsider using base64
-	sd.csiID = fmt.Sprintf("%s_%s",
-		sd.sds,
-		base64.StdEncoding.EncodeToString([]byte(sd.ld.VDS())))
+	// the snapshot's ID is its name on JovianDSS: CSIID returns sd.sds
 	return &sd
 }
@@ -107,42 +102,12 @@ func NewSnapshotDescFromSDS(ld LunDesc, sds string) (*SnapshotDesc, error) {
 	}
 
-	sd.csiID = fmt.Sprintf("%s_%s",
-		sd.sds,
-		base64.StdEncoding.EncodeToString([]byte(sd.ld.VDS())))
-
 	return &sd, nil
 }
 
-// NewSnapshotDescFromCSIID takes as argument csi snapshot id that is supplied to kubernetes and
-// initialize desctiptor with it
+// NewSnapshotDescFromCSIID reads a snapshot ID, which is the snapshot's
+// name on the appliance and holds no name of its volume. The descriptor
+// has no volume: the search of the pool for the name gives it one.
 func NewSnapshotDescFromCSIID(csiid string) (*SnapshotDesc, error) {
-	var sd SnapshotDesc
-
-	sd.csiID = csiid
-
-	csiidl := strings.Split(csiid, "_")
-	if len(csiidl) <= 2 {
-		return nil, status.Errorf(codes.InvalidArgument, "Snapshot ID %s have bad format", csiid)
-		// return nil, jrest.GetError(jrest.RestErrorArgumentIncorrect, fmt.Sprintf("Unable to process snapshot token %s", csiid))
-	}
-
-	if vds, err := base64.StdEncoding.DecodeString(csiidl[len(csiidl)-1:][0]); err != nil {
-		return nil, status.Errorf(codes.InvalidArgument, "Unable to decode volume section of snapshot ID %s have bad format, %s", csiid, err.Error())
-	} else {
-		if sd.ld, err = NewVolumeDescFromVDS(string(vds)); err != nil {
-			return nil, status.Errorf(codes.InvalidArgument, "Volume section of snapshot ID %s have bad format, %s", csiid, err.Error())
-		}
-	}
-
-	sd.sds = strings.Join(csiidl[:len(csiidl)-1], "_")
-
-	// The name of the snapshot goes into a REST path: an empty one would
-	// address the collection, and "." or ".." the parent.
-	if sd.sds == "" || sd.sds == "." || sd.sds == ".." {
-		return nil, status.Errorf(codes.InvalidArgument, "Snapshot ID %s names no snapshot", csiid)
-	}
-
-	sd.parseSDS(sd.sds)
-	return &sd, nil
+	return NewSnapshotDescFromSDS(nil, csiid)
 }
 
@@ -151,7 +116,9 @@ func (ps *SnapshotDesc) String() string {
 }
 
+// Name returns the CSI name of the snapshot, or its name on the appliance
+// where the CSI name is not known, as for a hash form.
 func (sd *SnapshotDesc) Name() string {
 	if len(sd.name) == 0 {
-		panic(fmt.Sprintf("Unable to identify snapshot name %+v", sd))
+		return sd.sds
 	}
 	return sd.name
@@ -159,15 +126,10 @@ func (sd *SnapshotDesc) Name() string {
 
 func (sd *SnapshotDesc) SDS() string {
-	if len(sd.sds) == 0 {
-		panic(fmt.Sprintf("Unable to identify snapshot descriptor string %+v", sd))
-	}
 	return sd.sds
 }
 
+// CSIID returns the snapshot's ID, which is its name on the appliance.
 func (sd *SnapshotDesc) CSIID() string {
-	if len(sd.csiID) == 0 {
-		panic(fmt.Sprintf("Unable to identify snapshot csi id %+v", sd))
-	}
-	return sd.csiID
+	return sd.sds
 }
 
```

**[impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name)**, stage 3. It sends the search to `pools/<pool>/snapshots`, with the table of errors of `GetSnapshotsEntries`.

```diff
--- a/pkg/rest/entrielisters.go
+++ b/pkg/rest/entrielisters.go
@@ -21,4 +21,5 @@ import (
 	"context"
 	"fmt"
+	"net/url"
 )
 
@@ -54,4 +55,20 @@ func (s *RestEndpoint) GetSnapshotsEntries(ctx context.Context, pool string, pag
 }
 
+// SearchSnapshots returns the snapshots of the pool whose name matches
+// name, in one reply: per_page=0 returns each match once, where a walk of
+// pages can skip one or return it twice. JovianDSS has no route to one
+// snapshot by its name. It takes search as a pattern, matches it anywhere
+// in a name and ignores case, so the caller keeps the entries of the exact
+// name. The list holds the snapshots of zvols and of NAS volumes together.
+// It holds the entries of GetSnapshotsEntries, and a missing pool is
+// answered as there, so the call takes that call's table of errors.
+func (s *RestEndpoint) SearchSnapshots(ctx context.Context, pool string, name string) ([]ResourceSnapshotShort, RestError) {
+	path := apiPath("/pools/%s/snapshots", pool)
+	if path.err == nil {
+		path.path += "?search=" + url.QueryEscape(name) + "&per_page=0"
+	}
+	return readEntries[ResourceSnapshotShort](ctx, s, path, getSnapshotsEntriesErrors)
+}
+
 func (s *RestEndpoint) GetNASVolumesEntries(ctx context.Context, pool string, page, perPage int) ([]ResourceNASVolume, RestError) {
 	path := apiPath("/pools/%s/nas-volumes", pool).page(page, perPage)
```

**[impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool)**, stage 3. It holds the code of the segment "A snapshot from its ID", a copy of it for the NFS driver, and a helper that the three calls of the controller share. It calls `SearchSnapshots` of the diff before it. In ListSnapshots by ID it only gives the descriptor its volume: [impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot](#impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot) rewrites that branch in stage 4. The diff's `FindSnapshot` takes a name and keeps the entries of that exact name, and the diff counts a snapshot on a volume whose name the plugin does not read as not found. The segment's `FindSnapshot` takes a search and a test, and the calls look for the snapshot whose ID is the one asked for, through `SnapshotByID`, so that the forms `<volume>@<snapshot>` and `sx_` find their snapshot ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). The implementation follows the segment.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -361,4 +361,13 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 			sd, lerr := jdrvr.NewSnapshotDescFromCSIID(sourceSnapshotID)
 			if lerr == nil {
+				// the ID names no volume: the search of the pool finds it
+				fsd, ferr := cp.findSnapshot(ctx, sd.SDS())
+				if ferr != nil {
+					return 0, ferr
+				}
+				if fsd == nil {
+					return 0, status.Errorf(codes.NotFound, "Snapshot %s not found", sourceSnapshotID)
+				}
+				sd = fsd
 				l.Debugf("Creating volume %s from snapshot %s", nvd.Name(), sd.Name())
 				err = cp.d.CreateVolumeFromSnapshot(ctx, cp.pool, sd, nvd)
@@ -416,4 +425,25 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 }
 
+// findSnapshot looks for the snapshot named sds in the pool, with one
+// search, and gives it the volume the search found it under. It returns
+// nil and no error when the pool holds no such snapshot of the build's kind,
+// and when the snapshot is under a volume whose name the plugin cannot read.
+func (cp *ControllerPlugin) findSnapshot(ctx context.Context, sds string) (*jdrvr.SnapshotDesc, error) {
+	snap, found, rErr := cp.d.FindSnapshot(ctx, cp.pool, sds)
+	if rErr != nil {
+		return nil, status.Errorf(codes.Internal, "Unable to look for snapshot %s: %s", sds, rErr.Error())
+	}
+	if !found {
+		return nil, nil
+	}
+	vd, err := jdrvr.NewVolumeDescFromVDS(snap.Parent.Name)
+	if err != nil {
+		// not a volume of the plugin: the snapshot is not found
+		jcom.LFC(ctx).Warnf("Snapshot %s is under volume %s, whose name is not read: %s", sds, snap.Parent.Name, err.Error())
+		return nil, nil
+	}
+	return jdrvr.NewSnapshotDescFromSDS(vd, snap.Name)
+}
+
 // VolumeComply checks if volume with specified properties exists
 //
@@ -752,4 +782,12 @@ func (cp *ControllerPlugin) DeleteSnapshot(ctx context.Context, req *csi.DeleteS
 	}
 
+	// the ID names no volume: the search of the pool finds it
+	if sd, err = cp.findSnapshot(ctx, sd.SDS()); err != nil {
+		return nil, err
+	} else if sd == nil {
+		l.Debugf("Snapshot %s is not in pool %s", req.GetSnapshotId(), cp.pool)
+		return &csi.DeleteSnapshotResponse{}, nil
+	}
+
 	ld := sd.GetVD()
 
@@ -827,4 +865,10 @@ func (cp *ControllerPlugin) ListSnapshots(ctx context.Context, req *csi.ListSnap
 			return nil, err
 		} else {
+			// the ID names no volume: the search of the pool finds it
+			if sd, err = cp.findSnapshot(ctx, sd.SDS()); err != nil {
+				return nil, err
+			} else if sd == nil {
+				return &resp, nil
+			}
 			ld := sd.GetVD()
 			if len(sourceVolumeId) > 0 && sourceVolumeId != ld.CSIID() {
--- a/pkg/driver/driver.go
+++ b/pkg/driver/driver.go
@@ -43,4 +43,7 @@ type CSIDriver interface {
 	ListVolumeSnapshots(ctx context.Context, pool string, vid *VolumeDesc, maxret int, token *CSIListingToken) (interface{}, *CSIListingToken, jrest.RestError)
 	ListAllSnapshots(ctx context.Context, pool string, maxret int, token *CSIListingToken) (interface{}, *CSIListingToken, jrest.RestError)
+	// FindSnapshot looks in the pool for the snapshot named sds, of the
+	// build's own kind; the entry names its volume in Parent.Name
+	FindSnapshot(ctx context.Context, pool string, sds string) (*jrest.ResourceSnapshotShort, bool, jrest.RestError)
 
 	// Volume cloning and restoration
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -483,4 +483,24 @@ func (d *CSIISCSiDriver) GetSnapshot(ctx context.Context, pool string, vd LunDes
 }
 
+// FindSnapshot looks in the pool for the snapshot whose name is sds. It is
+// a method of the driver's interface, so the controller can call it. The
+// entry it returns names the snapshot's volume in Parent.Name. found is
+// false when the pool holds no such snapshot of a zvol.
+func (d *CSIISCSiDriver) FindSnapshot(ctx context.Context, pool, sds string) (snap *jrest.ResourceSnapshotShort, found bool, err jrest.RestError) {
+	ents, err := d.re.SearchSnapshots(ctx, pool, sds) // search=<sds>, per_page=0
+	if err != nil {
+		return nil, false, err
+	}
+	for i := range ents {
+		// the search matches anywhere in a name and ignores case, and
+		// the list holds the snapshots of NAS volumes as well
+		if ents[i].Name != sds || ents[i].Parent.Type != jrest.SnapshotParentVolume {
+			continue
+		}
+		return &ents[i], true, nil
+	}
+	return nil, false, nil
+}
+
 func (d *CSIISCSiDriver) CreateSnapshot(ctx context.Context, pool string, vd *VolumeDesc, sd *SnapshotDesc) jrest.RestError {
 	l := jcom.LFC(ctx)
--- a/pkg/driver/nfs_driver.go
+++ b/pkg/driver/nfs_driver.go
@@ -561,4 +561,21 @@ func (d *CSINFSDriver) GetSnapshot(ctx context.Context, pool string, vd LunDesc,
 }
 
+// FindSnapshot does what the iSCSI driver's does, for the snapshots of NAS
+// volumes: found is false when the pool holds no snapshot named sds of a
+// NAS volume.
+func (d *CSINFSDriver) FindSnapshot(ctx context.Context, pool, sds string) (snap *jrest.ResourceSnapshotShort, found bool, err jrest.RestError) {
+	ents, err := d.re.SearchSnapshots(ctx, pool, sds) // search=<sds>, per_page=0
+	if err != nil {
+		return nil, false, err
+	}
+	for i := range ents {
+		if ents[i].Name != sds || ents[i].Parent.Type != jrest.SnapshotParentNASVolume {
+			continue
+		}
+		return &ents[i], true, nil
+	}
+	return nil, false, nil
+}
+
 func (d *CSINFSDriver) CreateSnapshot(ctx context.Context, pool string, vd *VolumeDesc, sd *SnapshotDesc) jrest.RestError {
 	l := jcom.LFC(ctx)
```

**[impl_plugin_ctrl_create_snapshot_checks_name_in_pool](#impl_plugin_ctrl_create_snapshot_checks_name_in_pool)**, stage 3. The name is looked up with `FindSnapshot`. The implementation calls `SnapshotByID` with the name, as the segment "A snapshot from its ID" has it, so that only a snapshot whose ID is that name counts ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)).

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -677,8 +677,23 @@ func (cp *ControllerPlugin) CreateSnapshot(ctx context.Context, req *csi.CreateS
 		return nil, err
 	}
+	if len(req.GetName()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Snapshot name missing in request")
+	}
 
 	sd := jdrvr.NewSnapshotDescFromName(vd, req.GetName())
 
-	rErr := cp.d.CreateSnapshot(ctx, cp.pool, vd, sd)
+	// JovianDSS keeps a snapshot's name within its volume, and the ID of a
+	// snapshot is its name alone: the name is looked for in the whole pool.
+	taken, found, rErr := cp.d.FindSnapshot(ctx, cp.pool, sd.SDS())
+	switch {
+	case rErr != nil:
+		return nil, status.Errorf(codes.Internal, "Unable to look for snapshot %s in pool %s: %s", sd.SDS(), cp.pool, rErr.Error())
+	case found && taken.Parent.Name != vd.VDS():
+		return nil, status.Errorf(codes.AlreadyExists, "Snapshot name %s is taken by a snapshot of volume %s", req.GetName(), taken.Parent.Name)
+	case found:
+		// the source volume has it: the answer is that snapshot
+	default:
+		rErr = cp.d.CreateSnapshot(ctx, cp.pool, vd, sd)
+	}
 
 	switch jrest.ErrCode(rErr) {
@@ -694,5 +709,5 @@ func (cp *ControllerPlugin) CreateSnapshot(ctx context.Context, req *csi.CreateS
 		return nil, status.Error(codes.ResourceExhausted, emsg)
 	case jrest.RestErrorOk:
-		l.Debugf("Snapshot %s was created", sd.Name())
+		l.Debugf("Snapshot %s is on volume %s", sd.Name(), vd.Name())
 	default:
 		return nil, status.Error(codes.Internal, rErr.Error())
```

**[impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order)**, stage 3. The code of the segment goes into the new file `pkg/driver/ids.go`, with its states exported, and reads a name with `jcom.CSINameOf` of the names diff. `NewVolumeDescFromCSIID` and `NewSnapshotDescFromCSIID` answer a descriptor and a state. The tests in `pkg/driver/lunid_test.go` take the old signatures, and change with them. So does `pkg/controller/lists_test.go`, which reads `vp_a`. Its new signatures change the calls of the snapshot-ID and snapshot-search diffs, which the merge follows. The diff leaves the check of a request without capabilities in ValidateVolumeCapabilities (`pkg/controller/controllerplugin.go:1002-1004`): the default capability of [question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) comes with the capabilities diff of stage 4. Until then that check comes after the read of the volume, as today and as the item says. The item also removes `checkApplianceName` and the names that only it used, which this diff leaves. The diff reads a snapshot ID through `readID` alone. The item reads the forms `<volume>@<snapshot>` and `sx_` through `ReadSnapshotID`, and the source volume ID of ListSnapshots through `ReadSourceVolumeID`, as any name ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)); the implementation follows the item.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -346,4 +346,39 @@ func (cp *ControllerPlugin) getRandomPassword(l int) (s string) {
 // }
 
+// idRefused answers InvalidArgument to an ID that is missing, or whose
+// prefix the plugin reads and whose rest does not fit that prefix or that
+// has more than 128 bytes. It is nil for any other ID: each call answers an
+// ID the plugin cannot have made in its own way.
+func idRefused(what, id string, st jdrvr.IDState) error {
+	switch st {
+	case jdrvr.IDMissing:
+		return status.Errorf(codes.InvalidArgument, "%s missing in request", what)
+	case jdrvr.IDBadForm:
+		return status.Errorf(codes.InvalidArgument, "%s %q does not fit the form of its prefix, or has more than 128 bytes", what, id)
+	}
+	return nil
+}
+
+// sourceIDRefused reads the ID of a new volume's source, before any request
+// goes to the appliance. A source that the plugin cannot have made does not
+// exist: NotFound.
+func sourceIDRefused(src *csi.VolumeContentSource) error {
+	var what, id string
+	var st jdrvr.IDState
+	if s := src.GetSnapshot(); s != nil {
+		what, id = "Source snapshot ID", s.GetSnapshotId()
+		_, st = jdrvr.NewSnapshotDescFromCSIID(id)
+	} else if v := src.GetVolume(); v != nil {
+		what, id = "Source volume ID", v.GetVolumeId()
+		_, st = jdrvr.NewVolumeDescFromCSIID(id)
+	} else {
+		return nil
+	}
+	if st == jdrvr.IDNotOurs {
+		return status.Errorf(codes.NotFound, "%s %q not found: the plugin makes no such ID", what, id)
+	}
+	return idRefused(what, id, st)
+}
+
 func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.VolumeDesc, capr *csi.CapacityRange, vSource *csi.VolumeContentSource) (volumeSize int64, csierr error) {
 	l := jcom.LFC(ctx)
@@ -359,6 +394,6 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 			// Snapshot
 			sourceSnapshotID := srcSnapshot.GetSnapshotId()
-			sd, lerr := jdrvr.NewSnapshotDescFromCSIID(sourceSnapshotID)
-			if lerr == nil {
+			sd, st := jdrvr.NewSnapshotDescFromCSIID(sourceSnapshotID)
+			if st == jdrvr.IDOK {
 				l.Debugf("Creating volume %s from snapshot %s", nvd.Name(), sd.Name())
 				err = cp.d.CreateVolumeFromSnapshot(ctx, cp.pool, sd, nvd)
@@ -371,6 +406,6 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 			sourceVolumeID := srcVolume.GetVolumeId()
 			// Check if volume exists
-			vd, csierr := jdrvr.NewVolumeDescFromVDS(sourceVolumeID)
-			if csierr == nil {
+			vd, st := jdrvr.NewVolumeDescFromCSIID(sourceVolumeID)
+			if st == jdrvr.IDOK {
 				l.Debugf("Creating volume %s from volume %s", nvd.Name(), vd.Name())
 				err = cp.d.CreateVolumeFromVolume(ctx, cp.pool, vd, nvd)
@@ -526,4 +561,7 @@ func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVol
 		return nil, status.Error(codes.InvalidArgument, "Volume Capabilities missing in request")
 	}
+	if err = sourceIDRefused(req.GetVolumeContentSource()); err != nil {
+		return nil, err
+	}
 
 	// volumeSize := req.GetCapacityRange().GetRequiredBytes()
@@ -582,5 +620,5 @@ func (cp *ControllerPlugin) DeleteVolume(ctx context.Context, req *csi.DeleteVol
 	}
 
-	if vd, rerr := jdrvr.NewVolumeDescFromVDS(req.VolumeId); rerr == nil {
+	if vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId()); st == jdrvr.IDOK {
 
 		l.Debugf("Deleting volume %s", vd.Name())
@@ -600,6 +638,10 @@ func (cp *ControllerPlugin) DeleteVolume(ctx context.Context, req *csi.DeleteVol
 			}
 		}
+	} else if st == jdrvr.IDNotOurs {
+		// no volume has an ID the plugin cannot have made
+		l.Warnf("Volume ID %q is not one the plugin makes: no such volume exists", req.GetVolumeId())
+		return &csi.DeleteVolumeResponse{}, nil
 	} else {
-		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("Volume id %s has wrong name format", req.VolumeId))
+		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
 	}
 }
@@ -673,7 +715,11 @@ func (cp *ControllerPlugin) CreateSnapshot(ctx context.Context, req *csi.CreateS
 	//////////////////////////////////////////////////////////////////////////////
 
-	vd, err := jdrvr.NewVolumeDescFromCSIID(req.GetSourceVolumeId())
-	if err != nil {
-		return nil, err
+	// CreateSnapshot answers InvalidArgument to a source ID it does not
+	// read, one the plugin cannot have made as well
+	vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetSourceVolumeId())
+	if st == jdrvr.IDNotOurs {
+		return nil, status.Errorf(codes.InvalidArgument, "Source volume ID %q is not one the plugin makes", req.GetSourceVolumeId())
+	} else if st != jdrvr.IDOK {
+		return nil, idRefused("Source volume ID", req.GetSourceVolumeId(), st)
 	}
 
@@ -747,7 +793,11 @@ func (cp *ControllerPlugin) DeleteSnapshot(ctx context.Context, req *csi.DeleteS
 	//////////////////////////////////////////////////////////////////////////////
 
-	sd, err := jdrvr.NewSnapshotDescFromCSIID(req.GetSnapshotId())
-	if err != nil {
-		return nil, err
+	sd, st := jdrvr.NewSnapshotDescFromCSIID(req.GetSnapshotId())
+	if st == jdrvr.IDNotOurs {
+		// no snapshot has an ID the plugin cannot have made
+		l.Warnf("Snapshot ID %q is not one the plugin makes: no such snapshot exists", req.GetSnapshotId())
+		return &csi.DeleteSnapshotResponse{}, nil
+	} else if st != jdrvr.IDOK {
+		return nil, idRefused("Snapshot ID", req.GetSnapshotId(), st)
 	}
 
@@ -770,4 +820,14 @@ func (cp *ControllerPlugin) DeleteSnapshot(ctx context.Context, req *csi.DeleteS
 }
 
+// noSnapshotsForID answers ListSnapshots for an ID it does not read: an
+// empty list for an ID the plugin cannot have made, which no snapshot and
+// no volume has, and InvalidArgument for any other.
+func noSnapshotsForID(resp *csi.ListSnapshotsResponse, what, id string, st jdrvr.IDState) (*csi.ListSnapshotsResponse, error) {
+	if st == jdrvr.IDNotOurs {
+		return resp, nil
+	}
+	return nil, idRefused(what, id, st)
+}
+
 // ListSnapshots return the list of valid snapshots
 func (cp *ControllerPlugin) ListSnapshots(ctx context.Context, req *csi.ListSnapshotsRequest) (rsp *csi.ListSnapshotsResponse, err error) {
@@ -795,6 +855,6 @@ func (cp *ControllerPlugin) ListSnapshots(ctx context.Context, req *csi.ListSnap
 	if len(sourceVolumeId) > 0 && len(snapshotId) == 0 {
 		l.Debugf("for volume %s", sourceVolumeId)
-		if vd, err := jdrvr.NewVolumeDescFromCSIID(sourceVolumeId); err != nil {
-			return nil, err
+		if vd, st := jdrvr.NewVolumeDescFromCSIID(sourceVolumeId); st != jdrvr.IDOK {
+			return noSnapshotsForID(&resp, "Source volume ID", sourceVolumeId, st)
 		} else {
 			// the token of the list of this volume's snapshots, and of no other
@@ -824,7 +884,12 @@ func (cp *ControllerPlugin) ListSnapshots(ctx context.Context, req *csi.ListSnap
 		}
 	} else if len(snapshotId) > 0 {
-		if sd, err := jdrvr.NewSnapshotDescFromCSIID(snapshotId); err != nil {
-			return nil, err
+		if sd, st := jdrvr.NewSnapshotDescFromCSIID(snapshotId); st != jdrvr.IDOK {
+			return noSnapshotsForID(&resp, "Snapshot ID", snapshotId, st)
 		} else {
+			if len(sourceVolumeId) > 0 {
+				if _, vst := jdrvr.NewVolumeDescFromCSIID(sourceVolumeId); vst != jdrvr.IDOK {
+					return noSnapshotsForID(&resp, "Source volume ID", sourceVolumeId, vst)
+				}
+			}
 			ld := sd.GetVD()
 			if len(sourceVolumeId) > 0 && sourceVolumeId != ld.CSIID() {
@@ -886,7 +951,17 @@ func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *cs
 	var err error
 
-	vd, err := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId())
-	if err != nil {
-		return nil, err
+	// the missing fields first, then the ID the plugin does not read
+	vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId())
+	switch {
+	case st == jdrvr.IDMissing:
+		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
+	case len(req.GetNodeId()) == 0:
+		return nil, status.Error(codes.InvalidArgument, "Node ID missing in request")
+	case req.GetVolumeCapability() == nil:
+		return nil, status.Error(codes.InvalidArgument, "Volume Capabilities missing in request")
+	case st == jdrvr.IDNotOurs:
+		return nil, status.Errorf(codes.NotFound, "Volume %q not found: the plugin makes no such ID", req.GetVolumeId())
+	case st == jdrvr.IDBadForm:
+		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
 	}
 	roMode := req.GetReadonly()
@@ -895,10 +970,4 @@ func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *cs
 	/// Checks
 
-	// TODO: verify capabiolity
-	caps := req.GetVolumeCapability()
-	if caps == nil {
-		return nil, status.Error(codes.InvalidArgument, "Volume Capabilities missing in request")
-	}
-
 	if false == cp.capSupported(csi.ControllerServiceCapability_RPC_PUBLISH_UNPUBLISH_VOLUME) {
 		err = status.Errorf(codes.Internal, "Capability is not supported.")
@@ -961,6 +1030,10 @@ func (cp *ControllerPlugin) ControllerUnpublishVolume(ctx context.Context, req *
 	l.Debugf("ControllerUnpublishVolume: volume %s, node %s", req.GetVolumeId(), req.GetNodeId())
 
-	if vd, err := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId()); err != nil {
-		return nil, err
+	if vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId()); st == jdrvr.IDNotOurs {
+		// no volume has an ID the plugin cannot have made, so none is published
+		l.Warnf("Volume ID %q is not one the plugin makes: no such volume is published", req.GetVolumeId())
+		return &csi.ControllerUnpublishVolumeResponse{}, nil
+	} else if st != jdrvr.IDOK {
+		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
 	} else {
 		rErr := cp.d.UnpublishVolume(ctx, cp.pool, cp.iqnPrefix, vd)
@@ -984,7 +1057,9 @@ func (cp *ControllerPlugin) ValidateVolumeCapabilities(ctx context.Context, req
 	supported := true
 
-	vd, err := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId())
-	if err != nil {
-		return nil, err
+	vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId())
+	if st == jdrvr.IDNotOurs {
+		return nil, status.Errorf(codes.NotFound, "Volume %q not found: the plugin makes no such ID", req.GetVolumeId())
+	} else if st != jdrvr.IDOK {
+		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
 	}
 
new file mode 100644
--- /dev/null
+++ b/pkg/driver/ids.go
@@ -0,0 +1,57 @@
+package driver
+
+import jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
+
+// The IDs of a request. A volume's ID and a snapshot's ID are their names
+// on the appliance, so one function reads both. Each call turns the state
+// it gets into its own answer, and sends the appliance no request for an
+// ID whose state is not IDOK.
+
+// IDState says how the plugin reads the ID of a request.
+type IDState int
+
+const (
+	IDOK      IDState = iota // the plugin reads this ID
+	IDMissing                // the field is empty: InvalidArgument
+	IDNotOurs                // the plugin cannot have made it: the answer for a missing object
+	IDBadForm                // a prefix the plugin reads, a rest that does not fit: InvalidArgument
+)
+
+// readID reads the volume ID ("v") or the snapshot ID ("s") of a request.
+func readID(kind, id string) (csiName string, known bool, st IDState) {
+	if id == "" {
+		return "", false, IDMissing
+	}
+	csiName, known, err := jcom.CSINameOf(kind, id)
+	switch err {
+	case nil:
+		return csiName, known, IDOK
+	case jcom.ErrNotOurs:
+		return "", false, IDNotOurs
+	default:
+		return "", false, IDBadForm
+	}
+}
+
+// NewVolumeDescFromCSIID reads the volume ID of a request. The plugin does
+// not control such an ID: it comes back from Kubernetes in every later
+// request, and anyone allowed to create a static PersistentVolume can put
+// any string there. The descriptor is nil unless the state is IDOK.
+func NewVolumeDescFromCSIID(id string) (*VolumeDesc, IDState) {
+	name, _, st := readID("v", id)
+	if st != IDOK {
+		return nil, st
+	}
+	return &VolumeDesc{name: name, vds: id}, IDOK
+}
+
+// NewSnapshotDescFromCSIID reads the snapshot ID of a request, which is the
+// snapshot's name on the appliance. The descriptor has no volume:
+// FindSnapshot finds the volume the snapshot is under.
+func NewSnapshotDescFromCSIID(id string) (*SnapshotDesc, IDState) {
+	name, _, st := readID("s", id)
+	if st != IDOK {
+		return nil, st
+	}
+	return &SnapshotDesc{name: name, sds: id}, IDOK
+}
--- a/pkg/driver/lunid.go
+++ b/pkg/driver/lunid.go
@@ -150,17 +150,4 @@ func NewVolumeDescFromVDS(vds string) (*VolumeDesc, error) {
 }
 
-// NewVolumeDescFromCSIID reads the ID of a volume that came in through a
-// CSI request. The plugin does not control such an ID: it comes back from
-// Kubernetes in every later request, and anyone allowed to create a static
-// PersistentVolume can put any string there. So it is checked against the
-// rules the appliance has for the name of a zvol or a NAS volume, and an ID
-// that breaks them is refused with InvalidArgument before any REST call.
-func NewVolumeDescFromCSIID(csiid string) (*VolumeDesc, error) {
-	if err := checkApplianceName(csiid); err != nil {
-		return nil, status.Errorf(codes.InvalidArgument, "Volume ID %q is refused: %s", csiid, err.Error())
-	}
-	return NewVolumeDescFromVDS(csiid)
-}
-
 // The rules for the name of a zvol, a clone, a NAS volume and a NAS clone
 // on the appliance. It refuses any other character, and a name of more than
--- a/pkg/driver/snapid.go
+++ b/pkg/driver/snapid.go
@@ -114,37 +114,4 @@ func NewSnapshotDescFromSDS(ld LunDesc, sds string) (*SnapshotDesc, error) {
 }
 
-// NewSnapshotDescFromCSIID takes as argument csi snapshot id that is supplied to kubernetes and
-// initialize desctiptor with it
-func NewSnapshotDescFromCSIID(csiid string) (*SnapshotDesc, error) {
-	var sd SnapshotDesc
-
-	sd.csiID = csiid
-
-	csiidl := strings.Split(csiid, "_")
-	if len(csiidl) <= 2 {
-		return nil, status.Errorf(codes.InvalidArgument, "Snapshot ID %s have bad format", csiid)
-		// return nil, jrest.GetError(jrest.RestErrorArgumentIncorrect, fmt.Sprintf("Unable to process snapshot token %s", csiid))
-	}
-
-	if vds, err := base64.StdEncoding.DecodeString(csiidl[len(csiidl)-1:][0]); err != nil {
-		return nil, status.Errorf(codes.InvalidArgument, "Unable to decode volume section of snapshot ID %s have bad format, %s", csiid, err.Error())
-	} else {
-		if sd.ld, err = NewVolumeDescFromVDS(string(vds)); err != nil {
-			return nil, status.Errorf(codes.InvalidArgument, "Volume section of snapshot ID %s have bad format, %s", csiid, err.Error())
-		}
-	}
-
-	sd.sds = strings.Join(csiidl[:len(csiidl)-1], "_")
-
-	// The name of the snapshot goes into a REST path: an empty one would
-	// address the collection, and "." or ".." the parent.
-	if sd.sds == "" || sd.sds == "." || sd.sds == ".." {
-		return nil, status.Errorf(codes.InvalidArgument, "Snapshot ID %s names no snapshot", csiid)
-	}
-
-	sd.parseSDS(sd.sds)
-	return &sd, nil
-}
-
 func (ps *SnapshotDesc) String() string {
 	return ps.CSIID()
```

**[impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long)**, stage 3. The new file holds the rule and its reason. It calls `jcom.CSINameOf` of the names diff. The retry diff of stage 4, merged after this one, deletes and takes again the snapshot under the name `isn`, and `deleteIntermediateSnapshot` takes the clone's name beside the snapshot's, as the item says. `listedSource` of the ListVolumes diff asks `IsIntermediateSnapshotOf` in place of comparing the snapshot's name with the volume's.

```diff
--- /dev/null
+++ b/pkg/driver/intermediate.go
@@ -0,0 +1,57 @@
+package driver
+
+import (
+	"crypto/sha256"
+	"fmt"
+
+	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
+)
+
+// The intermediate snapshot of a clone (question 90).
+//
+// To clone a volume, the driver takes a snapshot of the source and makes
+// the clone from it. The snapshot is named after the clone: a retry finds
+// the one its first try left (question 64), the cleanup of DeleteVolume and
+// ListSnapshots take it for no CSI snapshot, since its name starts with
+// "v", and ListVolumes reports the clone with its source (question 59).
+//
+// JovianDSS takes a snapshot only when its full name, <pool>/<source>@<name>,
+// has at most 255 characters. A clone's own name counts only
+// <pool>/<clone>, whatever its origin (jdss-rest-api-spec, run
+// 20261130-095011). A pool of 12 characters and two volume names of 128
+// make 270. So the snapshot takes the clone's name while its full name
+// fits, and otherwise the hash form of the clone's CSI name, "vs_" and 64
+// hexadecimal digits, the name the clone itself would take in that form.
+// That always fits: 12 + 1 + 128 + 1 + 67 = 209. A clone already named in
+// the hash form always fits, so its CSI name is known whenever the hash is
+// taken, and no clone is refused for the length of a name.
+
+// maxSnapshotFullName is the longest <pool>/<volume>@<snapshot> that
+// JovianDSS takes.
+const maxSnapshotFullName = 255
+
+// IntermediateSnapshotName names the snapshot of source from which clone is
+// made.
+func IntermediateSnapshotName(pool string, source, clone *VolumeDesc) string {
+	if len(pool)+1+len(source.VDS())+1+len(clone.VDS()) <= maxSnapshotFullName {
+		return clone.VDS()
+	}
+	return volumeHashForm(clone.Name())
+}
+
+// IsIntermediateSnapshotOf tells whether the snapshot named name is the one
+// that clone was made from: the clone's own name, or the hash form of its
+// CSI name where the clone's name holds that CSI name.
+func IsIntermediateSnapshotOf(name string, clone *VolumeDesc) bool {
+	if name == clone.VDS() {
+		return true
+	}
+	csiName, known, err := jcom.CSINameOf("v", clone.VDS())
+	return err == nil && known && name == volumeHashForm(csiName)
+}
+
+// volumeHashForm is the hash form of a volume's CSI name, as ApplianceName
+// writes it.
+func volumeHashForm(csiName string) string {
+	return fmt.Sprintf("vs_%X", sha256.Sum256([]byte(csiName)))
+}
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -158,23 +158,25 @@ func (d *CSIISCSiDriver) CreateVolumeFromVolume(ctx context.Context, pool string, vd *VolumeDesc, nvd *VolumeDesc) (err jrest.RestError) {
 	})
 
-	snapdata := jrest.CreateSnapshotDescriptor{SnapshotName: nvd.VDS()}
+	// the snapshot the clone is made from, named after it (question 90)
+	isn := IntermediateSnapshotName(pool, vd, nvd)
+	snapdata := jrest.CreateSnapshotDescriptor{SnapshotName: isn}
 
 	if err := d.re.CreateSnapshot(ctx, pool, vd.VDS(), &snapdata); err != nil {
 		code := err.GetCode()
 		// We are not able to create this snapshot for some reason
 
 		// Probably it was already created
 		if code == jrest.RestErrorResourceExists {
-			d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), nvd.VDS())
+			d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), isn)
 		}
 		return err
 	}
 
-	clonedata := jrest.CloneVolumeDescriptor{Name: nvd.VDS(), Snapshot: nvd.VDS()}
+	clonedata := jrest.CloneVolumeDescriptor{Name: nvd.VDS(), Snapshot: isn}
 	if err = d.re.CreateClone(ctx, pool, vd.VDS(), clonedata); err != nil {
-		l.Warnf("Unable to create volume %s from snapshot %s of volume %s, because of error %+v. Removing intermediate snapshot", nvd.VDS(), nvd.VDS(), vd.VDS(), err.Error())
+		l.Warnf("Unable to create volume %s from snapshot %s of volume %s, because of error %+v. Removing intermediate snapshot", nvd.VDS(), isn, vd.VDS(), err.Error())
 
-		d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), nvd.VDS())
+		d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), isn)
 		return err
 	}
 
```

**[impl_plugin_pool_name_checked_at_start](#impl_plugin_pool_name_checked_at_start)**, stage 3. The setup returns the error without logging it, so that [impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process) logs it once.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -145,4 +145,7 @@ func parseOrigin(or string) (*origin, error) {
 const maxTargetName = 220
 
+// maxPoolName is the longest name of the pool that the plugin takes.
+const maxPoolName = 12
+
 var targetNameRegexp = regexp.MustCompile(`^[a-z0-9]([a-z0-9.:-]*[a-z0-9])?$`)
 
@@ -221,4 +224,12 @@ func SetupControllerPlugin(cp *ControllerPlugin, cfg *jcom.JovianDSSCfg) (err er
 	jrest.SetupEndpoint(&cp.re, &cfg.RestEndpointCfg, cp.le)
 
+	// The pool's name is part of a snapshot's full name on JovianDSS,
+	// <pool>/<volume>@<snapshot>, of at most 255 characters: with a volume
+	// name of 128 and a snapshot name of 113, 12 are left for the pool.
+	if len(cfg.Pool) > maxPoolName {
+		return status.Errorf(codes.InvalidArgument,
+			"pool: %q is refused: it has %d characters, and the name of a pool has at most %d",
+			cfg.Pool, len(cfg.Pool), maxPoolName)
+	}
 	cp.pool = cfg.Pool
 
```

**[impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process)**, stage 4. It also takes out the Error line of a bad IQN prefix (`pkg/controller/controllerplugin.go:196`), whose error `main` now logs.

```diff
--- a/app/joviandssplugin/main.go
+++ b/app/joviandssplugin/main.go
@@ -50,12 +50,16 @@ func main() {
 
 	if err := jcom.InitVars(); err != nil {
-		l.Error(err)
-		return
+		l.Errorf("Unable to start: %s", err)
+		os.Exit(1)
 	}
 	l.Debugf("Version %s", jcom.Version)
 	l.Debugf("Driver %s", jcom.PluginProtocol)
 
-	routine(cfg, l)
-	os.Exit(0)
+	// A setup that fails ends the process: its error is logged here, once,
+	// and the status is not 0.
+	if err := routine(cfg, l); err != nil {
+		l.Errorf("Unable to start: %s", err)
+		os.Exit(1)
+	}
 }
 
@@ -109,4 +113,10 @@ func handleArgs() *jcom.JovianDSSCfg {
 	flag.Parse()
 
+	// The controller reads its pool and its appliance from the configuration.
+	if startController && len(configPath) == 0 {
+		fmt.Fprintln(os.Stderr, "--config: the controller needs the path of its configuration file")
+		os.Exit(1)
+	}
+
 	if len(configPath) > 0 {
 		var cfg jcom.JovianDSSCfg
@@ -120,8 +130,11 @@ func handleArgs() *jcom.JovianDSSCfg {
 }
 
-func routine(cfg *jcom.JovianDSSCfg, l *logrus.Entry) {
+func routine(cfg *jcom.JovianDSSCfg, l *logrus.Entry) error {
 	l.Debug("Start app")
-	jdss, _ := pluginserver.GetPluginServer(cfg, l, &netType, &address, startController, startNode, startIdentity)
+	jdss, err := pluginserver.GetPluginServer(cfg, l, &netType, &address, startController, startNode, startIdentity)
+	if err != nil {
+		return err
+	}
 
-	jdss.Run()
+	return jdss.Run()
 }
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -194,8 +194,11 @@ func SetupControllerPlugin(cp *ControllerPlugin, cfg *jcom.JovianDSSCfg) (err er
 			}
 			if err = checkIQNPrefix(cfg.ISCSIEndpointCfg.Iqn); err != nil {
-				cp.le.Errorf("%s", err.Error())
 				return err
 			}
 			cp.iqnPrefix = cfg.ISCSIEndpointCfg.Iqn
+		} else {
+			// without it there is no driver, and the first call that needs
+			// one would crash the controller
+			return status.Errorf(codes.InvalidArgument, "iscsi: the configuration has no iscsi section, and the iSCSI build needs one")
 		}
 	} else if jcom.PluginProtocol == jcom.NFS {
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -428,5 +428,8 @@ func (d *CSIISCSiDriver) volumeSnapshots(ctx context.Context, pool string, vd *V
 func NewJovianDSSCSIISCSiDriver(cfg *jcom.RestEndpointCfg, l *logrus.Entry) (d CSIDriver, err error) {
 	var drvr CSIISCSiDriver
-	jrest.SetupEndpoint(&drvr.re, cfg, l)
+	// a REST client that cannot be set up fails the start
+	if err = jrest.SetupEndpoint(&drvr.re, cfg, l); err != nil {
+		return nil, err
+	}
 
 	return &drvr, nil
--- a/pkg/pluginserver/pluginserver.go
+++ b/pkg/pluginserver/pluginserver.go
@@ -20,4 +20,5 @@ package pluginserver
 import (
 	"context"
+	"fmt"
 	"net"
 	"os"
@@ -56,14 +57,14 @@ func GetPluginServer(cfg *jcom.JovianDSSCfg, l *logrus.Entry, netType *string, a
 	if *netType == "unix" {
 		if err := os.Remove(*addr); err != nil && !os.IsNotExist(err) {
-			s.l.Warnf("Unable to clear unix socket %s. Error: %s", *addr, err)
-			return nil, err
+			return nil, fmt.Errorf("unable to clear unix socket %s: %w", *addr, err)
 		}
 	}
 
+	// The errors are returned, not logged: main logs the one that ends the
+	// process.
 	listener, err := net.Listen(*netType, *addr)
 	s.listener = &listener
 	if err != nil {
-		s.l.Warnf("Unable to start listening socket %s %s. Error %s", *netType, *addr, err)
-		return nil, err
+		return nil, fmt.Errorf("unable to start listening socket %s %s: %w", *netType, *addr, err)
 	}
 
@@ -88,6 +89,5 @@ func GetPluginServer(cfg *jcom.JovianDSSCfg, l *logrus.Entry, netType *string, a
 
 		} else {
-			l.Warnf("Unable to create Controller Plugin: %s", err)
-			return nil, err
+			return nil, fmt.Errorf("unable to create Controller Plugin: %w", err)
 		}
 
@@ -96,6 +96,5 @@ func GetPluginServer(cfg *jcom.JovianDSSCfg, l *logrus.Entry, netType *string, a
 	if nodeSrv {
 		if np, err := jnode.GetNodePlugin(l); err != nil {
-			l.Warnf("Unable to create Node Plugin: %s", err.Error())
-			return nil, err
+			return nil, fmt.Errorf("unable to create Node Plugin: %w", err)
 		} else {
 			l.Debug("Register Node Plugin")
@@ -109,10 +108,6 @@ func GetPluginServer(cfg *jcom.JovianDSSCfg, l *logrus.Entry, netType *string, a
 
 func (s *PluginServer) Run() (err error) {
-	err = s.server.Serve(*s.listener)
-	if err != nil {
-		s.l.WithFields(logrus.Fields{
-			"func": "Run",
-		}).Warnf("Unable to start listening on socket: %s", err)
-		return err
+	if err = s.server.Serve(*s.listener); err != nil {
+		return fmt.Errorf("unable to serve on socket: %w", err)
 	}
 	return nil
```

**[impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot](#impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot)**, stage 4. It replaces the branch that the diff of [impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool) wires to the search, and finds the snapshot through `FindSnapshot`. The diff answers an empty list for a snapshot of a volume whose name the plugin does not read. The item answers it with the IDs of `SnapshotID` and `SourceVolumeID`, and finds it through `SnapshotByID` ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)); the implementation follows the item. Merged after stage 3, keep stage 3's checks of both IDs before the search, and read the ID with its state. It calls `jcom.CSINameOf` of the names diff.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -824,29 +824,33 @@ func (cp *ControllerPlugin) ListSnapshots(ctx context.Context, req *csi.ListSnap
 		}
 	} else if len(snapshotId) > 0 {
-		if sd, err := jdrvr.NewSnapshotDescFromCSIID(snapshotId); err != nil {
+		l.Debugf("get snapshot %s", snapshotId)
+		sd, err := jdrvr.NewSnapshotDescFromCSIID(snapshotId)
+		if err != nil {
 			return nil, err
-		} else {
-			ld := sd.GetVD()
-			if len(sourceVolumeId) > 0 && sourceVolumeId != ld.CSIID() {
-				return nil, status.Errorf(codes.FailedPrecondition, "Specified snapshot %s with id %s is not related to volume %s with id %s", sd.Name(), sd.CSIID(), ld.Name(), ld.CSIID())
-			}
-			if snap, rErr := cp.d.GetSnapshot(ctx, cp.pool, ld, sd); rErr != nil {
-				if jrest.ErrCode(rErr) == jrest.RestErrorResourceDNE {
-					return nil, status.Error(codes.InvalidArgument, rErr.Error())
-				}
-
-				entry := csi.ListSnapshotsResponse_Entry{
-					Snapshot: &csi.Snapshot{
-						SnapshotId:     sd.CSIID(),
-						SourceVolumeId: ld.CSIID(),
-						CreationTime:   timestamppb.New(snap.Creation),
-						ReadyToUse:     true,
-					},
-				}
-				resp.Entries = append(resp.Entries, &entry)
-			}
 		}
-
-		l.Debugf("get snapshot %s", snapshotId)
+		// the search of the pool gives the snapshot and the volume it belongs to
+		snap, found, rErr := cp.d.FindSnapshot(ctx, cp.pool, sd.SDS())
+		if rErr != nil {
+			return nil, status.Errorf(codes.Internal, "Unable to complete listing request: %s", rErr.Error())
+		}
+		// A snapshot that does not exist, or one of another volume than the
+		// source volume the request names: no snapshot passes both filters.
+		if !found || (len(sourceVolumeId) > 0 && sourceVolumeId != snap.Parent.Name) {
+			return &resp, nil
+		}
+		// A snapshot of a volume whose name the plugin does not read: its
+		// entry would name a source volume that the other calls refuse.
+		if _, _, perr := jcom.CSINameOf("v", snap.Parent.Name); perr != nil {
+			return &resp, nil
+		}
+		resp.Entries = append(resp.Entries, &csi.ListSnapshotsResponse_Entry{
+			Snapshot: &csi.Snapshot{
+				SnapshotId:     sd.CSIID(),
+				SourceVolumeId: snap.Parent.Name, // a volume's ID is its name
+				CreationTime:   timestamppb.New(snap.Properties.GetCreation()),
+				ReadyToUse:     true,
+			},
+		})
+		return &resp, nil
 	} else {
 		l.Debugln("listing all snapshots")
@@ -868,5 +872,4 @@ func (cp *ControllerPlugin) ListSnapshots(ctx context.Context, req *csi.ListSnap
 		}
 	}
-	return nil, nil
 }
 
```

**[impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source)**, stage 4. One helper, `listedSource`, takes the place of the two copies in `listers.go`. Merged after the diff of the intermediate snapshot of stage 3, `listedSource` asks `jdrvr.IsIntermediateSnapshotOf` with a descriptor of the listed volume (`NewVolumeDescFromVDS`), in place of `osnapshot == name`: the merge applies cleanly and does not show it.

```diff
--- a/pkg/controller/listers.go
+++ b/pkg/controller/listers.go
@@ -189,30 +189,4 @@ func completeListResponseFromVolume(ctx context.Context, lsr *csi.ListVolumesRes
 				continue
 			}
-			var contentSource *csi.VolumeContentSource
-
-			osds := v.OriginSnapshot()
-			if len(osds) > 0 {
-				if jdrvr.IsSDS(osds) {
-					if sd, err := jdrvr.NewSnapshotDescFromSDS(vd, osds); err != nil {
-						contentSource = &csi.VolumeContentSource{
-							Type: &csi.VolumeContentSource_Snapshot{
-								Snapshot: &csi.VolumeContentSource_SnapshotSource{
-									SnapshotId: sd.CSIID(),
-								},
-							},
-						}
-					}
-				} else if jdrvr.IsVDS(osds) {
-					if vd, err := jdrvr.NewVolumeDescFromVDS(osds); err == nil {
-						contentSource = &csi.VolumeContentSource{
-							Type: &csi.VolumeContentSource_Volume{
-								Volume: &csi.VolumeContentSource_VolumeSource{
-									VolumeId: vd.CSIID(),
-								},
-							},
-						}
-					}
-				}
-			}
 
 			entries[i] = &csi.ListVolumesResponse_Entry{
@@ -220,5 +194,5 @@ func completeListResponseFromVolume(ctx context.Context, lsr *csi.ListVolumesRes
 					CapacityBytes: v.GetSize(),
 					VolumeId:      vd.CSIID(),
-					ContentSource: contentSource,
+					ContentSource: listedSource(v.Name, v.OriginVolume(), v.OriginSnapshot()),
 				},
 			}
@@ -235,30 +209,4 @@ func completeListResponseFromVolume(ctx context.Context, lsr *csi.ListVolumesRes
 				continue
 			}
-			var contentSource *csi.VolumeContentSource
-
-			osds := v.OriginSnapshot()
-			if len(osds) > 0 {
-				if jdrvr.IsSDS(osds) {
-					if sd, err := jdrvr.NewSnapshotDescFromSDS(vd, osds); err != nil {
-						contentSource = &csi.VolumeContentSource{
-							Type: &csi.VolumeContentSource_Snapshot{
-								Snapshot: &csi.VolumeContentSource_SnapshotSource{
-									SnapshotId: sd.CSIID(),
-								},
-							},
-						}
-					}
-				} else if jdrvr.IsVDS(osds) {
-					if vd, err := jdrvr.NewVolumeDescFromVDS(osds); err == nil {
-						contentSource = &csi.VolumeContentSource{
-							Type: &csi.VolumeContentSource_Volume{
-								Volume: &csi.VolumeContentSource_VolumeSource{
-									VolumeId: vd.CSIID(),
-								},
-							},
-						}
-					}
-				}
-			}
 
 			entries[i] = &csi.ListVolumesResponse_Entry{
@@ -266,5 +214,5 @@ func completeListResponseFromVolume(ctx context.Context, lsr *csi.ListVolumesRes
 					CapacityBytes: v.GetSize(),
 					VolumeId:      vd.CSIID(),
-					ContentSource: contentSource,
+					ContentSource: listedSource(v.Name, v.OriginVolume(), v.OriginSnapshot()),
 				},
 			}
@@ -276,2 +224,34 @@ func completeListResponseFromVolume(ctx context.Context, lsr *csi.ListVolumesRes
 	return nil
 }
+
+// listedSource gives the source of the listed volume name from its origin,
+// <ovolume>@<osnapshot>, and nil for a volume that has no origin or one that
+// the plugin does not read. The ID of a source volume is reported only when
+// the plugin reads that volume's name, so that no other call refuses it.
+func listedSource(name, ovolume, osnapshot string) *csi.VolumeContentSource {
+	if len(ovolume) == 0 || len(osnapshot) == 0 {
+		return nil
+	}
+	ovd, err := jdrvr.NewVolumeDescFromVDS(ovolume)
+	if err != nil {
+		return nil
+	}
+	if osnapshot == name {
+		// the intermediate snapshot of a clone carries the clone's own name
+		return &csi.VolumeContentSource{
+			Type: &csi.VolumeContentSource_Volume{
+				Volume: &csi.VolumeContentSource_VolumeSource{VolumeId: ovd.CSIID()},
+			},
+		}
+	}
+	// a snapshot of the origin volume, whose ID is its name
+	sd, err := jdrvr.NewSnapshotDescFromSDS(ovd, osnapshot)
+	if err != nil {
+		return nil
+	}
+	return &csi.VolumeContentSource{
+		Type: &csi.VolumeContentSource_Snapshot{
+			Snapshot: &csi.VolumeContentSource_SnapshotSource{SnapshotId: sd.CSIID()},
+		},
+	}
+}
```

**[impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build)**, stage 4. It also takes out the check of the volume context (`pkg/controller/controllerplugin.go:1024-1027`), which tested the capabilities a second time. It removes the field `vCap` and the variable `supported`, which the lists of the builds replace. A capability without an access mode keeps its access type. GetCapacity answers 0 to a capability the build does not support. It breaks `TestCreateVolumeWhenTheVolumeCannotBeRead` (`pkg/controller/volumes_test.go:97`), whose capability has no access mode. The lists of the builds and `UnsupportedCapability` go into the new file `pkg/common/accessmodes.go`, and ControllerPublishVolume checks its capability with it ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)). `UnsupportedCapability` judges a capability without an access type by its mode alone: the item answers InvalidArgument to it outside ValidateVolumeCapabilities, and the implementation follows the item.

```diff
new file mode 100644
--- /dev/null
+++ b/pkg/common/accessmodes.go
@@ -0,0 +1,63 @@
+/*
+Copyright (c) 2026 Open-E, Inc.
+All Rights Reserved.
+
+Licensed under the Apache License, Version 2.0 (the "License"); you may
+not use this file except in compliance with the License. You may obtain
+a copy of the License at
+
+     http://www.apache.org/licenses/LICENSE-2.0
+
+Unless required by applicable law or agreed to in writing, software
+distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
+WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
+License for the specific language governing permissions and limitations
+under the License.
+*/
+
+package common
+
+import (
+	"fmt"
+
+	"github.com/container-storage-interface/spec/lib/go/csi"
+)
+
+// The access modes each build supports. A volume of the iSCSI build is a LUN
+// that one node logs in to. A volume of the NFS build is a share that every
+// node can mount (question 26). Neither build supports the block type.
+var (
+	iscsiAccessModes = []csi.VolumeCapability_AccessMode_Mode{
+		csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
+		csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY,
+	}
+	nfsAccessModes = []csi.VolumeCapability_AccessMode_Mode{
+		csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
+		csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY,
+		csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY,
+		csi.VolumeCapability_AccessMode_MULTI_NODE_SINGLE_WRITER,
+		csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER,
+	}
+)
+
+// UnsupportedCapability returns "" for a capability the build supports, and
+// otherwise a short reason that names the block type or the access mode. A
+// capability of neither type is judged by its access mode alone, and one
+// without an access mode has the mode UNKNOWN, which no build supports. The
+// reason names nothing else: the mount flags of a capability can hold a
+// password.
+func UnsupportedCapability(vc *csi.VolumeCapability) string {
+	if vc.GetBlock() != nil {
+		return "the access type block is not supported"
+	}
+	modes := iscsiAccessModes
+	if PluginProtocol == NFS {
+		modes = nfsAccessModes
+	}
+	for _, m := range modes {
+		if vc.GetAccessMode().GetMode() == m {
+			return ""
+		}
+	}
+	return fmt.Sprintf("the access mode %s is not supported", vc.GetAccessMode().GetMode())
+}
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -75,15 +75,10 @@ var supportedControllerCapabilities = []csi.ControllerServiceCapability_RPC_Type
 }
 
-// TODO: check https://kubernetes.io/docs/concepts/storage/persistent-volumes/#access-modes
-//
-//	and extend supported volume modes
-var supportedVolumeCapabilities = []csi.VolumeCapability_AccessMode_Mode{
-	// VolumeCapability_AccessMode_UNKNOWN,
-	csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
-	csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY,
-	// csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY,
-	// VolumeCapability_AccessMode_MULTI_NODE_SINGLE_WRITER,
-	// VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER,
-
+// defaultVolumeCapability is checked in place of a capability with neither
+// an access type nor an access mode, and of a request without capabilities,
+// in ValidateVolumeCapabilities (question 31).
+var defaultVolumeCapability = &csi.VolumeCapability{
+	AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
+	AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
 }
 
@@ -110,5 +105,4 @@ type ControllerPlugin struct {
 	// iscsiEndpoint    []*rest.StorageInterface
 	capabilities []*csi.ControllerServiceCapability
-	vCap         []*csi.VolumeCapability
 }
 
@@ -521,9 +515,13 @@ func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVol
 	}
 
-	// TODO: process volume capabilities
 	caps := req.GetVolumeCapabilities()
 	if caps == nil {
 		return nil, status.Error(codes.InvalidArgument, "Volume Capabilities missing in request")
 	}
+	for i, c := range caps {
+		if reason := jcom.UnsupportedCapability(c); reason != "" {
+			return nil, status.Errorf(codes.InvalidArgument, "Volume capability %d: %s", i, reason)
+		}
+	}
 
 	// volumeSize := req.GetCapacityRange().GetRequiredBytes()
@@ -906,4 +904,8 @@ func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *cs
 	}
 
+	if reason := jcom.UnsupportedCapability(req.GetVolumeCapability()); reason != "" {
+		return nil, status.Errorf(codes.InvalidArgument, "Volume capability: %s", reason)
+	}
+
 	//////////////////////////////////////////////////////////////////////////////
 
@@ -982,5 +984,4 @@ func (cp *ControllerPlugin) ValidateVolumeCapabilities(ctx context.Context, req
 
 	ctx = jcom.WithLogger(ctx, l)
-	supported := true
 
 	vd, err := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId())
@@ -999,36 +1000,38 @@ func (cp *ControllerPlugin) ValidateVolumeCapabilities(ctx context.Context, req
 	}
 
+	// A capability without an access mode keeps its access type and is
+	// checked with the access mode SINGLE_NODE_WRITER. A request without
+	// capabilities, and a capability with neither, are checked as the
+	// default volume capability (question 31).
 	vcap := req.GetVolumeCapabilities()
-
-	if vcap == nil {
-		return nil, status.Error(codes.InvalidArgument, "Volume capabilities where not specified")
+	if len(vcap) == 0 {
+		vcap = []*csi.VolumeCapability{defaultVolumeCapability}
 	}
-
-	for _, c := range vcap {
-		m := c.GetAccessMode()
-		pass := false
-		for _, mode := range supportedVolumeCapabilities {
-			if mode == m.Mode {
-				pass = true
+	checked := make([]*csi.VolumeCapability, 0, len(vcap))
+	for i, c := range vcap {
+		if c.GetAccessMode() == nil {
+			if c.GetBlock() == nil && c.GetMount() == nil {
+				c = defaultVolumeCapability
+			} else {
+				c = &csi.VolumeCapability{
+					AccessType: c.GetAccessType(),
+					AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
+				}
 			}
 		}
-		if pass == false {
-			supported = false
-			break
+		if reason := jcom.UnsupportedCapability(c); reason != "" {
+			// nothing is confirmed, and the message names the first
+			// capability that the build does not support
+			return &csi.ValidateVolumeCapabilitiesResponse{
+				Message: fmt.Sprintf("Volume capability %d: %s", i, reason),
+			}, nil
 		}
-	}
-
-	if supported != true {
-	}
-
-	vCtx := req.GetVolumeContext()
-	if vcap == nil {
-		return nil, status.Error(codes.InvalidArgument, "Volume context where not specified")
+		checked = append(checked, c)
 	}
 
 	resp := &csi.ValidateVolumeCapabilitiesResponse{
 		Confirmed: &csi.ValidateVolumeCapabilitiesResponse_Confirmed{
-			VolumeCapabilities: cp.vCap,
-			VolumeContext:      vCtx,
+			VolumeCapabilities: checked,
+			VolumeContext:      req.GetVolumeContext(),
 		},
 	}
@@ -1064,5 +1067,17 @@ func (cp *ControllerPlugin) GetCapacity(ctx context.Context, req *csi.GetCapacit
 	l.Debugf("Received get capacity request with context %+v", ctx)
 
-	// TODO: add capability check
+	// The capacity for a capability that the build does not support is 0:
+	// the specification asks GetCapacity to take the capabilities into
+	// consideration.
+	for i, c := range req.GetVolumeCapabilities() {
+		if reason := jcom.UnsupportedCapability(c); reason != "" {
+			l.Debugf("Volume capability %d: %s; the available capacity is 0", i, reason)
+			return &csi.GetCapacityResponse{
+				AvailableCapacity: 0,
+				MinimumVolumeSize: wrapperspb.Int64(minSupportedVolumeSize),
+			}, nil
+		}
+	}
+
 	pool, rErr := cp.d.GetPool(ctx, cp.pool)
 	if rErr != nil {
```

**[impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size)**, stage 4. The names `volumeSize`, `defaultVolumeSize`, `sourceFits`, `SetVolumeSize` and `SetNASVolumeQuota` are proposals. Three refusals of a NAS quota have no kind in the catalogue yet, and read as FailureUnknown. The tests of the catalogue (`pkg/rest/errors_test.go:213-216`) need a recorded reply for each new call. The size of a snapshot source is read once the search of stage 3 has given the descriptor its volume. `VolumeComply` keeps its order here: the item compares the source before the size, and grows a volume of the right source that is too small ([question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size)), and the implementation follows the item. The diff calls `volumeSize` for every request, before `VolumeComply`, so it refuses a range that holds no whole configured block for a source too, and it grows a source to that size. The item compares an existing volume first, calls `volumeSize` only for a volume made without a source, keeps for a source the refusals above the limit and above `maxVolumeSize`, which also keeps the rounding from overflowing, decides a source's OutOfRange where `sourceFits` runs, before the clone, and rounds a source's grow to the source's own block size, and the implementation follows the item ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)). Left out for length: the field `blockSize` of `ControllerPlugin`, the key `blocksize` of `ISCSIEndpointCfg` with its default and its check at setup, and the `Blocksize` of the iSCSI driver's create, the argument of the block size to `NewJovianDSSCSIISCSiDriver`, the NFS build's 64 KiB, the commented key in the example configurations, the rounding of a source's grow, and of a repeated create's, to the source's own block size and only when it grows, the comparison of an existing volume before the refusal of a range, the optional read of a volume's block size into `GeneralVolume` with its fallback of 1 MiB, and the read of the key before the driver is made, which the item gives ([question 105](#105-td_plugin_volume_size_rounded_to_configured_block_size)). `maxVolumeSize`, `sizeFixedAtCreate` and `BlockSize` are proposals too. `sourceFits` also refuses, in the iSCSI build, a volume larger than its source that would be staged read-only, and its comment and that of `sizeFixedAtCreate` give the reason in full ([question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range)).

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -60,6 +60,103 @@ const (
 const (
 	minSupportedVolumeSize = 16 * mib
+	defaultVolumeSize      = 1024 * mib // a volume whose request requires no size (question 63)
+	maxVolumeSize          = int64(1 << 60) // 1 EiB, far above any pool; keeps the rounding from overflowing
 )
 
+// volumeSize chooses the size of a new volume, in the one place where it is
+// chosen, from the capacity range of its request, in whole blocks of block
+// bytes.
+func volumeSize(capr *csi.CapacityRange, block int64) (int64, error) {
+	if block <= 0 {
+		block = 64 * kib // the default, for a plugin built without its setup
+	}
+	required, limit := capr.GetRequiredBytes(), capr.GetLimitBytes()
+	var size int64
+	switch {
+	case limit > 0 && limit < minSupportedVolumeSize:
+		return 0, status.Errorf(codes.OutOfRange, "Volume size must be at least %d bytes, and the limit is %d", minSupportedVolumeSize, limit)
+	case limit > 0 && required > limit:
+		return 0, status.Errorf(codes.OutOfRange, "Required size %d is above the limit %d", required, limit)
+	case required > maxVolumeSize:
+		return 0, status.Errorf(codes.OutOfRange, "Required size %d is above the largest size %d the plugin makes", required, maxVolumeSize)
+	case required > 0:
+		size = max(required, minSupportedVolumeSize)
+	case limit > 0:
+		size = min(defaultVolumeSize, limit)
+	default:
+		size = defaultVolumeSize
+	}
+	// JovianDSS rounds the size of a zvol down to whole blocks, and the
+	// provisioner deletes a volume smaller than its claim and tries again.
+	// The size goes up to whole blocks of the block size the plugin sends
+	// with the create, the key blocksize, so a claim in decimal units, such
+	// as 1G, gets a volume no smaller (questions 98 and 105).
+	size = (size + block - 1) / block * block
+	if limit > 0 && size > limit {
+		// the largest whole block within the limit, if it holds the request
+		size = limit / block * block
+		if size < max(required, minSupportedVolumeSize) {
+			return 0, status.Errorf(codes.OutOfRange, "No size of whole blocks of %d bytes lies between the required %d bytes and the limit %d", block, required, limit)
+		}
+	}
+	return size, nil
+}
+
+// sourceFits refuses a size that a volume made from a source cannot have.
+//
+// A limit below the size of the source: the plugin does not shrink a
+// volume.
+//
+// A required size above the size of the source, when sizeFixed says that
+// the file system of the new volume is not grown at its stage
+// (question 88). CSI v1.9.0, CreateVolume, gives a plugin two ways with a
+// volume asked to be larger than its snapshot or its source volume: refuse
+// the call with OUT_OF_RANGE, or provide a volume that, "when presented to
+// a workload by NodePublish call, has both the requested (larger) size and
+// contains data from the snapshot (or original volume)", and "resize the
+// filesystem of the newly created volume at (or before) the NodePublish
+// call". The plugin grows the volume on JovianDSS in createNewVolume
+// (question 66), and its file system at NodeStageVolume (question 81).
+// The node stages a volume of SINGLE_NODE_READER_ONLY read-only, and a grow
+// of its file system would write to a volume the CO asked to be read-only,
+// so the node does not grow it. Its pod would see the size of the source,
+// where this call answered the larger size, and the specification allows
+// no such answer. So the call refuses it with OUT_OF_RANGE, before anything
+// is made. Kubernetes never sends SINGLE_NODE_READER_ONLY: a claim's
+// ReadOnlyMany is MULTI_NODE_READER_ONLY, which the iSCSI build does not
+// support. The refusal reaches csi-sanity and other COs only.
+func sourceFits(srcSize int64, capr *csi.CapacityRange, sizeFixed bool) error {
+	if limit := capr.GetLimitBytes(); limit > 0 && srcSize > limit {
+		return status.Errorf(codes.OutOfRange, "The source holds %d bytes, more than the limit %d", srcSize, limit)
+	}
+	if required := capr.GetRequiredBytes(); sizeFixed && required > srcSize {
+		return status.Errorf(codes.OutOfRange,
+			"The source holds %d bytes, less than the required %d, and a volume of SINGLE_NODE_READER_ONLY is staged read-only, so its file system cannot be grown to that size",
+			srcSize, required)
+	}
+	return nil
+}
+
+// sizeFixedAtCreate tells whether a volume made with these capabilities
+// shows its pod a file system of the size it has at create (question 88).
+// In the iSCSI build, the node stages a capability of SINGLE_NODE_READER_ONLY
+// read-only, and NodeStageVolume does not grow a read-only file system. A
+// later stage may use any capability of the request, so one such capability
+// is enough. The NFS build grows a NAS volume by its quota, which a
+// read-only mount shows as well, so it is never fixed. The mount flag ro
+// is not counted: question 104 makes such a volume, and its stage skips
+// the grow.
+func sizeFixedAtCreate(caps []*csi.VolumeCapability) bool {
+	if jcom.PluginProtocol != jcom.ISCSI {
+		return false
+	}
+	for _, c := range caps {
+		if c.GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY {
+			return true
+		}
+	}
+	return false
+}
+
 var supportedControllerCapabilities = []csi.ControllerServiceCapability_RPC_Type{
 	csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME,
@@ -346,5 +443,9 @@ func (cp *ControllerPlugin) getRandomPassword(l int) (s string) {
 // }
 
-func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.VolumeDesc, capr *csi.CapacityRange, vSource *csi.VolumeContentSource) (volumeSize int64, csierr error) {
+// createNewVolume makes the volume nvd: of size bytes, or from its source.
+// It returns the size the appliance holds for the new volume.
+// sizeFixed, from sizeFixedAtCreate, refuses a volume larger than its
+// source that its stage would not grow (question 88, sourceFits).
+func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.VolumeDesc, size int64, capr *csi.CapacityRange, vSource *csi.VolumeContentSource, sizeFixed bool) (int64, error) {
 	l := jcom.LFC(ctx)
 	l = l.WithFields(log.Fields{
@@ -354,4 +455,5 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 
 	var err jrest.RestError = nil
+	var srcSize int64 // a volume made from a source starts with its size
 	if vSource != nil {
 		l.Debugf("Creating volume from source %+v", vSource)
@@ -361,6 +463,16 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 			sd, lerr := jdrvr.NewSnapshotDescFromCSIID(sourceSnapshotID)
 			if lerr == nil {
-				l.Debugf("Creating volume %s from snapshot %s", nvd.Name(), sd.Name())
-				err = cp.d.CreateVolumeFromSnapshot(ctx, cp.pool, sd, nvd)
+				var snap *jdrvr.GeneralSnapshot
+				if snap, err = cp.d.GetSnapshot(ctx, cp.pool, sd.GetVD(), sd); err == nil {
+					if snap == nil {
+						return 0, status.Errorf(codes.Internal, "No data of snapshot %s", sd.Name())
+					}
+					srcSize = snap.GetSize()
+					if ferr := sourceFits(srcSize, capr, sizeFixed); ferr != nil {
+						return 0, ferr
+					}
+					l.Debugf("Creating volume %s from snapshot %s", nvd.Name(), sd.Name())
+					err = cp.d.CreateVolumeFromSnapshot(ctx, cp.pool, sd, nvd)
+				}
 			} else {
 				return 0, status.Error(codes.InvalidArgument, fmt.Sprintf("Unable to identify snapshot source %s", sourceSnapshotID))
@@ -373,6 +485,16 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 			vd, csierr := jdrvr.NewVolumeDescFromVDS(sourceVolumeID)
 			if csierr == nil {
-				l.Debugf("Creating volume %s from volume %s", nvd.Name(), vd.Name())
-				err = cp.d.CreateVolumeFromVolume(ctx, cp.pool, vd, nvd)
+				var src *jdrvr.GeneralVolume
+				if src, err = cp.d.GetVolume(ctx, cp.pool, vd); err == nil {
+					if src == nil {
+						return 0, status.Errorf(codes.Internal, "No data of volume %s", vd.Name())
+					}
+					srcSize = src.GetSize()
+					if ferr := sourceFits(srcSize, capr, sizeFixed); ferr != nil {
+						return 0, ferr
+					}
+					l.Debugf("Creating volume %s from volume %s", nvd.Name(), vd.Name())
+					err = cp.d.CreateVolumeFromVolume(ctx, cp.pool, vd, nvd)
+				}
 			} else {
 				return 0, status.Error(codes.InvalidArgument, fmt.Sprintf("Unable to identify volume source %s", sourceVolumeID))
@@ -383,15 +505,6 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 		}
 	} else {
-		l.Debugf("required bytes %d, limit bytes %d", capr.GetRequiredBytes(), capr.GetLimitBytes())
-
-		if capr.GetLimitBytes() == capr.GetRequiredBytes() {
-			volumeSize = capr.GetLimitBytes()
-		} else if capr.GetRequiredBytes() < minSupportedVolumeSize {
-			volumeSize = minSupportedVolumeSize
-		} else {
-			volumeSize = capr.GetRequiredBytes()
-		}
-
-		err = cp.d.CreateVolume(ctx, cp.pool, nvd, capr.GetRequiredBytes(), capr.GetLimitBytes())
+		l.Debugf("size %d, limit bytes %d", size, capr.GetLimitBytes())
+		err = cp.d.CreateVolume(ctx, cp.pool, nvd, size, capr.GetLimitBytes())
 	}
 
@@ -410,8 +523,30 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 	case jrest.RestErrorOk:
 		l.Debugf("Volume %s created", nvd.Name())
-		return volumeSize, nil
 	default:
 		return 0, status.Error(codes.Internal, err.Error())
 	}
+
+	// A volume made from a source is grown to the size chosen for the
+	// request, in whole blocks (questions 66 and 105). When the grow fails, the
+	// volume this call made goes, so that a retry starts from nothing
+	// (question 74).
+	if required := capr.GetRequiredBytes(); vSource != nil && required > srcSize {
+		if rerr := cp.d.ResizeVolume(ctx, cp.pool, nvd, size); rerr != nil {
+			if derr := cp.d.DeleteVolume(ctx, cp.pool, nvd); derr != nil {
+				l.Warnf("Unable to delete volume %s that failed to grow: %s", nvd.Name(), derr.Error())
+			}
+			return 0, status.Errorf(codes.Internal, "Unable to grow volume %s to %d bytes: %s", nvd.Name(), size, rerr.Error())
+		}
+	}
+
+	// the size the appliance holds for the new volume
+	v, rerr := cp.d.GetVolume(ctx, cp.pool, nvd)
+	if rerr != nil {
+		return 0, status.Errorf(codes.Internal, "Unable to read the size of volume %s: %s", nvd.Name(), rerr.Error())
+	}
+	if v == nil {
+		return 0, status.Errorf(codes.Internal, "No data of volume %s", nvd.Name())
+	}
+	return v.GetSize(), nil
 }
 
@@ -452,9 +587,9 @@ func (cp *ControllerPlugin) VolumeComply(ctx context.Context, vd *jdrvr.VolumeDe
 	if caprage != nil {
 		if minSize := caprage.GetRequiredBytes(); minSize > 0 && minSize > vdata.GetSize() {
-			return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s have size %d that is less then minimal requested limit %d", vd.Name(), caprage.GetRequiredBytes(), minSize)
+			return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s have size %d that is less then minimal requested limit %d", vd.Name(), s, minSize)
 		}
 
 		if maxSize := caprage.GetLimitBytes(); maxSize > 0 && maxSize < vdata.GetSize() {
-			return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s have size %d that is more then upper limit %d", vd.Name(), caprage.GetRequiredBytes(), maxSize)
+			return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s have size %d that is more then upper limit %d", vd.Name(), s, maxSize)
 		}
 	}
@@ -502,8 +637,10 @@ func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVol
 	l.Debugf("Receiver create volume request with context %+v", ctx)
 	var err error
+	// Both replies name the source of the request, which VolumeComply checks
+	// for a volume that exists, and the size the appliance holds.
 	out := csi.CreateVolumeResponse{
 		Volume: &csi.Volume{
-			CapacityBytes: req.GetCapacityRange().GetRequiredBytes(),
 			VolumeContext: req.GetParameters(),
+			ContentSource: req.GetVolumeContentSource(),
 		},
 	}
@@ -527,11 +664,7 @@ func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVol
 	}
 
-	// volumeSize := req.GetCapacityRange().GetRequiredBytes()
-	maxVSize := req.GetCapacityRange().GetLimitBytes()
-
-	if maxVSize > 0 {
-		if maxVSize < minSupportedVolumeSize {
-			return nil, status.Error(codes.OutOfRange, fmt.Sprintf("Volume size must be at least %d bytes", minSupportedVolumeSize))
-		}
+	size, err := volumeSize(req.GetCapacityRange(), cp.blockSize)
+	if err != nil {
+		return nil, err
 	}
 
@@ -554,5 +687,5 @@ func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVol
 	}
 
-	if vSize, err := cp.createNewVolume(ctx, nvid, req.GetCapacityRange(), req.GetVolumeContentSource()); err != nil {
+	if vSize, err := cp.createNewVolume(ctx, nvid, size, req.GetCapacityRange(), req.GetVolumeContentSource(), sizeFixedAtCreate(req.GetVolumeCapabilities())); err != nil {
 		return nil, err
 	} else {
--- a/pkg/driver/driver.go
+++ b/pkg/driver/driver.go
@@ -33,4 +33,7 @@ type CSIDriver interface {
 	// Volume operations
 	CreateVolume(ctx context.Context, pool string, vd *VolumeDesc, requiredBytes int64, limitBytes int64) jrest.RestError
+	// ResizeVolume sets the size of a volume that exists, in bytes. The
+	// controller calls it only to grow a volume it made from a source.
+	ResizeVolume(ctx context.Context, pool string, vd *VolumeDesc, size int64) jrest.RestError
 	DeleteVolume(ctx context.Context, pool string, vd *VolumeDesc) jrest.RestError
 	GetVolume(ctx context.Context, pool string, vd *VolumeDesc) (*GeneralVolume, jrest.RestError)
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -70,17 +70,10 @@ func (d *CSIISCSiDriver) cloneLUN(ctx context.Context, pool string, source LunDe
 }
 
+// CreateVolume makes a zvol of requiredBytes: the controller chooses the
+// size, and limitBytes is not read.
 func (d *CSIISCSiDriver) CreateVolume(ctx context.Context, pool string, nvd *VolumeDesc, requiredBytes int64, limitBytes int64) jrest.RestError {
-	var volumeSize int64
-	if limitBytes == requiredBytes {
-		volumeSize = limitBytes
-	} else if requiredBytes < minSupportedVolumeSize {
-		volumeSize = minSupportedVolumeSize
-	} else {
-		volumeSize = requiredBytes
-	}
-
 	vd := jrest.CreateVolumeDescriptor{
 		Name: nvd.VDS(),
-		Size: fmt.Sprintf("%d", volumeSize),
+		Size: fmt.Sprintf("%d", requiredBytes),
 	}
 
@@ -88,4 +81,10 @@ func (d *CSIISCSiDriver) CreateVolume(ctx context.Context, pool string, nvd *Vol
 }
 
+// ResizeVolume sets the size of the zvol. A thin zvol stays thin, and the
+// reservation of a thick one grows with it.
+func (d *CSIISCSiDriver) ResizeVolume(ctx context.Context, pool string, vd *VolumeDesc, size int64) jrest.RestError {
+	return d.re.SetVolumeSize(ctx, pool, vd.VDS(), size)
+}
+
 func (d *CSIISCSiDriver) CreateVolumeFromSnapshot(ctx context.Context, pool string, sd *SnapshotDesc, nvd *VolumeDesc) jrest.RestError {
 	clonedata := jrest.CloneVolumeDescriptor{Name: nvd.VDS(), Snapshot: sd.SDS()}
--- a/pkg/driver/nfs_driver.go
+++ b/pkg/driver/nfs_driver.go
@@ -122,4 +122,9 @@ func (d *CSINFSDriver) CreateVolume(ctx context.Context, pool string, nvd *Volum
 }
 
+// ResizeVolume sets the quota of the NAS volume, as CreateVolume sets it.
+func (d *CSINFSDriver) ResizeVolume(ctx context.Context, pool string, vd *VolumeDesc, size int64) jrest.RestError {
+	return d.re.SetNASVolumeQuota(ctx, pool, vd.VDS(), size)
+}
+
 // createShare makes the NFS share of the NAS volume name, with the path
 // <pool>/<name>/<name>. When the appliance answers that a share of that
--- a/pkg/rest/error_catalogue.go
+++ b/pkg/rest/error_catalogue.go
@@ -618,4 +618,11 @@ var createVolumeErrors = []errorEntry{
 }
 
+// SetVolumeSize, PUT pools/<poolname>/volumes/<volumename>, with the size
+// alone. Only a grow was recorded, and the plugin sends no other.
+var setVolumeSizeErrors = []errorEntry{
+	kindZfsResourceError1ZfsResourceNotFoundInThis_3b952d.means(RestErrorResourceDNE), // the volume is missing, as for its GET
+	kindValidationError_6317af.means(RestErrorFailureUnknown),
+}
+
 // DeleteVolume, DELETE pools/<poolname>/volumes/<volumename>.
 var deleteVolumeErrors = []errorEntry{
@@ -850,4 +857,13 @@ var createNASVolumeErrors = []errorEntry{
 }
 
+// SetNASVolumeQuota, PUT pools/<poolname>/nas-volumes/<datasetname>, with the
+// quota alone. The refusals of a quota (errno 1000 for a suffix or 0, errno
+// 80 below the used space) have no kind in the catalogue yet: each reads as
+// FailureUnknown, the code of an error not in the table.
+var setNASVolumeQuotaErrors = []errorEntry{
+	kindZfsResourceError1ZfsResourceNotFoundInThis_3b952d.means(RestErrorResourceDNE), // the volume is missing, as for its GET
+	kindValidationError_6317af.means(RestErrorFailureUnknown),
+}
+
 // DeleteNASVolume, DELETE pools/<poolname>/nas-volumes/<datasetname>.
 var deleteNASVolumeErrors = []errorEntry{
@@ -1022,4 +1038,5 @@ var errorCatalogue = map[string][]errorEntry{
 	"GetVolume":                    getVolumeErrors,
 	"CreateVolume":                 createVolumeErrors,
+	"SetVolumeSize":                setVolumeSizeErrors,
 	"DeleteVolume":                 deleteVolumeErrors,
 	"GetVolumesEntries":            getVolumesEntriesErrors,
@@ -1039,4 +1056,5 @@ var errorCatalogue = map[string][]errorEntry{
 	"GetNASVolume":                 getNASVolumeErrors,
 	"CreateNASVolume":              createNASVolumeErrors,
+	"SetNASVolumeQuota":            setNASVolumeQuotaErrors,
 	"DeleteNASVolume":              deleteNASVolumeErrors,
 	"GetNASVolumesEntries":         getNASVolumesEntriesErrors,
--- a/pkg/rest/nas_volumes.go
+++ b/pkg/rest/nas_volumes.go
@@ -3,4 +3,5 @@ package rest
 import (
 	"context"
+	"fmt"
 )
 
@@ -15,4 +16,12 @@ func (s *RestEndpoint) CreateNASVolume(ctx context.Context, pool string, desc *C
 }
 
+// SetNASVolumeQuota sets the quota of a NAS volume, in bytes. The appliance
+// changes only the keys it is sent, and a refused value changes nothing.
+func (s *RestEndpoint) SetNASVolumeQuota(ctx context.Context, pool string, vname string, quota int64) RestError {
+	path := apiPath("/pools/%s/nas-volumes/%s", pool, vname)
+	data := SetNASVolumeQuotaDescriptor{Quota: fmt.Sprintf("%d", quota)}
+	return s.request(ctx, "PUT", path, data, setNASVolumeQuotaErrors, CodeCreated)
+}
+
 func (s *RestEndpoint) DeleteNASVolume(ctx context.Context, pool string, nvds string) RestError {
 	path := apiPath("/pools/%s/nas-volumes/%s", pool, nvds)
--- a/pkg/rest/reqtypes.go
+++ b/pkg/rest/reqtypes.go
@@ -117,4 +117,10 @@ type CreateVolumeDescriptor struct {
 }
 
+// SetVolumeSizeDescriptor is the body of PUT pools/<pool>/volumes/<volume>
+// that sets the size of a volume: the size in bytes, as a string of digits.
+type SetVolumeSizeDescriptor struct {
+	Size string `json:"size"`
+}
+
 type DeleteVolumeDescriptor struct {
 	RecursivelyChildren *bool `json:"recursively_children,omitempty"`
@@ -222,4 +228,11 @@ type CreateNASVolumeDescriptor struct {
 }
 
+// SetNASVolumeQuotaDescriptor is the body of PUT
+// pools/<pool>/nas-volumes/<dataset> that sets the quota of a NAS volume:
+// the quota in bytes, as a string of digits.
+type SetNASVolumeQuotaDescriptor struct {
+	Quota string `json:"quota"`
+}
+
 type DeleteNASVolumeDescriptor struct {
 	RecursivelyChildren *bool `json:"recursively_children,omitempty"`
--- a/pkg/rest/storageapi.go
+++ b/pkg/rest/storageapi.go
@@ -143,4 +143,12 @@ func (s *RestEndpoint) CreateVolume(ctx context.Context, pool string, vol Create
 }
 
+// SetVolumeSize sets the size of a volume, in bytes. The body holds the size
+// alone: the appliance takes one key in each such request.
+func (s *RestEndpoint) SetVolumeSize(ctx context.Context, pool string, vname string, size int64) RestError {
+	path := apiPath("/pools/%s/volumes/%s", pool, vname)
+	data := SetVolumeSizeDescriptor{Size: fmt.Sprintf("%d", size)}
+	return s.request(ctx, "PUT", path, data, setVolumeSizeErrors, CodeCreated)
+}
+
 // DeleteVolume deletes a volume. The appliance refuses the delete of a
 // volume that has snapshots or clones.
```

**[impl_plugin_driver_clone_retry_makes_the_clone](#impl_plugin_driver_clone_retry_makes_the_clone)**, stage 4. Merged after the diff of the intermediate snapshot of stage 3, it conflicts in `CreateVolumeFromVolume`: keep `isn` as the snapshot's name throughout.

```diff
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -160,12 +160,17 @@ func (d *CSIISCSiDriver) CreateVolumeFromVolume(ctx context.Context, pool string
 	snapdata := jrest.CreateSnapshotDescriptor{SnapshotName: nvd.VDS()}
 
-	if err := d.re.CreateSnapshot(ctx, pool, vd.VDS(), &snapdata); err != nil {
-		code := err.GetCode()
-		// We are not able to create this snapshot for some reason
-
-		// Probably it was already created
-		if code == jrest.RestErrorResourceExists {
-			d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), nvd.VDS())
+	err = d.re.CreateSnapshot(ctx, pool, vd.VDS(), &snapdata)
+	if jrest.ErrCode(err) == jrest.RestErrorResourceExists {
+		// The snapshot carries the new volume's name, so only an earlier try
+		// of this request can have left it. It is replaced, and the clone
+		// then holds the source's data as of this call. When the appliance
+		// refuses to delete it, nothing is made.
+		l.Debugf("Replacing intermediate snapshot %s of volume %s left by an earlier try", nvd.VDS(), vd.VDS())
+		if derr := d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), nvd.VDS()); derr != nil {
+			return derr
 		}
+		err = d.re.CreateSnapshot(ctx, pool, vd.VDS(), &snapdata)
+	}
+	if err != nil {
 		return err
 	}
```

**[impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition](#impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition)**, stage 4.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -591,5 +591,7 @@ func (cp *ControllerPlugin) DeleteVolume(ctx context.Context, req *csi.DeleteVol
 		} else {
 			switch err.GetCode() {
-			case jrest.RestErrorResourceBusy:
+			case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
+				// The driver returns the code of the volume's own snapshots
+				// as it is when the cleanup of the intermediate ones fails.
 				return nil, status.Error(codes.FailedPrecondition, err.Error())
 			case jrest.RestErrorResourceDNE:
```

**[impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot](#impl_plugin_driver_delete_volume_removes_its_intermediate_snapshot)**, stage 4. It calls `IsIntermediateSnapshotOf` of the stage 3 diff of the intermediate snapshot.

```diff
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -256,17 +256,30 @@ func (d *CSIISCSiDriver) deleteLUN(ctx context.Context, pool string, vd *VolumeDesc) (err jrest.RestError) {
 	})
 
+	// The origin of a clone names the intermediate snapshot it was made
+	// from, which goes with it (question 97). The origin is read before the
+	// delete, since nothing holds it after.
+	v, gerr := d.re.GetVolume(ctx, pool, vd.VDS())
+	switch jrest.ErrCode(gerr) {
+	case jrest.RestErrorOk:
+	case jrest.RestErrorResourceDNE:
+		return nil
+	default:
+		return gerr
+	}
+
 	// force_umount false: a delete never detaches a zvol from its target;
 	// only DettachVolumeFromTarget does that.
 	forceUmount := false
 	deldata := jrest.DeleteVolumeDescriptor{ForceUmount: &forceUmount}
 	err = d.re.DeleteVolume(ctx, pool, vd.VDS(), deldata)
 
 	switch jrest.ErrCode(err) {
 	case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
 		break
 	case jrest.RestErrorResourceDNE:
 		return nil
 	case jrest.RestErrorOk:
+		d.removeSourceSnapshot(ctx, pool, vd, v)
 		return nil
 	default:
 		l.Debugf("Unable to delete lun %s, error had happaned %+v", vd.Name(), err.Error())
@@ -297,15 +310,42 @@ func (d *CSIISCSiDriver) deleteLUN(ctx context.Context, pool string, vd *VolumeDesc) (err jrest.RestError) {
 	err = d.re.DeleteVolume(ctx, pool, vd.VDS(), deldata)
 	switch jrest.ErrCode(err) {
 	case jrest.RestErrorOk, jrest.RestErrorResourceDNE:
+		d.removeSourceSnapshot(ctx, pool, vd, v)
 		return nil
 	case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
 		// still refused, with no snapshot to name: the appliance's own words
 		return jrest.GetError(jrest.RestErrorResourceBusy,
 			fmt.Sprintf("Volume %s is dependent upon by: %s", vd.Name(), err.Error()))
 	default:
 		return err
 	}
 }
+
+// removeSourceSnapshot deletes the intermediate snapshot that the deleted
+// volume vd was cloned from (question 97), as the Proxmox plugin deletes the
+// source snapshot of a clone with the clone. Only the snapshot named after
+// the clone goes, as IsIntermediateSnapshotOf tells: the CSI snapshot a
+// volume was restored from has another name, and stays. A snapshot that
+// another clone still uses is refused by JovianDSS, and stays. The volume is
+// gone either way, so a failure is logged and the call answers OK: the
+// cleanup of the source's DeleteVolume removes the snapshot later
+// (question 82).
+func (d *CSIISCSiDriver) removeSourceSnapshot(ctx context.Context, pool string, vd *VolumeDesc, v *jrest.ResourceVolume) {
+	if v == nil {
+		return
+	}
+	ovol, osnap := v.OriginVolume(), v.OriginSnapshot()
+	if ovol == "" || !IsIntermediateSnapshotOf(osnap, vd) {
+		return
+	}
+	forceUmount := false
+	deldata := jrest.DeleteSnapshotDescriptor{ForceUmount: &forceUmount}
+	switch err := d.re.DeleteSnapshot(ctx, pool, ovol, osnap, deldata); jrest.ErrCode(err) {
+	case jrest.RestErrorOk, jrest.RestErrorResourceDNE:
+	default:
+		jcom.LFC(ctx).Warnf("Volume %s is deleted, and its source snapshot %s@%s stays: %s", vd.Name(), ovol, osnap, err.Error())
+	}
+}
 
 func (d *CSIISCSiDriver) DeleteVolume(ctx context.Context, pool string, vid *VolumeDesc) jrest.RestError {
 	l := jcom.LFC(ctx)
```

**[impl_plugin_driver_delete_snapshot_judges_clones_by_their_form](#impl_plugin_driver_delete_snapshot_judges_clones_by_their_form)**, stage 4. It reads the forms with `jcom.CSINameOf` and the patterns of `pkg/common/names.go`, from stage 3. Stage 1 fixes the read of the error of a delete that succeeded, and this diff leaves that read as it is. It breaks `TestISCSIDeleteSnapshotCloneDeleteErrors` (`pkg/driver/delete_test.go:297-338`), whose clone `sp_1` is now kept.

```diff
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -517,62 +517,83 @@ func (d *CSIISCSiDriver) DeleteSnapshot(ctx context.Context, pool string, ld Lun
 	err := d.re.DeleteSnapshot(ctx, pool, ld.VDS(), sd.SDS(), deldata)
 
-	var dvols []string
-	var dsnaps []string
-	var ncsi []string
-	var msg string
+	if jrest.ErrCode(err) != jrest.RestErrorResourceBusy && jrest.ErrCode(err) != jrest.RestErrorResourceBusySnapshotHasClones {
+		return err
+	}
 
-	if err.GetCode() == jrest.RestErrorResourceBusy || err.GetCode() == jrest.RestErrorResourceBusySnapshotHasClones {
-		if clones, rErr := d.re.GetVolumeSnapshotClones(ctx, pool, ld.VDS(), sd.SDS()); rErr != nil {
-			return rErr
+	clones, rErr := d.re.GetVolumeSnapshotClones(ctx, pool, ld.VDS(), sd.SDS())
+	if rErr != nil {
+		return rErr
+	}
+
+	// the clones that keep the snapshot: every clone that is not an attach
+	// clone, and every attach clone that JovianDSS refuses to delete
+	var keep []string
+	var attach []string
+	for _, clone := range clones {
+		if isAttachClone(clone.Name) {
+			attach = append(attach, clone.Name)
 		} else {
-			for _, clone := range clones {
-				if IsSDS(clone.Name) {
-					dsnaps = append(dsnaps, clone.Name)
-				} else if IsVDS(clone.Name) {
-					dvols = append(dvols, clone.Name)
-				} else {
-					ncsi = append(ncsi, clone.Name)
-				}
-			}
+			keep = append(keep, clone.Name)
 		}
-	} else {
-		return err
 	}
 
-	if len(dsnaps) > 0 {
-		// force_umount false: a delete never detaches a zvol from its target;
-		// only DettachVolumeFromTarget does that.
-		forceUmount := false
-		delclone := jrest.DeleteVolumeDescriptor{ForceUmount: &forceUmount}
-
-		for _, snapclone := range dsnaps {
-			rErr := d.re.DeleteClone(ctx, pool, ld.VDS(), sd.SDS(), snapclone, delclone)
-			switch jrest.ErrCode(rErr) {
-			case jrest.RestErrorOk:
-			case jrest.RestErrorResourceDNE:
-				// the clone is gone already: nothing is in the way
-			case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
-				// the clone has clones or snapshots of its own
-				msg = fmt.Sprintf("Unable to delete snapshot %s with ID %s because it has volume associated with it %s that cant be deleted, please delete physical zvol first", sd.Name(), sd.CSIID(), snapclone)
-				return jrest.GetError(jrest.RestErrorResourceBusy, msg)
-			default:
-				// any other failure keeps its own meaning: a lost
-				// connection is not "busy"
-				return rErr
-			}
+	// the attach clones go first, whether or not another clone keeps the
+	// snapshot
+	delclone := jrest.DeleteVolumeDescriptor{ForceUmount: &forceUmount}
+	for _, ac := range attach {
+		rErr := d.re.DeleteClone(ctx, pool, ld.VDS(), sd.SDS(), ac, delclone)
+		switch jrest.ErrCode(rErr) {
+		case jrest.RestErrorOk, jrest.RestErrorResourceDNE:
+			// deleted, or gone already: nothing is in the way
+		case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
+			// the clone has clones or snapshots of its own
+			keep = append(keep, ac)
+		default:
+			// any other failure keeps its own meaning: a lost
+			// connection is not "busy"
+			return rErr
 		}
 	}
 
-	msg = fmt.Sprintf("Snapshot %s with ID %s is dependent upon by", sd.Name(), sd.CSIID())
-
-	if len(dvols) > 0 {
-		msg += fmt.Sprintf(" clones: %s", strings.Join(dvols[:], ","))
+	if len(keep) > 0 {
+		msg := fmt.Sprintf("Snapshot %s with ID %s is kept by its clones: %s", sd.Name(), sd.CSIID(), strings.Join(keep, ","))
+		return jrest.GetError(jrest.RestErrorResourceBusy, msg)
 	}
-	if len(ncsi) > 0 {
-		msg += fmt.Sprintf(" not CSI related clones: %s", strings.Join(ncsi[:], ","))
+
+	return d.re.DeleteSnapshot(ctx, pool, ld.VDS(), sd.SDS(), deldata)
+}
+
+// isAttachClone reports whether a clone of a snapshot is one made to attach
+// that snapshot. Such a clone is named
+// se_<snapshot name>_<base32 of the volume's name>,
+// shv_<sanitized snapshot name>_<base32 of the snapshot name>_<base32 of the volume's name>,
+// or sj_ and the SHA-256 in upper-case hexadecimal. A name with one of these
+// prefixes whose rest does not fit is no attach clone.
+func isAttachClone(name string) bool {
+	switch {
+	case strings.HasPrefix(name, "se_"):
+		rest := name[len("se_"):]
+		i := strings.LastIndex(rest, "_")
+		return i > 0 && jcom.PlainName.MatchString(rest[:i]) && isBase32Name(rest[i+1:])
+	case strings.HasPrefix(name, "shv_"):
+		parts := strings.Split(name[len("shv_"):], "_")
+		n := len(parts)
+		if n < 3 || !isBase32Name(parts[n-1]) {
+			return false
+		}
+		snap, err := jcom.JBase32ToStr(parts[n-2])
+		return err == nil && snap != "" &&
+			jcom.NotPlain.ReplaceAllString(snap, "_") == strings.Join(parts[:n-2], "_")
+	case strings.HasPrefix(name, "sj_"):
+		return jcom.HashName.MatchString(name[len("sj_"):])
+	default:
+		return false
 	}
+}
 
-	err = jrest.GetError(jrest.RestErrorResourceBusy, msg)
-	return err
+// isBase32Name reports whether s is the plugin's base32 of a name.
+func isBase32Name(s string) bool {
+	n, err := jcom.JBase32ToStr(s)
+	return err == nil && n != ""
 }
 
--- a/pkg/driver/restwrappers.go
+++ b/pkg/driver/restwrappers.go
@@ -23,4 +23,5 @@ import (
 	"strings"
 
+	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
 	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
 )
@@ -48,5 +49,8 @@ func isIntermediate(name string) bool {
 // isCSISnapshot reports whether a snapshot has a name the plugin gives to a
 // CSI snapshot.
-func isCSISnapshot(name string) bool { return name != "" && IsSDS(name) }
+func isCSISnapshot(name string) bool {
+	_, _, err := jcom.CSINameOf("s", name)
+	return err == nil
+}
 
 // volumeHasSnapshots is the error of a DeleteVolume on a volume that still
```

**[impl_plugin_ctrl_rest_failure_answers_internal_with_its_cause](#impl_plugin_ctrl_rest_failure_answers_internal_with_its_cause)**, stage 4.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -551,5 +551,5 @@ func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVol
 		l.Debugf("Volume %s do not exists, creating", nvid.Name())
 	default:
-		return nil, status.Error(codes.Unknown, fmt.Sprintf("Unable to identify if volume exists or not: %s", err.Error()))
+		return nil, status.Errorf(codes.Internal, "Unable to identify if volume exists or not: %s", status.Convert(err).Message())
 	}
 
@@ -946,5 +946,5 @@ func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *cs
 
 	default:
-		err = status.Errorf(codes.Internal, "Unknown internal error")
+		err = status.Error(codes.Internal, rErr.Error())
 		return nil, err
 	}
```

**[impl_plugin_ctrl_publish_looks_its_node_up](#impl_plugin_ctrl_publish_looks_its_node_up)**, stage 4. It takes `k8s.io/client-go`, `k8s.io/api` and `k8s.io/apimachinery` at v0.37.3. It leaves out `go.sum` and what `go mod tidy` raises and adds. A publish without a node ID answers InvalidArgument through [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order). `go mod tidy` marks `k8s.io/api` indirect, since no file imports it.

```diff
--- a/go.mod
+++ b/go.mod
@@ -13,4 +13,7 @@ require (
 	gopkg.in/yaml.v2 v2.4.0
 	gopkg.in/yaml.v3 v3.0.1
+	k8s.io/api v0.37.3
+	k8s.io/apimachinery v0.37.3
+	k8s.io/client-go v0.37.3
 	k8s.io/utils v0.0.0-20230726121419-3b25d923346b
 )
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -41,4 +41,5 @@ import (
 	// "google.golang.org/protobuf/ptypes/timestamp"
 	"google.golang.org/protobuf/types/known/wrapperspb"
+	apierrors "k8s.io/apimachinery/pkg/api/errors"
 
 	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
@@ -107,4 +108,9 @@ type ControllerPlugin struct {
 	nfsEndpointCfg   jcom.NFSEndpointCfg
 
+	// nodes looks up the node of a publish among the cluster's Node
+	// objects. nil: the process runs outside a cluster, and no node is
+	// checked.
+	nodes nodeLookup
+
 	// TODO: add iscsi endpoint
 	// iscsiEndpoint    []*rest.StorageInterface
@@ -223,4 +229,13 @@ func SetupControllerPlugin(cp *ControllerPlugin, cfg *jcom.JovianDSSCfg) (err er
 	cp.pool = cfg.Pool
 
+	if cp.nodes, err = newKubeNodes(); err != nil {
+		return fmt.Errorf("unable to build the Kubernetes client that checks the node of a publish: %w", err)
+	}
+	if cp.nodes == nil {
+		cp.le.Warn("not running in a Kubernetes cluster: ControllerPublishVolume will not check that nodes exist")
+	} else {
+		cp.le.Info("ControllerPublishVolume checks that the node of each publish exists")
+	}
+
 	return nil
 }
@@ -908,4 +923,17 @@ func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *cs
 	//////////////////////////////////////////////////////////////////////////////
 
+	if cp.nodes != nil {
+		exists, err := cp.nodes.nodeExists(ctx, req.GetNodeId())
+		switch {
+		case apierrors.IsForbidden(err):
+			return nil, status.Errorf(codes.Unavailable,
+				"node %q not checked: the controller's service account needs get on nodes: %s", req.GetNodeId(), err)
+		case err != nil:
+			return nil, status.Errorf(codes.Unavailable, "node %q not checked: %s", req.GetNodeId(), err)
+		case !exists:
+			return nil, status.Errorf(codes.NotFound, "node %q not found", req.GetNodeId())
+		}
+	}
+
 	context, rErr := cp.d.PublishVolume(ctx, cp.pool, vd, cp.iqnPrefix, roMode)
 
new file mode 100644
--- /dev/null
+++ b/pkg/controller/nodes.go
@@ -0,0 +1,70 @@
+/*
+Copyright (c) 2026 Open-E, Inc.
+All Rights Reserved.
+
+Licensed under the Apache License, Version 2.0 (the "License"); you may
+not use this file except in compliance with the License. You may obtain
+a copy of the License at
+
+     http://www.apache.org/licenses/LICENSE-2.0
+
+Unless required by applicable law or agreed to in writing, software
+distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
+WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
+License for the specific language governing permissions and limitations
+under the License.
+*/
+
+package controller
+
+import (
+	"context"
+	"errors"
+
+	apierrors "k8s.io/apimachinery/pkg/api/errors"
+	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
+	"k8s.io/apimachinery/pkg/util/validation"
+	"k8s.io/client-go/kubernetes"
+	"k8s.io/client-go/rest"
+)
+
+// nodeLookup tells whether a Kubernetes Node of the given name exists. A
+// name that cannot be a node name is reported as not existing.
+type nodeLookup interface {
+	nodeExists(ctx context.Context, name string) (bool, error)
+}
+
+type kubeNodes struct {
+	client kubernetes.Interface
+}
+
+func (k *kubeNodes) nodeExists(ctx context.Context, name string) (bool, error) {
+	if len(validation.IsDNS1123Subdomain(name)) > 0 {
+		return false, nil
+	}
+	_, err := k.client.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
+	switch {
+	case err == nil:
+		return true, nil
+	case apierrors.IsNotFound(err):
+		return false, nil
+	default:
+		return false, err
+	}
+}
+
+// newKubeNodes returns nil, nil outside a Kubernetes cluster.
+func newKubeNodes() (nodeLookup, error) {
+	cfg, err := rest.InClusterConfig()
+	if errors.Is(err, rest.ErrNotInCluster) {
+		return nil, nil
+	}
+	if err != nil {
+		return nil, err
+	}
+	client, err := kubernetes.NewForConfig(cfg)
+	if err != nil {
+		return nil, err
+	}
+	return &kubeNodes{client: client}, nil
+}
```

**[impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach)**, stage 4. The REST call `GetTargetLuns` and its type are proposals. Its table of errors comes from the recorded replies of the `GET` of a target's LUNs, and the tests of the catalogue need one of them. The diff reads the target's LUNs on busy alone. [Question 87](#87-td_plugin_driver_repeated_publish_of_attached_volume_answers_ok) reads them on ResourceExists too, and compares the LUN's mode with the request: the item has it, and the implementation follows the item.

```diff
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -647,10 +647,24 @@ func (d *CSIISCSiDriver) PublishVolume(ctx context.Context, pool string, ld LunD
 		switch code {
 		case jrest.RestErrorResourceDNEVolume:
-			d.re.DeleteTarget(ctx, pool, tname)
+			d.re.DeleteTarget(ctx, pool, iqn)
 			return nil, rErr
 		case jrest.RestErrorResourceBusy:
-			// According to specification from
-			// TODO: check that resource indeed properly assigned and continue if everything is ok
-			l.Debugf("Volume %s already attached", ld.Name())
+			// the volume is in use: go on only when it is in use by this
+			// target, which an earlier publish made
+			luns, lErr := d.re.GetTargetLuns(ctx, pool, iqn)
+			if lErr != nil {
+				return nil, lErr
+			}
+			attached := false
+			for _, lun := range luns {
+				if lun.Name == ld.VDS() {
+					attached = true
+					break
+				}
+			}
+			if !attached {
+				return nil, rErr
+			}
+			l.Debugf("Volume %s already attached to target %s", ld.Name(), iqn)
 		default:
 			return nil, rErr
@@ -662,23 +676,37 @@ func (d *CSIISCSiDriver) PublishVolume(ctx context.Context, pool string, ld LunD
 	iContext["lun"] = fmt.Sprintf("%d", lunID)
 
-	for i := 0; i < 3; i++ {
-		target, rErr := d.re.GetTarget(ctx, pool, iqn)
+	// wait for the target as long as the call lasts, and 60 seconds at most
+	// for a call that carries no deadline
+	wctx := ctx
+	if _, ok := ctx.Deadline(); !ok {
+		var cancel context.CancelFunc
+		wctx, cancel = context.WithTimeout(ctx, targetWaitWithoutDeadline)
+		defer cancel()
+	}
+	for {
+		target, rErr := d.re.GetTarget(wctx, pool, iqn)
 		switch jrest.ErrCode(rErr) {
 		case jrest.RestErrorOk:
-			if target.Active == true {
+			if target.Active {
 				return &iContext, nil
 			}
-		case jrest.RestErrorResourceDNE:
-			// According to specification from
-			time.Sleep(time.Second)
-			continue
+		case jrest.RestErrorResourceDNETarget:
+			// not there yet
 		default:
-			continue
+			return nil, rErr
+		}
+		select {
+		case <-wctx.Done():
+			return nil, jrest.GetError(jrest.RestErrorRequestTimeout, fmt.Sprintf("Unable to ensure that target %s is up and running: %s", iqn, wctx.Err()))
+		case <-time.After(time.Second):
 		}
 	}
-
-	return nil, jrest.GetError(jrest.RestErrorRequestTimeout, fmt.Sprintf("Unable to ensure that target %s is up and running", iqn))
 }
 
+// targetWaitWithoutDeadline is how long PublishVolume waits for its target
+// when its call carries no deadline: the --timeout that the manifests give
+// the attacher.
+const targetWaitWithoutDeadline = 60 * time.Second
+
 func (d *CSIISCSiDriver) UnpublishVolume(ctx context.Context, pool string, prefix string, ld LunDesc) (rErr jrest.RestError) {
 	l := jcom.LFC(ctx)
--- a/pkg/rest/error_catalogue.go
+++ b/pkg/rest/error_catalogue.go
@@ -809,4 +809,12 @@ var attachVolumeToTargetErrors = []errorEntry{
 }
 
+// GetTargetLuns, GET pools/<poolname>/san/iscsi/targets/<targetname>/luns.
+var getTargetLunsErrors = []errorEntry{
+	// before these, whose patterns match this message too:
+	//   ItemNotFoundErrorTargetNotExists
+	kindItemNotFoundErrorTargetPartitionNotExists.means(RestErrorResourceDNEPool), // the pool is missing
+	kindItemNotFoundErrorTargetNotExists.means(RestErrorResourceDNETarget),        // the target is missing
+}
+
 // DettachVolumeFromTarget, DELETE pools/<poolname>/san/iscsi/targets/<targetname>/luns/<zvol>.
 var dettachVolumeFromTargetErrors = []errorEntry{
@@ -1036,4 +1044,5 @@ var errorCatalogue = map[string][]errorEntry{
 	"DeleteTarget":                 deleteTargetErrors,
 	"AttachVolumeToTarget":         attachVolumeToTargetErrors,
+	"GetTargetLuns":                getTargetLunsErrors,
 	"DettachVolumeFromTarget":      dettachVolumeFromTargetErrors,
 	"GetNASVolume":                 getNASVolumeErrors,
--- a/pkg/rest/targets.go
+++ b/pkg/rest/targets.go
@@ -29,4 +29,11 @@ func (s *RestEndpoint) AttachVolumeToTarget(ctx context.Context, pool string, tn
 }
 
+// GetTargetLuns reads the volumes attached to a target. A missing target is
+// RestErrorResourceDNETarget, and a missing pool RestErrorResourceDNEPool.
+func (s *RestEndpoint) GetTargetLuns(ctx context.Context, pool string, tname string) ([]ResourceTargetLun, RestError) {
+	path := apiPath("/pools/%s/san/iscsi/targets/%s/luns", pool, tname)
+	return readItems[ResourceTargetLun](ctx, s, path, getTargetLunsErrors)
+}
+
 // DettachVolumeFromTarget removes a volume from a target. Its three replies
 // of 404 are three errors: the pool is missing (RestErrorResourceDNEPool),
--- a/pkg/rest/types.go
+++ b/pkg/rest/types.go
@@ -345,4 +345,21 @@ type ResourceTarget struct {
 }
 
+// ResourceTargetLun is one volume attached to a target: an item of
+// GET pools/<pool>/san/iscsi/targets/<target>/luns, from the path file
+// pools/+poolname+/san/iscsi/targets/+targetname+/luns.yaml.
+type ResourceTargetLun struct {
+	Name string `json:"name"` // required: the zvol, without the pool
+
+	// Not read: kept as sent, so that no type of theirs can fail.
+	BlockSize       json.RawMessage `json:"block_size"`
+	DeviceHandler   json.RawMessage `json:"device_handler"`
+	Eui             json.RawMessage `json:"eui"`
+	Lun             json.RawMessage `json:"lun"`
+	Mode            json.RawMessage `json:"mode"`
+	ProdId          json.RawMessage `json:"prod_id"`
+	ScsiId          json.RawMessage `json:"scsi_id"`
+	ThinProvisioned json.RawMessage `json:"thin_provisioned"`
+}
+
 // ShareNFS is the nfs object of a share, from shares/+sharename+.yaml. Nothing
 // reads it.
--- a/pkg/rest/types_methods.go
+++ b/pkg/rest/types_methods.go
@@ -332,4 +332,8 @@ func (t *ResourceTarget) checkRequired(keys map[string]json.RawMessage) error {
 }
 
+func (t *ResourceTargetLun) checkRequired(keys map[string]json.RawMessage) error {
+	return requireKeys(keys, "name")
+}
+
 ///////////////////////////////////////////////////////////////////////////////
 // Share
```

**[impl_plugin_ctrl_publish_port_defaults_to_3260](#impl_plugin_ctrl_publish_port_defaults_to_3260)**, stage 4.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -915,5 +915,10 @@ func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *cs
 
 			(*context)["addrs"] = strings.Join(cp.iscsiEndpointCfg.Addrs, ",")
-			(*context)["port"] = fmt.Sprintf("%d", cp.iscsiEndpointCfg.Port)
+			port := cp.iscsiEndpointCfg.Port
+			if port == 0 {
+				// no iscsi.port in the configuration: the port of iSCSI
+				port = 3260
+			}
+			(*context)["port"] = fmt.Sprintf("%d", port)
 		} else if jcom.PluginProtocol == jcom.NFS {
 			(*context)["addrs"] = strings.Join(cp.nfsEndpointCfg.Addrs, ",")
```

**[impl_plugin_ctrl_lock_per_volume_taken](#impl_plugin_ctrl_lock_per_volume_taken)**, stage 4. DeleteSnapshot locks the volume of its descriptor here. After stage 3 it locks the volume that the search gives. CreateSnapshot locks the snapshot's name as well ([question 83](#83-td_plugin_ctrl_create_snapshot_locks_its_name)). The diff locks a restore on its new volume's name alone: the lock on the volume of its snapshot, once the search has found it, is the item's, and the implementation follows the item. `lockVolume` makes the map when it is nil, since the unit test at `pkg/controller/volumes_test.go:97` builds the plugin without setup.

```diff
--- a/pkg/controller/controllerplugin.go
+++ b/pkg/controller/controllerplugin.go
@@ -222,4 +222,5 @@ func SetupControllerPlugin(cp *ControllerPlugin, cfg *jcom.JovianDSSCfg) (err er
 
 	cp.pool = cfg.Pool
+	cp.volumesInProcess = make(map[string]bool)
 
 	return nil
@@ -233,4 +234,9 @@ func (cp *ControllerPlugin) lockVolume(vID string) error {
 
 	cp.volumesAccess.Lock()
+	// a plugin made without SetupControllerPlugin, as in a unit test, has
+	// no map yet
+	if cp.volumesInProcess == nil {
+		cp.volumesInProcess = make(map[string]bool)
+	}
 	if cp.volumesInProcess[vID] == false {
 		cp.volumesInProcess[vID] = true
@@ -373,4 +379,8 @@ func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.Volu
 			vd, csierr := jdrvr.NewVolumeDescFromVDS(sourceVolumeID)
 			if csierr == nil {
+				if lerr := cp.lockVolume(vd.VDS()); lerr != nil {
+					return 0, lerr
+				}
+				defer cp.unlockVolume(vd.VDS())
 				l.Debugf("Creating volume %s from volume %s", nvd.Name(), vd.Name())
 				err = cp.d.CreateVolumeFromVolume(ctx, cp.pool, vd, nvd)
@@ -538,4 +548,9 @@ func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVol
 	l.Debugf("Create volume capability check done")
 
+	if err = cp.lockVolume(nvid.VDS()); err != nil {
+		return nil, err
+	}
+	defer cp.unlockVolume(nvid.VDS())
+
 	// Check if volume exists and comply with requirments
 	vsize, err := cp.VolumeComply(ctx, nvid, req.GetCapacityRange(), req.GetVolumeContentSource())
@@ -585,4 +600,8 @@ func (cp *ControllerPlugin) DeleteVolume(ctx context.Context, req *csi.DeleteVol
 
 		l.Debugf("Deleting volume %s", vd.Name())
+		if err := cp.lockVolume(vd.VDS()); err != nil {
+			return nil, err
+		}
+		defer cp.unlockVolume(vd.VDS())
 
 		// Try to delete without recursiuon
@@ -680,4 +699,16 @@ func (cp *ControllerPlugin) CreateSnapshot(ctx context.Context, req *csi.CreateS
 	sd := jdrvr.NewSnapshotDescFromName(vd, req.GetName())
 
+	if err = cp.lockVolume(vd.VDS()); err != nil {
+		return nil, err
+	}
+	defer cp.unlockVolume(vd.VDS())
+	// The snapshot's name as well: two creates of one name on two volumes
+	// then cannot both pass the check of the pool. A snapshot's name never
+	// equals a volume's, so the one map holds both.
+	if err = cp.lockVolume(sd.SDS()); err != nil {
+		return nil, err
+	}
+	defer cp.unlockVolume(sd.SDS())
+
 	rErr := cp.d.CreateSnapshot(ctx, cp.pool, vd, sd)
 
@@ -754,4 +785,11 @@ func (cp *ControllerPlugin) DeleteSnapshot(ctx context.Context, req *csi.DeleteS
 	ld := sd.GetVD()
 
+	// the snapshot's volume; with FindSnapshot, the volume its entry names
+	// in Parent.Name, locked once the search has found the snapshot
+	if err = cp.lockVolume(ld.VDS()); err != nil {
+		return nil, err
+	}
+	defer cp.unlockVolume(ld.VDS())
+
 	rErr := cp.d.DeleteSnapshot(ctx, cp.pool, ld, sd)
 
@@ -908,4 +946,9 @@ func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *cs
 	//////////////////////////////////////////////////////////////////////////////
 
+	if err = cp.lockVolume(vd.VDS()); err != nil {
+		return nil, err
+	}
+	defer cp.unlockVolume(vd.VDS())
+
 	context, rErr := cp.d.PublishVolume(ctx, cp.pool, vd, cp.iqnPrefix, roMode)
 
@@ -964,4 +1007,8 @@ func (cp *ControllerPlugin) ControllerUnpublishVolume(ctx context.Context, req *
 		return nil, err
 	} else {
+		if err := cp.lockVolume(vd.VDS()); err != nil {
+			return nil, err
+		}
+		defer cp.unlockVolume(vd.VDS())
 		rErr := cp.d.UnpublishVolume(ctx, cp.pool, cp.iqnPrefix, vd)
 		switch jrest.ErrCode(rErr) {
```

**[impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action)**, stage 5. The checks of NodePublishVolume are those of stage 1, and are not shown again. NodeStageVolume and NodePublishVolume answer InvalidArgument to a capability without its access type or its access mode, through `missingCapabilityField`, and then FailedPrecondition to a capability that `jcom.UnsupportedCapability` of the capabilities diff refuses ([question 114](#114-td_plugin_node_capability_without_access_mode_answers_invalid_argument)). Merged after stage 1, the check of NodeStageVolume goes with stage 1's check of the capability, before the staging path is looked at. The block check of `pkg/node/publish.go:48-50` goes, since it can no longer be reached.

```diff
--- a/pkg/node/nodeplugin.go
+++ b/pkg/node/nodeplugin.go
@@ -112,4 +112,25 @@ func (np *NodePlugin) NodeStageVolume(
 	l.Debugf("StagingTargetPath %s", req.GetStagingTargetPath())
 	l.Debugf("VolumeCapability %+v", req.GetVolumeCapability())
+
+	// Check the request before any command runs or any directory is made.
+	if len(req.GetVolumeId()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
+	}
+	if len(req.GetStagingTargetPath()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Staging target path missing in request")
+	}
+	if req.GetVolumeCapability() == nil {
+		return nil, status.Error(codes.InvalidArgument, "Volume capability missing in request")
+	}
+	if reason := missingCapabilityField(req.GetVolumeCapability()); reason != "" {
+		return nil, status.Errorf(codes.InvalidArgument, "Volume capability: %s", reason)
+	}
+	// A capability the build does not support exceeds the capabilities of
+	// the volume. A block one is among them: a stage formats the device, and
+	// a block volume would lose its data.
+	if reason := jcom.UnsupportedCapability(req.GetVolumeCapability()); reason != "" {
+		return nil, status.Errorf(codes.FailedPrecondition, "Volume capability: %s", reason)
+	}
+
 	var msg string
 	var err error
@@ -151,4 +172,12 @@ func (np *NodePlugin) NodeUnstageVolume(
 
 	l.Debugf("Node Unstage Volume %s", req.GetVolumeId())
+
+	if len(req.GetVolumeId()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
+	}
+	if len(req.GetStagingTargetPath()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Staging target path missing in request")
+	}
+
 	var ok bool
 	var umounter mount.MounterForceUnmounter
@@ -169,6 +198,4 @@ func (np *NodePlugin) NodePublishVolume(
 	req *csi.NodePublishVolumeRequest,
 ) (*csi.NodePublishVolumeResponse, error) {
-	// TODO: ValidateCapability()
-
 	l := np.l.WithFields(log.Fields{
 		"request": "NodePublishVolume",
@@ -185,4 +212,15 @@ func (np *NodePlugin) NodePublishVolume(
 	var exists bool
 
+	// A capability without its access type or its access mode misses a
+	// required field. One the build does not support exceeds the
+	// capabilities of the volume, a block one among them. Both are refused
+	// before the target path is made.
+	if reason := missingCapabilityField(req.GetVolumeCapability()); reason != "" {
+		return nil, status.Errorf(codes.InvalidArgument, "Volume capability: %s", reason)
+	}
+	if reason := jcom.UnsupportedCapability(req.GetVolumeCapability()); reason != "" {
+		return nil, status.Errorf(codes.FailedPrecondition, "Volume capability: %s", reason)
+	}
+
 	if exists, err = mount.PathExists(req.GetTargetPath()); err != nil {
 		msg = fmt.Sprintf("Target path %s error: %s", req.GetTargetPath(), err.Error())
@@ -222,4 +260,11 @@ func (np *NodePlugin) NodeUnpublishVolume(
 	l.Debugf("Node Unpublish Volume %s", req.GetVolumeId())
 
+	if len(req.GetVolumeId()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
+	}
+	if len(req.GetTargetPath()) == 0 {
+		return nil, status.Error(codes.InvalidArgument, "Target path missing in request")
+	}
+
 	if err := np.UnpublishVolume(ctx, req); err != nil {
 		return nil, err
@@ -263,2 +308,16 @@ func (np *NodePlugin) NodeGetVolumeStats(ctx context.Context, in *csi.NodeGetVol
 	return nil, status.Error(codes.Unimplemented, "")
 }
+
+// missingCapabilityField names the required field that a capability lacks:
+// its access type, mount or block, or its access mode. The mode UNKNOWN is
+// the empty value of the field, so it counts as missing. It returns "" when
+// neither is missing.
+func missingCapabilityField(vc *csi.VolumeCapability) string {
+	if vc.GetMount() == nil && vc.GetBlock() == nil {
+		return "the access type is missing"
+	}
+	if vc.GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_UNKNOWN {
+		return "the access mode is missing"
+	}
+	return ""
+}
--- a/pkg/node/publish.go
+++ b/pkg/node/publish.go
@@ -43,11 +43,4 @@ func (np *NodePlugin) PublishVolume(ctx context.Context, req *csi.NodePublishVol
 	l.Debugf("Publish volume %s: target path %s, staging path %s, read only %t", req.GetVolumeId(), req.GetTargetPath(), req.GetStagingTargetPath(), req.GetReadonly())
 
-	vcap := req.GetVolumeCapability()
-	block := vcap.GetBlock() != nil
-
-	if block {
-		return status.Error(codes.Unimplemented, "Block attaching is not supported")
-	}
-
 	if mp, _ := np.mounter.IsMountPoint(req.GetTargetPath()); mp == true {
 		return nil
```

**[impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts)**, stage 5. It calls `iscsiadm` and `iscsiadmExitCode` of stage 1. It shows this item's change on the stage of `03fc012`, where the discovery command is still in place. Exit status 15 of the node record counts as success too, though open-iscsi 2.1.10 answers 0 there and writes the record again. After the mount, `growFileSystem` grows the file system to the size of the device ([question 81](#81-td_plugin_node_stage_grows_file_system_to_device)), for ext3, ext4 and xfs: of the types the library grows, the image has no tools for btrfs. It takes the flag `ro` as a whole flag, and mounts `xfs` without `nouuid`; the item also reads `ro` inside a flag of several options, the last of `ro` and `rw` winning, and mounts `xfs` with `nouuid` ([question 106](#106-td_plugin_node_xfs_mounted_with_nouuid)), and the implementation follows the item. It runs its commands through `kexec.New()` here. Merged after the commands diff, it takes the call's runner in place of it, since `ResizeFs` runs `resize2fs` and `xfs_growfs` through its runner and not through the mount interface. The diff answers an existing mount without the grow, and takes read-only from the access mode alone: the item grows on that path too, and expects read-only for the mount flag `ro` as well, and the implementation follows the item. It compares no device: the device check, the Internal of a corrupted mount of the volume's own device or of one turned read-only by itself, and the unmount of a stale mount are stage 1's item ([question 100](#100-td_plugin_node_stage_answers_mount_of_its_volume_from_first_stage), [question 103](#103-td_plugin_node_stage_unmounts_stale_mount_without_device)), which no diff holds, and the implementation puts them before the comparison of this diff. The diff also looks at the staging path before it reads the publish context; the item reads the context first, as its step 1, and the implementation follows the item. One wait context, from `waitContext`, bounds the wait for the device and the read of its first 4 KiB, which `checkDeviceReads` runs in a goroutine for no longer than `--diskreadtimeout` (`jcom.DiskReadTimeout`, 60 seconds by default) before the format ([question 108](#108-td_plugin_node_device_checked_before_format_from_stage_5), [question 113](#113-td_plugin_node_disk_read_waits_under_one_wait_context_and_its_own_flag)). A read that fails answers Internal and logs out; one that does not end in time answers the code of the context, and leaves the session. The check that the device belongs to the volume's session and LUN is the item's: the diff's `waitForDevice` takes the link as soon as it exists, and the implementation follows the item.

```diff
--- a/app/joviandssplugin/main.go
+++ b/app/joviandssplugin/main.go
@@ -104,4 +104,5 @@ func handleArgs() *jcom.JovianDSSCfg {
 
 	flag.StringVar(&jcom.NodeID, "nodeid", "", "Id of the kubernetes node")
+	flag.DurationVar(&jcom.DiskReadTimeout, "diskreadtimeout", jcom.DefaultDiskReadTimeout, "How long a stage waits for the read of the first 4 KiB of a volume's disk")
 	flag.StringVar(&configPath, "config", "", "Path to configuration file")
 	flag.StringVar(&logLevel, "loglevel", "WARNING", "Log Level, default is Warning")
--- a/pkg/common/vars.go
+++ b/pkg/common/vars.go
@@ -18,4 +18,6 @@ under the License.
 package common
 
+import "time"
+
 // Plugin name
 // This variable should be consistent with value that is used in StorageClass deffinition
@@ -43,4 +45,11 @@ var Version string
 var NodeID string
 
+// DiskReadTimeout is how long NodeStageVolume waits for the read of the first
+// 4 KiB of a volume's disk (--diskreadtimeout), within the time of its call.
+var DiskReadTimeout = DefaultDiskReadTimeout
+
+// DefaultDiskReadTimeout is the value of --diskreadtimeout when it is not set.
+const DefaultDiskReadTimeout = 60 * time.Second
+
 // Log level
 var LogLevel string
--- a/pkg/node/host.go
+++ b/pkg/node/host.go
@@ -6,7 +6,9 @@ import (
 	"encoding/base64"
 	"fmt"
+	"io"
 	"os"
 	"os/exec"
 	"path/filepath"
+	"strings"
 	"time"
 
@@ -87,4 +89,164 @@ func waitForPathToExistInternal(devicePath *string, maxRetries int, deviceTransp
 }
 
+// waitWithoutDeadline bounds the waits of a stage that carries no deadline:
+// the --timeout the manifests give the attacher.
+const waitWithoutDeadline = 60 * time.Second
+
+// waitContext gives the context that bounds the waits of a stage: the call's
+// own, or one of 60 seconds when the call carries no deadline. Its error is
+// set once it is done, which a timer beside a context without a deadline
+// would not give.
+func waitContext(ctx context.Context) (context.Context, context.CancelFunc) {
+	if _, ok := ctx.Deadline(); ok {
+		return context.WithCancel(ctx)
+	}
+	return context.WithTimeout(ctx, waitWithoutDeadline)
+}
+
+// waitForDevice looks for the device once a second, with the check of
+// waitForPathToExist, until it appears or ctx, the stage's wait context, is
+// done. It answers the error of ctx when the device has not appeared.
+func waitForDevice(ctx context.Context, devicePath string) error {
+	tick := time.NewTicker(time.Second)
+	defer tick.Stop()
+	for {
+		if waitForPathToExist(&devicePath, 1, "tcp") {
+			return nil
+		}
+		select {
+		case <-ctx.Done():
+			return status.FromContextError(ctx.Err()).Err()
+		case <-tick.C:
+		}
+	}
+}
+
+// checkDeviceReads opens the device read-only and reads its first 4 KiB, in
+// a goroutine of its own: a read of a block device takes no deadline, and can
+// hang while open-iscsi recovers the session. It waits for the read until ctx
+// is done or limit has passed, and then answers DeadlineExceeded or Canceled
+// and leaves the read behind; the goroutine closes the device once its read
+// returns. A read that fails or is short answers Internal.
+func checkDeviceReads(ctx context.Context, devicePath string, limit time.Duration) error {
+	if limit <= 0 {
+		limit = jcom.DefaultDiskReadTimeout
+	}
+	ctx, cancel := context.WithTimeout(ctx, limit)
+	defer cancel()
+	done := make(chan error, 1)
+	go func() {
+		f, err := os.Open(devicePath)
+		if err != nil {
+			done <- err
+			return
+		}
+		defer f.Close()
+		_, err = io.ReadFull(f, make([]byte, 4096))
+		done <- err
+	}()
+	select {
+	case err := <-done:
+		if err != nil {
+			return status.Errorf(codes.Internal, "Unable to read the first 4 KiB of %s: %s", devicePath, err.Error())
+		}
+		return nil
+	case <-ctx.Done():
+		return status.Errorf(status.FromContextError(ctx.Err()).Code(),
+			"The read of the first 4 KiB of %s did not end within %s: %s", devicePath, limit, ctx.Err().Error())
+	}
+}
+
+// mountOf returns the entry of the node's mount table, as the mounter lists
+// it, for path, and nil when path is not a mount. Of two mounts at one path,
+// the later one is the one in effect.
+func mountOf(mounter mount.Interface, path string) (*mount.MountPoint, error) {
+	mps, err := mounter.List()
+	if err != nil {
+		return nil, status.Errorf(codes.Internal, "Unable to list the mounts of the node: %s", err.Error())
+	}
+	var found *mount.MountPoint
+	for i := range mps {
+		if mps[i].Path == path {
+			found = &mps[i]
+		}
+	}
+	return found, nil
+}
+
+// mountIsReadOnly says whether a mount carries the option ro.
+func mountIsReadOnly(mp *mount.MountPoint) bool {
+	for _, o := range mp.Opts {
+		if o == "ro" {
+			return true
+		}
+	}
+	return false
+}
+
+// compareStagedMount compares the mount at a staging path with a stage
+// request: its file system type, ext4 when the capability names none, as the
+// library formats, and whether it is read-only, as the access mode asks. It
+// leaves the mount flags out: the kernel lists them in its own form.
+func compareStagedMount(mp *mount.MountPoint, vc *csi.VolumeCapability) error {
+	fsType := vc.GetMount().GetFsType()
+	if len(fsType) == 0 {
+		fsType = "ext4"
+	}
+	ro := vc.GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY
+
+	var diffs []string
+	if mp.Type != fsType {
+		diffs = append(diffs, fmt.Sprintf("file system %s, asked %s", mp.Type, fsType))
+	}
+	if mountIsReadOnly(mp) != ro {
+		diffs = append(diffs, fmt.Sprintf("read-only %t, asked %t", mountIsReadOnly(mp), ro))
+	}
+	if len(diffs) > 0 {
+		return status.Errorf(codes.AlreadyExists, "Staging path %s is mounted with %s",
+			mp.Path, strings.Join(diffs, "; "))
+	}
+	return nil
+}
+
+// growFileSystem grows the file system mounted at location to the size of
+// device, when the device is larger. A volume made from a source and grown
+// to the size asked for keeps the file system of its source. A reader-only
+// volume is mounted read-only, and is not grown.
+func growFileSystem(ctx context.Context, vc csi.VolumeCapability, device string, location string) error {
+	if vc.GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY {
+		return nil
+	}
+	// A mount made read-only by the flag ro is not grown either: the grow
+	// would fail on it at every stage (question 104).
+	for _, flag := range vc.GetMount().GetMountFlags() {
+		if flag == "ro" {
+			return nil
+		}
+	}
+	// Of the types the library grows, the image has the tools of these
+	// alone: no btrfs-progs (deploy/container/centos.Dockerfile). NeedResize
+	// answers another type with an error, which would fail a stage after its
+	// mount succeeded. An empty type is ext4, which the library formats.
+	switch fs := vc.GetMount().GetFsType(); fs {
+	case "", "ext3", "ext4", "xfs":
+	default:
+		log.Infof("The file system %s of %s is not grown", fs, device)
+		return nil
+	}
+	// the call's runner once the commands diff is merged (question 60)
+	r := mount.NewResizeFs(kexec.New())
+	need, err := r.NeedResize(device, location)
+	if err != nil {
+		return status.Errorf(codes.Internal, "Unable to tell whether the file system of %s has to grow: %s", device, err.Error())
+	}
+	if !need {
+		return nil
+	}
+	if _, err := r.Resize(device, location); err != nil {
+		return status.Errorf(codes.Internal, "Unable to grow the file system of %s: %s", device, err.Error())
+	}
+	return nil
+}
+
 // FormatMountVolume tries to check fs on volume and formats if not sutable been found
 func FormatMountVolume(ctx context.Context, volumeCapability csi.VolumeCapability, device string, location string) error {
--- a/pkg/node/iscsi_stage.go
+++ b/pkg/node/iscsi_stage.go
@@ -34,4 +34,9 @@ import (
 )
 
+// iscsiErrSessExists is the exit status of an iscsiadm login refused
+// because a session to the target exists (ISCSI_ERR_SESS_EXISTS of
+// open-iscsi); open-iscsi 2.1.10 does not answer it to a node record's -o new.
+const iscsiErrSessExists = 15
+
 // StageVolume discovers iscsi target and attachs it
 func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error {
@@ -44,4 +49,19 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 	})
 
+	// One context bounds the waits of the stage, for the device and for the
+	// read of it; the commands keep the call's own context.
+	waitCtx, cancelWait := waitContext(ctx)
+	defer cancelWait()
+
+	// A staging path that is a mount already answers by what is mounted
+	// there, and runs no command.
+	mp, err := mountOf(np.mounter, req.GetStagingTargetPath())
+	if err != nil {
+		return err
+	}
+	if mp != nil {
+		return compareStagedMount(mp, req.GetVolumeCapability())
+	}
+
 	pubContext := req.GetPublishContext()
 
@@ -91,6 +111,7 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 		}
 
-		_, err = exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "new").Output()
-		if err != nil {
+		// -o new exits 0 for a record that exists, and writes it again; a
+		// status 15 counts as success too, should open-iscsi answer it.
+		if _, err := iscsiadm("-m", "node", "-p", fullPortal, "-T", iqn, "-o", "new"); err != nil && iscsiadmExitCode(err) != iscsiErrSessExists {
 			l.Warnf("Unable to create target record for target  %s error: %s", iqn, err.Error())
 			continue
@@ -99,9 +120,14 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 		}
 
-		out, err := exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--login").Output()
+		_, err = iscsiadm("-m", "node", "-p", fullPortal, "-T", iqn, "--login")
+		if iscsiadmExitCode(err) == iscsiErrSessExists {
+			// An earlier call logged in: keep its node record and session.
+			l.Debugf("Session to target %s at %s exists already", iqn, fullPortal)
+			err = nil
+		}
 		if err != nil {
 			// t.ClearChapCred()
 			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete").Run()
-			l.Warnf("Unable to togin into target %s error: %s (%v)", iqn, out, err.Error())
+			l.Warnf("Unable to log in to target %s: %s", iqn, err.Error())
 			continue
 			// msg := fmt.Sprintf("Unable to togin into target %s error: %s (%v)", iqn, out, err.Error())
@@ -110,4 +136,17 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 
 		devicePath := strings.Join([]string{deviceIPPath, fullPortal, "iscsi", iqn, "lun", lun}, "-")
+		if err = waitForDevice(waitCtx, devicePath); err != nil {
+			l.Errorf("Device %s did not appear: %s", devicePath, err.Error())
+			return err
+		}
+		if err = checkDeviceReads(waitCtx, devicePath, jcom.DiskReadTimeout); err != nil {
+			l.Errorf("Device %s: %s", devicePath, err.Error())
+			if status.Code(err) == codes.Internal {
+				// a disk that does not read is logged out, as after a
+				// failed mount; a read that is still running is left
+				exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--logout").Run()
+			}
+			return err
+		}
 		if err = FormatMountVolume(ctx, *req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath()); err != nil {
 			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--logout").Run()
@@ -117,4 +156,8 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 			return status.Errorf(codes.Internal, msg)
 		}
+		if err = growFileSystem(ctx, *req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath()); err != nil {
+			l.Error(err.Error())
+			return err
+		}
 		return nil
 	}
```

**[impl_plugin_node_stage_mounts_reader_only_volume_read_only](#impl_plugin_node_stage_mounts_reader_only_volume_read_only)**, stage 5. It adds `errors` to `host.go`, as the diff of [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up) does: keep one import when merging. The option `nouuid` of an XFS mount ([question 106](#106-td_plugin_node_xfs_mounted_with_nouuid)) is the stage item's, and the implementation follows the item.

```diff
--- a/pkg/node/host.go
+++ b/pkg/node/host.go
@@ -5,4 +5,5 @@ import (
 	"crypto/sha256"
 	"encoding/base64"
+	"errors"
 	"fmt"
 	"os"
@@ -112,7 +113,19 @@ func FormatMountVolume(ctx context.Context, volumeCapability csi.VolumeCapabilit
 
 	fsType := volumeCapability.GetMount().GetFsType()
-	mOpt := volumeCapability.GetMount().GetMountFlags()
+	mOpt := append([]string{}, volumeCapability.GetMount().GetMountFlags()...)
+
+	// With ro among the options the library neither formats nor repairs the
+	// device, and answers UnformattedReadOnly when it holds no file system.
+	readOnly := volumeCapability.GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY
+	if readOnly {
+		mOpt = append(mOpt, "ro")
+	}
 
 	if err = m.FormatAndMount(device, location, fsType, mOpt); err != nil {
+		var mErr mount.MountError
+		if readOnly && errors.As(err, &mErr) && mErr.Type == mount.UnformattedReadOnly {
+			return status.Errorf(codes.FailedPrecondition,
+				"Device %s of a reader-only volume holds no file system; it is not formatted", device)
+		}
 		msg = fmt.Sprintf("Unable to mount device %s, Err: %s",
 			location, err.Error())
--- a/pkg/node/iscsi_stage.go
+++ b/pkg/node/iscsi_stage.go
@@ -115,5 +115,7 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 			msg := fmt.Sprintf("Failure in disk attaching procedure, err %s", err.Error())
 			l.Error(msg)
-			return status.Errorf(codes.Internal, msg)
+			// Keep the code of FormatMountVolume: FailedPrecondition for a
+			// reader-only volume without a file system, Internal otherwise.
+			return status.Error(status.Code(err), msg)
 		}
 		return nil
```

**[impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out)**, stage 5. The hash moves to `TargetNameHash` in `pkg/common`. It calls `iscsiadm` and `iscsiadmExitCode` of stage 1. `iscsiadm` exits with status 21 when it finds no session or no record, which counts as an empty list. Left out for length: the removal of `ISCSiUnStageVolume`, `UnStageVolume` and `UMountDevice`. Merged after the commands diff, `iscsiadmList` takes the call's context.

```diff
--- a/pkg/common/common.go
+++ b/pkg/common/common.go
@@ -20,4 +20,5 @@ package common
 import (
 	"context"
+	"crypto/sha256"
 	"encoding/base32"
 	"fmt"
@@ -192,4 +193,11 @@ func LFC(ctx context.Context) *logrus.Entry {
 }
 
+// TargetNameHash is the part of a target's name that the driver takes from a
+// volume ID at publish, and the node at unstage: the SHA-256 of the ID in
+// lower-case hexadecimal. The target's name is the IQN prefix, ':' and it.
+func TargetNameHash(volumeID string) string {
+	return fmt.Sprintf("%x", sha256.Sum256([]byte(volumeID)))
+}
+
 // Takes inut string and converts it to JBase64 string
 func JBase32FromStr(in string) (out string) {
--- a/pkg/driver/iscsi_driver.go
+++ b/pkg/driver/iscsi_driver.go
@@ -19,5 +19,4 @@ package driver
 
 import (
-	"crypto/sha256"
 	"fmt"
 	"strings"
@@ -605,5 +604,5 @@ func (d *CSIISCSiDriver) PublishVolume(ctx context.Context, pool string, ld LunD
 
 	// We want target name to be uniquee
-	tname := fmt.Sprintf("%x", sha256.Sum256([]byte(ld.VDS())))
+	tname := jcom.TargetNameHash(ld.VDS())
 	iqn := fmt.Sprintf("%s:%s", iqnPrefix, tname)
 
--- a/pkg/driver/targetid.go
+++ b/pkg/driver/targetid.go
@@ -19,12 +19,12 @@ package driver
 
 import (
-	"crypto/sha256"
 	"fmt"
 
+	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
 	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
 )
 
 func TargetIQN(prefix string, ld LunDesc) (*string, jrest.RestError) {
-	iqn := fmt.Sprintf("%s:%x", prefix, sha256.Sum256([]byte(ld.VDS())))
+	iqn := fmt.Sprintf("%s:%s", prefix, jcom.TargetNameHash(ld.VDS()))
 
 	if len(iqn) > 255 {
--- a/pkg/node/iscsi_stage.go
+++ b/pkg/node/iscsi_stage.go
@@ -193,2 +193,71 @@ func (np *NodePlugin) ISCSiUnStageVolume(ctx context.Context, req *csi.NodeStage
 	return nil
 }
+
+// iscsiErrNoObjsFound is the exit status of an iscsiadm that finds no session
+// or no node record to list (ISCSI_ERR_NO_OBJS_FOUND of open-iscsi).
+const iscsiErrNoObjsFound = 21
+
+// ISCSiLogoutVolume logs out of the target of a volume, portal by portal, and
+// deletes its node records. An unstage carries no publish context, so the
+// target is the one whose name ends with ':' and the hash the driver took of
+// the volume ID. A volume with no session and no record is unstaged already.
+// A command that fails answers Internal, with the command and its output.
+func (np *NodePlugin) ISCSiLogoutVolume(ctx context.Context, volumeID string) error {
+	l := jcom.LFC(ctx).WithFields(log.Fields{
+		"func":    "ISCSiLogoutVolume",
+		"section": "node",
+	})
+
+	sessions, err := iscsiadmList("session")
+	if err != nil {
+		return err
+	}
+	records, err := iscsiadmList("node")
+	if err != nil {
+		return err
+	}
+
+	suffix := ":" + jcom.TargetNameHash(volumeID)
+	for pt := range sessions {
+		if strings.HasSuffix(pt[1], suffix) {
+			if _, err := iscsiadm("-m", "node", "-p", pt[0], "-T", pt[1], "--logout"); err != nil {
+				return status.Error(codes.Internal, err.Error())
+			}
+			l.Debugf("Logged out of target %s at %s", pt[1], pt[0])
+		}
+	}
+	for pt := range records {
+		if strings.HasSuffix(pt[1], suffix) {
+			if _, err := iscsiadm("-m", "node", "-p", pt[0], "-T", pt[1], "-o", "delete"); err != nil {
+				return status.Error(codes.Internal, err.Error())
+			}
+		}
+	}
+	return nil
+}
+
+// iscsiadmList lists the portal and the target name of each session (mode
+// "session") or node record (mode "node"), from lines such as
+// "tcp: [1] <address>:<port>,1 <iqn> (non-flash)" and "<address>:<port>,1 <iqn>".
+// No sessions, or no records, is an empty list.
+func iscsiadmList(mode string) (map[[2]string]bool, error) {
+	out, err := iscsiadm("-m", mode)
+	if iscsiadmExitCode(err) == iscsiErrNoObjsFound {
+		return nil, nil
+	}
+	if err != nil {
+		return nil, status.Error(codes.Internal, err.Error())
+	}
+	found := map[[2]string]bool{}
+	for _, line := range strings.Split(string(out), "\n") {
+		f := strings.Fields(line)
+		if mode == "session" && len(f) >= 4 {
+			f = f[2:]
+		}
+		if len(f) >= 2 {
+			portal, _, _ := strings.Cut(f[0], ",")
+			found[[2]string{portal, f[1]}] = true
+		}
+	}
+	return found, nil
+}
--- a/pkg/node/nodeplugin.go
+++ b/pkg/node/nodeplugin.go
@@ -161,4 +161,10 @@ func (np *NodePlugin) NodeUnstageVolume(
 	}
 
+	if jcom.PluginProtocol == jcom.ISCSI {
+		if err := np.ISCSiLogoutVolume(ctx, req.GetVolumeId()); err != nil {
+			return nil, err
+		}
+	}
+
 	return &csi.NodeUnstageVolumeResponse{}, nil
 }
```

**[impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up)**, stage 5. It calls the helpers that read a mount, which the diff of [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts) adds. It reads the capability from the request, since the diff of the node's checks removes `vcap` from `publish.go`. The diff answers Internal to every failed mount check: the item unmounts a corrupted mount, and expects read-only for the mount flag `ro` as well, and the implementation follows the item.

```diff
--- a/pkg/node/host.go
+++ b/pkg/node/host.go
@@ -5,4 +5,5 @@ import (
 	"crypto/sha256"
 	"encoding/base64"
+	"errors"
 	"fmt"
 	"os"
@@ -215,11 +216,19 @@ func UmountVolume(ctx context.Context, umounter mount.MounterForceUnmounter, mnt
 
 	l.Debugf("Umounting %s", mnt)
-	if mp, _ := umounter.IsMountPoint(mnt); mp == true {
-		if err := umounter.UnmountWithForce(mnt, time.Minute); err != nil {
-			l.Warnf("Unmounting %s failed because of %s", mnt, err.Error())
-			return err
-		}
-	} else {
+	mp, err := umounter.IsMountPoint(mnt)
+	if errors.Is(err, os.ErrNotExist) {
+		l.Debugf("%s does not exist, so nothing is mounted there", mnt)
+		return nil
+	}
+	if err != nil {
+		return status.Errorf(codes.Internal, "Unable to check whether %s is a mount: %s", mnt, err.Error())
+	}
+	if !mp {
 		l.Warnf("%s is not a mountpoint", mnt)
+		return nil
+	}
+	if err := umounter.UnmountWithForce(mnt, time.Minute); err != nil {
+		l.Warnf("Unmounting %s failed because of %s", mnt, err.Error())
+		return status.Errorf(codes.Internal, "Unable to unmount %s: %s", mnt, err.Error())
 	}
 
--- a/pkg/node/publish.go
+++ b/pkg/node/publish.go
@@ -21,4 +21,7 @@ import "context"
 
 import (
+	"errors"
+	"os"
+
 	"github.com/container-storage-interface/spec/lib/go/csi"
 
@@ -50,10 +53,38 @@ func (np *NodePlugin) PublishVolume(ctx context.Context, req *csi.NodePublishVol
 	}
 
-	if mp, _ := np.mounter.IsMountPoint(req.GetTargetPath()); mp == true {
+	ro := req.GetReadonly() ||
+		req.GetVolumeCapability().GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY
+
+	mp, err := np.mounter.IsMountPoint(req.GetTargetPath())
+	if err != nil && !errors.Is(err, os.ErrNotExist) {
+		return status.Errorf(codes.Internal, "Unable to check whether target path %s is a mount: %s",
+			req.GetTargetPath(), err.Error())
+	}
+	if mp {
+		// A repeated publish answers OK only when it asks for what is
+		// mounted. The bind lists the file system of the staging mount, so
+		// only read-only is compared.
+		m, err := mountOf(np.mounter, req.GetTargetPath())
+		if err != nil {
+			return err
+		}
+		if m != nil && mountIsReadOnly(m) != ro {
+			return status.Errorf(codes.AlreadyExists, "Target path %s is mounted with read-only %t, asked %t",
+				req.GetTargetPath(), mountIsReadOnly(m), ro)
+		}
 		return nil
 	}
-	mounter := np.mounter // .(mount.SafeFormatAndMount)
 
-	return BindVolume(ctx, mounter, req.GetStagingTargetPath(), req.GetTargetPath(), req.GetReadonly())
+	staged, err := np.mounter.IsMountPoint(req.GetStagingTargetPath())
+	if err != nil && !errors.Is(err, os.ErrNotExist) {
+		return status.Errorf(codes.Internal, "Unable to check whether staging path %s is a mount: %s",
+			req.GetStagingTargetPath(), err.Error())
+	}
+	if !staged {
+		return status.Errorf(codes.FailedPrecondition, "Staging path %s is not a mount: the volume is not staged",
+			req.GetStagingTargetPath())
+	}
+
+	return BindVolume(ctx, np.mounter, req.GetStagingTargetPath(), req.GetTargetPath(), ro)
 }
 
@@ -68,8 +99,16 @@ func (np *NodePlugin) UnpublishVolume(ctx context.Context, req *csi.NodeUnpublis
 	l.Debugf("Unpublish volume %s: target path %s", req.GetVolumeId(), req.GetTargetPath())
 
-	if mounter, ok := np.mounter.(mount.MounterForceUnmounter); ok {
-		return UmountVolume(ctx, mounter, req.GetTargetPath())
-	} else {
+	mounter, ok := np.mounter.(mount.MounterForceUnmounter)
+	if !ok {
 		return status.Error(codes.Internal, "Unable to unmount")
 	}
+	if err := UmountVolume(ctx, mounter, req.GetTargetPath()); err != nil {
+		return err
+	}
+
+	// The publish made the target path, so the unpublish removes it.
+	if err := os.Remove(req.GetTargetPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
+		return status.Errorf(codes.Internal, "Unable to remove target path %s: %s", req.GetTargetPath(), err.Error())
+	}
+	return nil
 }
```

**[impl_plugin_node_expand_unimplemented_and_capabilities_listed](#impl_plugin_node_expand_unimplemented_and_capabilities_listed)**, stage 5.

```diff
--- a/pkg/node/nodeplugin.go
+++ b/pkg/node/nodeplugin.go
@@ -35,5 +35,4 @@ import (
 
 var supportedNodeServiceCapabilities = []csi.NodeServiceCapability_RPC_Type{
-	csi.NodeServiceCapability_RPC_UNKNOWN,
 	csi.NodeServiceCapability_RPC_STAGE_UNSTAGE_VOLUME,
 }
@@ -66,10 +65,8 @@ func GetNodePlugin(l *log.Entry) (*NodePlugin, error) {
 }
 
-// NodeExpandVolume responsible for update of file system on volume
+// NodeExpandVolume is not offered: the node does not grow a file system, and
+// NodeGetCapabilities does not list EXPAND_VOLUME.
 func (np *NodePlugin) NodeExpandVolume(ctx context.Context, in *csi.NodeExpandVolumeRequest) (*csi.NodeExpandVolumeResponse, error) {
-	np.l.Trace("Expanding Volume")
-	out := new(csi.NodeExpandVolumeResponse)
-	// TODO: implement volume expansion
-	return out, nil
+	return nil, status.Error(codes.Unimplemented, "NodeExpandVolume is not supported")
 }
 
```

**[impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call)**, stage 5. The new file `pkg/node/callmount.go` holds the command and the mounter of a call, and `iscsiadm` takes the call's context. Once merged, the unstage's commands take the context the same way. Left out for length: the wrap of the error in NodeUnstageVolume, NodePublishVolume and NodeUnpublishVolume, the same line that NodeStageVolume shows. The rewrite of the wrapper in stage 6 touches the same lines of the wrapper. Merged after stage 1, its `iscsiadm(ctx, …)` takes the place of the `iscsiadm(…)` of stage 1: remove the older one.

```diff
--- a/deploy/container/scripts/iscsiadm
+++ b/deploy/container/scripts/iscsiadm
@@ -9,5 +9,6 @@ case ${ISCSIADM_HOST_STRATEGY} in
   chroot)
     # https://engineering.docker.com/2019/07/road-to-containing-iscsi/
-    chroot /host  ${ISCSIADM_HOST_PATH} "${@:1}"
+    # exec, so that the plugin's stop of a command reaches the host's tool.
+    exec chroot /host  ${ISCSIADM_HOST_PATH} "${@:1}"
     #chroot /host /usr/bin/env -i PATH="/usr/sbin:/usr/bin:/sbin:/bin" ${ISCSIADM_HOST_PATH} "${@:1}"
     ;;
@@ -20,5 +21,5 @@ case ${ISCSIADM_HOST_STRATEGY} in
       exit 1
     fi
-    nsenter --mount="/proc/${iscsid_pid}/ns/mnt" --net="/proc/${iscsid_pid}/ns/net" -- ${ISCSIADM_HOST_PATH} "${@:1}"
+    exec nsenter --mount="/proc/${iscsid_pid}/ns/mnt" --net="/proc/${iscsid_pid}/ns/net" -- ${ISCSIADM_HOST_PATH} "${@:1}"
     ;;
 
new file mode 100644
--- /dev/null
+++ b/pkg/node/callmount.go
@@ -0,0 +1,103 @@
+package node
+
+import (
+	"context"
+	"fmt"
+	"os/exec"
+	"time"
+
+	"google.golang.org/grpc/status"
+	mount "k8s.io/mount-utils"
+	kexec "k8s.io/utils/exec"
+)
+
+// commandWaitDelay bounds the wait for the output of a command that its call
+// stopped, when a process it started keeps that output open.
+const commandWaitDelay = 5 * time.Second
+
+// command makes a command that ends with the call of ctx.
+func command(ctx context.Context, name string, args ...string) *exec.Cmd {
+	cmd := exec.CommandContext(ctx, name, args...)
+	cmd.WaitDelay = commandWaitDelay
+	return cmd
+}
+
+// callError answers the error of the call's context, DeadlineExceeded or
+// Canceled, when the call ended before err came, and err otherwise.
+func callError(ctx context.Context, err error) error {
+	if ctx.Err() != nil {
+		return status.FromContextError(ctx.Err()).Err()
+	}
+	return err
+}
+
+// callExec runs the mount library's blkid, fsck and mkfs with the call's context.
+type callExec struct {
+	kexec.Interface
+	ctx context.Context
+}
+
+func (e callExec) Command(cmd string, args ...string) kexec.Cmd {
+	return e.Interface.CommandContext(e.ctx, cmd, args...)
+}
+
+// callMounter runs mount and umount with the call's context, which the
+// library's Mounter does not. Its other methods are the library's.
+type callMounter struct {
+	mount.Interface
+	ctx context.Context
+}
+
+func withCall(ctx context.Context, mounter mount.Interface) *callMounter {
+	return &callMounter{Interface: mounter, ctx: ctx}
+}
+
+func (m *callMounter) Mount(source, target, fstype string, options []string) error {
+	return m.MountSensitive(source, target, fstype, options, nil)
+}
+
+// MountSensitive mounts as the library does: a bind first, then a remount
+// with the options, which a bind ignores.
+func (m *callMounter) MountSensitive(source, target, fstype string, options, sensitiveOptions []string) error {
+	bind, bindOpts, remountOpts, remountSensitive := mount.MakeBindOptsSensitive(options, sensitiveOptions)
+	if !bind {
+		return m.mount(mount.MakeMountArgsSensitive(source, target, fstype, options, sensitiveOptions))
+	}
+	if err := m.mount(mount.MakeMountArgsSensitive(source, target, fstype, bindOpts, nil)); err != nil {
+		return err
+	}
+	return m.mount(mount.MakeMountArgsSensitive(source, target, fstype, remountOpts, remountSensitive))
+}
+
+// mount runs mount(8); its error has logArgs, where each sensitive option is
+// <masked>, as the library's error has.
+func (m *callMounter) mount(args []string, logArgs string) error {
+	if out, err := command(m.ctx, "mount", args...).CombinedOutput(); err != nil {
+		return fmt.Errorf("mount failed: %v\nMounting command: mount\nMounting arguments: %s\nOutput: %s",
+			err, logArgs, out)
+	}
+	return nil
+}
+
+func (m *callMounter) Unmount(target string) error {
+	return umount(m.ctx, target)
+}
+
+// UnmountWithForce runs umount for umountTimeout at most, then umount -f, as
+// the library does, both within the time of the call.
+func (m *callMounter) UnmountWithForce(target string, umountTimeout time.Duration) error {
+	ctx, cancel := context.WithTimeout(m.ctx, umountTimeout)
+	defer cancel()
+	err := umount(ctx, target)
+	if err != nil && ctx.Err() != nil && m.ctx.Err() == nil {
+		err = umount(m.ctx, "-f", target)
+	}
+	return err
+}
+
+func umount(ctx context.Context, args ...string) error {
+	if out, err := command(ctx, "umount", args...).CombinedOutput(); err != nil {
+		return fmt.Errorf("unmount failed: %v\nUnmounting arguments: %v\nOutput: %s", err, args, out)
+	}
+	return nil
+}
--- a/pkg/node/host.go
+++ b/pkg/node/host.go
@@ -91,7 +91,8 @@ func FormatMountVolume(ctx context.Context, volumeCapability csi.VolumeCapabilit
 	var err error
 	var msg string
+	// blkid, fsck, mkfs and mount end with the call.
 	m := mount.SafeFormatAndMount{
-		Interface: mount.New(""),
-		Exec:      kexec.New(),
+		Interface: withCall(ctx, mount.New("")),
+		Exec:      callExec{Interface: kexec.New(), ctx: ctx},
 	}
 
@@ -197,5 +198,5 @@ func BindVolume(ctx context.Context, mounter mount.Interface, from string, to st
 		opts = append(opts, "ro")
 	}
-	if err := mounter.Mount(from, to, "", opts); err != nil {
+	if err := withCall(ctx, mounter).Mount(from, to, "", opts); err != nil {
 		l.Errorf("Unable to bind %s to %s: %s", from, to, err.Error())
 		return status.Error(codes.Internal, err.Error())
@@ -215,4 +216,5 @@ func UmountVolume(ctx context.Context, umounter mount.MounterForceUnmounter, mnt
 
 	l.Debugf("Umounting %s", mnt)
+	umounter = withCall(ctx, umounter)
 	if mp, _ := umounter.IsMountPoint(mnt); mp == true {
 		if err := umounter.UnmountWithForce(mnt, time.Minute); err != nil {
--- a/pkg/node/iscsi_stage.go
+++ b/pkg/node/iscsi_stage.go
@@ -83,5 +83,5 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 		fullPortal := addr + ":" + port
 
-		_, err := exec.Command("iscsiadm", "-m", "discovery", "-p", fullPortal, "-t", iqn, "-o", "new").Output()
+		_, err := iscsiadm(ctx, "-m", "discovery", "-p", fullPortal, "-t", iqn, "-o", "new")
 		if err != nil {
 			l.Warnf("Unable to discover target record for target  %s error: %s", iqn, err.Error())
@@ -91,5 +91,5 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 		}
 
-		_, err = exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "new").Output()
+		_, err = iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "new")
 		if err != nil {
 			l.Warnf("Unable to create target record for target  %s error: %s", iqn, err.Error())
@@ -99,9 +99,9 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 		}
 
-		out, err := exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--login").Output()
+		_, err = iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "--login")
 		if err != nil {
 			// t.ClearChapCred()
-			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete").Run()
-			l.Warnf("Unable to togin into target %s error: %s (%v)", iqn, out, err.Error())
+			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete")
+			l.Warnf("Unable to log in to target %s: %s", iqn, err.Error())
 			continue
 			// msg := fmt.Sprintf("Unable to togin into target %s error: %s (%v)", iqn, out, err.Error())
@@ -111,6 +111,6 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 		devicePath := strings.Join([]string{deviceIPPath, fullPortal, "iscsi", iqn, "lun", lun}, "-")
 		if err = FormatMountVolume(ctx, *req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath()); err != nil {
-			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--logout").Run()
-			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete").Run()
+			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "--logout")
+			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete")
 			msg := fmt.Sprintf("Failure in disk attaching procedure, err %s", err.Error())
 			l.Error(msg)
@@ -123,4 +123,17 @@ func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVo
 }
 
+// iscsiadm runs iscsiadm with args, as a command that ends with the call of
+// ctx, and returns what it printed. Its error names the command, wraps the
+// error of the run, so that the exit status can be read from it, and holds
+// what the command printed. An iscsiadm that cannot be run at all fails the
+// same way.
+func iscsiadm(ctx context.Context, args ...string) ([]byte, error) {
+	out, err := command(ctx, "iscsiadm", args...).CombinedOutput()
+	if err != nil {
+		return out, fmt.Errorf("iscsiadm %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
+	}
+	return out, nil
+}
+
 // StageVolume discovers iscsi target and attachs it
 func (np *NodePlugin) ISCSiUnStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error {
--- a/pkg/node/nodeplugin.go
+++ b/pkg/node/nodeplugin.go
@@ -132,5 +132,5 @@ func (np *NodePlugin) NodeStageVolume(
 
 	if err := np.StageVolume(ctx, req); err != nil {
-		return nil, err
+		return nil, callError(ctx, err)
 	}
 	return &csi.NodeStageVolumeResponse{}, nil
```

**[impl_plugin_node_lock_per_volume_taken](#impl_plugin_node_lock_per_volume_taken)**, stage 5. The lock is taken only for a volume ID that is not empty.

```diff
--- a/pkg/node/nodeplugin.go
+++ b/pkg/node/nodeplugin.go
@@ -21,4 +21,5 @@ import (
 	"fmt"
 	"os"
+	"sync"
 
 	"github.com/container-storage-interface/spec/lib/go/csi"
@@ -44,4 +45,8 @@ type NodePlugin struct {
 	l       *log.Entry
 	mounter mount.Interface
+
+	// The IDs of the volumes that a call works on, under volumesAccess.
+	volumesAccess    sync.Mutex
+	volumesInProcess map[string]bool
 }
 
@@ -62,8 +67,32 @@ func GetNodePlugin(l *log.Entry) (*NodePlugin, error) {
 	mounter := mount.New("")
 	np.mounter = mounter
+	np.volumesInProcess = make(map[string]bool)
 	l.Debug("Init node plugin")
 	return &np, nil
 }
 
+// lockVolume takes the lock of a volume for one call. It answers Aborted while
+// another call holds it. An empty ID takes no lock, so that the request goes
+// on to the checks that answer it InvalidArgument.
+func (np *NodePlugin) lockVolume(volumeID string) error {
+	if volumeID == "" {
+		return nil
+	}
+	np.volumesAccess.Lock()
+	defer np.volumesAccess.Unlock()
+	if np.volumesInProcess[volumeID] {
+		return status.Errorf(codes.Aborted, "Volume %s is busy with another call", volumeID)
+	}
+	np.volumesInProcess[volumeID] = true
+	return nil
+}
+
+// unlockVolume releases the lock that lockVolume took.
+func (np *NodePlugin) unlockVolume(volumeID string) {
+	np.volumesAccess.Lock()
+	defer np.volumesAccess.Unlock()
+	delete(np.volumesInProcess, volumeID)
+}
+
 // NodeExpandVolume responsible for update of file system on volume
 func (np *NodePlugin) NodeExpandVolume(ctx context.Context, in *csi.NodeExpandVolumeRequest) (*csi.NodeExpandVolumeResponse, error) {
@@ -108,4 +137,9 @@ func (np *NodePlugin) NodeStageVolume(
 	ctx = jcom.WithLogger(ctx, l)
 
+	if err := np.lockVolume(req.GetVolumeId()); err != nil {
+		return nil, err
+	}
+	defer np.unlockVolume(req.GetVolumeId())
+
 	l.Debugf("Node Stage Volume %s", req.VolumeId)
 	l.Debugf("PublishContext %+v", req.GetPublishContext())
@@ -150,4 +184,9 @@ func (np *NodePlugin) NodeUnstageVolume(
 	ctx = jcom.WithLogger(ctx, l)
 
+	if err := np.lockVolume(req.GetVolumeId()); err != nil {
+		return nil, err
+	}
+	defer np.unlockVolume(req.GetVolumeId())
+
 	l.Debugf("Node Unstage Volume %s", req.GetVolumeId())
 	var ok bool
@@ -179,4 +218,9 @@ func (np *NodePlugin) NodePublishVolume(
 	ctx = jcom.WithLogger(ctx, l)
 
+	if err := np.lockVolume(req.GetVolumeId()); err != nil {
+		return nil, err
+	}
+	defer np.unlockVolume(req.GetVolumeId())
+
 	l.Debugf("Node Publish Volume %s", req.GetVolumeId())
 
@@ -220,4 +264,9 @@ func (np *NodePlugin) NodeUnpublishVolume(
 	ctx = jcom.WithLogger(ctx, l)
 
+	if err := np.lockVolume(req.GetVolumeId()); err != nil {
+		return nil, err
+	}
+	defer np.unlockVolume(req.GetVolumeId())
+
 	l.Debugf("Node Unpublish Volume %s", req.GetVolumeId())
 
```

**[impl_plugin_node_log_names_no_mount_flags](#impl_plugin_node_log_names_no_mount_flags)**, stage 5. The `ro` of a read-only stage goes last among the sensitive options, after the capability's mount flags, as the diff of [impl_plugin_node_stage_mounts_reader_only_volume_read_only](#impl_plugin_node_stage_mounts_reader_only_volume_read_only) appends it to them: the library puts the plain options first (k8s.io/mount-utils v0.30.0, `mount_linux.go:327-331`), so an `ro` among them would lose to a flag `rw`. The library finds `ro` among the sensitive options too (`:519-534`), and its log writes `<masked>` for it. The option `nouuid` of `xfs` goes among the plain options.

```diff
--- a/deploy/dev/node.yaml
+++ b/deploy/dev/node.yaml
@@ -100,5 +100,5 @@ spec:
             - --node
             - --identity
-            - --loglevel=DEBUG
+            - --loglevel=INFO
               #- --config=/config/node-cfg.yaml
 
--- a/deploy/joviandss/iscsi/joviandss-csi-node.yaml
+++ b/deploy/joviandss/iscsi/joviandss-csi-node.yaml
@@ -100,5 +100,5 @@ spec:
             - --node
             - --identity
-            - --loglevel=DEBUG
+            - --loglevel=INFO
               #- --config=/config/node-cfg.yaml
 
--- a/deploy/joviandss/nfs/joviandss-csi-node.yaml
+++ b/deploy/joviandss/nfs/joviandss-csi-node.yaml
@@ -100,5 +100,5 @@ spec:
             - --node
             - --identity
-            - --loglevel=DEBUG
+            - --loglevel=INFO
               #- --config=/config/node-cfg.yaml
 
--- a/pkg/node/host.go
+++ b/pkg/node/host.go
@@ -114,5 +114,7 @@ func FormatMountVolume(ctx context.Context, volumeCapability csi.VolumeCapabilit
 	mOpt := volumeCapability.GetMount().GetMountFlags()
 
-	if err = m.FormatAndMount(device, location, fsType, mOpt); err != nil {
+	// The mount flags go to the library as sensitive options: it writes
+	// <masked> for each of them in its error and its log.
+	if err = m.FormatAndMountSensitive(device, location, fsType, nil, mOpt); err != nil {
 		msg = fmt.Sprintf("Unable to mount device %s, Err: %s",
 			location, err.Error())
--- a/pkg/node/nodeplugin.go
+++ b/pkg/node/nodeplugin.go
@@ -111,5 +111,8 @@ func (np *NodePlugin) NodeStageVolume(
 	l.Debugf("PublishContext %+v", req.GetPublishContext())
 	l.Debugf("StagingTargetPath %s", req.GetStagingTargetPath())
-	l.Debugf("VolumeCapability %+v", req.GetVolumeCapability())
+	// The capability is logged by its access mode and type alone: its mount
+	// flags come from a StorageClass and can hold a password.
+	l.Debugf("VolumeCapability: access mode %s, block %t",
+		req.GetVolumeCapability().GetAccessMode().GetMode(), req.GetVolumeCapability().GetBlock() != nil)
 	var msg string
 	var err error
```

**[impl_plugin_rest_idletimeout_defaults_to_120s](#impl_plugin_rest_idletimeout_defaults_to_120s)**, stage 6. The test of an empty `idletimeout` (`pkg/rest/rproxy_test.go:313`) changes with it. `TestGuideExamplesAreReadAsWritten` (`pkg/common/common_test.go:57-100`) reads the first example of `docs/configuration.md` and of `docs/configuration-nfs.md` beside `deploy/cfg/cfg.yaml`, with one expectation for the three. So the diff sets `idletimeout: 120s` in the two guides' examples too, and the test's expectation (`:91`) to `120s`.

```diff
--- a/deploy/cfg/cfg.yaml
+++ b/deploy/cfg/cfg.yaml
@@ -12,5 +12,5 @@ endpoint :
   # cafile: /config/ca.pem # the certificate of the storage, or of its CA
   # insecure: true         # no check at all
-  idletimeout: 30s
+  idletimeout: 120s
   tries: 3        # a GET answered without data is sent this many times in all
   retrydelay: 1s  # the pause before it is sent again
--- a/deploy/dev/cfg.yaml
+++ b/deploy/dev/cfg.yaml
@@ -12,5 +12,5 @@ endpoint :
   pool: Pool-0  # Pool-0
   tries: 3
-  idletimeout: 30s
+  idletimeout: 120s
 iscsi:
   iqn : iqn.csi.2019-04 
--- a/docs/configuration-nfs.md
+++ b/docs/configuration-nfs.md
@@ -23,5 +23,5 @@ endpoint:
   user: admin
   pass: admin
-  idletimeout: 30s
+  idletimeout: 120s
   tries: 3
   retrydelay: 1s
--- a/docs/configuration.md
+++ b/docs/configuration.md
@@ -23,5 +23,5 @@ endpoint:
   user: admin
   pass: admin
-  idletimeout: 30s
+  idletimeout: 120s
   tries: 3
   retrydelay: 1s
--- a/pkg/common/common.go
+++ b/pkg/common/common.go
@@ -66,5 +66,5 @@ type RestEndpointCfg struct {
 	CAFile string `json:"cafile,omitempty" yaml:"cafile"`
 	// IdleTimeOut is how long the plugin waits for the reply to one request,
-	// a duration such as 30s.
+	// a duration such as 30s: 120s when it is not set.
 	IdleTimeOut string `json:"idletimeout,omitempty" yaml:"idletimeout"`
 	// Tries is how many times a GET answered 204, without data, is sent in
--- a/pkg/common/common_test.go
+++ b/pkg/common/common_test.go
@@ -89,5 +89,5 @@ func TestGuideExamplesAreReadAsWritten(t *testing.T) {
 			t.Errorf("%s: the endpoint is read as %+v", name, e.Addrs)
 		}
-		if e.IdleTimeOut != "30s" || e.Tries != 3 || e.RetryDelay != "1s" || e.Prot != "" {
+		if e.IdleTimeOut != "120s" || e.Tries != 3 || e.RetryDelay != "1s" || e.Prot != "" {
 			t.Errorf("%s: idletimeout %q, tries %d, retrydelay %q, prot %q", name, e.IdleTimeOut, e.Tries, e.RetryDelay, e.Prot)
 		}
--- a/pkg/rest/rproxy.go
+++ b/pkg/rest/rproxy.go
@@ -45,4 +45,7 @@ const (
 	defaultRetryDelay   = time.Second
 	defaultMaxReplySize = 1 << 20 // 1 MiB
+	// defaultIdleTimeout bounds one whole request. It is longer than the
+	// slowest volume delete recorded, 112 s in a pool of a hundred volumes.
+	defaultIdleTimeout = 120 * time.Second
 )
 
@@ -183,7 +186,10 @@ func SetupRestProxy(rp *RestProxy, cfg *jcom.RestEndpointCfg, l *logrus.Entry) e
 		return fmt.Errorf("prot: %q is refused, the plugin uses https only", cfg.Prot)
 	}
-	timeout, err := time.ParseDuration(cfg.IdleTimeOut)
-	if err != nil {
-		return fmt.Errorf("idletimeout: %w", err)
+	var err error
+	timeout := defaultIdleTimeout
+	if cfg.IdleTimeOut != "" {
+		if timeout, err = time.ParseDuration(cfg.IdleTimeOut); err != nil {
+			return fmt.Errorf("idletimeout: %w", err)
+		}
 	}
 	retryDelay := defaultRetryDelay
--- a/pkg/rest/rproxy_test.go
+++ b/pkg/rest/rproxy_test.go
@@ -150,7 +150,7 @@ func TestDeleteAnswered204IsSentOnce(t *testing.T) {
 }
 
-// tries is 3 and retrydelay 1 s when the configuration does not set them;
-// tries 1 means no second request; a retrydelay that is not a duration is
-// refused by its name.
+// tries is 3, retrydelay 1 s and idletimeout 120 s when the configuration
+// does not set them; tries 1 means no second request; a retrydelay that is
+// not a duration is refused by its name.
 func TestTriesAndRetryDelay(t *testing.T) {
 	l, _ := testLogger()
@@ -173,4 +173,19 @@ func TestTriesAndRetryDelay(t *testing.T) {
 	}
 
+	// a set idletimeout is kept; one not set is 120 s
+	for _, c := range []struct {
+		set  string
+		want time.Duration
+	}{{"30s", 30 * time.Second}, {"", 120 * time.Second}} {
+		cfg.IdleTimeOut = c.set
+		rp = RestProxy{}
+		if err := SetupRestProxy(&rp, &cfg, l); err != nil {
+			t.Fatalf("idletimeout %q: %v", c.set, err)
+		}
+		if got := rp.httpRestProxy.Timeout; got != c.want {
+			t.Errorf("idletimeout %q: request timeout %s, want %s", c.set, got, c.want)
+		}
+	}
+
 	cfg.RetryDelay = "soon"
 	rp = RestProxy{}
@@ -311,5 +326,4 @@ func TestSetupErrorIsReturnedByEveryCall(t *testing.T) {
 		{"prot", func(cfg *jcom.RestEndpointCfg) { cfg.Prot = "http" }},
 		{"idletimeout", func(cfg *jcom.RestEndpointCfg) { cfg.IdleTimeOut = "soon" }},
-		{"idletimeout", func(cfg *jcom.RestEndpointCfg) { cfg.IdleTimeOut = "" }},
 		{"retrydelay", func(cfg *jcom.RestEndpointCfg) { cfg.RetryDelay = "later" }},
 	} {
```

**[impl_plugin_deploy_sidecar_timeouts_set](#impl_plugin_deploy_sidecar_timeouts_set)**, stage 6.

```diff
--- a/deploy/dev/controller.yaml
+++ b/deploy/dev/controller.yaml
@@ -152,4 +152,7 @@ spec:
             - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
             - --volume-name-prefix=pvc-ns
+            # longer than idletimeout, 120 s: a request that hangs fails in
+            # the plugin before the provisioner gives up on its call
+            - --timeout=150s
           volumeMounts:
             - name: socket-dir
@@ -176,4 +179,6 @@ spec:
             - --v=3
             - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
+            # the default, 15 s, is shorter than a publish, about 25 s at the median
+            - --timeout=60s
           volumeMounts:
             - name: socket-dir
--- a/deploy/joviandss/iscsi/joviandss-csi-controller.yaml
+++ b/deploy/joviandss/iscsi/joviandss-csi-controller.yaml
@@ -149,4 +149,7 @@ spec:
             - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
             - --volume-name-prefix=pvc-ns
+            # longer than idletimeout, 120 s: a request that hangs fails in
+            # the plugin before the provisioner gives up on its call
+            - --timeout=150s
           volumeMounts:
             - name: socket-dir
@@ -173,4 +176,6 @@ spec:
             - --v=3
             - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
+            # the default, 15 s, is shorter than a publish, about 25 s at the median
+            - --timeout=60s
           volumeMounts:
             - name: socket-dir
--- a/deploy/joviandss/nfs/joviandss-csi-controller.yaml
+++ b/deploy/joviandss/nfs/joviandss-csi-controller.yaml
@@ -149,4 +149,7 @@ spec:
             - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
             - --volume-name-prefix=pvc-ns
+            # longer than idletimeout, 120 s: a request that hangs fails in
+            # the plugin before the provisioner gives up on its call
+            - --timeout=150s
           volumeMounts:
             - name: socket-dir
@@ -173,4 +176,6 @@ spec:
             - --v=3
             - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
+            # the default, 15 s, is shorter than a publish, about 25 s at the median
+            - --timeout=60s
           volumeMounts:
             - name: socket-dir
```

**[impl_plugin_rest_request_log_line_shows_duration_port_and_reuse](#impl_plugin_rest_request_log_line_shows_duration_port_and_reuse)**, stage 6. The duration runs until the reply's header has come. A test that reads the line (`pkg/rest/calls_test.go:214`) changes with it.

```diff
--- a/pkg/rest/calls_test.go
+++ b/pkg/rest/calls_test.go
@@ -162,6 +162,7 @@ func TestStatusThatIsNoSuccess(t *testing.T) {
 }
 
-// The request log is one Debug line for each reply: the method, the path
-// and the status. Neither the body of a request, which can hold a CHAP
+// The request log is one Debug line for each request: the method, the
+// path and the status, then the duration, the local port and the reuse of
+// its connection. Neither the body of a request, which can hold a CHAP
 // password, nor a header, which holds the REST password, reaches the log
 // at any level, whether the call succeeds or fails.
@@ -211,5 +212,5 @@ func TestRequestLogHoldsNoSecret(t *testing.T) {
 				}
 			}
-			if e.Level == logrus.DebugLevel && e.Message == fmt.Sprintf("POST api/v4/pools/Pool-0/san/iscsi/targets: %d", reply.status) {
+			if e.Level == logrus.DebugLevel && strings.HasPrefix(e.Message, fmt.Sprintf("POST api/v4/pools/Pool-0/san/iscsi/targets: %d (", reply.status)) {
 				requestLines++
 			}
--- a/pkg/rest/rproxy.go
+++ b/pkg/rest/rproxy.go
@@ -29,5 +29,7 @@ import (
 	"net"
 	"net/http"
+	"net/http/httptrace"
 	"os"
+	"strconv"
 	"sync"
 	"time"
@@ -100,5 +102,27 @@ func (rp *RestProxy) Send(ctx context.Context, method string, path string, data
 	req.Header.Set("User-Agent", "Kubernetes CSI Plugin")
 
+	// The connection the request goes out on, for the request log.
+	var conn httptrace.GotConnInfo
+	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
+		GotConn: func(info httptrace.GotConnInfo) { conn = info },
+	}))
+
+	start := time.Now()
 	res, err := rp.httpRestProxy.Do(req)
+	took := time.Since(start)
+
+	// The request log: one line for each request, with the method, the path
+	// with its query string, the status or the error of a request that got
+	// no reply, how long it took, and the local port and reuse of its
+	// connection.
+	var outcome string
+	if err != nil {
+		outcome = err.Error()
+	} else {
+		outcome = strconv.Itoa(res.StatusCode)
+	}
+	jcom.LFC(ctx).WithFields(logrus.Fields{"func": "Send", "section": "rest"}).
+		Debugf("%s %s: %s (%s, local port %s, reused %t)", method, path, outcome, took, localPort(conn.Conn), conn.Reused)
+
 	if err != nil {
 		return 0, nil, transportError(err) // res is nil: no reply came
@@ -106,9 +130,4 @@ func (rp *RestProxy) Send(ctx context.Context, method string, path string, data
 	defer res.Body.Close()
 
-	// The request log: one line for each reply, with the method, the path
-	// with its query string and the status.
-	jcom.LFC(ctx).WithFields(logrus.Fields{"func": "Send", "section": "rest"}).
-		Debugf("%s %s: %d", method, path, res.StatusCode)
-
 	// No more of a reply is read than one byte past maxreplysize: that byte
 	// tells a reply over the limit from one of exactly the limit, which a
@@ -125,4 +144,16 @@ func (rp *RestProxy) Send(ctx context.Context, method string, path string, data
 }
 
+// localPort names the local port of a request's connection, or "none" when
+// the request got no connection.
+func localPort(c net.Conn) string {
+	if c == nil {
+		return "none"
+	}
+	if a, ok := c.LocalAddr().(*net.TCPAddr); ok {
+		return strconv.Itoa(a.Port)
+	}
+	return c.LocalAddr().String()
+}
+
 // transportError names the kind of failure of a request that got no reply.
 // It never reads the reply that did not come.
--- a/pkg/rest/rproxy_test.go
+++ b/pkg/rest/rproxy_test.go
@@ -623,2 +623,33 @@ func TestMaxReplySizeSetting(t *testing.T) {
 	}
 }
+
+// The request log line shows whether the connection was reused, and a
+// request that got no reply leaves a line too, with its error.
+func TestRequestLogLineShowsConnection(t *testing.T) {
+	app := newFakeAppliance(t)
+	sendLine := func() string {
+		var lines []string
+		for _, e := range app.log.entries {
+			if e.Level == logrus.DebugLevel && e.Data["func"] == "Send" {
+				lines = append(lines, e.Message)
+			}
+		}
+		app.log.entries = nil
+		if len(lines) != 1 {
+			t.Fatalf("%d request log lines, want 1: %q", len(lines), lines)
+		}
+		return lines[0]
+	}
+	for _, reused := range []bool{false, true} {
+		app.ep.GetPool(app.ctx, "Pool-0")
+		if line, want := sendLine(), fmt.Sprintf(", reused %t)", reused); !strings.Contains(line, ": 200 (") ||
+			!strings.Contains(line, ", local port ") || !strings.HasSuffix(line, want) {
+			t.Errorf("request log line %q, want the status, a local port and %q", line, want)
+		}
+	}
+	app.srv.Close()
+	app.ep.GetPool(app.ctx, "Pool-0")
+	if line := sendLine(); !strings.HasPrefix(line, "GET api/v4/pools/Pool-0: ") || strings.Contains(line, ": 200 (") {
+		t.Errorf("a request without a reply: log line %q, want its error", line)
+	}
+}
```

**[impl_plugin_deploy_kubelet_directory_shared_with_host](#impl_plugin_deploy_kubelet_directory_shared_with_host)**, stage 6.

```diff
--- a/deploy/dev/node.yaml
+++ b/deploy/dev/node.yaml
@@ -115,6 +115,9 @@ spec:
             #- name: config
             #  mountPath: /config
+            # the kubelet's directory, with the staging paths and the pods'
+            # directories: a mount made here reaches the host and outlives
+            # a restart of this container
             - name: mount-dir
-              mountPath: /var/lib/kubelet/pods
+              mountPath: /var/lib/kubelet
               mountPropagation: Bidirectional
             - mountPath: /var/lib/iscsi
@@ -148,5 +151,5 @@ spec:
         - name: mount-dir
           hostPath:
-            path: /var/lib/kubelet/pods
+            path: /var/lib/kubelet
             type: Directory
         - name: config
--- a/deploy/joviandss/iscsi/joviandss-csi-node.yaml
+++ b/deploy/joviandss/iscsi/joviandss-csi-node.yaml
@@ -115,6 +115,9 @@ spec:
             #- name: config
             #  mountPath: /config
+            # the kubelet's directory, with the staging paths and the pods'
+            # directories: a mount made here reaches the host and outlives
+            # a restart of this container
             - name: mount-dir
-              mountPath: /var/lib/kubelet/pods
+              mountPath: /var/lib/kubelet
               mountPropagation: Bidirectional
             - mountPath: /var/lib/iscsi
@@ -148,5 +151,5 @@ spec:
         - name: mount-dir
           hostPath:
-            path: /var/lib/kubelet/pods
+            path: /var/lib/kubelet
             type: Directory
         - name: config
--- a/deploy/joviandss/nfs/joviandss-csi-node.yaml
+++ b/deploy/joviandss/nfs/joviandss-csi-node.yaml
@@ -115,6 +115,9 @@ spec:
             #- name: config
             #  mountPath: /config
+            # the kubelet's directory, with the staging paths and the pods'
+            # directories: a mount made here reaches the host and outlives
+            # a restart of this container
             - name: mount-dir
-              mountPath: /var/lib/kubelet/pods
+              mountPath: /var/lib/kubelet
               mountPropagation: Bidirectional
             - mountPath: /usr/local/lib
@@ -137,5 +140,5 @@ spec:
         - name: mount-dir
           hostPath:
-            path: /var/lib/kubelet/pods
+            path: /var/lib/kubelet
             type: Directory
         - name: config
```

**[impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths](#impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths)**, stage 6. Keep the `exec` of [impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call) when the two are merged. It finds `iscsid` with `pgrep -o`.

```diff
--- a/deploy/container/scripts/iscsiadm
+++ b/deploy/container/scripts/iscsiadm
@@ -2,12 +2,35 @@
 
 : "${ISCSIADM_HOST_STRATEGY:=chroot}"
-: "${ISCSIADM_HOST_PATH:=/usr/local/sbin/iscsiadm}"
+
+# The usual paths of the host's iscsiadm, tried in turn when
+# ISCSIADM_HOST_PATH is not set. The last is the path on Talos.
+usual_paths=(/usr/sbin/iscsiadm /sbin/iscsiadm /usr/local/sbin/iscsiadm)
 
 echoerr() { printf "%s\n" "$*" >&2; }
 
+# host_iscsiadm prints the path of the host's iscsiadm: ISCSIADM_HOST_PATH
+# when it is set, else the first usual path that holds the tool under the
+# root given. It fails, and names the paths it tried, when none does.
+host_iscsiadm() {
+  local root=$1 p
+  if [[ -n "${ISCSIADM_HOST_PATH}" ]]; then
+    printf "%s\n" "${ISCSIADM_HOST_PATH}"
+    return 0
+  fi
+  for p in "${usual_paths[@]}"; do
+    if [[ -x "${root}${p}" ]]; then
+      printf "%s\n" "${p}"
+      return 0
+    fi
+  done
+  echoerr "no iscsiadm on the host, tried: ${usual_paths[*]}; set ISCSIADM_HOST_PATH to its path"
+  return 1
+}
+
 case ${ISCSIADM_HOST_STRATEGY} in
   chroot)
     # https://engineering.docker.com/2019/07/road-to-containing-iscsi/
-    chroot /host  ${ISCSIADM_HOST_PATH} "${@:1}"
+    path=$(host_iscsiadm /host) || exit 1
+    chroot /host  "${path}" "${@:1}"
     #chroot /host /usr/bin/env -i PATH="/usr/sbin:/usr/bin:/sbin:/bin" ${ISCSIADM_HOST_PATH} "${@:1}"
     ;;
@@ -15,10 +38,13 @@ case ${ISCSIADM_HOST_STRATEGY} in
   nsenter)
     # https://github.com/siderolabs/extensions/issues/38#issuecomment-1125403043
-    iscsid_pid=$(pgrep iscsid)
+    # iscsid can run as two processes: -o takes the oldest, one pid alone
+    iscsid_pid=$(pgrep -o iscsid)
     if [[ "${iscsid_pid}x" == "x" ]]; then
       echoerr "failed to find iscsid pid for nsenter"
       exit 1
     fi
-    nsenter --mount="/proc/${iscsid_pid}/ns/mnt" --net="/proc/${iscsid_pid}/ns/net" -- ${ISCSIADM_HOST_PATH} "${@:1}"
+    # the paths are tested as iscsid sees them, in its mount namespace
+    path=$(host_iscsiadm "/proc/${iscsid_pid}/root") || exit 1
+    nsenter --mount="/proc/${iscsid_pid}/ns/mnt" --net="/proc/${iscsid_pid}/ns/net" -- "${path}" "${@:1}"
     ;;
 
--- a/deploy/dev/node.yaml
+++ b/deploy/dev/node.yaml
@@ -108,4 +108,10 @@ spec:
                 fieldRef:
                   fieldPath: spec.nodeName
+            # The path of iscsiadm on the host, here the path on Talos.
+            # Give the path your hosts use, or take the variable out: the
+            # image then tries /usr/sbin/iscsiadm, /sbin/iscsiadm and
+            # /usr/local/sbin/iscsiadm in turn.
+            - name: ISCSIADM_HOST_PATH
+              value: /usr/local/sbin/iscsiadm
           volumeMounts:
             - name: host
--- a/deploy/joviandss/iscsi/joviandss-csi-node.yaml
+++ b/deploy/joviandss/iscsi/joviandss-csi-node.yaml
@@ -108,4 +108,10 @@ spec:
                 fieldRef:
                   fieldPath: spec.nodeName
+            # The path of iscsiadm on the host, here the path on Talos.
+            # Give the path your hosts use, or take the variable out: the
+            # image then tries /usr/sbin/iscsiadm, /sbin/iscsiadm and
+            # /usr/local/sbin/iscsiadm in turn.
+            - name: ISCSIADM_HOST_PATH
+              value: /usr/local/sbin/iscsiadm
           volumeMounts:
             - name: host
```

**[impl_plugin_deploy_examples_ask_for_single_node_access](#impl_plugin_deploy_examples_ask_for_single_node_access)**, stage 6. The claims keep their name, `joviandss-pvc-rw-many`.

```diff
--- a/deploy/dev/nginx-pvc.yaml
+++ b/deploy/dev/nginx-pvc.yaml
@@ -5,5 +5,5 @@ metadata:
 spec:
   accessModes:
-    - ReadWriteMany
+    - ReadWriteOnce
   resources:
     requests:
--- a/deploy/example/nginx-pvc.yaml
+++ b/deploy/example/nginx-pvc.yaml
@@ -5,5 +5,5 @@ metadata:
 spec:
   accessModes:
-    - ReadWriteMany
+    - ReadWriteOnce
   resources:
     requests:
```

### Compliance matrix
[Compliance_matrix](#compliance-matrix)

Table 9 lists every finding once, under the part and the call where it is
fixed. The parts are those of [Options considered](#options-considered).
Table 10 lists the findings that break each rule. A finding in no row breaks
no rule. It is a fault in how the plugin runs.

**Table 9 — Findings by part and call** · `tbl_compliance_by_call`

| Part | Call | Findings |
|---|---|---|
| controller and driver, 35 | CreateVolume | [bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source), [bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked), [bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured), [bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size), [bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists) |
| | DeleteVolume | [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser), [bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal) |
| | ListVolumes | [crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source](#crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source) |
| | ControllerPublishVolume | [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked), [bug_plugin_driver_iscsi_publish_target_wait_does_not_wait](#bug_plugin_driver_iscsi_publish_target_wait_does_not_wait), [bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn](#bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn), [security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator), [bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached), [bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset](#bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset), [bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok), [bug_plugin_publish_and_stage_access_mode_not_checked](#bug_plugin_publish_and_stage_access_mode_not_checked) |
| | ValidateVolumeCapabilities | [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability), [crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode) |
| | CreateSnapshot | [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty), [bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes), [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit), [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok) |
| | DeleteSnapshot | [crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error), [dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots) |
| | ListSnapshots | [crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot), [bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition), [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot), [bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin](#bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin) |
| | every call that takes an ID | [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_driver_plain_name_read_back_drops_underscores](#bug_plugin_driver_plain_name_read_back_drops_underscores) |
| | every controller call | [bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer), [bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken), [crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error), [crash_plugin_ctrl_setup_reads_nil_config_without_config_flag](#crash_plugin_ctrl_setup_reads_nil_config_without_config_flag) |
| | every call, the node's too | [crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery) |
| node, 20 | NodeStageVolume | [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored), [bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted), [crash_plugin_node_stage_reads_nil_volume_capability](#crash_plugin_node_stage_reads_nil_volume_capability), [dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume), [bug_plugin_node_reader_only_volume_staged_read_write](#bug_plugin_node_reader_only_volume_staged_read_write), [bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login), [security_plugin_node_debug_log_prints_volume_capability](#security_plugin_node_debug_log_prints_volume_capability), [bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok), [dataloss_plugin_node_stage_formats_disk_after_read_error](#dataloss_plugin_node_stage_formats_disk_after_read_error) |
| | NodeUnstageVolume | [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout) |
| | NodePublishVolume | [bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path), [bug_plugin_node_mount_check_errors_ignored](#bug_plugin_node_mount_check_errors_ignored), [bug_plugin_node_publish_binds_damaged_staging_mount](#bug_plugin_node_publish_binds_damaged_staging_mount) |
| | NodeUnpublishVolume | [bug_plugin_node_unpublish_leaves_target_path](#bug_plugin_node_unpublish_leaves_target_path), [bug_plugin_node_errors_not_grpc_status](#bug_plugin_node_errors_not_grpc_status) |
| | NodeExpandVolume | [bug_plugin_node_expand_volume_answers_success_without_expanding](#bug_plugin_node_expand_volume_answers_success_without_expanding) |
| | NodeGetCapabilities | [bug_plugin_node_capabilities_list_unknown](#bug_plugin_node_capabilities_list_unknown) |
| | every node call | [bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated), [bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline), [bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock) |
| REST module, 2 | every request | [bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request), [bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete) |
| deployment, 3 | ControllerPublishVolume, DeleteVolume | [bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete) |
| | NodeStageVolume | [bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path), [bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host) |

The calls without a row have no finding of their own. They are the identity
calls, GetCapacity, ControllerGetCapabilities, NodeGetInfo and the calls
that answer Unimplemented. ControllerUnpublishVolume has its part in
[bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok), under ControllerPublishVolume. Even so,
[question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) changes what ControllerUnpublishVolume answers, and
[question 94](#94-td_plugin_ctrl_get_capacity_of_unsupported_capability_answers_zero) what GetCapacity answers to a capability the build does not support.

**Table 10 — Findings by rule** · `tbl_compliance_by_rule`

| Rule | Findings that break it |
|---|---|
| [rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status) | the eight panics of [Crashes](#crashes). Two of them end the process at start, before any call: [crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error) and [crash_plugin_ctrl_setup_reads_nil_config_without_config_flag](#crash_plugin_ctrl_setup_reads_nil_config_without_config_flag). The ninth finding there, [crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery), breaks the rule only through a panic. Once the eight are fixed, it is a fault in how the plugin runs, and [question 8](#8-td_plugin_panic_recovery_later_record) leaves it to a later record |
| [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) | [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty), [bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked), [bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated), [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked), [crash_plugin_node_stage_reads_nil_volume_capability](#crash_plugin_node_stage_reads_nil_volume_capability), [dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume), [bug_plugin_publish_and_stage_access_mode_not_checked](#bug_plugin_publish_and_stage_access_mode_not_checked) |
| [rule_csi_error_status_message_describes_the_failure](#rule_csi_error_status_message_describes_the_failure) | [bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer), [bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size) |
| [rule_csi_call_not_completed_answers_an_error](#rule_csi_call_not_completed_answers_an_error) | [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored), [bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted), [bug_plugin_node_expand_volume_answers_success_without_expanding](#bug_plugin_node_expand_volume_answers_success_without_expanding), [bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached), [bug_plugin_node_mount_check_errors_ignored](#bug_plugin_node_mount_check_errors_ignored) |
| [rule_csi_repeated_call_answers_as_the_first](#rule_csi_repeated_call_answers_as_the_first) | [bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists), [bug_plugin_node_publish_binds_damaged_staging_mount](#bug_plugin_node_publish_binds_damaged_staging_mount), left for later |
| [rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists](#rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists) | [bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok](#bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok) |
| [rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists](#rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists) | [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok) |
| [rule_csi_delete_volume_with_snapshots_answers_failed_precondition](#rule_csi_delete_volume_with_snapshots_answers_failed_precondition) | [bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal) |
| [rule_csi_delete_of_missing_object_answers_ok](#rule_csi_delete_of_missing_object_answers_ok) | [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser) |
| [rule_csi_call_on_missing_object_answers_not_found](#rule_csi_call_on_missing_object_answers_not_found) | [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser) |
| [rule_csi_publish_to_missing_node_answers_not_found](#rule_csi_publish_to_missing_node_answers_not_found) | [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked) |
| [rule_csi_publish_to_second_node_answers_failed_precondition](#rule_csi_publish_to_second_node_answers_failed_precondition) | [bug_plugin_ctrl_publish_volume_to_second_node_answers_ok](#bug_plugin_ctrl_publish_volume_to_second_node_answers_ok), left for later |
| [rule_csi_volume_from_source_reports_its_source](#rule_csi_volume_from_source_reports_its_source) | [bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source) |
| [rule_csi_validate_confirms_only_supported_capabilities](#rule_csi_validate_confirms_only_supported_capabilities) | [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability) |
| [rule_csi_create_volume_capacity_range_honoured](#rule_csi_create_volume_capacity_range_honoured) | [bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured) |
| [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit) | [bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes) |
| [rule_csi_stage_honours_the_volume_capability](#rule_csi_stage_honours_the_volume_capability) | [dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume), [bug_plugin_node_reader_only_volume_staged_read_write](#bug_plugin_node_reader_only_volume_staged_read_write) |
| [rule_csi_unstage_undoes_stage](#rule_csi_unstage_undoes_stage) | [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout) |
| [rule_csi_unpublish_removes_what_publish_created](#rule_csi_unpublish_removes_what_publish_created) | [bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path), [bug_plugin_node_unpublish_leaves_target_path](#bug_plugin_node_unpublish_leaves_target_path), [bug_plugin_node_mount_check_errors_ignored](#bug_plugin_node_mount_check_errors_ignored) |
| [rule_csi_concurrent_calls_on_a_volume_handled](#rule_csi_concurrent_calls_on_a_volume_handled) | [bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken), [bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock) |
| [rule_csi_list_snapshots_by_missing_id_answers_empty](#rule_csi_list_snapshots_by_missing_id_answers_empty) | [crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot), [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition) |
| [rule_csi_list_snapshots_returns_every_snapshot](#rule_csi_list_snapshots_returns_every_snapshot) | [bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin](#bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin) |

### Connections and time
[Connections_and_time](#connections-and-time)

Faults where the REST module, the driver or the deployment does not allow
for the time the appliance takes.

#### bug_plugin_driver_iscsi_publish_target_wait_does_not_wait

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:664-680`, `PublishVolume` |
| What happens | the driver waits for the new target, but sleeps only when a read returns ResourceDNE. In the REST module's catalogue, a missing target is ResourceDNETarget. A target that is not yet active is read again at once |
| Effect | the three reads come one right after another. If the target becomes readable only a moment later, the driver returns RequestTimeout (`:680`), which ControllerPublishVolume has no case for: the CO gets Internal with "Unknown internal error" (`pkg/controller/controllerplugin.go:947-949`) |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach), stage 4 |

#### bug_plugin_rest_reused_connection_reset_after_slow_request

| | |
|---|---|
| Where | `pkg/rest/rproxy.go:222`, the transport; `:94-104`, `Send` |
| What happens | the REST module keeps each connection open for the next request. Three requests sent soon after a slow publish were reset: two DELETEs of a target and one POST of a LUN. A reused connection is the likely cause, but the evidence does not show it ([gap_jdss_rest_connection_reset_cause](#gap_jdss_rest_connection_reset_cause)). Go's client does not send a DELETE or a POST again on a new connection |
| Effect | the request fails with `connection reset by peer`. csi-sanity's lifecycle tests fail on it |
| Evidence | three resets in cycle `20261123-231354`; Go's `net/http` documentation |
| Assigned to | not this document: left to kub-testing T19. This document keeps the connections open for reuse. A cycle run at log level Debug records the cause (questions [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later) and [17](#17-td_lab_debug_cycle_allowed)), with the lines of [impl_plugin_rest_request_log_line_shows_duration_port_and_reuse](#impl_plugin_rest_request_log_line_shows_duration_port_and_reuse), stage 6 |

#### bug_plugin_rest_request_timeout_shorter_than_appliance_delete

| | |
|---|---|
| Where | `pkg/rest/rproxy.go:223`, the timeout from `idletimeout` |
| What happens | every request gets the same timeout. The configuration example sets it to 30 s. A volume delete in a pool of a hundred volumes or more can take longer |
| Effect | DeleteVolume times out while the appliance goes on deleting |
| Evidence | the hurl recordings ([Measurements](#measurements)) |
| Assigned to | [impl_plugin_rest_idletimeout_defaults_to_120s](#impl_plugin_rest_idletimeout_defaults_to_120s), stage 6. Under [question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags), `idletimeout` gets a default of 120 s. Under [question 58](#58-td_plugin_example_configurations_set_idletimeout_120s), the shipped example configurations set 120 s in place of their 30 s |

#### bug_plugin_sidecar_timeout_shorter_than_publish_and_delete

| | |
|---|---|
| Where | `deploy/joviandss/iscsi/joviandss-csi-controller.yaml:146-175`, the provisioner and attacher containers |
| What happens | the manifests set no `--timeout`, so each call gets its sidecar's default: 15 s from the attacher and 10 s from the provisioner. At the median times, a publish takes about 25 s. In a large pool, a volume delete often takes longer than the provisioner waits |
| Effect | the first ControllerPublishVolume of a volume times out at the attacher. The attacher sends it again after a backoff. The first call goes on, and the second runs beside it, since the plugin takes no lock and its requests carry no deadline |
| Evidence | the sidecars' READMEs and the defaults of their `--timeout` flags at v3.1.0 and v2.1.2; Table 14; not seen live |
| Assigned to | [impl_plugin_deploy_sidecar_timeouts_set](#impl_plugin_deploy_sidecar_timeouts_set), stage 6. Under [question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags), the manifests set `--timeout` to 60 s for the attacher and 150 s for the provisioner, as `docs/configuration.md` describes |

### Crashes
[Crashes](#crashes)

Panics the code can reach, and the fault that lets each of them end the
process: the gRPC server recovers no panic
([crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery)).
So each panic crashes the controller or the node. Every call after it fails
until the process has restarted. Two panics come at start, outside any
call, where a recovery in the server would not reach them: the nil server
of `routine` (`app/joviandssplugin/main.go:124-126`) and the nil
configuration of the setup (`pkg/controller/controllerplugin.go:170`). The
setup that finds no `iscsi` section leaves no driver
(`controllerplugin.go:182-200`), and its panic comes at the first call that
reaches the driver, such as `:589` or `:910`, where a recovery would
reach it.

#### crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:524`, `DeleteSnapshot` |
| What happens | the driver reads the error of the snapshot delete with `err.GetCode()` before it checks that there is one. A successful delete returns no error |
| Effect | every successful DeleteSnapshot of a zvol snapshot crashes the controller. The snapshot is gone, but the CO gets no reply |
| Evidence | every live cycle on the current code, in controller B; code reading |
| Assigned to | [impl_plugin_driver_delete_snapshot_checks_error_before_its_code](#impl_plugin_driver_delete_snapshot_checks_error_before_its_code), stage 1 ([question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage)) |

#### crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:833-870`, `ListSnapshots` with `snapshot_id` |
| What happens | the condition is inverted. The call builds the entry from a nil snapshot when the read fails. A successful read falls through to `return nil, nil`. A snapshot that does not exist is answered InvalidArgument (`:834-835`) |
| Effect | a snapshot that exists is answered with an empty list. A missing one is answered InvalidArgument. A read that fails for any other reason crashes the controller |
| Evidence | the empty list in cycle `20261123-110200`; the rest by code reading |
| Assigned to | [impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot](#impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot), stage 4. Under [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), the call finds its snapshot by a search of the pool, in place of the read that crashes |

#### crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source

| | |
|---|---|
| Where | `pkg/controller/listers.go:193-216`, `:239-262`, `completeListResponseFromVolume`; the inverted check at `:196`, `:242` |
| What happens | the code builds the content source of a clone from a nil descriptor when `NewSnapshotDescFromSDS` fails, and not when it succeeds. In both cases it builds the descriptor on the listed volume itself. But the snapshot belongs to the volume of the origin, `v.OriginVolume()`. The branch beside it (`:205-213`, `:251-259`) reads the name of the origin's snapshot as the ID of the source volume. The intermediate snapshot of a clone carries the clone's own name (`pkg/driver/iscsi_driver.go:160-173`). `VolumeComply` reads both parts of the origin as they are (`pkg/controller/controllerplugin.go:465`, `:474-477`) |
| Effect | ListVolumes crashes the controller on a clone of a snapshot whose name starts with `s` and fits none of the forms the plugin reads (Table 1), such as a snapshot made by hand. ListVolumes never reports a snapshot as a volume's source. It reports a clone of a volume as cloned from itself. If the check alone were turned round, a volume restored from a snapshot would be listed with a snapshot ID that names the restored volume, not the volume the snapshot was taken of |
| Evidence | code reading |
| Assigned to | [impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source), stage 4 |

#### crash_plugin_grpc_server_has_no_panic_recovery

| | |
|---|---|
| Where | `pkg/pluginserver/pluginserver.go:70`, `:121-134`, `grpcErrorHandler` |
| What happens | the server has one interceptor. It logs an error and recovers no panic |
| Effect | any panic in a handler ends the process |
| Evidence | code reading; every crash of the live cycles |
| Assigned to | not this document: a later record on panic recovery, kub-testing T15 ([question 8](#8-td_plugin_panic_recovery_later_record)) |

#### crash_plugin_node_stage_reads_nil_volume_capability

| | |
|---|---|
| Where | `pkg/node/iscsi_stage.go:112`, `ISCSiStageVolume` |
| What happens | after the login, the code reads the request's capability without checking that it is set |
| Effect | a NodeStageVolume without a capability crashes the node plugin. The session stays logged in |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action), stage 5 |

#### crash_plugin_driver_snapshot_name_empty

| | |
|---|---|
| Where | `pkg/driver/snapid.go:153-172`, `Name`, `SDS` and `CSIID`; `:145`, `NewSnapshotDescFromCSIID`; the lines that read a snapshot's name: `pkg/controller/controllerplugin.go:363` (CreateVolume from a snapshot), `:692`, `:696`, `:709` (CreateSnapshot, which takes the name unchecked at `:680`), `:762`, `:764` (DeleteSnapshot), `:831` (ListSnapshots), and `pkg/driver/iscsi_driver.go:556`, `:566` (DeleteSnapshot) |
| What happens | the accessors panic when their field is empty. A descriptor read back from a snapshot ID has no name in five cases. The first is an ID in the hash form, which the plugin uses only for a name longer than the 128 bytes CSI allows. The second is an ID in the legacy form `s_` (`snapid.go:86-88`, [question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). The third is an ID whose snapshot part fits none of the forms the plugin reads (Table 1): `NewSnapshotDescFromCSIID` drops the error of `parseSDS` and lets such an ID through. The fourth is an ID with the prefix `sb_` whose base32 does not decode. Its error is dropped the same way. The fifth is a name that is empty once it is read back. `parseSDS` joins the parts behind the prefix with nothing between them (`snapid.go:77`). So the CSI name `_` makes the snapshot `sp__`, and its ID reads back without a name. The ID of the snapshot `sb_`, which an empty name makes, reads back the same way. The lines that name the snapshot in a log line or a message then read the empty name. Go evaluates that argument whatever the log level. CreateSnapshot does not check the name in its request. An empty name takes the base32 form, and CreateSnapshot makes the snapshot `sb_`. The Debug line after the create then reads the empty name |
| Effect | a message or a reply that names a snapshot without a name crashes the controller. DeleteSnapshot of an ID such as `ss_…`, `s_…` or `zz_x_dnBfYQ==` crashes the controller once the appliance has answered, whether the snapshot exists or not. So does DeleteSnapshot of the snapshot that the plugin made for the CSI name `_`. It still does so after [crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error) is fixed. CreateSnapshot with an empty name leaves `sb_` on the appliance and crashes the controller |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name), stage 3. Under [question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument), an ID with a known prefix and no usable name behind it is answered InvalidArgument. [impl_plugin_ctrl_create_snapshot_checks_name_in_pool](#impl_plugin_ctrl_create_snapshot_checks_name_in_pool), stage 3, refuses a CreateSnapshot with an empty name |

#### crash_plugin_ctrl_main_ignores_setup_error

| | |
|---|---|
| Where | `app/joviandssplugin/main.go:124-126`; `pkg/controller/controllerplugin.go:182-200`, `:221`, `SetupControllerPlugin`; `pkg/driver/iscsi_driver.go:430`, `NewJovianDSSCSIISCSiDriver` |
| What happens | `routine`, which `main` calls, drops the error of `GetPluginServer` and calls `Run` on what it returned. It drops the error of `Run` too, and `main` then exits with status 0 (`main.go:59`). When the configuration of the iSCSI build has no `iscsi` section, setup makes no driver and still returns success. The driver and the controller both drop the error of the REST client's setup. The REST module keeps that error and returns it from every request (`pkg/rest/rest.go:49-66`). ADR 0002 leaves it to this document to make the start fail on that error |
| Effect | a setup that fails starts no server. `GetPluginServer` logs the cause at Warn (`pkg/pluginserver/pluginserver.go:58`, `:66`, `:90`, `:98`). The plugin then ends on a nil pointer, and the last thing it prints is the trace of the panic. A setup without the `iscsi` section crashes the controller on its first call that reaches the driver. The identity calls and ControllerGetCapabilities still answer. The REST client fails to set up when `idletimeout` is missing or not a duration, when there is no address, or when the `cafile` cannot be read, among other faults. The plugin starts all the same, and every call that needs the appliance fails with the setup error |
| Evidence | code reading |
| Assigned to | [impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process), stage 4. Under [question 12](#12-td_plugin_failed_setup_ends_process), the process ends with the error |

#### crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:1007-1019`, `ValidateVolumeCapabilities`; the read at `:1011`. The getter at `:1008` takes a nil access mode without harm |
| What happens | the call loops over the capabilities of the request and reads the mode of each one's access mode. It does not check that the capability has an access mode. For a capability without one, it reads a field of nil |
| Effect | a ValidateVolumeCapabilities with such a capability crashes the controller, once the volume is found to exist. For a volume that does not exist, the call answers NotFound before it reaches the loop (`:991-999`) |
| Evidence | code reading; the code reviews of 2026-10-02 and 2026-11-07, and kub-testing C11. No live cycle shows it: csi-sanity sends an access mode with the capability it validates (csi-test v5.6.0, `pkg/sanity/controller.go:702-704`) |
| Assigned to | [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build), stage 4. Under [question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default), the call uses the default volume capability for a capability without an access mode |

#### crash_plugin_ctrl_setup_reads_nil_config_without_config_flag

| | |
|---|---|
| Where | `app/joviandssplugin/main.go:111-119`, `handleArgs`; `pkg/controller/controllerplugin.go:170`, `SetupControllerPlugin` |
| What happens | without `--config`, the plugin loads no configuration and hands none on. The setup of the controller then reads the log level of a configuration that is nil |
| Effect | a controller started without `--config` ends on a nil pointer in its setup. The last thing it prints is the trace of the panic. The node starts without the flag, as its manifest runs it |
| Evidence | code reading; the code reviews, and kub-testing C14 |
| Assigned to | [impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process), stage 4. [Question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here) has this document fix it. Under [question 12](#12-td_plugin_failed_setup_ends_process), the process ends with an error |

### CSI answers
[CSI_answers](#csi-answers)

Calls that answer with a code or a content the specification does not give,
or that answer a case differently from the other calls.

#### bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument

| | |
|---|---|
| Where | `pkg/driver/lunid.go:158-163`, `NewVolumeDescFromCSIID`, and the calls that parse an ID through it. DeleteVolume answers the same code from its own path (`pkg/controller/controllerplugin.go:603`, [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser)). For a snapshot ID: `pkg/driver/snapid.go:124-125`, `NewSnapshotDescFromCSIID`, in DeleteSnapshot and ListSnapshots; and `pkg/controller/controllerplugin.go:366`, in CreateVolume from a snapshot |
| What happens | the calls answer InvalidArgument to a volume ID that breaks the appliance's name rules or fits none of the forms the plugin reads (Table 1, ADR 0002). For an ID with the prefix `vb_` whose base32 does not decode, the parser returns the decoder's own error (`lunid.go:131-132`). The calls that return the parser's error pass it on, so the CO gets Unknown. The parser of a snapshot ID answers InvalidArgument to an ID of fewer than three parts. Every snapshot ID that csi-sanity makes up has fewer than three parts. CreateVolume answers InvalidArgument to any snapshot source its parser refuses |
| Effect | csi-sanity's made-up IDs get InvalidArgument where it expects NotFound, an empty list, or success from a delete. Four tests of controller A fail on it. Four tests of controller B meet it as well, but in every cycle the crash has kept them from reaching it. They are CreateVolume from the snapshot `non-existing-snapshot-id`, ListSnapshots by the snapshot `none-exist-id` and by a made-up source volume, and DeleteSnapshot of `reallyfakesnapshotid` |
| Evidence | for controller A, both live cycles on the current code. For controller B, code reading and csi-test v5.6.0, `pkg/sanity/controller.go:518`, `:1018`, `:1070`, `:1308`. In cycle `20261123-231354` those tests ran after the crash and were answered Unavailable |
| Assigned to | [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order), stage 3. The calls that questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) list check for missing fields first. Then they answer an ID the plugin cannot have made as they answer an object that does not exist. To such an ID, ControllerUnpublishVolume answers OK and CreateSnapshot answers InvalidArgument ([question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok)) |

#### bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:373`, `:584` |
| What happens | the ID of CreateVolume's source volume and the ID of DeleteVolume's volume go straight to `NewVolumeDescFromVDS`. They skip the checks of `NewVolumeDescFromCSIID` |
| Effect | the two calls answer an ID the plugin cannot have made differently from the other calls. That lasts until questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) have every call read such an ID the same way |
| Evidence | code reading; both live cycles |
| Assigned to | [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order), stage 3. The calls that questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok) and [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) list check for missing fields first. Then they answer an ID the plugin cannot have made as they answer an object that does not exist. To such an ID, ControllerUnpublishVolume answers OK and CreateSnapshot answers InvalidArgument ([question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok)) |

#### bug_plugin_ctrl_create_volume_response_has_no_content_source

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:547-549`, `:559-561`, `CreateVolume` |
| What happens | both return paths set only the volume's ID and its capacity |
| Effect | the answer for a volume made from a snapshot or from a volume leaves out its content source |
| Evidence | cycle `20261123-231354`; code reading |
| Assigned to | [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size), stage 4 |

#### bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:984-1035`, `ValidateVolumeCapabilities` |
| What happens | `confirmed` holds `cp.vCap`, which nothing sets. The loop that finds an unsupported access mode sets a variable that only an empty `if` reads. The check of the volume context tests the capabilities again |
| Effect | every call that reaches its reply is answered as confirmed, with an empty list. Supported and unsupported capabilities get the same answer |
| Evidence | both live cycles; code reading |
| Assigned to | [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build), stage 4. Questions [26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes) and [31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default) bear on the fix: each build has its own list of access modes, and a request without capabilities is checked against the default volume capability |

#### bug_plugin_ctrl_publish_volume_node_id_never_checked

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:884`, `:910`; `pkg/driver/iscsi_driver.go:594`, `PublishVolume`, which takes no node ID |
| What happens | the call logs the node ID of the request and uses it nowhere. It does not refuse an empty node ID either. It checks the capability only after it reads the volume ID (`:888-901`) |
| Effect | a publish to a node that does not exist succeeds and makes a target. So does a publish without a node ID, when the volume exists and the request carries a capability. csi-sanity's tests of a publish without a node ID and without a capability pass. The call first refuses the made-up volume ID they send. Neither request carries a capability, so the check at `:898-901` would refuse both as well |
| Evidence | both live cycles; code reading. In the controller's log of cycle `20261123-231354`, the volume ID's parser refuses a `fake-vol-id-…` four times. The tests of a volume that does not exist account for two of them. The other two fit the tests of a publish without a node ID and without a capability |
| Assigned to | [impl_plugin_ctrl_publish_looks_its_node_up](#impl_plugin_ctrl_publish_looks_its_node_up), stage 4 ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes), which takes in what [question 20](#20-td_plugin_ctrl_publish_node_not_checked) left to kub-testing T17). The check of a missing node ID or capability is in [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order), stage 3 ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)) |

#### bug_plugin_ctrl_publish_volume_to_second_node_answers_ok

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:594-680`, `PublishVolume`, and `:683-716`, `UnpublishVolume`; `pkg/controller/controllerplugin.go:933-937`, a TODO that names the case |
| What happens | the plugin makes one target for each volume, named by the hash of the volume's name, and neither call uses the node ID. A publish to a second node finds the target and the volume on it, and answers success with the same publish context. An unpublish for either node detaches the volume and deletes the target |
| Effect | two nodes can log in to one volume of a single-node mode and mount its file system at once, which corrupts it. An unpublish for one node cuts the other off. Kubernetes' attach-detach controller sends no such pair for a ReadWriteOnce claim, and csi-sanity has no test of it |
| Evidence | code reading; the review of this document of 2026-11-29 |
| Assigned to | left for later, to kub-testing T21 and the later record on target access, T14 ([question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later)) |

#### bug_plugin_ctrl_rest_error_codes_without_csi_answer

| | |
|---|---|
| Where | the switches of `pkg/controller/controllerplugin.go` (Table 3) |
| What happens | the eleven codes that no call reads fall through to the call's default, Internal. CreateVolume turns any status of its check other than OK, NotFound and AlreadyExists into Unknown (`:553`). ControllerPublishVolume answers "Unknown internal error" without the text of the REST error (`:948`) |
| Effect | a refused connection, a timeout, a failed login and a missing pool all reach the sidecars as the same answer. So the sidecars cannot tell a fault that a retry cures from one that needs an operator. A failed publish says nothing of why it failed |
| Evidence | code reading; ADR 0002 question 70; kub-testing F32. Cycle `20261123-231354` had three connection resets. The one in a publish reached csi-sanity as "Unknown internal error". The two in an unpublish reached it as Internal, with the text of the REST error |
| Assigned to | [impl_plugin_ctrl_rest_failure_answers_internal_with_its_cause](#impl_plugin_ctrl_rest_failure_answers_internal_with_its_cause), stage 4. Each switch of the controller keeps its answers ([Decision](#decision)). A failure the specification names no code for is answered Internal, with its cause ([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)). The mapping by kind of failure is left to kub-testing T18. Until it is done, a sidecar still cannot tell a fault a retry cures from one that needs an operator |

#### bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:454`, `:458`, `VolumeComply` |
| What happens | the message gives the requested size where the size of the existing volume belongs |
| Effect | below the minimum, the message compares the requested size with itself (`:454`). Above the limit, it gives the requested size as the existing volume's (`:458`) |
| Evidence | cycle `20261123-110200` |
| Assigned to | [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size), stage 4 |

#### bug_plugin_ctrl_create_volume_capacity_range_not_honoured

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:384-396`, `createNewVolume`; `pkg/driver/iscsi_driver.go:72-88`, `CreateVolume` |
| What happens | both functions check for equal sizes before they apply the minimum. With no capacity range both sizes are 0, so the driver asks the appliance for 0 bytes. Nothing refuses a required size above the limit. A volume made from a source keeps the size 0 it was given |
| Effect | a request without a range asks for 0 bytes. An impossible range is accepted. A clone or a restore is answered with a capacity of 0 |
| Evidence | code reading |
| Assigned to | [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size), stage 4. [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts), stage 5, grows the file system of a volume made from a source to the size of its device ([question 81](#81-td_plugin_node_stage_grows_file_system_to_device)) |

#### bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:160-170`, `CreateVolumeFromVolume` |
| What happens | when the intermediate snapshot of a clone exists already, the function deletes it and returns the "exists" error |
| Effect | a retried clone is answered AlreadyExists. The specification gives that code for a volume that exists with other properties |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_clone_retry_makes_the_clone](#impl_plugin_driver_clone_retry_makes_the_clone), stage 4 |

#### bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:675-712`, `CreateSnapshot`; `pkg/driver/iscsi_driver.go:485-498`, `CreateSnapshot` |
| What happens | the snapshot's name on JovianDSS comes from the CSI name alone (`controllerplugin.go:680`). The plugin makes the snapshot under the source volume of the request. It does not look for a snapshot of that name under another volume. If the same volume has a snapshot of that name, the plugin reads it back and answers it as the one asked for (`:689-690`, `:701-712`) |
| Effect | a CreateSnapshot with the name of another volume's snapshot makes a second snapshot and answers OK. The specification asks for AlreadyExists. csi-sanity's test "should fail when requesting to create a snapshot with already existing name and different source volume ID" fails on it. Kubernetes gives each snapshot a name of its own, `snapshot-<UUID>` ([question 24](#24-td_plugin_driver_snapshot_id_within_128_bytes)). So such a request comes from csi-sanity or another CO |
| Evidence | code reading; csi-test v5.6.0, `pkg/sanity/controller.go:1388`. In cycle `20261123-231354` that test ran after the crash and was answered Unavailable |
| Assigned to | [impl_plugin_ctrl_create_snapshot_checks_name_in_pool](#impl_plugin_ctrl_create_snapshot_checks_name_in_pool), stage 3. Under [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), CreateSnapshot checks the exact name against the pool's snapshots before it makes one |

#### bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:830-832`, `ListSnapshots` with `snapshot_id` and `source_volume_id` |
| What happens | when a request gives a snapshot ID and a source volume ID, and the snapshot belongs to another volume, the call answers FailedPrecondition |
| Effect | the CO gets an error where the two filters together match no snapshot. The specification names no error for that request |
| Evidence | code reading; the code review of 2026-11-07, and kub-testing K16 |
| Assigned to | [impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot](#impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot), stage 4. [Question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here) has this document fix it |

#### bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:277-286`, `deleteLUN`; `pkg/controller/controllerplugin.go:592-600`, `DeleteVolume` |
| What happens | when JovianDSS refuses a volume delete because the volume has snapshots, the driver reads those snapshots to clean up the intermediate ones. When that read or a later step of the cleanup fails, the driver returns the error of the first delete as it is, unless the failure is a missing object. That error can be ResourceBusyVolumeHasSnapshots. DeleteVolume has a case for ResourceBusy and none for that code |
| Effect | DeleteVolume answers Internal for a volume that has snapshots. When the read succeeds, it answers FailedPrecondition for the same volume |
| Evidence | code reading |
| Assigned to | [impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition](#impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition), stage 4. [Question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here) has this document fix it |

#### bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot

| | |
|---|---|
| Where | `pkg/driver/common.go:41-61`, `readList`; `pkg/rest/storageapi.go:107`, which drops the `results` of a list reply; the lists read this way, at `pkg/driver/iscsi_driver.go:366-368`, `:393-395` and `:412-414` |
| What happens | the plugin reads each list of snapshots in pages of 100, and stops at the first page that is not full. JovianDSS orders these lists by creation time in whole seconds, with nothing to order the snapshots of one second. A walk of the pages can therefore hand one snapshot out twice and leave another out. The plugin drops the repeat (`common.go:78-99`), and nothing brings back the one that was left out. Each reply holds the number of entries of the whole list in `results`. The REST module reads that number, and its caller drops it |
| Effect | in a list of more than 100 snapshots, ListSnapshots can leave a snapshot out, and the cleanup before a volume delete can miss an intermediate snapshot |
| Evidence | code reading; jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/snapshots/GET.tsp` and `.../pools/+poolname+/volumes/+volumename+/snapshots/GET.tsp`. With 500 snapshots, 17 and 23 of 148 walks lost a snapshot in two runs |
| Assigned to | not this document: left to kub-testing T20 ([question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later)). [Question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) counts it among the findings left for later. The fix compares the number of entries it has read with `results`. Under [question 71](#71-td_plugin_driver_no_check_for_lost_snapshot_in_paged_list), this document adds no such check |

### Data loss and corruption
[Data_loss_and_corruption](#data-loss-and-corruption)

Faults that destroy data, or let it be changed where it should not be.

#### dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:529`, `DeleteSnapshot` |
| What happens | when the appliance refuses to delete a snapshot because it has clones, the driver deletes every clone whose name starts with `s`. `IsSDS` reads only the first letter |
| Effect | a volume cloned by hand from the snapshot under such a name is deleted. `staging-db` is one such name. The driver then never sends the snapshot delete again: it returns the busy error in every case (`:566-576`), even when no clone is left, and the message names nothing. So the call answers FailedPrecondition after it destroyed the clones, and the snapshot stays |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_delete_snapshot_judges_clones_by_their_form](#impl_plugin_driver_delete_snapshot_judges_clones_by_their_form), stage 4, which deletes the snapshot in the same call once no other clone keeps it |

#### dataloss_plugin_node_stage_formats_block_volume

| | |
|---|---|
| Where | `pkg/node/host.go:90-125`, `FormatMountVolume`; `pkg/node/iscsi_stage.go:112` |
| What happens | NodeStageVolume formats and mounts the volume whatever capability it gets. Only the node publish refuses a block capability (`pkg/node/publish.go:48-50`) |
| Effect | NodeStageVolume puts a file system on a volume asked for as a block device when the device carries none. What was written to it as a raw device is lost |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action), stage 5 |

#### dataloss_plugin_node_stage_formats_disk_after_read_error

| | |
|---|---|
| Where | `pkg/node/host.go:90-125`, `FormatMountVolume`, through `FormatAndMount` of k8s.io/mount-utils v0.30.0 |
| What happens | the mount library runs `blkid` on the device, and formats it when `blkid` reports no file system. `blkid` also reads near the end of the disk, and reports none when such a read fails |
| Effect | a disk that holds data is formatted when a block near its end does not read, or when its session stays down past open-iscsi's `replacement_timeout` at that moment, and its data is lost |
| Evidence | code reading; `review/2026-11-30-adr-0003-readiness-review-8.md`, finding 1 |
| Assigned to | not this document: left to kub-testing T25 ([question 110](#110-td_plugin_node_format_left_to_mount_library_for_now), [risk 23](#risks)). Stage 5's read of the first 4 KiB closes the case of a disk that does not read at its start, not this one |

#### bug_plugin_node_reader_only_volume_staged_read_write

| | |
|---|---|
| Where | `pkg/node/host.go:90-125`, `FormatMountVolume` |
| What happens | the staging mount takes no read-only option for a SINGLE_NODE_READER_ONLY volume |
| Effect | a read-only volume is staged read-write. NodeStageVolume may format or repair it |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_stage_mounts_reader_only_volume_read_only](#impl_plugin_node_stage_mounts_reader_only_volume_read_only), stage 5 |

#### bug_plugin_ctrl_create_volume_access_mode_not_checked

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:523-527`, `CreateVolume` |
| What happens | CreateVolume checks only that capabilities are present, not their access mode or their type. Both builds share one list of the modes the controller supports (`:80-88`) |
| Effect | CreateVolume makes a multi-node writer volume. Nothing stops two nodes from attaching its LUN read-write. The example claims ask for ReadWriteMany (`deploy/example/nginx-pvc.yaml:7`) |
| Evidence | code reading |
| Assigned to | [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build), stage 4. Under [question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes), each build gets a list of its own. The NFS build's list holds the multi-node modes |

#### bug_plugin_publish_and_stage_access_mode_not_checked

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:874-910`, `ControllerPublishVolume`; `pkg/node/nodeplugin.go:99-135`, `NodeStageVolume`, and `:181-205`, `NodePublishVolume`; `pkg/node/publish.go:48-50` |
| What happens | ControllerPublishVolume checks that the request has a capability, and not its access mode. NodeStageVolume and NodePublishVolume take any mode. NodePublishVolume answers Unimplemented to a block capability. After [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build) only CreateVolume and ValidateVolumeCapabilities would check the mode |
| Effect | a PersistentVolume made by hand with a mode the build does not support, such as ReadWriteMany on the iSCSI build, is attached and mounted writable, on two nodes at once if Kubernetes asks. Two nodes that write one ext4 file system corrupt it |
| Evidence | code reading; the review of this document of 2026-11-29 |
| Assigned to | [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build), stage 4, for ControllerPublishVolume, and [impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action), stage 5, for the node calls ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)) |

### Dead code
[Dead_code](#dead-code)

Code that nothing in the current code reaches. Nothing live reaches an item:
only dead code or commented lines refer to it, a field is never set, or a
check cannot be true. That holds for the tests and the CLI too. It shows only that
nothing uses the item today. It says nothing about later use. So each item
says what becomes of it:

- *used by the repair*: fixing one of the findings needs it.
- *removed by the repair*: an item of What changes takes its place, and its
  diff removes it.
- *for later work*: a later record may need it.
- *a leftover*: live code does its job, or nothing needs it. This document
  removes it ([question 29](#29-td_plugin_leftover_unused_code_removed)).

Each item shows its code at `03fc012`. An item that stays shows its code as
it is. A leftover shows the diff that removes it and nothing else. Each diff
is made against `03fc012` with one line of context. It applies alone, or with
the others in any order. Together the diffs take out every leftover and the
two imports that only leftovers use: `crypto/sha256` of the controller and
`strconv` of `lunid.go`. Alone, the diffs have not been compiled, and
none was formatted with `gofmt`.

The list covers `pkg/controller`, `pkg/driver`, `pkg/node`,
`pkg/pluginserver` and `app/`. It is not complete outside them. `pkg/rest`
and `cmd/` hold more names that only their own definition uses, such as
`vendorVersion` (`pkg/rest/rest.go:29`) and `ConfigPath` (`cmd/root.go:49`).
So does the NFS driver, with the size constants of
`pkg/driver/nfs_driver.go:36-39`. This document keeps the REST module's
contract and the NFS build's own code, and leaves those names. The NFS
driver gains only the two new methods of the driver's interface ([question 76](#76-td_plugin_driver_volume_resize_method_added)).

**Files**

- `pkg/node/targetapi.go` and `pkg/node/target.go`, 590 lines: the type
  `Target` and its eleven functions. Nothing outside the two files uses
  them. Their CHAP setup is commented out. *For later work*: the record on
  target access, with CHAP per node
  ([question 7](#7-td_plugin_target_access_per_node_later_record)). The code
  below is abridged to the type and the signatures:

  ```go
  // Target stores info about iscsi target
  type Target struct {
  	l          *logrus.Entry
  	STPath     string // Where target is staged
  	TPath      string // Where target should be mounted
  	DPath      string // Device representation in system
  	Portal     string // ip of JovianDSS
  	PortalPort string // port of JovianDSS
  	Iqn        string // prefix part of iqn
  	Lun        string // expected to be 0
  	Tname      string // target name = volumeID
  	// CoUser     string // Chap outgoing password
  	// CoPass     string // Chap outgoing Password
  	TProtocol string // tcp, others are not supported

  	FsType     string   // Type of file system
  	MountFlags []string // mount tool arguments
  }

  // pkg/node/targetapi.go
  func GetTarget(l *log.Entry, tp string) (t *Target, err error)
  func GetTargetFromReq(ctx context.Context, r interface{}) (t *Target, err error)
  func GetTargetFromPath(l *log.Entry, path string) (t *Target, err error)
  func (t *Target) SerializeTarget() error
  func (t *Target) DeSerializeTarget(stp string) error
  func (t *Target) DeleteSerialization() (err error)
  // func (t *Target) SetChapCred() error
  // func (t *Target) ClearChapCred() error
  func (t *Target) FormatMountVolume(ctx context.Context, req *csi.NodePublishVolumeRequest) error
  func (t *Target) UnMountVolume(ctx context.Context) error
  func GetStageStatus(stp string) bool
  func (t *Target) StageVolume(ctx context.Context) error
  func (t *Target) UnStageVolume(ctx context.Context) error
  ```

  The two files also hold three things that code outside them reads. They
  have to move before the files go. They are the constant `deviceIPPath`,
  read at `pkg/node/iscsi_stage.go:111` and `:182`, and the types `statFunc` and
  `globFunc`, read at `pkg/node/host.go:58`. That line belongs to
  `waitForPathToExistInternal`, which is on this list too:

  ```go
  // pkg/node/targetapi.go:42-44
  const (
  	deviceIPPath = "/host/dev/disk/by-path/ip"
  )

  // pkg/node/targetapi.go:565-566
  type statFunc func(string) (os.FileInfo, error)
  type globFunc func(string) ([]string, error)
  ```

- `pkg/node/nfs_publish.go`, 77 lines: `NFSPublishVolume` and
  `NFSUnpublishVolume`. Nothing calls them. In both builds,
  NodePublishVolume and NodeUnpublishVolume run the code of
  `pkg/node/publish.go` (`pkg/node/nodeplugin.go:202`, `:224`). *For later
  work*: the record on the NFS build
  ([Future work: the NFS build](#future-work-the-nfs-build)). The code below
  is abridged to the signatures:

  ```go
  // pkg/node/nfs_publish.go:34
  func (np *NodePlugin) NFSPublishVolume(ctx context.Context, req *csi.NodePublishVolumeRequest) error
  // pkg/node/nfs_publish.go:61
  func (np *NodePlugin) NFSUnpublishVolume(ctx context.Context, req *csi.NodeUnpublishVolumeRequest) error
  ```

**Functions**

- `lockVolume` and `unlockVolume`
  (`pkg/controller/controllerplugin.go:228-260`). *Used by the repair*:
  [bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken). They write the map
  `volumesInProcess`, which is never made. So the first `lockVolume` would
  panic (`:236`).

  ```go
  func (cp *ControllerPlugin) lockVolume(vID string) error {
  	var err error
  	err = nil
  	msg := fmt.Sprintf("Volume %s is busy", vID)
  	errFail := status.Error(codes.Aborted, msg)

  	cp.volumesAccess.Lock()
  	if cp.volumesInProcess[vID] == false {
  		cp.volumesInProcess[vID] = true
  	} else {
  		err = errFail
  	}
  	cp.volumesAccess.Unlock()

  	return err
  }

  func (cp *ControllerPlugin) unlockVolume(vID string) error {
  	var err error
  	err = nil
  	msg := fmt.Sprintf("Volume %s is not locked", vID)
  	errFail := status.Error(codes.FailedPrecondition, msg)

  	cp.volumesAccess.Lock()
  	if cp.volumesInProcess[vID] == true {
  		delete(cp.volumesInProcess, vID)
  	} else {
  		err = errFail
  	}
  	cp.volumesAccess.Unlock()

  	return err
  }
  ```

- `ISCSiUnStageVolume` (`pkg/node/iscsi_stage.go:126-194`). Its one call is
  commented out (`pkg/node/stage.go:64`). That call sits in `UnStageVolume`
  (`pkg/node/stage.go:50-67`), which nothing calls. Only
  `ISCSiUnStageVolume` calls `UMountDevice` (`pkg/node/host.go:163-185`).
  *Removed by the repair*, for
  [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout):
  [impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out) writes the logout in its place, and
  removes it with `UnStageVolume` and `UMountDevice`, which only it uses. The code is abridged
  where `ISCSiUnStageVolume` reads the publish context as `ISCSiStageVolume`
  does:

  ```go
  // pkg/node/iscsi_stage.go:126-142
  func (np *NodePlugin) ISCSiUnStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error {
  	var msg string

  	l := jcom.LFC(ctx)

  	l = l.WithFields(log.Fields{
  		"func":    "ISCSIUnStageVolume",
  		"section": "node",
  	})
  	umounter := np.mounter.(mount.MounterForceUnmounter)
  	if mp, _ := np.mounter.IsMountPoint(req.GetStagingTargetPath()); mp == true {
  		if err := umounter.UnmountWithForce(req.GetStagingTargetPath(), time.Minute); err != nil {
  			msg = fmt.Sprintf("Failure in umounting %s unmounting %s", req.GetStagingTargetPath(), err.Error())
  			l.Warn(msg)
  			return status.Error(codes.Internal, msg)
  		}
  	}
  	// … :143-177, the addresses, the port, the IQN and the LUN read from
  	// the publish context, as in ISCSiStageVolume …

  	for _, addr := range addrs {
  		fullPortal := addr + ":" + port

  		devicePath := strings.Join([]string{deviceIPPath, fullPortal, "iscsi", iqn, "lun", lun}, "-")

  		if exists, _ := mount.PathExists(devicePath); exists {

  			UMountDevice(ctx, umounter, devicePath)
  			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "--logout").Run()
  			exec.Command("iscsiadm", "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete").Run()
  			return nil
  		}
  	}

  	return nil
  }

  // pkg/node/stage.go:50-67
  func (np *NodePlugin) UnStageVolume(ctx context.Context, req *csi.NodeUnstageVolumeRequest) error {
  	l := jcom.LFC(ctx)

  	l = l.WithFields(log.Fields{
  		"func":    "UnStageVolume",
  		"section": "node",
  	})
  	// pubContext := req.GetPublishContext()

  	// protocol := pubContext["protocol_type"]

  	// if len(protocol) > 0 && protocol == "NFS" {
  	// 	return np.NFSUnStageVolume(ctx, req)
  	// } else {
  	// 	return np.ISCSiUnStageVolume(ctx, req)
  	// }
  	return nil
  }

  // pkg/node/host.go:163-185
  func UMountDevice(ctx context.Context, umounter mount.MounterForceUnmounter, device string) error {
  	l := jcom.LFC(ctx)

  	l = l.WithFields(log.Fields{
  		"func":    "UnMountVolume",
  		"section": "node",
  	})

  	m := mount.SafeFormatAndMount{
  		Interface: mount.New(""),
  		Exec:      kexec.New(),
  	}

  	if mounts, err := m.GetMountRefs(device); err != nil {
  		return err
  	} else {
  		for _, mpoint := range mounts {
  			umounter.UnmountWithForce(mpoint, time.Minute)
  		}
  	}
  	umounter.UnmountWithForce(device, time.Minute)
  	return nil
  }
  ```

- `waitForPathToExist` with `waitForPathToExistInternal`
  (`pkg/node/host.go:54-87`). Only `targetapi.go:519` calls them. *Used by
  the repair*:
  [bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login).

  ```go
  func waitForPathToExist(devicePath *string, maxRetries int, deviceTransport string) bool {
  	return waitForPathToExistInternal(devicePath, maxRetries, deviceTransport, os.Stat, filepath.Glob)
  }

  func waitForPathToExistInternal(devicePath *string, maxRetries int, deviceTransport string, osStat statFunc, filepathGlob globFunc) bool {
  	if devicePath == nil {
  		return false
  	}

  	for i := 0; i < maxRetries; i++ {
  		var err error
  		if deviceTransport == "tcp" {
  			_, err = osStat(*devicePath)
  		} else {
  			fpath, _ := filepathGlob(*devicePath)
  			if fpath == nil {
  				err = os.ErrNotExist
  			} else {
  				*devicePath = fpath[0]
  			}
  		}
  		if err == nil {
  			return true
  		}
  		if !os.IsNotExist(err) {
  			return false
  		}
  		if i == maxRetries-1 {
  			break
  		}
  		time.Sleep(time.Second)
  	}
  	return false
  }
  ```

- `getRandomName` (`pkg/controller/controllerplugin.go:275`) and
  `getRandomPassword` (`:290`). They make random names and passwords,
  probably CHAP credentials. Two things point that way: the keys `namelen`
  and `passlen` sit beside them, and `Target` keeps its CHAP fields
  commented out. *For later work*: CHAP per node
  ([question 7](#7-td_plugin_target_access_per_node_later_record)).

  ```go
  func (cp *ControllerPlugin) getRandomName(l int) (s string) {
  	var v int64
  	out := make([]byte, l)
  	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ01234567"

  	for i := 0; i < l; i++ {
  		err := binary.Read(rand.Reader, binary.BigEndian, &v)
  		if err != nil {
  			cp.l.Fatal(err)
  		}
  		out[i] = chars[v&31]
  	}
  	return string(out[:])
  }

  func (cp *ControllerPlugin) getRandomPassword(l int) (s string) {
  	var v int64
  	out := make([]byte, l)
  	const chars = "abcdefghijklmnopqrstuvwxyz" +
  		"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@"

  	for i := 0; i < l; i++ {
  		err := binary.Read(rand.Reader, binary.BigEndian, &v)
  		if err != nil {
  			cp.l.Fatal(err)
  		}
  		out[i] = chars[v&63]
  	}
  	return string(out[:])
  }
  ```

- `getStandardID` (`:262`): *a leftover*. The driver makes the same hash for
  a target name (`pkg/driver/iscsi_driver.go:607`). Its diff also removes the
  import `crypto/sha256`, which nothing else in the file uses:

  ```diff
  --- a/pkg/controller/controllerplugin.go
  +++ b/pkg/controller/controllerplugin.go
  @@ -21,3 +21,2 @@ import (
   	"crypto/rand"
  -	"crypto/sha256"
   	"encoding/binary"
  @@ -261,15 +260,2 @@ func (cp *ControllerPlugin) unlockVolume(vID string) error {
   
  -func (cp *ControllerPlugin) getStandardID(name string) string {
  -	l := cp.l.WithFields(log.Fields{
  -		"func": "getStandardID",
  -	})
  -
  -	// Get universal volume ID
  -	preID := []byte(name)
  -	rawID := sha256.Sum256(preID)
  -	id := strings.ToLower(fmt.Sprintf("%X", rawID))
  -	l.Tracef("For %s id is %s", name, id)
  -	return id
  -}
  -
   func (cp *ControllerPlugin) getRandomName(l int) (s string) {
  ```

- `parseOrigin` with its type `origin`
  (`pkg/controller/controllerplugin.go:115-140`): *a leftover*. The REST
  module reads an origin (`pkg/rest/types_methods.go:205`).

  ```diff
  --- a/pkg/controller/controllerplugin.go
  +++ b/pkg/controller/controllerplugin.go
  @@ -114,29 +114,2 @@ type ControllerPlugin struct {
   
  -type origin struct {
  -	Pool     string
  -	Volume   string
  -	Snapshot string
  -}
  -
  -func parseOrigin(or string) (*origin, error) {
  -	var out origin
  -	poolAndName := strings.Split(or, "/")
  -
  -	if len(poolAndName) != 2 {
  -		msg := fmt.Sprintf("Incorrecct origin %s", or)
  -		return nil, status.Error(codes.Internal, msg)
  -	}
  -
  -	out.Pool = poolAndName[0]
  -	nameAndSnap := strings.Split(poolAndName[1], "@")
  -	if len(poolAndName) != 2 {
  -		msg := fmt.Sprintf("Incorrecct origin %s", or)
  -		return nil, status.Error(codes.Internal, msg)
  -	}
  -
  -	out.Volume = nameAndSnap[0]
  -	out.Snapshot = nameAndSnap[1]
  -	return &out, nil
  -}
  -
   // The rule for the name of an iSCSI target: lower case only, which the
  ```

- `cloneLUN` (`pkg/driver/iscsi_driver.go:39-70`): *a leftover*.
  `CreateVolumeFromSnapshot` and `CreateVolumeFromVolume` make their clones
  themselves (`:90`, `:152`).

  ```diff
  --- a/pkg/driver/iscsi_driver.go
  +++ b/pkg/driver/iscsi_driver.go
  @@ -38,35 +38,2 @@ type CSIISCSiDriver struct {
   
  -func (d *CSIISCSiDriver) cloneLUN(ctx context.Context, pool string, source LunDesc, clone LunDesc, snap *SnapshotDesc) jrest.RestError {
  -	l := jcom.LFC(ctx)
  -	l = l.WithFields(logrus.Fields{
  -		"proto":   "iSCSI",
  -		"func":    "cloneLUN",
  -		"section": "driver",
  -	})
  -
  -	l.Debugf("Start cloning")
  -
  -	var sds string
  -	if snap == nil {
  -		snapdata := jrest.CreateSnapshotDescriptor{SnapshotName: clone.VDS()}
  -
  -		if err := d.re.CreateSnapshot(ctx, pool, source.VDS(), &snapdata); err != nil {
  -			code := err.GetCode()
  -			if code != jrest.RestErrorResourceExists {
  -				return err
  -			}
  -			// TODO: check if specific snapshot have clones, if it does and name of clone
  -			//	is the same as name of the clone, then return error
  -			//	if there are no clones snapshot have to be deleteted and recreated
  -		}
  -		sds = clone.VDS()
  -	} else {
  -		sds = snap.sds
  -	}
  -
  -	clonedata := jrest.CloneVolumeDescriptor{Name: clone.VDS(), Snapshot: sds}
  -	err := d.re.CreateClone(ctx, pool, source.VDS(), clonedata)
  -	return err
  -}
  -
   func (d *CSIISCSiDriver) CreateVolume(ctx context.Context, pool string, nvd *VolumeDesc, requiredBytes int64, limitBytes int64) jrest.RestError {
  ```

- `nameToID` (`pkg/driver/lunid.go:38-48`): *a leftover*. No code makes an
  ID this way. Its diff also removes the import `strconv`, which nothing else
  in the file uses:

  ```diff
  --- a/pkg/driver/lunid.go
  +++ b/pkg/driver/lunid.go
  @@ -6,3 +6,2 @@ import (
   	"regexp"
  -	"strconv"
   	"strings"
  @@ -37,14 +36,2 @@ var allowedSymbolsRegexp = regexp.MustCompile(allowedSymbolsPattern)
   
  -func nameToID(name string) string {
  -
  -	// Replace each non-allowed symbol with its hexadecimal representation
  -	transformedString := allowedSymbolsRegexp.ReplaceAllStringFunc(name, func(s string) string {
  -		// Convert the non-allowed symbol to its hexadecimal representation
  -		runeValue := []rune(s)[0]
  -		hexRepresentation := strconv.FormatInt(int64(runeValue), 16)
  -		return "_" + hexRepresentation
  -	})
  -	return transformedString
  -}
  -
   type VolumeDesc struct {
  ```

- `cloneLUN` of the NFS driver (`pkg/driver/nfs_driver.go:52-81`). Nothing
  calls it. It is the twin of the iSCSI driver's `cloneLUN`. *For later
  work*, with `pkg/node/nfs_publish.go`.

  ```go
  func (d *CSINFSDriver) cloneLUN(ctx context.Context, pool string, source LunDesc, clone LunDesc, snap *SnapshotDesc) jrest.RestError {
  	l := jcom.LFC(ctx)
  	l = l.WithFields(logrus.Fields{
  		"func": "cloneLUN",
  	})

  	l.Debugf("Start cloning")

  	var sds string
  	if snap == nil {
  		snapdata := jrest.CreateNASSnapshotDescriptor{Name: clone.VDS()}

  		if err := d.re.CreateNASSnapshot(ctx, pool, source.VDS(), &snapdata); err != nil {
  			code := err.GetCode()
  			if code != jrest.RestErrorResourceExists {
  				return err
  			}
  			// TODO: check if specific snapshot have clones, if it does and name of clone
  			//	is the same as name of the clone, then return error
  			//	if there are no clones snapshot have to be deleteted and recreated
  		}
  		sds = clone.VDS()
  	} else {
  		sds = snap.sds
  	}

  	clonedata := jrest.CloneVolumeDescriptor{Name: clone.VDS(), Snapshot: sds}
  	err := d.re.CreateClone(ctx, pool, source.VDS(), clonedata)
  	return err
  }
  ```

- `NFSUnStageVolume` (`pkg/node/nfs_stage.go:81-128`). Its one call is
  commented out (`pkg/node/stage.go:62`). *For later work*, with
  `pkg/node/nfs_publish.go`. The code below is abridged to the signature:

  ```go
  // pkg/node/nfs_stage.go:81
  func (np *NodePlugin) NFSUnStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error
  ```

**Types**

- the interface `DataInstanceDesc` (`pkg/driver/lunid.go:16-18`): *a
  leftover*. Nothing names it. The code uses the interface `LunDesc`
  (`:20-24`).

  ```diff
  --- a/pkg/driver/lunid.go
  +++ b/pkg/driver/lunid.go
  @@ -15,6 +15,2 @@ import (
   
  -type DataInstanceDesc interface {
  -	CSIID() string
  -}
  -
   type LunDesc interface {
  ```

**Fields, variables and checks**

- the field `vCap` (`pkg/controller/controllerplugin.go:112`) and the
  variable `supported` of ValidateVolumeCapabilities (`:984`). The field is
  read at `:1031` and never set. The variable is read only by an empty `if`
  (`:1021`). *Removed by the repair*, for
  [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability):
  [impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build) takes the place of both, and
  removes them.

  ```go
  // :112
  	vCap         []*csi.VolumeCapability

  // :984
  	supported := true

  // :1007-1022
  	for _, c := range vcap {
  		m := c.GetAccessMode()
  		pass := false
  		for _, mode := range supportedVolumeCapabilities {
  			if mode == m.Mode {
  				pass = true
  			}
  		}
  		if pass == false {
  			supported = false
  			break
  		}
  	}

  	if supported != true {
  	}

  // :1029-1034
  	resp := &csi.ValidateVolumeCapabilitiesResponse{
  		Confirmed: &csi.ValidateVolumeCapabilitiesResponse_Confirmed{
  			VolumeCapabilities: cp.vCap,
  			VolumeContext:      vCtx,
  		},
  	}
  ```

- the field `volumesInProcess` (`:97`). Only the lock reads it, and nothing
  makes it. *Used by the repair*, with the lock.

  ```go
  // :96-97
  	volumesAccess    sync.Mutex
  	volumesInProcess map[string]bool
  ```

- the fields `re`, `capabilities`, `snapReg`, `nfsd` and `iscsid` of
  `ControllerPlugin` (`:95-111`): *a
  leftover*. The field `re` is set up at `:221` and never read. The driver
  keeps the REST endpoint it uses (`pkg/driver/iscsi_driver.go:430`). With
  a configuration the plugin cannot use, removing that field leaves one REST
  setup error fewer in the log.

  ```diff
  --- a/pkg/controller/controllerplugin.go
  +++ b/pkg/controller/controllerplugin.go
  @@ -94,3 +94,2 @@ type ControllerPlugin struct {
   	iqnPrefix        string
  -	snapReg          string
   	volumesAccess    sync.Mutex
  @@ -101,6 +100,2 @@ type ControllerPlugin struct {
   
  -	nfsd   jdrvr.CSIDriver
  -	iscsid jdrvr.CSIDriver
  -
  -	re               jrest.RestEndpoint
   	iscsiEndpointCfg jcom.ISCSIEndpointCfg
  @@ -110,4 +105,3 @@ type ControllerPlugin struct {
   	// iscsiEndpoint    []*rest.StorageInterface
  -	capabilities []*csi.ControllerServiceCapability
  -	vCap         []*csi.VolumeCapability
  +	vCap []*csi.VolumeCapability
   }
  @@ -220,4 +214,2 @@ func SetupControllerPlugin(cp *ControllerPlugin, cfg *jcom.JovianDSSCfg) (err er
   
  -	jrest.SetupEndpoint(&cp.re, &cfg.RestEndpointCfg, cp.le)
  -
   	cp.pool = cfg.Pool
  ```

- the field `isIntermidiateSnapshot` (`pkg/driver/snapid.go:23`): *a
  leftover*. `isIntermediate` recognises an intermediate snapshot by its
  name (`pkg/driver/restwrappers.go:40`).

  ```diff
  --- a/pkg/driver/snapid.go
  +++ b/pkg/driver/snapid.go
  @@ -21,4 +21,3 @@ type SnapshotDesc struct {
   	// This id get formed by combining vds and sds encoded in base64 and separated by underscore
  -	csiID                  string // this id provided to kubernetes
  -	isIntermidiateSnapshot bool   // flag that indicate that this snapshot is intermediate snapshot to another volume
  +	csiID string // this id provided to kubernetes
   }
  ```

- the constant `MaxVolumeNameLength` (`pkg/driver/lunid.go:32`): *a
  leftover*. `maxApplianceName` holds the limit (`:169`).

  ```diff
  --- a/pkg/driver/lunid.go
  +++ b/pkg/driver/lunid.go
  @@ -31,4 +31,2 @@ type LunDesc interface {
   
  -const MaxVolumeNameLength int = 248
  -
   const allowedSymbolsPattern = `^[-\w]+$`
  ```

- the check for a target name longer than 255 characters
  (`pkg/driver/iscsi_driver.go:610-612`): *a leftover*. A name of 64 hex
  digits never trips it.

  ```diff
  --- a/pkg/driver/iscsi_driver.go
  +++ b/pkg/driver/iscsi_driver.go
  @@ -609,6 +609,2 @@ func (d *CSIISCSiDriver) PublishVolume(ctx context.Context, pool string, ld LunD
   
  -	if len(tname) > 255 {
  -		return nil, jrest.GetError(jrest.RestErrorArgumentIncorrect, fmt.Sprintf("Resulting target name is too long %s", tname))
  -	}
  -
   	var ctDesc jrest.CreateTargetDescriptor
  ```

- the field `id` of the snapshot descriptor (`pkg/driver/snapid.go:19`) and
  the field `idFormat` of both descriptors (`snapid.go:20`,
  `pkg/driver/lunid.go:53`): *a leftover*. Nothing touches `id`. The code
  writes `idFormat` wherever it builds a descriptor and never reads it. The
  prefix of the name on JovianDSS gives the form.

  ```diff
  --- a/pkg/driver/lunid.go
  +++ b/pkg/driver/lunid.go
  @@ -50,5 +50,4 @@ func nameToID(name string) string {
   type VolumeDesc struct {
  -	name     string
  -	vds      string
  -	idFormat string
  +	name string
  +	vds  string
   }
  @@ -72,6 +71,4 @@ func NewVolumeDescFromName(name string) (*VolumeDesc, error) {
   			vid.vds = "vp_" + name
  -			vid.idFormat = "vp"
   		} else if bname := jcom.JBase32FromStr(name); len(bname) <= maxGeneratedName {
   			vid.vds = "vb_" + bname
  -			vid.idFormat = "vb"
   		} else {
  @@ -80,3 +77,2 @@ func NewVolumeDescFromName(name string) (*VolumeDesc, error) {
   			vid.vds = fmt.Sprintf("vs_%X", rawID)
  -			vid.idFormat = "vs"
   		}
  @@ -86,3 +82,2 @@ func NewVolumeDescFromName(name string) (*VolumeDesc, error) {
   		vid.vds = fmt.Sprintf("vs_%X", rawID)
  -		vid.idFormat = "vs"
   	}
  @@ -126,3 +121,2 @@ func NewVolumeDescFromVDS(vds string) (*VolumeDesc, error) {
   	case "vp":
  -		vd.idFormat = "vp"
   		vd.name = strings.Join(parts[1:], "")
  @@ -135,3 +129,2 @@ func NewVolumeDescFromVDS(vds string) (*VolumeDesc, error) {
   		}
  -		vd.idFormat = "vb"
   	// Volume name, by default in sha512 hash
  @@ -139,3 +132,2 @@ func NewVolumeDescFromVDS(vds string) (*VolumeDesc, error) {
   		vd.name = ""
  -		vd.idFormat = "v"
   	// Volume name in form of sha512 hash
  @@ -143,3 +135,2 @@ func NewVolumeDescFromVDS(vds string) (*VolumeDesc, error) {
   		vd.name = ""
  -		vd.idFormat = "vs"
   	default:
  --- a/pkg/driver/snapid.go
  +++ b/pkg/driver/snapid.go
  @@ -15,7 +15,5 @@ import (
   type SnapshotDesc struct {
  -	ld       LunDesc // volume that this snapshot is made from
  -	name     string  // name given by user
  -	sds      string  // how snapshot is named inside joviandss
  -	id       string  // that is sds without idFormat
  -	idFormat string
  +	ld   LunDesc // volume that this snapshot is made from
  +	name string  // name given by user
  +	sds  string  // how snapshot is named inside joviandss
   	// This id get formed by combining vds and sds encoded in base64 and separated by underscore
  @@ -39,6 +37,4 @@ func NewSnapshotDescFromName(lid LunDesc, name string) *SnapshotDesc {
   			sd.sds = "sp_" + name
  -			sd.idFormat = "sp"
   		} else if bname := jcom.JBase32FromStr(name); len(bname) <= 240 {
   			sd.sds = "sb_" + bname
  -			sd.idFormat = "sb"
   		} else {
  @@ -47,3 +43,2 @@ func NewSnapshotDescFromName(lid LunDesc, name string) *SnapshotDesc {
   			sd.sds = fmt.Sprintf("ss_%X", rawID)
  -			sd.idFormat = "ss"
   		}
  @@ -53,3 +48,2 @@ func NewSnapshotDescFromName(lid LunDesc, name string) *SnapshotDesc {
   		sd.sds = fmt.Sprintf("ss_%X", rawID)
  -		sd.idFormat = "ss"
   	}
  @@ -75,3 +69,2 @@ func (sd *SnapshotDesc) parseSDS(sds string) error {
   	case "sp":
  -		sd.idFormat = "sp"
   		sd.name = strings.Join(parts[1:], "")
  @@ -83,3 +76,2 @@ func (sd *SnapshotDesc) parseSDS(sds string) error {
   		}
  -		sd.idFormat = "sb"
   	// Volume name, by default in sha512 hash
  @@ -87,3 +79,2 @@ func (sd *SnapshotDesc) parseSDS(sds string) error {
   		sd.name = ""
  -		sd.idFormat = "s"
   	// Volume name in form of sha512 hash
  @@ -91,3 +82,2 @@ func (sd *SnapshotDesc) parseSDS(sds string) error {
   		sd.name = ""
  -		sd.idFormat = "ss"
   	default:
  ```

- the check for a snapshot name that is empty, `.` or `..`
  (`pkg/driver/snapid.go:141-143`): *a leftover*. It cannot be true. The
  lines above it refuse an ID of fewer than three parts (`:124-125`), so the
  name it tests always holds an underscore.

  ```diff
  --- a/pkg/driver/snapid.go
  +++ b/pkg/driver/snapid.go
  @@ -138,8 +138,2 @@ func NewSnapshotDescFromCSIID(csiid string) (*SnapshotDesc, error) {
   
  -	// The name of the snapshot goes into a REST path: an empty one would
  -	// address the collection, and "." or ".." the parent.
  -	if sd.sds == "" || sd.sds == "." || sd.sds == ".." {
  -		return nil, status.Errorf(codes.InvalidArgument, "Snapshot ID %s names no snapshot", csiid)
  -	}
  -
   	sd.parseSDS(sd.sds)
  ```

- the check for a target name longer than 255 characters in `TargetIQN`
  (`pkg/driver/targetid.go:30-32`): *a leftover*. The setup holds the IQN
  prefix to 155 characters (`pkg/controller/controllerplugin.go:158`), so
  the name has 220 at most.

  ```diff
  --- a/pkg/driver/targetid.go
  +++ b/pkg/driver/targetid.go
  @@ -29,6 +29,2 @@ func TargetIQN(prefix string, ld LunDesc) (*string, jrest.RestError) {
   
  -	if len(iqn) > 255 {
  -		return nil, jrest.GetError(jrest.RestErrorArgumentIncorrect, fmt.Sprintf("Resulting target name is too long %s", iqn))
  -	}
  -
   	return &iqn, nil
  ```

- the constants `gib`, `gib100`, `tib` and `tib100`
  (`pkg/controller/controllerplugin.go:54-57`): *a leftover*. Only the
  definitions of one another name them.

  ```diff
  --- a/pkg/controller/controllerplugin.go
  +++ b/pkg/controller/controllerplugin.go
  @@ -51,8 +51,4 @@ import (
   const (
  -	kib    int64 = 1024
  -	mib    int64 = kib * 1024
  -	gib    int64 = mib * 1024
  -	gib100 int64 = gib * 100
  -	tib    int64 = gib * 1024
  -	tib100 int64 = tib * 100
  +	kib int64 = 1024
  +	mib int64 = kib * 1024
   )
  ```

- the constants `ControllerPluginName`, `IdentityPluginName` and
  `NodePluginName` (`pkg/pluginserver/pluginserver.go:36-40`): *a leftover*.
  Nothing names them.

  ```diff
  --- a/pkg/pluginserver/pluginserver.go
  +++ b/pkg/pluginserver/pluginserver.go
  @@ -35,8 +35,2 @@ import (
   
  -const (
  -	ControllerPluginName = "CONTROLLER_SERVICE"
  -	IdentityPluginName   = "IDENTITY_SERVICE"
  -	NodePluginName       = "NODE_SERVICE"
  -)
  -
   type PluginServer struct {
  ```

- the variables `Version` and `driverName` and the constants
  `defaultNetwork`, `defaultAddr` and `defaultConfigPath`
  (`app/joviandssplugin/main.go:15`, `:21-25`, `:28`): *a leftover*. Nothing
  names them. The version the plugin reports is `Version` of `pkg/common`,
  which the build sets (`Makefile:13`).

  ```diff
  --- a/app/joviandssplugin/main.go
  +++ b/app/joviandssplugin/main.go
  @@ -14,4 +14,2 @@ import (
   
  -var Version string
  -
   func init() {
  @@ -20,10 +18,3 @@ func init() {
   
  -const (
  -	defaultNetwork    = "unix"
  -	defaultAddr       = "/var/lib/kubelet/plugins_registry/com.open-e.joviandss.csi/csi.sock"
  -	defaultConfigPath = "/config/config.yaml"
  -)
  -
   var (
  -	driverName      *string
   	address         string
  ```

**Keys**

- `namelen` and `passlen` of the `iscsi` section
  (`pkg/common/common.go:83-84`). Nothing reads them. By their names, they
  hold the lengths of those names and passwords. *For later work*, with
  `getRandomName` and `getRandomPassword`. The plugin reads the file with
  `yaml.Unmarshal` (`pkg/common/common.go:150`), which ignores keys the code
  does not know. So removing them would break no configuration.

  ```go
  // pkg/common/common.go:81-84
  // ISCSIEndpointCfg is the iscsi section of the configuration.
  type ISCSIEndpointCfg struct {
  	Vnamelen int `json:"namelen,omitempty" yaml:"namelen"`
  	Vpasslen int `json:"passlen,omitempty" yaml:"passlen"`
  ```

Not in the list: `GetVolumeCapability`
(`pkg/controller/controllerplugin.go:1095-1107`). The CLI calls it, and
`make container` ships the CLI:

```go
// cmd/controller/createVolume.go:76
	req.VolumeCapabilities = controller.GetVolumeCapability(supportedVolumeCapabilities)
```

### Evidence
[Evidence](#evidence)

**Table 11 — Evidence sources** · `tbl_evidence_sources`

| Source | What it is | Use |
|---|---|---|
| The current code, `03fc012` | the plugin's `master` branch | every line reference; Table 13 |
| Live csi-sanity cycles `20261123-110200` and `20261123-231354` | csi-sanity v5.6.0 run against the iSCSI build and the lab appliance, with the controller logging at Info | Table 2; what the controller and the node answer |
| The hurl recordings of JovianDSS 1 on API v4, `jdss-rest-api-spec/empirical/hurl/out/`, and the TypeSpec files written from them, `empirical/jdss1/v4/typespec/` (read only) | the appliance's replies and how long each took | Table 14; the target a publish makes; the `search` of the pool's snapshot list ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)); the `results` of a list reply ([question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding)) |
| The CSI specification, `spec.md` of v1.9.0 and v1.14.0, and its release notes | the protocol | What "compliant" means; Table 4 |
| The Kubernetes CSI documentation, the sidecars' READMEs and the README of csi-driver-host-path | the sidecars, their versions and timeouts, the end-to-end tests and the example driver | Table 5; the attacher's and the provisioner's timeouts; [question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation) and [the rewrite option](#aopt_plugin_rewrite_controller_node_and_driver) |
| The csi-lib-iscsi and csi-driver-iscsi repositories | a library for the node's iSCSI steps | [question 14](#14-td_plugin_node_iscsi_code_kept) |
| Go's `net/http` documentation | when Go's HTTP client sends a request again | [bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request) |
| csi-test v5.6.0, `pkg/sanity/controller.go`, `node.go`, `util.go`, `sanity.go` and `resources.go`, and `cmd/csi-sanity/main.go` | csi-sanity's tests, its made-up IDs, its cleanup and its flags, read at that tag | questions [20](#20-td_plugin_ctrl_publish_node_not_checked) and [54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes); questions [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) and [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok); questions [25](#25-td_plugin_ctrl_unpublish_without_volume_or_node_id_answers_ok) and [42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument); the rules that lean on csi-sanity; the controller B tests that ran only after the crash |
| ADR 0002 | the REST module's codes, and the findings it leaves to this document | Table 3; questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [11](#11-td_plugin_timeouts_config_key_and_sidecar_flags) and [12](#12-td_plugin_failed_setup_ends_process) |
| The code reviews in `review/` and the kub-testing tracker (F6, F32) | readings of the code, and faults seen earlier | the node findings; which CSI answer each REST code gets |
| JovianDSS-Proxmox, `docs/Volume-and-Snapshot-Naming-Conventions.md` `jdssc/jdssc/jovian_common/jdss_common.py` and `jdssc/jdssc/jovian_common/driver.py` | the names the plugin for Proxmox gives volumes, snapshots and the clones of snapshots | questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names), [46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose), [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), [50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot) and [53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check) |
| [`review/2026-11-28-node-check-brief.md`](../../review/2026-11-28-node-check-brief.md), the task brief for the node check, drafted on the user's request on 2026-11-28 | how ControllerPublishVolume looks its node up, and what it answers when it cannot. Its content is in [impl_plugin_ctrl_publish_looks_its_node_up](#impl_plugin_ctrl_publish_looks_its_node_up) and in the segment [The node of a publish](#code-segments) | [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) |
| The iscsi-csi-ngxstorage-driver repository, `pkg/helper/attachment.go:43-56` | a driver that makes the same check of a publish's node, and gives NotFound and Unavailable as its answers | [question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) |

Where a code reading and a live cycle disagree, the cycle wins. Where
csi-sanity and the specification disagree, the specification wins, and this
document says where they differ.

### Evidence gaps
[Evidence_gaps](#evidence-gaps)

#### gap_lab_iscsi_node_stage_with_a_real_volume

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | a PVC in a pod on an iSCSI node: NodeStageVolume and NodeUnstageVolume against a real target |
| Why it matters | [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored): NodeStageVolume may answer success with nothing mounted. A pod would then write to the node's disk. |
| Result | not run (kub-testing T10) |

#### gap_lab_iscsi_discovery_with_target_name_as_discovery_type

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | `iscsiadm -m discovery -t <target IQN>`, as `pkg/node/iscsi_stage.go:85` runs it on a node |
| Why it matters | if every discovery fails, then every stage answers success with nothing mounted, not just some of them |
| Result | not run. No longer needed: [question 77](#77-td_plugin_node_stage_discovery_dropped) drops the discovery |

#### gap_jdss_rest_connection_reset_cause

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | a request sent after a slow request, logged with its duration, its local port and whether it reused a connection |
| Why it matters | two lifecycle tests fail on the reset. The fix depends on what causes it. |
| Result | cycle `20261123-231354` recorded three resets: two on a DELETE of a target and one on a POST of a LUN. Each came about 32 s after a publish started, and each on a different local port. The log at Info does not show which connection was reused. |

#### gap_jdss_rest_target_empty_allow_list_meaning

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | a login to a target with no CHAP user and empty allow and deny lists, from an initiator the target was not published to |
| Why it matters | [security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator) holds only if an empty allow list admits every initiator |
| Result | not run |

#### gap_lab_shipped_sidecars_on_current_kubernetes

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | the shipped sidecars on Kubernetes 1.37 with a real PVC, with the plugin built against v1.9.0. If they fail, the same run with the sidecars that support v1.9.0: the current ones, but with a csi-snapshotter no newer than v8.0.2. |
| Why it matters | the shipped sidecars are far older than the cluster. The current snapshotter names CSI v1.11.0 as its minimum release. No source states that v8.0.2 supports Kubernetes 1.37. |
| Result | not run |

#### gap_jdss_rest_snapshot_creation_time_zone

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | the `creation` date of a zvol snapshot read by name, which has no time zone, beside the epoch time that the snapshot lists give for the same snapshot |
| Why it matters | CreateSnapshot answers the creation time from the date (`pkg/controller/controllerplugin.go:713-715`). ListSnapshots answers it from the epoch time when it lists the snapshots. Asked for one snapshot by its ID, it reads the date only on the path that crashes (`:833`, `:842`), and answers no entry otherwise ([crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot)). If the date is local time, the answers from the date differ from the others by the appliance's offset from UTC (`pkg/rest/types_methods.go:195`). After [impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot](#impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot) the entry for one snapshot comes from the search, with the epoch time, and only CreateSnapshot reads the date. |
| Result | one recorded run suggests local time. It was not checked against a known clock. |

#### gap_jdss_rest_snapshot_name_length_limit

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | a ZFS snapshot of a zvol made through the REST API with a name of 132 to 243 characters |
| Why it matters | the plugin makes snapshot names of up to 243 characters ([bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit)). JovianDSS takes a volume name of at most 132. |
| Result | closed by the recordings. JovianDSS refuses a snapshot with `name is too long` when `<pool>/<zvol>@<name>` has more than 255 characters (jdss-rest-api-spec, `empirical/jdss1/v4/typespec/pools/+poolname+/volumes/+volumename+/snapshots/POST.tsp`). The limit is on the whole name. So the longest snapshot name depends on the names of its pool and its volume. The REST module reads that reply as ArgumentIncorrect (`pkg/rest/error_catalogue.go:277-282`, `:670-671`). The finding is [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit). |

#### gap_lab_kubernetes_end_to_end_storage_tests

| | |
|---|---|
| Kind | a situation never recorded |
| Situation | the end-to-end storage tests of Kubernetes ([functional testing](https://kubernetes-csi.github.io/docs/functional-testing.html)) run against the iSCSI build, deployed with its sidecars on the lab cluster |
| Why it matters | together with csi-sanity, these tests show compatibility with CSI v1.9.0 ([question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation)). Unlike csi-sanity, they reach the plugin through the sidecars. |
| Result | not run |

One gap is closed. The recordings of jdss-rest-api-spec give the limit of a
snapshot's name. Each other gap needs the lab, and only the user
runs it. A PVC in a pod closes the gap on NodeStageVolume ([Testing](#testing)
step 14). The gap on discovery is no longer needed, though the first run of
step 14, on the current code, may show it. A cycle at Debug closes the gap on the reset
(step 13, [question 17](#17-td_lab_debug_cycle_allowed)). A real PVC on the
shipped sidecars closes the gap on the sidecars (step 18). A login from
another node closes the gap on the allow list (step 17). One snapshot read
both ways closes the gap on the time zone (step 3). One long snapshot name
checks the recorded limit of a snapshot's name on the lab (step 20). One run of the
suite closes the gap on the end-to-end storage tests (step 21).

### False success
[False_success](#false-success)

Calls that answer success for a state that does not exist.

#### bug_plugin_node_iscsi_login_failure_ignored

| | |
|---|---|
| Where | `pkg/node/iscsi_stage.go:81-122`, `ISCSiStageVolume` |
| What happens | when discovery, the node record or the login fails, the function moves on to the next address. It returns success when no address is left. |
| Effect | NodeStageVolume answers success with nothing mounted at the staging path. The pod's writes then land on the node's disk. |
| Evidence | code reading. The code has never run on a real volume ([gap_lab_iscsi_node_stage_with_a_real_volume](#gap_lab_iscsi_node_stage_with_a_real_volume)). |
| Assigned to | [impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in), stage 1 ([Decision](#decision), [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)). Under [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths), NodeStageVolume fails when its `iscsiadm` commands fail |

#### bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted

| | |
|---|---|
| Where | `pkg/node/iscsi_stage.go:101-106`, `:122` |
| What happens | when a login is refused because a session exists, the function sends a delete of the node record, ignores its result (`:104`), and moves on. `iscsiadm` most likely refuses to delete a record that a live session uses, so the record stays. The function then returns success. |
| Effect | a repeated NodeStageVolume answers success without looking at the staging path. Nothing is mounted there when an earlier call left a session and no mount, as the crash of [crash_plugin_node_stage_reads_nil_volume_capability](#crash_plugin_node_stage_reads_nil_volume_capability) does. Nothing is mounted either when the earlier call is still staging. After a stage that succeeded, the mount from that stage is still in place. |
| Evidence | code reading. The refused login was seen on the node code before the merge (kub-testing F6). |
| Assigned to | [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts), stage 5 |

#### bug_plugin_node_expand_volume_answers_success_without_expanding

| | |
|---|---|
| Where | `pkg/node/nodeplugin.go:69-74` |
| What happens | NodeExpandVolume does nothing and answers success. The node does not advertise expansion. |
| Effect | a CO that calls it is told that the file system grew |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_expand_unimplemented_and_capabilities_listed](#impl_plugin_node_expand_unimplemented_and_capabilities_listed), stage 5 |

#### bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:643-657`, `PublishVolume`; the case at `:651-654` |
| What happens | when JovianDSS answers the attach of the volume to its target as busy, the driver takes the volume for already attached. It does not read the target to see that the volume is there. A comment in the code marks that check as still to do |
| Effect | the publish goes on and answers success once the target is active. If the attach was busy for another reason, the CO is told that the volume is published when it is not |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach), stage 4. [Question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here) has this document fix it |

### ID sources
[ID_sources](#id-sources)

**Table 12 — Where the names and IDs come from** · `tbl_id_sources`

| Names and IDs | Meaning | Source |
|---|---|---|
| `crash_`, `bug_`, `dataloss_`, `security_`, `gap_` and `rule_` names | the findings, gaps and rules of this document, and the findings of other records that it cites: ADR 0002's, and the NFS build's in Future work. The registry maps this document's names to the older IDs of the reviews and the tracker. | the registry of names, `kub-testing/issues/` |
| `aopt_` names | the options this document weighs | this document |
| `td_` names | the tactical decisions of this document, which keep the numbers of their questions | this document. The registry of names does not hold them. |
| the presets identity, controller A, controller B, controller capacity and node | groups of csi-sanity tests that kub-testing runs together | `kub-testing/tests/csi-sanity/` |
| T8, T10, T14 to T21, F6, F32, C11, C14, K16, MF9, TOOL10 | rows of the kub-testing tracker | `kub-testing/ISSUES.md` |
| B1, C11 and D9 | findings of the code review of 2026-10-02 | `review/2026-10-02-code-review.md` |
| items 58 to 74 | items of the plugin's backlog | `review/backlog.md` |
| D1 to D7 | the items of the earlier document that this one reworks | `docs/design/0003-controller-crash-fixes-design.md` |
| questions 49 and 70 and risk 28 of ADR 0002 | two questions that record decided, and one of its risks | ADR 0002, its Decisions table and its Risks |

### Leftovers and concurrent calls
[Leftovers_and_concurrent_calls](#leftovers-and-concurrent-calls)

Objects that a call leaves behind on the appliance or on the node, and calls
on one volume that run at the same time.

#### bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:648-649`, `PublishVolume` |
| What happens | when the attach fails because the volume does not exist, the cleanup deletes the target by its bare hash. PublishVolume makes the target under the full IQN. |
| Effect | the empty target stays on the appliance |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach), stage 4 |

#### bug_plugin_node_unstage_no_logout

| | |
|---|---|
| Where | `pkg/node/nodeplugin.go:156`; `pkg/node/stage.go:50-67`; `pkg/node/iscsi_stage.go:126-194` |
| What happens | NodeUnstageVolume only unmounts. Nothing calls the function that would log out, and NodeUnstageVolume cannot call it as it is. The function takes a stage request and reads the target from the publish context, which an unstage request does not carry (`iscsi_stage.go:126`, `:143-177`). |
| Effect | each unstaged volume leaves one session and one device behind. After the target is deleted, the session tries to recover for ever. |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_unstage_logs_out](#impl_plugin_node_unstage_logs_out), stage 5 |

#### bug_plugin_node_publish_failure_leaves_target_path

| | |
|---|---|
| Where | `pkg/node/nodeplugin.go:194-205`, `NodePublishVolume` |
| What happens | NodePublishVolume creates the target path before it checks the request and before the bind mount. A failure after that leaves the path behind. |
| Effect | a NodePublishVolume without a capability leaves `…/mount/target` in csi-sanity's directory. csi-sanity then cannot remove it or create it again, and 22 tests of the node preset fail on it. |
| Evidence | cycle `20261123-231354`, the node preset's log |
| Assigned to | [impl_plugin_node_publish_checks_before_it_makes_the_target_path](#impl_plugin_node_publish_checks_before_it_makes_the_target_path), stage 1 ([question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)) |

#### bug_plugin_node_unpublish_leaves_target_path

| | |
|---|---|
| Where | `pkg/node/publish.go:60-75`, `UnpublishVolume` |
| What happens | NodeUnpublishVolume unmounts the target path and leaves it |
| Effect | the path that NodePublishVolume created stays on the node |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up), stage 5 |

#### bug_plugin_ctrl_volume_lock_never_taken

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:228-260`, `lockVolume` and `unlockVolume` |
| What happens | the controller defines a lock per volume and never takes it. No code makes the map the lock keeps the volumes in (`:97`), so the first `lockVolume` would panic on a write to a nil map (`:236`). |
| Effect | two calls on one volume run at the same time |
| Evidence | code reading |
| Assigned to | [impl_plugin_ctrl_lock_per_volume_taken](#impl_plugin_ctrl_lock_per_volume_taken), stage 4. This document decides that the controller takes the lock ([question 9](#9-td_plugin_lock_per_volume_taken)). |

#### bug_plugin_node_no_per_volume_lock

| | |
|---|---|
| Where | `pkg/node/nodeplugin.go:99-232`, the node calls |
| What happens | the node takes no lock per volume |
| Effect | a retried stage runs at the same time as the first. Together with [bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted), the retry answers success with nothing mounted. |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_lock_per_volume_taken](#impl_plugin_node_lock_per_volume_taken), stage 5. Under [question 9](#9-td_plugin_lock_per_volume_taken), the node takes a lock per volume |

### Measurements
[Measurements](#measurements)

**Lines of Go outside the tests, per package, on `03fc012`:**

**Table 13 — Size of the packages** · `tbl_package_sizes`

| Package | Lines | Files | Of which |
|---|---|---|---|
| `pkg/controller` | 1,412 | 2 | |
| `pkg/node` | 1,622 | 9 | the NFS stage and publish, 205; the two unused files of [Dead code](#dead-code), 590 |
| `pkg/driver` | 2,586 | 12 | the NFS driver, 782 |
| `pkg/pluginserver` | 134 | 1 | |
| `pkg/rest` | 3,837 | 20 | |

**Request times of the successful requests of JovianDSS 1 `1.0up33.65410` on
API v4, over the 21 hurl runs with API v4 requests from `20261103-155737` to
`20261120-011020` in `jdss-rest-api-spec/empirical/hurl/out/jdss1/`:**

**Table 14 — Request times of the appliance** · `tbl_appliance_request_times`

| Request | Median | 90th percentile | Longest | Count |
|---|---|---|---|---|
| `POST pools/<p>/san/iscsi/targets` | 10.5 s | 11.7 s | 12.1 s | 323 |
| `POST .../targets/<t>/luns` | 14.3 s | 16.0 s | 18.2 s | 182 |
| `GET .../targets/<t>` | 0.5 s | 0.9 s | 1.2 s | 263 |
| `DELETE .../targets/<t>/luns/<v>` | 4.8 s | 5.3 s | 5.7 s | 131 |
| `DELETE .../targets/<t>` | 4.8 s | 5.3 s | 5.8 s | 318 |
| `DELETE pools/<p>/volumes/<v>` | 6.1 s | 52.9 s | 111.9 s | 1722 |

Of the 1722 volume deletes, 346 took longer than 30 s. All of them were in
one run, `20261117-032241`, on one pool that held 100 to 500 volumes. Over
12,509 new connections, the median TLS handshake finished after about 2 ms.
That repository does not keep the runs under version control, so no commit
of it names them. The runs made after `20261120-011020` are not in the table.

### Names and IDs
[Names_and_IDs](#names-and-ids)

Faults in how the plugin builds a name or an ID and reads it back.

#### bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes

| | |
|---|---|
| Where | `pkg/driver/snapid.go:30-61`, `NewSnapshotDescFromName` |
| What happens | the plugin builds the snapshot ID from the snapshot's name, a `_` and the base64 of its volume's name. On JovianDSS a snapshot's name has up to 243 characters and a volume's up to 128. So the ID reaches 416 characters. From names within the 128 bytes CSI allows a CO to send, it still reaches 384. |
| Effect | when the snapshot or its volume has a long name, the plugin answers an ID longer than the 128 bytes CSI allows. The names Kubernetes generates give an ID of 113 characters, for a `snapshot-<UUID>` snapshot of a `pvc-ns-<UUID>` volume. Those names come from the prefixes the manifests set (`deploy/joviandss/iscsi/joviandss-csi-controller.yaml:150`) and the snapshotter's default. |
| Evidence | code reading. ADR 0002 lowered the thresholds of a volume's name to 125 and left those of a snapshot's name as they were. |
| Assigned to | [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name), stage 3. This document decides that a snapshot ID is never longer than 128 bytes ([question 24](#24-td_plugin_driver_snapshot_id_within_128_bytes)). The ID becomes the snapshot's name alone, and that name has at most 113 characters (questions [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)). |

#### bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit

| | |
|---|---|
| Where | `pkg/driver/snapid.go:37-55`, `NewSnapshotDescFromName`; `pkg/driver/lunid.go:177-187`, `checkApplianceName` |
| What happens | the plugin keeps a snapshot's name in the plain form up to 239 characters, and in the base32 form up to 240. So the snapshot's name on JovianDSS reaches 242 or 243 characters. From a name within the 128 bytes CSI allows, it still reaches 211. Yet the plugin holds a volume name to 131 characters, one less than the 132 JovianDSS takes. JovianDSS takes a snapshot only when `<pool>/<zvol>@<name>` has at most 255 characters. The plugin checks no snapshot name against that limit. |
| Effect | JovianDSS refuses a CreateSnapshot when the names of the pool, the volume and the snapshot together pass that limit. The CO gets Internal, because CreateSnapshot has no case for ArgumentIncorrect (`pkg/controller/controllerplugin.go:697-698`). On a volume whose name has 128 characters, a snapshot name fits only up to 125 characters less the length of the pool's name. The hash form has 67 characters and fits there, unless the pool's name has more than 58. The intermediate snapshot of a clone carries the new volume's name (`pkg/driver/iscsi_driver.go:160-162`). So JovianDSS refuses a clone between two volumes whose names have 128 characters each |
| Evidence | code reading. The recordings give the limit, which closes [gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit). |
| Assigned to | [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format), stage 3. Under [question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form), which takes the place of the test of [question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form), a snapshot whose readable name has more than 113 characters takes the hash form, so no snapshot of a volume the plugin made passes the limit. Under [question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long), which takes the place of the refusal of [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), a clone's intermediate snapshot takes the hash form when its full name would pass it. Under [question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start), the pool's name has at most 12 characters, so the hash form fits under every volume. The name of a clone's intermediate snapshot and the limit of the pool's name are in [impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long](#impl_plugin_driver_clone_intermediate_snapshot_hashed_when_too_long) and [impl_plugin_pool_name_checked_at_start](#impl_plugin_pool_name_checked_at_start), stage 3 |

#### bug_plugin_driver_snapshot_lists_leave_out_snapshots_not_named_by_plugin

| | |
|---|---|
| Where | `pkg/driver/lists.go:46-64`, `ownSnapshotName` and `ownSnapshotNames`, the filters of `ListVolumeSnapshots` and `ListAllSnapshots` (`pkg/driver/iscsi_driver.go:373`, `:399`; `pkg/driver/nfs_driver.go:453`, `:480`); `pkg/controller/listers.go:53-62`, which skips an entry whose names it cannot read |
| What happens | ListSnapshots leaves out every snapshot whose name, or whose volume's name, the plugin does not read, with a Warn line for each |
| Effect | a snapshot that another tool made is missing from the list, and so, once the plugin reads the new names only, is every snapshot of an earlier release. CSI asks for "all snapshots on the storage system within the given parameters regardless of how they were created" |
| Evidence | code reading; `review/2026-12-09-adr-0003-readiness-review-10.md`, finding 4 |
| Assigned to | [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name), stage 3, with the IDs of [question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool) |

#### bug_plugin_driver_plain_name_read_back_drops_underscores

| | |
|---|---|
| Where | `pkg/driver/lunid.go:117`, `:126-128`, `NewVolumeDescFromVDS`; `pkg/driver/snapid.go:65`, `:75-77`, `parseSDS` |
| What happens | the plugin splits a plain name at every `_` and joins the parts after the prefix with nothing between them. It does so for a volume's `vp_` and a snapshot's `sp_` alike. |
| Effect | the plugin reads `vp_my_volume` back as the name `myvolume`, and `sp_my_snap` as `mysnap`. It uses these names only in messages (`pkg/driver/iscsi_driver.go:292`, `pkg/driver/nfs_driver.go:364`). Every request to JovianDSS keeps the full name. |
| Evidence | code reading and review D9 (`review/2026-10-02-code-review.md`) |
| Assigned to | [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format), stage 3. Under [question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), a name read back from `s_<name>` keeps its underscores. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) ends the reading of `vp_` and `sp_` |

### Node
[Node](#node)

Faults that reach the node path, and that no other catalogue holds. One of them, the port 0, is the controller's.

#### bug_plugin_node_requests_not_validated

| | |
|---|---|
| Where | `pkg/node/nodeplugin.go:99-232` |
| What happens | no node call checks its volume ID, its paths or its capability before it acts |
| Effect | a request without its volume ID or its path gets Internal from `mkdir`, or success from an unmount |
| Evidence | the node preset of both live cycles, and code reading |
| Assigned to | [impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action), stage 5 |

#### bug_plugin_node_capabilities_list_unknown

| | |
|---|---|
| Where | `pkg/node/nodeplugin.go:37` |
| What happens | the node advertises the capability UNKNOWN beside STAGE_UNSTAGE_VOLUME. UNKNOWN is the empty value of the type. |
| Effect | the CO reads a capability that means nothing |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_expand_unimplemented_and_capabilities_listed](#impl_plugin_node_expand_unimplemented_and_capabilities_listed), stage 5 |

#### bug_plugin_node_device_not_waited_for_after_login

| | |
|---|---|
| Where | `pkg/node/iscsi_stage.go:111-112` |
| What happens | the node formats and mounts the device path right after the login, without waiting for it to appear |
| Effect | a stage fails now and then, when the device appears late. When the device appears after `blkid` and before `mkfs`, the volume is formatted, and one that holds data loses it: `blkid` exits with status 2 when it cannot open the device (util-linux `misc-utils/blkid.c:517-520`), which the library reads as an unformatted device (k8s.io/mount-utils v0.30.0, `mount_linux.go:639-646`), and formats it (`:550-575`) |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts), stage 5 |

#### bug_plugin_node_mount_check_errors_ignored

| | |
|---|---|
| Where | `pkg/node/host.go:217`; `pkg/node/publish.go:52` |
| What happens | the node ignores the error of `IsMountPoint`, so it treats a mount it cannot read as no mount |
| Effect | an unpublish leaves a stale mount in place, or a node publish binds over it |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up), stage 5 |

#### bug_plugin_node_errors_not_grpc_status

| | |
|---|---|
| Where | `pkg/node/host.go:220` |
| What happens | the node returns an unmount failure as a plain error |
| Effect | the CO gets Unknown |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up), stage 5 |

#### bug_plugin_node_commands_ignore_call_deadline

| | |
|---|---|
| Where | `pkg/node/iscsi_stage.go:85-114`, the `iscsiadm` commands; `pkg/node/host.go:116`, the format and the mount of a stage; `:199`, the bind mount of a publish; `:218`, the unmount |
| What happens | `iscsiadm`, the format command and the mount run without the call's context. The unmount has a timeout of a minute of its own, and no other command has one |
| Effect | a command that hangs outlives its call and runs alongside the CO's retry |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_commands_bound_by_their_call](#impl_plugin_node_commands_bound_by_their_call), stage 5 |

#### bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path

| | |
|---|---|
| Where | `deploy/container/scripts/iscsiadm:3-4`, `:11`, the wrapper; `deploy/container/centos.Dockerfile:5`, `:14`; the node manifests, which set no path, such as `deploy/joviandss/iscsi/joviandss-csi-node.yaml:105-109` |
| What happens | the image holds no `iscsiadm` of its own. Its wrapper runs the host's tool at `/usr/local/sbin/iscsiadm`, the path on Talos, unless the variable `ISCSIADM_HOST_PATH` names another. No manifest sets that variable, and no install guide names it |
| Effect | on a host that keeps `iscsiadm` elsewhere, every `iscsiadm` command of NodeStageVolume fails. NodeStageVolume then answers success with nothing mounted ([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored)). As shipped, the plugin works on Talos only |
| Evidence | code reading; the code review of 2026-10-02 (B1) and kub-testing MF9. Not seen live, because the lab cluster runs Talos |
| Assigned to | [impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths](#impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths), stage 6. Under [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths), the node manifests carry the variable, and the wrapper tries the usual paths when it is not set |

#### bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:917`, `ControllerPublishVolume`; `pkg/common/common.go:88`, the `port` of the `iscsi` section; `pkg/node/iscsi_stage.go:60-66` |
| What happens | the controller writes the configured port into the publish context as a number. A configuration without `iscsi.port` gives 0, and no code sets a default. The node takes 3260 only when the context holds no port, so it takes the `0` it is sent |
| Effect | with no `iscsi.port` in the configuration, the node addresses every portal at port 0. Every `iscsiadm` command of NodeStageVolume then fails, and NodeStageVolume answers success with nothing mounted ([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored)) |
| Evidence | code reading |
| Assigned to | [impl_plugin_ctrl_publish_port_defaults_to_3260](#impl_plugin_ctrl_publish_port_defaults_to_3260), stage 4. [Question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here) has this document fix it |

#### bug_plugin_node_staging_path_not_shared_with_host

| | |
|---|---|
| Where | the node manifests: `deploy/joviandss/iscsi/joviandss-csi-node.yaml:117-119`, and the same mount in the NFS and dev manifests; `pkg/node/nodeplugin.go:118-131`, `NodeStageVolume`; `pkg/node/publish.go:52-57`, `PublishVolume` |
| What happens | of the kubelet's directories, the manifests mount only `/var/lib/kubelet/pods` into the node container. They mount the host's root at `/host` as well, without passing mounts on (`deploy/joviandss/iscsi/joviandss-csi-node.yaml:111-112`). Kubernetes gives NodeStageVolume a staging path under `/var/lib/kubelet/plugins`. So NodeStageVolume makes that directory inside the container and mounts the volume there. The host and the kubelet do not see the mount. NodePublishVolume binds from the staging path without checking that it is a mount |
| Effect | a restart of the node container loses the staged mount, while the kubelet still counts the volume as staged. A publish for another pod on the same claim then fails, and NodeUnstageVolume finds nothing to unmount (`pkg/node/host.go:199-201`, `:217-224`). The plugin cannot tell which session belongs to a staging path, because the mount was its only record. Pods that already run keep their volume |
| Evidence | reading of the manifests and the code. Not run: in the lab, csi-sanity's staging path lies under the directory of the pods (kub-testing `tests/csi-sanity/`), and no cycle has staged a real volume ([gap_lab_iscsi_node_stage_with_a_real_volume](#gap_lab_iscsi_node_stage_with_a_real_volume)) |
| Assigned to | [impl_plugin_deploy_kubelet_directory_shared_with_host](#impl_plugin_deploy_kubelet_directory_shared_with_host), stage 6. Under [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount), the node manifests mount the kubelet's directory, and NodePublishVolume checks that the staging path is a mount. [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up), stage 5, makes the check of the staging path |

#### bug_plugin_node_stage_or_publish_repeated_with_other_capability_answers_ok

| | |
|---|---|
| Where | `pkg/node/publish.go:52-54`, `PublishVolume`; `pkg/node/nodeplugin.go:99-135`, `NodeStageVolume` |
| What happens | NodePublishVolume answers OK when its target path is a mount already, whatever capability and `readonly` flag it is sent. NodeStageVolume does not look at what is mounted at its staging path ([bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted)) |
| Effect | a repeated call with another capability is answered OK for a mount that does not have that capability, where the specification answers AlreadyExists. Kubernetes sends no such call, and csi-sanity sends none to this plugin |
| Evidence | code reading; the review of this document of 2026-11-29 |
| Assigned to | [impl_plugin_node_stage_finds_session_waits_for_device_and_mounts](#impl_plugin_node_stage_finds_session_waits_for_device_and_mounts) and [impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up), stage 5 ([question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)) |

#### bug_plugin_node_publish_binds_damaged_staging_mount

| | |
|---|---|
| Where | `pkg/node/publish.go:52-57`, `PublishVolume` |
| What happens | the publish binds the staging path whatever state its mount is in. Under this document it answers FailedPrecondition only to a staging path that is not a mount, and reads whether its target is read-only from `/proc/mounts` |
| Effect | a writable publish binds a staging file system that is corrupted, or turned read-only by itself, and answers OK, though the pod cannot write to it. From stage 5 on, a repeat of that publish reads `ro` on the bind, and answers AlreadyExists ([risk 25](#risks)) |
| Evidence | code reading; `review/2026-12-09-adr-0003-readiness-review-10.md`, finding 2 |
| Assigned to | not this document: left to kub-testing T26 ([question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later)). The fix looks at the staging mount before the bind and before the comparison, as the stage does |

### Security findings
[Security_findings](#security-findings)

What the iSCSI build exposes.

#### security_plugin_ctrl_iscsi_target_admits_any_initiator

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:614-619`, `PublishVolume`, the target create |
| What happens | PublishVolume makes the target with only its name and `active`. The recorded reply for a target made this way has no CHAP user and empty allow and deny lists. |
| Effect | as far as the recordings show, any initiator that reaches the appliance can log in to a published volume ([gap_jdss_rest_target_empty_allow_list_meaning](#gap_jdss_rest_target_empty_allow_list_meaning)) |
| Evidence | code reading and the recorded target replies |
| Assigned to | not this document: a separate ADR on target access, CHAP per node and one target per node, tracked as kub-testing T14 ([question 7](#7-td_plugin_target_access_per_node_later_record)) |

#### security_plugin_node_debug_log_prints_volume_capability

| | |
|---|---|
| Where | `pkg/node/nodeplugin.go:113`; `pkg/node/host.go:117-118`, the error of a failed mount; `deploy/joviandss/iscsi/joviandss-csi-node.yaml:102` |
| What happens | the node logs the whole volume capability at Debug, mount flags included. The node's manifest in `deploy/` sets the log level to Debug. The lab runs the controller at Info. When a mount fails, the answer of NodeStageVolume holds the mount library's error, with the mount arguments in it. The node logs that answer at Error, and the server's interceptor at Warn |
| Effect | a mount flag that holds a secret reaches the node's log |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_log_names_no_mount_flags](#impl_plugin_node_log_names_no_mount_flags), stage 5 |

### Terms
[Terms](#terms)

**Table 15 — Terms** · `tbl_terms`

| Term | Meaning |
|---|---|
| access mode | how a volume may be used, such as SINGLE_NODE_WRITER, SINGLE_NODE_READER_ONLY or a multi-node writer. Kubernetes asks for SINGLE_NODE_WRITER as ReadWriteOnce, and for a multi-node writer as ReadWriteMany. The controller's list of supported modes has no multi-node writer today, and the NFS build goes on accepting one ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)). |
| allow list | the list of initiators a target admits. What an empty list admits is not known ([gap_jdss_rest_target_empty_allow_list_meaning](#gap_jdss_rest_target_empty_allow_list_meaning)). |
| alpha, GA | a feature of CSI that may still change, and one that is final |
| build | the plugin's binary, image and manifests for one protocol: iSCSI or NFS. The protocol is chosen at compile time. |
| CHAP | the iSCSI login with a user name and a secret |
| CO | the container orchestrator that calls the plugin. Here it is Kubernetes and its sidecars. |
| compatibility with CSI v1.9.0 | the second thing the Problem statement asks for. It means that csi-sanity's presets pass, the end-to-end storage tests of Kubernetes pass, and a user's operation shows no issue. One csi-sanity test is left out of that, because the plugin fails it on purpose ([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)). They check each call against the rules of What "compliant" means. |
| compliant | meeting the rules of What "compliant" means. What the tests show is compatibility with CSI v1.9.0. |
| content source | the snapshot or volume a new volume is made from |
| crash | a panic that ends the controller or the node process |
| CRD | a CustomResourceDefinition, such as those of volume snapshots |
| CSI | the Container Storage Interface: the specification of the calls between a CO and a storage plugin. Here it is v1.9.0. |
| CSI ID | the ID the plugin answers for a volume or a snapshot, which the CO passes to every later call |
| CSI name | the name the CO gives in CreateVolume or CreateSnapshot |
| csi-sanity | the conformance test suite of Kubernetes CSI. Here it is csi-test v5.6.0. |
| csi-spec | a local clone of the CSI specification's repository at v1.14.0, beside this repository. It was named kub-spec until 2026-12-09 |
| cycle | one build, deploy and run of every preset on the lab, kept under its timestamp |
| default volume capability | the capability ValidateVolumeCapabilities checks where a request gives none ([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)) |
| discovery | the `iscsiadm` step that asks an address for the targets it offers |
| DNE | "does not exist", in the names of REST codes |
| earlier release | a release of the plugin from before the changes of this document. It writes today's forms. |
| end-to-end storage tests of Kubernetes | the storage tests of Kubernetes' end-to-end suite. They test a CSI driver deployed in a cluster, through its sidecars ([functional testing](https://kubernetes-csi.github.io/docs/functional-testing.html)). |
| external-attacher | the repository of Kubernetes' attacher sidecar, csi-attacher |
| gRPC | the remote procedure call protocol that CSI calls use. Its status codes are what a call answers. |
| hash form | a name made of a prefix and the SHA-256 of the CSI name: `vs_` for a volume and `ss_` for a snapshot. It cannot be turned back into the CSI name. Today's format and the new one both have it ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)). |
| hurl | the HTTP test tool whose runs recorded the appliance's replies |
| ID the plugin cannot have made | an ID in none of the forms of Table 1, such as csi-sanity's made-up IDs. An ID without a known prefix that the appliance's name rules refuse is one ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)). An ID in a legacy form is not ([question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). An ID with a known prefix and bad content behind it is not one either. It is answered InvalidArgument ([question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument)). After [question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) the forms are those of that question, and no longer those of Table 1. An ID with one of the prefixes `vp_`, `vb_`, `sp_` or `sb_` is then one the plugin cannot have made ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). A snapshot ID `<volume>@<snapshot>` is one only when a part is not a name, or when the plugin would give the two names another ID ([question 115](#115-td_plugin_ctrl_list_snapshots_lists_every_snapshot_of_the_pool)). |
| initiator | the iSCSI client of a node, known by its initiator name |
| interceptor | code of the gRPC server that every call passes through |
| intermediate snapshot | the snapshot the plugin makes of a source volume to clone it. It is named like the new volume, or `vs_` and the SHA-256 of the new volume's CSI name when that name would not fit ([question 90](#90-td_plugin_driver_clone_intermediate_snapshot_takes_hash_form_when_too_long)). |
| IQN | the iSCSI qualified name of a target or an initiator |
| jdss-rest-api-spec | the sibling repository on the appliance's REST API, with the hurl recordings of what it serves. It is read only. |
| JovianDSS 1 | the first generation of the appliance's software, the one the plugin and the lab use |
| kept alive | of a connection: left open after its request, for the next request to use |
| kub-testing | the sibling repository that holds the lab's tests, the tracker and the registry of names |
| lab | the Kubernetes cluster and the appliances that kub-testing runs the plugin on |
| later record | a separate ADR for a subject this document leaves out: target access (kub-testing T14) and panic recovery (T15). The NFS build gets a record of its own as well, which has no item in the tracker yet ([Future work: the NFS build](#future-work-the-nfs-build)) |
| later work | the work this document leaves to kub-testing's tracker: the later records, moving to `csi-lib-iscsi` (T16), mapping the REST codes (T18), fixing the connection reset (T19), reading the snapshot lists without a skip (T20) and refusing a publish to a second node (T21) |
| legacy form | a name form that the plugin reads but no code writes: `v_` for a volume and `s_` for a snapshot (Table 1, [question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). Questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) make `s_` and `v_` the forms of new snapshots and volumes |
| LUN | the logical unit of a target, here the zvol |
| multipath | several sessions from a node to one target over different addresses, used as one device |
| NAS volume, NAS snapshot | the file system and its snapshot behind an NFS volume |
| node ID | the ID NodeGetInfo answers for a node. ControllerPublishVolume gets it back. |
| node record | the entry that `iscsiadm` keeps on a node for a target and an address. A login uses it. |
| open target | a published iSCSI target that admits any initiator ([security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator)) |
| operational stage | the first thing the Problem statement asks for, as Options considered reads it: a PVC lives its whole life in a real pod on the lab, with the shipped sidecars or the ones that replace them |
| PersistentVolume | the Kubernetes object for one volume, which a PVC is bound to |
| preset | a set of csi-sanity tests that kub-testing runs together. Controller A holds the tests of volumes and publish, and controller B those of snapshots. |
| publish | ControllerPublishVolume, which makes the target and attaches the LUN. NodePublishVolume is called a node publish. |
| publish context | the map ControllerPublishVolume answers and NodeStageVolume gets: here the target's IQN, its addresses, its port and the LUN |
| PVC | a PersistentVolumeClaim, a pod's request for a volume |
| RBAC | the Kubernetes rules of what a sidecar may read and change |
| readable name | a name on JovianDSS that shows the CSI name: `v_<name>` or `s_<name>`, or the form that holds the sanitized name, `vh_` or `sh_` (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)). A volume's has at most 128 characters ([question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes)), and that of a snapshot that CreateSnapshot makes at most 113 ([question 55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)) |
| repair | the work this document decides. It fixes each call of the iSCSI build where it fails, in that call's own handler, and keeps the structure of the calls ([aopt_plugin_iscsi_repair_each_call_in_place](#aopt_plugin_iscsi_repair_each_call_in_place), [question 4](#4-td_plugin_option_repair_each_call_in_place)). It takes every finding of the Appendix except the five left to later work (questions [2](#2-td_plugin_scope_every_finding_but_later_work), [54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes), [56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) and [75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later)). |
| REST code | the code of a `RestError` that says what the failure means for the call (ADR 0002) |
| REST module | `pkg/rest`, the plugin's client of the appliance's REST API (ADR 0002) |
| sanitized name | a CSI name in which every character other than an ASCII letter, an ASCII digit, `_` and `-` is replaced by `_` |
| session | an iSCSI login from a node to a target. Through it the node sees the target's LUNs. |
| sidecar | a container that Kubernetes CSI ships beside a plugin to call it: provisioner, attacher, snapshotter, node driver registrar, livenessprobe, resizer |
| SP | the storage plugin, in the specification's words: here the JovianDSS plugin |
| stage | a group of commits in What changes, named stage 1 and so on. It is not the operational stage. Said of a node, it is the work of NodeStageVolume, which attaches and mounts a volume. |
| staging path | the node path where NodeStageVolume mounts a volume once per node |
| static volume | a PersistentVolume made by hand, whose volume handle a person types |
| status code | the code of a gRPC answer. This document writes it as Go's gRPC package names it, such as InvalidArgument. The specification writes INVALID_ARGUMENT. |
| Talos | Talos Linux, the operating system of the lab cluster's nodes. It keeps `iscsiadm` at `/usr/local/sbin/iscsiadm` |
| target | the iSCSI target on the appliance. The plugin makes one per volume at publish. |
| target path | the path of one pod where NodePublishVolume bind mounts the staged volume |
| test | one test of csi-sanity. The lifecycle tests are those that create, publish, unpublish and delete one volume. |
| today's forms, today's format | the names an earlier release writes: `vp_` and `vb_` for a volume, `sp_` and `sb_` for a snapshot, and a snapshot ID made of the snapshot's name, a `_` and the base64 of its volume's name. Questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) count the hash forms among them. [Question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) leaves the hash forms out. |
| VDS, SDS, descriptor | VDS is the volume's name on the appliance, and SDS the snapshot's. A descriptor is the plugin's object that holds a name with its forms (`pkg/driver/lunid.go`, `snapid.go`). |
| volume context | the map CreateVolume answers, passed to the later calls on the volume |
| volume handle | the volume ID a PersistentVolume holds, which the CO passes to every call on the volume |
| VolumeAttachment | the Kubernetes object that records a volume attached to a node. The attacher acts on it. |
| zvol | a ZFS volume on the appliance: the block device behind an iSCSI volume |

### What "compliant" means
[What_compliant_means](#what-compliant-means)

The tests of compatibility with CSI v1.9.0 check every call against the rules
below. That compatibility is the second goal of the Problem statement
([Options considered](#options-considered)). Some answers depart from
CSI v1.9.0 on purpose. The Decision and Consequences count them from the
lists below.

Seven answers break a MUST of the specification on purpose:

- ValidateVolumeCapabilities uses the default volume capability where a
  request gives none, and does not answer InvalidArgument
  ([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)). Where a capability gives no access mode, it checks the
  access mode SINGLE_NODE_WRITER with the capability's own access type
  ([question 89](#89-td_plugin_ctrl_validate_capability_without_mode_keeps_its_access_type)). Both are REQUIRED fields of the request.
- A repeated NodeStageVolume or NodePublishVolume that differs from what is
  mounted only in what the node does not compare: the mount flags of a
  stage, and anything but read-only for a publish, answers OK, where
  [rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists](#rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists)
  asks for AlreadyExists ([question 78](#78-td_plugin_node_repeated_stage_or_publish_with_other_capability_answers_already_exists)).
- A delete of a volume or a snapshot that an earlier release named in
  today's forms answers OK and deletes nothing, because the plugin takes its
  ID as one it cannot have made ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). The specification asks for an
  error when a delete is not completed. A ControllerUnpublishVolume of such
  a volume answers OK too, and leaves the volume attached to its target.
  The specification asks for that answer only where the volume "can be
  safely regarded as ControllerUnpublished"
  ([ControllerUnpublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerunpublishvolume)).
- On a pool that a Proxmox cluster also uses, one snapshot ID can name two
  snapshots, where the specification asks an ID to "uniquely identify this
  specific snapshot vs all other snapshots supported by this plugin"
  ([Snapshot](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createsnapshot), `snapshot_id`; [question 46](#46-td_plugin_driver_names_shared_with_proxmox_plugin_on_purpose), [question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check)).
- Outside a Kubernetes cluster, ControllerPublishVolume has no lookup of
  its nodes, and goes on with a node it has not checked
  ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)), where
  [rule_csi_publish_to_missing_node_answers_not_found](#rule_csi_publish_to_missing_node_answers_not_found) asks for NotFound. Only the
  command-line tools of `cmd/controller` run the plugin there.
- A repeated CreateVolume that finds a volume of the source it names,
  smaller than the required size, grows it and answers OK ([question 99](#99-td_plugin_ctrl_repeated_create_grows_volume_left_at_source_size)). A
  volume that a call left at its source's size gets the size its request
  asks for. A later request that asks another size of the same source is
  grown as well, where the specification says the plugin "MUST return"
  AlreadyExists to a volume "incompatible with the specified
  `capacity_range`" ([CreateVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume-errors)), and
  [rule_csi_repeated_call_answers_as_the_first](#rule_csi_repeated_call_answers_as_the_first) asks the answer of the first call. The plugin cannot tell the
  two apart.
- A volume made from a source and asked to be larger, whose mount flags
  hold `ro`, shows its pod the size of its source ([question 104](#104-td_plugin_node_read_only_mount_not_grown)). The stage
  grows no read-only mount, where the specification asks that such a
  volume, "when presented to a workload by `NodePublish` call, has both the
  requested (larger) size and contains data from the snapshot (or original
  volume)" ([CreateVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume)). A volume of SINGLE_NODE_READER_ONLY is refused
  in that case instead ([question 88](#88-td_plugin_ctrl_reader_only_volume_larger_than_source_answers_out_of_range)).

Two answers do not follow a SHOULD:

- A volume of a single-node mode is published to the target paths of every
  pod on its node that shares its claim, where the specification suggests
  FailedPrecondition to a second target path ([question 85](#85-td_plugin_node_single_node_volume_published_to_every_pod_of_its_node)).
- DeleteVolume answers FailedPrecondition to a volume that has snapshots
  ([rule_csi_delete_volume_with_snapshots_answers_failed_precondition](#rule_csi_delete_volume_with_snapshots_answers_failed_precondition)), where the specification
  says that "CSI plugins SHOULD treat volumes independent from their
  snapshots" ([DeleteVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume)).

DeleteVolume removes a volume's intermediate snapshots that have no clone
before it answers FailedPrecondition ([question 82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first)). That is not counted
as an alteration of the volume ([question 91](#91-td_plugin_ctrl_intermediate_snapshot_without_clone_removed_no_alteration)): such a snapshot serves only to
make a volume from another volume, and once no clone uses it nothing needs
it.

A publish to a second node breaks [rule_csi_publish_to_second_node_answers_failed_precondition](#rule_csi_publish_to_second_node_answers_failed_precondition) until the later record on
target access, which [question 75](#75-td_plugin_ctrl_publish_to_second_node_left_for_later) leaves it to. The plugin is built against CSI v1.9.0, and the rules paraphrase its
`spec.md`, with the specification's own words in quotation marks. They read
the same in v1.14.0, the latest release. Two of them lean on csi-sanity,
where the specification leaves a field optional or says nothing:
[rule_csi_volume_from_source_reports_its_source](#rule_csi_volume_from_source_reports_its_source) and
[rule_csi_list_snapshots_by_missing_id_answers_empty](#rule_csi_list_snapshots_by_missing_id_answers_empty).
A finding that breaks none of these rules is a fault in how the plugin runs,
which the specification does not cover. Examples are the open target, the
timeouts and the objects left on the appliance. This document fixes these
faults too, except five that it leaves for later: the open target, the
missing panic recovery, the connection reset, the paged read that can
skip a snapshot, and the format of a disk after a read error (questions
[7](#7-td_plugin_target_access_per_node_later_record), [8](#8-td_plugin_panic_recovery_later_record), [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later), [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) and [110](#110-td_plugin_node_format_left_to_mount_library_for_now)). Two more findings left for later
break a rule: the publish to a second node, as said above, and the publish
over a damaged staging mount, which breaks
[rule_csi_repeated_call_answers_as_the_first](#rule_csi_repeated_call_answers_as_the_first) until kub-testing T26 ([question 112](#112-td_plugin_node_publish_damaged_staging_mount_check_later)). The reset breaks no rule, but
it can make two csi-sanity tests fail. So compatibility waits on its fix
([Decision](#decision)).

#### rule_csi_every_call_answers_with_a_status

| | |
|---|---|
| Requirement | every call ends with a gRPC status. A call that crashes the process answers nothing. |
| Checked against | [specification, Error Scheme](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#error-scheme): "All CSI API calls defined in this spec MUST return a standard gRPC status" |

#### rule_csi_missing_or_unsupported_field_answers_invalid_argument

| | |
|---|---|
| Requirement | the plugin answers InvalidArgument to a request with a required field missing. It answers the same to a request with a field it does not support, such as an access mode it does not offer. Four calls answer otherwise: three as their own sections of the specification give, and GetCapacity as the fields of its request imply. GetCapacity answers OK with an available capacity of 0 to a capability the build does not support, since it reports "the capacity of the storage that can be used to provision volumes that satisfy ALL of the specified `volume_capabilities`" ([GetCapacity](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#getcapacity); [question 94](#94-td_plugin_ctrl_get_capacity_of_unsupported_capability_answers_zero)). ValidateVolumeCapabilities answers a capability it does not support with OK and no confirmation ([rule_csi_validate_confirms_only_supported_capabilities](#rule_csi_validate_confirms_only_supported_capabilities)). NodePublishVolume answers FailedPrecondition when it lacks its staging path ([NodePublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodepublishvolume-errors), "Staging target path not set"). The tables of NodeStageVolume and NodePublishVolume also give FailedPrecondition to "capabilities not supported by the volume" ("Exceeds capabilities"). The node calls answer FailedPrecondition to a capability that the build does not support, as those tables give, and ControllerPublishVolume answers InvalidArgument, as the Error Scheme gives ([question 84](#84-td_plugin_publish_and_node_calls_check_the_access_mode)). |
| Checked against | [specification, Error Scheme](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#error-scheme); csi-sanity's "should fail when no … is provided" tests |

#### rule_csi_error_status_message_describes_the_failure

| | |
|---|---|
| Requirement | an answer other than OK carries a message that says what went wrong |
| Checked against | [specification, Error Scheme](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#error-scheme): "The status `message` MUST contain a human readable description of error" |

#### rule_csi_call_not_completed_answers_an_error

| | |
|---|---|
| Requirement | a call that could not do its work answers a code other than OK |
| Checked against | the Errors section of every call, for instance [NodeStageVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodestagevolume-errors) |

#### rule_csi_repeated_call_answers_as_the_first

| | |
|---|---|
| Requirement | a call that succeeded and is repeated with the same arguments answers OK for the same state, and creates nothing more |
| Checked against | the idempotency of each call, for instance [NodeStageVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodestagevolume): "If the volume … is already staged … the Plugin MUST reply `0 OK`" |

#### rule_csi_stage_or_publish_repeated_with_other_capability_answers_already_exists

| | |
|---|---|
| Requirement | a NodeStageVolume or a NodePublishVolume whose path holds the volume already, with a capability that is incompatible with it or, for a publish, another `readonly` flag, answers AlreadyExists. The specification leaves to the plugin what makes a capability incompatible. For a publish it also says that "COs SHOULD NOT call `NodePublishVolume` a second time with a different `volume_capability`. If this happens, the Plugin SHOULD return `FAILED_PRECONDITION`", which its own table, AlreadyExists at the same target path, contradicts; the plugin follows the table |
| Checked against | [NodeStageVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodestagevolume-errors) and [NodePublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodepublishvolume-errors): "Volume published but is incompatible" |

#### rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists

| | |
|---|---|
| Requirement | when a snapshot of the given name exists for another source volume, CreateSnapshot answers AlreadyExists and makes nothing |
| Checked against | [CreateSnapshot Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createsnapshot-errors), "Snapshot already exists but is incompatible", 6 ALREADY_EXISTS: "a snapshot corresponding to the specified snapshot `name` already exists but is incompatible with the specified `volume_id`"; csi-sanity's "should fail when requesting to create a snapshot with already existing name and different source volume ID" |

#### rule_csi_delete_volume_with_snapshots_answers_failed_precondition

| | |
|---|---|
| Requirement | DeleteVolume of a volume that has snapshots, which the plugin does not treat as independent of it, answers FailedPrecondition and alters the volume in no way. Removing the intermediate snapshots that clones left does not alter the volume (questions [82](#82-td_plugin_ctrl_delete_volume_cleans_intermediate_snapshots_first) and [91](#91-td_plugin_ctrl_intermediate_snapshot_without_clone_removed_no_alteration)) |
| Checked against | [DeleteVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume): "the volume MUST NOT be altered in any way by the request and the operation must return the `FAILED_PRECONDITION` error code"; [DeleteVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume-errors), "Volume in use" |

#### rule_csi_delete_of_missing_object_answers_ok

| | |
|---|---|
| Requirement | DeleteVolume and DeleteSnapshot of an object that does not exist answer OK |
| Checked against | [DeleteVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume), [DeleteSnapshot](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletesnapshot) |

#### rule_csi_call_on_missing_object_answers_not_found

| | |
|---|---|
| Requirement | ValidateVolumeCapabilities, ControllerPublishVolume and CreateVolume from a source answer NotFound for a volume or source that does not exist. ControllerUnpublishVolume answers OK, as the specification recommends for a volume that can be regarded as unpublished ([question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok)). The tables of the node calls give NotFound to a volume that does not exist as well. The node sends the appliance no request, so it cannot tell a missing volume from a target it cannot reach, and answers Internal. The rule holds for the controller's calls. |
| Checked against | [CreateVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume-errors) ("Source does not exist"), [ControllerPublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume-errors), [ValidateVolumeCapabilities Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#validatevolumecapabilities-errors) |

#### rule_csi_publish_to_missing_node_answers_not_found

| | |
|---|---|
| Requirement | ControllerPublishVolume to a node that does not exist answers NotFound |
| Checked against | [ControllerPublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume-errors): "Node does not exist" |

#### rule_csi_publish_to_second_node_answers_failed_precondition

| | |
|---|---|
| Requirement | ControllerPublishVolume of a volume that is published at another node, and has no multi-node capability, answers FailedPrecondition. ControllerUnpublishVolume with a node ID unpublishes the volume from that node |
| Checked against | [ControllerPublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume-errors): "Volume published to another node"; [ControllerUnpublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerunpublishvolume), `node_id`: "If the value is set, the SP MUST unpublish the volume from the specified node" |

#### rule_csi_volume_from_source_reports_its_source

| | |
|---|---|
| Requirement | when CreateVolume makes a volume from a snapshot or a volume, the volume in its reply names that source in `content_source` |
| Checked against | the `Volume` message of [CreateVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume), where the field is optional and marks a pre-populated volume. csi-sanity requires it for a snapshot. |

#### rule_csi_validate_confirms_only_supported_capabilities

| | |
|---|---|
| Requirement | ValidateVolumeCapabilities answers `confirmed` only when every capability asked for is supported |
| Checked against | [ValidateVolumeCapabilities](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#validatevolumecapabilities) |

#### rule_csi_create_volume_capacity_range_honoured

| | |
|---|---|
| Requirement | the created volume's size lies within the capacity range asked for. The plugin answers OutOfRange to a range it cannot meet. |
| Checked against | [CreateVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume-errors): "Unsupported `capacity_range`" |

#### rule_csi_ids_within_size_limit

| | |
|---|---|
| Requirement | every string field the plugin answers is at most 128 bytes long, volume IDs and snapshot IDs included. The node ID is the one exception among the plugin's answers: it may have 256 bytes, and 128 are recommended. The values of a map, such as the publish context with its IQN, are held to the map's total of 4 KiB instead |
| Checked against | [specification, Size Limits](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#size-limits): "128 bytes \| string". No field of a volume ID or a snapshot ID overrides it. The `node_id` of [NodeGetInfo](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodegetinfo) does. |

#### rule_csi_stage_honours_the_volume_capability

| | |
|---|---|
| Requirement | the staged volume can be used as its capability says. A block volume is not formatted, and a read-only volume is not staged read-write. |
| Checked against | the `volume_capability` field of [NodeStageVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodestagevolume): "SP MUST ensure the CO can use the staged volume as described" |

#### rule_csi_unstage_undoes_stage

| | |
|---|---|
| Requirement | NodeUnstageVolume undoes what NodeStageVolume did, the session and the node record included |
| Checked against | [NodeUnstageVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodeunstagevolume): "This RPC MUST undo the work by the corresponding `NodeStageVolume`" |

#### rule_csi_unpublish_removes_what_publish_created

| | |
|---|---|
| Requirement | the plugin creates the target path, and NodeUnpublishVolume removes it |
| Checked against | [NodePublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodepublishvolume): "Creation of target_path is the responsibility of the SP"; [NodeUnpublishVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#nodeunpublishvolume): "The SP MUST delete the file or directory it created at this path" |

#### rule_csi_concurrent_calls_on_a_volume_handled

| | |
|---|---|
| Requirement | the plugin handles two calls on one volume at once gracefully, for instance by answering Aborted to the second |
| Checked against | [specification, Concurrency](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#concurrency): "The plugin SHOULD handle this as gracefully as possible. The error code `ABORTED` MAY be returned". The rule is a SHOULD of the specification, and Aborted a MAY |

#### rule_csi_list_snapshots_by_missing_id_answers_empty

| | |
|---|---|
| Requirement | ListSnapshots by the ID of a snapshot that does not exist answers an empty list. So does one whose filters match no snapshot, such as a snapshot ID and the ID of another volume |
| Checked against | csi-sanity's "should return empty when the specified snapshot id does not exist". [ListSnapshots](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#listsnapshots) says nothing about this case. |

#### rule_csi_list_snapshots_returns_every_snapshot

| | |
|---|---|
| Requirement | ListSnapshots lists every snapshot of the storage system that its filters take, whoever made it, each under an ID that the other calls read |
| Checked against | [ListSnapshots](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#listsnapshots): "The Plugin SHALL return the information about all snapshots on the storage system within the given parameters regardless of how they were created"; [Snapshot](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createsnapshot), `snapshot_id`: "This field SHALL be used by the CO in subsequent calls to refer to this snapshot" |
