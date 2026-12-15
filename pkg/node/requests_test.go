/*
Copyright (c) 2026 Open-E, Inc.
All Rights Reserved.

Licensed under the Apache License, Version 2.0 (the "License"); you may
not use this file except in compliance with the License. You may obtain
a copy of the License at

     http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
License for the specific language governing permissions and limitations
under the License.
*/

package node

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The tests of impl_plugin_node_requests_checked_before_any_action and of
// impl_plugin_node_expand_unimplemented_and_capabilities_listed (stage 5).
// The stage's refusals of a capability are in stagemount_test.go
// (TestStageRefusesACapabilityItDoesNotSupport), and the publish's checks
// of stage 1 in publish_test.go.

// unstageWith sends NodeUnstageVolume of volume id at path in the call of
// ctx.
func unstageWith(ctx context.Context, np *NodePlugin, id, path string) error {
	_, err := np.NodeUnstageVolume(ctx, &csi.NodeUnstageVolumeRequest{VolumeId: id, StagingTargetPath: path})
	return err
}

// unpublishWith sends NodeUnpublishVolume of volume id at target in the
// call of ctx.
func unpublishWith(ctx context.Context, np *NodePlugin, id, target string) error {
	_, err := np.NodeUnpublishVolume(ctx, &csi.NodeUnpublishVolumeRequest{VolumeId: id, TargetPath: target})
	return err
}

// call is the context of a call with a deadline that no test reaches.
func call(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// NodeStageVolume and NodeUnstageVolume without their volume ID or their
// staging path answer InvalidArgument before any command, and the stage
// makes no directory; an unstage that lacks either leaves the mount of a
// staged volume (Testing step 8).
func TestStageAndUnstageCheckTheirRequestFirst(t *testing.T) {
	for _, c := range []struct {
		what string
		edit func(r *csi.NodeStageVolumeRequest)
	}{
		{"no volume ID", func(r *csi.NodeStageVolumeRequest) { r.VolumeId = "" }},
		{"no staging path", func(r *csi.NodeStageVolumeRequest) { r.StagingTargetPath = "" }},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		req := stageRequest(volumeID, path, addrA)
		c.edit(req)
		wantCode(t, "a stage with "+c.what, stage(t, np, req), codes.InvalidArgument)
		absentPath(t, "a stage with "+c.what, path)
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("a stage with %s ran %v", c.what, got)
		}
	}

	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	stagedVolume(t, h, path, "rw,relatime", "rw")
	before := h.mountsAt(path)
	for _, c := range []struct {
		what     string
		id, path string
	}{
		{"no volume ID", "", path},
		{"no staging path", volumeID, ""},
	} {
		wantCode(t, "an unstage with "+c.what, unstageWith(call(t), np, c.id, c.path), codes.InvalidArgument)
	}
	if got := h.run.ran(); len(got) != 0 {
		t.Errorf("the unstages ran %v", got)
	}
	if got := h.mountsAt(path); !reflect.DeepEqual(got, before) {
		t.Errorf("the mounts %+v, were %+v", got, before)
	}
	wantKept(t, "the unstages", h, targetOf(volumeID), portals(addrA), portals(addrA))
}

// absentPath fails the test when path exists.
func absentPath(t *testing.T, what, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s: %s is there (%v)", what, path, err)
	}
}

// NodePublishVolume answers InvalidArgument to a capability without its
// access type or its access mode, the mode UNKNOWN among them, also when
// the staging path is missing as well (question 114); and FailedPrecondition
// to a block capability and to an access mode of several nodes, with the
// reason, whether the staging path is there or not (Testing steps 5 and 9,
// question 84); and FailedPrecondition to a capability that passes and no
// staging path ("Staging target path not set"). None makes the target path
// or runs a command, though the volume is staged. A capability that names
// ext3, xfs, btrfs or no type passes, and its bind is made: the type is the
// stage's to check (Testing step 5, question 169).
func TestPublishChecksItsCapability(t *testing.T) {
	block := &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: writer},
	}
	noType := &csi.VolumeCapability{AccessMode: &csi.VolumeCapability_AccessMode{Mode: writer}}
	noMode := &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "ext4"}}}
	unknown := capability("ext4", csi.VolumeCapability_AccessMode_UNKNOWN)
	for _, c := range []struct {
		what      string
		vc        *csi.VolumeCapability
		noStaging bool
		code      codes.Code
		parts     []string
	}{
		{"no access type", noType, false, codes.InvalidArgument, []string{"access type"}},
		{"no access mode", noMode, false, codes.InvalidArgument, []string{"access mode"}},
		{"the mode UNKNOWN", unknown, false, codes.InvalidArgument, []string{"access mode"}},
		{"no access type and no staging path", noType, true, codes.InvalidArgument, []string{"access type"}},
		{"no access mode and no staging path", noMode, true, codes.InvalidArgument, []string{"access mode"}},
		{"block", block, false, codes.FailedPrecondition, []string{"block"}},
		{"block and no staging path", block, true, codes.FailedPrecondition, []string{"block"}},
		{"no staging path", capability("ext4", writer), true, codes.FailedPrecondition, []string{"Staging target path not set"}},
		{"a multi-node writer", capability("ext4", csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER), false,
			codes.FailedPrecondition, []string{"MULTI_NODE_MULTI_WRITER"}},
		{"a multi-node single writer", capability("ext4", csi.VolumeCapability_AccessMode_MULTI_NODE_SINGLE_WRITER), false,
			codes.FailedPrecondition, []string{"MULTI_NODE_SINGLE_WRITER"}},
		{"a multi-node reader", capability("", csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY), false,
			codes.FailedPrecondition, []string{"MULTI_NODE_READER_ONLY"}},
		{"ext3", capability("ext3", writer), false, codes.OK, nil},
		{"xfs", capability("xfs", writer), false, codes.OK, nil},
		{"btrfs", capability("btrfs", writer), false, codes.OK, nil},
		{"no type", capability("", writer), false, codes.OK, nil},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		staging := filepath.Join(dir, "globalmount")
		target := filepath.Join(dir, "mount")
		stagedVolume(t, h, staging, "rw,relatime", "rw")
		req := publishRequest(staging, target)
		req.VolumeCapability = c.vc
		if c.noStaging {
			req.StagingTargetPath = ""
		}
		err := publish(t, np, req)
		if _, ok := status.FromError(err); !ok {
			t.Errorf("%s: an error without a status: %v", c.what, err)
		}
		wantCode(t, c.what, err, c.code, c.parts...)
		if c.code == codes.OK {
			if binds := h.mountsAt(target); len(binds) != 1 || binds[0].Major != h.mountsAt(staging)[0].Major {
				t.Errorf("%s: the target path holds %+v", c.what, binds)
			}
			continue
		}
		absent(t, c.what, target)
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("%s: the publish ran %v", c.what, got)
		}
	}
}

// NodeUnpublishVolume without its volume ID or its target path answers
// InvalidArgument before any command, and the bind at the target path
// stays.
func TestUnpublishChecksItsRequestFirst(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	dir := t.TempDir()
	staging := filepath.Join(dir, "globalmount")
	target := filepath.Join(dir, "mount")
	stagedVolume(t, h, staging, "rw,relatime", "rw")
	if err := publish(t, np, publishRequest(staging, target)); err != nil {
		t.Fatalf("the publish: %v", err)
	}
	h.run.forget()
	before := h.mountsAt(target)
	for _, c := range []struct {
		what       string
		id, target string
	}{
		{"no volume ID", "", target},
		{"no target path", volumeID, ""},
	} {
		wantCode(t, c.what, unpublishWith(call(t), np, c.id, c.target), codes.InvalidArgument)
	}
	if got := h.run.ran(); len(got) != 0 {
		t.Errorf("the unpublishes ran %v", got)
	}
	if got := h.mountsAt(target); !reflect.DeepEqual(got, before) {
		t.Errorf("the target path holds %+v, held %+v", got, before)
	}
}

// NodeExpandVolume answers Unimplemented and no capacity, and so does
// NodeGetVolumeStats, whose message names the call and GET_VOLUME_STATS
// (question 130). NodeGetCapabilities lists STAGE_UNSTAGE_VOLUME alone:
// neither EXPAND_VOLUME nor UNKNOWN, so no CO is told that a file system
// grew.
func TestNodeExpandUnimplementedAndCapabilitiesListed(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	resp, err := np.NodeExpandVolume(call(t), &csi.NodeExpandVolumeRequest{VolumeId: volumeID,
		VolumePath: t.TempDir(), CapacityRange: &csi.CapacityRange{RequiredBytes: 2 << 30}})
	wantCode(t, "NodeExpandVolume", err, codes.Unimplemented)
	if resp != nil {
		t.Errorf("NodeExpandVolume answered %+v", resp)
	}
	stats, err := np.NodeGetVolumeStats(call(t), &csi.NodeGetVolumeStatsRequest{VolumeId: volumeID, VolumePath: t.TempDir()})
	wantCode(t, "NodeGetVolumeStats", err, codes.Unimplemented, "NodeGetVolumeStats", "GET_VOLUME_STATS")
	if stats != nil {
		t.Errorf("NodeGetVolumeStats answered %+v", stats)
	}

	caps, err := np.NodeGetCapabilities(call(t), &csi.NodeGetCapabilitiesRequest{})
	if err != nil {
		t.Fatalf("NodeGetCapabilities: %v", err)
	}
	var got []csi.NodeServiceCapability_RPC_Type
	for _, c := range caps.GetCapabilities() {
		got = append(got, c.GetRpc().GetType())
	}
	if want := []csi.NodeServiceCapability_RPC_Type{csi.NodeServiceCapability_RPC_STAGE_UNSTAGE_VOLUME}; !reflect.DeepEqual(got, want) {
		t.Errorf("NodeGetCapabilities lists %v, want %v", got, want)
	}
	if got := h.run.ran(); len(got) != 0 {
		t.Errorf("the calls ran %v", got)
	}
}
