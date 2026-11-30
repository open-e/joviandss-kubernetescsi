# 01. Overview

## What the plugin is

The JovianDSS CSI plugin implements the
[Container Storage Interface](https://github.com/container-storage-interface/spec)
(spec v1.9.0, from `go.mod`) for the Open-E JovianDSS storage appliance.
Kubernetes and its CSI sidecars call the plugin over gRPC on a unix socket,
and the plugin turns those calls into:

- **REST calls** to the appliance (the controller side), and
- **host operations** on the worker node (the node side): `iscsiadm`,
  `mkfs`, `mount` and bind mounts.

## Build variants

The storage protocol is fixed when the binary is built, not when it runs:

```
make PROTOCOL_TYPE=iscsi   # or nfs, the default (Makefile:7)
```

The Makefile injects the protocol with `-ldflags -X`:

- `pkg/common.PluginProtocolCompileString` receives the protocol.
- `pkg/common.Version` receives `git describe --long --tags`.

At startup, `jcom.InitVars()` (`pkg/common/common.go`) turns the protocol
string into `PluginProtocol` and `PluginName`:

| `PROTOCOL_TYPE` | `PluginName` (CSI driver name) | Image (manifests) | Controller driver |
|---|---|---|---|
| `iscsi` | `iscsi.csi.joviandss.open-e.com` | `opene/joviandss-csi:latest` | `CSIISCSiDriver` |
| `nfs` | `nfs.csi.joviandss.open-e.com` | `opene/joviandss-csi-nfs:latest` | `CSINFSDriver` |

A binary built without the `-X` flag has no protocol, and `InitVars`
fails, so `main` returns early. The same check makes `GetPluginInfo` return
`Unavailable` when `Version` is empty.

Consequence: a cluster that wants both protocols installs **two drivers**,
each with its own manifests, StorageClass, CSIDriver object and image.

## Runtime topology

```mermaid
flowchart LR
  subgraph K8s control plane
    API[kube-apiserver]
  end

  subgraph Controller StatefulSet, 1 replica, hostNetwork
    PROV[csi-provisioner]
    ATT[csi-attacher]
    SNAP[csi-snapshotter]
    CTRL["jdss-csi-plugin<br/>--controller --identity"]
    PROV -- gRPC unix sock --> CTRL
    ATT -- gRPC --> CTRL
    SNAP -- gRPC --> CTRL
  end

  subgraph Each worker: Node DaemonSet, privileged, hostNetwork
    REG[csi-node-driver-registrar]
    NODE["jdss-csi-plugin<br/>--node --identity"]
    KUBELET[kubelet]
    KUBELET -- gRPC unix sock --> NODE
    REG -. registers socket .-> KUBELET
  end

  SNAPCTRL[snapshot-controller<br/>separate Deployment]

  API <--> PROV & ATT & SNAP & SNAPCTRL
  CTRL -- "HTTPS REST api/v3<br/>basic auth" --> JDSS[(JovianDSS appliance)]
  NODE -- "iSCSI 3260 or NFS" --> JDSS
```

- **Controller:** this is a StatefulSet in namespace `joviandss-csi`. Its
  pod runs three sidecars and the plugin container, and they share the
  socket directory `/var/lib/csi/sockets/pluginproxy` (the plugin sees it
  as `/csi`). The plugin reads its config file from the secret
  `jdss-controller-cfg`, which is mounted at `/config/cfg.yaml`.
- **Node:** this is a DaemonSet with the registrar and the plugin
  container. The plugin gets `--nodeid=$(KUBE_NODE_NAME)`, the host root
  mounted at `/host`, and `/var/lib/kubelet/pods` with bidirectional
  propagation. It also gets the iSCSI state directories. It has no REST
  configuration.
- **Snapshot support:** the snapshot CRDs (`deploy/joviandss/crdt/`) and the
  snapshot-controller (`deploy/joviandss/snapshot-controller/`) are
  installed separately. These are the standard upstream
  external-snapshotter objects.

## CSI services and capabilities

| Service | Implemented in | Advertised capabilities |
|---|---|---|
| Identity | `pkg/identity/identityplugin.go` | `CONTROLLER_SERVICE`. This is advertised by every process, even the node-only ones. `Probe` always returns ready. |
| Controller | `pkg/controller/controllerplugin.go` | `CREATE_DELETE_VOLUME`, `CLONE_VOLUME`, `LIST_VOLUMES`, `PUBLISH_UNPUBLISH_VOLUME`, `CREATE_DELETE_SNAPSHOT`, `LIST_SNAPSHOTS`, `GET_CAPACITY` |
| Node | `pkg/node/nodeplugin.go` | `STAGE_UNSTAGE_VOLUME`, plus `UNKNOWN`, which is a bug |

Access modes accepted in `ValidateVolumeCapabilities`:
`SINGLE_NODE_WRITER` and `SINGLE_NODE_READER_ONLY`. The CSIDriver object
sets `attachRequired: true`, so the attacher calls
`ControllerPublishVolume` for every attach. For iSCSI this is where the
target is created. For NFS it only builds the publish context.

These are not implemented: `ControllerExpandVolume`,
`ControllerGetVolume`, `ControllerModifyVolume` and `NodeGetVolumeStats`
return `Unimplemented`. `NodeExpandVolume` returns success but does
nothing. Raw block volumes are refused in NodePublish (`Unimplemented`),
but not earlier (see [07](07-current-status-and-known-issues.md)).

## What lives on the appliance

For a PVC named `pvc-ns-<uid>` (the provisioner runs with
`--volume-name-prefix=pvc-ns`), with pool `Pool-0`, the appliance holds
the following:

| Protocol | Objects on JovianDSS |
|---|---|
| iSCSI | zvol `Pool-0/vp_pvc-ns-<uid>`. While attached, also the target `<iqnPrefix>:<sha256(vp_pvc-ns-<uid>)>` with the zvol as LUN 0, write-through (`wt`) or `ro`. |
| NFS | NAS volume `Pool-0/vp_pvc-ns-<uid>` and the share `vp_pvc-ns-<uid>` on path `Pool-0/vp_pvc-ns-<uid>/vp_pvc-ns-<uid>`, with NFS enabled and `all_squash`. |
| Snapshot | the ZFS snapshot `sp_<snapshot-name>` on the source volume |
| Clone from a volume | the intermediate snapshot `vp_<new volume>` on the source, and the clone `vp_<new volume>` from it |

[03](03-naming-and-identifiers.md) has the details.
