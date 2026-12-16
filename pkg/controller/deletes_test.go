package controller

import (
	"reflect"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// snapshotsOf answers the list of a zvol's snapshots with names.
func snapshotsOf(volume string, names ...string) func(applianceRequest) (int, interface{}) {
	return pages(func() []object {
		out := []object{}
		for _, n := range names {
			out = append(out, snapshotEntry(volume, n, 4))
		}
		return out
	})
}

// clonesAre answers the read of a snapshot's clones with names.
func clonesAre(names ...string) func(applianceRequest) (int, interface{}) {
	return func(applianceRequest) (int, interface{}) {
		out := []object{}
		for _, n := range names {
			out = append(out, object{"name": n, "full_name": "Pool-0/" + n, "is_clone": true})
		}
		return 200, data(out)
	}
}

// deletesOf gives the deletes among lines.
func deletesOf(lines []string) (out []string) {
	for _, l := range lines {
		if strings.HasPrefix(l, "DELETE ") {
			out = append(out, l)
		}
	}
	return out
}

// DeleteVolume of a volume that has a snapshot of its own answers
// FailedPrecondition, which names the snapshot, whether the cleanup of the
// intermediate snapshots succeeds or fails, and deletes nothing. A volume
// that has a clone answers FailedPrecondition too, and names the clone:
// the clone keeps its intermediate snapshot, which the cleanup leaves, and
// the volume, the snapshot and the clone stay (Testing step 12; questions
// 35 and 93).
func TestDeleteVolumeWithSnapshotsAnswersFailedPrecondition(t *testing.T) {
	hasChildren := recorded(t, "errors", "DeleteVolume", "500_ZfsCmdError1000CannotDestroyVolumeHasChildren.json")
	hasClones := recorded(t, "errors", "DeleteVolume", "500_ZfsOeErrorInOrderToDeleteAZvol.json")
	for _, c := range []struct {
		what   string
		delete func(applianceRequest) (int, interface{})
		list   func(applianceRequest) (int, interface{})
		clones map[string][]string // the clones of each intermediate snapshot
		names  []string            // the names the message holds
	}{
		{"a snapshot of its own", hasChildren, snapshotsOf("v_a", "s_1"), nil, []string{"s_1"}},
		{"a snapshot of its own and one made by hand", hasChildren, snapshotsOf("v_a", "s_1", "auto-1"), nil, []string{"s_1", "auto-1"}},
		{"a snapshot whose list cannot be read", hasChildren,
			recorded(t, "errors", "GetVolumeSnapshotsEntries", "500_ValueErrorInvalidLiteralForIntWithBase.json"), nil, nil},
		{"a snapshot of its own and a clone's snapshot whose clones cannot be read", hasChildren, snapshotsOf("v_a", "s_1", "v_clone"), nil, nil},
		{"a clone", hasClones, snapshotsOf("v_a", "v_clone"), map[string][]string{"v_clone": {"v_clone"}}, []string{"v_clone"}},
		{"a clone, beside a snapshot", hasChildren, snapshotsOf("v_a", "v_clone", "s_1"), map[string][]string{"v_clone": {"v_clone"}}, []string{"v_clone", "s_1"}},
	} {
		app := newFakeJovian(t)
		cp := app.controller(jcom.ISCSI)
		app.on("GET", "/volumes/v_a", volumeRead(volumeEntry("v_a", "")))
		app.on("DELETE", "/volumes/v_a", c.delete)
		app.on("GET", "/volumes/v_a/snapshots", c.list)
		app.on("GET", "/volumes/v_a/snapshots/v_clone/clones", recorded(t, "errors", "GetVolumeSnapshotClones", "500_ZfsResourceError1ZfsResourceNotFoundInThis_597b56.json"))
		for snap, clones := range c.clones {
			app.on("GET", "/volumes/v_a/snapshots/"+snap+"/clones", clonesAre(clones...))
		}
		_, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_a"})
		wantCode(t, "DeleteVolume of a volume with "+c.what, err, codes.FailedPrecondition)
		for _, n := range c.names {
			if err != nil && !strings.Contains(err.Error(), n) {
				t.Errorf("DeleteVolume of a volume with %s: %q does not name %s", c.what, err.Error(), n)
			}
		}
		if got := deletesOf(app.sent()); !reflect.DeepEqual(got, []string{"DELETE " + api + "/volumes/v_a"}) {
			t.Errorf("DeleteVolume of a volume with %s: the deletes %q, want the refused one alone", c.what, got)
		}
	}
}

// DeleteVolume of a clone takes the intermediate snapshot it was made from
// with it, and its source holds no snapshot named after it; a volume made
// from a snapshot in a snapshot's form leaves that snapshot. Of two
// volumes made from a snapshot v_src@v_hand made by hand, the first
// DeleteVolume answers FailedPrecondition and names the snapshot, which
// stays, and its retry answers OK; the second takes the snapshot. A volume
// made from v_src@v_out:daily takes that one and leaves v_src@v_out
// (Testing step 12; questions 97 and 121).
func TestDeleteVolumeTakesTheSnapshotItWasMadeFrom(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	for _, c := range []struct {
		volume, origin, deleted string // deleted: the snapshot deleted, "" for none
	}{
		{"v_clone", "Pool-0/v_src@v_clone", "v_clone"},
		{"v_from-snap", "Pool-0/v_src@s_1", ""},
		{"v_out-daily", "Pool-0/v_src@v_out:daily", "v_out:daily"},
		{"v_" + strings.Repeat("b", 126), "Pool-0/v_src@" + hashOf("v", strings.Repeat("b", 126)), hashOf("v", strings.Repeat("b", 126))},
	} {
		app.on("GET", "/volumes/"+c.volume, volumeRead(volumeEntry(c.volume, c.origin)))
		app.on("DELETE", "/volumes/"+c.volume, noContent)
		app.on("DELETE", "/volumes/v_src/snapshots/"+c.deleted, noContent)
		if _, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: c.volume}); err != nil {
			t.Errorf("DeleteVolume of %s: %v", c.volume, err)
		}
		want := []string{"DELETE " + api + "/volumes/" + c.volume}
		if c.deleted != "" {
			want = append(want, "DELETE "+api+"/volumes/v_src/snapshots/"+c.deleted)
		}
		if got := deletesOf(app.sent()); !reflect.DeepEqual(got, want) {
			t.Errorf("DeleteVolume of %s made from %s: the deletes %q, want %q", c.volume, c.origin, got, want)
		}
	}

	snap := "/volumes/v_src/snapshots/v_hand"
	app.on("DELETE", snap, recorded(t, "errors", "DeleteSnapshot", "500_ZfsCmdError1000CannotDestroySnapshotHasDependentClones.json"))
	gone := false
	app.on("GET", "/volumes/v_one", func(r applianceRequest) (int, interface{}) {
		if gone {
			return missing(r)
		}
		return volumeRead(volumeEntry("v_one", "Pool-0/v_src@v_hand"))(r)
	})
	app.on("DELETE", "/volumes/v_one", func(applianceRequest) (int, interface{}) { gone = true; return 204, nil })
	_, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_one"})
	wantCode(t, "DeleteVolume of the first of two volumes made from v_hand", err, codes.FailedPrecondition)
	if err != nil && !strings.Contains(err.Error(), "v_hand") {
		t.Errorf("the first of two volumes: %q does not name the snapshot", err.Error())
	}
	app.sent()
	if _, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_one"}); err != nil {
		t.Errorf("the retry: %v", err)
	}
	if got := app.sent(); !reflect.DeepEqual(got, []string{"GET " + api + "/volumes/v_one"}) {
		t.Errorf("the retry sent %q, want the read alone", got)
	}
	app.on("GET", "/volumes/v_two", volumeRead(volumeEntry("v_two", "Pool-0/v_src@v_hand")))
	app.on("DELETE", "/volumes/v_two", noContent)
	app.on("DELETE", snap, noContent)
	if _, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_two"}); err != nil {
		t.Errorf("the second of two volumes: %v", err)
	}
	if got := deletesOf(app.sent()); !reflect.DeepEqual(got, []string{"DELETE " + api + "/volumes/v_two", "DELETE " + api + snap}) {
		t.Errorf("the second of two volumes: the deletes %q", got)
	}
}

// DeleteSnapshot keeps a snapshot that a clone made by hand, a volume made
// from it, or a clone of the plugin keeps, answers FailedPrecondition and
// names them, and deletes the attach clones even so; a snapshot whose only
// clones are attach clones is deleted with them. The intermediate snapshot
// of a clone, asked for by its ID, answers FailedPrecondition, names the
// clone, and deletes nothing (Testing steps 12 and 34; questions 50, 62,
// 70 and 127).
func TestDeleteSnapshotJudgesClonesByTheirForm(t *testing.T) {
	shortPause(t)
	attach := "se_1_" + jcom.JBase32FromStr("v_a")
	for _, c := range []struct {
		what, id string
		clones   []string
		kept     []string // the clones that keep the snapshot
	}{
		{"a clone made by hand", "s_1", []string{"staging-db"}, []string{"staging-db"}},
		{"a volume made from the snapshot", "s_1", []string{"v_made"}, []string{"v_made"}},
		{"an attach clone and a clone made by hand", "s_1", []string{attach, "staging-db"}, []string{"staging-db"}},
		{"an attach clone alone", "s_1", []string{attach}, nil},
		{"the intermediate snapshot of a clone", "v_clone", []string{"v_clone"}, []string{"v_clone"}},
	} {
		app := newFakeJovian(t)
		cp := app.controller(jcom.ISCSI)
		app.snapshots = []object{snapshotEntry("v_a", c.id, 4)}
		path := "/volumes/v_a/snapshots/" + c.id
		deletes := 0
		app.on("DELETE", path, func(r applianceRequest) (int, interface{}) {
			if deletes++; deletes == 1 {
				return recorded(t, "errors", "DeleteSnapshot", "500_ZfsCmdError1000CannotDestroySnapshotHasDependentClones.json")(r)
			}
			return 204, nil
		})
		app.on("GET", path+"/clones", clonesAre(c.clones...))
		for _, n := range c.clones {
			app.on("DELETE", path+"/clones/"+n, noContent)
		}
		_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: c.id})
		want := []string{"DELETE " + api + path}
		if c.clones[0] == attach {
			want = append(want, "DELETE "+api+path+"/clones/"+attach)
		}
		if len(c.kept) == 0 {
			want = append(want, "DELETE "+api+path)
			if err != nil {
				t.Errorf("DeleteSnapshot, %s: %v", c.what, err)
			}
		} else {
			wantCode(t, "DeleteSnapshot, "+c.what, err, codes.FailedPrecondition)
			for _, n := range c.kept {
				if err != nil && !strings.Contains(err.Error(), n) {
					t.Errorf("DeleteSnapshot, %s: %q does not name %s", c.what, err.Error(), n)
				}
			}
		}
		if got := deletesOf(app.sent()); !reflect.DeepEqual(got, want) {
			t.Errorf("DeleteSnapshot, %s: the deletes %q, want %q", c.what, got, want)
		}
	}
}

// A CreateVolume from a volume sent again after a failed first try, which
// left the intermediate snapshot, answers OK with the clone: the retry
// replaces the snapshot, so the clone holds the source's data as of the
// retry (question 64).
func TestCloneRetryAfterAFailedFirstTry(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	pool := app.zvols("v_new", "v_src")
	pool.put("v_src", gib, 65536, "")
	snapshot := false
	app.on("POST", "/volumes/v_src/snapshots", func(r applianceRequest) (int, interface{}) {
		if snapshot {
			return recorded(t, "errors", "CreateSnapshot", "500_ZfsResourceError5SnapshotAlreadyExists.json")(r)
		}
		snapshot = true
		return 201, nil
	})
	app.on("DELETE", "/volumes/v_src/snapshots/v_new", func(applianceRequest) (int, interface{}) {
		return 500, object{"data": nil, "error": object{"class": "opene.Unknown", "errno": 77, "message": "the first try's cleanup fails"}}
	})
	app.on("POST", "/volumes/v_src/clone", func(applianceRequest) (int, interface{}) {
		return 500, object{"data": nil, "error": object{"class": "opene.Unknown", "errno": 78, "message": "the first try's clone fails"}}
	})
	req := &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromVolume("v_src")}
	if _, err := cp.CreateVolume(bg, req); err == nil {
		t.Fatal("the first try answered OK")
	}
	app.sent()

	app.on("DELETE", "/volumes/v_src/snapshots/v_new", func(applianceRequest) (int, interface{}) { snapshot = false; return 204, nil })
	app.on("POST", "/volumes/v_src/clone", func(r applianceRequest) (int, interface{}) {
		pool.put("v_new", gib, 65536, "Pool-0/v_src@v_new")
		return 201, nil
	})
	rsp, err := cp.CreateVolume(bg, req)
	if err != nil || rsp.Volume.VolumeId != "v_new" || rsp.Volume.CapacityBytes != gib || !reflect.DeepEqual(rsp.Volume.ContentSource, fromVolume("v_src")) {
		t.Fatalf("the retry: %v, error %v", rsp, err)
	}
	want := []string{
		"GET " + api + "/volumes/v_new",
		"GET " + api + "/volumes/v_src",
		"POST " + api + "/volumes/v_src/snapshots",
		"DELETE " + api + "/volumes/v_src/snapshots/v_new",
		"POST " + api + "/volumes/v_src/snapshots",
		"POST " + api + "/volumes/v_src/clone",
		"GET " + api + "/volumes/v_new",
	}
	if got := app.sent(); !reflect.DeepEqual(got, want) {
		t.Errorf("the retry sent %q, want %q", got, want)
	}
}
