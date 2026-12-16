package driver

import (
	"reflect"
	"strings"
	"testing"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// The iSCSI driver makes a volume of the size the controller chose, with
// the configured block size as blocksize, a number of bytes; a driver of
// no block size sends none, since JovianDSS refuses 0 (question 105).
func TestISCSICreateVolumeSendsTheBlockSize(t *testing.T) {
	vd, err := NewVolumeDescFromName("a")
	if err != nil {
		t.Fatal(err)
	}
	for _, bs := range []int64{65536, 4096, 1048576, 0} {
		app := newFakeAppliance(t)
		d := app.iscsi()
		d.blockSize = bs
		app.on("POST", pool0+"/volumes", func(fakeRequest) (int, interface{}) { return 201, nil })
		if err := d.CreateVolume(app.ctx, "Pool-0", vd, 1000013824, 0); err != nil {
			t.Fatalf("block size %d: %s", bs, err.Error())
		}
		reqs := app.sent()
		if len(reqs) != 1 {
			t.Fatalf("block size %d: the requests %q", bs, lines(reqs))
		}
		want := object{"name": "v_a", "size": "1000013824", "blocksize": float64(bs)}
		if bs == 0 {
			delete(want, "blocksize")
		}
		if !reflect.DeepEqual(reqs[0].Body, want) {
			t.Errorf("block size %d: the create sent %v, want %v", bs, reqs[0].Body, want)
		}
	}
}

// ResizeVolume sets the size of a zvol with one key, the size as a string
// of digits, and the quota of a NAS volume the same way (questions 30 and
// 76).
func TestResizeVolume(t *testing.T) {
	app := newFakeAppliance(t)
	app.on("PUT", volA, func(fakeRequest) (int, interface{}) { return 201, nil })
	app.on("PUT", nasA, func(fakeRequest) (int, interface{}) { return 201, nil })
	if err := app.iscsi().ResizeVolume(app.ctx, "Pool-0", volumeA(t), 2147483648); err != nil {
		t.Errorf("iSCSI: %s", err.Error())
	}
	if err := app.nfs().ResizeVolume(app.ctx, "Pool-0", volumeA(t), 2000027648); err != nil {
		t.Errorf("NFS: %s", err.Error())
	}
	reqs := app.sent()
	if got := lines(reqs); !reflect.DeepEqual(got, []string{"PUT " + volA, "PUT " + nasA}) {
		t.Fatalf("the requests %q", got)
	}
	if !reflect.DeepEqual(reqs[0].Body, object{"size": "2147483648"}) || !reflect.DeepEqual(reqs[1].Body, object{"quota": "2000027648"}) {
		t.Errorf("the bodies %v and %v", reqs[0].Body, reqs[1].Body)
	}

	// a volume that does not exist, as JovianDSS answers it
	app.on("PUT", volA, recorded(t, "errors", "SetVolumeSize", "500_ZfsResourceError1ZfsResourceNotFoundInThis_3b952d.json"))
	app.on("PUT", nasA, recorded(t, "errors", "SetNASVolumeQuota", "500_ZfsResourceError1ZfsResourceNotFoundInThis_3b952d.json"))
	if err := app.iscsi().ResizeVolume(app.ctx, "Pool-0", volumeA(t), 2147483648); jrest.ErrCode(err) != jrest.RestErrorResourceDNE {
		t.Errorf("iSCSI, a volume that does not exist: %v", err)
	}
	if err := app.nfs().ResizeVolume(app.ctx, "Pool-0", volumeA(t), 2147483648); jrest.ErrCode(err) != jrest.RestErrorResourceDNE {
		t.Errorf("NFS, a volume that does not exist: %v", err)
	}
}

// The NFS driver reserves the size the controller chose, and sets a quota
// only with a limit.
func TestNFSCreateVolumeReservesItsSize(t *testing.T) {
	vd, _ := NewVolumeDescFromName("a")
	app := newFakeAppliance(t)
	d := app.nfs()
	app.on("POST", pool0+"/nas-volumes", func(fakeRequest) (int, interface{}) { return 201, nil })
	app.on("POST", "/api/v4/shares", func(fakeRequest) (int, interface{}) { return 201, nil })
	if err := d.CreateVolume(app.ctx, "Pool-0", vd, 1000013824, 0); err != nil {
		t.Fatal(err.Error())
	}
	if err := d.CreateVolume(app.ctx, "Pool-0", vd, 1000013824, 2000000000); err != nil {
		t.Fatal(err.Error())
	}
	reqs := app.sent()
	if len(reqs) != 4 {
		t.Fatalf("the requests %q", lines(reqs))
	}
	if !reflect.DeepEqual(reqs[0].Body, object{"name": "v_a", "reservation": "1000013824"}) ||
		!reflect.DeepEqual(reqs[2].Body, object{"name": "v_a", "reservation": "1000013824", "quota": "2000000000"}) {
		t.Errorf("the creates sent %v and %v", reqs[0].Body, reqs[2].Body)
	}
}

// The iSCSI driver reads a zvol's block size from its volblocksize, a
// string of digits, and takes 1 MiB, which every block size of JovianDSS
// divides, when the zvol does not give one it can read; the NFS driver
// gives none (question 105).
func TestGetVolumeBlockSize(t *testing.T) {
	for what, c := range map[string]struct {
		value interface{} // nil: the key is not sent
		want  int64
	}{
		"64 KiB":                 {"65536", 65536},
		"16 KiB":                 {"16384", 16384},
		"1 MiB":                  {"1048576", 1048576},
		"no volblocksize":        {nil, 1 << 20},
		"a volblocksize of null": {"null", 1 << 20},
		"one that is no number":  {"64K", 1 << 20},
		"a number, not a string": {65536, 1 << 20},
	} {
		app := newFakeAppliance(t)
		v := volumeObject("v_a")
		switch c.value {
		case nil:
		case "null":
			v["volblocksize"] = nil
		default:
			v["volblocksize"] = c.value
		}
		app.on("GET", volA, func(fakeRequest) (int, interface{}) { return 200, data(v) })
		gv, err := app.iscsi().GetVolume(app.ctx, "Pool-0", volumeA(t))
		if err != nil {
			t.Errorf("%s: %s", what, err.Error())
			continue
		}
		if gv.BlockSize != c.want || gv.GetSize() != 1073741824 {
			t.Errorf("%s: block size %d, size %d; want %d", what, gv.BlockSize, gv.GetSize(), c.want)
		}
	}
	// the recorded replies of a zvol give 64 KiB
	app := newFakeAppliance(t)
	app.on("GET", volA, recorded(t, "replies", "GetVolume", "01.json"))
	if gv, err := app.iscsi().GetVolume(app.ctx, "Pool-0", volumeA(t)); err != nil || gv.BlockSize != 65536 {
		t.Errorf("a recorded reply: %v, error %v", gv, err)
	}

	app.on("GET", nasA, func(fakeRequest) (int, interface{}) { return 200, data(nasVolumeObject("v_a")) })
	if gv, err := app.nfs().GetVolume(app.ctx, "Pool-0", volumeA(t)); err != nil || gv.BlockSize != 0 {
		t.Errorf("NFS: %v, error %v; want no block size", gv, err)
	}
}

// A repeated clone replaces the intermediate snapshot that an earlier try
// left, and makes the clone from the new one; when JovianDSS refuses to
// delete the snapshot that was left, the driver returns an error and makes
// nothing: no snapshot and no clone (question 64).
func TestISCSICloneRetryReplacesTheLeftSnapshot(t *testing.T) {
	src := NewVolumeDescOfName("v_src")
	clone, _ := NewVolumeDescFromName("clone-1")
	srcPath := pool0 + "/volumes/v_src"
	exists := recorded(t, "errors", "CreateSnapshot", "500_ZfsResourceError5SnapshotAlreadyExists.json")
	created := func(fakeRequest) (int, interface{}) { return 201, nil }

	app := newFakeAppliance(t)
	d := app.iscsi()
	posts := 0
	app.on("POST", srcPath+"/snapshots", func(r fakeRequest) (int, interface{}) {
		if posts++; posts == 1 {
			return exists(r)
		}
		return 201, nil
	})
	app.on("DELETE", srcPath+"/snapshots/v_clone-1", noContent)
	app.on("POST", srcPath+"/clone", created)
	if err := d.CreateVolumeFromVolume(app.ctx, "Pool-0", src, clone); err != nil {
		t.Fatalf("the repeated clone: %s", err.Error())
	}
	reqs := app.sent()
	want := []string{"POST " + srcPath + "/snapshots", "DELETE " + srcPath + "/snapshots/v_clone-1",
		"POST " + srcPath + "/snapshots", "POST " + srcPath + "/clone"}
	if got := lines(reqs); !reflect.DeepEqual(got, want) {
		t.Fatalf("the requests %q, want %q", got, want)
	}
	if reqs[2].Body["snapshot_name"] != "v_clone-1" || reqs[3].Body["snapshot"] != "v_clone-1" || reqs[3].Body["name"] != "v_clone-1" {
		t.Errorf("the new snapshot %v and the clone %v", reqs[2].Body, reqs[3].Body)
	}
	noForcedUmount(t, reqs)

	for _, c := range []struct {
		what    string
		refusal func(fakeRequest) (int, interface{})
		read    bool // the snapshot is read for its clones
	}{
		{"a failure no recording shows", somethingNew, false},
		{"a clone of another volume", func(fakeRequest) (int, interface{}) {
			return 500, appError(zfsCmdError, 1000, "cannot destroy 'Pool-0/v_src@v_clone-1': snapshot has dependent clones\n"+
				"use '-R' to destroy the following datasets:\nPool-0/v_other")
		}, true},
	} {
		app.on("POST", srcPath+"/snapshots", exists)
		app.on("DELETE", srcPath+"/snapshots/v_clone-1", c.refusal)
		app.on("GET", srcPath+"/snapshots/v_clone-1", func(fakeRequest) (int, interface{}) {
			return 200, data(object{"volsize": "1073741824", "creation": "2026-11-04 23:41:00", "clones": "Pool-0/v_other"})
		})
		if err := d.CreateVolumeFromVolume(app.ctx, "Pool-0", src, clone); err == nil {
			t.Errorf("%s: the clone answered no error", c.what)
		}
		want := []string{"POST " + srcPath + "/snapshots", "DELETE " + srcPath + "/snapshots/v_clone-1"}
		if c.read {
			want = append(want, "GET "+srcPath+"/snapshots/v_clone-1")
		}
		if got := app.seen(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the requests %q, want %q: no new snapshot, no clone", c.what, got, want)
		}
	}
}

// The iSCSI driver's setup returns the error of its REST client's setup,
// which names the setting, and no driver: the controller's setup fails
// with it, and the process ends (stage 4,
// impl_plugin_failed_setup_ends_the_process).
func TestISCSIDriverSetupFailsWithItsRESTClient(t *testing.T) {
	app := newFakeAppliance(t)
	for setting, change := range map[string]func(cfg *jcom.RestEndpointCfg){
		"prot":         func(cfg *jcom.RestEndpointCfg) { cfg.Prot = "http" },
		"addrs":        func(cfg *jcom.RestEndpointCfg) { cfg.Addrs = nil },
		"idletimeout":  func(cfg *jcom.RestEndpointCfg) { cfg.IdleTimeOut = "soon" },
		"maxreplysize": func(cfg *jcom.RestEndpointCfg) { cfg.MaxReplySize = -1 },
	} {
		cfg := app.cfg
		change(&cfg)
		d, err := NewJovianDSSCSIISCSiDriver(&cfg, 65536, app.logger)
		if err == nil || d != nil || !strings.Contains(err.Error(), setting) {
			t.Errorf("%s: driver %v, error %v; want no driver and an error that names %s", setting, d, err, setting)
		}
	}
	if d, err := NewJovianDSSCSIISCSiDriver(&app.cfg, 65536, app.logger); err != nil || d == nil {
		t.Errorf("a configuration that is right: driver %v, error %v", d, err)
	}
}
