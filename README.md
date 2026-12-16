# Open-E JovianDSS Kubernetes CSI plugin

[![Go Report Card](https://goreportcard.com/badge/github.com/open-e/joviandss-kubernetescsi)](https://goreportcard.com/report/github.com/open-e/joviandss-kubernetescsi)

This repo provide plugin source code along side with the resource deffinitions and instructions on how to use [Jovian Data Storage Solution](https://www.open-e.com/products/jovian-data-storage-software/general-information/) as a storage for containers running in Kubernetes cluster.

## Supported platforms

JovianDSS CSI plugin been tested on following platforms: Talos OS 1.6

## Supported JovianDSS releases

The plugin talks to JovianDSS through REST API v4 only, and supports JovianDSS 1 from release `1.0up33.65410` on. JovianDSS 2 is not supported: it takes another login than the plugin sends.
The oldest supported JovianDSS 1 release is `1.0up33.65410`.
The appliance still serves API v3, but the plugin no longer calls it.


## Plugin installation

### iSCSI
[Here is a guide](docs/install.md) on how user can install iSCSI plugin using `kubectl`.

The node plugin runs the host's `iscsiadm`, at the path that the variable `ISCSIADM_HOST_PATH` of the node manifest gives. Its flags are `--iqnprefix`, which has to hold the controller's `iscsi.iqn` (`iqn.csi.2019-04` by default), `--diskreadtimeout` (60 seconds by default), which a node whose iSCSI sessions take longer to recover can raise, and `--unmountattempts` (16 refused unmounts by default). ext4 is the only file system of the iSCSI build. See [Flags of the node plugin](docs/install.md#flags-of-the-node-plugin) and [Volumes and file systems](docs/install.md#volumes-and-file-systems).

### NFS
[Here is a guide](docs/install-nfs.md) on how user can install NFS plugin.

The node plugin of the NFS build has the flag `--unmountattempts` (16 refused unmounts by default), see [Flags of the node plugin](docs/install-nfs.md#flags-of-the-node-plugin).

`Helm` charts are comming...

### Upgrade from an earlier release

This release names volumes and snapshots in another way, and no longer serves the volumes that an earlier release named `vp_`, `vb_` or `vs_`. Read the upgrade notes of the [iSCSI](docs/install.md#upgrade-from-an-earlier-release) or the [NFS](docs/install-nfs.md#upgrade-from-an-earlier-release) installation guide, and the [changelog](CHANGELOG.md), before you upgrade.

## Plugin configuration

General plugin configuration gets done by passing config file in form of kubernetes `secret`.
You can check for example on how to expose config file to plugin in [installation guide](docs/install.md). 
Check [iSCSI configuration document](docs/configuration.md) to learn about configurational options.
For NFS please check [nfs installation guide](docs/install-nfs.md) and [NFS configuration document](docs/configuration-nfs.md)

## Deploy iSCSI example applications

This section describes installing application with iSCSI.

Once `plugin` installation is completed user can deploy applications that use volumes from *JovianDSS* as [persistent volumes](https://kubernetes.io/docs/concepts/storage/persistent-volumes/)

Here is examples of volumes and snapshots:

### NGINX app with PVC

Keep in mind that PVC volumes will get automatically created and deleted with container creation and deletion.
``` bash
kubectl apply -f ./deploy/example/nginx-pvc.yaml
```

### NGINX app with PV

In order to deploy application with pre provisioned volume administrator first have to create volume.
It can be done with the help of [csc](https://github.com/rexray/gocsi/tree/master/csc) tool.
Or it can be done manually with `JovianDSS` user interface or cli tool, keep in mind that for existing volume to be used its name has to be `v_<name>`: the part after `v_` may hold only ASCII letters and digits, `_` and `-`, and the whole name has at most 128 characters.

For instance if you have existing `zvol` on `JovianDSS` named `pv-test` and you want to attach it to nginx application running inside kubernetes:

1. Rename volume `pv-test` to `v_pv-test`.
2. Create *persistent volume*
User can find example of persistent volumes at *deploy/example/pv-test.yaml*. In order to set your volume user is expected to change `spec: csi: volumeHandle` to exact name that volume have on JovianDSS pool, `v_pv-test` in the example:
```yaml
  csi:
    driver: iscsi.csi.joviandss.open-e.com
    volumeHandle: v_pv-test # This must be unique.
    fsType: ext4
    readOnly: false
```
The example names `fsType: ext4`, the only file system of the iSCSI build: a volume that holds no file system is formatted as ext4, and one that holds ext4 is mounted. For a volume that holds another file system, take the `fsType` line out, see [Using a volume that already exists](docs/volume-and-snapshot-naming.md#using-a-volume-that-already-exists).
Once it it done *pv* can be created by calling:
```
kubectl apply -f ./deploy/example/pv-test.yaml
```
3. Create *persistent volume claim*
Once you obtain Id of the volume you can create *pvc* based on specific *pv*:

```bash
kubectl apply -f ./deploy/example/pv-test-pvc.yaml
```
4. Deploy application

```bash
kubectl apply -f ./deploy/example/pv-test-pvc-nginx.yaml
```

### Making snapshot

Snapshot of volume associated with *pvc* `pv-test-pvc` provided in previous example can be created by:
```bash
kubectl apply -f ./deploy/example/pv-test-pvc-snapshot.yaml
```

## Deploy NFS example applications

User can use same approach to for NFS based volumes.
Examples for NFS volumes can be found in folder:
```
deploy/example/nfs
```
For instance installation of NGINX with NFS can be done by 

``` bash
kubectl apply -f ./deploy/example/nfs/nginx-pvc.yaml
```
