# 06. Configuration and deployment

## Build

| Target | What it does |
|---|---|
| `make` / `make bin` | Runs `go mod tidy`, then builds `_output/jdss-csi-cli` and `_output/jdss-csi-plugin` with **dev flags** (`-race`, `-N -l`, CGO on). |
| `make dev` | Builds the container image `opene/joviandss-csi-dev:<ver>` with dev flags. |
| `make prod` / `make all` | Builds the container image `opene/joviandss-csi:<ver>` and `:latest` with prod flags (static, stripped, CGO off). |
| `PROTOCOL_TYPE=iscsi\|nfs` | Default `nfs`. The Makefile checks the value. |

- `<ver>` is `git describe --long --tags`, for example
  `v1.1.0-27-g11ffbfd`.
- Images are built with **podman** from
  `deploy/container/centos.Dockerfile`, which is `centos:stream9` plus
  e2fsprogs, xfsprogs, nfs-utils and other tools. The image also contains
  the `iscsiadm` wrapper.
- `PROTOCOL_TYPE` does **not** change the image tag. An NFS image must be
  retagged as `opene/joviandss-csi-nfs` by hand to match the NFS
  manifests.
- `tmp/images/` (untracked) holds an image tarball built from `11ffbfd`
  (`joviandss-csi-v1.1.0-27-g11ffbfd.tar`, dated 2026-11-01).
- `docs/compile.md` describes the build. Backlog items 1–10 are open
  Makefile cleanups: tidy in the build, no `vet` target, a broken
  `clean`, and `-a`.

## Command-line flags (`app/joviandssplugin/main.go`)

| Flag | Default | Used by |
|---|---|---|
| `--controller` / `--node` / `--identity` | false | which gRPC services to register |
| `--csi-address` | `/var/lib/kubelet/plugins_registry/joviandss-csi-driver/csi.sock` | socket path |
| `--soc-type` | `tcp` (!) | the manifests pass `unix` |
| `--config` | none | path to the YAML config. Required for the controller (it crashes without one, C14). Not used by the node. |
| `--nodeid` | auto: sha256 of hostname and machine-id | node. The manifests pass `$(KUBE_NODE_NAME)`. |
| `--loglevel` | `WARNING` | used only when there is no `--config` |
| `--logpath` | stdout | the same |

## Config file (`jcom.JovianDSSCfg`, read with yaml.v3)

```yaml
loglevel: Info            # yaml:"loglevel"; must parse as a logrus level, or the controller exits
logfile: /tmp/csi-log     # yaml:"logfile"; NOTE: docs and deploy/cfg/cfg.yaml say "logpath", which is ignored
pool: Pool-0              # top level; "endpoint.pool" in the docs is ignored
endpoint:                 # RestEndpointCfg; json tags only, matched by lowercased field name
  addrs: [192.168.0.100]  # only the first one is used
  port: 82
  prot: https
  user: admin
  pass: admin
  tries: 3                # not used
  idletimeout: 30s        # REQUIRED Go duration (http.Client timeout)
iscsi:                    # required by the iscsi build
  iqn: iqn.csi.2019-04    # target IQN prefix (this is the default)
  addrs: [192.168.0.100]  # portals sent to the nodes
  port: 3260
  # namelen/passlen: declared, never read (and key names do not match)
nfs:                      # required by the nfs build
  addrs: [192.168.0.100]  # NFS server addresses sent to the nodes
```

- The file is delivered as a Secret:
  `kubectl create secret -n joviandss-csi generic jdss-controller-cfg --from-file ./deploy/cfg/cfg.yaml`.
- It is mounted at `/config` and passed as
  `--config=/config/cfg.yaml`.
- Changes need a controller restart.
- The user and password in the file are the **appliance admin
  credentials**.

## Manifests (`deploy/`)

| Path | Contents |
|---|---|
| `deploy/joviandss/namespace.yaml` | namespace `joviandss-csi` |
| `deploy/joviandss/crdt/` | VolumeSnapshot, VolumeSnapshotContent and VolumeSnapshotClass CRDs |
| `deploy/joviandss/snapshot-controller/` | upstream snapshot-controller with RBAC (kustomize) |
| `deploy/joviandss/iscsi/joviandss-csi-controller.yaml` | StorageClass `joviandss-sc`, VolumeSnapshotClass `joviandss-snapshot-sc`, CSIDriver (`attachRequired: true`), RBAC, controller StatefulSet |
| `deploy/joviandss/iscsi/joviandss-csi-node.yaml` | node RBAC and DaemonSet |
| `deploy/joviandss/iscsi/classes.yaml` | duplicate class definitions (backlog 32) |
| `deploy/joviandss/nfs/…` | the same for NFS: `joviandss-nfs-sc`, image `opene/joviandss-csi-nfs:latest`, no iSCSI host mounts |
| `deploy/cfg/cfg.yaml` | sample config |
| `deploy/example/` (and `example/nfs/`) | nginx with a PVC, a static PV (`vp_pv-test`), a snapshot |
| `deploy/dev/` | old development manifests |
| `deploy/talos/` | Talos machine-config patches: kernel modules, security, workload isolation |
| `deploy/container/` | Dockerfiles, the `iscsiadm` wrapper, a bundled `csc` binary |

### Controller pod

- `hostNetwork: true`, and the plugin container runs `privileged: true`
  even though it only needs REST (review S4).
- Sidecars, all from `registry.k8s.io/sig-storage` (from `2d94828`):
  - csi-provisioner v2.1.2, with `--volume-name-prefix=pvc-ns`
  - csi-snapshotter v6.2.3
  - csi-attacher v3.1.0

  The registry is current, but these versions are old.
- Socket: the hostPath directory
  `/var/lib/kubelet/plugins/com.open-e.joviandss.csi.cntr`, mounted at
  `/var/lib/csi/sockets/pluginproxy` in the sidecars and at `/csi` in the
  plugin.

### Node pod

- Privileged and `hostNetwork`. The host root is mounted at `/host`, which
  `iscsiadm` uses through chroot and the device path through
  `/host/dev/disk/by-path`.
- `/var/lib/kubelet/pods` is mounted with bidirectional propagation.
- iSCSI state directories: `/var/lib/iscsi`, `/etc/iscsi` (from the host
  directory `/system/iscsi`), the lock directories, and `/usr/local/lib`.
  These are Talos-shaped paths (backlog 28).
- Sidecar: csi-node-driver-registrar v1.2.0.
- The socket is
  `/var/lib/kubelet/plugins_registry/com.open-e.joviandss.csi/csi.sock`,
  with the same path given as `--kubelet-registration-path`. The plugin
  socket sits in `plugins_registry/` instead of `plugins/<driver>/`, and
  the directory name does not match either driver name (review B2).
- `--loglevel=DEBUG`, which logs full requests (review S2).

## Platform

- The primary test platform is **Talos Linux**. See `docs/talos.md` (the
  iscsi-tools extension and machine patches) and `docs/pod-security.md`
  (the namespace needs the privileged Pod Security level).
- On other distributions, set `ISCSIADM_HOST_PATH` (for example
  `/usr/sbin/iscsiadm`) and review the iSCSI host mounts. The wrapper's
  default is the Talos path (review B1).
- Test assets outside this repo: `kub-testing/` holds the csi-sanity runs,
  `project-status.md` and the dev-registry article that design 0001
  references.
- `test/` in this repo holds old Vagrant/Ansible environments (CentOS,
  Ubuntu) and Python test scripts. The last change to them was on
  2020-06-08.
