package controller

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// ListSnapshots by an ID answers the snapshot that the search finds, with
// both IDs the names of its entry, or an empty list: for a snapshot whose
// name ends in a space, which no list holds; for a snapshot on a volume
// whose name has 129 bytes, which has no source volume ID; for a snapshot
// of another volume than the source the request names. A search that
// fails answers Internal with its cause. A request with an ID reads no
// starting_token, so one that is not valid answers OK there (Testing step
// 2; questions 35, 140, 142 and 145).
func TestListSnapshotsByID(t *testing.T) {
	shortPause(t)
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	long := strings.Repeat("v", 129)
	app.snapshots = []object{
		snapshotEntry("v_a", "daily ", 4),
		snapshotEntry("v_a", "s_1", 4),
		snapshotEntry(long, "s_2", 4),
		snapshotEntry("by-hand", "hand-1", 4),
	}
	for _, c := range []struct {
		what, id, source string
		want             string // the source volume ID answered, "" for an empty list
	}{
		{"a name that ends in a space", "daily ", "", ""},
		{"a name that ends in a space, of its volume", "daily ", "v_a", ""},
		{"a short name on a volume of 129 bytes", "s_2", "", ""},
		{"a snapshot of the plugin", "s_1", "", "v_a"},
		{"a snapshot of the plugin, of its volume", "s_1", "v_a", "v_a"},
		{"a snapshot of the plugin, of another volume", "s_1", "v_b", ""},
		{"a snapshot made by hand", "hand-1", "", "by-hand"},
	} {
		rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: c.id, SourceVolumeId: c.source})
		if err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		if got := app.sent(); !reflect.DeepEqual(got, []string{searchFor(c.id)}) {
			t.Errorf("%s sent %q, want one search", c.what, got)
		}
		switch {
		case c.want == "" && len(rsp.Entries) != 0:
			t.Errorf("%s: %v, want an empty list", c.what, rsp.Entries)
		case c.want != "" && (len(rsp.Entries) != 1 || rsp.Entries[0].Snapshot.SnapshotId != c.id ||
			rsp.Entries[0].Snapshot.SourceVolumeId != c.want || !rsp.Entries[0].Snapshot.ReadyToUse):
			t.Errorf("%s: %v, want %s of %s", c.what, rsp.Entries, c.id, c.want)
		}
	}

	// a starting token that is not valid, beside the ID
	for _, ts := range foreignTokens {
		rsp, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: "s_1", StartingToken: ts})
		if err != nil || len(rsp.Entries) != 1 {
			t.Errorf("the starting_token %q beside an ID: %v, error %v", ts, rsp, err)
		}
		app.sent()
	}

	// a search that fails
	app.on("GET", "/snapshots", recorded(t, "errors", "GetSnapshotsEntries", "404_ItemNotFoundErrorPoolNotFound.json"))
	_, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: "s_1"})
	wantCode(t, "ListSnapshots by ID, a search that fails", err, codes.Internal)
	if err != nil && !strings.Contains(err.Error(), "Pool does not exist") {
		t.Errorf("a search that fails: %q has not its cause", err.Error())
	}
}

// ListVolumes reports the source of a listed volume from its origin: a
// clone, whose origin is its own intermediate snapshot, its own name or
// the hash form of its CSI name, as made from the source volume; a volume
// made from a snapshot whose name the plugin reads as a snapshot's, as
// made from that snapshot, whose ID is its name. Any other origin gives no
// source: a snapshot made by hand, the intermediate snapshot of another
// clone, an origin volume whose name the plugin does not read, a name of
// more than 128 bytes, an origin that does not read. No volume is
// reported as made from itself, both builds read the origin alike, and no
// entry makes the call fail (Testing step 4; questions 59 and 90).
func TestListVolumesReportsTheSource(t *testing.T) {
	long := strings.Repeat("b", 126)
	ofVolume := func(id string) *csi.VolumeContentSource {
		return &csi.VolumeContentSource{Type: &csi.VolumeContentSource_Volume{Volume: &csi.VolumeContentSource_VolumeSource{VolumeId: id}}}
	}
	ofSnapshot := func(id string) *csi.VolumeContentSource {
		return &csi.VolumeContentSource{Type: &csi.VolumeContentSource_Snapshot{Snapshot: &csi.VolumeContentSource_SnapshotSource{SnapshotId: id}}}
	}
	sh := "sh_snap_1_" + jcom.JBase32FromStr("snap.1")
	cases := []struct {
		name   string
		origin interface{} // a string, or nil for null
		want   *csi.VolumeContentSource
	}{
		{"v_clone", "Pool-0/v_src@v_clone", ofVolume("v_src")},
		{"v_" + long, "Pool-0/v_src@" + hashOf("v", long), ofVolume("v_src")},
		{"v_from-snap", "Pool-0/v_src@s_1", ofSnapshot("s_1")},
		{"v_from-sh", "Pool-0/v_src@" + sh, ofSnapshot(sh)},
		{"v_from-sx", "Pool-0/v_src@" + hashOf("s", dotted), ofSnapshot(hashOf("s", dotted))},
		{"v_from-hand", "Pool-0/v_src@hand-1", nil},
		{"v_from-other", "Pool-0/v_src@v_other", nil},
		{"v_from-hand-volume", "Pool-0/hand-vol@s_1", nil},
		{"v_from-long-volume", "Pool-0/v_" + strings.Repeat("c", 127) + "@s_1", nil},
		{"v_from-long-snapshot", "Pool-0/v_src@s_" + strings.Repeat("d", 127), nil},
		{"v_malformed", "v_src@s_1", nil},
		{"v_two-ats", "Pool-0/v_src@s_1@s_2", nil},
		{"v_empty", "", nil},
		{"v_null", nil, nil},
		{"v_plain", "Pool-0/v_src@", nil},
	}
	for _, build := range []jcom.StorageAccessProtocolType{jcom.ISCSI, jcom.NFS} {
		cp, d := listController()
		var zvols []jrest.ResourceVolume
		var nas []jrest.ResourceNASVolume
		for _, c := range cases {
			var origin *string
			if s, ok := c.origin.(string); ok {
				origin = &s
			}
			zvols = append(zvols, jrest.ResourceVolume{Name: c.name, Origin: origin})
			nas = append(nas, jrest.ResourceNASVolume{Name: c.name, Origin: origin})
		}
		d.entries = zvols
		if build == jcom.NFS {
			d.entries = nas
		}
		rsp, err := cp.ListVolumes(context.Background(), &csi.ListVolumesRequest{})
		if err != nil || len(rsp.Entries) != len(cases) {
			t.Fatalf("%s: %v, error %v", build, rsp, err)
		}
		for i, c := range cases {
			v := rsp.Entries[i].Volume
			if v.VolumeId != c.name || !reflect.DeepEqual(v.ContentSource, c.want) {
				t.Errorf("%s: %s of origin %v reported as %s from %v, want %v", build, c.name, c.origin, v.VolumeId, v.ContentSource, c.want)
			}
			if src := v.ContentSource.GetVolume(); src != nil && src.VolumeId == v.VolumeId {
				t.Errorf("%s: %s reported as made from itself", build, c.name)
			}
		}
	}
}
