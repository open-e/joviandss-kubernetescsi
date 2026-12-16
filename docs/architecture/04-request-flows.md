# 04. Request flows

This document traces what happens for each CSI call on `11ffbfd`. "REST"
means a call through `pkg/rest` to `api/v3/...` (see
[05](05-rest-client.md)).

## Volume lifecycle at a glance

```mermaid
sequenceDiagram
  participant P as csi-provisioner
  participant A as csi-attacher
  participant K as kubelet
  participant C as Controller
  participant N as Node
  participant J as JovianDSS

  P->>C: CreateVolume(name, caps, range, source?)
  C->>J: GET volume (VolumeComply)
  C->>J: POST volume / snapshot+clone / clone (+ share for NFS)
  C-->>P: volume_id = VDS
  A->>C: ControllerPublishVolume(volume_id, node_id)
  C->>J: iSCSI: POST target, attach LUN, poll target<br/>NFS: nothing
  C-->>A: publish_context
  K->>N: NodeStageVolume(publish_context, staging path)
  N->>J: iSCSI login + mkfs + mount<br/>NFS mount
  K->>N: NodePublishVolume(staging → target path)
  N->>N: bind mount (ro if requested)
  Note over K,N: pod runs
  K->>N: NodeUnpublishVolume → umount target
  K->>N: NodeUnstageVolume → umount staging
  A->>C: ControllerUnpublishVolume
  C->>J: iSCSI: detach LUN, delete target
  P->>C: DeleteVolume
  C->>J: DELETE volume (force umount), on busy: clean intermediates
```

## Controller

### CreateVolume (`controllerplugin.go` `CreateVolume`, `VolumeComply`, `createNewVolume`)

1. `NewVolumeDescFromName(req.name)` computes the VDS (see
   [03](03-naming-and-identifiers.md)).
2. The request is rejected if the capabilities are missing, or if
   `limit_bytes` is between 0 and 16 MiB (exclusive).
3. **Idempotency check.** `VolumeComply` calls `d.GetVolume`:
   - When the volume is not found, the result is `NotFound`, and the
     plugin goes on to create the volume.
   - When the volume exists, the plugin compares its size with the range
     and its ZFS origin with the requested source. A mismatch gives
     `AlreadyExists`. A match gives success with the existing size.
   - Any **other** error falls through and dereferences nil. This crashes
     the process (review C7, design 0002 F2).
4. `createNewVolume` picks one of three paths:
   - **No source:** `d.CreateVolume`.
     - iSCSI: `POST pools/<p>/volumes {name, size}`.
     - NFS: `POST pools/<p>/nas-volumes {name, reservation?, quota?}`, then
       `POST shares {name, path, nfs:{enabled, all_squash}, active}`.
   - **Source snapshot:** `d.CreateVolumeFromSnapshot`.
     - iSCSI: `POST volumes/<src>/clone {name, snapshot}`.
     - NFS: `POST nas-volumes/<src>/snapshots/<sds>/clones`, then the share.
   - **Source volume:** `d.CreateVolumeFromVolume`.
     1. Create the intermediate snapshot `<new VDS>` on the source.
     2. Clone it. If the clone fails, the plugin tries to delete the
        intermediate snapshot.
     3. NFS also creates the share.
     4. If the intermediate snapshot already exists from an earlier try,
        the plugin deletes it and returns `ResourceExists`, which reaches
        the CO as `AlreadyExists` (review K6).
5. The REST error is mapped to a gRPC code:
   - Busy becomes `FailedPrecondition`.
   - DNE becomes `NotFound`.
   - Exists becomes `AlreadyExists`.
   - OutOfSpace becomes `ResourceExhausted`.
   - Anything else becomes `Internal`.
6. The response has `volume_id = VDS`, `volume_context = StorageClass
   parameters`, and `capacity_bytes`, which is 0 for clones (review K1).

### DeleteVolume

1. The plugin parses the VDS. On a bad format it returns
   `InvalidArgument`. The spec would accept OK here (backlog 38).
2. **iSCSI** `deleteLUN`: `DELETE volumes/<vds> {force_umount:true}`. The
   result is handled by REST code:
   - OK or not found: the call returns success.
   - Busy:
     1. `cleanIntermediateSnapshots` lists the volume's snapshots, deletes
        the clone-less `v…` snapshots, and collects the rest.
     2. The plugin builds a "Volume X is dependent upon by volumes … /
        snapshots …" message and returns `ResourceBusy`. The CO receives
        `FailedPrecondition`.
     3. **The delete is not retried after cleaning.** The next CO retry
        succeeds if the cleanup was enough.
   - `ResourceBusyVolumeHasSnapshots`: the call falls to `Internal`
     (review K5).
3. **NFS** `deleteLUN`: `DELETE nas-volumes/<vds>`, with the same busy
   handling as iSCSI.
4. Known problem on both protocols: the per-volume snapshot listing used
   by the cleanup is broken, so cleanup never runs (see
   [07](07-current-status-and-known-issues.md), D7).

### CreateSnapshot

1. The source VDS is parsed, and `NewSnapshotDescFromName(vd, name)`
   builds the snapshot descriptor.
2. `d.CreateSnapshot`:
   - iSCSI: `POST volumes/<vds>/snapshots {snapshot_name}`.
   - NFS: `POST nas-volumes/<vds>/snapshots {name}`.
3. `Exists` is treated as success, so a retry works.
4. `d.GetSnapshot` reads the creation time and size.
5. The response has `snapshot_id = <SDS>_<b64(VDS)>` and
   `ready_to_use = true`.

### DeleteSnapshot

1. The CSI ID is parsed into the SDS and VDS.
2. `d.DeleteSnapshot` sends `DELETE …/snapshots/<sds>`. On busy or
   has-clones it lists the snapshot's clones:
   - Clones named `s…` are deleted.
   - Clones named `v…` (real volumes) are reported.
   - The result is always `ResourceBusy`, which becomes
     `FailedPrecondition`. The snapshot delete is not retried (review K8).
3. **iSCSI crashes on every successful delete**: `err.GetCode()` is
   called on a nil error (`iscsi_driver.go:497`, review C1, design 0002
   F4). NFS uses the nil-safe `ErrCode` and is fine.

### ListVolumes and ListSnapshots

1. The token is parsed. A non-empty token crashes the process (C2).
2. `getResourcesList` pages `GET …?page=N&_dc=M` until it has
   `max_entries` entries.
3. `listers.go` converts the entries.
   - ListVolumes tries to rebuild `content_source` from the ZFS origin
     snapshot name, and gets it wrong in both cases:
     - A `v…` origin is meant as "cloned from a volume". It reports the
       intermediate snapshot's name, which is the clone's own VDS, so a
       clone shows itself as its own source (D8).
     - An `s…` origin is meant as "restored from a snapshot". The `err`
       check is inverted. A valid snapshot name gives no source, and an
       invalid one dereferences nil (C9).
   - ListSnapshots has three modes: per volume, by snapshot ID, and all.
     The by-ID mode has inverted logic. It returns an entry only on error,
     and on success it returns `nil, nil` (C8).

### ControllerPublishVolume and ControllerUnpublishVolume

- **iSCSI publish** (`CSIISCSiDriver.PublishVolume`):
  1. `POST san/iscsi/targets {name: iqn, active: true}`. `Exists` is
     accepted.
  2. `POST targets/<iqn>/luns {name: VDS, lun: 0, mode: wt|ro}`.
     - Busy (already attached) is accepted, without checking the mode.
     - If the volume does not exist, the plugin tries to delete the
       target, but by the wrong name (K7).
  3. The plugin polls `GET targets/<iqn>` up to 3 times until `active`.
  4. The context is `{iqn, target, lun}`. The controller adds `addrs` and
     `port` from the config.
- **iSCSI unpublish:** `DELETE targets/<iqn>/luns/<vds>`, then
  `DELETE targets/<iqn>`. Not found is treated as success at each step.
- **NFS publish** returns `{protocol_type: NFS, read_only, share_path}`.
  The controller adds `addrs`. **NFS unpublish** does nothing.
- Since ADR 0003, a publish looks its `node_id` up among the cluster's
  Node objects on both protocols, before any request to the appliance:
  NotFound when the cluster has no such node, Unavailable when the
  Kubernetes API does not answer or refuses. An unpublish still ignores
  `node_id`. Nothing restricts which node may connect.

### ValidateVolumeCapabilities, GetCapacity

- **ValidateVolumeCapabilities:** the plugin checks that the volume exists
  and loops over the access modes. The result of that loop is never used,
  and the call always confirms. It returns `cp.vCap`, which is always nil
  (K3). A capability without an access mode crashes the process (C11).
- **GetCapacity:** `GET pools/<pool>` returns `available`. **It crashes**
  because no logger is attached to the context (C10, design 0002 F3).

## Node

### NodeStageVolume (`nodeplugin.go`, `stage.go`)

1. The plugin creates `staging_target_path` with mode 0640.
2. It dispatches on `publish_context["protocol_type"]`.

**iSCSI** (`iscsi_stage.go` `ISCSiStageVolume`), for each address in
`addrs`, with portal `addr:port`:

1. `iscsiadm -m discovery -p <portal> -t <iqn> -o new`. Note that `-t` is
   the *discovery type* (`sendtargets`) in iscsiadm, and here it receives
   the IQN. See [07](07-current-status-and-known-issues.md), N-new-2.
2. `iscsiadm -m node -p <portal> -T <iqn> -o new`.
3. `iscsiadm -m node -p <portal> -T <iqn> --login`. On failure the plugin
   deletes the node record and goes on to the next address.
4. The device path is
   `/host/dev/disk/by-path/ip-<portal>-iscsi-<iqn>-lun-<lun>`.
   `SafeFormatAndMount.FormatAndMount` mounts it at the staging path. The
   filesystem type comes from the capability, and an empty value means
   ext4. If the device does not exist yet, the plugin does **not** wait
   (`waitForPathToExist` exists but is not called).
5. If the mount fails, the plugin logs out, deletes the node record and
   returns `Internal`.
6. If **every** address fails at steps 1–3, the function returns **nil**,
   and the stage is reported as successful.

`iscsiadm` in the image is a wrapper (`deploy/container/scripts/iscsiadm`)
that runs `chroot /host $ISCSIADM_HOST_PATH`, by default
`/usr/local/sbin/iscsiadm`, which is the Talos path. An `nsenter` strategy
is also available.

**NFS** (`nfs_stage.go`): for each address the plugin tries
`mount -t nfs -o nolock <addr>:/<VDS> <staging>` and stops at the first
success.

### NodePublishVolume (`publish.go`)

- A block capability is refused with `Unimplemented`.
- If the target is already a mount point, the call returns OK.
- Otherwise the plugin runs `mount --bind <staging> <target>`, adding `ro`
  if `readonly`.

### NodeUnpublishVolume, NodeUnstageVolume

- **Unpublish:** force-unmount the target path, if it is a mount point.
- **Unstage:** force-unmount the staging path, and nothing more.
  - **The iSCSI session is never logged out, and the node record is never
    deleted.**
  - `ISCSiUnStageVolume` would do this, but it needs the publish context,
    and `NodeUnstageVolumeRequest` does not carry one. So it is not wired.
  - The old `targetapi.go` saved the context in a `starget` file to solve
    this. The merged code dropped that file without a replacement.
  - Afterwards the controller deletes the target while the node still has
    a session to it.

### NodeGetInfo

Returns `node_id`, which is `--nodeid` (`$(KUBE_NODE_NAME)` in the
manifests). There is no topology and no `max_volumes_per_node`.
