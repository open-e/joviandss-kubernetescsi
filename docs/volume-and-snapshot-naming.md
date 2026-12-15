# Volume and snapshot names in the JovianDSS CSI plugin

This guide explains how the volumes and snapshots you create in Kubernetes
get their names on JovianDSS, how to read those names when you look at the
pool, and which ID Kubernetes keeps for each. It describes the plugin as it
is in `pkg/common/names.go`, `pkg/common/ids.go`,
`pkg/driver/intermediate.go` and the two drivers, `iscsi_driver.go` and
`nfs_driver.go`; the names are the same in the iSCSI and the NFS build. They
follow the format of the JovianDSS plugin for Proxmox, so both plugins name a
volume and a snapshot the same way.

## The big picture

The plugin keeps no database. The name of an object on JovianDSS is the only
link between that object and Kubernetes, so the plugin builds every name from
what Kubernetes asked for, and the name is the ID that Kubernetes keeps.

When you create a PersistentVolumeClaim:

1. **Kubernetes** asks for a volume named, for example,
   `pvc-ns-5f3a1c2e-7b9d-4c1a-8e2f-0a1b2c3d4e5f`.
2. **JovianDSS** stores it as `v_pvc-ns-5f3a1c2e-7b9d-4c1a-8e2f-0a1b2c3d4e5f`.
3. **Kubernetes** gets that same JovianDSS name back as the volume's ID, and
   passes it to the plugin in every later call: attach, mount, snapshot,
   delete.

A snapshot works the same way: its ID is its name on JovianDSS, and nothing
else.

## How Kubernetes names volumes and snapshots

You do not choose these names; the sidecars of the plugin's deployment do:

- **Volumes:** the provisioner names each volume after its claim:
  `<prefix>-<claim's UID>`. The plugin's manifests set the prefix to `pvc-ns`
  (`--volume-name-prefix=pvc-ns` in `deploy/joviandss/*/joviandss-csi-controller.yaml`),
  so a volume is called `pvc-ns-5f3a1c2e-7b9d-4c1a-8e2f-0a1b2c3d4e5f`.
- **Snapshots:** the snapshotter names each snapshot after its
  VolumeSnapshot: `snapshot-<UID>`, for example
  `snapshot-9c2d4e6f-1a3b-4c5d-8e7f-a1b2c3d4e5f6`.
- **Static volumes:** a PersistentVolume you write by hand carries the name
  of an existing JovianDSS volume in `spec.csi.volumeHandle` (see
  [Using a volume that already exists](#using-a-volume-that-already-exists)).
- **Static snapshots:** a VolumeSnapshotContent, the object in which
  Kubernetes keeps a snapshot's ID, that you write by hand carries the name
  of an existing JovianDSS snapshot in `spec.source.snapshotHandle` (see
  [Using a snapshot that already exists](#using-a-snapshot-that-already-exists)).

The names Kubernetes generates hold only letters, digits and dashes, so they
always take the plain forms below.

## What JovianDSS allows in a name

- **A volume's name:** letters a-z and A-Z, digits 0-9, underscore (`_`) and
  dash (`-`). Periods, spaces, slashes and every other symbol are refused.
- **A snapshot's name:** the same, and also period (`.`), colon (`:`) and
  space.
- **Length:** CSI allows an ID of at most 128 bytes, and the plugin's IDs are
  names on JovianDSS. So the plugin gives a volume a name of at most 128
  characters, and reads no volume or snapshot name of its own forms that has
  more. It gives a snapshot a name of at most 113 characters: JovianDSS takes
  a snapshot only when its full name, `<pool>/<volume>@<snapshot>`, has at
  most 255 characters, and 12 + 1 + 128 + 1 + 113 is 255. That is why the
  name of the pool has at most 12 characters (see the key `pool` in the
  [configuration guide](configuration.md)).

## Volume names

The plugin picks one of three forms, by what the Kubernetes name holds. A
prefix tells them apart.

### Plain names (`v_`)

A name that holds only ASCII letters and digits, `_` and `-`, and has at most
126 characters, gets `v_` in front of it. The name on JovianDSS then has at
most 128 characters.

- Kubernetes asks for `pvc-ns-5f3a1c2e-7b9d-4c1a-8e2f-0a1b2c3d4e5f`
- JovianDSS stores `v_pvc-ns-5f3a1c2e-7b9d-4c1a-8e2f-0a1b2c3d4e5f`

This is the form of every volume the provisioner creates. Read back, the name
keeps its underscores: `v_my_volume` is the volume `my_volume` in the
plugin's messages.

### Sanitized names (`vh_`)

A name with any other character is written as `vh_`, then the name with each
such character replaced by `_`, then `_` and the name in base32. Base32 writes
any bytes with the letters A-Z and the digits 2-7 alone; the plugin writes
each `=` that base32 adds at the end as `-`.

- A name `nginx data.1` (a space and a period)
- JovianDSS stores `vh_nginx_data_1_NZTWS3TYEBSGC5DBFYYQ----`

The original name is decoded from the base32 part. The plugin reads such a
name only when that part gives back exactly the name before it. A name of
ASCII characters fits this form up to 45 characters.

### Hash names (`vx_`)

A name too long for either form above is replaced by `vx_` and its SHA-256
hash in upper-case hexadecimal, 67 characters in all. A SHA-256 hash is a
fixed-length fingerprint of a text, and cannot be turned back into the text.

- A name of 130 characters, `aaa…a`
- JovianDSS stores
  `vx_1E3C4F4750C8C29BBFA9CED317788176B156D342E57F7777F62FD7221A44312F`

In the plugin's messages such a volume appears under its JovianDSS name.

### The volume ID is the JovianDSS name

The volume ID Kubernetes keeps in the PersistentVolume
(`spec.csi.volumeHandle`) is the JovianDSS name itself, prefix included. The
plugin reads only the three forms above, and asks JovianDSS nothing about
any other ID:

- An ID with another prefix, such as `vp_` of an earlier release, is one the
  plugin cannot have made. The call answers as for a volume that does not
  exist: DeleteVolume and ControllerUnpublishVolume answer OK and log a Warn
  line that names the ID; ControllerPublishVolume,
  ValidateVolumeCapabilities and a CreateVolume from that volume answer
  NotFound.
- An ID with `v_`, `vh_` or `vx_` whose rest does not fit its form, or with
  more than 128 bytes, is answered InvalidArgument.

## Snapshot names

Snapshots use the same three forms, with `s` prefixes. A snapshot's name has
at most 113 characters, so a plain name takes up to 111 characters behind
its prefix, and a sanitized one up to 40 ASCII characters.

| Form | Prefix | Example |
|---|---|---|
| plain | `s_` | `s_snapshot-9c2d4e6f-1a3b-4c5d-8e7f-a1b2c3d4e5f6` |
| sanitized | `sh_` | `sh_before_upgrade_MJSWM33SMUQHK4DHOJQWIZI-` for `before upgrade` |
| hash | `sx_` | `sx_<SHA-256 in upper-case hex>` |

The form depends on the Kubernetes name alone, so one name gives one snapshot
name on every volume. On JovianDSS the snapshot belongs to its volume:
`v_pvc-ns-5f3a1c2e-…@s_snapshot-9c2d4e6f-…`. CreateSnapshot refuses, with
AlreadyExists, a name that a snapshot of another volume of the pool already
has.

### The snapshot ID

A snapshot's ID is its name on JovianDSS, and nothing else:

```
s_snapshot-9c2d4e6f-1a3b-4c5d-8e7f-a1b2c3d4e5f6
```

With the names Kubernetes generates the ID has 47 characters. It does not
name the volume. JovianDSS reaches a snapshot only through its volume, so a
call that gets a snapshot ID first searches the pool's snapshots for that
exact name, and then acts on the snapshot it found and on its volume.

**A snapshot that the plugin did not name has its exact name on JovianDSS as
its ID**, whoever made it: a person, another tool, or an earlier release of
the plugin. A snapshot `autosnap_2026-12-01_daily` has the ID
`autosnap_2026-12-01_daily`, and one called `before upgrade:1` has the ID
`before upgrade:1`. The plugin never turns a name into another ID: the ID
`sx_<hash>` names only a snapshot whose name on JovianDSS is `sx_<hash>`.

ListSnapshots lists every snapshot of the pool that is on a volume of the
build's kind, a zvol (a ZFS volume, the block device of the iSCSI build) or a
NAS volume (a ZFS file system, the share of the NFS build). Each entry has
its name as its ID, and its volume's name as its source volume ID. The list
leaves a snapshot out when:

- its name has more than 128 bytes. JovianDSS cannot rename a snapshot, so
  such a snapshot cannot be used through CSI;
- its name ends in a space. JovianDSS can neither read nor delete such a
  snapshot by its name;
- its volume's name has more than 128 bytes. Such a volume has no ID either.
  It and its snapshots can be used only once an operator renames the volume
  on JovianDSS;
- a name holds a character that JovianDSS does not take there.

**Two snapshots of one name share an ID.** JovianDSS keeps a snapshot's name
unique only within its volume. When two volumes each have a snapshot of one
name, ListSnapshots lists that ID once for each, and a call with that ID acts
on the first one the search returns. The plugin makes no such pair itself,
but a tool that snapshots several volumes at once under one name does.

## Clones

A clone is a new volume, named like any other: after the name Kubernetes
asked for, `v_<name>` for a generated one.

- **A volume made from a snapshot** (a claim whose `dataSource` is a
  VolumeSnapshot): the plugin clones the snapshot straight into the new
  volume.
- **A volume made from a volume** (a claim with another claim as its
  `dataSource`): ZFS can clone only a snapshot, so the plugin first snapshots
  the source volume under the **new volume's name**, then clones that
  snapshot. This *intermediate snapshot* stays on the source while the clone
  depends on it. When its full name, `<pool>/<source>@<new volume>`, would
  have more than 255 characters, it takes the hash form instead: `vx_` and
  the SHA-256 of the new volume's Kubernetes name. ListSnapshots lists it
  under its name, as any snapshot.

```mermaid
flowchart LR
  A["volume v_pvc-ns-A"] -- "intermediate snapshot<br/>named like the new volume" --> I(("v_pvc-ns-A@v_pvc-ns-B"))
  I -- clone --> B["volume v_pvc-ns-B"]
  A -- "CSI snapshot" --> S(("v_pvc-ns-A@s_snapshot-X"))
  S -- clone --> C["volume v_pvc-ns-C"]
```

In the iSCSI build, deleting a clone also deletes the snapshot it was made
from when that snapshot's name is in a volume's form: see
[How the plugin recognises its own objects](#how-the-plugin-recognises-its-own-objects).

When you delete a volume that still has snapshots, the plugin first deletes
those of its snapshots whose names are in its own volume forms, `v_`, `vh_`
and `vx_`, and that no clone depends on. If snapshots remain, the delete is
refused with FailedPrecondition and a message naming what is in the way: the
volumes cloned from it, its CSI snapshots, and any other snapshots.

## iSCSI targets

The iSCSI build makes one target for each volume when the volume is attached
to a node, and deletes it when the volume is detached. The target's name, its
IQN (iSCSI qualified name), is built from the volume's name, not from the
node:

```
IQN    = <prefix>:<SHA-256 of the volume's JovianDSS name, lower-case hex>
         iqn.csi.2019-04:2c0f362630644b6595a4f3815d3ce3993aef62380396a9bfbd4c90d4ef1888de
LUN    = 0
```

- The prefix is `iscsi.iqn` in the plugin's configuration, `iqn.csi.2019-04`
  when it is not set. It may hold only a-z, 0-9, `.`, `:` and `-`, must
  start and end with a letter or digit, and must leave room for `:` and the
  64 characters of the hash within 220 characters
  (`CheckIQNPrefix`, `pkg/common/common.go`).
- The node plugin learns the prefix from its own flag `--iqnprefix`, which
  must hold the same value. A stage checks that the target it is given has
  the name `<--iqnprefix>:<hash of the volume ID>`, and answers
  FailedPrecondition when it does not. An unstage logs out of that one
  target alone. See the [installation guide](install.md#flags-of-the-node-plugin).
- Two configurations of the plugin with the same prefix give the targets of
  two volumes of the same name one name, so give each configuration a prefix
  of its own.
- The volume itself, the zvol, is the target's LUN 0 (logical unit number).

## NFS shares

The NFS build makes a NAS volume and an NFS share for each volume, both under
the volume's JovianDSS name:

```
NAS volume  = <pool>/<name>
share       = <name>, with the path <pool>/<name>/<name>
mounted as  = <address>:/<name>
```

The share is made with the volume. On delete the plugin deletes the NAS
volume only (its share delete is commented out, `pkg/driver/nfs_driver.go:312`);
whether JovianDSS removes the share with it is not recorded.

## Node IDs

A node is known to the plugin by its Kubernetes node name. The node plugin's
manifests pass it in with `--nodeid=$(KUBE_NODE_NAME)`, taken from
`spec.nodeName` (`deploy/joviandss/iscsi/joviandss-csi-node.yaml`). Started
without `--nodeid`, the node plugin makes an ID of its own from a hash of
the host name and `/etc/machine-id` (`pkg/node/host.go`).
ControllerPublishVolume looks the node ID up among the cluster's Node
objects, and answers NotFound when the cluster has no node of that name, so
a node with an ID of its own gets no volume.

## Using a volume that already exists

To give Kubernetes a volume made outside it, for example a zvol called
`pv-test`:

1. Rename it on JovianDSS to `v_pv-test`. The part after `v_` may hold only
   ASCII letters and digits, `_` and `-`, and the whole name has at most 128
   characters. A volume whose name on JovianDSS has more than 128 bytes has
   no ID until it is renamed there.
2. Write a PersistentVolume whose `spec.csi.volumeHandle` is `v_pv-test`.
   The examples are `deploy/example/pv-test.yaml` for the iSCSI build and
   `deploy/example/nfs/pv-test.yaml` for the NFS build.

In the iSCSI build, ext4 is the only file system type that a request can
name, and the only one that the node formats and grows. The example names
`fsType: ext4`: a zvol that holds no file system is formatted as ext4 at its
first stage, and one that holds ext4 is mounted. A zvol that holds another
file system, such as XFS, is staged only when neither the PersistentVolume
(`spec.csi.fsType`) nor its StorageClass names a file system type: take the
`fsType` line out. The node then mounts the file system that the disk holds,
adds no mount option of that type's own, and does not grow it.

## Using a snapshot that already exists

A snapshot that the plugin did not name, such as one a person or another
tool made on JovianDSS, or one of an earlier release of the plugin, has its
exact name on JovianDSS as its ID (see [The snapshot ID](#the-snapshot-id)).
Kubernetes learns of it from a VolumeSnapshotContent made by hand with that
name, and a VolumeSnapshot bound to it. For the snapshot
`v_pv-test@autosnap_2026-12-01_daily` of the iSCSI build:

```yaml
apiVersion: snapshot.storage.k8s.io/v1
kind: VolumeSnapshotContent
metadata:
  name: autosnap-daily-content
spec:
  deletionPolicy: Retain
  driver: iscsi.csi.joviandss.open-e.com
  source:
    snapshotHandle: autosnap_2026-12-01_daily
  volumeSnapshotRef:
    name: autosnap-daily
    namespace: default
---
apiVersion: snapshot.storage.k8s.io/v1
kind: VolumeSnapshot
metadata:
  name: autosnap-daily
  namespace: default
spec:
  source:
    volumeSnapshotContentName: autosnap-daily-content
```

A claim can then name the VolumeSnapshot `autosnap-daily` as its
`dataSource`. With `deletionPolicy: Retain` the snapshot stays on JovianDSS
when the VolumeSnapshot is deleted; with `Delete`, the iSCSI build deletes it.
The NFS build deletes only the snapshots that the plugin named, and answers
FailedPrecondition for any other, so give such a VolumeSnapshotContent
`Retain` there.

Mind three things:

- The snapshot's name, and its volume's name, have at most 128 bytes, and
  the snapshot's name does not end in a space. Otherwise the snapshot has no
  ID.
- When another volume has a snapshot of the same name, the plugin acts on the
  first of the two that the search of the pool returns.
- **A snapshot whose name is in a volume's form is deleted with the last
  volume made from it.** A volume's form is `v`, then lower-case letters or
  none, then `_`: `v_base`, `vh_…` and `vx_…`, but also `vm_daily`, `vb_x` or
  `vacation_2026`. In the iSCSI build, DeleteVolume of a volume made from such
  a snapshot takes it for the intermediate snapshot of a clone, and deletes
  it too, whoever made it. While other volumes made from it remain, JovianDSS
  refuses that delete: the DeleteVolume answers FailedPrecondition once,
  though its own volume is gone, and its retry answers OK. JovianDSS cannot
  rename a snapshot, so do not make volumes from such a snapshot through the
  plugin unless it may go with them.

## Names of an earlier release

Earlier releases named a volume `vp_<name>`, `vb_<base32 of the name>` or
`vs_<SHA-256 of the name>`, and a snapshot `sp_`, `sb_` or `ss_` in the same
way. This release reads none of these forms as its own:

- **A volume named `vp_`, `vb_` or `vs_` is no longer served.** Its ID is one
  the plugin cannot have made (see
  [The volume ID is the JovianDSS name](#the-volume-id-is-the-joviandss-name)).
  The volume stays on the appliance until someone removes it there.
- **A snapshot named `sp_`, `sb_` or `ss_` is listed under its name**, as any
  snapshot that the plugin did not name, and a VolumeSnapshotContent made by
  hand with that name brings it back (see
  [Using a snapshot that already exists](#using-a-snapshot-that-already-exists)).
- **A snapshot ID of an earlier release is read as a name.** That ID was the
  snapshot's name, `_` and the base64 of its volume's name (base64 writes
  bytes with letters, digits, `+`, `/` and `=`), such as `sp_daily_dnBfYWJj`
  for `vp_abc@sp_daily`. An ID whose base64 part holds `=`, `+` or `/` names
  no snapshot; one without them names the snapshot whose whole name it is,
  which can be a different one.

The upgrade notes of the [iSCSI](install.md#upgrade-from-an-earlier-release)
and [NFS](install-nfs.md#upgrade-from-an-earlier-release) installation guides
say how to find such volumes and IDs before the upgrade.

## How the plugin recognises its own objects

The plugin judges an object by its name alone:

| The name | What the plugin takes it for |
|---|---|
| `v_`, `vh_` or `vx_`, in its form | a volume of the plugin, which ListVolumes lists; as a snapshot of a volume, an intermediate snapshot that DeleteVolume of its volume deletes when no clone depends on it |
| `v`, lower-case letters or none, `_`: `v_…`, `vh_…`, `vx_…`, `vm_daily`, `vacation_2026` | as the snapshot a volume was made from, in the iSCSI build: the intermediate snapshot of that volume, deleted with it |
| `s_`, `sh_` or `sx_`, in its form | a snapshot the plugin named; the only snapshots that the NFS build deletes |
| `se_`, `shv_` or `sj_`, in its form, as a clone of a snapshot | a clone made to attach that snapshot, which the iSCSI build deletes with the snapshot |
| any other snapshot name | a snapshot that the plugin did not name, listed under its name |

Two consequences you should know:

- **Deleting a snapshot deletes only the clones made to attach it.** In the
  iSCSI build, when volumes were cloned from a snapshot, the plugin deletes
  the clones named `se_`, `shv_` or `sj_` in their forms, which a tool makes
  to attach a snapshot (the JovianDSS plugin for Proxmox makes such clones),
  and nothing else. When any other clone depends on the snapshot, the delete
  answers FailedPrecondition and names the clones in the way.
- **Deleting a volume can delete snapshots named like volumes.** A snapshot
  you make by hand on a plugin volume under a name starting with `v_`, `vh_`
  or `vx_` counts as intermediate, and is deleted with the volume when no
  clone depends on it. In the iSCSI build, a snapshot of any name in a
  volume's form that a volume was made from goes with the last such volume,
  as [Using a snapshot that already exists](#using-a-snapshot-that-already-exists)
  says.

## Quick reference

| You see | It is |
|---|---|
| `v_<name>` | a volume; `<name>` is what Kubernetes asked for |
| `vh_<sanitized name>_<BASE32>` | a volume whose name had characters JovianDSS refuses |
| `vx_<HASH>` | a volume whose name was too long |
| `vp_…`, `vb_…`, `vs_…` | a volume of an earlier release, no longer served |
| `<volume>@s_<name>`, `@sh_…`, `@sx_…` | a CSI snapshot of that volume; its ID is `s_<name>`, `sh_…` or `sx_…` |
| `<volume>@<any other name>` | a snapshot the plugin did not name; its ID is that name |
| `<volume>@v_<new>` or `@vx_<HASH>` | the intermediate snapshot of a clone |
| `iqn.csi.2019-04:<64 hex>` | the iSCSI target of an attached volume |
| `<pool>/<name>/<name>` | the NFS share of a volume |

## Key points

- Names that Kubernetes generates always take the plain forms, `v_` and
  `s_`.
- Characters outside letters, digits, `_` and `-` give a sanitized name with
  base32; names that are too long give a hash name, which cannot be read
  back.
- The volume ID in Kubernetes is the JovianDSS name; the snapshot ID is the
  snapshot's name on JovianDSS, whoever named it.
- **Reserved prefixes:** on a pool the plugin uses, do not create volumes by
  hand whose names start with `v_`, `vh_` or `vx_`, nor snapshots whose names
  are in a volume's form, unless you mean the plugin to manage them.
