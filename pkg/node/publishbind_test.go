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
	"strings"
	"syscall"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The tests of impl_plugin_node_publish_and_unpublish_check_mounts_and_clean_up
// (stage 5): the checks of the target path and of the staging path, the
// bind of the staged mount whatever file system it holds (question 169),
// the repeated publish, which has to find a bind of the staging mount as a
// whole, read-only as asked (questions 78 and 173), the cleanup of a failed
// bind (question 123), and the unpublish, which unmounts what is at its
// target path and removes the path (question 181).

// publishOf is a NodePublishVolume of volume id from its staging path to
// target, with the capability and the readonly flag given.
func publishOf(id, staging, target string, vc *csi.VolumeCapability, readonly bool) *csi.NodePublishVolumeRequest {
	return &csi.NodePublishVolumeRequest{VolumeId: id, StagingTargetPath: staging, TargetPath: target,
		VolumeCapability: vc, Readonly: readonly}
}

// failedCheck makes the mounter's check of path fail with errno, and
// leaves the check of any other path to the table.
func failedCheck(h *fakeHost, path string, errno syscall.Errno) {
	h.mountCheck = func(p string) (bool, error, bool) {
		if filepath.Clean(p) != filepath.Clean(path) {
			return false, nil, false
		}
		return false, &os.PathError{Op: "stat", Path: p, Err: errno}, true
	}
}

// wantStatus fails the test when err is not nil and has no gRPC status.
func wantStatus(t *testing.T, what string, err error) {
	t.Helper()
	if _, ok := status.FromError(err); !ok {
		t.Errorf("%s: an error without a gRPC status: %v", what, err)
	}
}

// wantBindOf fails the test unless target holds one mount, a bind of the
// mount at staging as a whole, read-only as ro says.
func wantBindOf(t *testing.T, what string, h *fakeHost, staging, target string, ro bool) {
	t.Helper()
	binds, staged := h.mountsAt(target), h.mountsAt(staging)
	if len(binds) != 1 || len(staged) == 0 {
		t.Errorf("%s: the target path holds %+v, the staging path %+v", what, binds, staged)
		return
	}
	b, s := binds[0], staged[0]
	if b.Major != s.Major || b.Minor != s.Minor || b.Root != s.Root || b.FsType != s.FsType {
		t.Errorf("%s: the target path holds %+v, a bind of %+v", what, b, s)
	}
	if got := strings.HasPrefix(b.Opts, "ro,") || b.Super == "ro"; got != ro {
		t.Errorf("%s: the bind is read-only %t, want %t: %+v", what, got, ro, b)
	}
}

// NodePublishVolume binds the mount that the stage made, whatever file
// system it holds and whatever type the request names: ext3 under a
// capability of ext3, which an earlier release staged (the regression
// bullet of question 169), XFS under xfs or no type, ext3 under ext4, and
// btrfs, of device number 0, under no type. A publish sent again answers
// OK and runs nothing; the unpublish and the unstage then clean up both
// mounts, and the node logs out (Testing steps 4 and 5).
func TestPublishBindsTheStagedMountOfAnyFileSystem(t *testing.T) {
	for _, c := range []struct{ staged, named string }{
		{"ext3", "ext3"}, {"xfs", "xfs"}, {"xfs", ""}, {"ext3", "ext4"}, {"btrfs", ""},
	} {
		what := c.staged + " under a capability of " + map[string]string{"": "no type"}[c.named] + c.named
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		staging, target := filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")
		mountedDisk(t, h, staging, addrA, targetOf(volumeID), c.staged)
		req := publishOf(volumeID, staging, target, capability(c.named, writer), false)

		if err := publish(t, np, req); err != nil {
			t.Errorf("%s: the publish: %v", what, err)
			continue
		}
		wantBindOf(t, what, h, staging, target, false)
		h.run.forget()
		if err := publish(t, np, req); err != nil {
			t.Errorf("%s: the publish sent again: %v", what, err)
		}
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("%s: the publish sent again ran %v", what, got)
		}
		if err := unpublishWith(call(t), np, volumeID, target); err != nil {
			t.Errorf("%s: the unpublish: %v", what, err)
		}
		absent(t, what, target)
		if err := unstageWith(call(t), np, volumeID, staging); err != nil {
			t.Errorf("%s: the unstage: %v", what, err)
		}
		if at := h.mountsAt(staging); len(at) != 0 {
			t.Errorf("%s: the staging path holds %+v", what, at)
		}
		wantNoneOf(t, what, h, targetOf(volumeID))
	}
}

// A check of the target path or of the staging path that fails for a
// reason other than a missing path answers Internal, binds nothing and
// leaves no target path; a staging path that does not exist answers
// FailedPrecondition, as one that is no mount does (Testing step 24). The
// publish does not look at the state of the staging mount: a corrupted
// one, and one whose file system turned read-only by itself, are bound as
// they are (question 112).
func TestPublishChecksTheTargetAndTheStagingPath(t *testing.T) {
	for _, c := range []struct {
		what  string
		edit  func(h *fakeHost, staging, target string)
		code  codes.Code
		parts []string
	}{
		{"the check of the target path fails", func(h *fakeHost, staging, target string) {
			failedCheck(h, target, syscall.EPERM)
		}, codes.Internal, []string{"target path", "operation not permitted"}},
		{"the check of the staging path fails", func(h *fakeHost, staging, target string) {
			failedCheck(h, staging, syscall.EPERM)
		}, codes.Internal, []string{"staging path", "operation not permitted"}},
		{"no staging path", func(h *fakeHost, staging, target string) {
			h.unmountFrom(&h.node, h.node.at(staging)[0])
			if err := os.Remove(staging); err != nil {
				h.t.Fatal(err)
			}
		}, codes.FailedPrecondition, []string{"not a mount"}},
		{"a corrupted staging mount", func(h *fakeHost, staging, target string) {
			failedCheck(h, staging, syscall.ENOTCONN)
		}, codes.OK, nil},
		{"a staging mount turned read-only", func(h *fakeHost, staging, target string) {
			h.mu.Lock()
			h.node.at(staging)[0].Super = "ro"
			h.writeTables()
			h.mu.Unlock()
		}, codes.OK, nil},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		staging, target := filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")
		stagedVolume(t, h, staging, "rw,relatime", "rw")
		c.edit(h, staging, target)
		err := publish(t, np, publishRequest(staging, target))
		wantStatus(t, c.what, err)
		wantCode(t, c.what, err, c.code, c.parts...)
		if c.code == codes.OK {
			h.mountCheck = nil
			wantBindOf(t, c.what, h, staging, target, strings.Contains(c.what, "read-only"))
			continue
		}
		absent(t, c.what, target)
		if got := h.run.ranOf("mount"); len(got) != 0 {
			t.Errorf("%s: the publish ran %q", c.what, got)
		}
	}
}

// A publish whose target path is a mount already answers OK only when the
// mount is a bind of the volume's staging mount as a whole, read-only as
// the request asks, by its readonly flag, the reader-only mode or the
// mount flag ro, or by the file system of the bind; otherwise
// AlreadyExists, and the mount stays: another readonly setting, a bind of
// another volume's staging mount (Testing step 28), a bind of a directory
// inside the staging mount. A btrfs bind, of device number 0, answers OK.
// With no mount at the staging path, nothing shows whose the bind is:
// FailedPrecondition. A target path that the check calls a mount, and the
// node's table does not list, answers Internal. Paths with a space are
// read decoded. None runs a command, and the target path keeps its mounts
// (questions 78, 169 and 173, and their regression bullet).
func TestRepeatedPublishChecksTheBind(t *testing.T) {
	type paths struct{ staging, target string }
	for _, c := range []struct {
		what   string
		fs     string                        // the staged file system
		first  *csi.NodePublishVolumeRequest // the first publish, nil for none
		setup  func(h *fakeHost, np *NodePlugin, p paths)
		second func(p paths) *csi.NodePublishVolumeRequest
		code   codes.Code
	}{
		{what: "the same writable publish", first: publishOf(volumeID, "", "", capability("ext4", writer), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
			}, code: codes.OK},
		{what: "the same readonly publish", first: publishOf(volumeID, "", "", capability("ext4", writer), true),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), true)
			}, code: codes.OK},
		{what: "writable, then readonly", first: publishOf(volumeID, "", "", capability("ext4", writer), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), true)
			}, code: codes.AlreadyExists},
		{what: "readonly, then writable", first: publishOf(volumeID, "", "", capability("ext4", writer), true),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
			}, code: codes.AlreadyExists},
		{what: "writable, then the reader-only mode", first: publishOf(volumeID, "", "", capability("ext4", writer), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", reader), false)
			}, code: codes.AlreadyExists},
		{what: "writable, then the flag ro", first: publishOf(volumeID, "", "", capability("ext4", writer), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer, "ro,noatime"), false)
			}, code: codes.AlreadyExists},
		{what: "the flag ro, then readonly", first: publishOf(volumeID, "", "", capability("ext4", writer, "noatime,ro"), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), true)
			}, code: codes.OK},
		{what: "the reader-only mode twice", first: publishOf(volumeID, "", "", capability("ext4", reader), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", reader, "rw"), false)
			}, code: codes.OK},
		{what: "a bind read-only by its file system, readonly", setup: func(h *fakeHost, np *NodePlugin, p paths) {
			readOnlyBind(h, p.staging, p.target)
		}, second: func(p paths) *csi.NodePublishVolumeRequest {
			return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), true)
		}, code: codes.OK},
		{what: "a bind read-only by its file system, writable", setup: func(h *fakeHost, np *NodePlugin, p paths) {
			readOnlyBind(h, p.staging, p.target)
		}, second: func(p paths) *csi.NodePublishVolumeRequest {
			return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
		}, code: codes.AlreadyExists},
		{what: "another volume's publish to the target path", first: publishOf(volumeID, "", "", capability("ext4", writer), false),
			setup: func(h *fakeHost, np *NodePlugin, p paths) {
				mountedDisk(h.t, h, p.staging+"-B", addrB, targetOf(otherID), "ext4")
			}, second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(otherID, p.staging+"-B", p.target, capability("ext4", writer), false)
			}, code: codes.AlreadyExists},
		{what: "a bind of another volume's staging mount", setup: func(h *fakeHost, np *NodePlugin, p paths) {
			mountedDisk(h.t, h, p.staging+"-B", addrB, targetOf(otherID), "ext4")
			if err := publish(h.t, np, publishOf(otherID, p.staging+"-B", p.target, capability("ext4", writer), false)); err != nil {
				h.t.Fatalf("the publish of B: %v", err)
			}
		}, second: func(p paths) *csi.NodePublishVolumeRequest {
			return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
		}, code: codes.AlreadyExists},
		{what: "a bind of a directory inside the staging mount", setup: func(h *fakeHost, np *NodePlugin, p paths) {
			if err := os.MkdirAll(p.target, 0o750); err != nil {
				h.t.Fatal(err)
			}
			m := h.mountsAt(p.staging)[0]
			m.Point, m.Root = p.target, "/lost+found"
			h.put(&h.node, m)
		}, second: func(p paths) *csi.NodePublishVolumeRequest {
			return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
		}, code: codes.AlreadyExists},
		{what: "btrfs", fs: "btrfs", first: publishOf(volumeID, "", "", capability("", writer), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("", writer), false)
			}, code: codes.OK},
		{what: "no mount at the staging path", first: publishOf(volumeID, "", "", capability("ext4", writer), false),
			setup: func(h *fakeHost, np *NodePlugin, p paths) {
				h.unmountFrom(&h.node, h.node.at(p.staging)[0])
			}, second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
			}, code: codes.FailedPrecondition},
		{what: "a mount that the table does not list", setup: func(h *fakeHost, np *NodePlugin, p paths) {
			if err := os.MkdirAll(p.target, 0o750); err != nil {
				h.t.Fatal(err)
			}
			h.mountCheck = func(path string) (bool, error, bool) { return true, nil, filepath.Clean(path) == p.target }
		}, second: func(p paths) *csi.NodePublishVolumeRequest {
			return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
		}, code: codes.Internal},
		{what: "paths with a space", first: publishOf(volumeID, "", "", capability("ext4", writer), false),
			second: func(p paths) *csi.NodePublishVolumeRequest {
				return publishOf(volumeID, p.staging, p.target, capability("ext4", writer), false)
			}, code: codes.OK},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		p := paths{filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")}
		if c.what == "paths with a space" {
			// the kubelet makes the directory of the target path
			p = paths{filepath.Join(dir, "a b", "globalmount"), filepath.Join(dir, "c d", "mount")}
			if err := os.Mkdir(filepath.Dir(p.target), 0o750); err != nil {
				t.Fatal(err)
			}
		}
		fs := c.fs
		if fs == "" {
			fs = "ext4"
		}
		mountedDisk(t, h, p.staging, addrA, targetOf(volumeID), fs)
		if c.first != nil {
			c.first.StagingTargetPath, c.first.TargetPath = p.staging, p.target
			if err := publish(t, np, c.first); err != nil {
				t.Errorf("%s: the first publish: %v", c.what, err)
				continue
			}
		}
		if c.setup != nil {
			c.setup(h, np, p)
		}
		before := h.mountsAt(p.target)
		h.run.forget()

		err := publish(t, np, c.second(p))
		wantStatus(t, c.what, err)
		wantCode(t, c.what, err, c.code)
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("%s: the repeated publish ran %v", c.what, got)
		}
		h.mountCheck = nil
		if got := h.mountsAt(p.target); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: the target path holds %+v, held %+v", c.what, got, before)
		}
	}
}

// readOnlyBind stages the volume read-only at staging, as a reader-only
// stage does, and puts at target a bind of it whose mount options are rw
// and whose file system is read-only.
func readOnlyBind(h *fakeHost, staging, target string) {
	h.mu.Lock()
	staged := h.node.at(staging)[0]
	staged.Opts, staged.Super = "ro,relatime", "ro"
	h.writeTables()
	h.mu.Unlock()
	if err := os.MkdirAll(target, 0o750); err != nil {
		h.t.Fatal(err)
	}
	m := *staged
	m.Point, m.Opts = target, "rw,relatime"
	h.put(&h.node, m)
}

// isRemount tells a remount of a bind.
func isRemount(c fakeCall) bool {
	return c.Name == "mount" && strings.Contains(strings.Join(c.Args, " "), "remount")
}

// A read-only publish whose remount fails, at a target path that the call
// makes and at one made before it, and one whose call ends between the
// bind and the remount, answer the error of the bind, or the code of the
// call, and leave neither a mount nor a directory at the target path: the
// cleanup unmounts the writable bind, with a time of its own, and removes
// the path. Their retry binds read-only and answers OK. When the cleanup's
// unmount fails as well, the call logs it at Warn and answers the error of
// its bind, the writable bind stays, and its retry answers AlreadyExists
// (Testing step 8, question 123).
func TestFailedReadOnlyBindLeavesNothing(t *testing.T) {
	failRemount := func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Out: "mount: target: cannot remount read-only, it is busy.\n", Exit: 32}, isRemount(c)
	}
	for _, c := range []struct {
		what    string
		made    bool
		ending  bool
		fail    func(c fakeCall) (fakeReply, bool)
		code    codes.Code
		parts   []string
		cleaned bool
	}{
		{"a remount that fails", false, false, failRemount, codes.Internal, []string{"cannot remount read-only"}, true},
		{"a remount that fails, the target path made before", true, false, failRemount, codes.Internal, []string{"cannot remount read-only"}, true},
		{"a call that ends before the remount", false, true, nil, codes.DeadlineExceeded, nil, true},
		{"a cleanup that fails", false, false, either(failRemount, refuseUmount), codes.Internal, []string{"cannot remount read-only"}, false},
	} {
		h := newFakeHost(t)
		np, logged := h.pluginLogged()
		dir := t.TempDir()
		staging, target := filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")
		stagedVolume(t, h, staging, "rw,relatime", "rw")
		if c.made {
			if err := os.Mkdir(target, 0o750); err != nil {
				t.Fatal(err)
			}
		}
		req := publishOf(volumeID, staging, target, capability("ext4", writer), true)
		ctx := call(t)
		h.intercept = c.fail
		if c.ending {
			ending := newEndingCall(true)
			defer ending.end(context.Canceled)
			ctx = ending
			h.intercept = func(fc fakeCall) (fakeReply, bool) {
				if isRemount(fc) {
					// the call's time is up before the remount runs
					ending.end(context.DeadlineExceeded)
					return fakeReply{}, true
				}
				return fakeReply{}, false
			}
		}

		_, err := np.NodePublishVolume(ctx, req)
		wantStatus(t, c.what, err)
		wantCode(t, c.what, err, c.code, c.parts...)
		if !c.cleaned {
			if at := h.mountsAt(target); len(at) != 1 || !strings.HasPrefix(at[0].Opts, "rw,") {
				t.Errorf("%s: the target path holds %+v, want the writable bind", c.what, at)
			}
			if warns := logged.of("warning"); len(warns) != 1 || !strings.Contains(warns[0], "Publish failed, and its target path "+target+" stays") {
				t.Errorf("%s: the Warn lines %q", c.what, warns)
			}
			h.intercept = nil
			wantCode(t, c.what+": the retry", publish(t, np, req), codes.AlreadyExists)
			continue
		}
		if at := h.mountsAt(target); len(at) != 0 {
			t.Errorf("%s: the target path holds %+v", c.what, at)
		}
		absent(t, c.what, target)
		if got := h.run.ranOf("umount"); !reflect.DeepEqual(got, []string{"umount " + target}) {
			t.Errorf("%s: the cleanup ran %q", c.what, got)
		}

		h.intercept = nil
		if err := publish(t, np, req); err != nil {
			t.Errorf("%s: the retry: %v", c.what, err)
		}
		wantBindOf(t, c.what+": the retry", h, staging, target, true)
	}
}

// NodeUnpublishVolume unmounts what is at its target path, whoever's mount
// it is (question 181), a corrupted mount included, and removes the path;
// a path that does not exist, or that is no mount, is unmounted already,
// and the call answers OK. A check that fails for another reason, an
// unmount that fails and a path that cannot be removed answer Internal.
// After an unpublish that answered OK the target path does not exist, and
// the staging mount stays (Testing step 8).
func TestUnpublishUnmountsAndRemovesTheTargetPath(t *testing.T) {
	for _, c := range []struct {
		what    string
		edit    func(h *fakeHost, np *NodePlugin, staging, target string)
		umounts int
		code    codes.Code
		parts   []string
	}{
		{"a bind of the volume", nil, 1, codes.OK, nil},
		{"no target path", func(h *fakeHost, np *NodePlugin, staging, target string) {
			unpublishNow(h, np, target)
		}, 0, codes.OK, nil},
		{"a target path that is no mount", func(h *fakeHost, np *NodePlugin, staging, target string) {
			unpublishNow(h, np, target)
			if err := os.Mkdir(target, 0o750); err != nil {
				h.t.Fatal(err)
			}
		}, 0, codes.OK, nil},
		{"a corrupted mount", func(h *fakeHost, np *NodePlugin, staging, target string) {
			failedCheck(h, target, syscall.ENOTCONN)
		}, 1, codes.OK, nil},
		{"a bind of another volume", func(h *fakeHost, np *NodePlugin, staging, target string) {
			unpublishNow(h, np, target)
			mountedDisk(h.t, h, staging+"-B", addrB, targetOf(otherID), "ext4")
			if err := publish(h.t, np, publishOf(otherID, staging+"-B", target, capability("ext4", writer), false)); err != nil {
				h.t.Fatalf("the publish of B: %v", err)
			}
		}, 1, codes.OK, nil},
		{"a check that fails", func(h *fakeHost, np *NodePlugin, staging, target string) {
			failedCheck(h, target, syscall.EPERM)
		}, 0, codes.Internal, []string{"operation not permitted"}},
		{"an unmount that fails", func(h *fakeHost, np *NodePlugin, staging, target string) {
			h.intercept = refuseUmount
		}, 1, codes.Internal, []string{"Unable to unmount", "target is busy"}},
		{"a target path that holds a file", func(h *fakeHost, np *NodePlugin, staging, target string) {
			unpublishNow(h, np, target)
			if err := os.MkdirAll(target, 0o750); err != nil {
				h.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(target, "file"), nil, 0o644); err != nil {
				h.t.Fatal(err)
			}
		}, 0, codes.Internal, []string{"Unable to remove target path"}},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		staging, target := filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")
		stagedVolume(t, h, staging, "rw,relatime", "rw")
		if err := publish(t, np, publishRequest(staging, target)); err != nil {
			t.Fatalf("%s: the publish: %v", c.what, err)
		}
		if c.edit != nil {
			c.edit(h, np, staging, target)
		}
		h.run.forget()
		_, statErr := os.Lstat(target)
		before := h.mountsAt(target)

		err := unpublishWith(call(t), np, volumeID, target)
		wantStatus(t, c.what, err)
		wantCode(t, c.what, err, c.code, c.parts...)
		if got := h.run.ranOf("umount"); len(got) != c.umounts || (c.umounts == 1 && got[0] != "umount "+target) {
			t.Errorf("%s: the unmounts %q, want %d of the target path", c.what, got, c.umounts)
		}
		if got := h.run.ranOf("mount", "iscsiadm"); len(got) != 0 {
			t.Errorf("%s: the unpublish ran %q", c.what, got)
		}
		if len(h.mountsAt(staging)) != 1 {
			t.Errorf("%s: the staging path holds %+v", c.what, h.mountsAt(staging))
		}
		h.mountCheck = nil
		if c.code == codes.OK {
			absent(t, c.what, target)
			if at := h.mountsAt(target); len(at) != 0 {
				t.Errorf("%s: the target path holds %+v", c.what, at)
			}
			continue
		}
		if _, err := os.Lstat(target); (err == nil) != (statErr == nil) {
			t.Errorf("%s: the target path was there %t, is there %t", c.what, statErr == nil, err == nil)
		}
		if got := h.mountsAt(target); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: the target path holds %+v, held %+v", c.what, got, before)
		}
	}
}

// unpublishNow unpublishes the volume at target, for a test that wants no
// bind there.
func unpublishNow(h *fakeHost, np *NodePlugin, target string) {
	h.t.Helper()
	if err := unpublishWith(call(h.t), np, volumeID, target); err != nil {
		h.t.Fatalf("the unpublish: %v", err)
	}
}
