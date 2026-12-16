package driver

import (
	"reflect"
	"strings"
	"testing"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// Replies of the appliance, as its recordings show them.
var (
	zfsCmdError = "zfslib.wrap.zfs.ZfsCmdError"

	noContent = func(fakeRequest) (int, interface{}) { return 204, nil }

	hasChildren = func(fakeRequest) (int, interface{}) {
		return 500, appError(zfsCmdError, 1000,
			"cannot destroy 'Pool-0/v_a': volume has children\nuse '-r' to destroy the following datasets:\nPool-0/v_a@s_1")
	}
	zvolHasClones = func(fakeRequest) (int, interface{}) {
		return 500, appError("opene.storage.zfs.zfs.ZfsOeError", -1,
			"In order to delete a zvol, you must delete all of its clones first.")
	}
	snapshotHasClones = func(fakeRequest) (int, interface{}) {
		return 500, appError(zfsCmdError, 1000,
			"cannot destroy 'Pool-0/v_a@s_1': snapshot has dependent clones\nuse '-R' to destroy the following datasets:\nPool-0/s_1")
	}
	notFound = func(fakeRequest) (int, interface{}) {
		return 500, appError("zfslib.zfsapi.resources.ZfsResourceError", 1,
			"Zfs resource: Pool-0/v_a not found in this collection.")
	}
	somethingNew = func(fakeRequest) (int, interface{}) {
		return 500, appError("builtins.RuntimeError", -1, "something no recording shows")
	}
	// volumeARead answers the read of v_a, a volume made from no snapshot,
	// which the iSCSI driver sends before the delete for its origin.
	volumeARead = func(fakeRequest) (int, interface{}) { return 200, data(volumeObject("v_a")) }
)

func volumeA(t *testing.T) *VolumeDesc {
	t.Helper()
	vd, err := NewVolumeDescFromVDS("v_a")
	if err != nil {
		t.Fatal(err)
	}
	return vd
}

// noForcedUmount fails the test when a request carried force_umount true.
func noForcedUmount(t *testing.T, reqs []fakeRequest) {
	t.Helper()
	for _, r := range reqs {
		if v, sent := r.Body["force_umount"]; sent && v != false {
			t.Errorf("%s carried force_umount %v", r.line(), v)
		}
	}
}

func lines(reqs []fakeRequest) (out []string) {
	for _, r := range reqs {
		out = append(out, r.line())
	}
	return out
}

const (
	volA      = pool0 + "/volumes/v_a"
	volASnaps = volA + "/snapshots"
	nasA      = pool0 + "/nas-volumes/v_a"
	nasASnaps = nasA + "/snapshots"
	firstPage = "?page=0&per_page=100"
)

// An iSCSI volume without snapshots is deleted with one request, which
// carries force_umount false; a volume that is gone is no error.
func TestISCSIDeleteVolume(t *testing.T) {
	app := newFakeAppliance(t)
	d := app.iscsi()
	app.on("GET", volA, volumeARead)
	app.on("DELETE", volA, noContent)
	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err != nil {
		t.Fatal(err.Error())
	}
	reqs := app.sent()
	if got := lines(reqs); !reflect.DeepEqual(got, []string{"GET " + volA, "DELETE " + volA}) {
		t.Fatalf("the requests: %q", got)
	}
	if v, sent := reqs[1].Body["force_umount"]; !sent || v != false {
		t.Errorf("the delete carried force_umount %v, sent: %v; want false", v, sent)
	}

	app.on("DELETE", volA, notFound)
	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err != nil {
		t.Errorf("a volume that is gone: %s", err.Error())
	}
}

// A zvol whose delete is refused for a leftover intermediate snapshot is
// deleted after the cleanup, for "volume has children" as for "delete its
// clones first": the snapshot's clones are read, it has none, it is
// deleted, and the volume's delete is sent again.
func TestISCSIDeleteVolumeAfterTheCleanup(t *testing.T) {
	for what, refusal := range map[string]func(fakeRequest) (int, interface{}){
		"volume has children": hasChildren, "delete its clones first": zvolHasClones,
	} {
		app := newFakeAppliance(t)
		d := app.iscsi()
		deletes := 0
		app.on("GET", volA, volumeARead)
		app.on("DELETE", volA, func(r fakeRequest) (int, interface{}) {
			deletes++
			if deletes == 1 {
				return refusal(r)
			}
			return 204, nil
		})
		app.on("GET", volASnaps, pages(func() []object {
			return []object{snapshotObject("v_a", "v_clone", jrest.SnapshotParentVolume)}
		}))
		app.on("GET", volASnaps+"/v_clone/clones", func(fakeRequest) (int, interface{}) { return 200, data([]object{}) })
		app.on("DELETE", volASnaps+"/v_clone", noContent)

		if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err != nil {
			t.Errorf("%s: %s", what, err.Error())
		}
		reqs := app.sent()
		want := []string{
			"GET " + volA,
			"DELETE " + volA,
			"GET " + volASnaps + firstPage,
			"GET " + volASnaps + "/v_clone/clones",
			"DELETE " + volASnaps + "/v_clone",
			"DELETE " + volA,
		}
		if got := lines(reqs); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the requests %q, want %q", what, got, want)
		}
		noForcedUmount(t, reqs)
	}
}

// A zvol that still has snapshots after the cleanup is not deleted: the
// error has the code the controller answers FailedPrecondition and names
// the CSI snapshots, the volumes cloned from it and the snapshots the
// plugin did not make. An intermediate snapshot that has a clone stays.
func TestISCSIDeleteVolumeWithSnapshots(t *testing.T) {
	app := newFakeAppliance(t)
	d := app.iscsi()
	app.on("GET", volA, volumeARead)
	app.on("DELETE", volA, hasChildren)
	app.on("GET", volASnaps, pages(func() []object {
		return []object{
			snapshotObject("v_a", "s_1", jrest.SnapshotParentVolume),
			snapshotObject("v_a", "v_clone", jrest.SnapshotParentVolume),
			snapshotObject("v_a", "auto-0001", jrest.SnapshotParentVolume),
		}
	}))
	app.on("GET", volASnaps+"/v_clone/clones", func(fakeRequest) (int, interface{}) {
		return 200, data([]object{{"name": "v_clone", "full_name": "Pool-0/v_clone", "is_clone": true}})
	})

	err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t))
	if err == nil || err.GetCode() != jrest.RestErrorResourceBusy {
		t.Fatalf("a volume with snapshots: error %v, want the code %d", err, jrest.RestErrorResourceBusy)
	}
	for _, name := range []string{"s_1", "v_clone", "auto-0001"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the error %q does not name %s", err.Error(), name)
		}
	}
	want := []string{"GET " + volA, "DELETE " + volA, "GET " + volASnaps + firstPage, "GET " + volASnaps + "/v_clone/clones"}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q: no snapshot deleted, the volume's delete not sent again", got, want)
	}
}

// When the clones of an intermediate snapshot cannot be read, nothing is
// deleted.
func TestISCSICleanupDeletesNothingWithoutTheClones(t *testing.T) {
	app := newFakeAppliance(t)
	d := app.iscsi()
	app.on("GET", volA, volumeARead)
	app.on("DELETE", volA, hasChildren)
	app.on("GET", volASnaps, pages(func() []object {
		return []object{snapshotObject("v_a", "v_clone", jrest.SnapshotParentVolume)}
	}))
	app.on("GET", volASnaps+"/v_clone/clones", somethingNew)

	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err == nil {
		t.Fatal("the delete succeeded")
	}
	want := []string{"GET " + volA, "DELETE " + volA, "GET " + volASnaps + firstPage, "GET " + volASnaps + "/v_clone/clones"}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q", got, want)
	}
}

// The appliance deletes a NAS volume together with its snapshots, so the
// NFS driver looks first: a NAS volume that has a snapshot, a CSI snapshot
// or one the plugin did not make, is not deleted, and no delete is sent.
func TestNFSDeleteVolumeWithSnapshotsSendsNoDelete(t *testing.T) {
	for _, snapshot := range []string{"s_1", "auto-0001"} {
		app := newFakeAppliance(t)
		d := app.nfs()
		app.on("GET", nasASnaps, pages(func() []object {
			return []object{snapshotObject("v_a", snapshot, jrest.SnapshotParentNASVolume)}
		}))
		err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t))
		if err == nil || err.GetCode() != jrest.RestErrorResourceBusy || !strings.Contains(err.Error(), snapshot) {
			t.Errorf("a NAS volume with the snapshot %s: error %v, want one of the code %d that names it",
				snapshot, err, jrest.RestErrorResourceBusy)
		}
		if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + nasASnaps + firstPage}) {
			t.Errorf("a NAS volume with the snapshot %s: the requests %q, want the read of its snapshots alone", snapshot, got)
		}
	}
}

// An intermediate snapshot of a NAS volume is deleted only once the
// appliance has answered that it has no clones, and the volume after it;
// with a clone, nothing is deleted.
func TestNFSDeleteVolumeAndItsIntermediateSnapshot(t *testing.T) {
	app := newFakeAppliance(t)
	d := app.nfs()
	clones := []object{}
	app.on("GET", nasASnaps, pages(func() []object {
		return []object{snapshotObject("v_a", "v_clone", jrest.SnapshotParentNASVolume)}
	}))
	app.on("GET", nasASnaps+"/v_clone/clones", func(fakeRequest) (int, interface{}) { return 200, data(clones) })
	app.on("DELETE", nasASnaps+"/v_clone", noContent)
	app.on("DELETE", nasA, noContent)

	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err != nil {
		t.Fatal(err.Error())
	}
	want := []string{
		"GET " + nasASnaps + firstPage,
		"GET " + nasASnaps + "/v_clone/clones",
		"DELETE " + nasASnaps + "/v_clone",
		"DELETE " + nasA,
	}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q", got, want)
	}

	clones = []object{{"name": "v_clone"}}
	err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t))
	if err == nil || err.GetCode() != jrest.RestErrorResourceBusy || !strings.Contains(err.Error(), "v_clone") {
		t.Errorf("a NAS volume whose intermediate snapshot has a clone: error %v", err)
	}
	want = []string{"GET " + nasASnaps + firstPage, "GET " + nasASnaps + "/v_clone/clones"}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q: nothing deleted", got, want)
	}

	// the clones cannot be read: nothing is deleted
	app.on("GET", nasASnaps+"/v_clone/clones", somethingNew)
	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err == nil {
		t.Error("the delete succeeded although the clones could not be read")
	}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q: nothing deleted", got, want)
	}
}

// A NAS volume without snapshots is deleted; one that is gone is no error;
// and when its snapshots cannot be read, no delete is sent.
func TestNFSDeleteVolume(t *testing.T) {
	app := newFakeAppliance(t)
	d := app.nfs()
	app.on("GET", nasASnaps, pages(func() []object { return nil }))
	app.on("DELETE", nasA, noContent)
	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err != nil {
		t.Fatal(err.Error())
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + nasASnaps + firstPage, "DELETE " + nasA}) {
		t.Errorf("the requests %q", got)
	}

	// gone: the list of its snapshots answers 404, and so does the delete
	app.on("GET", nasASnaps, func(fakeRequest) (int, interface{}) {
		return 404, appError("opene.exceptions.ItemNotFoundError", -1, "Resource Pool-0/v_a not found.")
	})
	app.on("DELETE", nasA, notFound)
	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err != nil {
		t.Errorf("a NAS volume that is gone: %s", err.Error())
	}

	// the snapshots cannot be read: the volume may have some
	app.on("GET", nasASnaps, somethingNew)
	app.seen()
	if err := d.DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err == nil {
		t.Error("the delete succeeded although the snapshots could not be read")
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + nasASnaps + firstPage}) {
		t.Errorf("the requests %q, want the read of the snapshots alone", got)
	}
}

// A zvol snapshot without clones is deleted with one request, which
// JovianDSS answers 204 with no body: DeleteSnapshot returns no error, and
// reads no code of the error it does not have (stage 1,
// impl_plugin_driver_delete_snapshot_checks_error_before_its_code).
func TestISCSIDeleteSnapshotWithoutClones(t *testing.T) {
	vd := volumeA(t)
	sd, err := NewSnapshotDescFromSDS(vd, "s_1")
	if err != nil {
		t.Fatal(err)
	}
	app := newFakeAppliance(t)
	d := app.iscsi()
	app.on("DELETE", volASnaps+"/s_1", noContent)

	if rerr := d.DeleteSnapshot(app.ctx, "Pool-0", vd, sd); rerr != nil {
		t.Fatalf("DeleteSnapshot: %s", rerr.Error())
	}
	reqs := app.sent()
	if got := lines(reqs); !reflect.DeepEqual(got, []string{"DELETE " + volASnaps + "/s_1"}) {
		t.Errorf("the requests: %q", got)
	}
	noForcedUmount(t, reqs)
}

// When a zvol snapshot's delete is refused for its clones, the driver
// deletes the clones made to attach the snapshot, and then the snapshot.
// An error of the clone's delete keeps its meaning: a clone that is gone
// is nothing in the way, a clone that JovianDSS refuses to delete keeps
// the snapshot and is named, and a failure the plugin does not know is
// not "busy".
func TestISCSIDeleteSnapshotCloneDeleteErrors(t *testing.T) {
	vd := volumeA(t)
	sd, err := NewSnapshotDescFromSDS(vd, "s_1")
	if err != nil {
		t.Fatal(err)
	}
	snap := volASnaps + "/s_1"
	attach := "se_1_" + jcom.JBase32FromStr("v_a") // an attach clone of s_1
	cloneDelete := "DELETE " + snap + "/clones/" + attach
	for _, c := range []struct {
		what        string
		cloneDelete func(fakeRequest) (int, interface{})
		code        int
		want        []string // the requests after the read of the clones
	}{
		{"the clone is gone already", notFound, jrest.RestErrorOk, []string{cloneDelete, "DELETE " + snap}},
		{"the clone is deleted", noContent, jrest.RestErrorOk, []string{cloneDelete, "DELETE " + snap}},
		{"the clone has snapshots of its own", hasChildren, jrest.RestErrorResourceBusy, []string{cloneDelete}},
		{"a failure no recording shows", somethingNew, jrest.RestErrorFailureUnknown, []string{cloneDelete}},
	} {
		app := newFakeAppliance(t)
		d := app.iscsi()
		snapDeletes := 0
		app.on("DELETE", snap, func(r fakeRequest) (int, interface{}) {
			snapDeletes++
			if snapDeletes == 1 {
				return snapshotHasClones(r)
			}
			return 204, nil
		})
		app.on("GET", snap+"/clones", func(fakeRequest) (int, interface{}) {
			return 200, data([]object{{"name": attach, "full_name": "Pool-0/" + attach, "is_clone": true}})
		})
		app.on("DELETE", snap+"/clones/"+attach, c.cloneDelete)

		rerr := d.DeleteSnapshot(app.ctx, "Pool-0", vd, sd)
		if jrest.ErrCode(rerr) != c.code {
			t.Errorf("%s: error %v, want the code %d", c.what, rerr, c.code)
			continue
		}
		if c.code == jrest.RestErrorResourceBusy && !strings.Contains(rerr.Error(), attach) {
			t.Errorf("%s: the error %q does not name the clone", c.what, rerr.Error())
		}
		reqs := app.sent()
		want := append([]string{"DELETE " + snap, "GET " + snap + "/clones"}, c.want...)
		if got := lines(reqs); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the requests %q, want %q", c.what, got, want)
		}
		noForcedUmount(t, reqs)
	}
}

// An NFS create takes a share that exists already as its own only when the
// share's path is the one it sends; a share with another path fails the
// create.
func TestNFSCreateVolumeWithAnExistingShare(t *testing.T) {
	app := newFakeAppliance(t)
	d := app.nfs()
	nvd, err := NewVolumeDescFromName("a")
	if err != nil {
		t.Fatal(err)
	}
	path := "Pool-0/v_a/v_a"
	app.on("POST", pool0+"/nas-volumes", func(fakeRequest) (int, interface{}) {
		return 500, appError("zfslib.zfsapi.resources.ZfsResourceError", 5, "Resource Pool-0/v_a already exists.")
	})
	app.on("POST", "/api/v4/shares", func(fakeRequest) (int, interface{}) {
		return 409, appError("", 1, "Share v_a already exists.")
	})
	app.on("GET", "/api/v4/shares/v_a", func(fakeRequest) (int, interface{}) {
		return 200, data(object{"name": "v_a", "path": path})
	})

	if err := d.CreateVolume(app.ctx, "Pool-0", nvd, 0, 0); err != nil {
		t.Fatalf("a repeated create: %s", err.Error())
	}
	reqs := app.sent()
	want := []string{"POST " + pool0 + "/nas-volumes", "POST /api/v4/shares", "GET /api/v4/shares/v_a"}
	if got := lines(reqs); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q", got, want)
	}
	if reqs[1].Body["path"] != path || reqs[1].Body["name"] != "v_a" {
		t.Errorf("the share create sent the name %v and the path %v", reqs[1].Body["name"], reqs[1].Body["path"])
	}

	path = "Pool-0/another/dir"
	rerr := d.CreateVolume(app.ctx, "Pool-0", nvd, 0, 0)
	if rerr == nil || rerr.GetCode() != jrest.RestErrorResourceExists ||
		!strings.Contains(rerr.Error(), "Pool-0/another/dir") || !strings.Contains(rerr.Error(), "Pool-0/v_a/v_a") {
		t.Errorf("a share of that name with another path: error %v", rerr)
	}

	// the share cannot be read: the create fails with that error
	app.on("GET", "/api/v4/shares/v_a", somethingNew)
	if rerr := d.CreateVolume(app.ctx, "Pool-0", nvd, 0, 0); rerr == nil || rerr.GetCode() != jrest.RestErrorFailureUnknown {
		t.Errorf("a share that cannot be read: error %v", rerr)
	}
}

// An intermediate snapshot is one whose name reads as the name of a volume
// of the plugin. A name that only starts with "v" is not one.
func TestIsIntermediate(t *testing.T) {
	for name, want := range map[string]bool{
		"v_pvc-1":         true,
		"vh_a_b_MEXGE---": true,
		"vx_9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08": true,
		"v_legacy":          true,
		"v2-before-upgrade": false,
		"vault":             false,
		"v":                 false,
		"vx_1":              false,
		"vh_!!!":            false,
		"vp_pvc-1":          false,
		"s_1":               false,
		"auto-0001":         false,
		"":                  false,
	} {
		if got := isIntermediate(name); got != want {
			t.Errorf("isIntermediate(%q) = %v, want %v", name, got, want)
		}
	}
}

// The cleanup deletes no snapshot that the plugin did not make, whatever
// its first letter: such a snapshot is not asked for its clones, stays, and
// keeps its volume.
func TestCleanupLeavesSnapshotsThePluginDidNotMake(t *testing.T) {
	byHand := []string{"v2-before-upgrade", "vault"}

	app := newFakeAppliance(t)
	app.on("GET", volA, volumeARead)
	app.on("DELETE", volA, hasChildren)
	app.on("GET", volASnaps, pages(func() []object {
		return []object{
			snapshotObject("v_a", byHand[0], jrest.SnapshotParentVolume),
			snapshotObject("v_a", byHand[1], jrest.SnapshotParentVolume),
		}
	}))
	err := app.iscsi().DeleteVolume(app.ctx, "Pool-0", volumeA(t))
	if err == nil || err.GetCode() != jrest.RestErrorResourceBusy {
		t.Fatalf("iSCSI: error %v, want the code %d", err, jrest.RestErrorResourceBusy)
	}
	for _, name := range byHand {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("iSCSI: the error %q does not name %s", err.Error(), name)
		}
	}
	want := []string{"GET " + volA, "DELETE " + volA, "GET " + volASnaps + firstPage}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("iSCSI: the requests %q, want %q: no snapshot asked for its clones, none deleted", got, want)
	}

	app = newFakeAppliance(t)
	app.on("GET", nasASnaps, pages(func() []object {
		return []object{
			snapshotObject("v_a", byHand[0], jrest.SnapshotParentNASVolume),
			snapshotObject("v_a", "s_1", jrest.SnapshotParentNASVolume),
		}
	}))
	err = app.nfs().DeleteVolume(app.ctx, "Pool-0", volumeA(t))
	if err == nil || err.GetCode() != jrest.RestErrorResourceBusy ||
		!strings.Contains(err.Error(), byHand[0]) || !strings.Contains(err.Error(), "s_1") {
		t.Errorf("NFS: error %v, want one of the code %d that names both snapshots", err, jrest.RestErrorResourceBusy)
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + nasASnaps + firstPage}) {
		t.Errorf("NFS: the requests %q, want the read of the snapshots alone", got)
	}
}

// snapshotGone is the reply to a request for a snapshot that is not there.
var snapshotGone = func(fakeRequest) (int, interface{}) {
	return 500, appError("zfslib.zfsapi.resources.ZfsResourceError", 1,
		"Zfs resource: Pool-0/v_a@v_clone not found in this collection.")
}

// An intermediate snapshot that goes away while the cleanup runs is in the
// way no longer, and that is all it says: the volume is not gone. A NAS
// volume that still has a snapshot gets no delete, and a zvol is not
// reported deleted.
func TestCleanupWhenASnapshotGoesAwayMeanwhile(t *testing.T) {
	both := func(kind int) func() []object {
		return func() []object {
			return []object{snapshotObject("v_a", "v_clone", kind), snapshotObject("v_a", "s_1", kind)}
		}
	}
	noClones := func(fakeRequest) (int, interface{}) { return 200, data([]object{}) }

	for what, replies := range map[string][2]func(fakeRequest) (int, interface{}){
		"gone before its clones are read": {snapshotGone, noContent},
		"gone before it is deleted":       {noClones, snapshotGone},
	} {
		// NFS: the volume has a CSI snapshot left, so no delete of the volume
		app := newFakeAppliance(t)
		app.on("GET", nasASnaps, pages(both(jrest.SnapshotParentNASVolume)))
		app.on("GET", nasASnaps+"/v_clone/clones", replies[0])
		app.on("DELETE", nasASnaps+"/v_clone", replies[1])
		err := app.nfs().DeleteVolume(app.ctx, "Pool-0", volumeA(t))
		if err == nil || err.GetCode() != jrest.RestErrorResourceBusy || !strings.Contains(err.Error(), "s_1") {
			t.Errorf("NFS, %s: error %v, want one of the code %d that names s_1", what, err, jrest.RestErrorResourceBusy)
		}
		for _, line := range app.seen() {
			if line == "DELETE "+nasA {
				t.Errorf("NFS, %s: the volume got a delete while it has a snapshot", what)
			}
		}

		// iSCSI: the volume is still there, with its CSI snapshot
		app = newFakeAppliance(t)
		app.on("GET", volA, volumeARead)
		app.on("DELETE", volA, hasChildren)
		app.on("GET", volASnaps, pages(both(jrest.SnapshotParentVolume)))
		app.on("GET", volASnaps+"/v_clone/clones", replies[0])
		app.on("DELETE", volASnaps+"/v_clone", replies[1])
		err = app.iscsi().DeleteVolume(app.ctx, "Pool-0", volumeA(t))
		if err == nil || err.GetCode() != jrest.RestErrorResourceBusy || !strings.Contains(err.Error(), "s_1") {
			t.Errorf("iSCSI, %s: error %v, want one of the code %d that names s_1", what, err, jrest.RestErrorResourceBusy)
		}
	}

	// the snapshot that went away was the only one: the volume is deleted
	app := newFakeAppliance(t)
	app.on("GET", nasASnaps, pages(func() []object {
		return []object{snapshotObject("v_a", "v_clone", jrest.SnapshotParentNASVolume)}
	}))
	app.on("GET", nasASnaps+"/v_clone/clones", snapshotGone)
	app.on("DELETE", nasA, noContent)
	if err := app.nfs().DeleteVolume(app.ctx, "Pool-0", volumeA(t)); err != nil {
		t.Errorf("NFS, the only snapshot gone meanwhile: %s", err.Error())
	}
	want := []string{"GET " + nasASnaps + firstPage, "GET " + nasASnaps + "/v_clone/clones", "DELETE " + nasA}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("NFS, the only snapshot gone meanwhile: the requests %q, want %q", got, want)
	}
}
