# JovianDSS Kubernetes CSI plugin: architecture notes

These notes describe the plugin as it is on `master` at `11ffbfd`
("Merge branch 'nfs-support' into master", 2026-10-31). They were written
on 2026-11-02 from a read-only study of the code, the manifests, the docs,
`review/` and `docs/design/`. Nothing was compiled or run, because the
machine has no Go toolchain.

ADR 0003 stage 8 updated two of them. [03](03-naming-and-identifiers.md)
describes the names, IDs, targets and sizes of ADR 0003, apart from its
section on listing tokens; in [04](04-request-flows.md) only the sentence
on `node_id` of ControllerPublishVolume is updated. Everything else, and
the other notes, are as written on 2026-11-02 about `11ffbfd`: so
[05](05-rest-client.md) still shows the REST client on API v3, and
[07](07-current-status-and-known-issues.md) the status of that day.

Line numbers refer to `11ffbfd`. The older review
(`review/2026-10-02-code-review.md`) and design 0002 use line numbers from
the code before the merge, and many of them have moved.
[07](07-current-status-and-known-issues.md) maps them to the merged code.

## Reading order

| # | Document | What it answers |
|---|---|---|
| 01 | [Overview](01-overview.md) | What the plugin is, its parts and how they run in a cluster |
| 02 | [Code map](02-code-map.md) | Packages, layers, key types, and which code is dead |
| 03 | [Naming and identifiers](03-naming-and-identifiers.md) | How CSI names become JovianDSS names, and the reverse (`v_`, `sh_`, snapshot ID, IQN, share path, tokens) |
| 04 | [Request flows](04-request-flows.md) | The steps of each CSI call, for iSCSI and for NFS |
| 05 | [REST client](05-rest-client.md) | How the plugin talks to JovianDSS, the endpoints it uses, and how errors are mapped |
| 06 | [Configuration and deployment](06-configuration-and-deployment.md) | Build, flags, config file, manifests, sidecars, Talos |
| 07 | [Current status and known issues](07-current-status-and-known-issues.md) | Branches and work in flight, and which review findings still apply after the merge |

## The plugin in one page

- **What it does.** It is a CSI driver that provisions Kubernetes
  persistent volumes on an Open-E JovianDSS storage appliance. JovianDSS is
  ZFS-based, and the plugin drives it over the appliance's REST API
  (`api/v3`).
- **Two drivers from one code base.** The protocol is chosen **at compile
  time** (`make PROTOCOL_TYPE=iscsi|nfs`, default `nfs`). Each build has
  its own driver name (`iscsi.csi.joviandss.open-e.com` or
  `nfs.csi.joviandss.open-e.com`) and its own image
  (`opene/joviandss-csi` or `opene/joviandss-csi-nfs`).
  - **iSCSI:** every volume is a zvol. On attach, the plugin creates one
    iSCSI target per volume with the volume as LUN 0. The node logs in with
    `iscsiadm`, formats the device and mounts it, then bind-mounts it into
    the pod.
  - **NFS:** every volume is a NAS volume (a ZFS dataset) with an NFS
    share. The node mounts the share and bind-mounts it into the pod.
- **One binary, three CSI services.** `jdss-csi-plugin` serves the
  Identity, Controller and/or Node gRPC services, depending on the
  `--identity`, `--controller` and `--node` flags.
  - The **controller** runs as a StatefulSet together with the
    provisioner, attacher and snapshotter sidecars, and is the only part
    that talks REST.
  - The **node** runs as a DaemonSet together with the registrar sidecar.
    It does not talk REST at all: everything it needs arrives in the
    publish context.
- **No state of its own.** Every name on the appliance is derived from the
  CSI name in a way that can be reversed (see
  [03](03-naming-and-identifiers.md)). Idempotency therefore comes from
  "look the object up by its derived name" and not from a database.
- **Features:** create and delete, clone from a volume or a snapshot,
  snapshots, listing with pagination, and capacity. There is no expansion,
  no raw block support, no single-writer-across-nodes enforcement, and no
  CHAP.
- **Maturity.** The merged code (the old `nfs-support` work from 2024) has
  not been tested live yet. The published image predates it. csi-sanity
  runs against the published image found controller crashes, and design
  0002 plans the fixes. Several crash paths are still present after the
  merge, and new node-side problems appeared with the node rework (see
  [07](07-current-status-and-known-issues.md)).
