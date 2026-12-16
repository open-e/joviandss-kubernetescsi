package controller

import (
	"reflect"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// A clone between two volumes whose names have 128 characters answers OK:
// the full name of its intermediate snapshot under the clone's name would
// pass the 255 characters that JovianDSS takes, so the snapshot takes the
// hash form of the clone's CSI name. A repeat of the call answers OK with
// the clone, and ListVolumes reports the clone with its source volume (from
// stage 4 on, impl_plugin_ctrl_list_volumes_source). A clone of short
// names keeps the clone's name for that snapshot. (Testing step 20;
// question 90.)
func TestCloneOfTwoLongNames(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	source := "v_" + strings.Repeat("a", 126)
	cloneName := strings.Repeat("b", 126)
	clone := "v_" + cloneName
	isn := hashOf("v", cloneName)

	made := false
	app.on("GET", "/volumes/"+clone, func(applianceRequest) (int, interface{}) {
		if !made {
			return 404, nil
		}
		return 200, data(volumeEntry(clone, "Pool-0/"+source+"@"+isn))
	})
	app.on("GET", "/volumes/"+source, volumeRead(volumeEntry(source, "")))
	app.on("POST", "/volumes/"+source+"/snapshots", func(r applianceRequest) (int, interface{}) {
		if r.Body["snapshot_name"] != isn {
			t.Errorf("the intermediate snapshot is made as %v, want %s", r.Body["snapshot_name"], isn)
		}
		return 201, nil
	})
	app.on("POST", "/volumes/"+source+"/clone", func(r applianceRequest) (int, interface{}) {
		if r.Body["snapshot"] != isn || r.Body["name"] != clone {
			t.Errorf("the clone: %v, want %s from %s", r.Body, clone, isn)
		}
		made = true
		return 201, nil
	})
	req := &csi.CreateVolumeRequest{Name: cloneName, VolumeCapabilities: caps(), VolumeContentSource: fromVolume(source)}
	rsp, err := cp.CreateVolume(bg, req)
	if err != nil || rsp.Volume.VolumeId != clone || rsp.Volume.GetContentSource().GetVolume().GetVolumeId() != source {
		t.Fatalf("the clone of two names of 128 characters: %v, error %v", rsp, err)
	}
	want := []string{"GET " + api + "/volumes/" + clone, "GET " + api + "/volumes/" + source,
		"POST " + api + "/volumes/" + source + "/snapshots", "POST " + api + "/volumes/" + source + "/clone",
		"GET " + api + "/volumes/" + clone}
	if got := app.sent(); !reflect.DeepEqual(got, want) {
		t.Errorf("the clone sent %q, want %q", got, want)
	}

	if rsp, err := cp.CreateVolume(bg, req); err != nil || rsp.Volume.VolumeId != clone {
		t.Errorf("the repeat of the clone: %v, error %v", rsp, err)
	}
	if got := app.sent(); !reflect.DeepEqual(got, want[:1]) {
		t.Errorf("the repeat of the clone sent %q, want only the read of the clone", got)
	}

	app.on("GET", "/volumes", pages(func() []object {
		return []object{volumeEntry(source, ""), volumeEntry(clone, "Pool-0/"+source+"@"+isn)}
	}))
	lrsp, err := cp.ListVolumes(bg, &csi.ListVolumesRequest{})
	if err != nil || len(lrsp.Entries) != 2 {
		t.Fatalf("ListVolumes: %v, error %v", lrsp, err)
	}
	for _, e := range lrsp.Entries {
		got := e.Volume.GetContentSource().GetVolume().GetVolumeId()
		if e.Volume.VolumeId == clone && got != source {
			t.Errorf("ListVolumes reports the clone with the source %q, want %s", got, source)
		}
	}
	app.sent()

	// short names: the snapshot takes the clone's name
	made = false
	app.on("GET", "/volumes/v_clone-1", func(applianceRequest) (int, interface{}) {
		if !made {
			return 404, nil
		}
		return 200, data(volumeEntry("v_clone-1", "Pool-0/v_src@v_clone-1"))
	})
	app.on("GET", "/volumes/v_src", volumeRead(volumeEntry("v_src", "")))
	app.on("POST", "/volumes/v_src/snapshots", func(r applianceRequest) (int, interface{}) {
		if r.Body["snapshot_name"] != "v_clone-1" {
			t.Errorf("the intermediate snapshot of short names is made as %v", r.Body["snapshot_name"])
		}
		return 201, nil
	})
	app.on("POST", "/volumes/v_src/clone", func(r applianceRequest) (int, interface{}) {
		made = r.Body["snapshot"] == "v_clone-1"
		return 201, nil
	})
	if _, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "clone-1", VolumeCapabilities: caps(), VolumeContentSource: fromVolume("v_src")}); err != nil || !made {
		t.Errorf("the clone of short names: error %v, made from the clone's name: %t", err, made)
	}
}
