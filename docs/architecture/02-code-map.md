# 02. Code map

Module: `github.com/open-e/joviandss-kubernetescsi`, Go 1.26. The code is
about 11k lines of Go, with no unit tests. Inside the module, `pkg/common`
is imported under the alias `jcom` (from `1f1f814`). Other common aliases
are `jrest`, `jdrvr`, `jcntr`, `jnode` and `jidnt`.

## Layers

```mermaid
flowchart TD
  main["app/joviandssplugin/main.go<br/>flags, config, logging"] --> ps["pkg/pluginserver<br/>gRPC server, registers services"]
  cli["app/jdss-csi-cli + cmd/<br/>cobra CLI, calls plugins in-process"] --> ctrl
  cli --> node
  ps --> idn["pkg/identity"]
  ps --> ctrl["pkg/controller<br/>CSI Controller service:<br/>validation, CSI↔driver error mapping"]
  ps --> node["pkg/node<br/>CSI Node service:<br/>iscsiadm, mkfs, mount"]
  ctrl --> drv["pkg/driver<br/>CSIDriver interface<br/>iSCSI and NFS implementations,<br/>ID encoding, listing"]
  drv --> rest["pkg/rest<br/>JovianDSS REST client,<br/>types, error classification"]
  ctrl -.-> rest
  all["pkg/common (jcom)<br/>config structs, globals,<br/>logger-in-context, base32"] -.-> ctrl & node & drv & rest
```

The flow is one-directional. The controller holds a `jdrvr.CSIDriver` (an
interface), and the protocol picks the implementation. The driver holds a
`jrest.RestEndpoint`, and the REST endpoint holds a `RestProxy` (the HTTP
client).

The node package does **not** depend on `driver` or `rest`.

## Packages and files

### `app/`

- `joviandssplugin/main.go`: the plugin binary.
  - It parses the flags (`--controller`, `--node`, `--identity`,
    `--csi-address`, `--soc-type`, `--nodeid`, `--config`, `--loglevel`,
    `--logpath`).
  - If `--config` is given, it reads the YAML into `jcom.JovianDSSCfg`.
  - It calls `jcom.InitVars()`, builds the `PluginServer` and calls `Run()`.
- `jdss-csi-cli/main.go`: starts the cobra CLI in `cmd/`.

### `cmd/`: debug CLI (`jdss-csi-cli`)

This is a debugging CLI that builds CSI requests by hand and calls the
plugin structs in-process, **without Kubernetes**. Its subcommands:

- `controller`: `createVolume`, `deleteVolume`, `listVolumes`,
  `createSnapshot`, `deleteSnapshot`, `listSnapshots`, `publishVolume` and
  `unpublishVolume`.
- `node`: `getinfo` and `stagevolume`.
- `driver`: `createvolume` and the misnamed `deletenasvolume` (its `Use:` is
  also "createvolume").

The `--prt` flag is parsed into a local variable and never used. The
protocol is still decided at compile time.

### `pkg/common` (`jcom`)

- `common.go`:
  - The config structs `JovianDSSCfg`, `RestEndpointCfg`,
    `ISCSIEndpointCfg` and `NFSEndpointCfg`.
  - `SetupConfig` uses yaml.v3. Most fields have only `json:` tags, so the
    keys work only because they are the lowercased field names (see
    [06](06-configuration-and-deployment.md)).
  - `GetLogger`.
  - `WithLogger(ctx, entry)` and `LFC(ctx)`, which return the logger stored
    in the context. **`LFC` panics if no logger was attached.** Every RPC
    handler has to call `WithLogger` first.
  - `JBase32FromStr` and `JBase32ToStr`: base32 with `=` replaced by `-`.
  - `InitVars` and `init()`.
- `vars.go`: the process-wide globals `PluginName`, `PluginProtocol`,
  `PluginProtocolCompileString`, `Version`, `NodeID`, `LogLevel`,
  `LogPath` and `ControllerConfigPath`.

### `pkg/pluginserver`

`GetPluginServer`:

1. Removes a stale unix socket.
2. Calls `net.Listen`.
3. Creates `grpc.NewServer` with a unary interceptor that only logs
   errors. **It does not recover panics**, so a panic in any handler kills
   the process.
4. Registers the services that were asked for.

The controller is registered only if `SetupControllerPlugin` succeeds.
`Run()` calls `Serve`. There is no signal handling and no `GracefulStop`.

### `pkg/identity`

`GetPluginInfo` returns `(PluginName, Version)`. `Probe` returns OK.
`GetPluginCapabilities` always returns `CONTROLLER_SERVICE`.

### `pkg/controller`

- `controllerplugin.go`: the `ControllerPlugin` struct, which holds a
  logger, the pool, a single driver `d`, the REST endpoint `re`, the iSCSI
  and NFS endpoint config, and `iqnPrefix`.
  - `SetupControllerPlugin` picks the driver by `jcom.PluginProtocol`. The
    iSCSI variant needs the `iscsi:` section and the NFS variant needs
    `nfs:`.
  - It implements all Controller RPCs (see
    [04](04-request-flows.md)).
  - Its helpers:
    - `VolumeComply`: the idempotency check for CreateVolume.
    - `createNewVolume`: chooses between an empty volume, a clone of a
      snapshot and a clone of a volume.
    - `capSupported`.
- `listers.go`: turns REST listing results (typed as `interface{}` and
  switched on their concrete type) into CSI `ListVolumes` and
  `ListSnapshots` entries. These functions also rebuild the
  `ContentSource` from the ZFS origin.
- `config.go`: the legacy `ControllerCfg` and `GetConfing`. **Unused.**
- `lunid.go_tmp`: a leftover file. Not compiled.

### `pkg/driver`: protocol drivers and identifiers

- `driver.go`: the `CSIDriver` interface, with 14 methods: volume CRUD,
  snapshot CRUD, the list methods, the two clone paths, Publish and
  Unpublish, and `GetPool`.
- `iscsi_driver.go` (`CSIISCSiDriver`): zvols, the clone flow with an
  intermediate snapshot, cleanup of intermediate snapshots on delete, and
  target create, attach and delete on publish and unpublish.
- `nfs_driver.go` (`CSINFSDriver`): NAS volumes, shares and NAS snapshots
  and clones. `PublishVolume` only builds a context map, and
  `UnpublishVolume` does nothing.
- `lunid.go`: the `LunDesc` interface and `VolumeDesc`, which converts a
  CSI name to a JovianDSS name ("VDS") and back.
- `snapid.go`: `SnapshotDesc`, which converts a snapshot name to an SDS and
  a composite CSI snapshot ID.
- `targetid.go`: `TargetIQN(prefix, ld)`.
- `snaptoken.go`: `CSIListingToken`, the pagination token, and the unused
  `snapshotToken`.
- `common.go`: the generic `getResourcesList[T]`, which pages through REST
  listings until it has `maxret` entries.
- `restwrappers.go`: the "BasedID" functions (base64 of the entry name)
  that are used as pagination cursors.
- `general_volume.go` and `general_snapshot.go`: the protocol-neutral
  `GeneralVolume` and `GeneralSnapshot` returned by `GetVolume` and
  `GetSnapshot`.

### `pkg/rest`: JovianDSS REST client

See [05](05-rest-client.md).

- `rest.go`: `RestEndpoint`, `SetupEndpoint` and the legacy
  `StorageInterface` (unused).
- `rproxy.go`: `RestProxy.Send()`, the single place where HTTP is done.
- `storageapi.go`: volumes and their snapshots.
- `clones.go`: zvol clones.
- `targets.go`: iSCSI targets and LUNs.
- `pools.go`: pools.
- `nas_volumes*.go`, `nas_snapshots.go`, `nas_volumes_snapshots_clones.go`
  and `shares.go`: the NFS side.
- `entrielisters.go`: paged listings (`?page=N&_dc=M`).
- `types.go`, `payload-def.go` and `reqtypes.go`: the request and response
  structs. `types.go` holds the custom `UnmarshalJSON` for sizes and dates.
- `errors.go`: `RestError` (an interface), the `RestError*` codes, and
  `ErrorFromErrorT`, which classifies the appliance's error JSON by errno
  and message regex.

### `pkg/node`: node service

- `nodeplugin.go`: the CSI Node handlers. NodeStage and NodePublish create
  the target directory and then delegate. NodeUnstage and NodeUnpublish
  unmount.
- `stage.go`: `StageVolume` dispatches on `publish_context["protocol_type"]`.
  The value `"NFS"` selects NFS, and anything else selects iSCSI.
- `iscsi_stage.go`: `ISCSiStageVolume`, which runs `iscsiadm` discovery,
  node creation and login, then format-and-mount. It also contains
  `ISCSiUnStageVolume`, which is **never called**.
- `nfs_stage.go`: `NFSStageVolume`, which mounts `addr:/share_path` with
  `nolock`. It also contains `NFSUnStageVolume`, which is **never called**.
- `publish.go`: the generic `PublishVolume`, which bind-mounts the staging
  path to the target path and adds `ro` if requested. `UnpublishVolume`.
- `nfs_publish.go`: `NFSPublishVolume` and `NFSUnpublishVolume`. **Never
  called.**
- `host.go`:
  - `GetNodeId`, which uses `--nodeid`, or else sha256 of the hostname plus
    `/etc/machine-id`.
  - The mount helpers `FormatMountVolume`, `MountNFSVolume`, `BindVolume`,
    `UmountVolume` and `UMountDevice`.
- `targetapi.go` and `target.go`: the **old iSCSI node implementation**,
  which persisted a `starget` file in the staging directory. It is what the
  published image runs. On `master` nothing calls it except the
  `deviceIPPath` constant (`/host/dev/disk/by-path/ip`). Many node findings
  in the 2026-10-02 review point into this file, so they describe the
  published image and not the merged code.

## Cross-cutting conventions

- **Errors:**
  - REST calls return `jrest.RestError`, an interface that is `nil` on
    success. `jrest.ErrCode(err)` is nil-safe and returns `RestErrorOk`
    for nil. Calling `err.GetCode()` directly is not nil-safe, and this
    pattern is behind most of the crashes.
  - The controller converts REST codes to gRPC codes in `switch` blocks in
    every RPC. There is no shared mapping function.
- **Logging:**
  - The logger is logrus. Each RPC creates an entry with
    `request`/`func`/`section` fields and a `traceId` UUID, and passes it
    through the context. Use `jcom.LFC(ctx)` to read it.
  - At `DEBUG`, full requests are logged, including REST bodies and CSI
    requests.
  - `SetupControllerPlugin` creates a **second** logger from the config
    file's `loglevel`/`logfile`. That logger is separate from the one in
    `main`, which uses the flags or the config.
- **Listing results are `interface{}`.** The driver's list methods return
  `[]jrest.ResourceVolume`, `[]ResourceNASVolume` and so on, wrapped in
  `interface{}`, and `listers.go` type-switches on them. A wrong type
  assertion fails silently or returns an error, not a compile error.
- **Locking:** there is none. `volumesInProcess` and `lockVolume` exist but
  are unused, and the map is never initialised. The design relies on the
  CSI sidecars serialising calls per volume.
