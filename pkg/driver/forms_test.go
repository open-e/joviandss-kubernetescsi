package driver

import (
	"reflect"
	"strings"
	"testing"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// cloneObject is the reply to the read of the zvol name, made from
// origin, <pool>/<volume>@<snapshot>, or from nothing when origin is "".
func cloneObject(name, origin string) func(fakeRequest) (int, interface{}) {
	v := volumeObject(name)
	if origin != "" {
		v["origin"], v["is_clone"] = origin, true
	}
	return func(fakeRequest) (int, interface{}) { return 200, data(v) }
}

// DeleteVolume reads the volume before it deletes it, for its origin, and
// once the volume is deleted, deletes the snapshot it was made from when
// that snapshot's name is in a form of a volume's name, "v", lower-case
// letters or none, and "_", whoever made it: with force_umount false and
// no flag that deletes the snapshot's clones. A snapshot of another name
// stays, as the CSI snapshot a volume was made from does. The snapshot's
// name is read whole, ":" and spaces in it (questions 97 and 121).
func TestISCSIDeleteVolumeRemovesTheSnapshotItWasMadeFrom(t *testing.T) {
	hash := volumeHash("clone-1")
	for snapshot, deleted := range map[string]bool{
		"v_clone":           true,
		hash:                true,
		"vh_a_b_MEXGE---":   true,
		"vm_daily":          true,
		"v_out:daily":       true,
		"v_hand made":       true,
		"s_1":               false,
		"sh_a_1":            false,
		"hand-1":            false,
		"vault":             false,
		"v2-before-upgrade": false,
		"V_x":               false,
		"":                  false,
	} {
		app := newFakeAppliance(t)
		d := app.iscsi()
		vd, _ := NewVolumeDescFromVDS("v_clone")
		path := pool0 + "/volumes/v_clone"
		origin := ""
		if snapshot != "" {
			origin = "Pool-0/v_src@" + snapshot
		}
		app.on("GET", path, cloneObject("v_clone", origin))
		app.on("DELETE", path, noContent)
		app.on("DELETE", pool0+"/volumes/v_src/snapshots/"+snapshot, noContent)
		if err := d.DeleteVolume(app.ctx, "Pool-0", vd); err != nil {
			t.Errorf("made from %q: %s", snapshot, err.Error())
			continue
		}
		reqs := app.sent()
		want := []string{"GET " + path, "DELETE " + path}
		if deleted {
			want = append(want, "DELETE "+pool0+"/volumes/v_src/snapshots/"+snapshot)
		}
		if got := lines(reqs); !reflect.DeepEqual(got, want) {
			t.Errorf("made from %q: the requests %q, want %q", snapshot, got, want)
			continue
		}
		noForcedUmount(t, reqs)
		if deleted {
			body := reqs[2].Body
			for _, flag := range []string{"recursively_dependents", "recursively_children"} {
				if _, sent := body[flag]; sent {
					t.Errorf("made from %q: the snapshot's delete sent %s", snapshot, flag)
				}
			}
		}
	}
}

// A snapshot in a volume's form from which other volumes were made stays:
// JovianDSS refuses its delete, the volume is gone, and the call answers
// the busy error, which names the snapshot; the retry finds no volume and
// answers OK; the delete of the last of those volumes takes the snapshot.
// A snapshot that is gone already is no error; another failure of its
// delete is answered as it is. A volume that does not exist answers OK
// with no delete, and a read of the volume that fails answers its error
// and deletes nothing.
func TestISCSIDeleteVolumeKeepsASnapshotOtherVolumesWereMadeFrom(t *testing.T) {
	app := newFakeAppliance(t)
	d := app.iscsi()
	path := pool0 + "/volumes/v_one"
	snap := pool0 + "/volumes/v_src/snapshots/v_hand"
	one, _ := NewVolumeDescFromVDS("v_one")
	two, _ := NewVolumeDescFromVDS("v_two")
	app.on("GET", path, cloneObject("v_one", "Pool-0/v_src@v_hand"))
	app.on("DELETE", path, noContent)
	app.on("DELETE", snap, recorded(t, "errors", "DeleteSnapshot", "500_ZfsCmdError1000CannotDestroySnapshotHasDependentClones.json"))
	err := d.DeleteVolume(app.ctx, "Pool-0", one)
	if err == nil || err.GetCode() != jrest.RestErrorResourceBusy || !strings.Contains(err.Error(), "v_src@v_hand") {
		t.Errorf("the first of two volumes: error %v, want the busy code and the snapshot's name", err)
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + path, "DELETE " + path, "DELETE " + snap}) {
		t.Errorf("the first of two volumes: the requests %q", got)
	}
	app.on("GET", path, recorded(t, "errors", "GetVolume", "500_ZfsResourceError1ZfsResourceNotFoundInThis_3b952d.json"))
	if err := d.DeleteVolume(app.ctx, "Pool-0", one); err != nil {
		t.Errorf("the retry: %s", err.Error())
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + path}) {
		t.Errorf("the retry: the requests %q, want the read alone", got)
	}

	path2 := pool0 + "/volumes/v_two"
	app.on("GET", path2, cloneObject("v_two", "Pool-0/v_src@v_hand"))
	app.on("DELETE", path2, noContent)
	app.on("DELETE", snap, noContent)
	if err := d.DeleteVolume(app.ctx, "Pool-0", two); err != nil {
		t.Errorf("the second of two volumes: %s", err.Error())
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + path2, "DELETE " + path2, "DELETE " + snap}) {
		t.Errorf("the second of two volumes: the requests %q", got)
	}

	app.on("DELETE", snap, recorded(t, "errors", "DeleteSnapshot", "500_ZfsResourceError1ZfsResourceNotFoundInThis_8f51ec.json"))
	if err := d.DeleteVolume(app.ctx, "Pool-0", two); err != nil {
		t.Errorf("a snapshot that is gone already: %s", err.Error())
	}
	app.on("DELETE", snap, somethingNew)
	if err := d.DeleteVolume(app.ctx, "Pool-0", two); jrest.ErrCode(err) != jrest.RestErrorFailureUnknown {
		t.Errorf("a snapshot whose delete fails: error %v, want its own", err)
	}
	app.seen()

	app.on("GET", path2, somethingNew)
	if err := d.DeleteVolume(app.ctx, "Pool-0", two); jrest.ErrCode(err) != jrest.RestErrorFailureUnknown {
		t.Errorf("a read that fails: error %v, want its own", err)
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + path2}) {
		t.Errorf("a read that fails: the requests %q, want no delete", got)
	}
	app.on("GET", path2, func(fakeRequest) (int, interface{}) { return 404, nil })
	if err := d.DeleteVolume(app.ctx, "Pool-0", two); err != nil {
		t.Errorf("a volume that does not exist: %s", err.Error())
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"GET " + path2}) {
		t.Errorf("a volume that does not exist: the requests %q, want no delete", got)
	}
}

// A clone made to attach a snapshot is named se_<name>_<base32 of the
// volume's name>, shv_<sanitized name>_<base32 of the name>_<base32 of the
// volume's name>, or sj_ and a SHA-256 in upper-case hexadecimal; a name
// with one of these prefixes whose rest does not fit is no such clone, nor
// is any other name (question 50).
func TestIsAttachClone(t *testing.T) {
	b32 := jcom.JBase32FromStr
	hash := strings.Repeat("0123456789ABCDEF", 4)
	for name, want := range map[string]bool{
		"se_1_" + b32("v_a"):                             true,
		"se_snap-1_" + b32("v_a"):                        true,
		"se_s_snap_1_" + b32("v_a"):                      true,
		"shv_snap_1_" + b32("snap.1") + "_" + b32("v_a"): true,
		"sj_" + hash:                                     true,
		"se_1":                                           false,
		"se__" + b32("v_a"):                              false,
		"se_a.b_" + b32("v_a"):                           false,
		"se_1_x!":                                        false,
		"shv_snap_2_" + b32("snap.1") + "_" + b32("v_a"): false,
		"shv_" + b32("snap.1") + "_" + b32("v_a"):        false,
		"sj_" + strings.ToLower(hash):                    false,
		"sj_" + hash[:63]:                                false,
		"staging-db":                                     false,
		"s_1":                                            false,
		"sp_1":                                           false,
		"v_clone":                                        false,
		"":                                               false,
	} {
		if got := isAttachClone(name); got != want {
			t.Errorf("isAttachClone(%q) = %v, want %v", name, got, want)
		}
	}
}

// When JovianDSS refuses to delete a snapshot for its clones, the driver
// reads them and deletes those made to attach the snapshot, first, in
// every case; any other clone keeps the snapshot: a clone made by hand
// whose name starts with "s", and a volume made from the snapshot. The
// call then answers the busy error, which names them, and deletes no
// more. A snapshot whose only clones are attach clones is deleted with
// them. When the clones cannot be read, nothing is deleted (questions 50,
// 62 and 70).
func TestISCSIDeleteSnapshotJudgesClonesByTheirForm(t *testing.T) {
	vd := volumeA(t)
	sd, _ := NewSnapshotDescFromSDS(vd, "s_1")
	snap := volASnaps + "/s_1"
	attach := []string{"se_1_" + jcom.JBase32FromStr("v_a"), "shv_s_1_" + jcom.JBase32FromStr("s.1") + "_" + jcom.JBase32FromStr("v_a"),
		"sj_" + strings.Repeat("A", 64)}
	clonesOf := func(names ...string) func(fakeRequest) (int, interface{}) {
		return func(fakeRequest) (int, interface{}) {
			out := []object{}
			for _, n := range names {
				out = append(out, object{"name": n, "full_name": "Pool-0/" + n, "is_clone": true})
			}
			return 200, data(out)
		}
	}
	for _, c := range []struct {
		what   string
		clones []string
		kept   []string
	}{
		{"a clone made by hand and a volume made from the snapshot", []string{"staging-db", "v_x"}, []string{"staging-db", "v_x"}},
		{"an attach clone and a clone made by hand", []string{attach[0], "staging-db"}, []string{"staging-db"}},
		{"attach clones alone", attach, nil},
	} {
		app := newFakeAppliance(t)
		d := app.iscsi()
		deletes := 0
		app.on("DELETE", snap, func(r fakeRequest) (int, interface{}) {
			if deletes++; deletes == 1 {
				return recorded(t, "errors", "DeleteSnapshot", "500_ZfsCmdError1000CannotDestroySnapshotHasDependentClones.json")(r)
			}
			return 204, nil
		})
		app.on("GET", snap+"/clones", clonesOf(c.clones...))
		want := []string{"DELETE " + snap, "GET " + snap + "/clones"}
		for _, n := range c.clones {
			app.on("DELETE", snap+"/clones/"+n, noContent)
			if isAttachClone(n) {
				want = append(want, "DELETE "+snap+"/clones/"+n)
			}
		}
		err := d.DeleteSnapshot(app.ctx, "Pool-0", vd, sd)
		if len(c.kept) == 0 {
			want = append(want, "DELETE "+snap)
			if err != nil {
				t.Errorf("%s: %s", c.what, err.Error())
			}
		} else {
			if jrest.ErrCode(err) != jrest.RestErrorResourceBusy {
				t.Errorf("%s: error %v, want the busy code", c.what, err)
			} else {
				for _, n := range c.kept {
					if !strings.Contains(err.Error(), n) {
						t.Errorf("%s: the error %q does not name %s", c.what, err.Error(), n)
					}
				}
			}
		}
		reqs := app.sent()
		if got := lines(reqs); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the requests %q, want %q", c.what, got, want)
		}
		noForcedUmount(t, reqs)
	}

	app := newFakeAppliance(t)
	app.on("DELETE", snap, snapshotHasClones)
	app.on("GET", snap+"/clones", recorded(t, "errors", "GetVolumeSnapshotClones", "500_ZfsResourceError1ZfsResourceNotFoundInThis_597b56.json"))
	if err := app.iscsi().DeleteSnapshot(app.ctx, "Pool-0", vd, sd); jrest.ErrCode(err) != jrest.RestErrorResourceDNEPool {
		t.Errorf("clones that cannot be read: error %v", err)
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"DELETE " + snap, "GET " + snap + "/clones"}) {
		t.Errorf("clones that cannot be read: the requests %q, want no delete", got)
	}
}
