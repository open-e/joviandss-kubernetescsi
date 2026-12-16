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
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"google.golang.org/grpc/codes"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// The tests of impl_plugin_node_unstage_logs_out (stage 5): the unmounts of
// the staging path, the owner of each mount checked before its unmount
// (questions 147, 154 to 156 and 168), the attempts of question 124 and the
// processes that hold a mount, and the logout of the one target whose whole
// name is the node's prefix, ':' and the hash of the volume ID (question
// 132), in the iSCSI build; and the attempts of the NFS build, which runs
// no iscsiadm (question 13).

// otherID is a volume other than the one of volumeID.
const otherID = "v_pvc-2"

// otherPrefix is an IQN prefix other than the node's.
const otherPrefix = "iqn.2025-01.com.example"

// unmountSettings sets --unmountattempts, the second between two refused
// unmounts and the second before a forced one.
func unmountSettings(t *testing.T, attempts int, pause, timeout time.Duration) {
	sa, sp, st := jcom.UnmountAttempts, unmountPause, unmountTimeout
	jcom.UnmountAttempts, unmountPause, unmountTimeout = attempts, pause, timeout
	t.Cleanup(func() { jcom.UnmountAttempts, unmountPause, unmountTimeout = sa, sp, st })
}

// refuseUmount makes every umount fail, as on a mount that a process holds.
func refuseUmount(c fakeCall) (fakeReply, bool) {
	return fakeReply{Out: "umount: " + c.Args[len(c.Args)-1] + ": target is busy.\n", Exit: 32}, c.Name == "umount"
}

// mountedDisk gives the host a session and a node record of target at the
// portal of addr, as a stage leaves them, and mounts the disk of the
// session at path, on top of what is there, with the file system fs.
func mountedDisk(t *testing.T, h *fakeHost, path, addr, target, fs string) (*fakeSession, *fakeMount) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	v := h.volume(target)
	h.mu.Lock()
	v.fs, v.fsSize = fs, v.size
	h.mu.Unlock()
	s := h.login(portal(addr), target)
	return s, h.mountAt(path, s.disk, fs, "rw,relatime", "rw")
}

// dev names the device number of a mount.
func dev(m fakeMount) string { return fmt.Sprintf("%d:%d", m.Major, m.Minor) }

// devs names the device numbers of mounts, the visible one first.
func devs(ms []fakeMount) (out []string) {
	for _, m := range ms {
		out = append(out, dev(m))
	}
	return out
}

// indexOf returns the place of each call that match accepts among the
// calls that ran.
func indexOf(h *fakeHost, match func(c fakeCall) bool) (at []int) {
	for i, c := range h.run.ran() {
		if match(c) {
			at = append(at, i)
		}
	}
	return at
}

// isUmount and isCleanup tell an unmount, and a logout or a delete of a
// node record.
func isUmount(c fakeCall) bool { return c.Name == "umount" }

func isCleanup(c fakeCall) bool {
	a := readISCSIADM(c.Args)
	return c.Name == "iscsiadm" && (a.logout || a.op == "delete")
}

// wantNothingRan fails the test when an unmount, a logout or a delete of a
// node record ran.
func wantNothingRan(t *testing.T, what string, h *fakeHost) {
	t.Helper()
	if got := h.run.ranOf("umount"); len(got) != 0 {
		t.Errorf("%s: the unstage ran %q", what, got)
	}
	if got := cleanupsRan(h); len(got) != 0 {
		t.Errorf("%s: the unstage ran %q", what, got)
	}
}

// Once a volume staged at two portals is unstaged, its mount is gone, and
// the node holds no session to its target and no node record of it: the
// unstage unmounts first, lists the sessions and the node records, logs
// out at each portal and deletes each record. A target whose name ends
// with the same hash under another prefix keeps its sessions and records
// at both portals, and so does another volume's target. The unstage sent
// again answers OK and runs no unmount, logout or delete (Testing steps 14
// and 33, question 132).
func TestUnstageLogsOutOfItsTarget(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	if err := stage(t, np, stageRequest(volumeID, path, addrA, addrB)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	twin := jcom.TargetName(otherPrefix, volumeID)
	h.login(portal(addrA), twin)
	h.login(portal(addrB), twin)
	other := targetOf(otherID)
	h.login(portal(addrA), other)
	h.run.forget()

	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Fatalf("the unstage: %v", err)
	}
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("the staging path holds %+v", at)
	}
	wantNoneOf(t, "the unstage", h, target)
	if got, want := cleanupsOf(h, target), []string{"delete " + portal(addrA), "delete " + portal(addrB),
		"logout " + portal(addrA), "logout " + portal(addrB)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the cleanup of the target: %q, want %q", got, want)
	}
	wantKept(t, "the target of another prefix", h, twin, portals(addrA, addrB), portals(addrA, addrB))
	wantKept(t, "another volume's target", h, other, portals(addrA), portals(addrA))
	if got := cleanupsOf(h, twin); len(got) != 0 {
		t.Errorf("the target of another prefix: %q", got)
	}
	ran := h.run.ran()
	if len(ran) < 3 || ran[0].String() != "umount "+path || ran[1].String() != "iscsiadm -m session" || ran[2].String() != "iscsiadm -m node" {
		t.Errorf("the unstage ran %v, want the unmount, then the lists of sessions and of node records", ran)
	}
	for _, c := range ran[3:] {
		if a := readISCSIADM(c.Args); c.Name != "iscsiadm" || a.target != target || !(a.logout || a.op == "delete") {
			t.Errorf("the unstage ran %s", c)
		}
	}
	if logouts, deletes := indexOf(h, func(c fakeCall) bool { return readISCSIADM(c.Args).logout }),
		indexOf(h, func(c fakeCall) bool { return readISCSIADM(c.Args).op == "delete" }); len(logouts) != 2 || len(deletes) != 2 ||
		slices.Max(logouts) > slices.Min(deletes) {
		t.Errorf("a node record was deleted before a logout: %v", ran)
	}

	h.run.forget()
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Errorf("the unstage sent again: %v", err)
	}
	wantNothingRan(t, "the unstage sent again", h)
}

// An unstage of a volume that is not staged answers OK: with no staging
// path, with an empty one, and on a node with no session or no node record
// at all, which iscsiadm answers with exit status 21; another target's
// session and record stay (Testing step 14).
func TestUnstageOfAVolumeThatIsNotStaged(t *testing.T) {
	for _, made := range []bool{false, true} {
		for _, others := range []bool{false, true} {
			h := newFakeHost(t)
			np := h.plugin()
			path := filepath.Join(t.TempDir(), "globalmount")
			if made {
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if others {
				h.login(portal(addrA), targetOf(otherID))
			}
			what := fmt.Sprintf("path made %t, another target %t", made, others)
			if err := unstageWith(call(t), np, volumeID, path); err != nil {
				t.Errorf("%s: %v", what, err)
			}
			if got, want := h.run.ranOf("iscsiadm", "umount"), []string{"iscsiadm -m session", "iscsiadm -m node"}; !reflect.DeepEqual(got, want) {
				t.Errorf("%s: the unstage ran %q, want %q", what, got, want)
			}
			if others {
				wantKept(t, what, h, targetOf(otherID), portals(addrA), portals(addrA))
			}
		}
	}
}

// The unstage logs out where a session of the target is, and deletes every
// node record of it, one without a session included.
func TestUnstageDeletesARecordWithoutASession(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	mountedDisk(t, h, path, addrB, target, "ext4")
	h.record(portal(addrA), target)
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Fatalf("the unstage: %v", err)
	}
	if got, want := cleanupsOf(h, target), []string{"delete " + portal(addrA), "delete " + portal(addrB),
		"logout " + portal(addrB)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the cleanup %q, want %q", got, want)
	}
	wantNoneOf(t, "the unstage", h, target)
}

// A step of the logout that fails answers Internal, with its command and
// its output, after the unmount: the list of the sessions, the list of the
// node records, a logout, which stops the cleanup before any delete, and a
// delete.
func TestUnstageWhoseIscsiadmFails(t *testing.T) {
	for _, c := range []struct {
		what    string
		match   func(a iscsiadmArgs) bool
		command string
		deletes bool // whether a delete ran
	}{
		{"the list of sessions", func(a iscsiadmArgs) bool { return a.mode == "session" }, "iscsiadm -m session", false},
		{"the list of node records", func(a iscsiadmArgs) bool { return a.mode == "node" && a.portal == "" }, "iscsiadm -m node", false},
		{"a logout", func(a iscsiadmArgs) bool { return a.logout }, "--logout", false},
		{"a delete", func(a iscsiadmArgs) bool { return a.op == "delete" }, "-o delete", true},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		mountedDisk(t, h, path, addrA, targetOf(volumeID), "ext4")
		h.intercept = func(fc fakeCall) (fakeReply, bool) {
			return fakeReply{Out: "iscsiadm: initiator reported error (4 - encountered connection failure)\n", Exit: 4},
				fc.Name == "iscsiadm" && c.match(readISCSIADM(fc.Args))
		}
		err := unstageWith(call(t), np, volumeID, path)
		wantCode(t, c.what, err, codes.Internal, c.command, "encountered connection failure")
		if at := h.mountsAt(path); len(at) != 0 {
			t.Errorf("%s: the staging path holds %+v", c.what, at)
		}
		deleted := len(indexOf(h, func(fc fakeCall) bool { return readISCSIADM(fc.Args).op == "delete" })) > 0
		if deleted != c.deletes {
			t.Errorf("%s: a delete ran %t, want %t", c.what, deleted, c.deletes)
		}
	}
}

// The target is named by the node's flag --iqnprefix: with a prefix other
// than the default, the unstage logs out of the target of that prefix, and
// the target of the default prefix with the same hash keeps its session and
// its record (question 132).
func TestUnstageTakesTheNodesPrefix(t *testing.T) {
	h := newFakeHost(t)
	jcom.IqnPrefix = otherPrefix
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	if target != jcom.TargetName(otherPrefix, volumeID) {
		t.Fatalf("the target %s", target)
	}
	if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	twin := jcom.TargetName(jcom.DefaultIqnPrefix, volumeID)
	h.login(portal(addrA), twin)
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Fatalf("the unstage: %v", err)
	}
	wantNoneOf(t, "the unstage", h, target)
	wantKept(t, "the target of the default prefix", h, twin, portals(addrA), portals(addrA))
}

// Stacked mounts of the volume at a path with a space, and at one whose
// name holds a backslash and 040 as they are, which mountinfo writes as
// \134040: one unstage, with --unmountattempts=1, unmounts each layer of
// the path asked for, the visible one first, with umount of that path
// alone, and logs out once the last layer of the volume is off; the mount
// of another volume at the other path stays. The unstage sent again
// answers OK and unmounts nothing (Testing step 32, question 154, and the
// regression bullet of stacked mounts of the stage 7 item).
func TestUnstageRemovesEveryLayerOfTheVolume(t *testing.T) {
	unmountSettings(t, 1, time.Millisecond, time.Second)
	dir := t.TempDir()
	spaced, literal := filepath.Join(dir, "a b"), filepath.Join(dir, `a\040b`)
	for _, c := range []struct{ path, other string }{{spaced, literal}, {literal, spaced}} {
		h := newFakeHost(t)
		np := h.plugin()
		target, other := targetOf(volumeID), targetOf(otherID)
		_, low := mountedDisk(t, h, c.path, addrA, target, "ext4")
		_, high := mountedDisk(t, h, c.path, addrB, target, "ext4")
		_, b := mountedDisk(t, h, c.other, addrC, other, "ext4")
		var tops []string
		h.intercept = func(fc fakeCall) (fakeReply, bool) {
			if fc.Name == "umount" {
				if at := h.mountsAt(c.path); len(at) > 0 {
					tops = append(tops, dev(at[0]))
				}
			}
			return fakeReply{}, false
		}

		if err := unstageWith(call(t), np, volumeID, c.path); err != nil {
			t.Errorf("%q: the unstage: %v", c.path, err)
			continue
		}
		if got, want := h.run.ranOf("umount"), []string{"umount " + c.path, "umount " + c.path}; !reflect.DeepEqual(got, want) {
			t.Errorf("%q: the unmounts %q, want %q", c.path, got, want)
		}
		if want := []string{dev(*high), dev(*low)}; !reflect.DeepEqual(tops, want) {
			t.Errorf("%q: the unmounts took %q, want %q", c.path, tops, want)
		}
		umounts, cleanups := indexOf(h, isUmount), indexOf(h, isCleanup)
		if len(cleanups) == 0 || len(umounts) == 0 || slices.Min(cleanups) < slices.Max(umounts) {
			t.Errorf("%q: the logout came before the last unmount: %v", c.path, h.run.ran())
		}
		if got := cleanupsOf(h, target); !reflect.DeepEqual(got, []string{"delete " + portal(addrA), "delete " + portal(addrB),
			"logout " + portal(addrA), "logout " + portal(addrB)}) {
			t.Errorf("%q: the cleanup %q", c.path, got)
		}
		if at := h.mountsAt(c.path); len(at) != 0 {
			t.Errorf("%q: the path holds %+v", c.path, at)
		}
		if at := h.mountsAt(c.other); len(at) != 1 || at[0].ID != b.ID {
			t.Errorf("%q: the other path holds %+v", c.other, at)
		}
		wantKept(t, "the other volume", h, other, portals(addrC), portals(addrC))

		h.intercept = nil
		h.run.forget()
		if err := unstageWith(call(t), np, volumeID, c.path); err != nil {
			t.Errorf("%q: the unstage sent again: %v", c.path, err)
		}
		wantNothingRan(t, "the unstage sent again", h)
	}
}

// Only a refused unmount counts as an attempt: with --unmountattempts=2,
// two layers of the volume whose first unmount is refused come off, and
// the unstage answers OK (question 154).
func TestUnstageCountsRefusedUnmountsAlone(t *testing.T) {
	unmountSettings(t, 2, time.Millisecond, time.Second)
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	mountedDisk(t, h, path, addrA, targetOf(volumeID), "ext4")
	mountedDisk(t, h, path, addrB, targetOf(volumeID), "ext4")
	refused := false
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name == "umount" && !refused {
			refused = true
			return refuseUmount(c)
		}
		return fakeReply{}, false
	}
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Fatalf("the unstage: %v", err)
	}
	if got := h.run.ranOf("umount"); len(got) != 3 {
		t.Errorf("the unmounts %q, want three", got)
	}
	wantNoneOf(t, "the unstage", h, targetOf(volumeID))
}

// The owner of each mount is checked before its unmount (questions 147, 155
// and 156). A stack of the volume A, another volume B, a stale mount of A,
// a disk that no session holds and a tmpfs, the visible layer last: with B
// alone the unstage unmounts nothing and answers OK; with A above B, it
// unmounts A alone and answers OK, and the unstage sent again leaves B; a
// stale A above B goes, and B stays. Where B covers A, also once the top A
// is off, and where the owner of the mount on top cannot be told, the call
// answers Internal and names the path, the mount and its owner or why it
// cannot be told, and runs no further unmount, no logout and no delete. B
// keeps its mount, its session and its record in every case, and the
// cleanup touches A's target alone.
func TestUnstageChecksTheOwnerOfEachMount(t *testing.T) {
	unmountSettings(t, 2, time.Millisecond, time.Second)
	for _, c := range []struct {
		layers  []string
		umounts int
		code    codes.Code
		parts   []string // the message names them, and the path
	}{
		{[]string{"B"}, 0, codes.OK, nil},
		{[]string{"B", "A"}, 1, codes.OK, nil},
		{[]string{"B", "stale A"}, 1, codes.OK, nil},
		{[]string{"A", "B"}, 0, codes.Internal, []string{"is another volume's", "/dev/", targetOf(otherID)}},
		{[]string{"A", "B", "A"}, 1, codes.Internal, []string{"is another volume's", targetOf(otherID)}},
		{[]string{"A", "local disk"}, 0, codes.Internal, []string{"cannot be told", "belongs to no iSCSI session"}},
		{[]string{"A", "tmpfs"}, 0, codes.Internal, []string{"cannot be told", "tmpfs", "is no disk"}},
	} {
		what := strings.Join(c.layers, ", ")
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		target, other := targetOf(volumeID), targetOf(otherID)
		// A's target has a session and a record whatever is mounted
		h.login(portal(addrA), target)
		for _, l := range c.layers {
			switch l {
			case "A":
				mountedDisk(t, h, path, addrA, target, "ext4")
			case "stale A":
				s, _ := mountedDisk(t, h, path, addrA, target, "ext4")
				h.forget(s.disk)
			case "B":
				mountedDisk(t, h, path, addrB, other, "ext4")
			case "local disk":
				h.mountAt(path, h.localDisk(), "ext4", "rw,relatime", "rw")
			case "tmpfs":
				h.mountOther(&h.node, path, "tmpfs", "tmpfs")
			}
		}
		before := h.mountsAt(path)

		err := unstageWith(call(t), np, volumeID, path)
		if c.code != codes.OK {
			c.parts = append(c.parts, path)
		}
		wantCode(t, what, err, c.code, c.parts...)
		if got := h.run.ranOf("umount"); len(got) != c.umounts || slices.Contains(got, "umount -f "+path) {
			t.Errorf("%s: the unmounts %q, want %d", what, got, c.umounts)
		}
		if got := h.mountsAt(path); !reflect.DeepEqual(devs(got), devs(before[c.umounts:])) {
			t.Errorf("%s: the path holds %q, want %q", what, devs(got), devs(before[c.umounts:]))
		}
		if slices.Contains(c.layers, "B") {
			wantKept(t, what+": B", h, other, portals(addrB), portals(addrB))
			if got := cleanupsOf(h, other); len(got) != 0 {
				t.Errorf("%s: B's target: %q", what, got)
			}
		}
		if c.code == codes.OK {
			wantNoneOf(t, what, h, target)
		} else if got := cleanupsRan(h); len(got) != 0 {
			t.Errorf("%s: the unstage ran %q", what, got)
		}
		if c.code == codes.OK && slices.Contains(c.layers, "B") {
			h.run.forget()
			if err := unstageWith(call(t), np, volumeID, path); err != nil {
				t.Errorf("%s: the unstage sent again: %v", what, err)
			}
			if got := h.run.ranOf("umount"); len(got) != 0 {
				t.Errorf("%s: the unstage sent again ran %q", what, got)
			}
			if got := h.mountsAt(path); len(got) != 1 || dev(got[0]) != dev(before[len(before)-1]) {
				t.Errorf("%s: after the unstage sent again the path holds %+v", what, got)
			}
		}
	}
}

// The visible mount changes during the unstage. When B comes on top after a
// refused attempt, the last one of --unmountattempts=1, the call answers
// Internal and no retry, forced unmount or logout acts. When the umount of
// A does not end within its second, the unstage looks at the stack again:
// with B on top now it forces nothing and answers Internal; with A or a
// stale A still on top it runs umount -f; with A gone it goes on, and runs
// a plain umount on a second mount of A below; with A still on top but its
// owner no longer known it forces nothing and answers Internal. Neither
// acts on B (question 147).
func TestUnstageWhenTheMountOnTopChanges(t *testing.T) {
	unmountSettings(t, 1, time.Millisecond, 100*time.Millisecond)
	gone := func(h *fakeHost, path string, b *fakeDisk, c fakeCall) fakeReply {
		h.mu.Lock()
		h.node.remove(h.node.at(filepath.Clean(path))[0])
		h.writeTables()
		h.mu.Unlock()
		return fakeReply{Hang: true}
	}
	for _, c := range []struct {
		what   string
		stale  bool
		twice  bool // A is mounted twice at the path
		umount func(h *fakeHost, path string, b *fakeDisk, c fakeCall) fakeReply
		ran    []string // the unmounts, of the path
		code   codes.Code
		left   int // the mounts at the path after an error: B on top of A, or A
	}{
		{"B on top after a refusal", false, false, func(h *fakeHost, path string, b *fakeDisk, c fakeCall) fakeReply {
			h.mountAt(path, b, "ext4", "rw,relatime", "rw")
			r, _ := refuseUmount(c)
			return r
		}, []string{"umount"}, codes.Internal, 2},
		{"B on top during an umount that does not end", false, false, func(h *fakeHost, path string, b *fakeDisk, c fakeCall) fakeReply {
			h.mountAt(path, b, "ext4", "rw,relatime", "rw")
			return fakeReply{Hang: true}
		}, []string{"umount"}, codes.Internal, 2},
		{"A still on top", false, false, func(h *fakeHost, path string, b *fakeDisk, c fakeCall) fakeReply {
			return fakeReply{Hang: true}
		}, []string{"umount", "umount -f"}, codes.OK, 0},
		{"a stale A still on top", true, false, func(h *fakeHost, path string, b *fakeDisk, c fakeCall) fakeReply {
			return fakeReply{Hang: true}
		}, []string{"umount", "umount -f"}, codes.OK, 0},
		{"A gone during the umount", false, false, gone, []string{"umount"}, codes.OK, 0},
		{"A gone during the umount, A below", false, true, gone, []string{"umount", "umount"}, codes.OK, 0},
		{"A still on top, its owner unknown now", false, false, func(h *fakeHost, path string, b *fakeDisk, c fakeCall) fakeReply {
			hostSysBlock = filepath.Join(h.root, "no-sys")
			return fakeReply{Hang: true}
		}, []string{"umount"}, codes.Internal, 1},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		target, other := targetOf(volumeID), targetOf(otherID)
		bs := h.login(portal(addrB), other)
		as, _ := mountedDisk(t, h, path, addrA, target, "ext4")
		if c.twice {
			h.mountAt(path, as.disk, "ext4", "rw,relatime", "rw")
		}
		if c.stale {
			h.forget(as.disk)
		}
		first := true
		h.intercept = func(fc fakeCall) (fakeReply, bool) {
			if fc.Name != "umount" || !first {
				return fakeReply{}, false
			}
			first = false
			return c.umount(h, path, bs.disk, fc), true
		}

		err := unstageWith(call(t), np, volumeID, path)
		wantCode(t, c.what, err, c.code)
		var ran []string
		for _, u := range h.run.ranOf("umount") {
			ran = append(ran, strings.TrimSuffix(u, " "+path))
		}
		if !reflect.DeepEqual(ran, c.ran) {
			t.Errorf("%s: the unmounts %q, want %q", c.what, ran, c.ran)
		}
		if c.code == codes.OK {
			if at := h.mountsAt(path); len(at) != 0 {
				t.Errorf("%s: the path holds %+v", c.what, at)
			}
			wantNoneOf(t, c.what, h, target)
			continue
		}
		at := h.mountsAt(path)
		if len(at) != c.left || dev(at[len(at)-1]) != fmt.Sprintf("%d:%d", as.disk.major, as.disk.minor) ||
			c.left == 2 && dev(at[0]) != fmt.Sprintf("%d:%d", bs.disk.major, bs.disk.minor) {
			t.Errorf("%s: the path holds %+v, want %d mounts, A at the bottom", c.what, at, c.left)
		}
		if got := cleanupsRan(h); len(got) != 0 {
			t.Errorf("%s: the unstage ran %q", c.what, got)
		}
		wantKept(t, c.what+": A", h, target, portals(addrA), portals(addrA))
		wantKept(t, c.what+": B", h, other, portals(addrB), portals(addrB))
	}
}

// A mount whose device is gone from the host's sysfs, at the staging path,
// is the volume's stale mount, after a logout by hand: the unstage
// unmounts it, deletes the record that the logout left and answers OK
// (question 156). A stale mount of device number 0, as btrfs shows, whose
// disk no longer opens, and a sysfs whose directory of devices does not
// read, leave the owner unknown, the stale mount among them: Internal, with
// no unmount, logout or delete.
func TestUnstageOfAStaleMount(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	s, _ := mountedDisk(t, h, path, addrA, target, "ext4")
	h.logout(s)
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Fatalf("the unstage after a logout by hand: %v", err)
	}
	if got, want := h.run.ranOf("umount"), []string{"umount " + path}; !reflect.DeepEqual(got, want) {
		t.Errorf("the unmounts %q, want %q", got, want)
	}
	if got, want := cleanupsOf(h, target), []string{"delete " + portal(addrA)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the cleanup %q, want %q", got, want)
	}
	wantNoneOf(t, "the unstage after a logout by hand", h, target)

	for _, c := range []struct {
		what string
		fs   string
		edit func(h *fakeHost, s *fakeSession)
	}{
		{"a stale btrfs", "btrfs", func(h *fakeHost, s *fakeSession) { h.forget(s.disk) }},
		{"a stale mount, sysfs unread", "ext4", func(h *fakeHost, s *fakeSession) {
			h.forget(s.disk)
			hostSysBlock = filepath.Join(h.root, "no-sys")
		}},
		{"a live mount, sysfs unread", "ext4", func(h *fakeHost, s *fakeSession) {
			hostSysBlock = filepath.Join(h.root, "no-sys")
		}},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		s, _ := mountedDisk(t, h, path, addrA, target, c.fs)
		c.edit(h, s)
		wantCode(t, c.what, unstageWith(call(t), np, volumeID, path), codes.Internal, path, "cannot be told")
		wantNothingRan(t, c.what, h)
		if at := h.mountsAt(path); len(at) != 1 {
			t.Errorf("%s: the path holds %+v", c.what, at)
		}
		wantKept(t, c.what, h, target, portals(addrA), portals(addrA))
	}
}

// With no type named, a disk that holds btrfs is staged with a mount of
// device number 0, whose owner the unstage tells by the disk that its
// source names: the unstage unmounts it, logs out of the volume's target
// and answers OK (kub-testing T35, the regression bullet of btrfs). A
// btrfs of another volume alone at the path stays, and the cleanup touches
// the volume's target alone.
func TestUnstageOfBtrfs(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	holding(h, "btrfs", 1<<30, 1<<30)
	if err := stage(t, np, untyped(stageRequest(volumeID, path, addrA))); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if at := h.mountsAt(path); len(at) != 1 || at[0].Major != 0 {
		t.Fatalf("the staging path holds %+v", at)
	}
	h.run.forget()
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Fatalf("the unstage: %v", err)
	}
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("the staging path holds %+v", at)
	}
	if got, want := cleanupsOf(h, target), []string{"delete " + portal(addrA), "logout " + portal(addrA)}; !reflect.DeepEqual(got, want) {
		t.Errorf("the cleanup %q, want %q", got, want)
	}
	if umounts, cleanups := indexOf(h, isUmount), indexOf(h, isCleanup); len(umounts) != 1 || len(cleanups) == 0 || slices.Min(cleanups) < umounts[0] {
		t.Errorf("the unstage ran %v", h.run.ran())
	}
	wantNoneOf(t, "the unstage", h, target)

	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	h.login(portal(addrA), target)
	mountedDisk(t, h, path, addrB, targetOf(otherID), "btrfs")
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Fatalf("the unstage beside another volume's btrfs: %v", err)
	}
	if got := h.run.ranOf("umount"); len(got) != 0 {
		t.Errorf("the unstage beside another volume's btrfs ran %q", got)
	}
	if at := h.mountsAt(path); len(at) != 1 || at[0].Major != 0 {
		t.Errorf("the path holds %+v", at)
	}
	wantNoneOf(t, "the unstage beside another volume's btrfs", h, target)
	wantKept(t, "another volume's btrfs", h, targetOf(otherID), portals(addrB), portals(addrB))
}

// The unstage compares the staging path that it is sent, made clean, with
// the decoded paths of the node's mount table: a path with a trailing
// slash, a doubled one or a step back unmounts the mount at the path, with
// umount of the clean path; the mount of another volume at a path that
// begins with the same name stays.
func TestUnstageComparesCleanPaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "globalmount")
	for _, sent := range []string{path + "/", dir + "//globalmount", filepath.Join(dir, "x") + "/../globalmount"} {
		h := newFakeHost(t)
		np := h.plugin()
		mountedDisk(t, h, path, addrA, targetOf(volumeID), "ext4")
		_, b := mountedDisk(t, h, path+"2", addrB, targetOf(otherID), "ext4")
		if err := unstageWith(call(t), np, volumeID, sent); err != nil {
			t.Errorf("%q: %v", sent, err)
			continue
		}
		if got, want := h.run.ranOf("umount"), []string{"umount " + path}; !reflect.DeepEqual(got, want) {
			t.Errorf("%q: the unmounts %q, want %q", sent, got, want)
		}
		if at := h.mountsAt(path + "2"); len(at) != 1 || at[0].ID != b.ID {
			t.Errorf("%q: the other path holds %+v", sent, at)
		}
		wantNoneOf(t, sent, h, targetOf(volumeID))
	}
}

// holdOpen gives the host a process, pid 4242 and named app, that maps a
// file of disk d, and another that maps a file of another device.
func holdOpen(h *fakeHost, major, minor int) {
	h.process(4242, "app", []string{mapsLine(major, minor, "/data/db.sqlite")}, nil)
	h.process(77, "sh", []string{mapsLine(major+1, minor, "/usr/lib/libc.so.6")}, nil)
}

// An unmount that stays refused is tried --unmountattempts times, a second
// apart, and after each a Warn line names the path, the attempt, its error
// and the process that holds the mount, by its PID, its command name and
// the file; then the node logs out of the target, deletes its node
// records, and answers Internal, naming the path, the mount, the attempts
// and the process. Once the process ends, the unstage sent again unmounts
// the mount, stale since the logout, and answers OK, and so does the next
// one (Testing step 32, question 124).
func TestUnstageWhoseUnmountIsRefused(t *testing.T) {
	unmountSettings(t, 2, time.Second, time.Second)
	h := newFakeHost(t)
	np, logged := h.pluginLogged()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	s, _ := mountedDisk(t, h, path, addrA, target, "ext4")
	holdOpen(h, s.disk.major, s.disk.minor)
	var at []time.Time
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name == "umount" {
			at = append(at, time.Now())
		}
		return refuseUmount(c)
	}

	err := unstageWith(call(t), np, volumeID, path)
	wantCode(t, "a refused unmount", err, codes.Internal, path, "/dev/"+s.disk.name, "stayed after 2 refused unmounts",
		"target is busy", "pid 4242 (app) /data/db.sqlite", "logged out of target "+target)
	if got, want := h.run.ranOf("umount"), []string{"umount " + path, "umount " + path}; !reflect.DeepEqual(got, want) {
		t.Errorf("the unmounts %q, want %q", got, want)
	}
	if len(at) == 2 && at[1].Sub(at[0]) < 900*time.Millisecond {
		t.Errorf("the attempts came %s apart", at[1].Sub(at[0]))
	}
	warns := logged.of("warning")
	for i, want := range []string{"Unmount 1 of 2 of " + path + " refused", "Unmount 2 of 2 of " + path + " refused"} {
		if i >= len(warns) || !strings.Contains(warns[i], want) || !strings.Contains(warns[i], "target is busy") ||
			!strings.Contains(warns[i], "pid 4242 (app) /data/db.sqlite") || strings.Contains(warns[i], "pid 77") {
			t.Errorf("the Warn lines %q, want %q naming the error and pid 4242 alone", warns, want)
			break
		}
	}
	if umounts, cleanups := indexOf(h, isUmount), indexOf(h, isCleanup); len(cleanups) != 2 || len(umounts) == 0 || slices.Min(cleanups) < slices.Max(umounts) {
		t.Errorf("the unstage ran %v", h.run.ran())
	}
	wantNoneOf(t, "a refused unmount", h, target)

	h.intercept = nil
	h.run.forget()
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Errorf("the unstage once the process ended: %v", err)
	}
	if got := h.run.ranOf("umount"); len(got) != 1 {
		t.Errorf("the unstage once the process ended ran %q", got)
	}
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("the staging path holds %+v", at)
	}
	h.run.forget()
	if err := unstageWith(call(t), np, volumeID, path); err != nil {
		t.Errorf("the unstage of the cleared path: %v", err)
	}
	wantNothingRan(t, "the unstage of the cleared path", h)
}

// --unmountattempts at or below zero is 16 attempts (question 124); with
// no process that holds the mount, the error says so, and with a /proc of
// the host that does not read, it names its error.
func TestUnstageAttemptsByDefault(t *testing.T) {
	for _, setting := range []int{0, -1, 3} {
		if got, want := unmountAttempts(setting), map[int]int{0: 16, -1: 16, 3: 3}[setting]; got != want {
			t.Errorf("--unmountattempts=%d: %d attempts, want %d", setting, got, want)
		}
	}
	unmountSettings(t, 0, time.Millisecond, time.Second)
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	mountedDisk(t, h, path, addrA, targetOf(volumeID), "ext4")
	hostProc = filepath.Join(h.root, "no-proc")
	h.intercept = refuseUmount
	wantCode(t, "--unmountattempts=0", unstageWith(call(t), np, volumeID, path), codes.Internal,
		"stayed after 16 refused unmounts", "unknown (")
	if got := h.run.ranOf("umount"); len(got) != 16 {
		t.Errorf("--unmountattempts=0: %d unmounts, want 16", len(got))
	}

	unmountSettings(t, 1, time.Millisecond, time.Second)
	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	mountedDisk(t, h, path, addrA, targetOf(volumeID), "ext4")
	h.process(77, "sh", []string{mapsLine(250, 1, "/usr/lib/libc.so.6")}, nil)
	h.intercept = refuseUmount
	wantCode(t, "no process holds it", unstageWith(call(t), np, volumeID, path), codes.Internal, "no process found")
}

// The attempts run under the call's context, or 60 seconds for a call
// without a deadline: a call that ends during them, by its deadline or
// canceled, and a call without a deadline whose minute passes, answer
// DeadlineExceeded or Canceled, and run no logout; the mount stays
// (question 124).
func TestUnstageEndsWithItsCall(t *testing.T) {
	for _, c := range []struct {
		what string
		err  error
		code codes.Code
	}{
		{"its deadline", context.DeadlineExceeded, codes.DeadlineExceeded},
		{"canceled", context.Canceled, codes.Canceled},
		{"no deadline", nil, codes.DeadlineExceeded},
	} {
		unmountSettings(t, 16, 100*time.Millisecond, time.Second)
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		target := targetOf(volumeID)
		mountedDisk(t, h, path, addrA, target, "ext4")
		ending := newEndingCall(c.err != nil)
		if c.err == nil {
			shortWait(t, 300*time.Millisecond)
		}
		refusals := 0
		h.intercept = func(fc fakeCall) (fakeReply, bool) {
			if fc.Name == "umount" {
				if refusals++; refusals == 2 && c.err != nil {
					ending.end(c.err)
				}
			}
			return refuseUmount(fc)
		}
		start := time.Now()
		wantCode(t, c.what, unstageWith(ending, np, volumeID, path), c.code)
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s: the unstage took %s", c.what, took)
		}
		if got := cleanupsRan(h); len(got) != 0 {
			t.Errorf("%s: the unstage ran %q", c.what, got)
		}
		if at := h.mountsAt(path); len(at) != 1 {
			t.Errorf("%s: the path holds %+v", c.what, at)
		}
		wantKept(t, c.what, h, target, portals(addrA), portals(addrA))
		ending.end(context.Canceled)
	}
}

// mountHolders names each process of the host's /proc whose current
// directory, root, executable, open file or mapped file is on the device,
// by its PID, its command name and the file; it passes over a process on
// another device, one whose links lead nowhere, and an entry that is no
// process. With none it says so, and with a /proc that does not read it
// names the error.
func TestMountHolders(t *testing.T) {
	h := newFakeHost(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "data")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var st unix.Stat_t
	if err := unix.Stat(dir, &st); err != nil {
		t.Fatal(err)
	}
	major, minor := devNumbers(st.Dev)
	saved := hostProc
	hostProc = filepath.Join(h.root, "no-proc")
	if got := mountHolders(major, minor); !reflect.DeepEqual(got, []string{"unknown (open " + hostProc + ": no such file or directory)"}) {
		t.Errorf("no /proc of the host: %q", got)
	}
	hostProc = saved
	h.process(1001, "cwd", nil, map[string]string{"cwd": dir})
	h.process(1002, "root", nil, map[string]string{"root": dir})
	h.process(1003, "exe", nil, map[string]string{"exe": file})
	h.process(1004, "fd", nil, map[string]string{"fd/3": file})
	h.process(1005, "maps", []string{mapsLine(major+1, minor, "/other"), mapsLine(major, minor, "/lib/x.so")}, nil)
	h.process(1006, "elsewhere", []string{mapsLine(major+1, minor, "/other")}, map[string]string{"cwd": filepath.Join(dir, "gone")})
	if err := os.MkdirAll(filepath.Join(hostProc, "self"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := []string{"pid 1001 (cwd) " + dir, "pid 1002 (root) " + dir, "pid 1003 (exe) " + file,
		"pid 1004 (fd) " + file, "pid 1005 (maps) /lib/x.so"}
	if got := mountHolders(major, minor); !reflect.DeepEqual(got, want) {
		t.Errorf("the holders %q, want %q", got, want)
	}
	if got := mountHolders(major+2, minor); !reflect.DeepEqual(got, []string{"no process found"}) {
		t.Errorf("no holder: %q", got)
	}
}

// The NFS build unstages in the same attempts, and checks no owner: it
// unmounts the share on top until none is left, with umount -f after an
// umount that has not ended within its second; a share that stays refused
// is tried --unmountattempts times, with a Warn line after each naming the
// process that holds it, and the call answers Internal naming the path,
// the share and the process. It runs no iscsiadm (questions 13 and 124).
func TestNFSUnstage(t *testing.T) {
	unmountSettings(t, 2, time.Millisecond, 100*time.Millisecond)
	share := addrA + ":/Pools/Pool-0/v_pvc-1"
	for _, c := range []struct {
		what   string
		shares int
		umount func(c fakeCall) (fakeReply, bool)
		ran    []string
		code   codes.Code
	}{
		{"nothing mounted", 0, nil, nil, codes.OK},
		{"two shares stacked", 2, nil, []string{"umount", "umount"}, codes.OK},
		{"an umount that does not end", 1, func(c fakeCall) (fakeReply, bool) {
			return fakeReply{Hang: true}, c.Name == "umount" && c.Args[0] != "-f"
		}, []string{"umount", "umount -f"}, codes.OK},
		{"a refused unmount", 1, refuseUmount, []string{"umount", "umount"}, codes.Internal},
	} {
		h := newFakeHost(t)
		jcom.PluginProtocol = jcom.NFS
		np, logged := h.pluginLogged()
		path := filepath.Join(t.TempDir(), "globalmount")
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		for range c.shares {
			top := h.mountOther(&h.node, path, "nfs", share)
			h.process(4242, "app", []string{mapsLine(top.Major, top.Minor, "/data/log")}, nil)
		}
		h.intercept = c.umount
		err := unstageWith(call(t), np, volumeID, path)
		var ran []string
		for _, u := range h.run.ranOf("umount") {
			ran = append(ran, strings.TrimSuffix(u, " "+path))
		}
		if !reflect.DeepEqual(ran, c.ran) {
			t.Errorf("%s: the unmounts %q, want %q", c.what, ran, c.ran)
		}
		if got := h.run.ranOf("iscsiadm"); len(got) != 0 {
			t.Errorf("%s: the NFS unstage ran %q", c.what, got)
		}
		if c.code == codes.OK {
			if err != nil {
				t.Errorf("%s: %v", c.what, err)
			}
			if at := h.mountsAt(path); len(at) != 0 {
				t.Errorf("%s: the path holds %+v", c.what, at)
			}
			continue
		}
		wantCode(t, c.what, err, codes.Internal, path, share, "stayed after 2 refused unmounts", "pid 4242 (app) /data/log")
		if warns := logged.of("warning"); len(warns) != 2 || !strings.Contains(warns[1], "Unmount 2 of 2 of "+path+" refused") ||
			!strings.Contains(warns[1], "pid 4242 (app) /data/log") {
			t.Errorf("%s: the Warn lines %q", c.what, warns)
		}
		if at := h.mountsAt(path); len(at) != 1 {
			t.Errorf("%s: the path holds %+v", c.what, at)
		}
	}
}
