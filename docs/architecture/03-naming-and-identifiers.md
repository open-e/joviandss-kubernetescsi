# 03. Naming and identifiers

The plugin keeps no database. Every object on the appliance is named so
that the CSI request can be mapped to it, and the name can be turned back
into what Kubernetes knows. This is the key to understanding idempotency,
listing and clones.

## Volumes: `VolumeDesc` (`pkg/driver/lunid.go`)

A CSI `CreateVolumeRequest.name` (for example `pvc-ns-1234…`) becomes the
**VDS**, the "volume descriptor string". The VDS is the zvol or NAS volume
name on JovianDSS and also the CSI `volume_id`:

| Prefix | When | VDS | Reversible? |
|---|---|---|---|
| `vp_` | name ≤ 240 chars and matches `^[-\w]+$` | `vp_<name>` | yes |
| `vb_` | other names whose base32 form is ≤ 240 chars | `vb_<JBase32(name)>` (`=` → `-`) | yes |
| `vs_` | anything longer | `vs_<SHA256(name) in upper-case hex>` | no, `Name()` returns the VDS |
| `v_` | parse only | — | no |

- `NewVolumeDescFromName(name)` is used by CreateVolume.
- `NewVolumeDescFromVDS(vds)` and `NewVolumeDescFromCSIID` (the same
  function) are used by every other RPC. The CSI volume ID **is** the VDS.
- `IsVDS(s)` tests `s[0] == 'v'`. The driver uses it to tell CSI-made
  objects from others. Note that it also matches a user snapshot called
  `vacation` (review D5).
- Known decode bug: `vp_my_vol` decodes to `myvol`, because
  `strings.Join(parts[1:], "")` drops the underscores (review D9). It
  affects only `Name()` (messages and logs). The VDS itself stays correct.
- Pre-provisioned volumes: rename an existing zvol to `vp_<anything>` and
  use that as `volumeHandle` in a static PV (README, "NGINX app with PV").

## Snapshots: `SnapshotDesc` (`pkg/driver/snapid.go`)

A CSI snapshot name becomes the **SDS**, the ZFS snapshot name on the
source volume:

| Prefix | SDS |
|---|---|
| `sp_` | `sp_<name>` (≤ 240, `[-\w]`) |
| `sb_` | `sb_<JBase32(name)>` |
| `ss_` | `ss_<SHA256 hex>`. Not reversible, and `Name()` **panics** on it (review C16). |

The **CSI snapshot ID** must identify the volume as well, because the REST
paths are `volumes/<vds>/snapshots/<sds>`. It is therefore a composite:

```
<SDS>_<base64(VDS of source volume)>
e.g. sp_snap-1_dnBfcHZjLW5zLTEyMzQ=
```

`NewSnapshotDescFromCSIID` splits on the **last** `_`, base64-decodes the
volume part and parses the rest as the SDS. `IsSDS(s)` tests
`s[0] == 's'`.

## Clones and intermediate snapshots

- **Clone from a snapshot** (`VolumeContentSource.snapshot`): the plugin
  clones `<src-vds>@<sds>` into the new VDS. No extra objects are made.
- **Clone from a volume** (`VolumeContentSource.volume`): ZFS can only
  clone a snapshot, so the plugin first creates an **intermediate
  snapshot** on the source volume, **named after the new volume's VDS**
  (`vp_<new>`). It then clones it to `vp_<new>`.
  - Because the name starts with `v`, the driver can tell intermediate
    snapshots (`v…`) from user snapshots (`s…`) on the source.
  - When the source is deleted and turns out to be busy,
    `cleanIntermediateSnapshots` deletes every `v…` snapshot that has no
    clones and reports the rest as dependants.
  - `VolumeComply` checks whether an existing volume matches the request
    by reading its ZFS `origin` and comparing it to the requested source.
    This is how a CreateVolume retry becomes idempotent.

```mermaid
flowchart LR
  A["zvol vp_src"] -- "snapshot vp_new<br/>(intermediate)" --> S(("vp_src@vp_new"))
  S -- clone --> B["zvol vp_new"]
  A -- "snapshot sp_daily<br/>(user, CSI)" --> U(("vp_src@sp_daily"))
  U -- clone --> C["zvol vp_restored"]
```

## iSCSI target names (`pkg/driver/targetid.go`, `iscsi_driver.go`)

```
IQN    = <iqn prefix>:<hex(sha256(VDS))>     e.g. iqn.csi.2019-04:3f9a…
target = <hex(sha256(VDS))>                  (publish_context["target"])
LUN    = 0
```

- The IQN prefix is `iscsi.iqn` from the config, with the default
  `iqn.csi.2019-04`.
- There is one target per volume. The target exists only while the
  volume is published, and it does not depend on which node it is
  published to. The plugin ignores `node_id` and sets no initiator ACL
  and no CHAP, so any initiator that can reach the portal can log in.
- The publish context sent to the node is `{iqn, target, lun, addrs,
  port}`. `addrs` and `port` come from the `iscsi:` config section.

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

- The minimum volume size is 16 MiB.
- iSCSI: the size is `limit` if `required == limit`, or else
  `max(required, 16 MiB)`. With no capacity range, both are 0, so the
  first rule applies and a **0-byte** zvol is requested (review K1).
- NFS: `reservation` is set to `required` (if it is > 16 MiB) and `quota`
  to `limit` (if it is ≥ 16 MiB). With no range, the NAS volume is
  unbounded.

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
