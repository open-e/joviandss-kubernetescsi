# Changelog

All notable changes to the Open-E JovianDSS Kubernetes CSI plugin, newest
first. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/);
versions are the git tags of this repository. Until this file existed, release
notes were published only on the
[GitHub releases page](https://github.com/open-e/joviandss-kubernetescsi/releases),
and only for v1.1.0; those notes are copied below. Changes on `master` that no
tag covers yet are listed under "Unreleased".

**How the tags relate.** The history is not one line. v1.0.2, v1.0.3 and
v1.1.0 all branch from the same commit of 2023-08-20 (the end of the "go
modules" work): v1.0.2 adds one dependency update to it, v1.0.3 is the end of a
development branch of nineteen commits that was never merged as such, and
v1.1.0 is the squashed pull request #5, which contains the work of the v1.0.3
branch, the dependency update of v1.0.2 as a separate commit, and the driver
rework. Only v1.1.0 is an ancestor of `master`. The compare links at the end of
this file show the commits that one tag has and the previous one has not.

## [Unreleased]

Everything on `master` after v1.1.0, including the `nfs-support` branch
(21 commits from April to July 2024), merged on 2026-10-31, and the changes of
ADR 0003 (`docs/adr/0003-iscsi-csi-operational-compliance.md`). These change
the names of new volumes and snapshots, the IDs of snapshots and many
answers: read the upgrade notes of the
[iSCSI](docs/install.md#upgrade-from-an-earlier-release) and the
[NFS](docs/install-nfs.md#upgrade-from-an-earlier-release) installation guides
before you upgrade.

### Added

- NFS driver: NAS volumes, snapshots and clones in the REST layer, a second
  driver implementation next to iSCSI, and NFS stage and publish on the node
  side. Driver name `nfs.csi.joviandss.open-e.com`.
- One binary per protocol, chosen at build time with `PROTOCOL_TYPE=iscsi` or
  `PROTOCOL_TYPE=nfs`. Manifests moved to `deploy/joviandss/iscsi/` and
  `deploy/joviandss/nfs/`.
- Cloning for NFS volumes (NAS clones in the REST layer). Snapshots and clones
  are shared between the two protocols.
- Guides: compilation (`docs/compile.md`), NFS installation
  (`docs/install-nfs.md`), NFS configuration (`docs/configuration-nfs.md`) and
  Pod Security (`docs/pod-security.md`).
- Talos patches in `deploy/talos/`: a `KernelModuleConfig` document for the
  iSCSI modules (the old single-document patch is kept as
  `modulepatch-legacy.yaml`) and `workload-isolation-patch.yaml`.
- Settings of the `endpoint` section: `cafile` and `insecure` for the
  certificate of the storage, `retrydelay`, the pause before a `GET` answered
  without data is sent again, and `maxreplysize`, the largest reply the plugin
  reads (1 MiB when not set). `tries`, which nothing read before, is the
  number of times such a `GET` is sent.
- Unit tests, run by `make test`, on replies recorded from a JovianDSS 1
  appliance (`pkg/rest/testdata`), and `make vet`.
- Flags of the node plugin: `--iqnprefix` (iSCSI; `iqn.csi.2019-04` by
  default), the prefix of the targets' names, which has to hold the
  controller's `iscsi.iqn`; `--diskreadtimeout` (iSCSI; 60 s by default), how
  long a stage waits for the read of the first 4 KiB of the volume's disk;
  and `--unmountattempts` (both builds; 16 by default), how many refused
  unmounts an unstage tries, one second apart, with a Warn line after each
  that names the processes holding the mount (`docs/install.md`, "Flags of
  the node plugin").
- The key `blocksize` of the `iscsi` section: the block size, in bytes, of
  each volume made without a source, `65536` (64 KiB) by default. JovianDSS
  takes the powers of 2 from 4096 to 1048576. It is sent with every create.
- The variable `ISCSIADM_HOST_PATH` of the iSCSI node manifest, the path of
  the host's `iscsiadm`, set to the Talos path `/usr/local/sbin/iscsiadm`.
  Without it, the image tries `/usr/sbin/iscsiadm`, `/sbin/iscsiadm` and
  `/usr/local/sbin/iscsiadm` in turn.
- The publish context of the iSCSI build holds the key `fs_type`: `ext4`, or
  `undefined` when the request names no file system type. The node checks it
  before it logs in.
- The iSCSI unstage logs out of the volume's target and deletes its node
  records, where the session and the records stayed on the node.
- Each call that changes a volume, in the controller and on the node, takes
  a lock of that volume; a second call on the same volume answers `Aborted`
  until the first ends.
- Upgrade notes in `docs/install.md` and `docs/install-nfs.md`, and the
  sections on the node's flags, the file systems and the sizes of volumes in
  the installation and configuration guides.

### Changed

- **New names of volumes and snapshots, in the format of the JovianDSS
  plugin for Proxmox.** A new volume is named `v_<name>`, `vh_<name with `_`
  for each other character>_<base32 of the name>` or `vx_<SHA-256 of the
  name>`, and a new snapshot `s_`, `sh_` or `sx_` in the same way, where an
  earlier release wrote `vp_`, `vb_`, `vs_`, `sp_`, `sb_` and `ss_`. A volume
  name has at most 128 characters and a snapshot name at most 113
  (`docs/volume-and-snapshot-naming.md`).
- **A snapshot's ID is its name on JovianDSS, and nothing else**, where it
  was the name, `_` and the base64 of its volume's name. A call on a
  snapshot ID searches the pool's snapshots for that exact name. A snapshot
  that the plugin did not name has its name as its ID.
- **A rollback cannot read what this release made.** An earlier release
  cannot read the new snapshot IDs: after a rollback, CreateVolume from a
  snapshot made since the upgrade fails, and so does its DeleteSnapshot. It
  serves a volume named `v_` as a legacy form, but reads neither `vh_` nor
  `sh_`, nor the hash forms `vx_` and `sx_`. Check a rollback against the
  volumes and snapshots made since the upgrade.
- **Volumes of an earlier release are no longer served.** A volume named
  `vp_`, `vb_` or `vs_` is an ID that the plugin cannot have made: a pod
  that runs on it keeps running, but it is not attached again; DeleteVolume
  answers OK and leaves it on the appliance, and ControllerUnpublishVolume
  answers OK and leaves it attached to its target. A CreateVolume that is
  repeated across the upgrade makes a second volume under the new name. The
  NFS build is affected the same way. Such a volume stays on the appliance
  until someone removes it there, and can be renamed `v_<name>` to be used
  again.
- **Snapshot IDs of an earlier release are read as names.** One whose base64
  part holds `=`, `+` or `/` names no snapshot: its DeleteSnapshot answers OK
  and leaves the snapshot, and CreateVolume from it answers `NotFound`. One
  without them names the snapshot whose whole name it is, which can be a
  different one. A snapshot that an earlier release named `sp_`, `sb_` or
  `ss_` is listed under its name, and a VolumeSnapshotContent made by hand
  with that name brings it back.
- **ListSnapshots lists every snapshot of the pool** on a volume of the
  build's kind, each under its name, among them those that a person,
  another tool or an earlier release made. It leaves out a snapshot whose
  name, or whose volume's name, has more than 128 bytes, and one whose name
  ends in a space.
- **The iSCSI build refuses claims for ReadWriteMany and ReadOnlyMany**: it
  supports SINGLE_NODE_WRITER and SINGLE_NODE_READER_ONLY alone, and
  CreateVolume answers `InvalidArgument` to any other mode. The examples
  `deploy/example/nginx-pvc.yaml` and `deploy/dev/nginx-pvc.yaml` ask for
  ReadWriteOnce. The NFS build goes on serving the multi-node modes. Block
  volumes are refused by both builds.
- **ext4 is the only file system of the iSCSI build.** CreateVolume and
  ControllerPublishVolume answer `InvalidArgument` to a request that names
  another type, and NodeStageVolume `FailedPrecondition`, so a
  PersistentVolume whose `fsType` is ext3 or xfs is no longer attached or
  staged. A volume whose requests name no type is staged with the file
  system its disk holds, and is not grown. A request that names ext4 for a
  disk of another file system fails at NodeStageVolume, before anything is
  mounted. The example `deploy/example/pv-test.yaml` names ext4, where it
  named ext3.
- **ControllerPublishVolume looks its node up among the cluster's Node
  objects**, through the Kubernetes API, before it sends the appliance a
  request. A node that the cluster does not have gets `NotFound`, where a
  target was made before; this includes a node plugin started without
  `--nodeid`. While the API does not answer, or refuses the request, every
  publish answers `Unavailable` and names the node and the cause. The shipped
  ClusterRole already allows `get` on `nodes`.
- **The controller ends at start on a configuration it cannot use**, with
  `Unable to start: ...` and exit status 1, and its pod restarts until the
  configuration is corrected. This holds for a pool name of more than 12
  characters, a controller without `--config`, a configuration without the
  section of its build, `iscsi` or `nfs`, and, in the iSCSI build, an
  `endpoint` section that it cannot use (no address, an `idletimeout` or
  `retrydelay` that is not a duration, a `prot` other than `https`, a
  `cafile` that cannot be read), an `iscsi.iqn` that breaks its rules and an
  `iscsi.blocksize` that JovianDSS does not take. Before, it started and
  answered every call with the error, or served the pool. The NFS build
  still starts on an `endpoint` section that it cannot use, and answers
  every call that needs the appliance with the error. A node plugin whose
  `--iqnprefix` breaks the rules of `iscsi.iqn` ends at start too. The error
  names the setting.
- **Sizes of new volumes.** A volume made without a size is 1 GiB, a volume
  is at least 16 MiB, and its size is rounded up to whole blocks of
  `iscsi.blocksize` (64 KiB in the NFS build), within the limit of the
  request. CreateVolume answers the size that the appliance holds, and the
  volume's source. A volume made from a snapshot or cloned from a volume
  keeps its source's size and block size; the iSCSI build answers
  `OutOfRange` to a request for a larger one, also when it names ext4, and
  the NFS build grows it.
- **A claim of a decimal size for a volume made from a snapshot can be
  refused.** A claim of `1G` gets 1,000,013,824 bytes, whole blocks of
  64 KiB, and a snapshot of it reports that size as `restoreSize`. The
  provisioner refuses a claim of `1G` for a volume made from that snapshot,
  where it was provisioned before; in the iSCSI build the claim has to ask
  for the reported size. Ask for sizes in `Mi` or `Gi`.
- **Block size of new volumes.** New volumes take 64 KiB unless
  `iscsi.blocksize` says otherwise. On JovianDSS 2, whose default is 16 KiB,
  the volumes made after the upgrade differ in block size from those made
  before. A block size below 16 KiB can nearly double the space that a
  thick volume reserves (`docs/configuration.md`, "Block size and the size
  of a volume").
- `idletimeout` is 120 s when it is not set, where every request then failed;
  the example configurations set `120s`.
- The shipped controller manifests give `csi-attacher` `--timeout=60s` and
  `csi-provisioner` `--timeout=150s`.
- **The node container mounts the host's `/var/lib/kubelet`** with
  `mountPropagation: Bidirectional`, where it mounted
  `/var/lib/kubelet/pods`, so a staging mount is on the host and outlives a
  restart of the container. A volume staged by an earlier release loses its
  staging mount at the upgrade: drain each node, or restart the pods that use
  volumes of the plugin, when its node plugin is upgraded. The node plugin
  logs at `INFO`, where the manifest set `DEBUG`.
- Answers that change for the same request:
  - An ID that the plugin cannot have made: DeleteVolume, DeleteSnapshot and
    ControllerUnpublishVolume answer OK and log a Warn line that names the
    ID; ValidateVolumeCapabilities, ControllerPublishVolume and CreateVolume
    from such a source answer `NotFound`; ListSnapshots answers an empty
    list. They answered `InvalidArgument`. An ID with the plugin's prefix
    whose rest does not fit its form answers `InvalidArgument`; a `vb_` ID
    whose base32 did not decode got `Unknown`.
  - A snapshot ID that is any name, such as `s_`, is searched for, where it
    answered `InvalidArgument`.
  - CreateSnapshot answers `AlreadyExists` to a name that a snapshot of
    another volume has, where it made a second snapshot of that name, and
    makes a snapshot whose name is too long under an `sx_` name, where it
    answered `Internal`. A clone whose intermediate snapshot would have too
    long a name is made, where it answered `Internal`.
  - A REST failure without a code of its own answers `Internal`, where
    CreateVolume answered `Unknown`.
  - ValidateVolumeCapabilities confirms only the capabilities that the build
    supports, and otherwise confirms nothing and names what is not
    supported; a request without capabilities is answered for the default
    capability, where it got `InvalidArgument`. GetCapacity answers 0 for
    capabilities the build does not support.
  - ControllerPublishVolume answers `InvalidArgument`, and NodeStageVolume
    and NodePublishVolume `FailedPrecondition`, to an access mode or a
    capability the build does not support, where they went on. The node
    calls answer `InvalidArgument` to a capability without an access mode.
  - ListSnapshots with a snapshot ID and a source volume ID that together
    match no snapshot answers an empty list, where it answered
    `FailedPrecondition`.
  - A repeated NodeStageVolume or NodePublishVolume that differs from what
    is mounted answers `AlreadyExists`, where it answered OK; so does a
    repeated NodePublishVolume whose target path holds a mount of another
    volume.
  - NodeStageVolume of the iSCSI build answers `Internal` when no address of
    the target logs in, where it answered OK with nothing mounted, and
    `FailedPrecondition` when the target does not have the name that
    `--iqnprefix` gives. When the wait for the disk, or its read, runs out
    while the call still runs, it answers `DeadlineExceeded` and logs out.
  - NodeUnstageVolume answers `Internal` when a mount stays after the
    refused unmounts, or when a mount of another volume, or one whose owner
    cannot be told, covers the volume's.
  - NodeExpandVolume answers `Unimplemented`, where it answered OK without
    growing anything; NodeGetCapabilities lists STAGE_UNSTAGE_VOLUME alone.
  - DeleteSnapshot of the iSCSI build deletes only the clones made to attach
    the snapshot, named `se_`, `shv_` or `sj_`, and answers
    `FailedPrecondition` when another clone depends on it; it deleted every
    clone whose name starts with `s`. DeleteSnapshot of the NFS build deletes
    only the snapshots that the plugin named, `s_`, `sh_` and `sx_`, and
    answers `FailedPrecondition` for any other.
  - DeleteVolume of a clone in the iSCSI build also deletes the snapshot it
    was made from when that snapshot's name is in a volume's form, such as
    `v_…` or `vm_daily`, whoever made it.
  - A second call on a volume that another call holds answers `Aborted`.
- Every command that a node call runs, `iscsiadm`, `blkid`, `fsck`, `mkfs`,
  `mount` and `umount`, stops with the call, children included, where a
  command that hung outlived its call. A format cut short this way can leave
  a file system half made, which the next stage meets.
- A SINGLE_NODE_READER_ONLY volume, and one whose mount flags end with `ro`,
  is staged read-only, where it was staged writable.
- The plugin uses JovianDSS REST API v4 only, with no setting and no fallback:
  API v3 is abandoned. The appliance still serves v3, but the plugin no longer
  calls it. The oldest supported JovianDSS 1 release is `1.0up33.65410`; an
  older release, or one that serves a different API v4, stops working after
  the upgrade.
- **The certificate of the storage is checked by default.** A JovianDSS that
  presents a self-signed certificate, as it does until an administrator
  imports one, is refused after the upgrade until the `endpoint` section of
  the configuration sets `cafile`, to the certificate or its CA, or `insecure:
  true` (`docs/configuration.md`, "Certificate of the storage"). The plugin
  uses HTTPS only, with TLS 1.2 or newer, and follows no redirect; `prot` is
  no longer needed, and a value other than `https` is refused.
- A volume that has a snapshot is not deleted: `DeleteVolume` answers
  `FailedPrecondition` and names what is in the way, for iSCSI and NFS, where
  it answered `Internal` before. Leftover snapshots that the plugin made
  itself while cloning are removed first.
- `ListVolumes` and `ListSnapshots` read the whole list of the storage on
  every call and resume after the last name returned. A `next_token` of an
  earlier build is refused with `Aborted`, as is any token the plugin did not
  issue for that list; a negative `max_entries` is answered `InvalidArgument`.
  A call returns `max_entries` entries whenever that many follow.
- Volume and snapshot IDs of a CSI request are checked against the names the
  storage takes before any request is sent. The name the plugin gives a new volume, which is also its CSI ID, has
  128 characters at most; a volume that an earlier build made under a longer
  name is no longer found by its CSI name.
- `iscsi.iqn` is checked at start: lower case letters, digits, `.`, `:` and
  `-`, and 155 characters at most.
- Errors of the storage are recognised by status, class, errno and message
  for each request, from the replies recorded on JovianDSS 1 with API v4: a
  missing pool, a failed login, a name that is too long, a full pool on the
  NAS volume create, and a repeated snapshot or share create among them. An
  error the plugin does not know is reported with everything the storage
  sent, and logged once.
- The iSCSI deletes send `force_umount: false`.
- The configuration guides describe the keys the code reads: `pool` is a key
  of the top level, the log file key is `logfile`, only the first address of
  `endpoint.addrs` is used.
- Node plugin reworked: new stage and publish code on `k8s.io/mount-utils`, and
  a different error code when a volume cannot be attached.
- Container images are built from CentOS Stream 9 instead of Ubuntu.
- CSI sidecars are pulled from `registry.k8s.io/sig-storage` (csi-provisioner
  v2.1.2, csi-attacher v3.1.0, csi-node-driver-registrar v1.2.0), because
  `quay.io/k8scsi` no longer serves them.
- Internal packages are imported by the full module path
  `github.com/open-e/joviandss-kubernetescsi`; the `go` directive is 1.26.
- `google.golang.org/grpc` v1.57.1 to v1.63.2.
- Documentation lives in `docs/`; the duplicate `doc/` folder was removed.

### Removed

- The old driver code, replaced by the shared driver interface with one
  implementation per protocol.

### Fixed

- NFS `DeleteVolume` destroyed every snapshot of the volume: the storage
  deletes a NAS volume together with its snapshots, and the plugin did not
  look first.
- The clean-up of the snapshots that the plugin makes while cloning deleted a
  snapshot without asking whether it had clones; on NFS the storage then
  deletes the clones with it. The clones are read first.
- A repeated NFS `CreateVolume` failed for ever on "Share already exists".
  An existing share is taken when its path is the volume's own.
- `ControllerUnpublishVolume` left the target behind when the volume was no
  longer attached to it.
- A volume with a leftover clone snapshot could never be deleted.
- The lists of one volume's snapshots returned nothing on iSCSI and failed on
  NFS; the lists of all snapshots mixed the snapshots of zvols and of NAS
  volumes.
- The controller crashed on any `starting_token` that was not empty, on a
  request that got no reply (an address that does not resolve, a refused
  connection, a timeout), on a failed reply without an error body, and on a
  bad `endpoint` configuration.
- Every iSCSI `DeleteSnapshot` that succeeded crashed the controller.
- The controller crashed in `ValidateVolumeCapabilities` on a capability
  without an access mode, in `ListSnapshots` with a snapshot ID, in
  `ListVolumes` on the source of a clone, on a snapshot without a name, and
  in its setup when it was started without `--config`; the node crashed in
  `NodeStageVolume` on a request without a capability.
- `NodeStageVolume` formatted the device of a block capability.
- `NodePublishVolume` left its target path behind when the bind failed, and
  `NodeUnpublishVolume` left the target path.
- A plain name read back lost its underscores.
- A stage whose session an earlier attempt left answered without a mount,
  and the disk was taken as soon as its link showed, without a wait or a
  read; a disk whose first 4 KiB did not read could be formatted.

### Security

- Request bodies, which can hold a CHAP password, request headers, which hold
  the REST password, and whole CSI requests are no longer logged at any
  level.
- Names put into a REST path are escaped, and an empty name, `.` and `..` are
  refused, so that an ID from a CSI request cannot address another object.
- `golang.org/x/net` (v0.24.0) and `google.golang.org/grpc` updated against
  the HTTP/2 Rapid Reset attack on the gRPC server (#6).
- `NodeStageVolume` no longer logs the mount flags of a capability, which
  come from a StorageClass and can hold a password; the node manifests had
  the log level `DEBUG`, at which it logged them.

## [1.1.0] - 2024-04-12

The only version with notes on GitHub, published as "v1.1.0 major code rework"
and marked as a pre-release. The published notes, verbatim:

> - Improvements: Reduce volume creation and deletion time
> - Support: Adds support of TalosOS Linux. JovianDSS supported up to 1.0up30.53
> - Breaking Changes: Volume snapshots and clones have to be deleted before
>   volume itself can be deleted
> - Caution: Was not tested on many linux distributions

From the commits (pull request #5, "Major driver rework", squashed):

### Added

- Talos Linux support.
- From the v1.0.3 branch: the `jdss-csi-cli` command-line tool
  (`app/jdss-csi-cli`, `cmd/controller`, `cmd/node`) to create, delete, list,
  publish and unpublish volumes and snapshots against a running controller;
  controller and node plugin code separated; REST reply types in
  `pkg/rest/types.go`.

### Changed

- Volume naming scheme.
- The node plugin uses the `iscsid` provided by the host machine.
- Services moved to a dedicated Kubernetes namespace.
- Code refactored; documentation extended.

### Removed

- Reverting a volume to a snapshot.

### Fixed

- Target name transfer through the publish context.

### Security

- The dependency update of v1.0.2 (`google.golang.org/grpc` v1.57.1,
  `golang.org/x/net` v0.17.0), as a separate commit on this line.

## [1.0.3] - 2024-03-19

No GitHub release. Tagged on a development branch of nineteen commits
(October 2023 to March 2024, most titled "intermediate"); not an ancestor of
`master`. Its work reached `master` squashed into v1.1.0. It does not contain
the dependency update of v1.0.2.

### Added

- `jdss-csi-cli` command-line tool.
- REST reply types in `pkg/rest/types.go`.

### Changed

- Controller and node plugin code separated.
- Ubuntu container updated.

## [1.0.2] - 2023-10-30

No GitHub release. Everything since v1.0 on the main line:

### Changed

- Go modules: `go.mod` and `go.sum` added (#3); module name fixed and
  versioned.
- Code style fixes.

### Fixed

- Configuration file names.
- Deployment files.

### Security

- Dependencies updated for a security vulnerability: `google.golang.org/grpc`
  v1.57.0 to v1.57.1, `golang.org/x/net` v0.14.0 to v0.17.0,
  `github.com/golang/protobuf` replaced by `google.golang.org/protobuf` v1.31.0.

## [1.0] - 2020-05-31

No GitHub release. Initial import of the plugin ("Repository reinit") with an
unimplemented `ControllerGetVolume`. There is no v1.0.1 tag.

[Unreleased]: https://github.com/open-e/joviandss-kubernetescsi/compare/v1.1.0...master
[1.1.0]: https://github.com/open-e/joviandss-kubernetescsi/compare/v1.0.3...v1.1.0
[1.0.3]: https://github.com/open-e/joviandss-kubernetescsi/compare/v1.0.2...v1.0.3
[1.0.2]: https://github.com/open-e/joviandss-kubernetescsi/compare/v1.0...v1.0.2
[1.0]: https://github.com/open-e/joviandss-kubernetescsi/tree/v1.0
