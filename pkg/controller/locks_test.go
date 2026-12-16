package controller

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// held tells the keys the controller holds.
func held(cp *ControllerPlugin) []string {
	cp.volumesAccess.Lock()
	defer cp.volumesAccess.Unlock()
	var out []string
	for k, v := range cp.volumesInProcess {
		if v {
			out = append(out, k)
		}
	}
	return out
}

// lockedApp is a fake pool for the calls of the lock: the volumes v_a, of
// 1 GiB, published, and v_src, the snapshot s_1 of v_a, and no v_new.
func lockedApp(t *testing.T) (*fakeJovian, *ControllerPlugin) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	pool := app.zvols("v_new", "v_src", "v_a")
	pool.put("v_src", gib, 65536, "")
	pool.put("v_a", gib, 65536, "")
	app.snapshots = []object{snapshotEntry("v_a", "s_1", 4)}
	app.on("GET", "/volumes/v_a/snapshots/s_1", snapshotRead)
	app.on("GET", "/volumes/v_a/snapshots/s_new", snapshotRead)
	app.on("DELETE", "/volumes/v_a", noContent)
	app.on("DELETE", "/volumes/v_a/snapshots/s_1", noContent)
	iqn, targets, target, luns := targetPaths()
	app.on("POST", targets, created)
	app.on("POST", luns, created)
	app.on("GET", target, func(applianceRequest) (int, interface{}) { return 200, data(object{"name": iqn, "active": true}) })
	app.on("DELETE", luns+"/v_a", noContent)
	app.on("DELETE", target, noContent)
	return app, cp
}

// lockCalls are the calls that change a volume, and the key each takes,
// the name of the volume or of the snapshot on JovianDSS; before holds the
// requests that go out before the lock: the read of the new volume before
// the lock of a clone's source, the search before the lock of a snapshot's
// volume.
var lockCalls = []struct {
	what, key string
	before    []string // the requests before the lock
	run       func(cp *ControllerPlugin) error
}{
	{"CreateVolume", "v_new", nil, func(cp *ControllerPlugin) error {
		_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps()})
		return err
	}},
	{"CreateVolume from a volume, its source", "v_src", []string{"GET " + api + "/volumes/v_new"}, func(cp *ControllerPlugin) error {
		_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromVolume("v_src")})
		return err
	}},
	{"CreateVolume from a snapshot, its volume", "v_a", []string{"GET " + api + "/volumes/v_new", searchFor("s_1")}, func(cp *ControllerPlugin) error {
		_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot("s_1")})
		return err
	}},
	{"DeleteVolume", "v_a", nil, func(cp *ControllerPlugin) error {
		_, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_a"})
		return err
	}},
	{"ControllerPublishVolume", "v_a", nil, func(cp *ControllerPlugin) error {
		_, err := cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: "v_a", NodeId: "node-1", VolumeCapability: defaultVolumeCapability})
		return err
	}},
	{"ControllerUnpublishVolume", "v_a", nil, func(cp *ControllerPlugin) error {
		_, err := cp.ControllerUnpublishVolume(bg, &csi.ControllerUnpublishVolumeRequest{VolumeId: "v_a", NodeId: "node-1"})
		return err
	}},
	{"CreateSnapshot, its source", "v_a", nil, func(cp *ControllerPlugin) error {
		_, err := cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: "new", SourceVolumeId: "v_a"})
		return err
	}},
	{"CreateSnapshot, its name", "s_new", nil, func(cp *ControllerPlugin) error {
		_, err := cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: "new", SourceVolumeId: "v_a"})
		return err
	}},
	{"DeleteSnapshot, its volume", "v_a", []string{searchFor("s_1")}, func(cp *ControllerPlugin) error {
		_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: "s_1"})
		return err
	}},
}

// Every call that changes a volume or a snapshot of it takes the lock of
// the volume's name on JovianDSS: on a held key it answers Aborted, and
// sends JovianDSS nothing past the lock. It releases every key it takes,
// on its way out, as it answers OK and as it answers an error (Testing
// step 22; questions 9, 72 and 83).
func TestLockPerVolumeTaken(t *testing.T) {
	shortPause(t)
	for _, c := range lockCalls {
		app, cp := lockedApp(t)
		if err := cp.lockVolume(c.key); err != nil {
			t.Fatal(err)
		}
		err := c.run(cp)
		if status.Code(err) != codes.Aborted || !strings.Contains(err.Error(), c.key) {
			t.Errorf("%s, %s held: %v, want Aborted naming it", c.what, c.key, err)
		}
		if got := app.sent(); !reflect.DeepEqual(got, c.before) {
			t.Errorf("%s, %s held: sent %q, want %q", c.what, c.key, got, c.before)
		}
		if got := held(cp); !reflect.DeepEqual(got, []string{c.key}) {
			t.Errorf("%s, %s held: the keys held after it %q", c.what, c.key, got)
		}
		cp.unlockVolume(c.key)

		// and with the key free, it runs, and holds nothing after it
		if err := c.run(cp); err != nil {
			t.Errorf("%s: %v", c.what, err)
		}
		if got := held(cp); len(got) != 0 {
			t.Errorf("%s: the keys held after it %q", c.what, got)
		}
		// and after it fails
		app.on("GET", "/volumes/v_new", func(applianceRequest) (int, interface{}) { return 500, nil })
		app.on("DELETE", "/volumes/v_a", func(applianceRequest) (int, interface{}) { return 500, nil })
		app.on("POST", "/volumes/v_a/snapshots", func(applianceRequest) (int, interface{}) { return 500, nil })
		app.on("DELETE", "/volumes/v_a/snapshots/s_1", func(applianceRequest) (int, interface{}) { return 500, nil })
		app.on("POST", "/san/iscsi/targets", func(applianceRequest) (int, interface{}) { return 500, nil })
		_, _, target, _ := targetPaths()
		app.on("DELETE", target, func(applianceRequest) (int, interface{}) { return 500, nil })
		app.on("DELETE", target+"/luns/v_a", func(applianceRequest) (int, interface{}) { return 500, nil })
		c.run(cp)
		if got := held(cp); len(got) != 0 {
			t.Errorf("%s, failing: the keys held after it %q", c.what, got)
		}
	}
}

// The key of a volume is its name on JovianDSS, which is its ID, so that a
// create and a delete of one volume take one lock, in the hash form of a
// long name too; lockVolume makes its map when the plugin has none.
func TestLockKeyIsTheVolumesName(t *testing.T) {
	cp := &ControllerPlugin{}
	if err := cp.lockVolume("v_a"); err != nil || cp.volumesInProcess == nil {
		t.Fatalf("lockVolume without a map: %v", err)
	}
	if err := cp.lockVolume("v_a"); status.Code(err) != codes.Aborted {
		t.Errorf("a second lock of v_a: %v", err)
	}
	cp.unlockVolume("v_a")

	long := strings.Repeat("p", 130)
	app := newFakeJovian(t)
	cp = app.controller(jcom.ISCSI)
	key := hashOf("v", long)
	if err := cp.lockVolume(key); err != nil {
		t.Fatal(err)
	}
	_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: long, VolumeCapabilities: caps()})
	wantCode(t, "CreateVolume of a long name, its hash held", err, codes.Aborted)
	_, err = cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: key})
	wantCode(t, "DeleteVolume of the hash form, held", err, codes.Aborted)
	noRequest(t, app, "the calls on a held hash form")
}

// Of two calls on one volume at the same time, one answers Aborted and
// the other runs alone: two CreateSnapshot of one name on two volumes end
// with one snapshot, and two DeleteVolume of one volume send one delete
// (Testing step 22; questions 9 and 83).
func TestLockOfTwoCallsAtOnce(t *testing.T) {
	for _, c := range []struct {
		what, route string // the request the first call waits in
		first       func(cp *ControllerPlugin) error
		second      func(cp *ControllerPlugin) error
	}{
		{"two CreateSnapshot of one name", "POST /volumes/v_a/snapshots",
			func(cp *ControllerPlugin) error {
				_, err := cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: "new", SourceVolumeId: "v_a"})
				return err
			},
			func(cp *ControllerPlugin) error {
				_, err := cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: "new", SourceVolumeId: "v_src"})
				return err
			}},
		{"two DeleteVolume of one volume", "DELETE /volumes/v_a",
			func(cp *ControllerPlugin) error {
				_, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_a"})
				return err
			},
			func(cp *ControllerPlugin) error {
				_, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_a"})
				return err
			}},
	} {
		app, cp := lockedApp(t)
		in, out := make(chan struct{}), make(chan struct{})
		method, path, _ := strings.Cut(c.route, " ")
		code := 201
		if method == "DELETE" {
			code = 204
		}
		app.on(method, path, func(applianceRequest) (int, interface{}) {
			close(in)
			<-out
			return code, nil
		})
		var wg sync.WaitGroup
		var firstErr error
		wg.Add(1)
		go func() {
			defer wg.Done()
			firstErr = c.first(cp)
		}()
		<-in
		app.sent()
		err := c.second(cp)
		wantCode(t, c.what+", the second", err, codes.Aborted)
		sent := app.sent()
		close(out)
		wg.Wait()
		if firstErr != nil {
			t.Errorf("%s, the first: %v", c.what, firstErr)
		}
		for _, line := range sent {
			if !strings.HasPrefix(line, "GET ") {
				t.Errorf("%s: the second sent %s", c.what, line)
			}
		}
		if got := held(cp); len(got) != 0 {
			t.Errorf("%s: the keys held after both %q", c.what, got)
		}
	}
}
