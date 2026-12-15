package controller

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jdrvr "github.com/open-e/joviandss-kubernetescsi/pkg/driver"
)

// The cases of Testing step 6: the IDs of a request are read in one order,
// before any request goes to JovianDSS (questions 5, 21, 23, 43, 44, 49,
// 51, 52, 118 and 122).

var bg = context.Background()

// shortPause makes the pause between two searches of the pool short for
// the test, after it checks the pause of the plugin, 1 s.
func shortPause(t *testing.T) {
	t.Helper()
	if jdrvr.SnapshotPause != time.Second || jdrvr.SnapshotTries != 7 {
		t.Fatalf("SnapshotTries %d, SnapshotPause %v; want 7 and 1 s", jdrvr.SnapshotTries, jdrvr.SnapshotPause)
	}
	saved := jdrvr.SnapshotPause
	jdrvr.SnapshotPause = time.Millisecond
	t.Cleanup(func() { jdrvr.SnapshotPause = saved })
}

func caps() []*csi.VolumeCapability { return []*csi.VolumeCapability{defaultVolumeCapability} }

func fromVolume(id string) *csi.VolumeContentSource {
	return &csi.VolumeContentSource{Type: &csi.VolumeContentSource_Volume{
		Volume: &csi.VolumeContentSource_VolumeSource{VolumeId: id}}}
}

func fromSnapshot(id string) *csi.VolumeContentSource {
	return &csi.VolumeContentSource{Type: &csi.VolumeContentSource_Snapshot{
		Snapshot: &csi.VolumeContentSource_SnapshotSource{SnapshotId: id}}}
}

// wantCode checks the code of a call's answer.
func wantCode(t *testing.T, what string, err error, code codes.Code) {
	t.Helper()
	if status.Code(err) != code {
		t.Errorf("%s: %v, want %s", what, err, code)
	}
}

// noRequest checks that no request went to JovianDSS.
func noRequest(t *testing.T, app *fakeJovian, what string) {
	t.Helper()
	if got := app.sent(); len(got) != 0 {
		t.Errorf("%s sent %q", what, got)
	}
}

// warnedOf checks that a Warn line names id.
func warnedOf(t *testing.T, app *fakeJovian, what, id string) {
	t.Helper()
	for _, w := range app.warnings() {
		if strings.Contains(w, id) {
			return
		}
	}
	t.Errorf("%s logged no Warn line that names %q", what, id)
}

// A volume ID that the plugin cannot have made, in no form it reads or in
// a form of an earlier release, is answered as a volume that does not
// exist, with no request; a delete of it, or an unpublish, answers OK
// with a Warn line that names it.
func TestVolumeIDsThePluginCannotHaveMade(t *testing.T) {
	for _, build := range []jcom.StorageAccessProtocolType{jcom.ISCSI, jcom.NFS} {
		app := newFakeJovian(t)
		cp := app.controller(build)
		for _, id := range []string{"fake-vol-id", "zz_x", "vp_x", "vb_MEXGE---"} {
			_, err := cp.ValidateVolumeCapabilities(bg, &csi.ValidateVolumeCapabilitiesRequest{VolumeId: id, VolumeCapabilities: caps()})
			wantCode(t, "Validate "+id, err, codes.NotFound)
			_, err = cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: id, NodeId: "node-1", VolumeCapability: defaultVolumeCapability})
			wantCode(t, "Publish "+id, err, codes.NotFound)
			_, err = cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromVolume(id)})
			wantCode(t, "CreateVolume from "+id, err, codes.NotFound)
			_, err = cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{SourceVolumeId: id, Name: "snap-1"})
			wantCode(t, "CreateSnapshot of "+id, err, codes.InvalidArgument)
			noRequest(t, app, id)

			_, err = cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: id})
			wantCode(t, "DeleteVolume "+id, err, codes.OK)
			warnedOf(t, app, "DeleteVolume", id)
			_, err = cp.ControllerUnpublishVolume(bg, &csi.ControllerUnpublishVolumeRequest{VolumeId: id, NodeId: "node-1"})
			wantCode(t, "Unpublish "+id, err, codes.OK)
			warnedOf(t, app, "Unpublish", id)
			noRequest(t, app, id)
		}
	}
}

// A volume ID with a prefix the plugin reads and a rest that does not fit
// it, or that is empty, is answered InvalidArgument by every call that
// takes a volume ID, with no request.
func TestVolumeIDsOfABadForm(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	for _, id := range []string{"v_", "vh_a_b_MEXGF---", "v_a.b", "v_" + strings.Repeat("a", 127), ""} {
		_, err := cp.ValidateVolumeCapabilities(bg, &csi.ValidateVolumeCapabilitiesRequest{VolumeId: id, VolumeCapabilities: caps()})
		wantCode(t, "Validate "+id, err, codes.InvalidArgument)
		_, err = cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: id, NodeId: "node-1", VolumeCapability: defaultVolumeCapability})
		wantCode(t, "Publish "+id, err, codes.InvalidArgument)
		_, err = cp.ControllerUnpublishVolume(bg, &csi.ControllerUnpublishVolumeRequest{VolumeId: id, NodeId: "node-1"})
		wantCode(t, "Unpublish "+id, err, codes.InvalidArgument)
		_, err = cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: id})
		wantCode(t, "DeleteVolume "+id, err, codes.InvalidArgument)
		_, err = cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromVolume(id)})
		wantCode(t, "CreateVolume from "+id, err, codes.InvalidArgument)
		_, err = cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{SourceVolumeId: id, Name: "snap-1"})
		wantCode(t, "CreateSnapshot of "+id, err, codes.InvalidArgument)
		noRequest(t, app, id)
	}
}

// A publish without a node ID or a capability is answered InvalidArgument
// whatever its volume ID; an unpublish without a volume ID is answered
// InvalidArgument, and one without a node ID is answered as any other.
// CreateSnapshot reads its source volume ID before its name.
func TestFieldsMissingBesideTheIDs(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	for _, id := range []string{"v_a", "zz_x", "vh_a_b_MEXGF---", ""} {
		_, err := cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: id, VolumeCapability: defaultVolumeCapability})
		wantCode(t, "Publish of "+id+" without a node", err, codes.InvalidArgument)
		_, err = cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: id, NodeId: "node-1"})
		wantCode(t, "Publish of "+id+" without a capability", err, codes.InvalidArgument)
	}
	_, err := cp.ControllerUnpublishVolume(bg, &csi.ControllerUnpublishVolumeRequest{NodeId: "node-1"})
	wantCode(t, "Unpublish without a volume ID", err, codes.InvalidArgument)
	_, err = cp.ControllerUnpublishVolume(bg, &csi.ControllerUnpublishVolumeRequest{VolumeId: "zz_x"})
	wantCode(t, "Unpublish of zz_x without a node ID", err, codes.OK)

	_, err = cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{SourceVolumeId: "zz_x"})
	if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "zz_x") {
		t.Errorf("CreateSnapshot of zz_x without a name: %v, want InvalidArgument for its source", err)
	}
	_, err = cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{SourceVolumeId: "v_a"})
	if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "name") {
		t.Errorf("CreateSnapshot of v_a without a name: %v, want InvalidArgument for its name", err)
	}
	noRequest(t, app, "the requests with a missing field")

	// a volume that does not exist, unpublished without a node ID
	vd := jdrvr.NewVolumeDescOfName("v_missing")
	iqn, _ := jdrvr.TargetIQN(cp.iqnPrefix, vd)
	app.on("DELETE", "/san/iscsi/targets/"+*iqn+"/luns/v_missing", missing)
	app.on("DELETE", "/san/iscsi/targets/"+*iqn, missing)
	_, err = cp.ControllerUnpublishVolume(bg, &csi.ControllerUnpublishVolumeRequest{VolumeId: "v_missing"})
	wantCode(t, "Unpublish of v_missing without a node ID", err, codes.OK)
	if got := app.sent(); len(got) != 2 {
		t.Errorf("Unpublish of v_missing sent %q", got)
	}
}

// A snapshot ID is any name that JovianDSS takes for a snapshot: it is
// searched for, and a search that finds nothing answers as a snapshot
// that does not exist, after one search for a delete and a list, and
// after the tries of CreateVolume. An ID with a character that no
// snapshot's name holds is answered so with no request.
func TestSnapshotIDs(t *testing.T) {
	shortPause(t)
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	for _, id := range []string{"zz_x", "a.b:c", "s_", "sh_a_1", "sp_daily_dnBfYWJj", "s_missing"} {
		_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: id})
		wantCode(t, "DeleteSnapshot "+id, err, codes.OK)
		rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: id})
		if err != nil || len(rsp.GetEntries()) != 0 {
			t.Errorf("ListSnapshots %s: %v, error %v; want an empty list", id, rsp, err)
		}
		if got, want := app.sent(), []string{searchFor(id), searchFor(id)}; !reflect.DeepEqual(got, want) {
			t.Errorf("DeleteSnapshot and ListSnapshots of %s sent %q, want one search each", id, got)
		}
		app.on("GET", "/volumes/v_new", missing)
		_, err = cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot(id)})
		wantCode(t, "CreateVolume from "+id, err, codes.NotFound)
		got := app.sent()
		searches := 0
		for _, line := range got {
			if line == searchFor(id) {
				searches++
			}
		}
		if searches != 7 {
			t.Errorf("CreateVolume from %s sent %q, want 7 searches", id, got)
		}
	}

	for _, id := range []string{"a@b", "b[", "*", "zz_x_dnBfYQ==", "sp_x_dnBfYQ==", strings.Repeat("a", 129)} {
		_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: id})
		wantCode(t, "DeleteSnapshot "+id, err, codes.OK)
		warnedOf(t, app, "DeleteSnapshot", id)
		rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: id})
		if err != nil || len(rsp.GetEntries()) != 0 {
			t.Errorf("ListSnapshots %s: %v, error %v; want an empty list", id, rsp, err)
		}
		_, err = cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot(id)})
		wantCode(t, "CreateVolume from "+id, err, codes.NotFound)
		noRequest(t, app, id)
	}

	_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{})
	wantCode(t, "DeleteSnapshot without an ID", err, codes.InvalidArgument)
	_, err = cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot("")})
	wantCode(t, "CreateVolume from a snapshot without an ID", err, codes.InvalidArgument)
	noRequest(t, app, "the requests without an ID")
}

// A source volume ID of ListSnapshots is the name of any volume: one with
// a character that no volume's name holds names none, and its list is
// empty with no request; any other is asked for, v_ and zz_x too, and a
// volume that does not exist has no snapshots. Without both IDs the list
// holds every snapshot.
func TestSourceVolumeIDsOfListSnapshots(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	for _, id := range []string{"a.b", "a?b", strings.Repeat("a", 129)} {
		rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SourceVolumeId: id})
		if err != nil || len(rsp.GetEntries()) != 0 {
			t.Errorf("ListSnapshots of %s: %v, error %v; want an empty list", id, rsp, err)
		}
		rsp, err = cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SourceVolumeId: id, SnapshotId: "s_1"})
		if err != nil || len(rsp.GetEntries()) != 0 {
			t.Errorf("ListSnapshots of s_1 of %s: %v, error %v; want an empty list", id, rsp, err)
		}
		noRequest(t, app, id)
	}
	for _, id := range []string{"v_", "zz_x", "v_missing"} {
		app.on("GET", "/volumes/"+id+"/snapshots", missing)
		rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SourceVolumeId: id})
		if err != nil || len(rsp.GetEntries()) != 0 {
			t.Errorf("ListSnapshots of %s: %v, error %v; want an empty list", id, rsp, err)
		}
		if got := app.sent(); len(got) != 1 || !strings.HasPrefix(got[0], "GET "+api+"/volumes/"+id+"/snapshots?") {
			t.Errorf("ListSnapshots of %s sent %q, want the list of its snapshots", id, got)
		}
	}

	app.snapshots = []object{snapshotEntry("v_a", "s_1", 4), snapshotEntry("by-hand", "daily", 4)}
	app.on("GET", "/volumes/snapshots", pages(func() []object { return app.snapshots }))
	rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{})
	if err != nil || len(rsp.GetEntries()) != 2 {
		t.Errorf("ListSnapshots without IDs: %v, error %v; want both snapshots", rsp, err)
	}
	if got := app.sent(); len(got) != 1 || got[0] != "GET "+api+"/volumes/snapshots?page=0&per_page=100" {
		t.Errorf("ListSnapshots without IDs sent %q, want the list of all snapshots", got)
	}
}

// A volume ID that the plugin reads is asked for; a volume that does not
// exist is answered as a missing object.
func TestVolumeIDOfAVolumeThatDoesNotExist(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	app.on("GET", "/volumes/v_missing", missing)
	app.on("GET", "/volumes/v_new", missing)

	_, err := cp.ValidateVolumeCapabilities(bg, &csi.ValidateVolumeCapabilitiesRequest{VolumeId: "v_missing", VolumeCapabilities: caps()})
	wantCode(t, "Validate v_missing", err, codes.NotFound)
	_, err = cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_missing"})
	wantCode(t, "DeleteVolume v_missing", err, codes.OK)
	_, err = cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromVolume("v_missing")})
	wantCode(t, "CreateVolume from v_missing", err, codes.NotFound)
	want := []string{"GET " + api + "/volumes/v_missing", "GET " + api + "/volumes/v_missing",
		"GET " + api + "/volumes/v_new", "GET " + api + "/volumes/v_missing"}
	if got := app.sent(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q", got, want)
	}

	// the publish makes the target, whose attach JovianDSS answers as of a
	// volume it does not have
	iqn, _ := jdrvr.TargetIQN(cp.iqnPrefix, jdrvr.NewVolumeDescOfName("v_missing"))
	app.on("POST", "/san/iscsi/targets", created)
	app.on("POST", "/san/iscsi/targets/"+*iqn+"/luns", func(applianceRequest) (int, interface{}) {
		return 404, object{"data": nil, "error": object{"class": "opene.exceptions.ItemNotFoundError",
			"message": "Volume v_missing not found in pool Pool-0.", "url": "http://127.0.0.1:81/api/v4/pools/Pool-0/san/iscsi/targets/" + *iqn + "/luns"}}
	})
	app.on("DELETE", "/san/iscsi/targets/"+*iqn, noContent)
	_, err = cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: "v_missing", NodeId: "node-1", VolumeCapability: defaultVolumeCapability})
	wantCode(t, "Publish v_missing", err, codes.NotFound)
	app.sent()
}
