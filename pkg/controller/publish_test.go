package controller

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	log "github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	k8stesting "k8s.io/client-go/testing"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jdrvr "github.com/open-e/joviandss-kubernetescsi/pkg/driver"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// node makes a Node object of the cluster named name.
func node(t *testing.T, name string) runtime.Object {
	t.Helper()
	obj, err := scheme.Scheme.New(schema.GroupVersionKind{Version: "v1", Kind: "Node"})
	if err != nil {
		t.Fatal(err)
	}
	m, err := meta.Accessor(obj)
	if err != nil {
		t.Fatal(err)
	}
	m.SetName(name)
	return obj
}

// kubeNodes asks the API for the Node of a name: one that exists is
// there, one the API does not have is not, and an API that fails or
// refuses gives its error, which tells a refusal apart. A name that cannot
// be the name of a Node is not there, and the API gets no request (Testing
// step 7; question 54).
func TestKubeNodes(t *testing.T) {
	client := fake.NewClientset(node(t, "worker-1"))
	k := &kubeNodes{client: client}
	if ok, err := k.nodeExists(bg, "worker-1"); !ok || err != nil {
		t.Errorf("worker-1, which exists: %t, %v", ok, err)
	}
	if ok, err := k.nodeExists(bg, "worker-2"); ok || err != nil {
		t.Errorf("worker-2, which does not: %t, %v", ok, err)
	}
	for _, name := range []string{"Worker_1", "a/b", "-x", ""} {
		client.ClearActions()
		if ok, err := k.nodeExists(bg, name); ok || err != nil {
			t.Errorf("%q: %t, %v", name, ok, err)
		}
		if n := len(client.Actions()); n != 0 {
			t.Errorf("%q sent the API %d requests", name, n)
		}
	}

	failing := fake.NewClientset(node(t, "worker-1"))
	failing.PrependReactor("get", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("connection refused")
	})
	if ok, err := (&kubeNodes{client: failing}).nodeExists(bg, "worker-1"); ok || err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("an API that fails: %t, %v", ok, err)
	}
	refusing := fake.NewClientset(node(t, "worker-1"))
	refusing.PrependReactor("get", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "nodes"}, "worker-1", errors.New("no get"))
	})
	if ok, err := (&kubeNodes{client: refusing}).nodeExists(bg, "worker-1"); ok || !apierrors.IsForbidden(err) {
		t.Errorf("an API that refuses: %t, %v", ok, err)
	}
}

// stubLookup answers the lookup of a node as it is set, and keeps the
// context of its call.
type stubLookup struct {
	exists bool
	err    error
	asked  []string
	ctx    context.Context
}

func (s *stubLookup) nodeExists(ctx context.Context, name string) (bool, error) {
	s.asked, s.ctx = append(s.asked, name), ctx
	return s.exists, s.err
}

// publishDriver stands for a driver in a publish, and counts its calls.
type publishDriver struct {
	jdrvr.CSIDriver
	calls int
}

func (d *publishDriver) PublishVolume(ctx context.Context, pool string, ld jdrvr.LunDesc, prefix string, readonly bool) (*map[string]string, jrest.RestError) {
	d.calls++
	return &map[string]string{"iqn": prefix + ":t", "target": "t", "lun": "0"}, nil
}

type ctxKey struct{}

// ControllerPublishVolume asks the lookup for its node after it checks the
// volume ID and the capability, with the request's context, and before the
// driver: a publish without a node ID answers InvalidArgument; a node the
// cluster does not have answers NotFound, which names it; an API that
// fails answers Unavailable with the cause, and a refusal says that the
// controller's service account needs get on nodes; in none of these is the
// driver called. A node that exists, or no lookup, goes on to the driver
// (Testing step 7; question 54).
func TestControllerPublishLooksItsNodeUp(t *testing.T) {
	saved := jcom.PluginProtocol
	jcom.PluginProtocol = jcom.ISCSI
	t.Cleanup(func() { jcom.PluginProtocol = saved })
	l := log.New()
	l.SetOutput(io.Discard)
	forbidden := apierrors.NewForbidden(schema.GroupResource{Resource: "nodes"}, "node-1", errors.New("no get"))
	for _, c := range []struct {
		what   string
		node   string
		lookup *stubLookup // nil for no lookup
		code   codes.Code
		words  []string
	}{
		{"no node ID", "", &stubLookup{exists: true}, codes.InvalidArgument, []string{"Node ID"}},
		{"a node the cluster does not have", "node-1", &stubLookup{}, codes.NotFound, []string{`node "node-1" not found`}},
		{"an API that fails", "node-1", &stubLookup{err: errors.New("connection refused")}, codes.Unavailable, []string{"node-1", "connection refused"}},
		{"an API that refuses", "node-1", &stubLookup{err: forbidden}, codes.Unavailable, []string{"node-1", "get on nodes"}},
		{"a node that exists", "node-1", &stubLookup{exists: true}, codes.OK, nil},
		{"no lookup", "node-1", nil, codes.OK, nil},
	} {
		d := &publishDriver{}
		cp := &ControllerPlugin{l: l, le: l.WithField("test", t.Name()), d: d, pool: "Pool-0", iqnPrefix: jcom.DefaultIqnPrefix,
			iscsiEndpointCfg: jcom.ISCSIEndpointCfg{Addrs: []string{"192.0.2.10"}}}
		if c.lookup != nil {
			cp.nodes = c.lookup
		}
		ctx := context.WithValue(bg, ctxKey{}, c.what)
		rsp, err := cp.ControllerPublishVolume(ctx, &csi.ControllerPublishVolumeRequest{VolumeId: "v_a", NodeId: c.node, VolumeCapability: defaultVolumeCapability})
		if status.Code(err) != c.code {
			t.Errorf("%s: %v, want %s", c.what, err, c.code)
		}
		for _, w := range c.words {
			if !strings.Contains(status.Convert(err).Message(), w) {
				t.Errorf("%s: %q does not name %s", c.what, status.Convert(err).Message(), w)
			}
		}
		wantCalls := 0
		if c.code == codes.OK {
			wantCalls = 1
			if rsp.PublishContext["iqn"] != jcom.DefaultIqnPrefix+":t" {
				t.Errorf("%s: the context %v", c.what, rsp.PublishContext)
			}
		}
		if d.calls != wantCalls {
			t.Errorf("%s: the driver called %d times, want %d", c.what, d.calls, wantCalls)
		}
		if c.lookup != nil && c.node != "" {
			if len(c.lookup.asked) != 1 || c.lookup.asked[0] != c.node || c.lookup.ctx.Value(ctxKey{}) != c.what {
				t.Errorf("%s: the lookup asked for %q, with the request's context: %t", c.what, c.lookup.asked, c.lookup.ctx.Value(ctxKey{}) == c.what)
			}
		}
		if c.lookup != nil && c.node == "" && len(c.lookup.asked) != 0 {
			t.Errorf("%s: the lookup asked for %q", c.what, c.lookup.asked)
		}
	}

	// a name that cannot be a Node's sends neither the API nor JovianDSS a
	// request, the driver behind the fake
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	client := fake.NewClientset(node(t, "worker-1"))
	cp.nodes = &kubeNodes{client: client}
	for _, name := range []string{"Worker_1", "a/b", "-x", "fake-node-id-0123456789"} {
		_, err := cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: "v_a", NodeId: name, VolumeCapability: defaultVolumeCapability})
		wantCode(t, "a publish to "+name, err, codes.NotFound)
		noRequest(t, app, "a publish to "+name)
	}
	if got := len(client.Actions()); got != 1 {
		t.Errorf("the API got %d requests, want the one of the name a Node may have", got)
	}
}

// The setup outside a cluster leaves the lookup out and warns once that
// the check is off; inside one, a client that cannot be built fails the
// setup (question 54).
func TestSetupOfTheNodeLookup(t *testing.T) {
	app := newFakeJovian(t)
	saved := jcom.PluginProtocol
	jcom.PluginProtocol = jcom.ISCSI
	t.Cleanup(func() { jcom.PluginProtocol = saved })
	logFile := filepath.Join(t.TempDir(), "log")
	cfg := jcom.JovianDSSCfg{LLevel: "Warn", LDest: logFile, Pool: "Pool-0", RestEndpointCfg: app.cfg, ISCSIEndpointCfg: &jcom.ISCSIEndpointCfg{}}

	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	var cp ControllerPlugin
	if err := SetupControllerPlugin(&cp, &cfg); err != nil || cp.nodes != nil {
		t.Fatalf("outside a cluster: error %v, lookup %v", err, cp.nodes)
	}
	text, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(text), "will not check that nodes exist"); n != 1 || !strings.Contains(string(text), "level=warn") {
		t.Errorf("outside a cluster, the log holds the warning %d times: %s", n, text)
	}
	if cp.volumesInProcess == nil {
		t.Error("the setup made no map of the volumes in process")
	}

	// inside a cluster, without the service account's token
	if _, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token"); err == nil {
		t.Skip("this host has the token of a service account")
	}
	t.Setenv("KUBERNETES_SERVICE_HOST", "192.0.2.1")
	t.Setenv("KUBERNETES_SERVICE_PORT", "443")
	cp = ControllerPlugin{}
	if err := SetupControllerPlugin(&cp, &cfg); err == nil || !strings.Contains(err.Error(), "Kubernetes client") {
		t.Errorf("inside a cluster, a client that cannot be built: %v", err)
	}
	if got := app.sent(); len(got) != 0 {
		t.Errorf("the setup sent %q", got)
	}
}

// targetPaths are the paths of the target of v_a under the default prefix.
func targetPaths() (iqn, targets, target, luns string) {
	iqn = jcom.DefaultIqnPrefix + ":" + jcom.TargetNameHash("v_a")
	targets = "/san/iscsi/targets"
	return iqn, targets, targets + "/" + iqn, targets + "/" + iqn + "/luns"
}

// A successful iSCSI publish gives the node the addresses, the port, 3260
// when iscsi.port is not set and the port set otherwise, and fs_type, the
// type of the capability, ext4, or "undefined" when it names none. A
// publish of a volume that is attached already, with the same readonly
// flag, answers OK with the same context, though JovianDSS answers the
// repeated attach busy; one with the other flag answers AlreadyExists; an
// attach refused for another reason answers an error; a publish of a
// volume that does not exist answers NotFound and leaves no target
// (Testing steps 4 and 16; questions 35, 87 and 167).
func TestControllerPublishAnswers(t *testing.T) {
	iqn, targets, target, luns := targetPaths()
	busy := recorded(t, "errors", "AttachVolumeToTarget", "409_ItemConflictErrorVolumeDevIsAlreadyUsed.json")
	lunsOf := func(mode string) func(applianceRequest) (int, interface{}) {
		return func(applianceRequest) (int, interface{}) {
			return 200, data([]object{{"name": "v_a", "lun": 0, "mode": mode}})
		}
	}
	for _, c := range []struct {
		what     string
		port     int
		vc       *csi.VolumeCapability
		readonly bool
		attach   func(applianceRequest) (int, interface{})
		luns     func(applianceRequest) (int, interface{})
		code     codes.Code
	}{
		{"a first publish, no port, no type", 0, mountCap(snw, ""), false, created, nil, codes.OK},
		{"a first publish, port 3261, ext4", 3261, mountCap(snw, "ext4"), false, created, nil, codes.OK},
		{"a read-only publish of ext4", 0, mountCap(snro, "ext4"), true, created, nil, codes.OK},
		{"a repeat, the same flag", 0, mountCap(snw, ""), false, busy, lunsOf("wt"), codes.OK},
		{"a repeat, read-only", 0, mountCap(snro, ""), true, busy, lunsOf("ro"), codes.OK},
		{"a repeat, the other flag", 0, mountCap(snw, ""), true, busy, lunsOf("wt"), codes.AlreadyExists},
		{"an attach that LUN 0 refuses", 0, mountCap(snw, ""), false,
			recorded(t, "errors", "AttachVolumeToTarget", "409_ItemConflictErrorLunIsAlreadyUsedIn.json"),
			func(applianceRequest) (int, interface{}) {
				return 200, data([]object{{"name": "v_other", "lun": 0, "mode": "wt"}})
			}, codes.AlreadyExists},
		{"an attach refused busy, of another volume", 0, mountCap(snw, ""), false, busy,
			func(applianceRequest) (int, interface{}) { return 200, data([]object{}) }, codes.FailedPrecondition},
	} {
		app := newFakeJovian(t)
		cp := app.controller(jcom.ISCSI)
		cp.iscsiEndpointCfg = jcom.ISCSIEndpointCfg{Addrs: []string{"192.0.2.10", "192.0.2.11"}, Port: c.port}
		app.on("POST", targets, created)
		app.on("POST", luns, c.attach)
		if c.luns != nil {
			app.on("GET", luns, c.luns)
		}
		app.on("GET", target, func(applianceRequest) (int, interface{}) { return 200, data(object{"name": iqn, "active": true}) })
		rsp, err := cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: "v_a", NodeId: "node-1", VolumeCapability: c.vc, Readonly: c.readonly})
		if status.Code(err) != c.code {
			t.Errorf("%s: %v, want %s", c.what, err, c.code)
			continue
		}
		if c.code != codes.OK {
			continue
		}
		port, fsType := "3260", "undefined"
		if c.port != 0 {
			port = "3261"
		}
		if named := c.vc.GetMount().GetFsType(); named != "" {
			fsType = named
		}
		want := map[string]string{"iqn": iqn, "target": jcom.TargetNameHash("v_a"), "lun": "0", "addrs": "192.0.2.10,192.0.2.11", "port": port, "fs_type": fsType}
		if !reflect.DeepEqual(rsp.PublishContext, want) {
			t.Errorf("%s: the context %v, want %v", c.what, rsp.PublishContext, want)
		}
	}

	// a volume that does not exist
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	app.on("POST", targets, created)
	app.on("POST", luns, recorded(t, "errors", "AttachVolumeToTarget", "404_ItemNotFoundErrorVolumeNotFoundInPool.json"))
	app.on("DELETE", target, noContent)
	_, err := cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: "v_a", NodeId: "node-1", VolumeCapability: defaultVolumeCapability})
	wantCode(t, "a publish of a volume that does not exist", err, codes.NotFound)
	if got := app.sent(); !reflect.DeepEqual(got, []string{"POST " + api + targets, "POST " + api + luns, "DELETE " + api + target}) {
		t.Errorf("a publish of a volume that does not exist sent %q, want the target deleted", got)
	}
}
