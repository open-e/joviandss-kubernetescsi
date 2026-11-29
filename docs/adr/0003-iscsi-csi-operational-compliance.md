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
2026-11-29
Driver: Andrei Perepiolkin
Approver: andrei.perepiolkin
Code: commit `03fc012`, called "the current code" below; line numbers refer to it. The commits after `03fc012` change no code, only documents and the ADR tools
Implementation: the [What changes](#what-changes) section, in seven stages. It was drafted on 2026-11-29, and two open questions ask about choices of the author in it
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
16 calls that do work has its own checks and its own answers.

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
crashes on the missing name before it sends any request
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
changes what such a call must do. The plugin offers none of the alpha
features they add. Release v1.10.0 regenerates the Go code that every message
goes through. So does every release after it.

**Table 4 — CSI releases after v1.9.0** · `tbl_csi_releases`

| Release | What changes |
|---|---|
| v1.10.0 | the generated Go structs, with the protobuf update; an alpha SnapshotMetadata service |
| v1.11.0 | VolumeGroupSnapshot becomes GA, a service the plugin does not offer |
| v1.12.0 | ControllerModifyVolume becomes GA; an alpha GetSnapshot call |
| v1.13.0 | alpha volume health and snapshot topology; corrections of the text |
| v1.14.0 | an alpha ControllerGetNodeInfo call; an alpha `reason` field of ControllerUnpublishVolumeRequest |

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
([gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit)).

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
   Seven of the thirteen [CSI answers](#csi-answers) show them, and so do three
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

   The other six answers are faults of one call each, or of the paged read
   that two calls share
   ([bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source),
   [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability),
   [bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size),
   [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok),
   [bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition),
   [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot)).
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
   and a third the call that sets a volume's size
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
  What changes later adds two more calls: the read of a target's volumes
  ([impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach))
  and the call that sets a volume's size
  ([impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size)),
  and one method to the driver's interface
  ([impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool)).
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
iSCSI driver holds 32 findings, the node 17, the REST module 2 and the
deployment 3. Table 9 shows which finding is in which part. Eight findings
break no rule of CSI v1.9.0, destroy no data, and stop no step of a PVC's run
in a pod. They could move to the next record. Even so,
[question 2](#2-td_plugin_scope_every_finding_but_later_work) keeps seven of
them in. The finding that a target admits any initiator goes to a later
record ([question 7](#7-td_plugin_target_access_per_node_later_record)). The
eight findings are
[bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn](#bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn),
[bug_plugin_node_mount_check_errors_ignored](#bug_plugin_node_mount_check_errors_ignored),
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
| controller and driver, 32 findings | 23 small commits, 750 lines; 1.5 days; 1 cycle | 24 commits, 950 lines; 2.5 days; 1 cycle | 14 commits, 8 of them larger, 1,850 lines; 4 days; 2 cycles | 2,500 lines, in place of 3,200; with the NFS driver, 3,200 in place of 4,000; 12 days; 4 cycles |
| node, 17 findings | 10 commits, 500 lines; 1 day; 2 cycles, one with a real pod | the same | 6 larger commits, 700 lines; 3 days; 2 cycles | 800 lines, in place of the 1,400 of the iSCSI node, 590 of them in the two unused files; 5 days; 3 cycles |
| REST module, 2 findings | 1 or 2 commits, 60 lines, the `search` of the pool's snapshot list among them ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)); a quarter of a day; no cycle of its own | the same | the same | the same |
| deployment, 3 findings | 3 or 4 commits, the manifests and the image's `iscsiadm` wrapper; new sidecars only if the shipped ones fail ([question 19](#19-td_plugin_shipped_sidecars_kept)); half a day; 1 cycle | the same | the same | the same |
| in all | about 1,350 lines; 3 days; 4 cycles | about 1,550 lines; 4 days; 4 cycles | about 2,650 lines; 8 days; 5 cycles | about 3,400 lines for the iSCSI build; 18 days; 8 cycles |
| in all, without the eight findings that neither the operational stage nor compatibility needs | about 1,200 lines; 2.5 days; 4 cycles | about 1,400 lines; 3.5 days; 4 cycles | about 2,550 lines; 7.5 days; 5 cycles | as in all: a rewrite takes them in |

The [Decision](#decision) takes every finding but four, which it leaves for
later. At that scope, repairing each call in place costs about
1,250 lines, 3 days and 4 cycles. That figure is without the node check of
[question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) and without the new names and IDs of questions 43 to 57,
which the Decision took in afterwards.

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

**The repair makes the iSCSI build compatible with CSI v1.9.0 except for one
fault, which is left for later.** **The fault is that a request sent soon
after a slow publish can be answered "connection reset by peer".**
**ControllerPublishVolume looks its node up among the cluster's Node objects,
and answers NotFound when there is none
([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)).** **One answer departs
from CSI v1.9.0 on purpose: ValidateVolumeCapabilities uses the default volume
capability where a request gives none
([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)).**

**The repair changes `pkg/controller`, the iSCSI driver and the driver code it
shares with the NFS build, `pkg/node`, `app/joviandssplugin`, `pkg/rest` (its
request timeout, its request log line, the search of the pool's snapshot
list, the read of a target's volumes and the call that sets a volume's
size), the configuration in `pkg/common`, the manifests, `go.mod`, the image's
`iscsiadm` wrapper and the
documentation.** **The repair keeps the structure of the calls, the driver's
interface but for one new method, the gRPC server of `pkg/pluginserver`, the REST module's contract,
the CSI release, the shipped sidecars while they work, and the NFS build's own
code.** **The repair also removes the code that nothing uses and that
[Dead code](#dead-code) marks as a leftover
([question 29](#29-td_plugin_leftover_unused_code_removed)).**

**The repair takes every finding of the Appendix but four, which are left for
later: the target that admits any initiator
([security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator)), the missing
panic recovery ([crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery)), the paged read of a snapshot
list that can skip a snapshot
([bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot)), and the fix of
the connection reset ([bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request)).** **A cycle at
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
[question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)).**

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
plugin. That is how this document reads priorities 1 and 2. In this option,
each fix reaches the plugin on its own, the crash and the false success first
(priorities 1, 2). The test that a fix turns green shows it (priority 5). The
fixes come in small commits that can be reverted alone. They take the
shortest way to the operational stage, which the Problem statement asks for
after a long time without maintenance (priority 7). The REST module keeps its
contract, as in every option (priority 6). The price this document accepts is
that the fixes hold less well over time. Each handler keeps its own checks
and its own switch from REST codes to answers. So a fault of a kind fixed in
one call can come back in another. A REST code added later needs a case in
every switch that can meet it (priorities 1, 2, 3). Only review and
csi-sanity guard against this. A second price comes from questions [7](#7-td_plugin_target_access_per_node_later_record), [8](#8-td_plugin_panic_recovery_later_record), [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later) and [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later).
Until the work those questions leave is done, these faults stay. A published
target admits any initiator (priority 4). A panic still ends the process
(priority 2). A request
sent soon after a slow publish can be answered "connection reset by peer"
(priority 3). A list of more than 100 snapshots can leave one out
(priority 3). Nothing guards against them until then. They are tracked in
kub-testing as T14, T15, T19 and T20. A third price comes from questions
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
  after question 54, and are four again since question 56.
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
- [question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start): the pool's name has at most 12 characters. The plugin checks it at
  start, and fails with a longer one.
- [question 58](#58-td_plugin_example_configurations_set_idletimeout_120s): the shipped example configurations set `idletimeout` to 120 s.
- [question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source): ListVolumes reports the real source of a volume: its snapshot, or the volume it
  was cloned from.
- [question 60](#60-td_plugin_node_every_command_stops_with_its_call): the node stops every command with its call.
- [question 61](#61-td_plugin_node_unstage_finds_target_by_hash_of_volume_id): NodeUnstageVolume finds its target by the hash of the volume ID.
- [question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only): DeleteSnapshot deletes the attach clones `se_`, `shv_` and `sj_` with their
  snapshot. Any other clone keeps the snapshot, and the call answers FailedPrecondition.
- [question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib): a volume made without a size has 1 GiB.
- [question 64](#64-td_plugin_driver_repeated_clone_replaces_leftover_snapshot): a repeated clone replaces the intermediate snapshot that its first try left.
- [question 65](#65-td_docs_stages_after_first_keep_drafted_order): the stages after stage 1 keep the order of the draft.
- [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero): a volume made from a source is grown to the size asked for. No reply gives a
  volume a capacity of 0.
- [question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call): the waits for a new target and for its device last as long as their call.
- [question 68](#68-td_plugin_node_shipped_manifests_set_talos_iscsiadm_path): the shipped node manifests set `ISCSIADM_HOST_PATH` to the path on Talos.
- [question 69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only): the NFS build reads the new name format only, as the iSCSI build does.
- [question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails): DeleteSnapshot deletes the attach clones first, and fails when another clone
  keeps the snapshot.
- [question 71](#71-td_plugin_driver_no_check_for_lost_snapshot_in_paged_list): this document adds no check for a snapshot that a paged list loses.
- [question 72](#72-td_plugin_smaller_fixes_accepted_as_drafted): the twelve smaller fixes stand as the draft has them.

## What changes
[What_changes](#what-changes)

Deliver the work as one series of commits, in seven stages. Before the first
commit, run a real volume in a pod on the current code ([Testing](#testing) step 14), so
that what ADR 0002 left on the node is on record. Stage 1 makes the three
urgent fixes, and csi-sanity's node preset runs from it on. Stage 2 removes
the leftovers while their diffs still apply. Stage 3 changes the names and
the IDs. Ship its commits in one release: the lookup of a snapshot rests on
the search of the pool, and a release with only some of them strands what it
made ([risk 10](#risks)). Stages 4 and 5 repair the controller and the node,
one finding or one call to a commit. Stage 6 sets the timeouts and the
manifests. Stage 7 writes the documents.

Stages 1, 5 and 6 serve the operational stage. Stages 3 and 4 serve
compatibility with CSI v1.9.0. Stages 2 and 7 serve neither goal alone
([Options considered](#options-considered)). Make each commit build on its
own in both builds, with nothing new from `go vet`. Each item ends with what
must hold once it is done, and names the Testing step that shows it on the
lab. The unit tests of an item are written with it. Stage 1 is decided
([question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage), [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)), and [question 65](#65-td_docs_stages_after_first_keep_drafted_order) confirms the order of the stages after
it.

The code of four parts is written out under [Code segments](#code-segments):
a name from a CSI name, an ID from a request, a snapshot from its ID, and the
node of a publish.

### Stage 1: the urgent fixes
[Stage_1_the_urgent_fixes](#stage-1-the-urgent-fixes)

Three fixes that the rest waits for: a crash on every snapshot delete, a stage that answers success with nothing mounted, and the directory that stops csi-sanity's node preset.

#### impl_plugin_driver_delete_snapshot_checks_error_before_its_code

**Check the error of a snapshot delete before reading its code**
([crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error); [question 16](#16-td_plugin_delete_snapshot_crash_fix_in_first_stage)).
In `DeleteSnapshot` of the iSCSI driver (`pkg/driver/iscsi_driver.go:517-524`),
return at once when the delete returns no error. Read the code of the error
only after that. Why: a delete that succeeds returns no error, and reading
its code crashes the controller. What must hold: DeleteSnapshot of a snapshot
without clones answers OK, the snapshot is gone, and the controller keeps
running ([Testing](#testing) step 1).

#### impl_plugin_node_stage_fails_when_no_address_logs_in

**Fail NodeStageVolume when no address of the target logs in**
([bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored); questions [33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths) and [36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)).
Today `ISCSiStageVolume` (`pkg/node/iscsi_stage.go:81-122`) goes on to the
next address when the discovery, the node record or the login of one fails,
and returns success when no address is left (`:122`). Keep the error of each
address that fails. When the loop ends without a mount, return Internal with
the last command that failed and its output. Leave no path out of the
function that answers success without a mount. An `iscsiadm` that cannot be
run at all fails the same way. Why: the pod of a volume that was not staged
writes to the node's own disk. What must hold: when the discovery, the node
record or the login fails for every address, NodeStageVolume answers an
error that names the command, and the staging path holds no mount
([Testing](#testing) steps 14 and 23).

#### impl_plugin_node_publish_checks_before_it_makes_the_target_path

**Check a node publish before making its target path**
([bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path); [question 36](#36-td_plugin_node_publish_leftover_directory_fixed_in_first_stage)).
In `NodePublishVolume` (`pkg/node/nodeplugin.go:181-205`), check the volume
ID, the target path, the staging path and the capability first. Answer
InvalidArgument when one is missing. Create the target path only after that.
When the bind mount then fails, remove the path if this call created it.
Why: a failed publish leaves `…/mount/target` behind, and 22 tests of the
node preset fail on it. What must hold: a NodePublishVolume that fails leaves
no directory, and the node preset runs to its end ([Testing](#testing) step 8).

### Stage 2: the leftovers
[Stage_2_the_leftovers](#stage-2-the-leftovers)

One commit, placed here so that its diffs meet the code they were made against.

#### impl_plugin_leftover_code_removed

**Remove the code that nothing uses** (questions [29](#29-td_plugin_leftover_unused_code_removed) and [41](#41-td_docs_dead_code_list_holds_other_unused_items)).
Apply the 15 diffs of [Dead code](#dead-code) in one commit. They take out
163 lines in seven files, and every item marked *a leftover*. Leave the items
marked *used by the repair* and *for later work*. The diffs are made against
`03fc012` and are not compiled yet, so build both builds, run `go vet` and
`gofmt`, and run the unit tests before the commit. Why here: stage 1 leaves
the lines of the diffs alone, and the later stages do not. What must hold:
both builds compile, the unit tests pass, and no call answers differently.

### Stage 3: names and IDs
[Stage_3_names_and_IDs](#stage-3-names-and-ids)

The new format of names, the snapshot ID that is a name, and the one order in which an ID is read. These commits ship together.

#### impl_plugin_driver_names_in_the_proxmox_format

**Build and read names in one format**
([bug_plugin_driver_plain_name_read_back_drops_underscores](#bug_plugin_driver_plain_name_read_back_drops_underscores),
[bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit);
questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names), [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names), [48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes), [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)).
Rewrite `NewVolumeDescFromName` and `NewVolumeDescFromVDS`
(`pkg/driver/lunid.go:56-92`, `:112-150`), and `NewSnapshotDescFromName` and
`parseSDS` (`pkg/driver/snapid.go:30-61`, `:64-98`), as the segment
[A name from a CSI name](#code-segments) sets out.

To build a name: for a CSI name of letters, digits, `_` and `-`, write
`v_<name>` or `s_<name>`. For any other name, write `vh_` or `sh_`, then the
sanitized name, a `_` and the base32 of the name. Use the plugin's own
base32, `JBase32FromStr` (`pkg/common/common.go:195`), which writes its
padding as `-`. When the result has more than 128 characters for a volume,
or more than 113 for a snapshot, write `vs_` or `ss_` and the SHA-256 of the
CSI name in upper-case hexadecimal, as today.

To read a name: behind `v_` or `s_`, take the rest as the CSI name, with its
underscores. Behind `vh_` or `sh_`, decode the part after the last `_`, and
check that it sanitizes to the part before it. Behind `vs_` or `ss_`, expect
64 hexadecimal digits, and take no CSI name. Read no other prefix, and no
name of more than 128 characters. Both builds share this code, so the NFS
build writes and reads the same format ([question 69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only)).

What must hold: every CSI name of up to 128 bytes gives a name that reads
back as that CSI name, or a hash form; `vp_`, `vb_`, `sp_` and `sb_` are
read by no call ([Testing](#testing) steps 20 and 25).

#### impl_plugin_driver_snapshot_id_is_its_name

**Make a snapshot's ID its name on JovianDSS**
([bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes),
[crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty); [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)).
Build the ID in `NewSnapshotDescFromName` as the name alone. Read an ID in
`NewSnapshotDescFromCSIID` (`pkg/driver/snapid.go:118-147`) as a name,
through [impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order). A descriptor made
from an ID has no volume until
[impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool) gives it one.
Make `Name`, `SDS` and `CSIID` (`:153-172`) return a value in every case.
Where the CSI name is not known, as for a hash form, `Name` returns the name
on JovianDSS, as a volume's descriptor does already. Why: today the ID can
reach 416 characters, and the accessors panic on a descriptor without a
name. What must hold: every snapshot ID the plugin answers is the snapshot's
name; no accessor of a descriptor panics ([Testing](#testing) steps 20 and 25).

#### impl_plugin_rest_pool_snapshots_searched_by_name

**Give the REST module the search of the pool's snapshots**
(questions [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool) and [30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)). Add a call that sends `search=<name>` and
`per_page=0` to the list of a pool's snapshots, beside `GetSnapshotsEntries`
(`pkg/rest/entrielisters.go:51`). Return the entries as that call does. Add
nothing else to the module. Why: JovianDSS has no route to one snapshot by
its name, and one reply with `per_page=0` holds each match once. What must
hold: the request log line shows the `search` that was sent
([Testing](#testing) step 22).

#### impl_plugin_ctrl_snapshot_found_by_search_of_the_pool

**Find a snapshot and its volume by the snapshot's name**
(questions [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) and [53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check)). Add one function to the driver, as the
segment [A snapshot from its ID](#code-segments) sets out. The driver's
interface gains this one method, and its other methods keep their
signatures. The function sends the
search of [impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name). It keeps
the entries whose name is exactly the name asked for and whose parent is of
the build's own kind: a zvol in the iSCSI build, a NAS volume in the NFS
build. It returns the first of them with the name of its volume. Call it
from DeleteSnapshot, from ListSnapshots with a snapshot ID, and from
CreateVolume with a snapshot as its source, before each acts. When it finds
nothing, DeleteSnapshot answers OK, ListSnapshots an empty list, and
CreateVolume NotFound ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)). What must hold: each of the three calls
sends one search, and then addresses the snapshot under the volume the
search gave ([Testing](#testing) steps 2 and 25).

#### impl_plugin_ctrl_create_snapshot_checks_name_in_pool

**Refuse a snapshot name that another volume has**
([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok);
questions [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) and [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)). In `CreateSnapshot`
(`pkg/controller/controllerplugin.go:675-712`), read the source volume ID
first, then answer InvalidArgument to a missing name. Build the name on
JovianDSS and look for it with
[impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool). When a snapshot
of another volume has it, answer AlreadyExists and make nothing. When the
source volume has it, answer with that snapshot. Otherwise make the
snapshot. What must hold: [Testing](#testing) step 22.

#### impl_plugin_ctrl_ids_read_in_one_order

**Read every ID in one order**
([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument),
[bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser);
questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok), [40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument), [42](#42-td_plugin_ctrl_unpublish_without_volume_id_answers_invalid_argument) and [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)).
Give every call one function for a volume ID and one for a snapshot ID, as
the segment [An ID from a request](#code-segments) sets out. Send DeleteVolume
and the source of CreateVolume through it as well
(`pkg/controller/controllerplugin.go:373`, `:584`). The order of a call's
checks:

1. A required field that is missing answers InvalidArgument: the ID, the
   node ID of a publish, a capability, the name of a create.
   ControllerUnpublishVolume needs its volume ID and no node ID.
2. An ID whose prefix the plugin does not read is one it cannot have made.
   DeleteVolume, DeleteSnapshot and ControllerUnpublishVolume answer OK and
   log a Warn line that names the ID. ValidateVolumeCapabilities,
   ControllerPublishVolume and CreateVolume with such a source answer
   NotFound. ListSnapshots answers an empty list. CreateSnapshot answers
   InvalidArgument.
3. An ID with a prefix the plugin reads and a rest that does not fit that
   prefix, or with more than 128 bytes, answers InvalidArgument.

Send the appliance no request in the last two cases. What must hold:
[Testing](#testing) step 6.

#### impl_plugin_ctrl_clone_refused_when_its_snapshot_name_is_too_long

**Refuse a clone whose intermediate snapshot would not fit**
(questions [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form)). Before `CreateVolumeFromVolume` makes the
intermediate snapshot (`pkg/driver/iscsi_driver.go:160-162`), add up the
lengths of the pool's name, the source's name and the new volume's name.
When `<pool>/<source>@<new>` would have more than 255 characters, answer
InvalidArgument with a message that names the limit, and make nothing. No
such check is needed for CreateSnapshot: a pool name of 12 characters, a
volume name of 128 and a snapshot name of 113 give 255. What must hold: a
clone between two volumes whose names have 128 characters each answers
InvalidArgument, and leaves nothing on the appliance ([Testing](#testing) step 20).

#### impl_plugin_pool_name_checked_at_start

**Check the pool's name at start** ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)). In the setup of the
controller (`pkg/controller/controllerplugin.go:223`), refuse a `pool` of
more than 12 characters with an error that names the pool and the limit.
The setup then fails, and
[impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process) ends the process. What must
hold: [Testing](#testing) step 26.

### Stage 4: the controller
[Stage_4_the_controller](#stage-4-the-controller)

The controller's remaining crashes, then its answers, call by call.

#### impl_plugin_failed_setup_ends_the_process

**End the process when its setup fails**
([crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error),
[crash_plugin_ctrl_setup_reads_nil_config_without_config_flag](#crash_plugin_ctrl_setup_reads_nil_config_without_config_flag);
questions [12](#12-td_plugin_failed_setup_ends_process) and [35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `main` and `handleArgs`
(`app/joviandssplugin/main.go:111-126`), refuse a controller started without
`--config`, and pass on the errors of `GetPluginServer` and of `Run`. In
`SetupControllerPlugin` (`pkg/controller/controllerplugin.go:167-223`) and
in the driver's setup (`pkg/driver/iscsi_driver.go:430`), return the error
of the REST client's setup. Return an error as well when the iSCSI build
finds no `iscsi` section. Log the error once, and exit with a status other
than 0. What must hold: each of these faults ends the process with one line
that names the setting, and no start ends in the trace of a panic
([risk 11](#risks)).

#### impl_plugin_ctrl_list_snapshots_by_id_answers_the_snapshot

**Answer ListSnapshots by an ID with the snapshot, or with an empty list**
([crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot),
[bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `ListSnapshots`
(`pkg/controller/controllerplugin.go:830-870`), find the snapshot with
[impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool). Answer one
entry when it exists. Answer an empty list when it does not, and when the
request also names a source volume that is not the snapshot's own. Answer
the error of a search that fails. What must hold: [Testing](#testing) step 2.

#### impl_plugin_ctrl_list_volumes_source

**Report the real source of a listed volume**
([crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source](#crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source);
[question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source)). Rewrite the code that fills in the content source of a listed
volume (`pkg/controller/listers.go:193-216`, `:239-262`). Read the volume's
origin, `<origin volume>@<snapshot>`:

- when the snapshot's name is the listed volume's own name, report the
  volume as cloned from the origin volume;
- when the snapshot's name is one the plugin reads as a snapshot, report
  the volume as made from that snapshot, whose ID is its name;
- otherwise report no source.

Report a source only when the plugin reads the name of the origin volume
too. Build no descriptor from a read that failed. What must hold:
ListVolumes crashes on no volume. It reports a restored volume with the ID
of its snapshot, a clone with the ID of its source volume, and no volume as
cloned from itself ([Testing](#testing) step 4).

#### impl_plugin_ctrl_capabilities_checked_per_build

**Check capabilities against the build's own list**
([crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode),
[bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability),
[bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked);
questions [26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes) and [31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)). Give each build a list of the access modes
it supports, in place of the one list both share
(`pkg/controller/controllerplugin.go:80-88`). The iSCSI build's list holds
SINGLE_NODE_WRITER and SINGLE_NODE_READER_ONLY. The NFS build's list holds
those and the multi-node modes. A capability of the block type is supported
in neither build.

In CreateVolume (`:523-527`), answer InvalidArgument to a capability that is
not supported, and name it. In ValidateVolumeCapabilities (`:984-1035`),
check each capability the same way. Confirm the capabilities of the request
when all are supported. Otherwise confirm nothing, and name the first
unsupported one in the message. Where a capability has no access mode, or
the request has no capability, check the default volume capability in its
place: a mount with the access mode SINGLE_NODE_WRITER. What must hold:
[Testing](#testing) step 5.

#### impl_plugin_ctrl_create_volume_answers_source_and_size

**Answer a new volume's source and its real size**
([bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source),
[bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured),
[bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size)).
In `CreateVolume` and `createNewVolume`
(`pkg/controller/controllerplugin.go:529-561`, `:384-396`), set the content
source of the request in both replies. Choose the size in one place, and
pass it to the driver's `CreateVolume` (`pkg/driver/iscsi_driver.go:72-85`):

- a required size above the limit answers OutOfRange, and so does a limit
  below 16 MiB;
- with a range, the size is the larger of the required size and 16 MiB;
- without a required size, the size is 1 GiB, or the limit where that is
  smaller ([question 63](#63-td_plugin_ctrl_volume_without_a_size_gets_1_gib)). Name that size by a constant of its own, because the
  leftover commit removes `gib`;
- a volume made from a source starts with the size of its source. When the
  request requires more, grow the new volume to the required size
  ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero)). The REST module gains the call for it, a PUT of the volume
  with its new size ([question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)). When the grow fails, delete the volume this
  call made, and answer the error, which waits for
  [open question 74](#open-questions). When the request limits the size to
  less than the source holds, answer OutOfRange and make nothing;
- answer the size that the appliance holds for the volume, read back after
  the create, in every reply that names a volume. No reply gives a
  capacity of 0.

In `VolumeComply` (`:454`, `:458`), print the size of the existing volume
where the message names it. What must hold: no request asks the appliance
for 0 bytes, and no reply names a volume with a capacity of 0; a
CreateVolume without a capacity range makes a volume of 1 GiB; a restore
into a larger size has that size; a clone or a restore answers the content source of the
request and its real size, on a repeated call too ([Testing](#testing) step 4).

#### impl_plugin_driver_clone_retry_makes_the_clone

**Make a repeated clone succeed**
([bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists);
[question 64](#64-td_plugin_driver_repeated_clone_replaces_leftover_snapshot)). In `CreateVolumeFromVolume`
(`pkg/driver/iscsi_driver.go:160-170`), stop returning the "exists" error
when the intermediate snapshot is there already. Delete that snapshot, take
a new one under the same name, and make the clone from it. When JovianDSS
refuses to delete the snapshot that was left, return its error and make
nothing. What must hold: a CreateVolume from a volume that is sent again
after a failed first try answers OK with the clone, and the clone holds the
source's data as of that second call.

#### impl_plugin_ctrl_delete_volume_with_snapshots_answers_failed_precondition

**Answer FailedPrecondition for a volume that has snapshots**
([bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `DeleteVolume`
(`pkg/controller/controllerplugin.go:592-600`), give
ResourceBusyVolumeHasSnapshots the case that ResourceBusy has. What must
hold: DeleteVolume of a volume with a snapshot of its own answers
FailedPrecondition, whether the cleanup of intermediate snapshots succeeds
or fails.

#### impl_plugin_driver_delete_snapshot_judges_clones_by_their_form

**Delete only the attach clones of a snapshot**
([dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots);
[question 62](#62-td_plugin_driver_delete_snapshot_deletes_attach_clones_only)). In `DeleteSnapshot` of the driver
(`pkg/driver/iscsi_driver.go:517-578`), replace `IsSDS` and `IsVDS`. When
JovianDSS refuses the delete because the snapshot has clones, read the
clones and sort them. An attach clone has a name in the form `se_`, `shv_`
or `sj_` ([question 50](#50-td_plugin_driver_se_shv_sj_name_clones_made_to_attach_snapshot)). Any other clone keeps the snapshot.

Delete the attach clones first, in every case ([question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails)). When another
clone keeps the snapshot, return the busy error with the names of those
clones, which the controller answers FailedPrecondition
(`pkg/controller/controllerplugin.go:759-760`). Otherwise delete the
snapshot in the same call. An attach clone that JovianDSS refuses to delete
keeps the snapshot as well, and is named.

What must hold: a clone made by hand and a volume made from the snapshot
stay on the appliance, and DeleteSnapshot answers FailedPrecondition and
names them. An attach clone of such a snapshot is deleted even so. A
snapshot whose only clones are attach clones is deleted with them
([Testing](#testing) step 12).

#### impl_plugin_ctrl_rest_failure_answers_internal_with_its_cause

**Answer Internal with the cause where the specification names no code**
([bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer); [question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)).
In each switch of the controller (Table 3), make the default branch answer
Internal with the text of the REST error. Change the two places that differ:
the Unknown of CreateVolume (`pkg/controller/controllerplugin.go:553`), and
the "Unknown internal error" of ControllerPublishVolume (`:948`). Keep every
case a switch already has. What must hold: [Testing](#testing) step 11.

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
at one version, and do not raise its `go` line. Leave
ControllerUnpublishVolume as it is. The task brief of this change holds its
unit test cases
([`review/2026-11-28-node-check-brief.md`](../../review/2026-11-28-node-check-brief.md)).

What must hold: a publish to a node the cluster does not have answers
NotFound and sends the appliance nothing. A publish without a node ID
answers InvalidArgument. When the lookup fails, the driver is not called. A
node ID such as `Worker_1`, `a/b` or `-x` sends the API no request. With no
lookup set, the publish goes on as today ([Testing](#testing) step 7).

#### impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach

**Repair the three faults of the driver's publish**
([bug_plugin_driver_iscsi_publish_target_wait_does_not_wait](#bug_plugin_driver_iscsi_publish_target_wait_does_not_wait),
[bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn](#bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn),
[bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `PublishVolume` (`pkg/driver/iscsi_driver.go:643-682`):

- when the attach fails because the volume does not exist, delete the
  target by its IQN, the name it was made under;
- when the attach is answered busy, read the volumes of the target. The
  REST module gains that call, `GET …/targets/<target>/luns`
  ([question 30](#30-td_plugin_rest_priority_6_allows_calls_callers_need)). Go on when the volume is among them. Return the busy error
  when it is not, which ControllerPublishVolume answers FailedPrecondition
  as today (`pkg/controller/controllerplugin.go:927-929`);
- wait for the target: read it once a second while it is missing or not
  yet active, until the time of the call is up ([question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call)). A call that
  carries no deadline waits 60 seconds at most, which waits for
  [open question 73](#open-questions). Any other failure ends the wait with its own
  error.

What must hold: a publish of a volume that is attached already answers the
same context again; a publish whose attach is busy for another reason
answers an error; a publish to a volume that does not exist leaves no target
behind ([Testing](#testing) step 16).

#### impl_plugin_ctrl_publish_port_defaults_to_3260

**Send port 3260 when the configuration names none**
([bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset](#bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset);
[question 35](#35-td_plugin_five_smaller_faults_of_reviews_fixed_here)). In `ControllerPublishVolume`
(`pkg/controller/controllerplugin.go:917`), write 3260 into the publish
context when `iscsi.port` is 0. What must hold: no publish context holds
the port 0.

#### impl_plugin_ctrl_lock_per_volume_taken

**Take the controller's lock per volume**
([bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken); [question 9](#9-td_plugin_lock_per_volume_taken)). Make the map
that `lockVolume` writes to (`pkg/controller/controllerplugin.go:97`,
`:228-260`) in the setup. Take the lock in every call that changes a volume
or a snapshot of it, and release it on every path out of the call:
CreateVolume on the new volume's name, and on its source when it has one;
DeleteVolume, ControllerPublishVolume and ControllerUnpublishVolume on the
volume; CreateSnapshot on its source volume; DeleteSnapshot on the
snapshot's volume, once the search has found it. Answer Aborted when the
lock is taken. What must hold: of two calls on one volume at the same time,
one answers Aborted and the other runs alone.

### Stage 5: the node
[Stage_5_the_node](#stage-5-the-node)

The node's calls after stage 1: the checks of a request, the stage, the unstage, publish and unpublish, and the lock.

#### impl_plugin_node_requests_checked_before_any_action

**Check each node request before acting on it**
([bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated),
[crash_plugin_node_stage_reads_nil_volume_capability](#crash_plugin_node_stage_reads_nil_volume_capability),
[dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume)). In each node call
(`pkg/node/nodeplugin.go:99-232`), answer InvalidArgument when the volume
ID, a path the call needs, or the capability of a stage or a publish is
missing. In NodeStageVolume, answer InvalidArgument to a capability of the
block type as well. Run no command and make no directory before these
checks. What must hold: a NodeStageVolume without a capability, or with a
block capability, answers InvalidArgument, logs in to nothing and formats
nothing ([Testing](#testing) steps 8 and 9).

#### impl_plugin_node_stage_finds_session_waits_for_device_and_mounts

**Carry a stage on to its mount, with or without an earlier session**
([bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted),
[bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login)). In
`ISCSiStageVolume` (`pkg/node/iscsi_stage.go:101-122`), keep the node record
and go on when the login is refused because a session exists. Wait for the
device path, looking once a second with the check of `waitForPathToExist`
(`pkg/node/host.go:54`), until the time of the call is up ([question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call)). A
call that carries no deadline waits 60 seconds at most, which is part of
[open question 73](#open-questions). Answer the error of the call's context when the
device has not appeared by then. When the
staging path is a mount already, answer success. Otherwise format where
that is needed, and mount. What must hold: NodeStageVolume answers success
only when the staging path is a mount, and a second stage after a first
that succeeded leaves one session and one mount ([Testing](#testing) step 15).

#### impl_plugin_node_stage_mounts_reader_only_volume_read_only

**Stage a reader-only volume read-only**
([bug_plugin_node_reader_only_volume_staged_read_write](#bug_plugin_node_reader_only_volume_staged_read_write)). In
`FormatMountVolume` (`pkg/node/host.go:90-125`), for the access mode
SINGLE_NODE_READER_ONLY, add `ro` to the mount options, and mount without
formatting or repairing. When the device holds no file system, answer
FailedPrecondition and say so. What must hold: a reader-only volume is
never formatted, and its staging mount is read-only.

#### impl_plugin_node_unstage_logs_out

**Log out of the target at unstage**
([bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout); [question 61](#61-td_plugin_node_unstage_finds_target_by_hash_of_volume_id)). After the unmount in
NodeUnstageVolume (`pkg/node/nodeplugin.go:156`, `pkg/node/stage.go:50-67`),
take the SHA-256 of the volume ID in lower-case hexadecimal, as the driver
does when it names the target (`pkg/driver/iscsi_driver.go:607`). Put that
hash into one function that the driver and the node share. List the node's
sessions with `iscsiadm -m session`, and its node records with
`iscsiadm -m node`. For each target whose name ends with `:` and the hash,
log out and delete the node record, portal by portal. Take an answer of no
sessions, or of no records, as an empty list. What must hold: once a volume
is unstaged, the node holds no session to its target and no node record of
it, and an unstage of a volume that is not staged answers OK
([Testing](#testing) step 14).

#### impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up

**Check mounts and clean up in publish and unpublish**
([bug_plugin_node_unpublish_leaves_target_path](#bug_plugin_node_unpublish_leaves_target_path),
[bug_plugin_node_mount_check_errors_ignored](#bug_plugin_node_mount_check_errors_ignored),
[bug_plugin_node_errors_not_grpc_status](#bug_plugin_node_errors_not_grpc_status); [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)). In
`PublishVolume` (`pkg/node/publish.go:52`), answer Internal when the mount
check of the target path fails for a reason other than a missing path.
Answer FailedPrecondition when the staging path is not a mount, and bind
nothing. In `UnpublishVolume` (`:60-75`) and `UmountVolume`
(`pkg/node/host.go:217-220`), answer Internal on such a failed mount check
and on a failed unmount. Remove the target path after the unmount. What
must hold: after NodeUnpublishVolume the target path does not exist; a
publish with nothing staged binds nothing; no node call returns an error
without a gRPC status ([Testing](#testing) steps 8 and 24).

#### impl_plugin_node_expand_unimplemented_and_capabilities_listed

**Answer Unimplemented to NodeExpandVolume, and advertise only what the
node does** ([bug_plugin_node_expand_volume_answers_success_without_expanding](#bug_plugin_node_expand_volume_answers_success_without_expanding),
[bug_plugin_node_capabilities_list_unknown](#bug_plugin_node_capabilities_list_unknown)). In `NodeExpandVolume`
(`pkg/node/nodeplugin.go:69-74`), answer Unimplemented. Take UNKNOWN out of
the list of capabilities (`:37`). What must hold: NodeGetCapabilities lists
STAGE_UNSTAGE_VOLUME alone, and no CO is told that a file system grew.

#### impl_plugin_node_commands_bound_by_their_call

**Stop the node's commands with their call**
([bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline); [question 60](#60-td_plugin_node_every_command_stops_with_its_call)). Run every
`iscsiadm` command with `exec.CommandContext` and the context of its call
(`pkg/node/iscsi_stage.go:85-114`). Give `SafeFormatAndMount`
(`pkg/node/host.go:92-95`) a command runner whose commands carry that
context, so that the format and the mount end with the call as well. When
the context ends first, answer its error, DeadlineExceeded or Canceled, and
release the volume's lock. What must hold: when a call's time is up, no
command of it is left running, and a retry runs alone
([Testing](#testing) step 27).

#### impl_plugin_node_lock_per_volume_taken

**Take a lock per volume on the node**
([bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock); [question 9](#9-td_plugin_lock_per_volume_taken)). In NodeStageVolume,
NodeUnstageVolume, NodePublishVolume and NodeUnpublishVolume, take a lock on
the volume ID before any action, and release it on every path out of the
call. Answer Aborted when the lock is taken. What must hold: a second
NodeStageVolume sent while the first runs answers Aborted, and the first
ends with one session and one mount ([Testing](#testing) step 15).

#### impl_plugin_node_log_names_no_mount_flags

**Keep the volume capability out of the node's log**
([security_plugin_node_debug_log_prints_volume_capability](#security_plugin_node_debug_log_prints_volume_capability)). In
NodeStageVolume (`pkg/node/nodeplugin.go:113`), log the access mode and the
type of the capability, as the controller does
(`pkg/controller/controllerplugin.go:881-885`). Set the log level of the
node manifests to Info
(`deploy/joviandss/iscsi/joviandss-csi-node.yaml:102`, and the NFS and dev
manifests). What must hold: no mount flag reaches the node's log at any
level.

### Stage 6: time and deployment
[Stage_6_time_and_deployment](#stage-6-time-and-deployment)

The timeouts, the request log line that the Debug cycle needs, and the manifests.

#### impl_plugin_rest_idletimeout_defaults_to_120s

**Give `idletimeout` a default of 120 s, and set it in the examples**
([bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete);
questions [11](#11-td_plugin_timeouts_config_key_and_sidecar_flags) and [58](#58-td_plugin_example_configurations_set_idletimeout_120s)). Where the REST client takes its timeout
(`pkg/rest/rproxy.go:223`), use 120 s when the key is not set, and keep a
value that is set. Set `idletimeout: 120s` in `deploy/cfg/cfg.yaml` and
`deploy/dev/cfg.yaml`. What must hold: a controller whose configuration has
no `idletimeout` serves its requests, and a volume delete in a large pool
ends in success ([Testing](#testing) step 19).

#### impl_plugin_deploy_sidecar_timeouts_set

**Set the sidecars' timeouts**
([bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete);
[question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)). Add `--timeout=60s` to the attacher and `--timeout=150s` to the
provisioner (`deploy/joviandss/iscsi/joviandss-csi-controller.yaml:146-175`),
in the controller manifests of both builds and of `deploy/dev`. What must
hold: [Testing](#testing) step 16.

#### impl_plugin_rest_request_log_line_shows_duration_port_and_reuse

**Show each request's duration, local port and reuse in its log line**
([question 17](#17-td_lab_debug_cycle_allowed)). In the request log line of the REST module
(`pkg/rest/rproxy.go:111`), add how long the request took, the local port
of its connection, and whether the connection was reused. Keep the query
string in the path. Keep the line at Debug. Why: the cycle at Debug records
the cause of the connection reset with it, for the later fix
([bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request)). What
must hold: [Testing](#testing) steps 13 and 22.

#### impl_plugin_deploy_kubelet_directory_shared_with_host

**Mount the kubelet's directory into the node container**
([bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host); [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)). In
the node manifests, mount `/var/lib/kubelet` with
`mountPropagation: Bidirectional`, in place of `/var/lib/kubelet/pods`
(`deploy/joviandss/iscsi/joviandss-csi-node.yaml:117-119`, `:150-153`, and
the NFS and dev manifests). The check of the staging path at publish is in
[impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up](#impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up).
What must hold: [Testing](#testing) step 24.

#### impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths

**Find the host's `iscsiadm`**
([bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path); [question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths)).
In the wrapper (`deploy/container/scripts/iscsiadm:3-4`), drop the default
of `ISCSIADM_HOST_PATH`. When the variable is set, run that path. When it
is not, try `/usr/sbin/iscsiadm`, `/sbin/iscsiadm` and
`/usr/local/sbin/iscsiadm` in turn, and run the first that the host has.
The last is the path on Talos. Test a path under `/host` for the `chroot`
strategy, and in the namespace of `iscsid` for `nsenter`. When the host has
none of them, print the paths that were tried and exit with a failure. In
the node manifests, set the variable of the node container to
`/usr/local/sbin/iscsiadm`, the path on Talos ([question 68](#68-td_plugin_node_shipped_manifests_set_talos_iscsiadm_path)), with a comment
that says what it is for. What must hold:
[Testing](#testing) step 23.

#### impl_plugin_deploy_examples_ask_for_single_node_access

**Make the examples of the iSCSI build ask for ReadWriteOnce**
([question 38](#38-td_plugin_dev_example_claim_changed_to_read_write_once), [risk 7](#risks)). Change `deploy/example/nginx-pvc.yaml:7` and
`deploy/dev/nginx-pvc.yaml:7` to ReadWriteOnce. Leave
`deploy/example/nfs/nginx-pvc.yaml` as it is. Why:
[impl_plugin_ctrl_capabilities_checked_per_build](#impl_plugin_ctrl_capabilities_checked_per_build) has the iSCSI build
refuse a claim for ReadWriteMany. What must hold: each example of the iSCSI
build is provisioned as shipped.

### Stage 7: documents
[Stage_7_documents](#stage-7-documents)

What a user has to read before and after the upgrade.

#### impl_docs_guides_changelog_and_upgrade_notes

**Write what a user has to know** (Table 7, Docs). Rewrite
`docs/volume-and-snapshot-naming.md` for the new names and for the snapshot
ID. In `docs/configuration.md` and `docs/configuration-nfs.md`, give the
default of `idletimeout`, set the example to 120 s, give the limit of the
pool's name, and bring the section on the sidecars' timeouts in line with
the manifests. In the install guides, name `ISCSIADM_HOST_PATH`. In
`docs/architecture/04-request-flows.md`, replace the sentence that
`node_id` is ignored: a publish looks its node up, and an unpublish still
ignores it. In
`CHANGELOG.md`, list every answer that changes ([risk 2](#risks)), the new
names and IDs ([risk 10](#risks)), the start that fails
(risks 11 and 17), and the publish that needs the Kubernetes API
([risk 16](#risks)). Add upgrade notes to the install guides: the release
no longer serves the volumes and snapshots that an earlier one named
`vp_`, `vb_`, `sp_` or `sb_`, and they stay on the appliance until someone
removes them there ([risk 15](#risks)); a node is drained, or its pods are
restarted, when the node plugin is upgraded ([risk 13](#risks)). What must
hold: every risk whose guard is a document finds its text there.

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
- **The plugin would be compatible with CSI v1.9.0, except for one fault
  this document leaves unfixed and one answer it gives on purpose.**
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
    ([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)).
- **Each fix would stand alone.** Each would be a commit of its own that can
  be reverted without the others. The new names and IDs are the exception.
  The lookup of [question 49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name) rests on the search of [question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), and a revert
  strands what was made since ([risk 10](#risks)).
- **The calls would keep their structure.** The Decision says what that
  costs.
- **The NFS build would answer differently** where it shares the controller's
  switches and the node's handlers (`pkg/node/nodeplugin.go`). It shares the
  code that names a volume as well. So its new volumes would take the new
  names, and its volumes that an earlier release named `vp_` or `vb_`
  would no longer be served
  (questions [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names), [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only)).
- **Four findings would remain until the work that fixes them is done.**
  The Decision names the four.
- **The plugin would not start with a pool whose name has more than 12
  characters** ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start), [risk 17](#risks)).
- **A publish would need the Kubernetes API.** ControllerPublishVolume
  would ask it for the node before it asks the appliance, and the plugin
  would gain the Kubernetes client libraries
  ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes), [risk 16](#risks)).
- **The node would find `iscsiadm` on the common distributions, not on Talos
  alone.** Where it finds none, NodeStageVolume would fail and say so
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
  snapshot would have too long a name would be refused with InvalidArgument
  ([question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused)).
- **A sidecar would still not be able to tell a fault that a retry cures
  from one that needs an operator.** That would last until REST codes are
  mapped by kind of failure ([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal),
  kub-testing T18).
- **Code that no call reaches today would be put to use where a fix
  needs it** ([Dead code](#dead-code)). The leftovers would be removed
  ([question 29](#29-td_plugin_leftover_unused_code_removed)). The code kept for a later record would stay.

Confidence is high for the controller. csi-sanity shows its faults, and
would show them fixed. It is lower for the new names and IDs (questions 43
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
it shares with the iSCSI build. Those names stay on the appliance, and the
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
decision brings risks 1, 2, 4, 7, 9, 10, 11, 12, 13, 14, 15, 16, 17 and 18. Risk 3 comes only if the
shipped sidecars fail on the lab. This document does not bring risks 5, 6
and 8.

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
   too long a name would get InvalidArgument, where it got Internal
   ([question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused)).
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
    moment would both pass the check, because each volume has its own lock.
    Kubernetes does not send such a pair. After one, a call with that ID
    would act on one of the two snapshots
    ([question 53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check)). DeleteSnapshot, ListSnapshots by a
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
    ListVolumes and ListSnapshots would show the Proxmox cluster's volumes
    and snapshots that are named in the forms the plugin reads. A DeleteVolume or a DeleteSnapshot with the ID of one of
    them would delete it. CreateSnapshot would answer AlreadyExists to a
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
    chance. Guard: none in the code.
15. **Volumes and snapshots of an earlier release that stop working**
    (questions [51](#51-td_plugin_driver_todays_name_forms_no_longer_read) and [52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). After the upgrade the plugin would
    read the new format only. Kubernetes still holds the ID of every volume
    and snapshot that an earlier release made. Those named `vp_`, `vb_`,
    `sp_` or `sb_` would no longer be served. A volume in the hash form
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
    nothing else in the code. The changelog and the upgrade notes say that
    the release no longer serves these volumes and snapshots, and that
    they stay on the appliance until someone removes them there.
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
    example and of the lab, `Pool-0`, has 6 characters. Guard: the error
    that ends the process names the pool and the limit, and the change is
    in the changelog.
18. **A format that is cut short**
    ([question 60](#60-td_plugin_node_every_command_stops_with_its_call)). The node would stop the format of a new volume when the
    time of its NodeStageVolume is up. Before, a format ran to its end,
    whatever the call's deadline. A format that is cut short can leave a
    file system half made, and the next stage then meets what the cut
    left. Guard: none in the code. The CO sets the deadline of the call.

## Affected systems and files
[Affected_systems_and_files](#affected-systems-and-files)

**Table 7 — Affected systems** · `tbl_systems_affected`

| System | Effect of this document | Where |
|---|---|---|
| Controller | crashes, answers; CreateSnapshot checks its name against the snapshots of the other volumes ([bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok)); Internal, with the cause, for a REST failure the specification names no code for ([question 18](#18-td_plugin_ctrl_rest_failure_without_spec_code_answers_internal)); the mapping of such failures by kind left for later (T18); a list of supported access modes for each build ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)); the lookup of a publish's node among the cluster's Node objects, with the Kubernetes client libraries as new dependencies ([question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes)); the check of the pool's name at start ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)) | `pkg/controller`, `app/joviandssplugin`, `go.mod` |
| iSCSI driver | crashes, clones, publish, the form of a snapshot ID (questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)), the names new volumes and snapshots get (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)), today's forms no longer read ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)), how plain names are read back, which clones DeleteSnapshot deletes | `pkg/driver`, the iSCSI driver and the helpers it shares with NFS |
| Node, iSCSI | stage, unstage, publish, the checks of requests | `pkg/node` |
| REST module | a default of 120 s for the request timeout `idletimeout` ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)); the request log line, showing each request's duration, its local port and whether its connection was reused ([question 17](#17-td_lab_debug_cycle_allowed)); the `search` of the pool's snapshot list ([question 28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool)); the read of a target's volumes, which a publish needs when its attach is answered busy ([impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach)); the call that sets a volume's size, for a volume that is made from a source and asked to be larger ([impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size)) | `pkg/rest/rproxy.go`, `pkg/rest/entrielisters.go`, `pkg/common` |
| Manifests | the node's log level, the examples, `idletimeout: 120s` in the example configurations ([question 58](#58-td_plugin_example_configurations_set_idletimeout_120s)), a `--timeout` of 60 s for the attacher and of 150 s for the provisioner; the sidecars themselves only if the shipped ones fail on the lab ([question 19](#19-td_plugin_shipped_sidecars_kept)); the path of the host's `iscsiadm` as a variable of the node manifests, and a wrapper in the image that tries the usual paths when the variable is not set ([question 33](#33-td_plugin_node_iscsiadm_path_variable_in_manifest_else_usual_paths)); the kubelet's directory mounted into the node container, with its mounts passed on to the host ([question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount)) | `deploy/`, `deploy/container/scripts/iscsiadm` |
| Docs | install guides, upgrade notes, changelog; in the configuration guide, the section on the sidecars' timeouts, which exists and has to follow the manifests once they set the flags, and the default of `idletimeout`, and the limit of the pool's name ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)); the form of a snapshot ID (questions [24](#24-td_plugin_driver_snapshot_id_within_128_bytes) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name)) and the names of new volumes and snapshots (questions [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names)); that the volumes and snapshots an earlier release named in today's forms are no longer served ([question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read)) | `docs/`, `docs/configuration.md`, `docs/volume-and-snapshot-naming.md`, `CHANGELOG.md` |
| Lab | beside csi-sanity, a test with a real volume and the end-to-end storage tests of Kubernetes | kub-testing |
| Unused code | the leftovers of [Dead code](#dead-code) removed in a commit of their own ([question 29](#29-td_plugin_leftover_unused_code_removed)) | `pkg/controller`, `pkg/driver`, `pkg/pluginserver`, `app/joviandssplugin` |
| Not affected | the appliance's API and the names of the objects that exist on it; the NFS driver and the NFS node code, except the code they share with the iSCSI build ([question 13](#13-td_plugin_shared_code_changes_both_builds)); panic recovery in the gRPC server and which initiators a target admits, both left to later records (questions [8](#8-td_plugin_panic_recovery_later_record) and [7](#7-td_plugin_target_access_per_node_later_record)) | |

**Table 8 — Files that change** · `tbl_files_changed`

| File | Change | Stage |
|---|---|---|
| `pkg/driver/iscsi_driver.go` | the error of a snapshot delete; the leftovers; the length check of a clone; the retried clone, the clones of a snapshot and the publish | 1, 2, 3, 4 |
| `pkg/driver/lunid.go`, `pkg/driver/snapid.go` | the leftovers; [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format), [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name) | 2, 3 |
| `pkg/driver/targetid.go`, `pkg/pluginserver/pluginserver.go` | [impl_plugin_leftover_code_removed](#impl_plugin_leftover_code_removed) | 2 |
| `pkg/driver/common.go`, `pkg/driver/nfs_driver.go` | [impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool) | 3 |
| `pkg/rest/entrielisters.go` | [impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name) | 3 |
| `pkg/rest/targets.go` | the read of a target's volumes, for [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach) | 4 |
| `pkg/rest/storageapi.go` | the call that sets a volume's size, for [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size) | 4 |
| `pkg/rest/rproxy.go` | [impl_plugin_rest_idletimeout_defaults_to_120s](#impl_plugin_rest_idletimeout_defaults_to_120s), [impl_plugin_rest_request_log_line_shows_duration_port_and_reuse](#impl_plugin_rest_request_log_line_shows_duration_port_and_reuse) | 6 |
| `pkg/controller/controllerplugin.go` | the leftovers; the IDs, the name check of CreateSnapshot and the pool's name; every item of stage 4 but the lookup of a node's own file | 2, 3, 4 |
| `pkg/controller/listers.go` | [impl_plugin_ctrl_list_volumes_source](#impl_plugin_ctrl_list_volumes_source) | 4 |
| `pkg/controller/nodes.go` (new), `go.mod`, `go.sum` | [impl_plugin_ctrl_publish_looks_its_node_up](#impl_plugin_ctrl_publish_looks_its_node_up) | 4 |
| `app/joviandssplugin/main.go` | the leftovers; [impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process) | 2, 4 |
| `pkg/node/nodeplugin.go` | [impl_plugin_node_publish_checks_before_it_makes_the_target_path](#impl_plugin_node_publish_checks_before_it_makes_the_target_path); the checks of a request, NodeExpandVolume, the capabilities, the lock and the log | 1, 5 |
| `pkg/node/iscsi_stage.go` | [impl_plugin_node_stage_fails_when_no_address_logs_in](#impl_plugin_node_stage_fails_when_no_address_logs_in); the earlier session, the wait for the device and the commands | 1, 5 |
| `pkg/node/host.go`, `pkg/node/publish.go`, `pkg/node/stage.go` | the read-only stage, the mount checks, the unpublish and the unstage | 5 |
| `deploy/joviandss/iscsi/joviandss-csi-controller.yaml`, `deploy/joviandss/nfs/joviandss-csi-controller.yaml`, `deploy/dev/controller.yaml` | [impl_plugin_deploy_sidecar_timeouts_set](#impl_plugin_deploy_sidecar_timeouts_set) | 6 |
| `deploy/joviandss/iscsi/joviandss-csi-node.yaml`, `deploy/joviandss/nfs/joviandss-csi-node.yaml`, `deploy/dev/node.yaml` | the log level; the kubelet's directory and the variable for `iscsiadm` | 5, 6 |
| `deploy/container/scripts/iscsiadm` | [impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths](#impl_plugin_deploy_iscsiadm_found_by_variable_or_usual_paths) | 6 |
| `deploy/cfg/cfg.yaml`, `deploy/dev/cfg.yaml` | `idletimeout: 120s` | 6 |
| `deploy/example/nginx-pvc.yaml`, `deploy/dev/nginx-pvc.yaml` | [impl_plugin_deploy_examples_ask_for_single_node_access](#impl_plugin_deploy_examples_ask_for_single_node_access) | 6 |
| `docs/volume-and-snapshot-naming.md`, `docs/configuration.md`, `docs/configuration-nfs.md`, the install guides, `CHANGELOG.md` | [impl_docs_guides_changelog_and_upgrade_notes](#impl_docs_guides_changelog_and_upgrade_notes) | 7 |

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
   an empty list. When the appliance cannot be read, it answers an error and
   does not crash.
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
   no volume as cloned from itself ([question 59](#59-td_plugin_ctrl_list_volumes_reports_real_source)). A volume made from a source
   with a larger size asked for has that size, and no reply gives a
   capacity of 0 ([question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero)).
5. **Capabilities to validate**
   ([bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability)).
   ValidateVolumeCapabilities confirms the supported capabilities asked for,
   and no others. An unsupported capability gets no confirmation and a
   message that names it. In the iSCSI build, a multi-node writer is such a
   capability. CreateVolume refuses the same capability
   ([bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked)).
   The NFS build confirms a multi-node writer and provisions a claim for it
   ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)). The lab cannot run that case yet.
   A capability without an access mode is checked as the default volume
   capability, and the controller keeps running
   ([crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode),
   [question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)).
   A request without capabilities is checked the same way and is not
   refused. csi-sanity's test of that request expects InvalidArgument and
   fails.
6. **An ID the plugin cannot have made**
   ([bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument),
   [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser),
   questions [5](#5-td_plugin_ctrl_delete_volume_unknown_id_answers_ok), [21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) and [27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). To a made-up ID such as `fake-vol-id`:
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
   the last part of `sh_a_1` does not decode. The
   controller keeps running on both. An ID with a prefix that the plugin no longer reads, such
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
   capability is answered InvalidArgument and creates nothing. After a
   failed node publish and after NodeUnpublishVolume, the target path does
   not exist. The node preset runs and leaves no directory behind.
9. **A block capability at stage**
   ([dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume)).
   NodeStageVolume refuses it before any device is formatted.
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
    the call answers FailedPrecondition ([question 70](#70-td_plugin_driver_delete_snapshot_deletes_attach_clones_then_fails)).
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
    stage's discovery command is answered without an error, and its answer is
    recorded. After NodeStageVolume, the staging path is a mount of the LUN's
    device. Once the pod is gone and the volume is unstaged, the node holds
    no session to the target and no node record of it. When the node cannot
    log in to any address of the target, NodeStageVolume fails and nothing is
    mounted.
15. **A stage sent twice**
    ([bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted),
    [bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock)).
    A second NodeStageVolume sent while the first runs is answered Aborted
    ([question 9](#9-td_plugin_lock_per_volume_taken)). One sent after the first succeeded answers success. Both
    cases end with one session and one mount. No call answers success with
    nothing mounted.
16. **A publish under the attacher's timeout**
    ([bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete)).
    A PVC is attached on its first ControllerPublishVolume, or on a retry that
    ends with one target and one LUN on the appliance.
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
    ([bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete)).
    DeleteVolume ends in success, not in a timeout. If the lab cannot bring
    the case about, the case is recorded as such.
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
    JovianDSS have 128 characters each answers InvalidArgument, because the full name of
    its intermediate snapshot would pass the limit
    ([question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused)). On the current code the first name has 211
    characters on JovianDSS and its ID has 384, and JovianDSS refuses it
    ([gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit)).
21. **The end-to-end storage tests of Kubernetes**
    ([gap_lab_kubernetes_end_to_end_storage_tests](#gap_lab_kubernetes_end_to_end_storage_tests), [question 15](#15-td_lab_compatibility_shown_by_sanity_e2e_and_operation)). The suite passes against the
    iSCSI build deployed on the lab cluster with the shipped sidecars. A test
    that fails is traced to a fault this document fixes, or to one it leaves
    for later.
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
    cycle at that level.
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
    claim on that node then starts, and NodeUnstageVolume later unmounts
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
    A snapshot made before the change in the form `sp_` or `sb_` is no
    longer listed. A call with the ID of such a volume or snapshot is
    answered as one with a made-up ID. DeleteVolume of
    `vp_<name>` answers OK, and that volume is still on the appliance
    ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). A volume that an earlier release named `vs_` is still
    listed, published and deleted.
26. **A pool name that is too long**
    ([question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start)). A controller whose configuration names a pool
    of 13 characters ends at start with an error that names the pool and
    the limit of 12 characters. With the lab's pool, `Pool-0`, the
    controller starts as before.
27. **A stage whose time runs out**
    ([bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline),
    [question 60](#60-td_plugin_node_every_command_stops_with_its_call)). A NodeStageVolume whose deadline passes while it logs in
    answers DeadlineExceeded, and no `iscsiadm` of that call is left
    running. The same stage sent again ends with one session and one
    mount.

Two things outside these steps show whether the plugin works in a user's
operation: the user's sign-off after using the plugin, and an ongoing check
after release
([question 22](#22-td_lab_user_operation_shown_by_sign_off_and_check_after_release)).

What these steps cannot reach: a node whose initiator name changes, a
failover of the appliance during a call, a host that is not Talos, and the
NFS build. The later record
on target access deals with a changed initiator name. No cycle of
kub-testing can run the NFS build yet (TOOL10). When a step closes a gap and
shows a fault, the gap becomes a finding, and this document's work fixes it
([question 2](#2-td_plugin_scope_every_finding_but_later_work)). A gap that a
step closes without a fault is only recorded. The findings without a step
have no case that only the lab can show. The unit tests of their
implementation items cover them.

## Tactical concerns
[Tactical_concerns](#tactical-concerns)

### Open questions
[Open_questions](#open-questions)

- **73. How long should a call wait for a target or a device when it carries
  no deadline?** Under [question 67](#67-td_plugin_waits_for_target_and_device_last_as_long_as_the_call) both waits last until the time of their call
  is up. A call from a sidecar or from the kubelet carries a deadline.
  csi-sanity and the plugin's command line tools send calls without one, and
  such a call would wait for ever. The draft lets it wait 60 seconds, the
  timeout that the manifests give the attacher ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)). The question is
  open for one reason:
  - The answer to question 67 speaks of the timeout of the request, and
    such a call has none.

  The choices:
  - let it wait 60 seconds at most, as drafted: a call without a deadline
    fails after a minute;
  - set no limit: a call without a deadline waits until its sender gives
    up, and a csi-sanity test of a target that never comes up does not end.

- **74. What should CreateVolume do with a new volume that it cannot
  grow?** Under [question 66](#66-td_plugin_ctrl_clone_grown_to_requested_size_and_no_capacity_of_zero) a volume made from a source is grown to the size
  asked for. The grow is a second request, sent when the new volume exists
  already. The draft deletes that volume when the grow fails, and answers
  the error. The question is open for one reason:
  - The answer to question 66 says to grow the volume, and not what follows
    when that fails.

  The choices:
  - delete the new volume and answer the error, as drafted: a call that
    fails leaves nothing behind, and a retry starts from nothing;
  - keep the new volume and answer the error: a retry finds a volume
    smaller than asked for, and has to grow that one.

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
This document fixes every finding of the Appendix but four. Questions [7](#7-td_plugin_target_access_per_node_later_record), [8](#8-td_plugin_panic_recovery_later_record), [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later) and [20](#20-td_plugin_ctrl_publish_node_not_checked) leave those four for later. [Question 54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) later takes the node check of question 20 in, so three are left. [Question 56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding) later counts the paged read of [question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) as a finding left for later, so four are left again.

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
the user. The author counts the REST client's setup error among them, because ADR 0002 leaves it to this document to make the start fail on that error.

**References**
[crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error); [ADR 0002, Relationship to other designs](0002-api-v4-compliance-jdss1.md#relationship-to-other-designs)

Code: `app/joviandssplugin/main.go:124-126`; `pkg/controller/controllerplugin.go:182-200`, `:221`; `pkg/driver/iscsi_driver.go:430`

#### 13 `td_plugin_shared_code_changes_both_builds`

**Question**
Does the NFS build stay as it is when the code both builds share changes? The choices:

- change both builds where the code is shared;
- change the iSCSI build only.

**Decision**
Both builds change where they share code. Elsewhere the NFS paths stay as they are.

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
[How the controller reads REST errors](#how-the-controller-reads-rest-errors); [bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer)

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
The prefixes `v_` and `s_` are legacy forms of the plugin's own. The plugin reads them and never writes them, and Table 1 lists them. A call on an ID in such a form asks the appliance, as today. If the volume or snapshot does not exist there, the call answers as [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects) answers a missing object. A descriptor in the form `s_` holds an empty name, as one in the hash form does. [Question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) later makes `s_<name>` the form of a new snapshot, with its name behind the prefix. [Question 44](#44-td_plugin_driver_new_volumes_take_proxmox_plugin_names) does the same for `v_<name>` and a new volume. The fix of [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty) therefore covers it too. [Question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument) later answers InvalidArgument to an ID with nothing behind such a prefix.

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

The plugin's names hold only letters, digits, `_` and `-`. `search` treats none of them as special. The plugin already reads the same list at `pools/<pool>/volumes/snapshots`. The recordings show that this path takes the same `search`. The REST module gains that one parameter.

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
the user, twice. The first answer chose the fix and the default. The author then put three readings of it: the default for a missing access mode only, the default also for a request with no capabilities, and InvalidArgument for both. The choices named the csi-sanity test that fails and the fields the specification requires. The user took the second reading. The author reads the default capability as a single node writer, the first mode of the build's list.

**References**
[crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode), [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument), [question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects), [Testing](#testing) step 5; the specification's [Error Scheme](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#error-scheme), "Missing required field", and the `volume_capabilities` of `ValidateVolumeCapabilitiesRequest`, "This field is REQUIRED"; [Risks](#risks), risk 2; [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability)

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
The plugin fails a request whose snapshot name would be too long. CreateSnapshot answers InvalidArgument when the full name of the snapshot on JovianDSS would pass 255 characters, and its message names the limit. A name that CSI allows is then refused on a volume with a long name. csi-sanity's test of a snapshot name of 128 characters still passes, because the volume it uses has a short name (csi-test v5.6.0, `pkg/sanity/controller.go:1405-1419`). [Question 47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) later has CreateSnapshot give such a snapshot the hash form. The refusal then holds for a clone only.

**Original decision**
> 39 please fail requests with name too long

**Decided by**
the user. The author reads "fail" as the second choice: InvalidArgument with a message that names the limit, before any request for the snapshot goes to JovianDSS. The author also reads the decision to cover a clone. CreateVolume from a volume fails the same way when the full name of its intermediate snapshot would pass the limit.

**References**
[bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [gap_jdss_rest_snapshot_name_length_limit](#gap_jdss_rest_snapshot_name_length_limit); [question 24](#24-td_plugin_driver_snapshot_id_within_128_bytes); [Testing](#testing) step 20; [Risks](#risks), risk 2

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
- ListSnapshots leaves out a snapshot whose name fails the same test, so that it hands out no ID the other calls refuse. A snapshot `sb_` that an empty name left on the appliance is then removed by hand.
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
New snapshots take the names of the Proxmox plugin's format. A snapshot whose CSI name holds only letters, digits, `_` and `-` is named `s_<name>`. Any other snapshot is named `sh_<sanitized name>_<base32 of the name>`. The hash form stays beside them: `ss_<SHA-256 of the name>` for a snapshot, and `vs_<SHA-256 of the name>` for a volume. A name that is too long for the other forms takes it.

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
New volumes take the names of the Proxmox plugin's format. A volume whose CSI name holds only letters, digits, `_` and `-` is named `v_<name>`. Any other volume is named `vh_<sanitized name>_<base32 of the name>`. A volume's name on JovianDSS has fewer than 131 characters. A name that would be longer takes the hash form `vs_<SHA-256 of the name>` ([question 43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names)).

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
the user. The author reads the answer as the first choice. The author adds that the refusal of [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused) stays for a clone. Its intermediate snapshot is named like the new volume and takes no hash form.

**References**
questions [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), [43](#43-td_plugin_driver_new_snapshots_take_proxmox_plugin_names) and [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name); [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [Testing](#testing) step 20; [Risks](#risks), risk 2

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
A snapshot's ID carries no name of its volume. The ID is the snapshot's name on JovianDSS and nothing else: `s_<name>`, `sh_<sanitized name>_<base32 of the name>` or `ss_<SHA-256 of the name>`. With the names Kubernetes generates it is `s_snapshot-<UUID>`, with 47 bytes. A call that takes a snapshot ID finds the snapshot's volume by a search of the pool's snapshots for that name.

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

The plugin no longer reads a volume named `vp_` or `vb_`, nor a snapshot named `sp_` or `sb_`. It no longer reads a snapshot ID of an earlier release, which holds the base64 of the volume's name behind the snapshot's. So a create does not look for an object in today's forms. The volumes and snapshots that an earlier release made stay on the appliance under their names, and the plugin no longer serves them. The PersistentVolume and VolumeSnapshotContent objects that hold their IDs stop working with the upgrade ([risk 15](#risks)). [Question 69](#69-td_plugin_driver_nfs_build_reads_new_name_format_only) later says the same of the NFS build.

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
- Two creates of one name on two volumes at the same moment. Both can pass the check ([risk 12](#risks)).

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
- The limit is for the snapshots that CreateSnapshot makes. A clone is a volume, and its name has up to 128 characters, as the user's second answer has it. Its intermediate snapshot is named like it, so that snapshot's name has up to 128 characters too. The refusal of [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused) stays for the clone whose intermediate snapshot would pass the 255 characters: in a pool whose name has 12 characters, that takes a source name and a new name of more than 241 characters together.
- The plugin serves no volume whose name has more than 128 characters ([question 48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes)). Under every volume it serves, a snapshot name of 113 characters fits. So no CreateSnapshot is refused for the length of a name.

**References**
questions [28](#28-td_plugin_ctrl_create_snapshot_name_checked_on_pool), [39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form), [48](#48-td_plugin_driver_new_volume_name_held_to_128_bytes), [49](#49-td_plugin_driver_snapshot_id_is_its_name_without_volume_name), [53](#53-td_plugin_ctrl_snapshot_name_single_in_pool_by_create_check) and [57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start); [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit); [Testing](#testing) steps 20 and 22

Code: `pkg/driver/snapid.go:30-61` (`NewSnapshotDescFromName`)

#### 56 `td_plugin_driver_paged_snapshot_list_skip_counted_as_finding`

**Question**
Should the snapshot that a list can leave out be counted among the faults that stay? Today the plugin reads a list of snapshots 100 at a time. JovianDSS keeps the snapshots made in one second in no fixed order. So between two pages one snapshot can come twice, and another not at all. ListSnapshots then leaves that snapshot out. This needs a list of more than 100 snapshots. [Question 34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) keeps it so for now, and has later work fix it (kub-testing T20). The Decision counted what this document does not fix: one fault against CSI v1.9.0, which is the connection reset, and three findings in all. The snapshot that is left out was in neither number, because the Appendix had no entry for it.

**Choices**

- count it, with an entry in the Appendix;
- do not count it, and name it in one sentence beside the numbers.

**Decision**
Count it. The Appendix gets the finding [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot). This document leaves four findings for later, not three: the open target, the missing panic recovery, the connection reset and this one. The fix has a way to tell that a snapshot was lost. Each reply to a list request holds the number of entries of the whole list in its field `results`. The plugin compares the number of entries it has read with that number.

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
- The format and the mount run through the mount library, which takes no context. The node gives the library a command runner whose commands carry the context of the call (`pkg/node/host.go:92-95`).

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
NodeUnstageVolume works the target's name out from the volume ID. It takes the SHA-256 of the volume ID, and looks among the node's sessions and node records for the target whose name ends with that hash. It logs out of that target and deletes its node record. Nothing is kept on disk, and the way holds after a restart of the node container.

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

Code: `pkg/controller/controllerplugin.go:384-396`, `:529-535`; `pkg/driver/iscsi_driver.go:72-85`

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
The plugin grows it. It makes the volume from its source, and then grows it to the size the request requires. The REST module gains the call that sets a volume's size. No reply of the plugin gives a volume a capacity of 0, because every volume has a size: the plugin answers the size that JovianDSS holds for it.

**Original decision**
> 66 grow it + plugin should not return size 0, because every volume have a size

**Decided by**
the user. The author reads three things into the answer:

- The size answered is the one read back from JovianDSS, in every reply that names a volume: CreateVolume for a new volume, for one that exists and for one made from a source, and ListVolumes.
- When the grow fails, the plugin deletes the volume that this call made and answers the error. A retry then starts from nothing. [Open question 74](#open-questions) asks whether that is right.
- A request that limits the size to less than the source holds answers OutOfRange, because the plugin does not shrink a volume.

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
- A call that carries no deadline, as csi-sanity and the command line tools send, waits 60 seconds at most, so that it cannot wait for ever. [Open question 73](#open-questions) asks whether that is right. The 60 seconds are the `--timeout` the manifests give the attacher ([question 11](#11-td_plugin_timeouts_config_key_and_sidecar_flags)).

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
This document adds no check. The plugin needs none: the CSI specification lets a list be incomplete.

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
  - a read of the snapshot lists that skips no snapshot, with paging kept
    (T20, [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot),
    questions [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later) and [56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding)).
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
another node. The node ID is the Kubernetes node name ([question 6](#6-td_plugin_node_id_is_kubernetes_node_name)). kub-testing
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

### Future work: the NFS build
[Future_work_the_NFS_build](#future-work-the-nfs-build)

The NFS build shares the controller and has its own node path. It also has
faults of its own. Its DeleteSnapshot deletes the clones of a NAS snapshot
(`dataloss_plugin_driver_nfs_delete_snapshot_destroys_volumes_cloned_from_it`).
A NAS volume without a quota reads as size 0
(`bug_plugin_driver_nas_quota_null_size_zero`). The test suite cannot run an
NFS cycle (kub-testing TOOL10). A record of its own takes these up once this
one is implemented. By the user's account, the NFS build does not work at
present. This document keeps the multi-node access modes for it, in a list of
its own ([question 26](#26-td_plugin_ctrl_nfs_build_accepts_multi_node_access_modes)).

### Future work: features the plugin does not offer
[Future_work_features_the_plugin_does_not_offer](#future-work-features-the-plugin-does-not-offer)

The plugin does not offer volume expansion, raw block volumes, multipath,
topology, a volume limit per node, or the alpha features of the latest
releases (GetSnapshot, volume health, snapshot metadata,
ControllerGetNodeInfo). None of them is part of the problem. NodeStageVolume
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
  v1.14.0 from `kub-spec`, a clone of its repository at that tag (read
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
`pkg/driver`, one function builds the name on the appliance of a volume or a
snapshot, and one reads it back. The read tells three cases apart: a name the
plugin reads, a name it cannot have made, and a name with a prefix it reads
whose rest does not fit.

```go
// The longest names the plugin gives. A volume's name is its CSI ID, which
// CSI holds to 128 bytes. A snapshot's name of 113 fits under a volume's
// name of 128 in a pool whose name has 12: 12+1+128+1+113 = 255.
const (
	maxVolumeName   = 128
	maxSnapshotName = 113
	maxReadName     = 128 // no name the plugin reads is longer
)

var (
	plainName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	notPlain  = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	hashName  = regexp.MustCompile(`^[0-9A-F]{64}$`)

	errNotOurs = errors.New("the plugin cannot have made this name")
	errBadForm = errors.New("the name does not fit the form of its prefix")
)

// applianceName gives the name on the appliance of a CSI name. kind is "v"
// for a volume and "s" for a snapshot. limit is the longest name of that
// kind.
func applianceName(kind, csiName string, limit int) string {
	n := kind + "_" + csiName
	if !plainName.MatchString(csiName) {
		n = kind + "h_" + notPlain.ReplaceAllString(csiName, "_") + "_" + jcom.JBase32FromStr(csiName)
	}
	if len(n) > limit {
		n = fmt.Sprintf("%ss_%X", kind, sha256.Sum256([]byte(csiName)))
	}
	return n
}

// csiNameOf reads a name on the appliance back. known is false for a hash
// form, which holds no CSI name.
func csiNameOf(kind, n string) (csiName string, known bool, err error) {
	var rest, form string
	switch {
	case strings.HasPrefix(n, kind+"_"):
		rest, form = n[len(kind)+1:], "plain"
	case strings.HasPrefix(n, kind+"h_"):
		rest, form = n[len(kind)+2:], "sanitized"
	case strings.HasPrefix(n, kind+"s_"):
		rest, form = n[len(kind)+2:], "hash"
	default:
		return "", false, errNotOurs
	}
	if len(n) > maxReadName {
		return "", false, errBadForm
	}
	switch form {
	case "plain":
		if !plainName.MatchString(rest) {
			return "", false, errBadForm
		}
		return rest, true, nil
	case "sanitized":
		// the sanitized name may hold underscores: the base32 is the
		// part behind the last one
		i := strings.LastIndex(rest, "_")
		if i < 1 {
			return "", false, errBadForm
		}
		name, derr := jcom.JBase32ToStr(rest[i+1:])
		if derr != nil || name == "" || plainName.MatchString(name) ||
			notPlain.ReplaceAllString(name, "_") != rest[:i] {
			return "", false, errBadForm
		}
		return name, true, nil
	default:
		if !hashName.MatchString(rest) {
			return "", false, errBadForm
		}
		return "", false, nil
	}
}
```

**An ID from a request**
([impl_plugin_ctrl_ids_read_in_one_order](#impl_plugin_ctrl_ids_read_in_one_order)). A volume's ID and
a snapshot's ID are their names on the appliance, so one function reads
both. Each call turns the state it gets into its own answer.

```go
type idState int

const (
	idOK      idState = iota // the plugin reads this ID
	idMissing                // the field is empty: InvalidArgument
	idNotOurs                // the plugin cannot have made it: the answer for a missing object
	idBadForm                // a prefix the plugin reads, a rest that does not fit: InvalidArgument
)

// readID reads the volume ID ("v") or the snapshot ID ("s") of a request.
func readID(kind, id string) (csiName string, known bool, st idState) {
	if id == "" {
		return "", false, idMissing
	}
	csiName, known, err := csiNameOf(kind, id)
	switch err {
	case nil:
		return csiName, known, idOK
	case errNotOurs:
		return "", false, idNotOurs
	default:
		return "", false, idBadForm
	}
}
```

**A snapshot from its ID**
([impl_plugin_ctrl_snapshot_found_by_search_of_the_pool](#impl_plugin_ctrl_snapshot_found_by_search_of_the_pool)).
In the iSCSI driver. `SearchSnapshots` is the new call of
[impl_plugin_rest_pool_snapshots_searched_by_name](#impl_plugin_rest_pool_snapshots_searched_by_name). The NFS
driver has the same function with `SnapshotParentNASVolume`.

```go
// findSnapshot looks in the pool for the snapshot whose name is sds. The
// entry it returns names the snapshot's volume in Parent.Name. found is
// false when the pool holds no such snapshot of a zvol.
func (d *CSIISCSiDriver) findSnapshot(ctx context.Context, pool, sds string) (snap *jrest.ResourceSnapshotShort, found bool, err jrest.RestError) {
	ents, err := d.re.SearchSnapshots(ctx, pool, sds) // search=<sds>, per_page=0
	if err != nil {
		return nil, false, err
	}
	for i := range ents {
		// the search matches anywhere in a name and ignores case, and
		// the list holds the snapshots of NAS volumes as well
		if ents[i].Name == sds && ents[i].Parent.Type == jrest.SnapshotParentVolume {
			return &ents[i], true, nil
		}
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

### Compliance matrix
[Compliance_matrix](#compliance-matrix)

Table 9 lists every finding once, under the part and the call where it is
fixed. The parts are those of [Options considered](#options-considered).
Table 10 lists the findings that break each rule. A finding in no row breaks
no rule. It is a fault in how the plugin runs.

**Table 9 — Findings by part and call** · `tbl_compliance_by_call`

| Part | Call | Findings |
|---|---|---|
| controller and driver, 32 | CreateVolume | [bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source), [bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked), [bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured), [bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size), [bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists) |
| | DeleteVolume | [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser), [bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal](#bug_plugin_ctrl_delete_volume_has_snapshots_code_answered_internal) |
| | ListVolumes | [crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source](#crash_plugin_ctrl_list_volumes_reads_nil_snapshot_of_clone_source) |
| | ControllerPublishVolume | [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked), [bug_plugin_driver_iscsi_publish_target_wait_does_not_wait](#bug_plugin_driver_iscsi_publish_target_wait_does_not_wait), [bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn](#bug_plugin_driver_iscsi_publish_cleanup_deletes_target_by_hash_not_iqn), [security_plugin_ctrl_iscsi_target_admits_any_initiator](#security_plugin_ctrl_iscsi_target_admits_any_initiator), [bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached), [bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset](#bug_plugin_ctrl_publish_sends_port_zero_when_iscsi_port_unset) |
| | ValidateVolumeCapabilities | [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability), [crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode](#crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode) |
| | CreateSnapshot | [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty), [bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes), [bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit](#bug_plugin_driver_snapshot_name_length_unchecked_against_appliance_limit), [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok) |
| | DeleteSnapshot | [crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error](#crash_plugin_driver_iscsi_delete_snapshot_reads_code_of_nil_error), [dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots](#dataloss_plugin_driver_iscsi_delete_snapshot_deletes_clones_named_like_snapshots) |
| | ListSnapshots | [crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot), [bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition](#bug_plugin_ctrl_list_snapshots_id_of_other_volume_answers_failed_precondition), [bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot](#bug_plugin_driver_paged_snapshot_list_can_skip_a_snapshot) |
| | every call that takes an ID | [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_driver_plain_name_read_back_drops_underscores](#bug_plugin_driver_plain_name_read_back_drops_underscores) |
| | every controller call | [bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer), [bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken), [crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery), [crash_plugin_ctrl_main_ignores_setup_error](#crash_plugin_ctrl_main_ignores_setup_error), [crash_plugin_ctrl_setup_reads_nil_config_without_config_flag](#crash_plugin_ctrl_setup_reads_nil_config_without_config_flag) |
| node, 17 | NodeStageVolume | [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored), [bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted), [crash_plugin_node_stage_reads_nil_volume_capability](#crash_plugin_node_stage_reads_nil_volume_capability), [dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume), [bug_plugin_node_reader_only_volume_staged_read_write](#bug_plugin_node_reader_only_volume_staged_read_write), [bug_plugin_node_device_not_waited_for_after_login](#bug_plugin_node_device_not_waited_for_after_login), [security_plugin_node_debug_log_prints_volume_capability](#security_plugin_node_debug_log_prints_volume_capability) |
| | NodeUnstageVolume | [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout) |
| | NodePublishVolume | [bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path), [bug_plugin_node_mount_check_errors_ignored](#bug_plugin_node_mount_check_errors_ignored) |
| | NodeUnpublishVolume | [bug_plugin_node_unpublish_leaves_target_path](#bug_plugin_node_unpublish_leaves_target_path), [bug_plugin_node_errors_not_grpc_status](#bug_plugin_node_errors_not_grpc_status) |
| | NodeExpandVolume | [bug_plugin_node_expand_volume_answers_success_without_expanding](#bug_plugin_node_expand_volume_answers_success_without_expanding) |
| | NodeGetCapabilities | [bug_plugin_node_capabilities_list_unknown](#bug_plugin_node_capabilities_list_unknown) |
| | every node call | [bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated), [bug_plugin_node_commands_ignore_call_deadline](#bug_plugin_node_commands_ignore_call_deadline), [bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock) |
| REST module, 2 | every request | [bug_plugin_rest_reused_connection_reset_after_slow_request](#bug_plugin_rest_reused_connection_reset_after_slow_request), [bug_plugin_rest_request_timeout_shorter_than_appliance_delete](#bug_plugin_rest_request_timeout_shorter_than_appliance_delete) |
| deployment, 3 | ControllerPublishVolume, DeleteVolume | [bug_plugin_sidecar_timeout_shorter_than_publish_and_delete](#bug_plugin_sidecar_timeout_shorter_than_publish_and_delete) |
| | NodeStageVolume | [bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path](#bug_plugin_node_iscsiadm_wrapper_defaults_to_talos_path), [bug_plugin_node_staging_path_not_shared_with_host](#bug_plugin_node_staging_path_not_shared_with_host) |

The calls without a row have no finding of their own. They are the identity
calls, ControllerUnpublishVolume, GetCapacity, ControllerGetCapabilities,
NodeGetInfo and the calls that answer Unimplemented. Even so,
[question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok) changes what ControllerUnpublishVolume answers.

**Table 10 — Findings by rule** · `tbl_compliance_by_rule`

| Rule | Findings that break it |
|---|---|
| [rule_csi_every_call_answers_with_a_status](#rule_csi_every_call_answers_with_a_status) | the eight panics of [Crashes](#crashes). The ninth finding there, [crash_plugin_grpc_server_has_no_panic_recovery](#crash_plugin_grpc_server_has_no_panic_recovery), breaks the rule only through a panic. Once the eight are fixed, it is a fault in how the plugin runs, and [question 8](#8-td_plugin_panic_recovery_later_record) leaves it to a later record |
| [rule_csi_missing_or_unsupported_field_answers_invalid_argument](#rule_csi_missing_or_unsupported_field_answers_invalid_argument) | [crash_plugin_driver_snapshot_name_empty](#crash_plugin_driver_snapshot_name_empty), [bug_plugin_ctrl_create_volume_access_mode_not_checked](#bug_plugin_ctrl_create_volume_access_mode_not_checked), [bug_plugin_node_requests_not_validated](#bug_plugin_node_requests_not_validated), [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked) |
| [rule_csi_error_status_message_describes_the_failure](#rule_csi_error_status_message_describes_the_failure) | [bug_plugin_ctrl_rest_error_codes_without_csi_answer](#bug_plugin_ctrl_rest_error_codes_without_csi_answer), [bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size](#bug_plugin_ctrl_create_volume_already_exists_message_prints_requested_size) |
| [rule_csi_call_not_completed_answers_an_error](#rule_csi_call_not_completed_answers_an_error) | [bug_plugin_node_iscsi_login_failure_ignored](#bug_plugin_node_iscsi_login_failure_ignored), [bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted](#bug_plugin_node_iscsi_stage_retry_with_live_session_reports_success_unmounted), [bug_plugin_node_expand_volume_answers_success_without_expanding](#bug_plugin_node_expand_volume_answers_success_without_expanding), [bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached](#bug_plugin_driver_iscsi_publish_attach_busy_taken_as_attached) |
| [rule_csi_repeated_call_answers_as_the_first](#rule_csi_repeated_call_answers_as_the_first) | [bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists](#bug_plugin_driver_iscsi_clone_retry_after_leftover_snapshot_answers_already_exists) |
| [rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists](#rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists) | [bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok](#bug_plugin_ctrl_create_snapshot_name_taken_on_other_volume_answers_ok) |
| [rule_csi_delete_of_missing_object_answers_ok](#rule_csi_delete_of_missing_object_answers_ok) | [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser) |
| [rule_csi_call_on_missing_object_answers_not_found](#rule_csi_call_on_missing_object_answers_not_found) | [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument), [bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser](#bug_plugin_ctrl_delete_volume_and_clone_source_ids_skip_csi_id_parser) |
| [rule_csi_publish_to_missing_node_answers_not_found](#rule_csi_publish_to_missing_node_answers_not_found) | [bug_plugin_ctrl_publish_volume_node_id_never_checked](#bug_plugin_ctrl_publish_volume_node_id_never_checked) |
| [rule_csi_volume_from_source_reports_its_source](#rule_csi_volume_from_source_reports_its_source) | [bug_plugin_ctrl_create_volume_response_has_no_content_source](#bug_plugin_ctrl_create_volume_response_has_no_content_source) |
| [rule_csi_validate_confirms_only_supported_capabilities](#rule_csi_validate_confirms_only_supported_capabilities) | [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability) |
| [rule_csi_create_volume_capacity_range_honoured](#rule_csi_create_volume_capacity_range_honoured) | [bug_plugin_ctrl_create_volume_capacity_range_not_honoured](#bug_plugin_ctrl_create_volume_capacity_range_not_honoured) |
| [rule_csi_ids_within_size_limit](#rule_csi_ids_within_size_limit) | [bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes](#bug_plugin_driver_snapshot_csi_id_can_exceed_128_bytes) |
| [rule_csi_stage_honours_the_volume_capability](#rule_csi_stage_honours_the_volume_capability) | [dataloss_plugin_node_stage_formats_block_volume](#dataloss_plugin_node_stage_formats_block_volume), [bug_plugin_node_reader_only_volume_staged_read_write](#bug_plugin_node_reader_only_volume_staged_read_write) |
| [rule_csi_unstage_undoes_stage](#rule_csi_unstage_undoes_stage) | [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout) |
| [rule_csi_unpublish_removes_what_publish_created](#rule_csi_unpublish_removes_what_publish_created) | [bug_plugin_node_publish_failure_leaves_target_path](#bug_plugin_node_publish_failure_leaves_target_path), [bug_plugin_node_unpublish_leaves_target_path](#bug_plugin_node_unpublish_leaves_target_path) |
| [rule_csi_concurrent_calls_on_a_volume_handled](#rule_csi_concurrent_calls_on_a_volume_handled) | [bug_plugin_ctrl_volume_lock_never_taken](#bug_plugin_ctrl_volume_lock_never_taken), [bug_plugin_node_no_per_volume_lock](#bug_plugin_node_no_per_volume_lock) |
| [rule_csi_list_snapshots_by_missing_id_answers_empty](#rule_csi_list_snapshots_by_missing_id_answers_empty) | [crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot](#crash_plugin_ctrl_list_snapshots_by_id_reads_nil_snapshot), [bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument](#bug_plugin_ctrl_id_not_in_plugin_form_answered_invalid_argument) |

### Connections and time
[Connections_and_time](#connections-and-time)

Faults where the REST module, the driver or the deployment does not allow
for the time the appliance takes.

#### bug_plugin_driver_iscsi_publish_target_wait_does_not_wait

| | |
|---|---|
| Where | `pkg/driver/iscsi_driver.go:664-680`, `PublishVolume` |
| What happens | the driver waits for the new target, but sleeps only when a read returns ResourceDNE. In the REST module's catalogue, a missing target is ResourceDNETarget. A target that is not yet active is read again at once |
| Effect | the three reads come one right after another. If the target becomes readable only a moment later, the publish fails with a timeout |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach](#impl_plugin_driver_publish_waits_cleans_up_and_checks_a_busy_attach), stage 4 |

#### bug_plugin_rest_reused_connection_reset_after_slow_request

| | |
|---|---|
| Where | `pkg/rest/rproxy.go:222`, the transport; `:94-104`, `Send` |
| What happens | the REST module keeps each connection open for the next request. Three requests sent soon after a slow publish were reset: two DELETEs of a target and one POST of a LUN. A reused connection is the likely cause, but the evidence does not show it ([gap_jdss_rest_connection_reset_cause](#gap_jdss_rest_connection_reset_cause)). Go's client does not send a DELETE or a POST again on a new connection |
| Effect | the request fails with `connection reset by peer`. csi-sanity's lifecycle tests fail on it |
| Evidence | three resets in cycle `20261123-231354`; Go's `net/http` documentation |
| Assigned to | not this document: left to kub-testing T19. This document keeps the connections open for reuse. A cycle run at log level Debug records the cause (questions [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later) and [17](#17-td_lab_debug_cycle_allowed)) |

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
until the process has restarted.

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
| Assigned to | [impl_plugin_driver_snapshot_id_is_its_name](#impl_plugin_driver_snapshot_id_is_its_name), stage 3. Under [question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument), an ID with a known prefix and no usable name behind it is answered InvalidArgument |

#### crash_plugin_ctrl_main_ignores_setup_error

| | |
|---|---|
| Where | `app/joviandssplugin/main.go:124-126`; `pkg/controller/controllerplugin.go:182-200`, `:221`, `SetupControllerPlugin`; `pkg/driver/iscsi_driver.go:430`, `NewJovianDSSCSIISCSiDriver` |
| What happens | `main` drops the error of `GetPluginServer` and calls `Run` on what it returned. It drops the error of `Run` too, and then exits with status 0 (`main.go:59`). When the configuration of the iSCSI build has no `iscsi` section, setup makes no driver and still returns success. The driver and the controller both drop the error of the REST client's setup. The REST module keeps that error and returns it from every request (`pkg/rest/rest.go:49-66`). ADR 0002 leaves it to this document to make the start fail on that error |
| Effect | a setup that fails starts no server. `GetPluginServer` logs the cause at Warn (`pkg/pluginserver/pluginserver.go:58`, `:66`, `:90`, `:98`). The plugin then ends on a nil pointer, and the last thing it prints is the trace of the panic. A setup without the `iscsi` section crashes the controller on its first call. The REST client fails to set up when `idletimeout` is missing or not a duration, when there is no address, or when the `cafile` cannot be read, among other faults. The plugin starts all the same, and every call that needs the appliance fails with the setup error |
| Evidence | code reading |
| Assigned to | [impl_plugin_failed_setup_ends_the_process](#impl_plugin_failed_setup_ends_the_process), stage 4. Under [question 12](#12-td_plugin_failed_setup_ends_process), the process ends with the error |

#### crash_plugin_ctrl_validate_volume_capabilities_reads_nil_access_mode

| | |
|---|---|
| Where | `pkg/controller/controllerplugin.go:1007-1019`, `ValidateVolumeCapabilities`; the read at `:1008`, `:1011` |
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
| Where | `pkg/controller/controllerplugin.go:384-396`, `createNewVolume`; `pkg/driver/iscsi_driver.go:72-85`, `CreateVolume` |
| What happens | both functions check for equal sizes before they apply the minimum. With no capacity range both sizes are 0, so the driver asks the appliance for 0 bytes. Nothing refuses a required size above the limit. A volume made from a source keeps the size 0 it was given |
| Effect | a request without a range asks for 0 bytes. An impossible range is accepted. A clone or a restore is answered with a capacity of 0 |
| Evidence | code reading |
| Assigned to | [impl_plugin_ctrl_create_volume_answers_source_and_size](#impl_plugin_ctrl_create_volume_answers_source_and_size), stage 4 |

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
| Effect | a volume cloned by hand from the snapshot under such a name is deleted. `staging-db` is one such name |
| Evidence | code reading |
| Assigned to | [impl_plugin_driver_delete_snapshot_judges_clones_by_their_form](#impl_plugin_driver_delete_snapshot_judges_clones_by_their_form), stage 4 |

#### dataloss_plugin_node_stage_formats_block_volume

| | |
|---|---|
| Where | `pkg/node/host.go:90-125`, `FormatMountVolume`; `pkg/node/iscsi_stage.go:112` |
| What happens | NodeStageVolume formats and mounts the volume whatever capability it gets. Only the node publish refuses a block capability (`pkg/node/publish.go:48-50`) |
| Effect | NodeStageVolume puts a file system on a volume asked for as a block device when the device carries none. What was written to it as a raw device is lost |
| Evidence | code reading |
| Assigned to | [impl_plugin_node_requests_checked_before_any_action](#impl_plugin_node_requests_checked_before_any_action), stage 5 |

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

### Dead code
[Dead_code](#dead-code)

Code that nothing in the current code reaches. No Go file of the repository
refers to an item outside the item's own definition and lines that are
commented out. That holds for the tests and the CLI too. It shows only that
nothing uses the item today. It says nothing about later use. So each item
says what becomes of it:

- *used by the repair*: fixing one of the findings needs it.
- *for later work*: a later record may need it.
- *a leftover*: live code does its job, or nothing needs it. This document
  removes it ([question 29](#29-td_plugin_leftover_unused_code_removed)).

Each item shows its code at `03fc012`. An item that stays shows its code as
it is. A leftover shows the diff that removes it and nothing else. Each diff
is made against `03fc012` with one line of context. It applies alone, or with
the others in any order. Together the diffs take out every leftover and the
two imports that only leftovers use: `crypto/sha256` of the controller and
`strconv` of `lunid.go`. The diffs are not compiled yet, and not
run through `gofmt`.

The list covers `pkg/controller`, `pkg/driver`, `pkg/node`,
`pkg/pluginserver` and `app/`. It is not complete outside them. `pkg/rest`
and `cmd/` hold more names that only their own definition uses, such as
`vendorVersion` (`pkg/rest/rest.go:29`) and `ConfigPath` (`cmd/root.go:49`).
So does the NFS driver, with the size constants of
`pkg/driver/nfs_driver.go:36-39`. This document keeps the REST module's
contract and the NFS build's own code, and leaves those names.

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
  *Used by the repair*:
  [bug_plugin_node_unstage_no_logout](#bug_plugin_node_unstage_no_logout). The code is abridged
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
  (`:1021`). *Used by the repair*:
  [bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability](#bug_plugin_ctrl_validate_volume_capabilities_confirms_no_capability).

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
| Result | not run |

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
| Why it matters | CreateSnapshot answers the creation time from the date. ListSnapshots answers it from the epoch time when it lists the snapshots, and from the date when it is asked for one snapshot by its ID (`pkg/controller/controllerplugin.go:842`). If the date is local time, the answers from the date differ from the others by the appliance's offset from UTC (`pkg/rest/types_methods.go:195`). |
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
runs it. A PVC in a pod closes the gaps on NodeStageVolume and on discovery
([Testing](#testing) step 14). A cycle at Debug closes the gap on the reset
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
| What happens | when a login is refused because a session exists, the function deletes the node record and moves on. It then returns success. |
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
| T8, T10, T14 to T20, F6, F32, C11, C14, K16, MF9, TOOL10 | rows of the kub-testing tracker | `kub-testing/ISSUES.md` |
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
| Assigned to | [impl_plugin_driver_names_in_the_proxmox_format](#impl_plugin_driver_names_in_the_proxmox_format), stage 3. Under questions [47](#47-td_plugin_driver_snapshot_name_too_long_takes_hash_form) and [55](#55-td_plugin_driver_snapshot_name_at_most_113_characters_else_hash_form), a snapshot whose readable name has more than 113 characters takes the hash form, so no snapshot of a volume the plugin made passes the limit. Under [question 39](#39-td_plugin_ctrl_snapshot_full_name_over_limit_refused), a clone whose intermediate snapshot would pass it is refused with InvalidArgument. Under [question 57](#57-td_plugin_pool_name_at_most_12_characters_checked_at_start), the pool's name has at most 12 characters, so the hash form fits under every volume |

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

Faults of the node path that no other catalogue holds.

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
| Effect | a stage fails now and then, when the device appears late |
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
| Where | `pkg/node/iscsi_stage.go:85-114` |
| What happens | `iscsiadm` and the format command run without the call's context and without a timeout |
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
| Assigned to | [impl_plugin_deploy_kubelet_directory_shared_with_host](#impl_plugin_deploy_kubelet_directory_shared_with_host), stage 6. Under [question 32](#32-td_plugin_node_kubelet_dir_shared_with_host_publish_checks_staging_mount), the node manifests mount the kubelet's directory, and NodePublishVolume checks that the staging path is a mount |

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
| Where | `pkg/node/nodeplugin.go:113`; `deploy/joviandss/iscsi/joviandss-csi-node.yaml:102` |
| What happens | the node logs the whole volume capability at Debug, mount flags included. The node's manifest in `deploy/` sets the log level to Debug. The lab runs the controller at Info. |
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
| ID the plugin cannot have made | an ID in none of the forms of Table 1, such as csi-sanity's made-up IDs. An ID that the appliance's name rules refuse is one ([question 21](#21-td_plugin_ctrl_unknown_ids_answered_as_missing_objects)). An ID in a legacy form is not ([question 27](#27-td_plugin_driver_legacy_prefixes_read_as_own)). An ID with a known prefix and bad content behind it is not one either. It is answered InvalidArgument ([question 40](#40-td_plugin_ctrl_id_with_known_prefix_and_bad_content_answers_invalid_argument)). After [question 51](#51-td_plugin_driver_todays_name_forms_no_longer_read) the forms are those of that question, and no longer those of Table 1. An ID with one of the prefixes `vp_`, `vb_`, `sp_` or `sb_` is then one the plugin cannot have made ([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). |
| initiator | the iSCSI client of a node, known by its initiator name |
| interceptor | code of the gRPC server that every call passes through |
| intermediate snapshot | the snapshot the plugin makes of a source volume to clone it. It is named like the new volume. |
| IQN | the iSCSI qualified name of a target or an initiator |
| jdss-rest-api-spec | the sibling repository on the appliance's REST API, with the hurl recordings of what it serves. It is read only. |
| JovianDSS 1 | the first generation of the appliance's software, the one the plugin and the lab use |
| kept alive | of a connection: left open after its request, for the next request to use |
| kub-spec | a local clone of the CSI specification's repository at v1.14.0 |
| kub-testing | the sibling repository that holds the lab's tests, the tracker and the registry of names |
| lab | the Kubernetes cluster and the appliances that kub-testing runs the plugin on |
| later record | a separate ADR for a subject this document leaves out: target access (kub-testing T14) and panic recovery (T15). The NFS build gets a record of its own as well, which has no item in the tracker yet ([Future work: the NFS build](#future-work-the-nfs-build)) |
| later work | the work this document leaves to kub-testing's tracker: the later records, moving to `csi-lib-iscsi` (T16), mapping the REST codes (T18), fixing the connection reset (T19) and reading the snapshot lists without a skip (T20) |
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
| repair | the work this document decides. It fixes each call of the iSCSI build where it fails, in that call's own handler, and keeps the structure of the calls ([aopt_plugin_iscsi_repair_each_call_in_place](#aopt_plugin_iscsi_repair_each_call_in_place), [question 4](#4-td_plugin_option_repair_each_call_in_place)). It takes every finding of the Appendix except the four left to later work (questions [2](#2-td_plugin_scope_every_finding_but_later_work), [54](#54-td_plugin_ctrl_publish_looks_node_up_among_cluster_nodes) and [56](#56-td_plugin_driver_paged_snapshot_list_skip_counted_as_finding)). |
| REST code | the code of a `RestError` that says what the failure means for the call (ADR 0002) |
| REST module | `pkg/rest`, the plugin's client of the appliance's REST API (ADR 0002) |
| sanitized name | a CSI name in which every character other than a letter, a digit, `_` and `-` is replaced by `_` |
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
([Options considered](#options-considered)). One answer breaks these rules on
purpose. ValidateVolumeCapabilities uses the default volume capability where
a request gives none, and does not answer InvalidArgument
([question 31](#31-td_plugin_ctrl_validate_volume_capabilities_missing_capability_takes_default)).
No other answer does for an object the plugin serves. A delete of a volume
or a snapshot that an earlier release named in today's forms answers OK and
deletes nothing, because the plugin takes its ID as one it cannot have made
([question 52](#52-td_plugin_ctrl_id_of_earlier_release_answered_as_unknown_id)). The plugin is built against CSI v1.9.0, and the rules paraphrase its
`spec.md`, with the specification's own words in quotation marks. They read
the same in v1.14.0, the latest release. Two of them lean on csi-sanity,
where the specification leaves a field optional or says nothing:
[rule_csi_volume_from_source_reports_its_source](#rule_csi_volume_from_source_reports_its_source) and
[rule_csi_list_snapshots_by_missing_id_answers_empty](#rule_csi_list_snapshots_by_missing_id_answers_empty).
A finding that breaks none of these rules is a fault in how the plugin runs,
which the specification does not cover. Examples are the open target, the
timeouts and the objects left on the appliance. This document fixes these
faults too, except four that it leaves for later: the open target, the
missing panic recovery, the connection reset and the paged read that can
skip a snapshot (questions
[7](#7-td_plugin_target_access_per_node_later_record), [8](#8-td_plugin_panic_recovery_later_record), [10](#10-td_plugin_rest_connections_kept_alive_reset_fix_later) and [34](#34-td_plugin_driver_snapshot_lists_paging_kept_skip_fix_later)). The reset breaks no rule, but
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
| Requirement | the plugin answers InvalidArgument to a request with a required field missing. It answers the same to a request with a field it does not support, such as an access mode it does not offer. |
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

#### rule_csi_create_snapshot_name_taken_on_other_volume_answers_already_exists

| | |
|---|---|
| Requirement | when a snapshot of the given name exists for another source volume, CreateSnapshot answers AlreadyExists and makes nothing |
| Checked against | [CreateSnapshot Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createsnapshot-errors), "Snapshot already exists but is incompatible", 6 ALREADY_EXISTS: "a snapshot corresponding to the specified snapshot `name` already exists but is incompatible with the specified `volume_id`"; csi-sanity's "should fail when requesting to create a snapshot with already existing name and different source volume ID" |

#### rule_csi_delete_of_missing_object_answers_ok

| | |
|---|---|
| Requirement | DeleteVolume and DeleteSnapshot of an object that does not exist answer OK |
| Checked against | [DeleteVolume](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletevolume), [DeleteSnapshot](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#deletesnapshot) |

#### rule_csi_call_on_missing_object_answers_not_found

| | |
|---|---|
| Requirement | ValidateVolumeCapabilities, ControllerPublishVolume and CreateVolume from a source answer NotFound for a volume or source that does not exist. ControllerUnpublishVolume answers OK, as the specification recommends for a volume that can be regarded as unpublished ([question 23](#23-td_plugin_ctrl_unpublish_of_missing_volume_answers_ok)). |
| Checked against | [CreateVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#createvolume-errors) ("Source does not exist"), [ControllerPublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume-errors), [ValidateVolumeCapabilities Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#validatevolumecapabilities-errors) |

#### rule_csi_publish_to_missing_node_answers_not_found

| | |
|---|---|
| Requirement | ControllerPublishVolume to a node that does not exist answers NotFound |
| Checked against | [ControllerPublishVolume Errors](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#controllerpublishvolume-errors): "Node does not exist" |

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
| Requirement | every string the plugin answers is at most 128 bytes long, volume IDs and snapshot IDs included. The node ID is the one exception among the plugin's answers: it may have 256 bytes, and 128 are recommended |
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
| Checked against | [specification, Concurrency](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#concurrency) |

#### rule_csi_list_snapshots_by_missing_id_answers_empty

| | |
|---|---|
| Requirement | ListSnapshots by the ID of a snapshot that does not exist answers an empty list |
| Checked against | csi-sanity's "should return empty when the specified snapshot id does not exist". [ListSnapshots](https://github.com/container-storage-interface/spec/blob/v1.9.0/spec.md#listsnapshots) says nothing about this case. |
