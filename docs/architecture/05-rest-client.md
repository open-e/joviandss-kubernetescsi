# 05. REST client (`pkg/rest`)

The controller talks to JovianDSS through the appliance's REST API,
version **v3** (`api/v3/...`), over HTTPS with basic auth. The node never
uses REST.

## Structure

```
RestEndpoint            (rest.go)      one per driver, holds cfg + RestProxy + logger
  └─ RestProxy.Send()   (rproxy.go)    the only HTTP code path
       URL = <prot>://<addrs[0]>:<port>/<path>
       JSON body ("{}" when nil), Basic auth, User-Agent "Kubernetes CSI Plugin"
       returns (status, body, RestError)
  └─ resource files     storageapi.go, clones.go, targets.go, pools.go,
                        nas_*.go, shares.go, entrielisters.go
       build path → Send → unmarshal GeneralResponse{data, error} → classify error
```

`SetupEndpoint` is called twice: once inside the driver constructor and
once directly in the controller (`cp.re`, which is unused).

Transport settings:

- `http.Client.Timeout` is the `endpoint.idletimeout` value from the
  config, a Go duration such as `30s`.
  - If the value is missing or invalid, `SetupRestProxy` fails.
  - That error is ignored, so the first request panics (review C17).
- `IdleConnTimeout` is 30 s.
- **TLS verification is off** (`InsecureSkipVerify: true`, `rproxy.go:251`),
  and there is no setting to turn it on.
- **Only `addrs[0]` is used.** `tries` is stored but never read, so there
  is no retry and no failover (review R1).
- If the request fails at the transport level (unreachable, DNS, timeout),
  every branch reads `res.StatusCode` with `res == nil`. The process
  panics (review C3), so the controller crash-loops while the appliance is
  down.

## Endpoints used

All paths are relative to `api/v3/`. `<p>` is the pool, `<v>` is a VDS and
`<s>` is an SDS.

| Purpose | Method and path | Driver |
|---|---|---|
| Pool capacity | `GET pools/<p>` | both |
| zvol | `GET`, `DELETE pools/<p>/volumes/<v>`, `POST pools/<p>/volumes` | iSCSI |
| zvol listing | `GET pools/<p>/volumes?page=&_dc=` | iSCSI |
| zvol snapshot | `POST pools/<p>/volumes/<v>/snapshots`, `GET`, `DELETE …/snapshots/<s>` | iSCSI |
| All zvol snapshots | `GET pools/<p>/volumes/snapshots?page=&_dc=` | iSCSI |
| Snapshots of one zvol | **stub, makes no request** (`entrielisters.go:53`) | iSCSI |
| zvol clone | `POST pools/<p>/volumes/<v>/clone {name, snapshot}` | iSCSI |
| Clones of a snapshot | `GET`, `DELETE pools/<p>/volumes/<v>/snapshots/<s>/clones[/<c>]` | iSCSI |
| iSCSI target | `POST pools/<p>/san/iscsi/targets`, `GET`, `DELETE …/targets/<iqn>` | iSCSI |
| Target LUN | `POST …/targets/<iqn>/luns`, `DELETE …/luns/<v>` | iSCSI |
| NAS volume | `GET`, `DELETE pools/<p>/nas-volumes/<v>`, `POST pools/<p>/nas-volumes` | NFS |
| NAS volume listing | `GET pools/<p>/nas-volumes?page=&_dc=` | NFS |
| NAS snapshot | `POST`, `GET`, `DELETE pools/<p>/nas-volumes/<v>/snapshots[/<s>]` | NFS |
| All NAS snapshots | `GET pools/<p>/nas-volumes/snapshots?page=&_dc=` | NFS |
| Snapshots of one NAS volume | `GET pools/<p>/nas-volumes/<v>?page=&_dc=`. The `/snapshots` suffix looks missing (`entrielisters.go:198`); verify against the appliance. | NFS |
| NAS clone | `POST`, `GET`, `DELETE pools/<p>/nas-volumes/<v>/snapshots/<s>/clones[/<c>]` | NFS |
| NFS share | `POST shares`, `DELETE shares/<name>` | NFS |

The REST API reference is kept outside this repo. Design 0002 cites
`jdss-rest-api-spec/v4/…`, and the plugin stays on v3 paths.

## Error model (`errors.go`)

`RestError` is an interface with `Error()` and `GetCode()`. A **nil**
value means success. Two helpers:

- `jrest.ErrCode(err)` is nil-safe and returns `RestErrorOk` (0) for nil.
- `jrest.GetError(code, msg)` builds an error.

| Code | Meaning | Typical CSI mapping in the controller |
|---|---|---|
| `RestErrorOk` (0) | success | — |
| `FailureUnknown` (1), `StorageFailureUnknown` (8) | unclassified | `Internal` |
| `ResourceBusy` (2), `…SnapshotHasClones` (11), `…VolumeHasSnapshots` (12) | dependants exist | `FailedPrecondition` (CreateSnapshot: `Aborted`) |
| `ResourceExists` (3) | already there | `AlreadyExists`, or success in idempotent paths |
| `RequestMalfunction` (4), `RPM` (7) | bad request or unparsable response | `Internal` |
| `ResourceDNE` (5), `…DNEVolume` (14), `…DNETarget` (15), `…DNEShare` (16) | not found | `NotFound`, or success in delete paths |
| `UnableToConnect` (6), `RequestTimeout` (9) | transport | `Internal` (in practice the panic in C3 happens first) |
| `ArgumentIncorrect` (10) | local validation | `Internal` / `Aborted` |
| `OutOfSpace` (13) | pool full | `ResourceExhausted` |

`ErrorFromErrorT` classifies the appliance's
`{"error": {"class", "errno", "message"}}` body using:

- the errno, and
- a set of regexes over the message and class: ZFS messages such as
  `dataset already exists`, `snapshot has dependent clones` and
  `volume has children`, and appliance classes such as
  `opene.exceptions.ItemNotFoundError`.

**This classification is fragile.** It depends on the exact wording of
messages on the appliance version, and one pattern is a hard-coded test
string (`targetDneMsgPattern`, review R3). Check it first when an
appliance upgrade changes behaviour.

## Response decoding (`types.go`)

- Volumes, snapshots and NAS volumes have custom `UnmarshalJSON` functions
  that parse sizes given as strings, and dates.
- Known mismatches with current appliances:
  - `Encryption` is declared as `string`, but newer JovianDSS releases send
    an object. **Every GetVolume and ListVolumes of an existing volume then
    fails to decode** (design 0002 F1, backlog 36).
  - The snapshot `creation` layout is zero-padded, while the
    documentation shows values that are not (backlog 37, unverified).
- `ClonesNames()` on a snapshot splits its `clones` field. The driver uses
  it to find dependants.

## Async behaviour

`CreateTarget` handles HTTP 202 by polling `GetTarget` 10 times with no
sleep and no break (review R2). `PublishVolume` then polls 3 more times,
sleeping 1 s only on DNE.
