package driver

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// volumeHash is the hash form of a volume's CSI name.
func volumeHash(csiName string) string {
	return fmt.Sprintf("vx_%X", sha256.Sum256([]byte(csiName)))
}

// snapshotHash is the hash form of a snapshot's CSI name.
func snapshotHash(csiName string) string {
	return fmt.Sprintf("sx_%X", sha256.Sum256([]byte(csiName)))
}

// A snapshot's name on JovianDSS is its ID, and does not depend on its
// volume: a volume of a short name and one of 128 characters give one
// name the same snapshot name, in the plain, sanitized or hash form. The
// descriptor of the names of a list entry keeps both names as they are,
// whoever named them, and Name, SDS and CSIID give a value in every case
// (questions 49, 55, 116 and 118).
func TestSnapshotDescriptors(t *testing.T) {
	short, _ := NewVolumeDescFromName("pvc-1")
	long, _ := NewVolumeDescFromName(strings.Repeat("b", 126))
	if len(long.VDS()) != 128 {
		t.Fatalf("the long volume's name has %d bytes", len(long.VDS()))
	}
	dotted := strings.Repeat("a", 60) + "." + strings.Repeat("b", 67)
	for name, want := range map[string]string{
		"snap-1":                 "s_snap-1",
		"snap.1":                 "sh_snap_1_" + jcom.JBase32FromStr("snap.1"),
		strings.Repeat("a", 111): "s_" + strings.Repeat("a", 111),
		strings.Repeat("a", 112): snapshotHash(strings.Repeat("a", 112)),
		dotted:                   snapshotHash(dotted),
	} {
		for _, vd := range []*VolumeDesc{short, long} {
			sd := NewSnapshotDescFromName(vd, name)
			if sd.SDS() != want || sd.CSIID() != want || sd.Name() != name || sd.GetVD() != vd {
				t.Errorf("the snapshot %q of %s: name %q, ID %q, CSI name %q; want %q",
					name, vd.VDS(), sd.SDS(), sd.CSIID(), sd.Name(), want)
			}
		}
	}

	for _, c := range []struct{ volume, name, csiName string }{
		{"v_a", "s_snap-1", "snap-1"},
		{"v_a", "sh_snap_1_" + jcom.JBase32FromStr("snap.1"), "snap.1"},
		{"v_a", snapshotHash(dotted), snapshotHash(dotted)},
		{volumeHash("a"), "s_1", "1"},
		{"vp_old", "sp_daily", "sp_daily"},
		{"vp_old", "sp_daily_dnBfYWJj", "sp_daily_dnBfYWJj"},
		{"by-hand", "hand 2:a", "hand 2:a"},
		{"v_a", "v_clone", "v_clone"},
		{"v_a", "daily 1", "daily 1"},
	} {
		sd := NewSnapshotDescOfNames(c.volume, c.name)
		vd := sd.GetVD()
		if sd.SDS() != c.name || sd.CSIID() != c.name || sd.Name() != c.csiName || sd.String() != c.name {
			t.Errorf("the snapshot %q of %q: name %q, ID %q, CSI name %q; want %q, %q, %q",
				c.name, c.volume, sd.SDS(), sd.CSIID(), sd.Name(), c.name, c.name, c.csiName)
		}
		if vd.VDS() != c.volume || vd.CSIID() != c.volume || vd.Name() == "" {
			t.Errorf("the volume of the snapshot %q: name %q, ID %q, CSI name %q; want %q",
				c.name, vd.VDS(), vd.CSIID(), vd.Name(), c.volume)
		}
	}

	for name, csiName := range map[string]string{
		"v_a":                    "a",
		"vh_a_b_MEXGE---":        "a.b",
		volumeHash("a"):          volumeHash("a"),
		"vp_old":                 "vp_old",
		"by-hand":                "by-hand",
		strings.Repeat("c", 128): strings.Repeat("c", 128),
	} {
		vd := NewVolumeDescOfName(name)
		if vd.VDS() != name || vd.CSIID() != name || vd.Name() != csiName {
			t.Errorf("the volume %q: name %q, ID %q, CSI name %q; want %q", name, vd.VDS(), vd.CSIID(), vd.Name(), csiName)
		}
	}

	// an ID read from a request: the name, of any form, and no volume
	for _, id := range []string{snapshotHash(dotted), "s_snap-1", "hand 2:a", "sp_daily"} {
		sd, st := NewSnapshotDescFromCSIID(id)
		if st != jcom.IDOK || sd.SDS() != id || sd.CSIID() != id || sd.Name() == "" || sd.GetVD() != nil {
			t.Errorf("the ID %q: %+v, state %d", id, sd, st)
		}
	}
}

// searchOf answers the search of the pool's snapshots as JovianDSS does,
// from the snapshots list gives: every snapshot whose name holds the
// search, whatever the case, in one reply of both kinds.
func searchOf(t *testing.T, list func() []object) func(fakeRequest) (int, interface{}) {
	return func(r fakeRequest) (int, interface{}) {
		if r.Query.Get("per_page") != "0" || !r.Query.Has("search") {
			t.Errorf("a search without per_page=0 or search: %s", r.line())
		}
		want := strings.ToLower(r.Query.Get("search"))
		entries := []object{}
		for _, s := range list() {
			if strings.Contains(strings.ToLower(s["name"].(string)), want) {
				entries = append(entries, s)
			}
		}
		return 200, data(object{"results": len(entries), "entries": entries})
	}
}

// searchLine is the request of a search of Pool-0 for name.
func searchLine(name string) string {
	return "GET " + pool0 + "/snapshots?search=" + url.QueryEscape(name) + "&per_page=0"
}

// SnapshotByID takes, from one search of the pool, the first entry of the
// build's kind whose name is the ID byte for byte and whose volume's name
// is a volume ID: not a name that holds the ID, not one that matches it in
// another case, not a snapshot of the other kind, and not one of a volume
// that no ID names (questions 28, 118 and 142).
func TestSnapshotByIDTakesTheExactName(t *testing.T) {
	app := newFakeAppliance(t)
	list := []object{
		snapshotObject("v_n", "s_x", jrest.SnapshotParentNASVolume),
		snapshotObject("bad.vol", "s_x", jrest.SnapshotParentVolume),
		snapshotObject("v_"+strings.Repeat("b", 127), "s_x", jrest.SnapshotParentVolume),
		snapshotObject("v_b", "s_x", jrest.SnapshotParentVolume),
		snapshotObject("v_c", "s_x", jrest.SnapshotParentVolume),
		snapshotObject("v_d", "s_x0", jrest.SnapshotParentVolume),
		snapshotObject("v_e", "S_X", jrest.SnapshotParentVolume),
		snapshotObject("v_n2", "s_x", jrest.SnapshotParentNASVolume),
		snapshotObject("by-hand", "hand 2:a", jrest.SnapshotParentVolume),
	}
	app.on("GET", pool0+"/snapshots", searchOf(t, func() []object { return list }))

	for _, c := range []struct {
		build  string
		d      CSIDriver
		id     string
		volume string // "" for none found
	}{
		{"iSCSI", app.iscsi(), "s_x", "v_b"},
		{"iSCSI", app.iscsi(), "s_x0", "v_d"},
		{"iSCSI", app.iscsi(), "S_X", "v_e"},
		{"iSCSI", app.iscsi(), "s_X", ""},
		{"iSCSI", app.iscsi(), "hand 2:a", "by-hand"},
		{"iSCSI", app.iscsi(), "hand", ""},
		{"NFS", app.nfs(), "s_x", "v_n"},
		{"NFS", app.nfs(), "s_x0", ""},
	} {
		snap, found, err := SnapshotByID(app.ctx, c.d, "Pool-0", c.id, 1)
		if err != nil {
			t.Errorf("%s, %q: %s", c.build, c.id, err.Error())
			continue
		}
		switch {
		case c.volume == "" && found:
			t.Errorf("%s, %q: found %s@%s, want none", c.build, c.id, snap.Parent.Name, snap.Name)
		case c.volume != "" && (!found || snap.Name != c.id || snap.Parent.Name != c.volume):
			t.Errorf("%s, %q: found %t %+v, want the snapshot of %s", c.build, c.id, found, snap, c.volume)
		}
		if got := app.seen(); !reflect.DeepEqual(got, []string{searchLine(c.id)}) {
			t.Errorf("%s, %q: the requests %q, want one search", c.build, c.id, got)
		}
	}
}

// A search that finds nothing is sent again, up to the tries asked for,
// SnapshotPause apart, which is 1 s; a search that finds the snapshot ends
// the tries; and the pause ends with the time of the call (questions 135
// and 145).
func TestSnapshotByIDTries(t *testing.T) {
	if SnapshotPause != time.Second || SnapshotTries != 7 {
		t.Fatalf("SnapshotTries %d, SnapshotPause %v; want 7 and 1 s", SnapshotTries, SnapshotPause)
	}
	pause := SnapshotPause
	SnapshotPause = 20 * time.Millisecond
	t.Cleanup(func() { SnapshotPause = pause })

	app := newFakeAppliance(t)
	searches := 0
	showFrom := 0 // the search from which the pool's list shows the snapshot
	app.on("GET", pool0+"/snapshots", searchOf(t, func() []object {
		searches++
		if showFrom > 0 && searches >= showFrom {
			return []object{snapshotObject("v_a", "s_new", jrest.SnapshotParentVolume)}
		}
		return nil
	}))
	d := app.iscsi()

	showFrom = 3
	snap, found, err := SnapshotByID(app.ctx, d, "Pool-0", "s_new", SnapshotTries)
	if err != nil || !found || snap.Parent.Name != "v_a" || searches != 3 {
		t.Errorf("a snapshot shown from the third search: found %t, error %v, %d searches", found, err, searches)
	}

	searches, showFrom = 0, 0
	start := time.Now()
	_, found, err = SnapshotByID(app.ctx, d, "Pool-0", "s_new", SnapshotTries)
	if err != nil || found || searches != 7 {
		t.Errorf("a snapshot never shown: found %t, error %v, %d searches, want 7", found, err, searches)
	}
	if took := time.Since(start); took < 6*SnapshotPause {
		t.Errorf("7 searches took %v, want 6 pauses of %v at least", took, SnapshotPause)
	}

	searches = 0
	if _, found, err = SnapshotByID(app.ctx, d, "Pool-0", "s_new", 1); err != nil || found || searches != 1 {
		t.Errorf("one try: found %t, error %v, %d searches", found, err, searches)
	}

	// the call ends before its tries do
	SnapshotPause = time.Second
	searches = 0
	ctx, cancel := context.WithTimeout(app.ctx, 50*time.Millisecond)
	defer cancel()
	start = time.Now()
	_, found, err = SnapshotByID(ctx, d, "Pool-0", "s_new", SnapshotTries)
	if err == nil || err.GetCode() != jrest.RestErrorRequestTimeout || found || searches != 1 {
		t.Errorf("a call of 50 ms: found %t, error %v, %d searches", found, err, searches)
	}
	if took := time.Since(start); took > 900*time.Millisecond {
		t.Errorf("a call of 50 ms waited %v", took)
	}
}

// The intermediate snapshot of a clone takes the clone's name while its
// full name, <pool>/<source>@<name>, has at most 255 characters, and
// otherwise the hash form of the clone's CSI name, which always fits
// (question 90).
func TestIntermediateSnapshotName(t *testing.T) {
	pool12 := "Pool-0123456"
	source := NewVolumeDescOfName("v_" + strings.Repeat("a", 126))
	cloneName := strings.Repeat("b", 126)
	clone, _ := NewVolumeDescFromName(cloneName)
	if len(pool12) != 12 || len(source.VDS()) != 128 || len(clone.VDS()) != 128 {
		t.Fatal("the names of the test do not have their lengths")
	}
	got := IntermediateSnapshotName(pool12, source, clone)
	if got != volumeHash(cloneName) || len(pool12)+1+128+1+len(got) > 255 {
		t.Errorf("two names of 128 characters in a pool of 12: %q, want the hash form of %q", got, cloneName)
	}

	src, _ := NewVolumeDescFromName("src")
	short, _ := NewVolumeDescFromName("clone-1")
	if got := IntermediateSnapshotName("Pool-0", src, short); got != "v_clone-1" {
		t.Errorf("short names: %q, want the clone's name v_clone-1", got)
	}

	// Pool-0, a source of 128 and a clone of 119 make 255
	fits, _ := NewVolumeDescFromName(strings.Repeat("c", 117))
	over, _ := NewVolumeDescFromName(strings.Repeat("c", 118))
	if got := IntermediateSnapshotName("Pool-0", source, fits); got != fits.VDS() {
		t.Errorf("a full name of 255 characters: %q, want the clone's name", got)
	}
	if got := IntermediateSnapshotName("Pool-0", source, over); got != volumeHash(strings.Repeat("c", 118)) {
		t.Errorf("a full name of 256 characters: %q, want the hash form", got)
	}

	// a clone in the sanitized form, and one in the hash form, whose own
	// name always fits and is the hash of its CSI name
	dots, _ := NewVolumeDescFromName(strings.Repeat(".", 45))
	if got := IntermediateSnapshotName(pool12, source, dots); got != volumeHash(strings.Repeat(".", 45)) {
		t.Errorf("a clone named %q: %q, want the hash form", dots.VDS(), got)
	}
	hashed, _ := NewVolumeDescFromName(strings.Repeat("d", 127))
	if got := IntermediateSnapshotName(pool12, source, hashed); got != hashed.VDS() || got != volumeHash(strings.Repeat("d", 127)) {
		t.Errorf("a clone in the hash form: %q, want its own name %q", got, hashed.VDS())
	}
}

// A snapshot is the one a volume was cloned from when it has the volume's
// name, or the hash form of the volume's CSI name where the volume's name
// holds that CSI name; IsIntermediateSnapshotName takes any name in a form
// of a volume's name, "v", lower-case letters or none, and "_" (questions
// 90 and 121).
func TestIsIntermediateSnapshot(t *testing.T) {
	long := strings.Repeat("b", 126)
	for _, c := range []struct {
		clone *VolumeDesc
		name  string
		want  bool
	}{
		{NewVolumeDescOfName("v_" + long), "v_" + long, true},
		{NewVolumeDescOfName("v_" + long), volumeHash(long), true},
		{NewVolumeDescOfName("v_" + long), volumeHash("other"), false},
		{NewVolumeDescOfName("v_" + long), "s_1", false},
		{NewVolumeDescOfName("vh_a_b_MEXGE---"), volumeHash("a.b"), true},
		{NewVolumeDescOfName("vh_a_b_MEXGE---"), "vh_a_b_MEXGE---", true},
		{NewVolumeDescOfName(volumeHash("x")), volumeHash("x"), true},
		{NewVolumeDescOfName(volumeHash("x")), volumeHash(volumeHash("x")), false},
		{NewVolumeDescOfName("by-hand"), "by-hand", true},
		{NewVolumeDescOfName("by-hand"), volumeHash("by-hand"), false},
	} {
		if got := IsIntermediateSnapshotOf(c.name, c.clone); got != c.want {
			t.Errorf("IsIntermediateSnapshotOf(%q, %s) = %t, want %t", c.name, c.clone.VDS(), got, c.want)
		}
	}
	for name, want := range map[string]bool{
		"v_clone-1":         true,
		"vh_a_b_MEXGE---":   true,
		volumeHash("x"):     true,
		"vp_pvc-1":          true, // an earlier release's
		"v2-before-upgrade": false,
		"vault":             false,
		"V_a":               false,
		"s_1":               false,
		snapshotHash("x"):   false,
		"auto-0001":         false,
		"":                  false,
	} {
		if got := IsIntermediateSnapshotName(name); got != want {
			t.Errorf("IsIntermediateSnapshotName(%q) = %t, want %t", name, got, want)
		}
	}
}

// A clone between two volumes of 128 characters in a pool of 12 takes the
// hash form for its intermediate snapshot: the create, the clone, the
// cleanup after a failed clone and the replacement of a snapshot left by
// an earlier try all use it, and a snapshot left by an earlier try whose
// one clone is the new volume is taken as that volume made already: the
// cleanup is given the clone's name beside the snapshot's (question 90).
func TestCloneOfTwoLongNames(t *testing.T) {
	pool := "Pool-0123456"
	base := "/api/v4/pools/" + pool
	source := NewVolumeDescOfName("v_" + strings.Repeat("a", 126))
	cloneName := strings.Repeat("b", 126)
	clone, _ := NewVolumeDescFromName(cloneName)
	isn := volumeHash(cloneName)
	srcPath := base + "/volumes/" + source.VDS()

	app := newFakeAppliance(t)
	d := app.iscsi()
	created := func(r fakeRequest) (int, interface{}) { return 201, nil }
	exists := func(fakeRequest) (int, interface{}) {
		return 500, appError("zfslib.zfsapi.resources.ZfsResourceError", 5,
			"Snapshot "+pool+"/"+source.VDS()+"@"+isn+" already exists.")
	}
	app.on("POST", srcPath+"/snapshots", created)
	app.on("POST", srcPath+"/clone", created)
	app.on("DELETE", srcPath+"/snapshots/"+isn, noContent)

	if err := d.CreateVolumeFromVolume(app.ctx, pool, source, clone); err != nil {
		t.Fatalf("the clone: %s", err.Error())
	}
	reqs := app.sent()
	if got, want := lines(reqs), []string{"POST " + srcPath + "/snapshots", "POST " + srcPath + "/clone"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the requests %q, want %q", got, want)
	}
	if reqs[0].Body["snapshot_name"] != isn || reqs[1].Body["snapshot"] != isn || reqs[1].Body["name"] != clone.VDS() {
		t.Errorf("the snapshot %v and the clone %v, want the snapshot %s", reqs[0].Body, reqs[1].Body, isn)
	}

	// a failed clone deletes the snapshot of the hash form
	app.on("POST", srcPath+"/clone", func(fakeRequest) (int, interface{}) {
		return 500, appError("builtins.RuntimeError", -1, "something no recording shows")
	})
	if err := d.CreateVolumeFromVolume(app.ctx, pool, source, clone); err == nil {
		t.Errorf("a failed clone answered no error")
	}
	want := []string{"POST " + srcPath + "/snapshots", "POST " + srcPath + "/clone", "DELETE " + srcPath + "/snapshots/" + isn}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests of a failed clone %q, want %q", got, want)
	}

	// a snapshot left by an earlier try is replaced
	app.on("POST", srcPath+"/clone", created)
	tries := 0
	app.on("POST", srcPath+"/snapshots", func(r fakeRequest) (int, interface{}) {
		if tries++; tries == 1 {
			return exists(r)
		}
		return 201, nil
	})
	if err := d.CreateVolumeFromVolume(app.ctx, pool, source, clone); err != nil {
		t.Errorf("a snapshot left by an earlier try: %s", err.Error())
	}
	want = []string{"POST " + srcPath + "/snapshots", "DELETE " + srcPath + "/snapshots/" + isn,
		"POST " + srcPath + "/snapshots", "POST " + srcPath + "/clone"}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests of a replacement %q, want %q", got, want)
	}

	// a snapshot whose one clone is the new volume: the volume exists
	app.on("POST", srcPath+"/snapshots", exists)
	app.on("DELETE", srcPath+"/snapshots/"+isn, func(fakeRequest) (int, interface{}) {
		return 500, appError(zfsCmdError, 1000, "cannot destroy '"+pool+"/"+source.VDS()+"@"+isn+
			"': snapshot has dependent clones\nuse '-R' to destroy the following datasets:\n"+pool+"/"+clone.VDS())
	})
	app.on("GET", srcPath+"/snapshots/"+isn, func(fakeRequest) (int, interface{}) {
		return 200, data(object{"volsize": "1073741824", "creation": "2026-11-04 23:41:00", "clones": pool + "/" + clone.VDS()})
	})
	err := d.CreateVolumeFromVolume(app.ctx, pool, source, clone)
	if err == nil || err.GetCode() != jrest.RestErrorResourceExists {
		t.Errorf("the clone made by an earlier try: error %v, want the code %d", err, jrest.RestErrorResourceExists)
	}
	want = []string{"POST " + srcPath + "/snapshots", "DELETE " + srcPath + "/snapshots/" + isn, "GET " + srcPath + "/snapshots/" + isn}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q", got, want)
	}

	// short names keep the clone's name for the snapshot
	srcShort := NewVolumeDescOfName("v_src")
	short, _ := NewVolumeDescFromName("clone-1")
	app.on("POST", pool0+"/volumes/v_src/snapshots", created)
	app.on("POST", pool0+"/volumes/v_src/clone", created)
	if err := d.CreateVolumeFromVolume(app.ctx, "Pool-0", srcShort, short); err != nil {
		t.Fatalf("a clone of short names: %s", err.Error())
	}
	reqs = app.sent()
	if len(reqs) != 2 || reqs[0].Body["snapshot_name"] != "v_clone-1" || reqs[1].Body["snapshot"] != "v_clone-1" {
		t.Errorf("a clone of short names: %q, the snapshot %v", lines(reqs), reqs[0].Body)
	}
}

// A call of a list with max_entries returns that many entries whenever
// that many follow, even when the entries the list leaves out come before
// them: a name of 129 bytes, a parent of 129 bytes and a name that ends
// in a space (questions 140 and 142).
func TestListSkipsEntriesBeforeAValidOne(t *testing.T) {
	app := newFakeAppliance(t)
	all := []object{
		snapshotObject("v_a", strings.Repeat("a", 129), jrest.SnapshotParentVolume),
		snapshotObject("v_a", "b ", jrest.SnapshotParentVolume),
		snapshotObject("v_a", "c", jrest.SnapshotParentVolume),
		snapshotObject("v_"+strings.Repeat("b", 127), "s_1", jrest.SnapshotParentVolume),
		snapshotObject("v_c", "d ", jrest.SnapshotParentVolume),
		snapshotObject("v_c", "s_1", jrest.SnapshotParentVolume),
	}
	ofA := all[:3]
	app.on("GET", pool0+"/volumes/snapshots", pages(func() []object { return all }))
	app.on("GET", pool0+"/volumes/v_a/snapshots", pages(func() []object { return ofA }))
	d := app.iscsi()

	walk := func(list ListID, call func(*CSIListingToken) (interface{}, *CSIListingToken, jrest.RestError)) (got []string) {
		ts := ""
		for i := 0; i < 10; i++ {
			token, err := NewCSIListingTokenFromTokenString(ts, list)
			if err != nil {
				t.Fatal(err.Error())
			}
			snaps, next, err := call(token)
			if err != nil {
				t.Fatal(err.Error())
			}
			page := snaps.([]jrest.ResourceSnapshotShort)
			for _, s := range page {
				got = append(got, s.Parent.Name+"@"+s.Name)
			}
			if next == nil {
				return got
			}
			if len(page) != 1 {
				t.Errorf("a call of max_entries 1 returned %d entries and a token", len(page))
			}
			ts = next.Token()
		}
		t.Fatal("the walk does not end")
		return nil
	}
	got := walk(SnapshotsList(), func(token *CSIListingToken) (interface{}, *CSIListingToken, jrest.RestError) {
		return d.ListAllSnapshots(app.ctx, "Pool-0", 1, token)
	})
	if want := []string{"v_a@c", "v_c@s_1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("all snapshots: %q, want %q", got, want)
	}
	vd := NewVolumeDescOfName("v_a")
	got = walk(VolumeSnapshotsList(vd.VDS()), func(token *CSIListingToken) (interface{}, *CSIListingToken, jrest.RestError) {
		return d.ListVolumeSnapshots(app.ctx, "Pool-0", vd, 1, token)
	})
	if want := []string{"v_a@c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the snapshots of v_a: %q, want %q", got, want)
	}
}
