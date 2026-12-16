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
)

// The tests of impl_plugin_node_stage_fails_when_no_address_logs_in (stage
// 1), on the stage as stage 5 left it.

const volumeID = "v_pvc-1"

// shortRounds shortens the pause between two rounds of logins.
func shortRounds(t *testing.T) {
	saved := loginRoundPause
	loginRoundPause = time.Millisecond
	t.Cleanup(func() { loginRoundPause = saved })
}

// stage sends NodeStageVolume, with a deadline that no test reaches.
func stage(t *testing.T, np *NodePlugin, req *csi.NodeStageVolumeRequest) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := np.NodeStageVolume(ctx, req)
	return err
}

// noDiscovery fails the test when the node ran a discovery of targets.
func noDiscovery(t *testing.T, h *fakeHost) {
	t.Helper()
	for _, c := range h.run.ranOf("iscsiadm") {
		if strings.Contains(c, "discovery") {
			t.Errorf("the stage ran a discovery: %s", c)
		}
	}
}

// wantCode fails the test when err does not have the code, or its message
// lacks one of parts.
func wantCode(t *testing.T, what string, err error, code codes.Code, parts ...string) {
	t.Helper()
	if status.Code(err) != code {
		t.Errorf("%s: %v, want %s", what, err, code)
		return
	}
	for _, p := range parts {
		if !strings.Contains(status.Convert(err).Message(), p) {
			t.Errorf("%s: the message %q does not name %q", what, status.Convert(err).Message(), p)
		}
	}
}

// onlyMountOf fails the test unless path holds one mount, of a disk of the
// volume's target.
func onlyMountOf(t *testing.T, h *fakeHost, path, target string) {
	t.Helper()
	at := h.mountsAt(path)
	if len(at) != 1 {
		t.Fatalf("the staging path holds %d mounts, want 1: %+v", len(at), at)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range h.disks {
		if !d.gone && d.major == at[0].Major && d.minor == at[0].Minor {
			if d.target != target {
				t.Errorf("the staging path holds a disk of %q, want one of %q", d.target, target)
			}
			return
		}
	}
	t.Errorf("the staging path holds %d:%d, which is no disk of the host", at[0].Major, at[0].Minor)
}

// A stage logs in, formats a blank disk and mounts it, and runs no
// discovery: the node record of each address, -o new for one that the
// node lacks, and the login at each.
func TestStageRunsNoDiscovery(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)

	if err := stage(t, np, stageRequest(volumeID, path, addrA, addrB)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	noDiscovery(t, h)
	var want []string
	for _, a := range []string{addrA, addrB} {
		p := "-p " + portal(a) + " -T " + target
		want = append(want, "iscsiadm -m node "+p, "iscsiadm -m node "+p+" -o new",
			"iscsiadm -m node "+p+" -o update -n node.session.initial_login_retry_max -v 1")
	}
	for _, a := range []string{addrA, addrB} {
		want = append(want, "iscsiadm -m session", "iscsiadm -m node -p "+portal(a)+" -T "+target+" --login", "iscsiadm -m session")
	}
	if got := h.run.ranOf("iscsiadm"); !reflect.DeepEqual(got, want) {
		t.Errorf("the commands of iscsiadm:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := h.run.ranOf("mkfs.ext4"); len(got) != 1 {
		t.Errorf("the formats: %q, want one", got)
	}
	onlyMountOf(t, h, path, target)
	if got := h.sessionsOf(target); !reflect.DeepEqual(got, []string{portal(addrA), portal(addrB)}) {
		t.Errorf("the sessions: %q", got)
	}
}

// A publish context without a port and a LUN stands for port 3260 and LUN
// 0.
func TestStageTakesPort3260AndLUN0WhenTheContextHasNone(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	req := stageRequest(volumeID, path, addrA)
	delete(req.PublishContext, "port")
	delete(req.PublishContext, "lun")

	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if got := h.run.ranOf("iscsiadm"); !slices.Contains(got, "iscsiadm -m node -p "+portal(addrA)+" -T "+targetOf(volumeID)+" --login") {
		t.Errorf("no login at %s: %q", portal(addrA), got)
	}
	onlyMountOf(t, h, path, targetOf(volumeID))
}

// A publish context without addresses or without an IQN answers
// InvalidArgument, and no command runs.
func TestStageWithoutAddressesOrIQN(t *testing.T) {
	for what, key := range map[string]string{"no addresses": "addrs", "no IQN": "iqn"} {
		h := newFakeHost(t)
		np := h.plugin()
		req := stageRequest(volumeID, filepath.Join(t.TempDir(), "globalmount"), addrA)
		delete(req.PublishContext, key)
		wantCode(t, what, stage(t, np, req), codes.InvalidArgument)
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("%s: commands ran: %v", what, got)
		}
	}
}

// When the node record of no address can be made, the stage answers
// Internal, and names each address with the command that failed and its
// output. It logs in nowhere and mounts nothing.
func TestStageFailsWhenNoNodeRecordIsMade(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name == "iscsiadm" && slices.Contains(c.Args, "new") {
			return fakeReply{Out: "iscsiadm: Could not create new interface\n", Exit: 6}, true
		}
		return fakeReply{}, false
	}

	err := stage(t, np, stageRequest(volumeID, path, addrA, addrB))
	wantCode(t, "no record", err, codes.Internal,
		addrA+":3260: iscsiadm -m node -p "+portal(addrA)+" -T "+target+" -o new: exit status 6: iscsiadm: Could not create new interface",
		addrB+":3260: iscsiadm -m node -p "+portal(addrB)+" -T "+target+" -o new: exit status 6")
	for _, c := range h.run.ranOf("iscsiadm") {
		if strings.HasSuffix(c, "--login") {
			t.Errorf("a login ran: %s", c)
		}
	}
	noDiscovery(t, h)
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("the staging path holds %+v", at)
	}
}

// When no address logs in, through all seven rounds, the stage answers
// Internal and names every address with its login and its output. The
// staging path holds no mount, and no session or node record of the target
// stays: stage 5 cleans them up (question 170).
func TestStageFailsWhenNoAddressLogsIn(t *testing.T) {
	shortRounds(t)
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name == "iscsiadm" && slices.Contains(c.Args, "--login") {
			return fakeReply{Out: "iscsiadm: Login failed to authorize\n", Exit: 24}, true
		}
		return fakeReply{}, false
	}

	err := stage(t, np, stageRequest(volumeID, path, addrA, addrB, addrC))
	var parts []string
	for _, a := range []string{addrA, addrB, addrC} {
		parts = append(parts, a+":3260: iscsiadm -m node -p "+portal(a)+" -T "+target+" --login: exit status 24: iscsiadm: Login failed to authorize")
	}
	wantCode(t, "no login", err, codes.Internal, parts...)
	for _, a := range []string{addrA, addrB, addrC} {
		n := 0
		for _, c := range h.run.ranOf("iscsiadm") {
			if c == "iscsiadm -m node -p "+portal(a)+" -T "+target+" --login" {
				n++
			}
		}
		if n != loginRounds {
			t.Errorf("%s: %d logins, want %d", a, n, loginRounds)
		}
	}
	noDiscovery(t, h)
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("the staging path holds %+v", at)
	}
	if s, r := h.sessionsOf(target), h.recordsOf(target); len(s) != 0 || len(r) != 0 {
		t.Errorf("sessions %q and node records %q stayed", s, r)
	}
}

// A round tries every address: when every login fails in the first round,
// and one address logs in at the second, the second round still tries the
// others, and the stage mounts once.
func TestStageLogsInAtTheSecondRound(t *testing.T) {
	shortRounds(t)
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	tries := map[string]int{}
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name != "iscsiadm" || !slices.Contains(c.Args, "--login") {
			return fakeReply{}, false
		}
		p := readISCSIADM(c.Args).portal
		tries[p]++
		if p == portal(addrA) && tries[p] > 1 {
			return fakeReply{}, false
		}
		return fakeReply{Out: "iscsiadm: connection timed out\n", Exit: 8}, true
	}

	if err := stage(t, np, stageRequest(volumeID, path, addrA, addrB)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if tries[portal(addrA)] != 2 || tries[portal(addrB)] != 2 {
		t.Errorf("the logins: %v, want two at each address", tries)
	}
	if got := h.run.ranOf("mount"); len(got) != 1 {
		t.Errorf("the mounts: %q, want one", got)
	}
	onlyMountOf(t, h, path, target)
}

// An iscsiadm that cannot be run fails the stage as a command that fails:
// Internal, with the command, and nothing mounted.
func TestStageWhenIscsiadmCannotRun(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Missing: true}, c.Name == "iscsiadm"
	}

	err := stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "no iscsiadm", err, codes.Internal, "iscsiadm -m node -p "+portal(addrA)+" -T "+targetOf(volumeID)+":")
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("the staging path holds %+v", at)
	}
}

// A stage sent again after one that succeeded answers OK from the mount of
// its volume: it runs no iscsiadm command, makes no file system and
// mounts nothing, and the sessions stay as they were (Testing step 15).
func TestStageSentAgainRunsNoIscsiadm(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	req := stageRequest(volumeID, path, addrA, addrB)
	if err := stage(t, np, req); err != nil {
		t.Fatalf("the first stage: %v", err)
	}
	h.run.forget()

	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage sent again: %v", err)
	}
	if got := h.run.ranOf("iscsiadm", "mount", "mkfs.ext4", "fsck"); len(got) != 0 {
		t.Errorf("the stage sent again ran %q", got)
	}
	onlyMountOf(t, h, path, target)
	if got := h.sessionsOf(target); !reflect.DeepEqual(got, []string{portal(addrA), portal(addrB)}) {
		t.Errorf("the sessions: %q", got)
	}
}

// stagedVolume gives the host the state that a stage of the volume at path
// leaves: a node record and a session at addrA, and an ext4 mount of its
// disk at path, with the options given.
func stagedVolume(t *testing.T, h *fakeHost, path, opts, super string) *fakeSession {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	target := targetOf(volumeID)
	v := h.volume(target)
	v.fs, v.fsSize = "ext4", v.size
	s := h.login(portal(addrA), target)
	h.mountAt(path, s.disk, "", opts, super)
	return s
}

// A staging path that holds a mount whose device is gone holds the stale
// mount of the volume: its session was logged out while it was mounted.
// The stage unmounts it before any iscsiadm, logs in again and mounts the
// volume's new device (Testing step 30).
func TestStageUnmountsAStaleMount(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	s := stagedVolume(t, h, path, "rw,relatime", "rw")
	h.logout(s)

	if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	ran := h.run.ran()
	if len(ran) == 0 || ran[0].String() != "umount "+path {
		t.Errorf("the first command is not the unmount of the staging path: %v", ran)
	}
	onlyMountOf(t, h, path, target)
	if got := h.mountsAt(path); got[0].Minor == s.disk.minor {
		t.Errorf("the staging path holds the old device %d:%d", got[0].Major, got[0].Minor)
	}
	if got := h.run.ranOf("mkfs.ext4"); len(got) != 0 {
		t.Errorf("the stage formatted the volume: %q", got)
	}
}

// A stale mount that does not come off answers Internal with the error of
// the unmount, and the stage runs no iscsiadm.
func TestStageWhenAStaleMountDoesNotComeOff(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	s := stagedVolume(t, h, path, "rw,relatime", "rw")
	h.logout(s)
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Out: "umount: " + path + ": target is busy.\n", Exit: 32}, c.Name == "umount"
	}

	err := stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "a busy stale mount", err, codes.Internal, path, "target is busy")
	if got := h.run.ranOf("iscsiadm"); len(got) != 0 {
		t.Errorf("iscsiadm ran: %q", got)
	}
	if at := h.mountsAt(path); len(at) != 1 {
		t.Errorf("the staging path holds %d mounts, want the stale one", len(at))
	}
}

// Each look at the staging path unmounts one stale mount at most. When
// another stale mount comes each time, the stage gives up after one look
// more than the mounts that the path held, and answers Internal with the
// path.
func TestStageGivesUpWhenStaleMountsKeepComing(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	s := stagedVolume(t, h, path, "rw,relatime", "rw")
	h.logout(s)
	old := s.disk
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name != "umount" {
			return fakeReply{}, false
		}
		// another call mounts the stale device again meanwhile
		h.mu.Lock()
		defer h.mu.Unlock()
		h.node.add(&fakeMount{Major: old.major, Minor: old.minor, Root: "/", Point: path,
			Opts: "rw,relatime", FsType: "ext4", Source: "/dev/" + old.name, Super: "rw"})
		h.writeTables()
		return fakeReply{}, true
	}

	err := stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "stale mounts that keep coming", err, codes.Internal, path)
	if got := h.run.ranOf("umount"); len(got) != 2 {
		t.Errorf("the unmounts: %q, want 2", got)
	}
	if got := h.run.ranOf("iscsiadm"); len(got) != 0 {
		t.Errorf("iscsiadm ran: %q", got)
	}
}

// A staging path that holds another device that exists, or a mount of
// device number 0 that is not the volume's, answers AlreadyExists: the
// mount stays, and no iscsiadm runs.
func TestStageOfAPathThatHoldsAnotherDevice(t *testing.T) {
	for _, c := range []struct {
		what  string
		mount func(h *fakeHost, path string)
	}{
		{"a disk of another target", func(h *fakeHost, path string) {
			s := h.login(portal(addrA), targetOf("v_other"))
			h.volume(targetOf("v_other")).fs = "ext4"
			h.mountAt(path, s.disk, "", "rw,relatime", "rw")
		}},
		{"another LUN of the volume's target", func(h *fakeHost, path string) {
			s := h.login(portal(addrA), targetOf(volumeID))
			h.mountAt(path, h.addLUN(s, "1"), "", "rw,relatime", "rw")
		}},
		{"a disk that no session holds", func(h *fakeHost, path string) {
			h.mountAt(path, h.localDisk(), "", "rw,relatime", "rw")
		}},
		{"a tmpfs", func(h *fakeHost, path string) {
			h.mountOther(&h.node, path, "tmpfs", "tmpfs")
		}},
		{"a btrfs of another target", func(h *fakeHost, path string) {
			s := h.login(portal(addrA), targetOf("v_other"))
			h.volume(targetOf("v_other")).fs = "btrfs"
			h.mountAt(path, s.disk, "", "rw,relatime", "rw")
		}},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		c.mount(h, path)
		before := h.mountsAt(path)

		err := stage(t, np, stageRequest(volumeID, path, addrA))
		wantCode(t, c.what, err, codes.AlreadyExists, path)
		if got := h.run.ranOf("iscsiadm", "umount", "mount"); len(got) != 0 {
			t.Errorf("%s: the stage ran %q", c.what, got)
		}
		if got := h.mountsAt(path); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: the mounts changed: %+v, were %+v", c.what, got, before)
		}
	}
}

// A mount of the volume's own device whose staging path cannot be read, a
// corrupted mount, answers Internal, names the path and its error, and
// is not unmounted: the stage unmounts only a mount whose device is gone.
func TestStageOfACorruptedMountOfTheVolume(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a path that root cannot read cannot be made")
	}
	h := newFakeHost(t)
	np := h.plugin()
	locked := filepath.Join(t.TempDir(), "locked")
	path := filepath.Join(locked, "globalmount")
	stagedVolume(t, h, path, "rw,relatime", "rw")
	// the check of the path answers EACCES, which the mount library takes
	// for a corrupted mount, as it takes the EIO of a stale XFS
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	err := stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "a corrupted mount", err, codes.Internal, path, "permission denied")
	if got := h.run.ranOf("iscsiadm", "umount", "mount"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
}

// A mount of the volume whose file system turned read-only by itself, rw
// among the options of the mount and ro among those of its file system,
// answers Internal. One that its flags made read-only, ro among the
// options of the mount, is the volume's mount of a read-only stage.
func TestStageOfAFileSystemThatTurnedReadOnly(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	stagedVolume(t, h, path, "rw,relatime", "ro")
	err := stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "read-only by itself", err, codes.Internal, path)
	if got := h.run.ranOf("iscsiadm", "umount", "mount"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}

	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	stagedVolume(t, h, path, "ro,relatime", "ro")
	req := stageRequest(volumeID, path, addrA)
	req.VolumeCapability = capability("ext4", csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY)
	if err := stage(t, np, req); err != nil {
		t.Errorf("read-only by its access mode: %v", err)
	}
	if got := h.run.ranOf("iscsiadm", "umount", "mount"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
}

// A mount of device number 0, as btrfs shows, is the volume's when its
// source is the disk that a link of the volume's target resolves to: the
// stage sent again answers OK, and runs no iscsiadm.
func TestStageOfAMountOfDeviceNumber0(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	target := targetOf(volumeID)
	h.volume(target).fs = "btrfs"
	s := h.login(portal(addrA), target)
	h.mountAt(path, s.disk, "", "rw,relatime", "rw")
	if at := h.mountsAt(path); at[0].Major != 0 {
		t.Fatalf("the btrfs mount shows %d:%d", at[0].Major, at[0].Minor)
	}
	req := stageRequest(volumeID, path, addrA)
	req.VolumeCapability = capability("", csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER)
	req.PublishContext["fs_type"] = "undefined"

	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if got := h.run.ranOf("iscsiadm", "umount", "mount", "mkfs.ext4"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
}

// Where mounts are stacked at the staging path, the stage takes the one on
// top: the volume's mount under another device's answers AlreadyExists, and
// the volume's mount over another device's answers OK.
func TestStageTakesTheMountOnTop(t *testing.T) {
	for _, volumeOnTop := range []bool{false, true} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		other := h.localDisk()
		target := targetOf(volumeID)
		v := h.volume(target)
		v.fs, v.fsSize = "ext4", v.size
		s := h.login(portal(addrA), target)
		if volumeOnTop {
			h.mountAt(path, other, "", "rw,relatime", "rw")
			h.mountAt(path, s.disk, "", "rw,relatime", "rw")
		} else {
			h.mountAt(path, s.disk, "", "rw,relatime", "rw")
			h.mountAt(path, other, "", "rw,relatime", "rw")
		}

		err := stage(t, np, stageRequest(volumeID, path, addrA))
		if volumeOnTop && err != nil {
			t.Errorf("the volume on top: %v", err)
		}
		if !volumeOnTop {
			wantCode(t, "another disk on top", err, codes.AlreadyExists, path)
		}
		if got := h.run.ranOf("iscsiadm", "umount", "mount"); len(got) != 0 {
			t.Errorf("volume on top %t: the stage ran %q", volumeOnTop, got)
		}
	}
}

// The stage reads the mountpoints of the node's table with the escapes of
// Linux decoded in one pass: a path with a space, and a directory whose
// name holds a backslash and 040 as they are, are two paths.
func TestStagingPathsDecodedInOnePass(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	dir := t.TempDir()
	spaced := filepath.Join(dir, "a b")
	literal := filepath.Join(dir, `a\040b`)
	stagedVolume(t, h, spaced, "rw,relatime", "rw")
	if err := os.MkdirAll(literal, 0o755); err != nil {
		t.Fatal(err)
	}
	h.mountOther(&h.node, literal, "tmpfs", "tmpfs")

	for path, fs := range map[string]string{spaced: "ext4", literal: "tmpfs"} {
		layers, err := stagingLayers(path)
		if err != nil || len(layers) != 1 || layers[0].FsType != fs {
			t.Errorf("the mounts at %q: %+v, %v; want one of %s", path, layers, err, fs)
		}
	}
	if err := stage(t, np, stageRequest(volumeID, spaced, addrA)); err != nil {
		t.Errorf("the stage at %q: %v", spaced, err)
	}
	wantCode(t, "the stage at the literal path", stage(t, np, stageRequest(volumeID, literal, addrA)), codes.AlreadyExists)
	if got := h.run.ranOf("iscsiadm", "umount", "mount"); len(got) != 0 {
		t.Errorf("the stages ran %q", got)
	}
}

// The error of iscsiadm keeps its exit status, which the stage and the
// unstage read; one that could not be run has none.
func TestIscsiadmExitCode(t *testing.T) {
	h := newFakeHost(t)
	_, err := iscsiadm(context.Background(), "-m", "session")
	if got := iscsiadmExitCode(err); got != iscsiErrNoObjsFound {
		t.Errorf("no session: exit code %d, error %v", got, err)
	}
	h.intercept = func(c fakeCall) (fakeReply, bool) { return fakeReply{Missing: true}, true }
	_, err = iscsiadm(context.Background(), "-m", "session")
	if got := iscsiadmExitCode(err); err == nil || got != -1 {
		t.Errorf("no iscsiadm: exit code %d, error %v", got, err)
	}
}
