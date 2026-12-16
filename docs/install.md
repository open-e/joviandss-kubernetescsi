# Installation

This document provides detailed guide on installation of JovianDSS CSI Plugin, further `plugin`.


## Preparation

`Plugin` expects host machine to have `iscsid` daemon, `iscsiadm` cli and `iscsi\_tcp` kernel module installed.
That is needed as `plugin` does not contain mentioned iscsi tool yet relies on them heavily.
Installation of this components is pretty straightforward on most of linux distribution and will not be coverer here except for `TalosOS`.
Due to architecture and security policies [additional actions have to be take prior to following instructions provided below](talos.md).

The node plugin runs the host's `iscsiadm`. The variable `ISCSIADM_HOST_PATH` of its container `csi-node`, in `./deploy/joviandss/iscsi/joviandss-csi-node.yaml`, gives the path of the tool on the host. The shipped manifest sets it to `/usr/local/sbin/iscsiadm`, the path on Talos. On another host, set it to the path that your hosts use, or take the variable out: the image then tries `/usr/sbin/iscsiadm`, `/sbin/iscsiadm` and `/usr/local/sbin/iscsiadm` in turn, and runs the first that the host has. When the host has no `iscsiadm` at the path given, or at any of these, every stage on that node fails, and its error names the paths that were tried.

The node plugin's container mounts the host's `/var/lib/kubelet` with `mountPropagation: Bidirectional`. So the mount that a stage makes at its staging path, the directory under `/var/lib/kubelet` where the volume is mounted for the pods of its node, is on the host, and outlives a restart of the container.

`Plugin` talks to JovianDSS through REST API v4 only.
It supports JovianDSS 1 from release `1.0up33.65410` on. JovianDSS 2 is not supported: it takes another login than the plugin sends.
The appliance still serves API v3, but `plugin` no longer calls it.


## Installation

Installation process of JovianDSS CSI plugin goes through creation of appropriate Kubernetes resources.


### 1. Create namespace `joviandss-csi` that will host `plugin`. 

```bash
kubectl apply -f ./deploy/joviandss/namespace.yaml
```

The namespace manifest sets the Pod Security level of `joviandss-csi` to `privileged`
(labels `pod-security.kubernetes.io/{enforce,audit,warn}`), because the node plugin needs
privileged containers, host networking and host paths to attach volumes.
No cluster-wide security change is required.

### 2. Install CRDT and classes related snapshot support provided for snapshot support. This CRDT's are inherited from [github.com/kubernetes-csi/external-snapshotter](https://github.com/kubernetes-csi/external-snapshotter/tree/release-5.0/client/config/crd`)

```bash
kubectl apply -f ./deploy/joviandss/crdt/volumesnapshotclasses.yaml
kubectl apply -f ./deploy/joviandss/crdt/volumesnapshotcontents.yaml
kubectl apply -f ./deploy/joviandss/crdt/volumesnapshots.yaml
```

### 3. Create snapshot controller

[Snapshot controller](https://kubernetes-csi.github.io/docs/snapshot-controller.html) is based on [external snapshoter project](https://github.com/kubernetes-csi/external-snapshotter).
Keep in mind that `Cluster roler` for `snapshot-controller` is bound to `joviandss-csi-controller-service-account` in definition of `joviandss-csi-controller`,
therefore possible renaming might require additional changes in `./deploy/joviandss/iscsi/joviandss-csi-controller.yaml`.

Original RBAC for `snapshot-controller` been extended with `update` for `resources` `volumesnapshotcontents/status`

Controller can be installed by:

```bash
kubectl apply -f ./deploy/joviandss/snapshot-controller/rbac-snapshot-controller.yaml
kubectl apply -f ./deploy/joviandss/snapshot-controller/setup-snapshot-controller.yaml
```

### 4. Setup config file for `plugin`

Main plugin configuration get provided by config file that get attached to controller service of plugin through `secret`.
Check this [guide on configuration](configuration.md) to get more information on `plugin` configuration.

```bash
kubectl create secret -n joviandss-csi generic jdss-controller-cfg --from-file ./deploy/cfg/cfg.yaml 
```

The plugin checks the certificate of the storage. A storage that presents a self-signed certificate needs `cafile` or `insecure` in the `endpoint` section of the config file, and the file that `cafile` names has to be added to the same `secret`: see [Certificate of the storage](configuration.md#certificate-of-the-storage).

Please keep in mind that config file name and secret name are both referenced in `./deploy/joviandss/iscsi/joviandss-csi-controller.yaml`.

[TODO]: # Provide detailed description of how config name and secret name affects controller config

And change in config filename and secret name will require appropriate changes in `./deploy/joviandss/iscsi/joviandss-csi-controller.yaml`.

### 5. Install actual JovianDSS CSI plugin

``` bash
kubectl apply -f ./deploy/joviandss/iscsi/joviandss-csi-controller.yaml

kubectl apply -f ./deploy/joviandss/iscsi/joviandss-csi-node.yaml 
```

Before it attaches a volume to a node, the controller looks the node up among the cluster's Node objects, through the Kubernetes API. The shipped ClusterRole of the controller's service account allows `get` on `nodes`. A node that the cluster does not have gets NotFound, and while the Kubernetes API does not answer, or refuses the request, every attach answers Unavailable, with a message that names the node and the cause; the attacher sends it again.

### 6. Checking

If everything is OK, you should be able to find JovianDSS CSI Driver in list of CSI drivers:

```bash
kubectl get csidrivers.storage.k8s.io
```
```
NAME                             ATTACHREQUIRED   PODINFOONMOUNT   STORAGECAPACITY   TOKENREQUESTS   REQUIRESREPUBLISH   MODES        AGE
iscsi.csi.joviandss.open-e.com   true             true             false             <unset>         false               Persistent   3d12h
``` 

You should be able to see that `controller` and `node` services in `joviandss-csi` namespace:

```bash
kubectl get pods -n joviandss-csi
```
```
NAME                         READY   STATUS    RESTARTS        AGE
joviandss-csi-controller-0   4/4     Running   12 (3d1h ago)   3d12h
joviandss-csi-node-hltwk     2/2     Running   0               3d23h
joviandss-csi-node-nzqkp     2/2     Running   5 (3d23h ago)   3d23h
joviandss-csi-node-qzdf6     2/2     Running   5 (3d23h ago)   3d23h
```

Also `snapshot-controller` should be running in `kube-system` namespace:
```bash
kubectl get pods -n kube-system
```
```
NAME                                   READY   STATUS    RESTARTS      AGE
snapshot-controller-7c5dccb849-8vvzm   1/1     Running   0             61m
snapshot-controller-7c5dccb849-q4hnx   1/1     Running   0             61m
```

## Volumes and file systems

**ext4 is the only file system of the iSCSI build**: the only type that a
request can name, and the only one that the node formats and grows.

- The controller refuses every other type that a request names: CreateVolume
  and ControllerPublishVolume answer InvalidArgument, and
  ValidateVolumeCapabilities confirms nothing. When it compares the
  capabilities of one request, it takes a capability that names no type as
  ext4, so ext4 and no type go together.
- ControllerPublishVolume tells the node which type the request named, in
  the key `fs_type` of the publish context, the data that it hands to the
  node: `ext4`, or `undefined` when the request names none.
- The node formats a disk that holds no file system as ext4, mounts a disk
  that holds ext4, and grows ext4 to the size of its disk.
- A disk that holds another file system, as a volume of an earlier release or
  a volume made from a snapshot of one may, is staged only when neither its
  StorageClass (the parameter `csi.storage.k8s.io/fstype`) nor its
  PersistentVolume (`spec.csi.fsType`) names a file system type. The node
  then mounts the file system that the disk holds, adds no mount option of
  that type's own, and does not grow it. A claim that names ext4 for such a
  disk fails at NodeStageVolume, with FailedPrecondition, before anything is
  mounted or changed on the disk. A disk with a partition table and no file
  system fails the same way.
- A volume made from a snapshot keeps the data and the file system of the
  snapshot. So a claim that names ext4 for a volume made from a snapshot of
  another file system is bound, and only its pod then reports the error of
  NodeStageVolume.

The examples name ext4, as `deploy/example/pv-test.yaml` does for a volume
that already exists:

```yaml
  csi:
    driver: iscsi.csi.joviandss.open-e.com
    volumeHandle: v_pv-test # This must be unique.
    fsType: ext4
    readOnly: false
```

A claim of the iSCSI build asks for ReadWriteOnce: the build refuses a claim
for ReadWriteMany or ReadOnlyMany, since a volume is a disk that one node logs
in to.

Ask for a size that the volume block size, 64 KiB unless `iscsi.blocksize`
says otherwise, divides, such as a size in `Mi` or `Gi`. A claim in decimal
units, such as `1G`, gets a larger volume. Its snapshot then reports that
larger size, and a volume made from that snapshot needs a claim for exactly
that size. A volume made from a snapshot or cloned from a volume cannot be
larger than its source: the controller does not know the file system of the
source, so it cannot be sure that the file system grows, and a claim that
names ext4 does not change that. See
[Block size and the size of a volume](configuration.md#block-size-and-the-size-of-a-volume).

## Flags of the node plugin

The node plugin reads no configuration file: its settings are the flags of
its container `csi-node` in `./deploy/joviandss/iscsi/joviandss-csi-node.yaml`.
The shipped manifest sets none of the three below, so each has its default.
To set one, add it to the container's `args`, for instance:

```yaml
        - name: csi-node
          args:
            - --csi-address=/csi/csi.sock
            - --soc-type=unix
            - --nodeid=$(KUBE_NODE_NAME)
            - --node
            - --identity
            - --loglevel=INFO
            - --iqnprefix=iqn.csi.2019-04
            - --diskreadtimeout=90s
            - --unmountattempts=32
```

### `--iqnprefix`

The prefix of the names of the plugin's iSCSI targets, `iqn.csi.2019-04`
when it is not set. It has to hold the controller's `iscsi.iqn`
([configuration guide](configuration.md)), and follows the same rules: a node
plugin given a prefix that breaks them ends at start. A target's name is the
prefix, `:` and the SHA-256 of the volume ID
([iSCSI targets](volume-and-snapshot-naming.md#iscsi-targets)).

- Before it logs in, NodeStageVolume checks that the target of its request
  has the name that the flag gives. While the flag and `iscsi.iqn` differ,
  every stage on that node answers FailedPrecondition, with a message that
  names the target, the flag and its value, and no pod there starts with a
  volume of the plugin.
- NodeUnstageVolume logs out of that one target alone. A target of another
  prefix whose name ends with the same hash, as that of a volume of the same
  name on another appliance or pool, keeps its sessions.
- Two configurations of the plugin with the same prefix give the targets of
  two volumes of the same name one name, so give each configuration of the
  plugin a prefix of its own.

### `--diskreadtimeout`

How long NodeStageVolume waits for the read of the first 4 KiB of the
volume's disk: a duration such as `90s`, and 60 seconds when it is not set or
is not above 0. After its login the stage waits for the disk to appear, and
reads its first 4 KiB before it looks for a file system on it, so that it
formats no disk that it cannot read. Such a read can hang while open-iscsi,
the host's iSCSI software, recovers the session. The read waits no longer than
the flag, and never past the deadline of the stage's call, or 60 seconds for
a call that carries none. A node whose sessions take longer to recover can
raise it.

When the wait for the disk, or its read, runs out while the call still runs,
the stage answers DeadlineExceeded. It logs out of the target and deletes
its node records, the settings that `iscsiadm` keeps for each address of the
target, unless a mount on the node still uses that target, and leaves the
read behind. The next stage logs in again from the start.

### `--unmountattempts`

How many refused unmounts NodeUnstageVolume tries: 16 when it is not set or
is not above 0. The unstage takes the mounts of the volume off its staging
path one by one, the top one first:

- **The limit counts refusals.** An unmount that succeeds does not count: the
  unstage goes on, in the same call, until no mount of the volume is left at
  its staging path. An unmount that is refused, as for a file system that a
  process still uses, counts as one attempt, and the next attempt starts a
  second later. Each attempt gives `umount` one second before it forces the
  unmount with `umount -f`. 16 refusals take about 16 seconds.
- **A Warn line after each refusal names the processes that hold the
  mount**: the path, the attempt, its error, and each process, by its PID,
  its command and the file it holds, found in the host's `/proc`. For
  instance:

  ```
  Unmount 3 of 16 of /var/lib/kubelet/plugins/kubernetes.io/csi/…/globalmount refused: umount …: exit status 32: …; held by pid 4321 (nginx) /data/access.log
  ```

- **After the last refusal of a mount of the volume, the unstage logs out
  all the same.** It logs out of the target, deletes its node records, and
  answers Internal, with a message that names the path, the mount that
  stayed and the processes last found. What that file system had not
  written is lost, and the processes that held it get I/O errors. The
  kubelet sends the unstage again; once the logout has taken the disk away,
  the retry unmounts the mount that stayed when its holders let it go.
- **Before each unmount, the unstage checks that the mount on top is the
  volume's own**, by the disk behind it. While a mount of another volume
  covers the volume's, or the owner of a mount cannot be told, it answers
  Internal, and unmounts nothing more, logs out of nothing and deletes no
  node record; an operator settles the case.
- **A mount whose disk is gone**, as after a logout, is the volume's stale
  mount: the unstage unmounts it by itself, and goes on.

The attempts run within the deadline of the call, or 60 seconds for a call
that carries none. When that runs out first, the unstage answers
DeadlineExceeded, and logs out of nothing.

## Upgrade from an earlier release

Read this before you upgrade a cluster that runs an earlier release of the
plugin. The [changelog](../CHANGELOG.md) lists every change.

### Pods that never had their volume

An earlier release answered a stage as done when no address of its target
logged in, with nothing mounted. A pod of such a volume wrote to a directory
of its node, not to the volume. This release fails such a stage, so after
the upgrade the pod does not start until its node logs in, and what it
wrote is not on the volume.

To find such pods before the upgrade, compare the volumes attached to each
node with the node's iSCSI sessions:

```bash
# the volumes attached to each node
kubectl get volumeattachments \
    -o custom-columns=PV:.spec.source.persistentVolumeName,NODE:.spec.nodeName,ATTACHER:.spec.attacher
# the target of a volume is iscsi.iqn, ':' and the SHA-256 of its volume handle
printf '%s' "$(kubectl get pv <PV> -o jsonpath='{.spec.csi.volumeHandle}')" | sha256sum
# on the node: the targets it is logged in to
iscsiadm -m session
```

On Talos, which has no shell, run `iscsiadm` in the node plugin's pod of that
node: `kubectl exec -n joviandss-csi <node plugin pod> -c csi-node -- iscsiadm -m session`.

A volume whose target is missing from the sessions of its node, while a pod
on that node uses it, was never mounted there. Copy what that pod wrote, for
instance with `kubectl cp`, before you upgrade.

### Volumes of an earlier release are no longer served

An earlier release named a volume `vp_<name>`, `vb_<base32 of the name>` or
`vs_<SHA-256 of the name>`; this release names it `v_`, `vh_` or `vx_`, and
reads no other form ([Names of an earlier release](volume-and-snapshot-naming.md#names-of-an-earlier-release)).
So every PersistentVolume of the plugin whose `spec.csi.volumeHandle` starts
with `vp_`, `vb_` or `vs_` stops working with the upgrade:

```bash
kubectl get pv -o custom-columns=NAME:.metadata.name,DRIVER:.spec.csi.driver,HANDLE:.spec.csi.volumeHandle
```

A pod that runs on such a volume keeps running, but the volume is not
attached again, so a pod that starts later, or on another node, does not get
it. Deleting its PersistentVolume deletes nothing: the volume stays on the
appliance until someone removes it there. Detaching it leaves it attached to
its target on the appliance. A claim whose CreateVolume was still being
retried at the upgrade gets a second, new volume.

To go on using such a volume, stop the pods that use it before the upgrade,
so that the earlier release detaches it. After the upgrade, rename it on
JovianDSS to a name of the form `v_<name>`, such as `v_pvc-ns-<UID>` for
`vp_pvc-ns-<UID>`, and give it a new PersistentVolume and claim, as
[Using a volume that already exists](volume-and-snapshot-naming.md#using-a-volume-that-already-exists)
says. Its snapshots go with it: their IDs, which are their names, stay the
same.

### Snapshots and snapshot IDs of an earlier release

A snapshot that an earlier release named `sp_`, `sb_` or `ss_` stays on the
appliance, and ListSnapshots lists it under its name, such as
`sp_snapshot-<UID>`. A VolumeSnapshotContent made by hand with that name
brings it back
([Using a snapshot that already exists](volume-and-snapshot-naming.md#using-a-snapshot-that-already-exists)).

The ID that Kubernetes keeps for such a snapshot is no longer read as it was.
An earlier release gave a snapshot the ID `<snapshot name>_<base64 of its
volume's name>`, such as `sp_daily_dnBfYWJj` for `vp_abc@sp_daily`. This
release reads every snapshot ID as the exact name of a snapshot:

- an ID whose base64 part holds `=`, `+` or `/` names no snapshot. Its
  snapshot stays on the appliance when its VolumeSnapshot is deleted, and a
  volume cannot be made from it;
- an ID without them names the snapshot whose whole name it is, which can
  be a different one.

So, before the upgrade, list the VolumeSnapshotContents of the plugin, and
compare the ID of each one you keep with the name of its snapshot on
JovianDSS, which is the ID up to its last `_`:

```bash
kubectl get volumesnapshotcontents \
    -o custom-columns=NAME:.metadata.name,DRIVER:.spec.driver,ID:.status.snapshotHandle,POLICY:.spec.deletionPolicy
```

An ID that an earlier release gave always differs from the name. For each
such one, set its deletion policy to Retain before the upgrade, so that no
delete goes astray:

```bash
kubectl patch volumesnapshotcontent <NAME> --type merge -p '{"spec":{"deletionPolicy":"Retain"}}'
```

After the upgrade, delete its VolumeSnapshot and the VolumeSnapshotContent,
and make a VolumeSnapshotContent by hand, with the snapshot's name as its
`spec.source.snapshotHandle`, and a VolumeSnapshot bound to it. That pair
takes the place of the old one: volumes are made from the snapshot through
it, and it deletes the snapshot when its policy is Delete.

### Drain each node when its node plugin is upgraded

The node manifest of an earlier release shared only `/var/lib/kubelet/pods`
with the host, so a stage mounted its volume inside the node plugin's
container. The upgrade replaces that container, and the staging mount goes
with it. A pod that uses such a volume keeps running, but a second pod of
the same claim does not start on that node: its NodePublishVolume answers
FailedPrecondition, since the staging path holds no mount, until the volume
is unstaged and staged again.

So, once the node plugin of a node runs the new release, restart the pods
on that node that use volumes of the plugin, or drain the node and uncordon
it:

```bash
kubectl drain <NODE> --ignore-daemonsets --delete-emptydir-data
kubectl uncordon <NODE>
```

Where the node container of the earlier release did share the kubelet's
directory with the host, the staging mount stays, and NodePublishVolume binds
it for a second pod, whatever file system it holds, until the volume is
unstaged.

### File systems other than ext4

A volume whose PersistentVolume names a `fsType` other than ext4, such as
ext3, which the example of an earlier release named, or xfs, is neither
attached nor staged again: ControllerPublishVolume answers InvalidArgument,
and NodeStageVolume FailedPrecondition. Its data stays as it is. Find such
volumes before the upgrade, among the PersistentVolumes of the driver
`iscsi.csi.joviandss.open-e.com`:

```bash
kubectl get pv -o custom-columns=NAME:.metadata.name,DRIVER:.spec.csi.driver,FSTYPE:.spec.csi.fsType
```

A StorageClass whose parameter `csi.storage.k8s.io/fstype` names another type
makes claims that CreateVolume refuses. To go on using such a volume, give it
a PersistentVolume that names no `fsType`: the node then mounts the file
system that the disk holds ([Volumes and file systems](#volumes-and-file-systems)).

### The node's `--iqnprefix`

An install that set `iscsi.iqn` in the configuration gives the node's flag
`--iqnprefix` the same value ([Flags of the node plugin](#flags-of-the-node-plugin)).
Otherwise every stage on its nodes answers FailedPrecondition, and the
unstage of a volume that the earlier release staged leaves that volume's
sessions on the node.

### A configuration that the controller cannot use

The controller now ends at start, and its pod restarts, when its
configuration names a pool of more than 12 characters, an `iscsi.blocksize`
that JovianDSS does not take, an `idletimeout` that is not a duration, or no
address in `endpoint.addrs`. Before, it started and failed its requests, or
served the pool. The error names the setting
([configuration guide](configuration.md)).
