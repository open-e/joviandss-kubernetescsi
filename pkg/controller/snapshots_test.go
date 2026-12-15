package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// DeleteSnapshot of a snapshot without clones answers OK: JovianDSS answers
// the delete 204, the driver returns no error and reads no code of it, and
// the controller keeps running: the same call sent again, once the
// snapshot is gone, is answered OK as well (stage 1,
// impl_plugin_driver_delete_snapshot_checks_error_before_its_code).
func TestDeleteSnapshotWithoutClones(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	app.snapshots = []object{snapshotEntry("v_a", "s_1", 4)}
	deleted := false
	app.on("DELETE", "/volumes/v_a/snapshots/s_1", func(r applianceRequest) (int, interface{}) {
		deleted = true
		app.snapshots = nil
		return 204, nil
	})

	req := &csi.DeleteSnapshotRequest{SnapshotId: "s_1"}
	if _, err := cp.DeleteSnapshot(context.Background(), req); err != nil {
		t.Fatalf("DeleteSnapshot: %v", err)
	}
	want := []string{searchFor("s_1"), "DELETE " + api + "/volumes/v_a/snapshots/s_1"}
	if got := app.sent(); !reflect.DeepEqual(got, want) || !deleted {
		t.Errorf("the requests %q, want %q", got, want)
	}
	if _, err := cp.DeleteSnapshot(context.Background(), req); err != nil {
		t.Errorf("DeleteSnapshot sent again: %v", err)
	}
	if got := app.sent(); !reflect.DeepEqual(got, want[:1]) {
		t.Errorf("the requests of the repeat %q, want %q", got, want[:1])
	}
}

// hashOf is the hash form of a CSI name of the kind "v" or "s".
func hashOf(kind, csiName string) string {
	return fmt.Sprintf("%sx_%X", kind, sha256.Sum256([]byte(csiName)))
}

// dotted is a snapshot name of 128 characters with a dot: its name on
// JovianDSS takes the hash form.
var dotted = strings.Repeat("a", 60) + "." + strings.Repeat("b", 67)

// searches counts the searches for name among lines.
func searches(lines []string, name string) (n int) {
	for _, line := range lines {
		if line == searchFor(name) {
			n++
		}
	}
	return n
}

// createFrom sends CreateVolume of v_new from the snapshot id, which the
// search finds on volume at its try tries, and checks that the call reads
// that snapshot of that volume and clones it.
func createFrom(t *testing.T, app *fakeJovian, cp *ControllerPlugin, id, volume, name string, tries int) {
	t.Helper()
	made := false
	app.on("GET", "/volumes/v_new", func(r applianceRequest) (int, interface{}) {
		if !made {
			return 404, nil
		}
		return 200, data(volumeEntry("v_new", "Pool-0/"+volume+"@"+name))
	})
	app.on("GET", "/volumes/"+volume+"/snapshots/"+name, snapshotRead)
	app.on("POST", "/volumes/"+volume+"/clone", func(r applianceRequest) (int, interface{}) {
		if r.Body["snapshot"] != name || r.Body["name"] != "v_new" {
			t.Errorf("the clone of %s: %v", id, r.Body)
		}
		made = true
		return 201, nil
	})
	rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot(id)})
	if err != nil {
		t.Errorf("CreateVolume from %s: %v", id, err)
	} else if got := rsp.Volume.GetContentSource().GetSnapshot().GetSnapshotId(); got != id || rsp.Volume.VolumeId != "v_new" {
		t.Errorf("CreateVolume from %s answers the volume %q from the snapshot %q", id, rsp.Volume.VolumeId, got)
	}
	want := []string{"GET " + api + "/volumes/v_new"}
	for i := 0; i < tries; i++ {
		want = append(want, searchFor(id))
	}
	want = append(want, "GET "+api+"/volumes/"+volume+"/snapshots/"+name,
		"POST "+api+"/volumes/"+volume+"/clone", "GET "+api+"/volumes/v_new")
	if got := app.sent(); !reflect.DeepEqual(got, want) {
		t.Errorf("CreateVolume from %s sent %q, want %q", id, got, want)
	}
}

// listByID sends ListSnapshots by the ID id, with the source volume
// source, and returns the source volume ID of its one entry, or "" for an
// empty list.
func listByID(t *testing.T, cp *ControllerPlugin, id, source string) string {
	t.Helper()
	rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: id, SourceVolumeId: source})
	switch {
	case err != nil:
		t.Errorf("ListSnapshots of %s: %v", id, err)
	case len(rsp.Entries) > 1:
		t.Errorf("ListSnapshots of %s: %d entries", id, len(rsp.Entries))
	case len(rsp.Entries) == 1:
		if got := rsp.Entries[0].Snapshot.SnapshotId; got != id {
			t.Errorf("ListSnapshots of %s answers the ID %q", id, got)
		}
		return rsp.Entries[0].Snapshot.SourceVolumeId
	}
	return ""
}

// The ID of a snapshot is its name: DeleteSnapshot, ListSnapshots and
// CreateVolume search the pool for it, take the first entry of the build's
// kind whose name is the ID byte for byte, on a volume whose name is a
// volume ID, and act on the volume of that entry, with one search for a
// snapshot the search finds. A name that only holds the ID, or matches it
// in another case, is not taken; neither is a snapshot of a NAS volume in
// the iSCSI build. A literal ID that no snapshot has, in a pool where a
// snapshot has a name of 129 bytes whose hash it is, finds nothing, and
// that snapshot stays. Names of an earlier release are names as any
// other. (Testing steps 2, 22, 25 and 34; questions 28, 118, 142 and 145.)
func TestSnapshotFoundBySearchOfThePool(t *testing.T) {
	shortPause(t)
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	long := strings.Repeat("l", 129)
	app.snapshots = []object{
		snapshotEntry("by-hand", "hand-1", 4),
		snapshotEntry("v_a", "hand 2:a", 4),
		snapshotEntry("v_a", hashOf("s", dotted), 4),
		snapshotEntry("v_a", long, 4),
		snapshotEntry("v_n", "s_x", 1),
		snapshotEntry("bad.vol", "s_x", 4),
		snapshotEntry("v_b", "s_x", 4),
		snapshotEntry("v_c", "s_x", 4),
		snapshotEntry("v_d", "s_snap-10", 4),
		snapshotEntry("v_e", "S_SNAP-1", 4),
		snapshotEntry("vp_old", "sp_daily", 4),
		snapshotEntry("vp_old", "sp_daily_dnBfYWJj", 4),
	}
	found := map[string]string{ // ID: the volume the search finds it on
		"hand-1":            "by-hand",
		"hand 2:a":          "v_a",
		hashOf("s", dotted): "v_a",
		"s_x":               "v_b",
		"sp_daily_dnBfYWJj": "vp_old",
		"sp_daily":          "vp_old",
	}
	for id, volume := range found {
		if got := listByID(t, cp, id, ""); got != volume {
			t.Errorf("ListSnapshots of %s: the source %q, want %q", id, got, volume)
		}
		if got := listByID(t, cp, id, volume); got != volume {
			t.Errorf("ListSnapshots of %s of %s: the source %q", id, volume, got)
		}
		if got := listByID(t, cp, id, "v_z"); got != "" {
			t.Errorf("ListSnapshots of %s of another volume: the source %q, want an empty list", id, got)
		}
		if got := app.sent(); !reflect.DeepEqual(got, []string{searchFor(id), searchFor(id), searchFor(id)}) {
			t.Errorf("ListSnapshots of %s sent %q, want one search each", id, got)
		}
		createFrom(t, app, cp, id, volume, id, 1)
	}

	// none of these is a snapshot of the pool
	for _, id := range []string{"s_snap-1", "s_X", hashOf("s", long), "hand"} {
		if got := listByID(t, cp, id, ""); got != "" {
			t.Errorf("ListSnapshots of %s found it on %s", id, got)
		}
		if _, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: id}); err != nil {
			t.Errorf("DeleteSnapshot of %s: %v", id, err)
		}
		if got := app.sent(); !reflect.DeepEqual(got, []string{searchFor(id), searchFor(id)}) {
			t.Errorf("ListSnapshots and DeleteSnapshot of %s sent %q, want one search each", id, got)
		}
	}
	app.on("GET", "/volumes/v_new", missing)
	_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot(hashOf("s", long))})
	wantCode(t, "CreateVolume from a literal ID that no snapshot has", err, codes.NotFound)
	if got := app.sent(); searches(got, hashOf("s", long)) != 7 || len(got) != 8 {
		t.Errorf("CreateVolume from a literal ID that no snapshot has sent %q, want 7 searches for it", got)
	}

	// each delete deletes the snapshot of its exact name on the volume
	// the search found it on, and its repeat answers OK after one search
	deleted := map[string]bool{}
	for id, volume := range found {
		id, volume := id, volume
		app.on("DELETE", "/volumes/"+volume+"/snapshots/"+id, func(r applianceRequest) (int, interface{}) {
			deleted[volume+"@"+id] = true
			app.mu.Lock()
			defer app.mu.Unlock()
			for i, s := range app.snapshots {
				if s["name"] == id && s["parent"].(object)["name"] == volume {
					app.snapshots = append(app.snapshots[:i:i], app.snapshots[i+1:]...)
					break
				}
			}
			return 204, nil
		})
	}
	for _, id := range []string{"sp_daily_dnBfYWJj", "sp_daily", "hand-1", "hand 2:a", hashOf("s", dotted), "s_x"} {
		volume := found[id]
		if _, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: id}); err != nil {
			t.Errorf("DeleteSnapshot of %s: %v", id, err)
		}
		want := []string{searchFor(id), "DELETE " + api + "/volumes/" + volume + "/snapshots/" + id}
		if got := app.sent(); !reflect.DeepEqual(got, want) || !deleted[volume+"@"+id] {
			t.Errorf("DeleteSnapshot of %s sent %q, want %q", id, got, want)
		}
		if id == "sp_daily_dnBfYWJj" && !deleted["vp_old@sp_daily_dnBfYWJj"] {
			t.Errorf("sp_daily was deleted for sp_daily_dnBfYWJj")
		}
		if id != "s_x" {
			if _, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: id}); err != nil {
				t.Errorf("DeleteSnapshot of %s sent again: %v", id, err)
			}
			if got := app.sent(); !reflect.DeepEqual(got, want[:1]) {
				t.Errorf("DeleteSnapshot of %s sent again sent %q, want one search", id, got)
			}
		}
	}
	// the next s_x is that of v_c; the long name stays
	if got := listByID(t, cp, "s_x", ""); got != "v_c" {
		t.Errorf("ListSnapshots of s_x after its delete: the source %q, want v_c", got)
	}
	app.sent()
	left := map[string]bool{}
	for _, s := range app.snapshots {
		left[s["parent"].(object)["name"].(string)+"@"+s["name"].(string)] = true
	}
	for _, s := range []string{"v_a@" + long, "v_n@s_x", "v_c@s_x", "v_d@s_snap-10", "v_e@S_SNAP-1"} {
		if !left[s] {
			t.Errorf("the snapshot %s was deleted", s)
		}
	}
}

// The NFS build takes the snapshot of a NAS volume first, and deletes only
// a snapshot that it named: one made by hand answers FailedPrecondition
// and is not deleted, and one in each of its three forms is deleted
// (Testing step 25).
func TestNFSDeleteSnapshotOfASnapshotMadeByHand(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.NFS)
	ours := []string{"s_snap-1", "sh_snap_1_" + jcom.JBase32FromStr("snap.1"), hashOf("s", dotted)}
	app.snapshots = []object{
		snapshotEntry("v_a", "hand-1", 4),
		snapshotEntry("v_n", "hand-1", 1),
		snapshotEntry("v_a", "s_snap-1", 4),
	}
	for _, name := range ours {
		app.snapshots = append(app.snapshots, snapshotEntry("v_n", name, 1))
		app.on("DELETE", "/nas-volumes/v_n/snapshots/"+name, noContent)
	}

	_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: "hand-1"})
	wantCode(t, "DeleteSnapshot of a snapshot made by hand", err, codes.FailedPrecondition)
	if got := app.sent(); !reflect.DeepEqual(got, []string{searchFor("hand-1")}) {
		t.Errorf("DeleteSnapshot of a snapshot made by hand sent %q, want one search", got)
	}
	for _, name := range ours {
		if _, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: name}); err != nil {
			t.Errorf("DeleteSnapshot of %s: %v", name, err)
		}
		want := []string{searchFor(name), "DELETE " + api + "/nas-volumes/v_n/snapshots/" + name}
		if got := app.sent(); !reflect.DeepEqual(got, want) {
			t.Errorf("DeleteSnapshot of %s sent %q, want %q", name, got, want)
		}
	}
}

// A search of CreateVolume from a snapshot that finds nothing is sent
// again, 7 tries in all: a snapshot that the pool's list shows from the
// third search is found there, and one it never shows answers NotFound
// after 7. A search of DeleteSnapshot and of ListSnapshots by ID that finds
// nothing is not sent again: OK and an empty list after one (questions
// 135 and 145, which leaves ListSnapshots one search; Testing step 35).
func TestSearchesOfASnapshotJustMade(t *testing.T) {
	shortPause(t)
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	showFrom := 3
	app.on("GET", "/snapshots", func(r applianceRequest) (int, interface{}) {
		app.mu.Lock()
		if showFrom > 0 && app.searches+1 >= showFrom {
			app.snapshots = []object{snapshotEntry("v_a", "s_new", 4)}
		}
		app.mu.Unlock()
		return app.search(r)
	})
	createFrom(t, app, cp, "s_new", "v_a", "s_new", 3)
	if app.searches != 3 {
		t.Errorf("the snapshot shown from the third search: %d searches", app.searches)
	}

	app.searches, showFrom, app.snapshots = 0, 0, nil
	app.on("GET", "/volumes/v_new", missing)
	_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot("s_new")})
	wantCode(t, "CreateVolume from a snapshot the list never shows", err, codes.NotFound)
	if got := app.sent(); searches(got, "s_new") != 7 {
		t.Errorf("CreateVolume from a snapshot the list never shows sent %q, want 7 searches", got)
	}

	_, err = cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: "s_new"})
	wantCode(t, "DeleteSnapshot of a snapshot the list does not show", err, codes.OK)
	rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: "s_new"})
	if err != nil || len(rsp.Entries) != 0 {
		t.Errorf("ListSnapshots of a snapshot the list does not show: %v, error %v", rsp, err)
	}
	if got := app.sent(); !reflect.DeepEqual(got, []string{searchFor("s_new"), searchFor("s_new")}) {
		t.Errorf("DeleteSnapshot and ListSnapshots sent %q, want one search each", got)
	}
}

// CreateSnapshot reads its source volume ID, and then looks for the name
// in the whole pool with one search: on another volume of the build's
// kind, whoever named it, it answers AlreadyExists and makes nothing; on
// the source volume it answers with that snapshot. A name that only holds
// the new name, that matches it in another case, or a NAS snapshot of the
// name in the iSCSI build, is no snapshot of that name. A new snapshot is
// read at its own path, 7 tries in all, and the call answers with the name
// it made. A create of a name that another create holds answers Aborted.
// (Testing steps 20, 22, 35 and 36; questions 83, 118 and 135.)
func TestCreateSnapshotChecksTheNameInThePool(t *testing.T) {
	shortPause(t)
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	app.snapshots = []object{
		snapshotEntry("v_b", "s_snap-1", 4),
		snapshotEntry("by-hand", "s_snap-2", 4),
		snapshotEntry("v_n", "s_snap-3", 1),
		snapshotEntry("v_c", "s_snap-40", 4),
		snapshotEntry("v_c", "S_SNAP-4", 4),
	}
	create := func(name, source string) (*csi.CreateSnapshotResponse, error) {
		return cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: name, SourceVolumeId: source})
	}

	for name, owner := range map[string]string{"snap-1": "v_b", "snap-2": "by-hand"} {
		_, err := create(name, "v_a")
		if status.Code(err) != codes.AlreadyExists || !strings.Contains(err.Error(), owner) {
			t.Errorf("a name taken on %s: %v, want AlreadyExists", owner, err)
		}
		if got := app.sent(); !reflect.DeepEqual(got, []string{searchFor("s_" + name)}) {
			t.Errorf("a name taken on %s sent %q, want one search", owner, got)
		}
	}

	app.on("GET", "/volumes/v_b/snapshots/s_snap-1", snapshotRead)
	rsp, err := create("snap-1", "v_b")
	if err != nil || rsp.Snapshot.SnapshotId != "s_snap-1" || rsp.Snapshot.SourceVolumeId != "v_b" {
		t.Errorf("the name on its source volume: %v, error %v", rsp, err)
	}
	want := []string{searchFor("s_snap-1"), "GET " + api + "/volumes/v_b/snapshots/s_snap-1"}
	if got := app.sent(); !reflect.DeepEqual(got, want) {
		t.Errorf("the name on its source volume sent %q, want %q", got, want)
	}

	// new names: the name made is the ID of the answer
	for name, made := range map[string]string{
		"snap-3":                 "s_snap-3",
		"snap-4":                 "s_snap-4",
		"snap.1":                 "sh_snap_1_" + jcom.JBase32FromStr("snap.1"),
		dotted:                   hashOf("s", dotted),
		strings.Repeat("a", 111): "s_" + strings.Repeat("a", 111),
	} {
		app.on("POST", "/volumes/v_a/snapshots", func(r applianceRequest) (int, interface{}) {
			if r.Body["snapshot_name"] != made {
				t.Errorf("the snapshot of %q is made as %v, want %s", name, r.Body["snapshot_name"], made)
			}
			return 201, nil
		})
		app.on("GET", "/volumes/v_a/snapshots/"+made, snapshotRead)
		rsp, err := create(name, "v_a")
		if err != nil || rsp.Snapshot.SnapshotId != made || rsp.Snapshot.SourceVolumeId != "v_a" {
			t.Errorf("the new name %q: %v, error %v; want the ID %s", name, rsp, err, made)
		}
		want := []string{searchFor(made), "POST " + api + "/volumes/v_a/snapshots", "GET " + api + "/volumes/v_a/snapshots/" + made}
		if got := app.sent(); !reflect.DeepEqual(got, want) {
			t.Errorf("the new name %q sent %q, want %q", name, got, want)
		}
	}

	// the read of the new snapshot finds it at its third try, or never
	app.on("POST", "/volumes/v_a/snapshots", created)
	reads := 0
	shownAt := 3
	app.on("GET", "/volumes/v_a/snapshots/s_snap-5", func(r applianceRequest) (int, interface{}) {
		if reads++; shownAt > 0 && reads >= shownAt {
			return snapshotRead(r)
		}
		return 404, nil
	})
	if _, err := create("snap-5", "v_a"); err != nil || reads != 3 {
		t.Errorf("a snapshot read at the third try: error %v, %d reads", err, reads)
	}
	app.sent()
	reads, shownAt = 0, 0
	if _, err := create("snap-5", "v_a"); err == nil || reads != 7 {
		t.Errorf("a snapshot never read: error %v, %d reads, want an error after 7", err, reads)
	}
	app.sent()

	// a create of a name that another create holds
	if err := cp.lockVolume("s_snap-6"); err != nil {
		t.Fatal(err)
	}
	_, err = create("snap-6", "v_a")
	wantCode(t, "a name another create holds", err, codes.Aborted)
	noRequest(t, app, "a name another create holds")
	cp.unlockVolume("s_snap-6")
}

// Every listed ID works as an exact-name filter: ListSnapshots by the ID
// of each snapshot of the list of all snapshots returns that snapshot and
// its volume, and, where two volumes hold snapshots of one name, the first
// that the search returns. The snapshots of a volume of an earlier
// release's name are listed under their names. (Testing steps 2 and 25;
// questions 115, 118 and 143.)
func TestEachListedIDIsAFilter(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	app.snapshots = []object{
		snapshotEntry("v_a", "s_1", 4),
		snapshotEntry("v_a", "auto-0001", 4),
		snapshotEntry("v_a", "v_clone", 4),
		snapshotEntry("v_a", "daily 1", 4),
		snapshotEntry("v_a", strings.Repeat("m", 128), 4),
		snapshotEntry("v_a", strings.Repeat("m", 129), 4),
		snapshotEntry("v_"+strings.Repeat("p", 127), "s_9", 4),
		snapshotEntry("v_a", "daily ", 4),
		snapshotEntry("v_b", "dup", 4),
		snapshotEntry("v_c", "dup", 4),
		snapshotEntry("vp_old", "sp_daily", 4),
		snapshotEntry("v_n", "s_1", 1),
	}
	app.on("GET", "/volumes/snapshots", pages(func() []object { return app.snapshots }))
	rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, e := range rsp.Entries {
		listed = append(listed, e.Snapshot.SourceVolumeId+"@"+e.Snapshot.SnapshotId)
	}
	want := []string{"v_a@auto-0001", "v_a@daily 1", "v_a@" + strings.Repeat("m", 128), "v_a@s_1", "v_a@v_clone",
		"v_b@dup", "v_c@dup", "vp_old@sp_daily"}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("the list of all snapshots: %q, want %q", listed, want)
	}
	app.sent()
	for _, e := range rsp.Entries {
		id, volume := e.Snapshot.SnapshotId, e.Snapshot.SourceVolumeId
		first := volume
		if id == "dup" {
			first = "v_b"
		}
		if got := listByID(t, cp, id, ""); got != first {
			t.Errorf("ListSnapshots of the listed ID %q: the source %q, want %q", id, got, first)
		}
		if got := app.sent(); !reflect.DeepEqual(got, []string{searchFor(id)}) {
			t.Errorf("ListSnapshots of the listed ID %q sent %q", id, got)
		}
	}

	app.on("GET", "/volumes/vp_old/snapshots", pages(func() []object { return app.snapshots[10:11] }))
	rsp, err = cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SourceVolumeId: "vp_old"})
	if err != nil || len(rsp.Entries) != 1 || rsp.Entries[0].Snapshot.SnapshotId != "sp_daily" || rsp.Entries[0].Snapshot.SourceVolumeId != "vp_old" {
		t.Errorf("the snapshots of vp_old: %v, error %v; want sp_daily under its name", rsp, err)
	}
}
