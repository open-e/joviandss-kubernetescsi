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
	"slices"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
)

// The tests of impl_plugin_node_publish_checks_before_it_makes_the_target_path
// (stage 1), on the publish as stage 5 left it.

// publishRequest is a NodePublishVolume of the volume from its staging path
// to its target path.
func publishRequest(staging, target string) *csi.NodePublishVolumeRequest {
	return &csi.NodePublishVolumeRequest{
		VolumeId:          volumeID,
		StagingTargetPath: staging,
		TargetPath:        target,
		VolumeCapability:  capability("ext4", csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER),
	}
}

func publish(t *testing.T, np *NodePlugin, req *csi.NodePublishVolumeRequest) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := np.NodePublishVolume(ctx, req)
	return err
}

// absent fails the test when path exists.
func absent(t *testing.T, what, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s: the target path %s is there (%v)", what, path, err)
	}
}

// A publish without its volume ID, its target path or its capability
// answers InvalidArgument, the capability before the staging path, since
// csi-sanity sends a publish without both; one that has the three and no
// staging path answers FailedPrecondition. None makes the target path or
// runs a command.
func TestPublishChecksItsRequestBeforeTheTargetPath(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	dir := t.TempDir()
	staging := filepath.Join(dir, "globalmount")
	target := filepath.Join(dir, "mount")
	for _, c := range []struct {
		what string
		edit func(r *csi.NodePublishVolumeRequest)
		code codes.Code
	}{
		{"no volume ID", func(r *csi.NodePublishVolumeRequest) { r.VolumeId = "" }, codes.InvalidArgument},
		{"no target path", func(r *csi.NodePublishVolumeRequest) { r.TargetPath = "" }, codes.InvalidArgument},
		{"no capability", func(r *csi.NodePublishVolumeRequest) { r.VolumeCapability = nil }, codes.InvalidArgument},
		{"no capability and no staging path", func(r *csi.NodePublishVolumeRequest) {
			r.VolumeCapability, r.StagingTargetPath = nil, ""
		}, codes.InvalidArgument},
		{"no staging path", func(r *csi.NodePublishVolumeRequest) { r.StagingTargetPath = "" }, codes.FailedPrecondition},
	} {
		req := publishRequest(staging, target)
		c.edit(req)
		wantCode(t, c.what, publish(t, np, req), c.code)
		absent(t, c.what, target)
	}
	if got := h.run.ran(); len(got) != 0 {
		t.Errorf("commands ran: %v", got)
	}
}

// A publish that fails once it made its target path leaves no directory:
// with nothing staged, which answers FailedPrecondition and binds nothing,
// and with a bind that fails, which answers Internal. From stage 5 on the
// cleanup of a failed bind removes the target path whoever made it
// (question 123), a path that the kubelet made among them.
func TestFailedPublishLeavesNoTargetPath(t *testing.T) {
	// nothing staged
	h := newFakeHost(t)
	np := h.plugin()
	dir := t.TempDir()
	staging := filepath.Join(dir, "globalmount")
	target := filepath.Join(dir, "mount")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "nothing staged", publish(t, np, publishRequest(staging, target)), codes.FailedPrecondition, staging)
	absent(t, "nothing staged", target)
	if got := h.run.ranOf("mount"); len(got) != 0 {
		t.Errorf("nothing staged: the publish ran %q", got)
	}

	// a bind that fails, at a target path that the call makes and at one
	// that is there before the call
	for _, made := range []bool{false, true} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		staging := filepath.Join(dir, "globalmount")
		target := filepath.Join(dir, "mount")
		stagedVolume(t, h, staging, "rw,relatime", "rw")
		if made {
			if err := os.Mkdir(target, 0o750); err != nil {
				t.Fatal(err)
			}
		}
		h.intercept = func(c fakeCall) (fakeReply, bool) {
			return fakeReply{Out: "mount: " + target + ": permission denied.\n", Exit: 32},
				c.Name == "mount" && slices.Contains(c.Args, "bind")
		}
		wantCode(t, "a failed bind", publish(t, np, publishRequest(staging, target)), codes.Internal, "permission denied")
		absent(t, "a failed bind", target)
		if at := h.mountsAt(target); len(at) != 0 {
			t.Errorf("a failed bind: the target path holds %+v", at)
		}
	}
}

// A publish that passes its checks makes the target path and binds the
// staging mount there.
func TestPublishBindsTheStagingMount(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	dir := t.TempDir()
	staging := filepath.Join(dir, "globalmount")
	target := filepath.Join(dir, "mount")
	stagedVolume(t, h, staging, "rw,relatime", "rw")

	if err := publish(t, np, publishRequest(staging, target)); err != nil {
		t.Fatalf("the publish: %v", err)
	}
	binds, staged := h.mountsAt(target), h.mountsAt(staging)
	if len(binds) != 1 || binds[0].Major != staged[0].Major || binds[0].Minor != staged[0].Minor {
		t.Errorf("the target path holds %+v, the staging path %+v", binds, staged)
	}
}
