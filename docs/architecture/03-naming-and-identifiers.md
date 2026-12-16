# 03. Naming and identifiers

The plugin keeps no database. Every object on the appliance is named so
that the CSI request can be mapped to it, and the name can be turned back
into what Kubernetes knows. This is the key to understanding idempotency,
listing and clones.

Since ADR 0003 the names follow the format of the JovianDSS plugin for
Proxmox. `pkg/common/names.go` builds and reads every name,
`pkg/common/ids.go` and `pkg/driver/ids.go` read the IDs of a request, and
`pkg/driver/intermediate.go` names the intermediate snapshot of a clone.
The user's view is `docs/volume-and-snapshot-naming.md`.

## Volumes: `VolumeDesc` (`pkg/driver/lunid.go`)

A CSI `CreateVolumeRequest.name` (for example `pvc-ns-1234…`) becomes the
**VDS**, the "volume descriptor string". The VDS is the zvol or NAS volume
name on JovianDSS and also the CSI `volume_id`.
`ApplianceName("v", name, MaxVolumeName)` picks the form:

| Prefix | When | VDS | Reversible? |
|---|---|---|---|
| `v_` | name matches `^[A-Za-z0-9_-]+$` and the VDS has ≤ 128 chars | `v_<name>` | yes, underscores kept |
| `vh_` | other names whose VDS has ≤ 128 chars | `vh_<name, each other char as _>_<JBase32(name)>` (`=` → `-`) | yes, from the base32 part |
| `vx_` | a VDS that would have > 128 chars | `vx_<SHA256(name) in upper-case hex>` | no, `Name()` returns the VDS |

- `NewVolumeDescFromName(name)` is used by CreateVolume.
- `NewVolumeDescFromVDS(vds)` reads a name on the appliance back
  (`CSINameOf`): one of the three forms, of at most 128 characters
  (`MaxReadName`). `NewVolumeDescFromCSIID` (`pkg/driver/ids.go`) reads the
  volume ID of a request through `jcom.ReadID`. The CSI volume ID **is**
  the VDS.
- An ID in no plugin form, `vp_`, `vb_` and `vs_` of earlier releases
  among them, is `IDNotOurs`: the call answers as for a missing object
  (DeleteVolume and ControllerUnpublishVolume OK with a Warn line,
  ControllerPublishVolume, ValidateVolumeCapabilities and a CreateVolume
  from it NotFound), and sends no request. A plugin prefix whose rest does
  not fit its form is `IDBadForm`: InvalidArgument.
- `IsVDS(s)` still tests `s[0] == 'v'`; the NFS driver uses it on clone
  names.
- Pre-provisioned volumes: rename an existing zvol to `v_<name>` and use
  that as `volumeHandle` in a static PV (README, "NGINX app with PV").

## Snapshots: `SnapshotDesc` (`pkg/driver/snapid.go`)

A CSI snapshot name becomes the **SDS**, the ZFS snapshot name on the
source volume, by `ApplianceName("s", name, MaxSnapshotName)`: `s_`, `sh_`
or `sx_`, in the same three forms, with a limit of 113 characters, so that
`<pool>/<volume>@<snapshot>` stays within the 255 that JovianDSS takes for a
pool of 12 characters (checked at setup).

The **CSI snapshot ID is the SDS alone**, the snapshot's name on JovianDSS:

```
s_snapshot-1
```

- The REST paths are `volumes/<vds>/snapshots/<sds>`, so a call on a
  snapshot ID first finds the volume: `SnapshotByID` searches the pool's
  snapshots for that exact name (`search=<name>`, `per_page=0`, one reply),
  and takes the first match on a volume of the build's kind. CreateVolume
  tries the search 7 times, 1 s apart; DeleteSnapshot and ListSnapshots
  once.
- `jcom.ReadSnapshotID` takes any name of ≤ 128 bytes of
  `[A-Za-z0-9_.: -]`, other than `.` and `..`, so a snapshot that the
  plugin did not name has its exact name as ID. Any other ID is
  `IDNotOurs`.
- ListSnapshots lists every snapshot of the pool on a volume of the build's
  kind, under its name, except those that `SnapshotListed` refuses: a name
  of > 128 bytes or one ending in a space, or a volume name that is not a
  plain name of ≤ 128 bytes.
- CreateSnapshot searches the pool first, and answers AlreadyExists when a
  snapshot of another volume has the name.
- A snapshot ID of an earlier release, `<SDS>_<base64(VDS)>`, is read as a
  name: with `=`, `+` or `/` it names no snapshot; without them it names the
  snapshot whose whole name it is.
- `IsSDS(s)` tests `s[0] == 's'`; the NFS driver uses it on clone names.
  `DeletableSnapshot` lets the NFS build delete only `s_`, `sh_` and `sx_`.

## Clones and intermediate snapshots

- **Clone from a snapshot** (`VolumeContentSource.snapshot`): the plugin
  clones `<src-vds>@<sds>` into the new VDS. No extra objects are made.
- **Clone from a volume** (`VolumeContentSource.volume`): ZFS can only
  clone a snapshot, so the plugin first creates an **intermediate
  snapshot** on the source volume, **named after the new volume's VDS**
  (`v_<new>`), or `vx_<SHA256 of the new CSI name>` when
  `<pool>/<src>@<new>` would pass 255 characters
  (`IntermediateSnapshotName`). It then clones it to `v_<new>`.
  - Because the name starts with `v`, the driver can tell intermediate
    snapshots (`v…`) from CSI snapshots (`s…`) on the source.
  - When the source is deleted and turns out to be busy,
    `cleanIntermediateSnapshots` deletes every snapshot without clones
    whose name `NewVolumeDescFromVDS` reads (`v_`, `vh_`, `vx_`) and
    reports the rest as dependants.
  - DeleteVolume of a clone in the iSCSI build deletes the snapshot it was
    made from when `IsIntermediateSnapshotName` (`^v[a-z]*_`) takes it,
    whoever made it.
  - `VolumeComply` checks whether an existing volume matches the request
    by reading its ZFS `origin` and comparing it to the requested source
    (`IsIntermediateSnapshotOf` for a volume source). This is how a
    CreateVolume retry becomes idempotent.

```mermaid
flowchart LR
  A["zvol v_src"] -- "snapshot v_new<br/>(intermediate)" --> S(("v_src@v_new"))
  S -- clone --> B["zvol v_new"]
  A -- "snapshot s_daily<br/>(CSI)" --> U(("v_src@s_daily"))
  U -- clone --> C["zvol v_from-daily"]
```

## iSCSI target names (`pkg/driver/targetid.go`, `iscsi_driver.go`)

```
IQN    = <iqn prefix>:<hex(sha256(VDS))>     e.g. iqn.csi.2019-04:3f9a…
target = <hex(sha256(VDS))>                  (publish_context["target"])
LUN    = 0
```

- The IQN prefix is `iscsi.iqn` from the config, with the default
  `iqn.csi.2019-04`, checked at setup (`CheckIQNPrefix`). The node gets
  the same prefix from its flag `--iqnprefix`: NodeStageVolume answers
  FailedPrecondition when the target in the publish context is not
  `jcom.TargetName(--iqnprefix, volume ID)`, and NodeUnstageVolume logs out
  of that target.
- There is one target per volume. The target exists only while the
  volume is published, and it does not depend on which node it is
  published to. ControllerPublishVolume looks `node_id` up among the
  cluster's Node objects (`pkg/controller/nodes.go`): NotFound when the
  cluster has no such node, Unavailable when the Kubernetes API does not
  answer or refuses. It sets no initiator ACL and no CHAP, so any initiator
  that can reach the portal can log in.
- The publish context sent to the node is `{iqn, target, lun, addrs,
  port, fs_type}`. `addrs` and `port` come from the `iscsi:` config
  section, `port` 3260 when none is set; `fs_type` is `ext4`, or
  `undefined` when the request names no type.

## NFS share names (`nfs_driver.go`)

```
NAS volume  = <pool>/<VDS>
share name  = <VDS>
share path  = <pool>/<VDS>/<VDS>     (JovianDSS share path syntax)
mount       = <addr>:/<VDS>          (publish_context["share_path"] = "/<VDS>")
```

- The share is created together with the volume, in CreateVolume and in
  both clone paths, and not on publish.
- The share is created with `nfs.enabled`, `all_squash` and `active`. No
  client IP restriction is set.
- The publish context is `{protocol_type: "NFS", read_only: "wt"|"ro",
  share_path, addrs}`.
- On delete, only the NAS volume is deleted. The code assumes that the
  appliance removes the share with it (`deleteNASVolAndShare` has no share
  call).

## Size rules

- The minimum volume size is 16 MiB; a volume made without a required size
  is 1 GiB.
- A volume made without a source is rounded up to whole blocks of
  `iscsi.blocksize` (64 KiB by default; 64 KiB in the NFS build), the
  largest such size within `limit`; OutOfRange for a range that holds none,
  above 1 EiB, or with a limit under 16 MiB. The iSCSI build sends the
  block size with each create.
- NFS: `reservation` is set to the rounded size (if it is > 16 MiB) and
  `quota` to `limit` (if it is ≥ 16 MiB).
- A volume made from a snapshot or cloned from a volume keeps its source's
  size and block size. `sourceFits` answers OutOfRange to a limit below
  the source's size and, in the iSCSI build, to any required size above it
  (the controller cannot be sure that the file system grows); the NFS
  build grows the volume with ResizeVolume to whole blocks.
- CreateVolume answers the size read back from the appliance (for a NAS
  volume, its quota), and a snapshot reports its volume's size.

## Listing tokens (`pkg/driver/snaptoken.go`)

```
"<page>_<dc>"              start of a page
"<page>_<dc>_<basedid>"    resume inside a page, after entry basedid
```

- `page` is the REST `?page=` value.
- `dc` is a random `_dc=` cache-buster, so that the appliance returns a
  consistent listing across pages.
- `basedid` is the base64 of the entry name (`restwrappers.go`).

Parsing a non-empty token crashes today (review C2), and the paging logic
has several more defects (review K2). Treat pagination as broken.
