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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	kexec "k8s.io/utils/exec"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// The tests of impl_plugin_node_stage_finds_session_waits_for_device_and_mounts
// (stage 5): the stage with or without an earlier session, its logins at
// every portal, the device that it takes, the file system that it mounts,
// its answer to a repeat, and the requests that it refuses.
// stagewait_test.go holds the tests of the wait for the device and of its
// read, and stagecleanup_test.go those of the cleanup after a failed stage
// and of the grow.

// stageWith sends NodeStageVolume in the call of ctx.
func stageWith(ctx context.Context, np *NodePlugin, req *csi.NodeStageVolumeRequest) error {
	_, err := np.NodeStageVolume(ctx, req)
	return err
}

// untyped makes req name no file system type, in its capability or in its
// publish context, as ControllerPublishVolume answers "undefined" for a
// capability that names none (question 167).
func untyped(req *csi.NodeStageVolumeRequest) *csi.NodeStageVolumeRequest {
	vc := req.GetVolumeCapability()
	req.VolumeCapability = capability("", vc.GetAccessMode().GetMode(), vc.GetMount().GetMountFlags()...)
	req.PublishContext["fs_type"] = "undefined"
	return req
}

// holding gives the volume's LUN a file system fs of fsSize bytes, on a
// disk of size bytes; fs "" leaves the disk blank.
func holding(h *fakeHost, fs string, size, fsSize int64) *fakeVolume {
	v := h.volume(targetOf(volumeID))
	h.mu.Lock()
	defer h.mu.Unlock()
	v.fs, v.size, v.fsSize = fs, size, fsSize
	return v
}

// topDisk returns the disk of the mount on top of path, by its device
// number, or by the number 0:anon that btrfs shows; nil when path holds no
// mount of a disk.
func topDisk(h *fakeHost, path string) *fakeDisk {
	at := h.mountsAt(path)
	if len(at) == 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range h.disks {
		if (at[0].Major == d.major && at[0].Minor == d.minor) || (at[0].Major == 0 && at[0].Minor == d.anon) {
			return d
		}
	}
	return nil
}

// mountRun is a mount that the node ran.
type mountRun struct {
	fs     string
	opts   []string
	target string
}

// mountsRan lists the mounts that the node ran, in their order.
func mountsRan(h *fakeHost) (out []mountRun) {
	for _, c := range h.run.ran() {
		if c.Name == "mount" {
			fs, opts, _, target := mountArgs(c.Args)
			out = append(out, mountRun{fs, opts, target})
		}
	}
	return out
}

// cleanupsRan lists the logouts and the deletes of node records that ran.
func cleanupsRan(h *fakeHost) (lines []string) {
	for _, c := range h.run.ranOf("iscsiadm") {
		if strings.HasSuffix(c, " --logout") || strings.HasSuffix(c, " -o delete") {
			lines = append(lines, c)
		}
	}
	return lines
}

// loginsRan lists the portals of the logins that ran, in their order.
func loginsRan(h *fakeHost) (portals []string) {
	for _, c := range h.run.ran() {
		if c.Name == "iscsiadm" && slices.Contains(c.Args, "--login") {
			portals = append(portals, readISCSIADM(c.Args).portal)
		}
	}
	return portals
}

// wantNoneOf fails the test unless the host holds no session and no node
// record of target.
func wantNoneOf(t *testing.T, what string, h *fakeHost, target string) {
	t.Helper()
	if s, r := h.sessionsOf(target), h.recordsOf(target); len(s) != 0 || len(r) != 0 {
		t.Errorf("%s: sessions %q and node records %q of %s stayed", what, s, r, target)
	}
}

// wantKept fails the test unless the host holds the sessions and the node
// records of target at the portals given.
func wantKept(t *testing.T, what string, h *fakeHost, target string, sessions, records []string) {
	t.Helper()
	if got := h.sessionsOf(target); !reflect.DeepEqual(got, sessions) {
		t.Errorf("%s: the sessions of %s at %q, want %q", what, target, got, sessions)
	}
	if got := h.recordsOf(target); !reflect.DeepEqual(got, records) {
		t.Errorf("%s: the node records of %s at %q, want %q", what, target, got, records)
	}
}

// portals is the portals of addresses, at port 3260.
func portals(addrs ...string) (out []string) {
	for _, a := range addrs {
		out = append(out, portal(a))
	}
	return out
}

// probeReply is what blkid answers for a disk that holds fs, "" for none.
func probeReply(fs string) fakeReply {
	if fs == "" {
		return fakeReply{Exit: 2}
	}
	return fakeReply{Out: "TYPE=" + fs + "\n"}
}

// NodeStageVolume answers OK with the volume's disk mounted at the staging
// path: with no session of the target, with the session and the node
// record that an earlier attempt left, at whose portal the stage logs in
// no more, and with a login refused with exit status 15 because a session
// came up meanwhile, which keeps the record. A blank disk is formatted
// once, as ext4.
func TestStageMountsTheVolumeWithOrWithoutAnEarlierSession(t *testing.T) {
	target := targetOf(volumeID)
	for _, c := range []struct {
		what   string
		before func(h *fakeHost)
		logins []string
	}{
		{"no session", func(*fakeHost) {}, portals(addrA)},
		{"a session that an earlier attempt left", func(h *fakeHost) { h.login(portal(addrA), target) }, nil},
		{"a login refused with status 15", func(h *fakeHost) {
			h.intercept = func(c fakeCall) (fakeReply, bool) {
				if c.Name != "iscsiadm" || !slices.Contains(c.Args, "--login") {
					return fakeReply{}, false
				}
				// a session of the target came up between the list and the login
				h.mu.Lock()
				h.loginLocked(portal(addrA), target)
				h.mu.Unlock()
				return fakeReply{Out: "iscsiadm: default: 1 session requested, but 1 already present.\n", Exit: iscsiErrSessExists}, true
			}
		}, portals(addrA)},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		c.before(h)

		if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
			t.Errorf("%s: the stage: %v", c.what, err)
			continue
		}
		if got := loginsRan(h); !reflect.DeepEqual(got, c.logins) {
			t.Errorf("%s: logins at %q, want %q", c.what, got, c.logins)
		}
		onlyMountOf(t, h, path, target)
		if d := topDisk(h, path); d == nil || d.lun != "0" || d.vol.fs != "ext4" {
			t.Errorf("%s: the staging path holds %+v", c.what, d)
		}
		wantKept(t, c.what, h, target, portals(addrA), portals(addrA))
		if got := cleanupsRan(h); len(got) != 0 {
			t.Errorf("%s: the stage ran %q", c.what, got)
		}
		if got := h.run.ranOf("mkfs.ext4"); len(got) != 1 {
			t.Errorf("%s: the formats %q, want one", c.what, got)
		}
	}
}

// The stage lists the node record of each address before it changes it,
// and runs -o new only for a record that is missing: -o new over a record
// writes the defaults over the settings that a session of it may use. Each
// record gets node.session.initial_login_retry_max 1.
func TestStageReusesNodeRecords(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	target := targetOf(volumeID)
	h.record(portal(addrA), target)

	if err := stage(t, np, stageRequest(volumeID, filepath.Join(t.TempDir(), "globalmount"), addrA, addrB)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	var news, updates []string
	for _, c := range h.run.ran() {
		a := readISCSIADM(c.Args)
		switch {
		case c.Name != "iscsiadm":
		case a.op == "new":
			news = append(news, a.portal)
		case a.op == "update" && strings.Contains(c.String(), "-n node.session.initial_login_retry_max -v 1"):
			updates = append(updates, a.portal)
		}
	}
	if !reflect.DeepEqual(news, portals(addrB)) {
		t.Errorf("-o new at %q, want %q", news, portals(addrB))
	}
	if !reflect.DeepEqual(updates, portals(addrA, addrB)) {
		t.Errorf("the update of initial_login_retry_max at %q", updates)
	}
	wantKept(t, "the stage", h, target, portals(addrA, addrB), portals(addrA, addrB))
}

// An address whose node record cannot be made is skipped: the stage logs
// in at the others, and mounts the volume through them.
func TestStageSkipsAnAddressWhoseRecordFails(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		a := readISCSIADM(c.Args)
		if c.Name == "iscsiadm" && a.op == "new" && a.portal == portal(addrA) {
			return fakeReply{Out: "iscsiadm: Could not create new interface\n", Exit: 6}, true
		}
		return fakeReply{}, false
	}

	if err := stage(t, np, stageRequest(volumeID, path, addrA, addrB)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if got := loginsRan(h); !reflect.DeepEqual(got, portals(addrB)) {
		t.Errorf("logins at %q, want only at the second address", got)
	}
	onlyMountOf(t, h, path, target)
	wantKept(t, "the stage", h, target, portals(addrB), portals(addrB))
}

// A session counts for the stage when its target is the volume's, whole,
// and its portal the address and the port of the login: a session of
// another target at the portal, one of a target whose name holds the
// volume's, and one of the volume's target at another port do not, and the
// stage logs in and mounts the disk of its own session.
func TestStageCountsOnlyTheSessionOfItsTargetAndPortal(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	h.login(portal(addrA), targetOf("v_other"))
	h.login(portal(addrA), target+"x")
	elsewhere := h.login(addrA+":3261", target)

	if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if got := loginsRan(h); !reflect.DeepEqual(got, portals(addrA)) {
		t.Errorf("logins at %q", got)
	}
	if d := topDisk(h, path); d == nil || d == elsewhere.disk || d.target != target {
		t.Errorf("the staging path holds %+v", d)
	}
}

// sessionIDs reads the SIDs of the sessions of a target at a portal from
// the list of iscsiadm, by the whole target name, the address and the
// port; a SID that is no number in brackets, or a line too short, is an
// error, and no session at all an empty list.
func TestSessionIDs(t *testing.T) {
	h := newFakeHost(t)
	target := targetOf(volumeID)
	list := ""
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if list == "" {
			return fakeReply{Out: "iscsiadm: No active sessions.\n", Exit: iscsiErrNoObjsFound}, true
		}
		return fakeReply{Out: list}, true
	}
	ids, err := sessionIDs(context.Background(), target, portal(addrA))
	if err != nil || len(ids) != 0 {
		t.Errorf("no session: %v, %v", ids, err)
	}

	list = strings.Join([]string{
		"tcp: [1] 192.0.2.10:3260,1 " + target + " (non-flash)",
		"tcp: [2] 192.0.2.10:3261,1 " + target + " (non-flash)",
		"tcp: [3] 192.0.2.11:3260,1 " + target + " (non-flash)",
		"tcp: [4] 192.0.2.10:3260,1 " + target + "x (non-flash)",
		"tcp: [5] 192.0.2.10:3260,1 " + targetOf("v_other") + " (non-flash)",
		"tcp: [7] 192.0.2.10:3260,2 " + target + " (non-flash)",
		"",
	}, "\n")
	ids, err = sessionIDs(context.Background(), target, portal(addrA))
	if err != nil || !reflect.DeepEqual(ids, map[string]bool{"1": true, "7": true}) {
		t.Errorf("the sessions of %s at %s: %v, %v", target, portal(addrA), ids, err)
	}

	for _, bad := range []string{
		"tcp: [x] 192.0.2.10:3260,1 " + target + " (non-flash)\n",
		"tcp: 1 192.0.2.10:3260,1 " + target + " (non-flash)\n",
		"tcp: [1]\n",
	} {
		list = bad
		if ids, err := sessionIDs(context.Background(), target, portal(addrA)); err == nil {
			t.Errorf("%q: %v, want an error", bad, ids)
		}
	}
}

// A stage tries the login at every portal of its target, in the order of
// the addresses, and finishes its round after a success. It keeps every
// session that logged in, and mounts one device (Testing step 14,
// question 165). With one portal that answers, first or last, each of the
// others is tried once, and the stage goes on through the one; a session
// that the first portal already has counts as a success, and the others
// are tried all the same.
func TestStageTriesEveryPortal(t *testing.T) {
	target := targetOf(volumeID)
	all := []string{addrA, addrB, addrC}
	for _, c := range []struct {
		what     string
		addrs    []string
		answer   []string // the addresses whose login succeeds
		existing string   // an address with a session before the stage
		logins   []string
		sessions []string
	}{
		{"all three answer", all, all, "", portals(all...), portals(all...)},
		{"the first alone answers", all, []string{addrA}, "", portals(all...), portals(addrA)},
		{"the last alone answers", all, []string{addrC}, "", portals(all...), portals(addrC)},
		{"the first has a session", all, all, addrA, portals(addrB, addrC), portals(all...)},
		{"two addresses, the first does not answer", []string{addrA, addrB}, []string{addrB}, "",
			portals(addrA, addrB), portals(addrB)},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		if c.existing != "" {
			h.login(portal(c.existing), target)
		}
		h.intercept = func(call fakeCall) (fakeReply, bool) {
			if call.Name != "iscsiadm" || !slices.Contains(call.Args, "--login") ||
				slices.Contains(portals(c.answer...), readISCSIADM(call.Args).portal) {
				return fakeReply{}, false
			}
			return fakeReply{Out: "iscsiadm: Could not login to [iface: default]: connection timed out\n", Exit: 8}, true
		}

		if err := stage(t, np, stageRequest(volumeID, path, c.addrs...)); err != nil {
			t.Errorf("%s: the stage: %v", c.what, err)
			continue
		}
		if got := loginsRan(h); !reflect.DeepEqual(got, c.logins) {
			t.Errorf("%s: logins at %q, want %q", c.what, got, c.logins)
		}
		if got := h.sessionsOf(target); !reflect.DeepEqual(got, c.sessions) {
			t.Errorf("%s: the sessions at %q, want %q", c.what, got, c.sessions)
		}
		if got := mountsRan(h); len(got) != 1 {
			t.Errorf("%s: the mounts %+v, want one", c.what, got)
		}
		onlyMountOf(t, h, path, target)
	}
}

// The stage takes the device of the first portal that logged in whose link
// is there and is LUN 0 of the volume's target, by the target's name in
// sysfs and the LUN of the SCSI address. When two logins succeed and the
// link of the first portal is missing, or is a disk of another target, or
// another LUN of the volume's target, it mounts the disk of the second
// portal, and keeps both sessions (Testing step 14).
func TestStageTakesTheFirstVerifiedDevice(t *testing.T) {
	target := targetOf(volumeID)
	for _, c := range []struct {
		what  string
		first func(h *fakeHost, s *fakeSession, other *fakeDisk)
	}{
		{"no link", func(h *fakeHost, s *fakeSession, _ *fakeDisk) {
			h.linkLocked(s.portal, target, "0", nil)
		}},
		{"a link to another target", func(h *fakeHost, s *fakeSession, other *fakeDisk) {
			h.linkLocked(s.portal, target, "0", other)
		}},
		{"a link to another LUN", func(h *fakeHost, s *fakeSession, _ *fakeDisk) {
			h.linkLocked(s.portal, target, "0", h.addLUNLocked(s, "1"))
		}},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		other := h.login(portal(addrA), targetOf("v_other")).disk
		var second *fakeDisk
		h.onLogin = func(s *fakeSession) {
			switch {
			case s.target != target:
			case s.portal == portal(addrA):
				c.first(h, s, other)
			case s.portal == portal(addrB):
				second = s.disk
			}
		}

		if err := stage(t, np, stageRequest(volumeID, path, addrA, addrB)); err != nil {
			t.Errorf("%s: the stage: %v", c.what, err)
			continue
		}
		if d := topDisk(h, path); d == nil || d != second {
			t.Errorf("%s: the staging path holds %+v, want the disk of the second portal", c.what, d)
		}
		if got := mountsRan(h); len(got) != 1 {
			t.Errorf("%s: the mounts %+v, want one", c.what, got)
		}
		wantKept(t, c.what, h, target, portals(addrA, addrB), portals(addrA, addrB))
	}
}

// A session that came back under another device leaves the volume's mount
// at the staging path on the old device, which is gone. The stage unmounts
// it first, logs in nowhere, since the session is there, and mounts the
// new device, without a format (questions 103 and 107).
func TestStageOfASessionThatCameBackUnderAnotherDevice(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	s := stagedVolume(t, h, path, "rw,relatime", "rw")
	h.logout(s)
	back := h.login(portal(addrA), target)

	if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if ran := h.run.ran(); len(ran) == 0 || ran[0].String() != "umount "+path {
		t.Errorf("the first command is not the unmount of the staging path: %v", ran)
	}
	if got := loginsRan(h); len(got) != 0 {
		t.Errorf("logins at %q", got)
	}
	onlyMountOf(t, h, path, target)
	if d := topDisk(h, path); d != back.disk {
		t.Errorf("the staging path holds %+v, want the new device %s", d, back.disk.name)
	}
	if got := h.run.ranOf("mkfs.ext4"); len(got) != 0 {
		t.Errorf("the stage formatted the volume: %q", got)
	}
	wantKept(t, "the stage", h, target, portals(addrA), portals(addrA))
}

// A disk on which the probe finds no file system and no partition table is
// formatted as ext4, once, with the library's arguments, and mounted,
// though it holds data past its first 4 KiB: before the format no command
// but the probe reads the disk, and the node itself reads its first 4 KiB
// alone (question 172). readonly_test.go holds the read-only stage.
func TestStageFormatsADiskWhereTheProbeFindsNothing(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	h.onLogin = func(s *fakeSession) {
		f, err := os.OpenFile(s.disk.file, os.O_WRONLY, 0)
		if err == nil {
			_, err = f.WriteAt([]byte("data with no mark that blkid knows"), 8192)
			f.Close()
		}
		if err != nil {
			t.Error(err)
		}
	}

	if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	formats := 0
	for _, c := range h.run.ran() {
		switch {
		case c.Name == "mkfs.ext4":
			formats++
			if len(c.Args) != 3 || c.Args[0] != "-F" || c.Args[1] != "-m0" || !strings.HasPrefix(c.Args[2], "/proc/") {
				t.Errorf("the format %s", c)
			}
		case formats == 0 && c.Name != "iscsiadm" && c.Name != "blkid":
			t.Errorf("before the format the stage ran %s", c)
		case !slices.Contains([]string{"iscsiadm", "blkid", "mount", "blockdev", "dumpe2fs"}, c.Name):
			t.Errorf("the stage ran %s", c)
		}
	}
	if formats != 1 {
		t.Errorf("%d formats, want one", formats)
	}
	if got := mountsRan(h); len(got) != 1 || got[0].fs != "ext4" || slices.Contains(got[0].opts, "ro") {
		t.Errorf("the mounts %+v, want one writable ext4", got)
	}
	onlyMountOf(t, h, path, targetOf(volumeID))
}

// A probe that fails answers Internal, and nothing is formatted, repaired
// or mounted; the stage leaves no session and no record of the target.
func TestStageWhoseProbeFails(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Out: "blkid: error: cannot read the device\n", Exit: 4}, c.Name == "blkid"
	}

	err := stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "a probe that fails", err, codes.Internal, "Unable to read the file system")
	if got := h.run.ranOf("mkfs.ext4", "fsck", "mount"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
	wantNoneOf(t, "a probe that fails", h, targetOf(volumeID))
}

// With no type named, by the capability or by the publish context, whose
// fs_type is "undefined", empty, or missing as in the context of an
// earlier release, the stage mounts the file system that the disk holds,
// XFS here, with its type and the options of the request, adds no option
// of its own such as nouuid, and runs no mkfs and no grow, though the disk
// is larger than the file system (questions 164, 166 and 168).
func TestStageMountsTheFileSystemThatTheDiskHolds(t *testing.T) {
	for _, value := range []string{"undefined", "", "no key"} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		v := holding(h, "xfs", 2<<30, 1<<30)
		req := stageRequest(volumeID, path, addrA)
		req.VolumeCapability = capability("", csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER, "noatime")
		req.PublishContext["fs_type"] = value
		if value == "no key" {
			delete(req.PublishContext, "fs_type")
		}

		if err := stage(t, np, req); err != nil {
			t.Errorf("fs_type %q: the stage: %v", value, err)
			continue
		}
		if got := mountsRan(h); len(got) != 1 || got[0].fs != "xfs" || !reflect.DeepEqual(got[0].opts, []string{"defaults", "noatime"}) {
			t.Errorf("fs_type %q: the mounts %+v, want one of xfs with defaults,noatime", value, got)
		}
		if got := h.run.ranOf("mkfs.ext4", "blockdev", "dumpe2fs", "resize2fs"); len(got) != 0 {
			t.Errorf("fs_type %q: the stage ran %q", value, got)
		}
		if at := h.mountsAt(path); len(at) != 1 || at[0].FsType != "xfs" {
			t.Errorf("fs_type %q: the staging path holds %+v", value, at)
		}
		if v.fs != "xfs" || v.fsSize != 1<<30 {
			t.Errorf("fs_type %q: the disk holds %s of %d bytes", value, v.fs, v.fsSize)
		}
	}
}

// When the mount of that file system fails, as that of an XFS whose UUID a
// mount of its source on the node holds, the stage answers Internal with
// the mount's error, leaves every byte of the disk as it was, formats
// nothing, and leaves no session and no record of the target (question
// 168).
func TestStageWhoseMountOfTheDisksFileSystemFails(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	v := holding(h, "xfs", 1<<30, 1<<30)
	keep := filepath.Join(h.root, "disk.keep")
	data := []byte("the data of the volume's source")
	h.onLogin = func(s *fakeSession) {
		f, err := os.OpenFile(s.disk.file, os.O_WRONLY, 0)
		if err == nil {
			_, err = f.WriteAt(data, 0)
			f.Close()
		}
		if err == nil {
			// the logout of the cleanup takes the disk's file off /host/dev
			err = os.Link(s.disk.file, keep)
		}
		if err != nil {
			t.Error(err)
		}
	}
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Out: "mount: " + path + ": wrong fs type, bad option, bad superblock on /dev/sdb.\n", Exit: 32}, c.Name == "mount"
	}

	err := stage(t, np, untyped(stageRequest(volumeID, path, addrA)))
	wantCode(t, "a mount that fails", err, codes.Internal, "wrong fs type")
	if got := h.run.ranOf("mkfs.ext4", "resize2fs"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
	got, rErr := os.ReadFile(keep)
	if rErr != nil || len(got) != 1<<20 || string(got[:len(data)]) != string(data) || strings.Trim(string(got[len(data):]), "\x00") != "" {
		t.Errorf("the bytes of the disk changed (%v)", rErr)
	}
	if v.fs != "xfs" {
		t.Errorf("the disk holds %q", v.fs)
	}
	wantNoneOf(t, "a mount that fails", h, targetOf(volumeID))
}

// With ext4 named, by the capability or by the publish context alone, a
// disk that holds XFS, or a file system of a type that only the probe
// names, such as ext3, answers FailedPrecondition naming the two types,
// before fsck and mount, and stays as it is (questions 150 and 168).
func TestStageNamingExt4RefusesAnotherFileSystem(t *testing.T) {
	for _, fs := range []string{"xfs", "ext3"} {
		for _, by := range []string{"the capability", "the publish context alone"} {
			what := fs + ", ext4 named by " + by
			h := newFakeHost(t)
			np := h.plugin()
			path := filepath.Join(t.TempDir(), "globalmount")
			v := holding(h, fs, 1<<30, 1<<30)
			req := stageRequest(volumeID, path, addrA)
			if by != "the capability" {
				req = untyped(req)
				req.PublishContext["fs_type"] = "ext4"
			}

			err := stage(t, np, req)
			wantCode(t, what, err, codes.FailedPrecondition, fs, "ext4")
			if got := h.run.ranOf("fsck", "mkfs.ext4", "mount"); len(got) != 0 {
				t.Errorf("%s: the stage ran %q", what, got)
			}
			if v.fs != fs {
				t.Errorf("%s: the disk holds %q", what, v.fs)
			}
			wantNoneOf(t, what, h, targetOf(volumeID))
		}
	}
}

// A disk that holds a partition table and no file system answers
// FailedPrecondition, with ext4 named and with no type named, and nothing
// on it is formatted, repaired or mounted (question 168).
func TestStageOfADiskWithAPartitionTable(t *testing.T) {
	for _, named := range []bool{true, false} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		h.volume(targetOf(volumeID)).pttype = "dos"
		req := stageRequest(volumeID, path, addrA)
		if !named {
			req = untyped(req)
		}

		err := stage(t, np, req)
		wantCode(t, "a partition table", err, codes.FailedPrecondition, "partition table")
		if got := h.run.ranOf("fsck", "mkfs.ext4", "mount"); len(got) != 0 {
			t.Errorf("ext4 named %t: the stage ran %q", named, got)
		}
	}
}

// The library probes the disk again before it repairs, formats or mounts
// it, and each of its probes has to read what the stage's own probe read:
// ext3 after ext4 with ext4 named, no file system after ext4 or after
// XFS, and ext4 after none answer FailedPrecondition, writable and
// read-only, and nothing is repaired, formatted or mounted (question 168).
// Where the two agree, a disk that holds ext4 is repaired, when the mount
// is writable, and mounted, and a disk that holds none is formatted once.
func TestStageProbesThatDisagree(t *testing.T) {
	for _, c := range []struct {
		named          bool
		stage, library string
	}{
		{true, "ext4", "ext3"},
		{true, "ext4", ""},
		{false, "ext4", ""},
		{false, "xfs", ""},
		{true, "", "ext4"},
		{false, "", "ext4"},
	} {
		for _, mode := range []csi.VolumeCapability_AccessMode_Mode{
			csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
			csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY,
		} {
			what := "ext4 named " + map[bool]string{true: "yes", false: "no"}[c.named] + ", " +
				fsName(c.stage) + " then " + fsName(c.library) + ", " + mode.String()
			h := newFakeHost(t)
			np := h.plugin()
			path := filepath.Join(t.TempDir(), "globalmount")
			holding(h, c.stage, 1<<30, 1<<30)
			probes := 0
			h.intercept = func(call fakeCall) (fakeReply, bool) {
				if call.Name != "blkid" {
					return fakeReply{}, false
				}
				probes++
				if probes == 1 {
					return probeReply(c.stage), true
				}
				return probeReply(c.library), true
			}
			req := stageRequest(volumeID, path, addrA)
			req.VolumeCapability = capability("ext4", mode)
			if !c.named {
				req = untyped(req)
			}

			err := stage(t, np, req)
			wantCode(t, what, err, codes.FailedPrecondition, "a probe reads")
			if got := h.run.ranOf("fsck", "mkfs.ext4", "mount"); len(got) != 0 {
				t.Errorf("%s: the stage ran %q", what, got)
			}
			if probes < 2 {
				t.Errorf("%s: %d probes", what, probes)
			}
			wantNoneOf(t, what, h, targetOf(volumeID))
		}
	}

	for _, c := range []struct {
		fs, mode     string
		fsck, format int
	}{
		{"ext4", "writable", 1, 0},
		{"ext4", "read-only", 0, 0},
		{"", "writable", 0, 1},
		{"", "read-only", 0, 1},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		holding(h, c.fs, 1<<30, 1<<30)
		req := stageRequest(volumeID, path, addrA)
		if c.mode == "read-only" {
			req.VolumeCapability = capability("ext4", csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY)
		}
		if err := stage(t, np, req); err != nil {
			t.Errorf("%s, %s: the stage: %v", fsName(c.fs), c.mode, err)
			continue
		}
		if f, m, n := len(h.run.ranOf("fsck")), len(h.run.ranOf("mkfs.ext4")), len(mountsRan(h)); f != c.fsck || m != c.format || n != 1 {
			t.Errorf("%s, %s: %d repairs, %d formats and %d mounts, want %d, %d and 1", fsName(c.fs), c.mode, f, m, n, c.fsck, c.format)
		}
	}
}

// countingExec stands for the runner of ext4FormatExec, and keeps the
// commands that run: the fake runner counts a command when it is made.
type countingExec struct {
	kexec.Interface
	runs *[]string
}

func (e countingExec) Command(name string, args ...string) kexec.Cmd {
	return countingCmd{name: name, runs: e.runs}
}

type countingCmd struct {
	kexec.Cmd
	name string
	runs *[]string
}

func (c countingCmd) CombinedOutput() ([]byte, error) {
	*c.runs = append(*c.runs, c.name)
	return nil, nil
}

// The node runs no mkfs but mkfs.ext4, and that only on a disk on which
// the probes found no file system: a mkfs of another type, and mkfs.ext4
// on a disk that holds a file system, answer FailedPrecondition and run
// nothing; mkfs.ext4 on a blank disk runs, and the disk holds ext4 for the
// probes after it (question 168).
func TestFormatGuardRunsMkfsExt4Alone(t *testing.T) {
	const device = "/proc/1/fd/3"
	for _, c := range []struct {
		fs, mkfs string
	}{
		{"", "mkfs.xfs"},
		{"", "mkfs.ext3"},
		{"ext4", "mkfs.ext4"},
		{"xfs", "mkfs.ext4"},
	} {
		var runs []string
		e := &ext4FormatExec{Interface: countingExec{runs: &runs}, device: device, fs: c.fs}
		_, err := e.Command(c.mkfs, "-F", device).CombinedOutput()
		if status.Code(err) != codes.FailedPrecondition || e.refusal == nil {
			t.Errorf("%s on %s: %v, want FailedPrecondition", c.mkfs, fsName(c.fs), err)
		}
		if len(runs) != 0 {
			t.Errorf("%s on %s ran %q", c.mkfs, fsName(c.fs), runs)
		}
	}

	var runs []string
	e := &ext4FormatExec{Interface: countingExec{runs: &runs}, device: device}
	if _, err := e.Command("mkfs.ext4", "-F", "-m0", device).CombinedOutput(); err != nil || e.fs != "ext4" {
		t.Errorf("mkfs.ext4 on a blank disk: %v; the guard holds %q", err, e.fs)
	}
	if !reflect.DeepEqual(runs, []string{"mkfs.ext4"}) {
		t.Errorf("mkfs.ext4 on a blank disk ran %q", runs)
	}
}

// A stage sent again over the volume's mount answers OK and runs no
// iscsiadm, no mount and no format, with ext4 or with no type named,
// whichever the first named, and with other mount flags, which it does not
// compare. Another read-only setting, by the access mode or by the flags,
// a flag of several options among them, answers AlreadyExists; ext4 named
// over a mount of XFS, and a capability that names another type, answer
// FailedPrecondition. Each leaves the mount as it was (Testing steps 15
// and 28, questions 78, 164 and 168).
func TestStageSentAgain(t *testing.T) {
	for _, c := range []struct {
		what          string
		disk          string // the file system of the disk, "" for none
		first, second *csi.VolumeCapability
		code          codes.Code
	}{
		{"ext4, then no type", "", capability("ext4", writer), capability("", writer), codes.OK},
		{"no type, then ext4", "", capability("", writer), capability("ext4", writer), codes.OK},
		{"other mount flags", "", capability("ext4", writer, "noatime"), capability("ext4", writer, "nodiratime,sync"), codes.OK},
		{"ro both times", "", capability("ext4", writer, "ro"), capability("ext4", writer, "noatime,ro"), codes.OK},
		{"reader-only both times", "", capability("ext4", reader), capability("ext4", reader, "rw"), codes.OK},
		{"writer, then reader-only", "", capability("ext4", writer), capability("ext4", reader), codes.AlreadyExists},
		{"writer, then ro", "", capability("ext4", writer), capability("ext4", writer, "ro"), codes.AlreadyExists},
		{"ro,noatime, then writable", "", capability("ext4", writer, "ro,noatime"), capability("ext4", writer), codes.AlreadyExists},
		{"reader-only, then writer", "", capability("ext4", reader), capability("ext4", writer, "ro,rw"), codes.AlreadyExists},
		{"XFS with no type, then no type", "xfs", capability("", writer), capability("", writer), codes.OK},
		{"XFS with no type, then ext4", "xfs", capability("", writer), capability("ext4", writer), codes.FailedPrecondition},
		{"a capability of xfs", "", capability("ext4", writer), capability("xfs", writer), codes.FailedPrecondition},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		holding(h, c.disk, 1<<30, 1<<30)
		req := stageRequest(volumeID, path, addrA, addrB)
		// the publish context names the type of the capability, as a
		// publish of it answers
		typed := func(vc *csi.VolumeCapability) {
			req.VolumeCapability = vc
			req.PublishContext["fs_type"] = map[string]string{"": "undefined"}[vc.GetMount().GetFsType()]
			if req.PublishContext["fs_type"] == "" {
				req.PublishContext["fs_type"] = "ext4"
			}
		}
		typed(c.first)
		if err := stage(t, np, req); err != nil {
			t.Errorf("%s: the first stage: %v", c.what, err)
			continue
		}
		before := h.mountsAt(path)
		h.run.forget()

		typed(c.second)
		err := stage(t, np, req)
		if status.Code(err) != c.code {
			t.Errorf("%s: %v, want %s", c.what, err, c.code)
		}
		if got := h.run.ranOf("iscsiadm", "mount", "umount", "mkfs.ext4", "fsck", "resize2fs"); len(got) != 0 {
			t.Errorf("%s: the stage sent again ran %q", c.what, got)
		}
		if got := h.mountsAt(path); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: the mounts %+v, were %+v", c.what, got, before)
		}
		wantKept(t, c.what, h, targetOf(volumeID), portals(addrA, addrB), portals(addrA, addrB))
	}
}

// With no type named, a disk that holds btrfs is mounted as btrfs, which
// the mount table shows with the device number 0, and is neither formatted
// nor grown. The stage sent again answers OK with no login, format, mount
// or grow (kub-testing T35; the next tests take its unstage).
func TestStageOfBtrfsSentAgain(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	holding(h, "btrfs", 2<<30, 1<<30)
	req := untyped(stageRequest(volumeID, path, addrA))

	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if got := mountsRan(h); len(got) != 1 || got[0].fs != "btrfs" {
		t.Errorf("the mounts %+v, want one of btrfs", got)
	}
	if at := h.mountsAt(path); len(at) != 1 || at[0].Major != 0 || at[0].FsType != "btrfs" {
		t.Fatalf("the staging path holds %+v", at)
	}
	if got := h.run.ranOf("mkfs.ext4", "blockdev", "dumpe2fs", "resize2fs"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
	h.run.forget()

	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage sent again: %v", err)
	}
	if got := h.run.ran(); len(got) != 0 {
		t.Errorf("the stage sent again ran %v", got)
	}
	if d := topDisk(h, path); d == nil || d.target != targetOf(volumeID) {
		t.Errorf("the staging path holds %+v", d)
	}
}

// A pod that starts again on its node after its volume's unstage has the
// volume staged: the unstage logged out, and the stage logs in again at
// every portal, finds the file system and formats nothing (Testing step
// 31).
func TestStageAfterUnstage(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	req := stageRequest(volumeID, path, addrA, addrB)
	if err := stage(t, np, req); err != nil {
		t.Fatalf("the first stage: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := np.NodeUnstageVolume(ctx, &csi.NodeUnstageVolumeRequest{VolumeId: volumeID, StagingTargetPath: path}); err != nil {
		t.Fatalf("the unstage: %v", err)
	}
	wantNoneOf(t, "the unstage", h, target)
	h.run.forget()

	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage after the unstage: %v", err)
	}
	if got := loginsRan(h); !reflect.DeepEqual(got, portals(addrA, addrB)) {
		t.Errorf("logins at %q", got)
	}
	if got := h.run.ranOf("mkfs.ext4"); len(got) != 0 {
		t.Errorf("the stage formatted the volume again: %q", got)
	}
	onlyMountOf(t, h, path, target)
	wantKept(t, "the stage after the unstage", h, target, portals(addrA, addrB), portals(addrA, addrB))
}

// NodeStageVolume refuses what the iSCSI build does not support before any
// command runs or the staging path is made: a capability that names ext3,
// xfs or btrfs, an access mode of several nodes and the block type answer
// FailedPrecondition, and a capability without an access type or without
// an access mode InvalidArgument, before its support is checked (Testing
// steps 5 and 9, questions 84, 114 and 164).
func TestStageRefusesACapabilityItDoesNotSupport(t *testing.T) {
	block := &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: writer},
	}
	for _, c := range []struct {
		what string
		vc   *csi.VolumeCapability
		code codes.Code
	}{
		{"ext3", capability("ext3", writer), codes.FailedPrecondition},
		{"xfs", capability("xfs", writer), codes.FailedPrecondition},
		{"btrfs", capability("btrfs", writer), codes.FailedPrecondition},
		{"a multi-node writer", capability("ext4", csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER), codes.FailedPrecondition},
		{"a multi-node single writer", capability("ext4", csi.VolumeCapability_AccessMode_MULTI_NODE_SINGLE_WRITER), codes.FailedPrecondition},
		{"a multi-node reader", capability("ext4", csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY), codes.FailedPrecondition},
		{"block", block, codes.FailedPrecondition},
		{"no access type", &csi.VolumeCapability{AccessMode: &csi.VolumeCapability_AccessMode{Mode: writer}}, codes.InvalidArgument},
		{"xfs without an access mode", &csi.VolumeCapability{
			AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "xfs"}}}, codes.InvalidArgument},
		{"no capability", nil, codes.InvalidArgument},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		req := stageRequest(volumeID, path, addrA)
		req.VolumeCapability = c.vc
		wantCode(t, c.what, stage(t, np, req), c.code)
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("%s: the stage ran %v", c.what, got)
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("%s: the staging path was made (%v)", c.what, err)
		}
	}
}

// The publish context is checked before the staging path is looked at and
// before any login: a cached type other than ext4 answers
// FailedPrecondition even when the stage names ext4 (Testing step 4), and
// an IQN that is not the volume's target under the node's prefix answers
// FailedPrecondition naming the target, --iqnprefix and its value. Neither
// runs a command, on an empty staging path or on the volume's mount, which
// stays.
func TestStageChecksThePublishContextFirst(t *testing.T) {
	for _, c := range []struct {
		what  string
		edit  func(r *csi.NodeStageVolumeRequest)
		parts []string
	}{
		{"a cached type of xfs", func(r *csi.NodeStageVolumeRequest) { r.PublishContext["fs_type"] = "xfs" }, []string{"xfs", "ext4"}},
		{"a cached type of ext3, no type named", func(r *csi.NodeStageVolumeRequest) {
			untyped(r)
			r.PublishContext["fs_type"] = "ext3"
		}, []string{"ext3"}},
		{"the target of another prefix", func(r *csi.NodeStageVolumeRequest) {
			r.PublishContext["iqn"] = jcom.TargetName("iqn.2025-01.com.example", volumeID)
		}, []string{targetOf(volumeID), "--iqnprefix", jcom.DefaultIqnPrefix}},
	} {
		for _, mounted := range []bool{false, true} {
			h := newFakeHost(t)
			np := h.plugin()
			path := filepath.Join(t.TempDir(), "globalmount")
			if mounted {
				stagedVolume(t, h, path, "rw,relatime", "rw")
			}
			before := h.mountsAt(path)
			req := stageRequest(volumeID, path, addrA)
			c.edit(req)
			wantCode(t, c.what, stage(t, np, req), codes.FailedPrecondition, c.parts...)
			if got := h.run.ran(); len(got) != 0 {
				t.Errorf("%s, mounted %t: the stage ran %v", c.what, mounted, got)
			}
			if got := h.mountsAt(path); !reflect.DeepEqual(got, before) {
				t.Errorf("%s: the mounts %+v, were %+v", c.what, got, before)
			}
		}
	}
}
