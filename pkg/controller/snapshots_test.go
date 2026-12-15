package controller

import (
	"context"
	"reflect"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"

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
