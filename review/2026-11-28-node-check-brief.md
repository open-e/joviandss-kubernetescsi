> Kept with ADR 0003 as the source of its question 54. An agent drafted
> this brief on 2026-11-28 on the user's request, as a task for an
> implementing agent. The text below this note is that draft, unchanged.
> ADR 0003 now holds its content: the decision in question 54, the work in
> `impl_plugin_ctrl_publish_looks_its_node_up`, and the code under Code
> segments. Where the two differ, ADR 0003 holds. The section
> "Documentation" below predates question 54: it says not to edit ADR 0003,
> which has since taken the change in.

# Task: ControllerPublishVolume checks that the node exists (client-go)

## Goal

In the JovianDSS CSI plugin, make `ControllerPublishVolume` answer `NOT_FOUND`
when the request's `node_id` names no Kubernetes Node, before it sends any
request to the appliance. Use client-go to look the Node up.

Repository: `/home/user/repos/joviandss-kubernetescsi`, branch `master`.
Line numbers below are from commit `ba9c710` plus the uncommitted working tree;
they may have drifted, so find the code by name.

Read `CLAUDE.md` first. It says `../jdss-rest-api-spec` is reference only, and
that tests touch real appliances.

## Background (already verified)

- **The bug.** `ControllerPublishVolume` (`pkg/controller/controllerplugin.go:874-951`)
  only logs `node_id` (`:883`). A publish to a node that does not exist succeeds
  and creates an iSCSI target on the appliance (`cp.d.PublishVolume`, `:910`).
- **The spec.** CSI requires `5 NOT_FOUND` for "Node does not exist"
  (ControllerPublishVolume errors table). For unpublish it says the plugin SHOULD
  answer `OK` when the node is gone and the volume can be regarded as unpublished.
- **csi-sanity.** The test "should fail when the node does not exist" (csi-test
  v5.6.0, `pkg/sanity/controller.go:833-863`) publishes a real volume to the
  made-up ID `fake-node-id-<10 chars of a UUID>` and expects `NotFound`. That ID is
  a valid Kubernetes node name, so only a real lookup can refuse it.
- **`node_id` is already the Kubernetes node name.**
  - The node DaemonSet passes `--nodeid=$(KUBE_NODE_NAME)`, with `KUBE_NODE_NAME`
    taken from `spec.nodeName` (`deploy/joviandss/iscsi/joviandss-csi-node.yaml:99`,
    `:105-109`). The NFS and dev manifests do the same.
  - The flag fills `jcom.NodeID` (`app/joviandssplugin/main.go:105`), and
    `GetNodeId` returns it (`pkg/node/host.go:26-51`).
  - Do not change how the node ID is made.
- **RBAC is already in place.** The controller ClusterRole has
  `nodes: get, list, watch`:
  - `deploy/joviandss/iscsi/joviandss-csi-controller.yaml:65-66`
  - `deploy/joviandss/nfs/joviandss-csi-controller.yaml:65-66`
  - `deploy/dev/controller.yaml:67-68`

  It is bound to `joviandss-csi-controller-service-account`, which the
  controller pod uses. No manifest change is needed.
- **Reference implementation** (read only, do not copy its other features):
  `/home/user/repos/iscsi-csi-ngxstorage-driver`
  - `pkg/helper/attachment.go:43-56`: `AssertNodeExists`
  - `vendor/github.com/NGXStorage/csi-ngxstorage-utils/kubernetes/attachments.go:123-135`: `NodeExists`
  - `pkg/driver/controller.go:401`: where it is called
- **The repo today.**
  - Go 1.26, no `vendor/` directory, and no Kubernetes dependencies in `go.mod`.
  - `SetupControllerPlugin` (`pkg/controller/controllerplugin.go:167`) is called
    by the gRPC server (`pkg/pluginserver/pluginserver.go:84`). The debug command
    line tools in `cmd/controller/*.go` and `cmd/controller/publishvolume/*.go`
    call it too, and they run outside any cluster.
  - The controller runs as one replica with leader election off
    (`joviandss-csi-controller.yaml:133`, `:160`).

## Required behaviour

In `ControllerPublishVolume`:

1. **Empty `node_id`: `InvalidArgument`.** This check is new. ADR 0003 question
   21 decided it, but it is not in the code yet. Put it at the top of the
   function, before `jdrvr.NewVolumeDescFromCSIID`.
2. **Leave the other checks alone.** The volume ID parse and the capability
   check keep their current behaviour and order.
3. **The node check.** Add it after the volume ID is parsed and the capability
   is checked, and before `cp.d.PublishVolume`. No appliance request may happen
   before it.
   - **The Node exists:** continue as today.
   - **The name cannot be a Kubernetes node name:** answer `NotFound` without
     calling the API. Use `validation.IsDNS1123Subdomain` from
     `k8s.io/apimachinery/pkg/util/validation`; a non-empty result means invalid.
   - **The API answers 404** (`apierrors.IsNotFound`): answer `NotFound`, with
     a message that names the node, e.g. `node "x" not found`.
   - **Any other API error** (timeout, connection refused, 5xx): answer
     `Unavailable`, with the node name and the error in the message.
   - **The API answers 403** (`apierrors.IsForbidden`): also `Unavailable`, but
     the message must say the controller's ServiceAccount needs `get` on `nodes`.
   - **No lookup configured** (not running in a cluster): skip the check and
     behave as today.
4. **Do not touch `ControllerUnpublishVolume`.** It gets no node check.
5. **The check applies to both protocols.** The iSCSI and NFS builds share
   `ControllerPublishVolume`.

## Design

### New file `pkg/controller/nodes.go`

```go
// nodeLookup tells whether a Kubernetes Node of the given name exists.
// A name that cannot be a node name is reported as not existing.
type nodeLookup interface {
	nodeExists(ctx context.Context, name string) (bool, error)
}

type kubeNodes struct {
	client kubernetes.Interface
}

func (k *kubeNodes) nodeExists(ctx context.Context, name string) (bool, error) {
	if len(validation.IsDNS1123Subdomain(name)) > 0 {
		return false, nil
	}
	_, err := k.client.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
	switch {
	case err == nil:
		return true, nil
	case apierrors.IsNotFound(err):
		return false, nil
	default:
		return false, err
	}
}

// newKubeNodes returns nil, nil outside a Kubernetes cluster.
func newKubeNodes() (nodeLookup, error) {
	cfg, err := rest.InClusterConfig()
	if errors.Is(err, rest.ErrNotInCluster) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &kubeNodes{client: client}, nil
}
```

### Changes to existing code

- **A new field on `ControllerPlugin`:** `nodes nodeLookup`. Nil means no check.
- **Set it in `SetupControllerPlugin`**, near the end, with `newKubeNodes()`:
  - Not in a cluster: log a warning, e.g. "not running in a Kubernetes cluster:
    ControllerPublishVolume will not check that nodes exist", and leave it nil.
    The command line tools in `cmd/controller/` keep working that way.
  - In a cluster, but the config or client cannot be built: return the error, so
    the controller fails at startup instead of failing every publish.
  - Enabled: log it once at Info level.
- **Use the request context** for the `Get`. Do not add a cache, an informer, a
  retry loop or a new command line flag.
- **Follow the existing style.**
  - Logging: logrus, with the request logger `l` from
    `cp.l.WithFields(...)`.
  - Errors: `status.Error` / `status.Errorf` with `codes.*`.
  - Never log tokens or the rest config.

## Dependencies

- **Add `k8s.io/client-go`, `k8s.io/api` and `k8s.io/apimachinery`**, all at the
  same `v0.X.Y`. Use `go get`, then `go mod tidy`. Do not vendor.
- **Do not raise the `go 1.26` line in `go.mod`.** If the newest client-go needs
  a newer Go, pick the newest release that does not, and say so.
- **Report version changes.** If `go mod tidy` changes the version of an
  existing direct dependency (grpc, protobuf, the CSI spec library, logrus),
  list each change in your report.

## Tests

Run `make vet` and `make test` (`Makefile:82-86`). Both must pass. Do not run
anything against a real appliance. Do not run csi-sanity or anything in
`../kub-testing`; the user does that (kub-testing T17).

### 1. `pkg/controller/nodes_test.go`: `kubeNodes` with a fake clientset

Use `k8s.io/client-go/kubernetes/fake`: `fake.NewClientset(...)`, or
`NewSimpleClientset` if the chosen version has no `NewClientset`. Cases:

- **Node `worker-1` exists:** `true, nil`.
- **`worker-2` is missing:** `false, nil`.
- **The `get nodes` call fails** (use `PrependReactor("get", "nodes", ...)` to
  return a plain error): `false` and that error.
- **The call is refused with `apierrors.NewForbidden(...)`:** the caller can tell
  it is Forbidden.
- **Invalid names** `Worker_1`, `a/b` and `-x`: `false, nil`, and the fake
  clientset records no action (`len(client.Actions()) == 0`).

### 2. `ControllerPublishVolume` with a stub lookup and a stub driver

Copy the pattern of `listController()` (`pkg/controller/lists_test.go:48-53`) and
`volumeDriver` (`pkg/controller/volumes_test.go:19-25`): the stub embeds
`jdrvr.CSIDriver` and overrides only `PublishVolume`, recording that it was
called. Cases:

- **Empty `node_id`:** `InvalidArgument`, and PublishVolume is not called.
- **The lookup says the node is missing:** `NotFound`, and PublishVolume is not
  called.
- **The lookup returns an error:** `Unavailable`, and PublishVolume is not called.
- **The node exists:** PublishVolume is called once, and the response is as before.
- **`nodes` is nil:** PublishVolume is called (today's behaviour).

The success path reads the global `jcom.PluginProtocol` and the endpoint
configs. Set what it needs in the test, and restore the global afterwards.

## Documentation

- **`docs/architecture/04-request-flows.md`**, section "ControllerPublishVolume
  and ControllerUnpublishVolume". The line "`node_id` is ignored on both
  protocols" is no longer true for publish. Say that publish looks up the
  Kubernetes Node, and list the answers above. Keep that unpublish ignores
  `node_id`, and that nothing restricts which node may connect.
- **`CHANGELOG.md`**: one entry under `[Unreleased]`, in the file's existing
  style.
- **Do not edit `docs/adr/0003-iscsi-csi-operational-compliance.md`.** It has
  uncommitted changes, and its question 20 records the user's decision to check
  nothing for now. In your report, list the entries of that file this change
  affects:
  - question 20 `td_plugin_ctrl_publish_node_not_checked`
  - `bug_plugin_ctrl_publish_volume_node_id_never_checked`
  - `rule_csi_publish_to_missing_node_answers_not_found`
  - the kub-testing T17 references
- **Wording.** When you write docs, follow the `rule_adr_wording_*` entries in
  the Wording section of `docs/adr/README.md`. Plain sentences, one point each.

## Out of scope

- A node check in `ControllerUnpublishVolume`.
- Checks based on VolumeAttachments, such as `FAILED_PRECONDITION` for a volume
  published to another node, or keeping a shared target.
- Per-node target access: allow lists or CHAP (ADR 0003 question 7).
- Any change to manifests, RBAC or node ID generation.
- Any change to `../jdss-rest-api-spec`, `../kub-testing` or
  `../iscsi-csi-ngxstorage-driver`.
- Committing or pushing, unless the user asks.

## Report when done

- The files changed, each with one line on what changed.
- The client-go version chosen and why, and any changes to existing
  dependencies.
- The output summary of `make vet` and `make test`.
- The ADR 0003 entries listed above, as the ones that need the user's decision.
- Anything you could not do, or decided differently from this brief, and why.
