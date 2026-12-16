# Installation

This document provides detailed guide on installation of JovianDSS CSI NFS Plugin, further `plugin`.


## Preparation

`Plugin` is delf contained and does not expect host to contain eny specific software.

The node plugin's container mounts the host's `/var/lib/kubelet` with `mountPropagation: Bidirectional`. So the mount that a stage makes at its staging path, the directory under `/var/lib/kubelet` where the share is mounted for the pods of its node, is on the host, and outlives a restart of the container.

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
therefore possible renaming might require additional changes in `./deploy/joviandss/nfs/joviandss-csi-controller.yaml`.

Original RBAC for `snapshot-controller` been extended with `update` for `resources` `volumesnapshotcontents/status`

Controller can be installed by:

```bash
kubectl apply -f ./deploy/joviandss/snapshot-controller/rbac-snapshot-controller.yaml
kubectl apply -f ./deploy/joviandss/snapshot-controller/setup-snapshot-controller.yaml
```

### 4. Setup config file for `plugin`

Main plugin configuration get provided by config file that get attached to controller service of plugin through `secret`.
Check this [guide on configuration](configuration.md) and [nfs specifci guide](configuration-nfs.md) to get more information on `plugin` configuration.

```bash
kubectl create secret -n joviandss-csi generic jdss-controller-cfg --from-file ./deploy/cfg/cfg.yaml 
```

The plugin checks the certificate of the storage. A storage that presents a self-signed certificate needs `cafile` or `insecure` in the `endpoint` section of the config file, and the file that `cafile` names has to be added to the same `secret`: see [Certificate of the storage](configuration.md#certificate-of-the-storage).

Please keep in mind that config file name and secret name are both referenced in `./deploy/joviandss/nfs/joviandss-csi-controller.yaml`.

[TODO]: # Provide detailed description of how config name and secret name affects controller config

And change in config filename and secret name will require appropriate changes in `./deploy/joviandss/nfs/joviandss-csi-controller.yaml`.

### 5. Install actual JovianDSS CSI plugin

``` bash
kubectl apply -f ./deploy/joviandss/nfs/joviandss-csi-controller.yaml

kubectl apply -f ./deploy/joviandss/nfs/joviandss-csi-node.yaml 
```

Before it publishes a volume to a node, the controller looks the node up among the cluster's Node objects, through the Kubernetes API. The shipped ClusterRole of the controller's service account allows `get` on `nodes`. A node that the cluster does not have gets NotFound, and while the Kubernetes API does not answer, or refuses the request, every publish answers Unavailable, with a message that names the node and the cause; the attacher sends it again.

### 6. Checking

If everything is OK, you should be able to find JovianDSS CSI Driver in list of CSI drivers:

```bash
kubectl get csidrivers.storage.k8s.io
```
```
NAME                             ATTACHREQUIRED   PODINFOONMOUNT   STORAGECAPACITY   TOKENREQUESTS   REQUIRESREPUBLISH   MODES        AGE
nfs.csi.joviandss.open-e.com   true             true             false             <unset>         false               Persistent   1d12h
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

## Volumes and snapshots

The NFS build serves claims for ReadWriteOnce, ReadOnlyMany and
ReadWriteMany, as `deploy/example/nfs/nginx-pvc.yaml` asks.

Ask for a size that 64 KiB divides, such as a size in `Mi` or `Gi`: the NFS
build rounds the size of a volume up to whole blocks of 64 KiB, so a claim in
decimal units, such as `1G`, reserves more than it asks for
([NFS configuration](configuration-nfs.md)).

**The NFS build deletes only the snapshots that it named**, those named
`s_`, `sh_` or `sx_` ([Volume and snapshot names](volume-and-snapshot-naming.md#snapshot-names)).
ListSnapshots lists every snapshot of a NAS volume of the pool, under its
name, and a volume can be made from each. But DeleteSnapshot of any other
snapshot, one that a person, another tool or an earlier release made, or the
intermediate snapshot of a clone, deletes nothing: it answers
FailedPrecondition, names the snapshot, and says that the NFS build deletes
only the snapshots it named. So a VolumeSnapshotContent made by hand for such
a snapshot takes the deletion policy Retain
([Using a snapshot that already exists](volume-and-snapshot-naming.md#using-a-snapshot-that-already-exists)).

## Flags of the node plugin

The node plugin reads no configuration file: its settings are the flags of
its container `csi-node` in `./deploy/joviandss/nfs/joviandss-csi-node.yaml`.
The shipped manifest does not set the one below, so it has its default. To
set it, add it to the container's `args`, such as `- --unmountattempts=32`.

### `--unmountattempts`

How many refused unmounts NodeUnstageVolume tries: 16 when it is not set or
is not above 0. The unstage takes the mounts off its staging path one by
one, the top one first, until no mount is left there. An unmount that
succeeds does not count. An unmount that is refused, as for a share that a
process still uses, counts as one attempt, and the next attempt starts a
second later. Each attempt gives the unmount one second before it is forced.

After each refusal, the node logs a Warn line that names the path, the
attempt, its error, and each process that holds the mount, by its PID, its
command and the file it holds, found in the host's `/proc`. For instance:

```
Unmount 3 of 16 of /var/lib/kubelet/plugins/kubernetes.io/csi/…/globalmount refused: …; held by pid 4321 (nginx) /data/access.log
```

After the last refusal the unstage answers Internal, with a message that
names the path and the mount that stayed, and the kubelet sends it again.
The attempts run within the deadline of the call, or 60 seconds for a call
that carries none; when that runs out first, the unstage answers
DeadlineExceeded.

## Upgrade from an earlier release

Read this before you upgrade a cluster that runs an earlier release of the
plugin. The [changelog](../CHANGELOG.md) lists every change. The NFS build
shares the names of the iSCSI build, so the notes on names of the
[iSCSI installation guide](install.md#upgrade-from-an-earlier-release) hold
for it too, apart from those on iSCSI targets, file systems and
`--iqnprefix`: the NFS build logs in to no target, so it has no pod that
never had its volume for want of a login. In short:

- **Volumes of an earlier release are no longer served.** An earlier release
  named a NAS volume `vp_<name>`, `vb_<base32 of the name>` or
  `vs_<SHA-256 of the name>`; this release names it `v_`, `vh_` or `vx_`, and
  reads no other form. Every PersistentVolume of the plugin whose
  `spec.csi.volumeHandle` starts with `vp_`, `vb_` or `vs_` stops working
  with the upgrade: a pod that runs on it keeps running, but the volume is
  not published again, and deleting the PersistentVolume deletes nothing.
  The NAS volume stays on the appliance until someone removes it there. To go
  on using one, rename it on JovianDSS to a name of the form `v_<name>` after
  the upgrade, and give it a new PersistentVolume and claim
  ([Using a volume that already exists](volume-and-snapshot-naming.md#using-a-volume-that-already-exists)).
- **Snapshots of an earlier release are listed under their names.** A
  snapshot that an earlier release named `sp_`, `sb_` or `ss_` stays on the
  appliance, ListSnapshots lists it under its name, and a VolumeSnapshotContent
  made by hand with that name brings it back. The NFS build does not delete
  such a snapshot, so that VolumeSnapshotContent takes the deletion policy
  Retain.
- **Snapshot IDs of an earlier release are read as names.** An earlier
  release gave a snapshot the ID `<snapshot name>_<base64 of its volume's
  name>`. An ID whose base64 part holds `=`, `+` or `/` names no snapshot;
  one without them names the snapshot whose whole name it is, which can be a
  different one. Before the upgrade, compare the ID of each
  VolumeSnapshotContent you keep with the name of its snapshot on JovianDSS,
  the ID up to its last `_`, and set the deletion policy of each that differs
  to Retain. After the upgrade, a VolumeSnapshotContent made by hand with
  that name as its `spec.source.snapshotHandle` takes its place
  ([Snapshots and snapshot IDs of an earlier release](install.md#snapshots-and-snapshot-ids-of-an-earlier-release)).

### Drain each node when its node plugin is upgraded

The node manifest of an earlier release shared only `/var/lib/kubelet/pods`
with the host, so a stage mounted its share inside the node plugin's
container. The upgrade replaces that container, and the staging mount goes
with it. A pod that uses such a volume keeps running, but a second pod of
the same claim does not start on that node: its NodePublishVolume answers
FailedPrecondition, since the staging path holds no mount, until the volume
is unstaged and staged again. So, once the node plugin of a node runs the
new release, restart the pods on that node that use volumes of the plugin,
or drain the node and uncordon it:

```bash
kubectl drain <NODE> --ignore-daemonsets --delete-emptydir-data
kubectl uncordon <NODE>
```

### A configuration that the controller cannot use

The controller now ends at start, and its pod restarts, when its
configuration names a pool of more than 12 characters, or has no `nfs`
section. Before, it started all the same. The error
names the setting. A controller of the NFS build still starts on an
`endpoint` section that it cannot use, such as one whose `idletimeout` is not
a duration, and answers every call that needs the appliance with that error.
