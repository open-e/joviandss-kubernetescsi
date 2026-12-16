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
	"sort"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

// The tests of impl_plugin_node_stage_finds_session_waits_for_device_and_mounts
// (stage 5) on the cleanup after a failed stage: every session and node
// record of the volume's target goes, those that the stage found included,
// while the call runs and no mount of the node or of the host uses the
// target (questions 157, 170 and 176); and on the grow of ext4, whose
// failure unmounts the staging path and cleans up (questions 81, 104, 164,
// 168 and 178).

// podMount is the path of a pod's mount of a volume, in the host's table.
func podMount(pod string) string {
	return "/var/lib/kubelet/pods/" + pod + "/volumes/kubernetes.io~csi/pvc-1/mount"
}

// failMount makes every mount fail, as one whose superblock does not read.
func failMount(c fakeCall) (fakeReply, bool) {
	return fakeReply{Out: "mount: /staging: can't read superblock on /dev/sdb.\n", Exit: 32}, c.Name == "mount"
}

// failProbe makes every probe fail.
func failProbe(c fakeCall) (fakeReply, bool) {
	return fakeReply{Out: "blkid: error: cannot read the device\n", Exit: 4}, c.Name == "blkid"
}

// failResize makes every resize2fs fail.
func failResize(c fakeCall) (fakeReply, bool) {
	return fakeReply{Out: "resize2fs: Permission denied to resize filesystem\n", Exit: 1}, c.Name == "resize2fs"
}

// either answers the first of the intercepts that answers.
func either(fs ...func(fakeCall) (fakeReply, bool)) func(fakeCall) (fakeReply, bool) {
	return func(c fakeCall) (fakeReply, bool) {
		for _, f := range fs {
			if r, ok := f(c); ok {
				return r, ok
			}
		}
		return fakeReply{}, false
	}
}

// refuseLoginAt makes the logins at the portal of addr time out.
func refuseLoginAt(addr string) func(fakeCall) (fakeReply, bool) {
	return func(c fakeCall) (fakeReply, bool) {
		if c.Name == "iscsiadm" && slices.Contains(c.Args, "--login") && readISCSIADM(c.Args).portal == portal(addr) {
			return fakeReply{Out: "iscsiadm: Could not login to [iface: default]: connection timed out\n", Exit: 8}, true
		}
		return fakeReply{}, false
	}
}

// cleanupsOf lists, sorted, the logouts and the deletes of node records of
// target that ran, each as "logout <portal>" or "delete <portal>".
func cleanupsOf(h *fakeHost, target string) (out []string) {
	for _, c := range h.run.ran() {
		a := readISCSIADM(c.Args)
		switch {
		case c.Name != "iscsiadm" || a.target != target:
		case a.logout:
			out = append(out, "logout "+a.portal)
		case a.op == "delete":
			out = append(out, "delete "+a.portal)
		}
	}
	sort.Strings(out)
	return out
}

// A mount that fails answers its error, and the stage logs out of every
// session of the target and deletes every node record of it: those that
// it made, of a portal whose login failed too, and those that it found, a
// session and a record that an earlier attempt left, and a record on which
// this attempt opened a session. A session and a record of another target
// stay (Testing step 14, questions 157 and 170).
func TestStageCleansUpAfterAFailedMount(t *testing.T) {
	target := targetOf(volumeID)
	for _, c := range []struct {
		what   string
		before func(h *fakeHost)
	}{
		{"records that the stage made", func(*fakeHost) {}},
		{"a session and records that the stage found", func(h *fakeHost) {
			h.login(portal(addrA), target)
			h.record(portal(addrB), target)
		}},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		h.login(portal(addrA), targetOf("v_other"))
		c.before(h)
		h.intercept = either(refuseLoginAt(addrC), failMount)

		err := stage(t, np, stageRequest(volumeID, path, addrA, addrB, addrC))
		wantCode(t, c.what, err, codes.Internal, "can't read superblock")
		want := []string{"delete " + portal(addrA), "delete " + portal(addrB), "delete " + portal(addrC),
			"logout " + portal(addrA), "logout " + portal(addrB)}
		if got := cleanupsOf(h, target); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the cleanup %q, want %q", c.what, got, want)
		}
		wantNoneOf(t, c.what, h, target)
		wantKept(t, c.what, h, targetOf("v_other"), portals(addrA), portals(addrA))
		if at := h.mountsAt(path); len(at) != 0 {
			t.Errorf("%s: the staging path holds %+v", c.what, at)
		}
	}
}

// When a logout of the cleanup fails, the cleanup stops there: it deletes
// no node record, leaves the rest to the next stage or to the unstage, and
// the error names the failure of the stage and that of the logout.
func TestStageCleanupStopsAtAFailedLogout(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	h.intercept = either(failMount, func(c fakeCall) (fakeReply, bool) {
		a := readISCSIADM(c.Args)
		if c.Name == "iscsiadm" && a.logout && a.portal == portal(addrA) {
			return fakeReply{Out: "iscsiadm: Could not logout of [sid: 1, target: " + target + "]\n", Exit: 3}, true
		}
		return fakeReply{}, false
	})

	err := stage(t, np, stageRequest(volumeID, path, addrA, addrB))
	wantCode(t, "a logout that fails", err, codes.Internal, "can't read superblock",
		"cleanup after the failed stage", "-p "+portal(addrA)+" -T "+target+" --logout: exit status 3", "Could not logout")
	for _, c := range cleanupsOf(h, target) {
		if strings.HasPrefix(c, "delete") {
			t.Errorf("the cleanup went on: %s", c)
		}
	}
	if got := h.recordsOf(target); !reflect.DeepEqual(got, portals(addrA, addrB)) {
		t.Errorf("the node records at %q", got)
	}
	if got := h.sessionsOf(target); !slices.Contains(got, portal(addrA)) {
		t.Errorf("the sessions at %q", got)
	}
}

// A portal whose record asks for several sessions has one, which an
// earlier attempt left; the stage logs in there no more. Another portal
// opens two new sessions. When the stage fails before its mount, while its
// call runs, the cleanup logs out of all three and deletes the records of
// both portals, and a session and a record of another target stay
// (question 170). When the same stage fails by its deadline, no cleanup
// command runs, and the three sessions and both records stay.
func TestStageCleansUpTheSessionsThatItFound(t *testing.T) {
	target := targetOf(volumeID)
	for _, byDeadline := range []bool{false, true} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		h.multiSession(portal(addrA), target, 2)
		h.login(portal(addrA), target)
		h.multiSession(portal(addrB), target, 2)
		h.login(portal(addrA), targetOf("v_other"))
		call := newEndingCall(true)
		var atProbe []string
		h.intercept = func(c fakeCall) (fakeReply, bool) {
			if c.Name != "blkid" {
				return fakeReply{}, false
			}
			atProbe = h.sessionsOf(target)
			if byDeadline {
				go func() {
					time.Sleep(50 * time.Millisecond)
					call.end(context.DeadlineExceeded)
				}()
				return fakeReply{Hang: true}, true
			}
			return failProbe(c)
		}

		err := stageWith(call, np, stageRequest(volumeID, path, addrA, addrB))
		if got := loginsRan(h); !reflect.DeepEqual(got, portals(addrB)) {
			t.Errorf("deadline %t: logins at %q, want only at the second portal", byDeadline, got)
		}
		if want := portals(addrA, addrB, addrB); !reflect.DeepEqual(atProbe, want) {
			t.Errorf("deadline %t: the sessions at the probe %q, want %q", byDeadline, atProbe, want)
		}
		if byDeadline {
			wantCode(t, "a stage that ran out of time", err, codes.DeadlineExceeded)
			if got := cleanupsRan(h); len(got) != 0 {
				t.Errorf("a stage that ran out of time ran %q", got)
			}
			wantKept(t, "a stage that ran out of time", h, target, portals(addrA, addrB, addrB), portals(addrA, addrB))
			continue
		}
		wantCode(t, "a probe that fails", err, codes.Internal, "Unable to read the file system")
		want := []string{"delete " + portal(addrA), "delete " + portal(addrB), "logout " + portal(addrA), "logout " + portal(addrB)}
		if got := cleanupsOf(h, target); !reflect.DeepEqual(got, want) {
			t.Errorf("the cleanup %q, want %q", got, want)
		}
		wantNoneOf(t, "a probe that fails", h, target)
		wantKept(t, "another target", h, targetOf("v_other"), portals(addrA), portals(addrA))
	}
}

// While a pod uses the volume after a restart of the node plugin, through
// a bind of its disk in the host's table, a stage that fails with nothing
// mounted at its staging path answers its error with the reason added,
// and runs neither a logout nor a delete of a record, at either portal. A
// bind that another mount covers keeps the target too, and so do a table
// of the host that does not read and a pod's mount whose owner cannot be
// told. Each stage reads the tables afresh: once the last of them is gone,
// the next failure cleans up, and a bind of another target and its
// session stay (questions 170 and 176).
func TestStageKeepsTheTargetOfAPodsMount(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	s := h.login(portal(addrA), target)
	h.record(portal(addrB), target)
	other := h.login(portal(addrA), targetOf("v_other"))
	pod := h.mountIn(&h.host, podMount("p1"), s.disk, "ext4", "rw,relatime", "rw")
	subpath := "/var/lib/kubelet/pods/p2/volume-subpaths/pvc-1/c/0"
	covered := h.mountIn(&h.host, subpath, s.disk, "ext4", "rw,relatime", "rw")
	h.mountOther(&h.host, subpath, "tmpfs", "tmpfs")
	h.mountIn(&h.host, podMount("p3"), other.disk, "ext4", "rw,relatime", "rw")
	h.intercept = failProbe

	fails := func(what string, parts ...string) {
		t.Helper()
		h.run.forget()
		err := stage(t, np, stageRequest(volumeID, path, addrA, addrB))
		wantCode(t, what, err, codes.Internal, append([]string{"Unable to read the file system"}, parts...)...)
	}
	kept := func(what string) {
		t.Helper()
		if got := cleanupsRan(h); len(got) != 0 {
			t.Errorf("%s: the stage ran %q", what, got)
		}
		wantKept(t, what, h, target, portals(addrA, addrB), portals(addrA, addrB))
	}

	fails("a pod's bind", "keeps its sessions", podMount("p1"))
	kept("a pod's bind")

	h.unmountFrom(&h.host, pod)
	fails("a covered bind", "keeps its sessions", subpath)
	kept("a covered bind")

	h.unmountFrom(&h.host, covered)
	saved := hostMountInfo
	hostMountInfo = filepath.Join(h.root, "no-mountinfo")
	fails("a table that does not read", "keeps its sessions", "do not read")
	kept("a table that does not read")
	hostMountInfo = saved

	third := h.login(portal(addrA), targetOf("v_third"))
	if err := os.Remove(filepath.Join(hostSysSession, fmt.Sprintf("session%d", third.sid), "targetname")); err != nil {
		t.Fatal(err)
	}
	unknown := h.mountIn(&h.host, podMount("p4"), third.disk, "ext4", "rw,relatime", "rw")
	fails("an owner that cannot be told", "keeps its sessions", "cannot be told")
	kept("an owner that cannot be told")

	h.unmountFrom(&h.host, unknown)
	fails("no mount uses the target")
	wantNoneOf(t, "no mount uses the target", h, target)
	wantKept(t, "another target", h, targetOf("v_other"), portals(addrA), portals(addrA))
	h.mu.Lock()
	binds := len(h.host.at(podMount("p3")))
	h.mu.Unlock()
	if binds != 1 {
		t.Errorf("the bind of another target: %d mounts", binds)
	}
}

// targetInUse keeps the sessions of a target for a mount of its disk in
// the host's table, a pod's or a subpath bind, or in the node's, btrfs
// with the device number 0 among them; for a disk under /dev that does
// not open, a disk whose owner cannot be told, and a table that does not
// read. NFS, tmpfs, another target's disk, a disk that is gone or that no
// session holds, and a copy under /host in the node's own table let the
// cleanup go on (question 176).
func TestTargetInUse(t *testing.T) {
	target := targetOf(volumeID)
	for _, c := range []struct {
		what  string
		mount func(h *fakeHost, own *fakeSession)
		keeps []string // parts of the reason, none when the cleanup goes on
	}{
		{"a pod's mount in the host's table", func(h *fakeHost, own *fakeSession) {
			h.mountIn(&h.host, podMount("p1"), own.disk, "ext4", "rw,relatime", "rw")
		}, []string{podMount("p1") + " in ", "/host/proc/1/mountinfo is a mount of its disk"}},
		{"a subpath bind in the host's table", func(h *fakeHost, own *fakeSession) {
			h.mountIn(&h.host, "/var/lib/kubelet/pods/p1/volume-subpaths/pvc-1/c/0", own.disk, "ext4", "rw,relatime", "rw")
		}, []string{"volume-subpaths/pvc-1/c/0 in ", "/host/proc/1/mountinfo is a mount of its disk"}},
		{"a mount in the node's table", func(h *fakeHost, own *fakeSession) {
			h.mountIn(&h.node, "/var/lib/kubelet/plugins/kubernetes.io/csi/x/globalmount", own.disk, "ext4", "rw,relatime", "rw")
		}, []string{"globalmount in ", "/proc/self/mountinfo is a mount of its disk"}},
		{"btrfs in the host's table", func(h *fakeHost, own *fakeSession) {
			h.mountIn(&h.host, podMount("p1"), own.disk, "btrfs", "rw,relatime", "rw")
		}, []string{"is a mount of its disk"}},
		{"a disk under /dev that does not open", func(h *fakeHost, _ *fakeSession) {
			h.mu.Lock()
			h.host.add(&fakeMount{Major: 0, Minor: 99, Root: "/", Point: podMount("p1"), Opts: "rw",
				FsType: "btrfs", Source: "/dev/sdz", Super: "rw"})
			h.writeTables()
			h.mu.Unlock()
		}, []string{"the disk /dev/sdz of " + podMount("p1"), "does not open"}},
		{"a disk whose owner cannot be told", func(h *fakeHost, _ *fakeSession) {
			s := h.login(portal(addrA), targetOf("v_other"))
			if err := os.Remove(filepath.Join(hostSysSession, fmt.Sprintf("session%d", s.sid), "targetname")); err != nil {
				t.Fatal(err)
			}
			h.mountIn(&h.host, podMount("p1"), s.disk, "ext4", "rw,relatime", "rw")
		}, []string{"the owner of " + podMount("p1"), "cannot be told"}},
		{"NFS", func(h *fakeHost, _ *fakeSession) {
			h.mountOther(&h.host, podMount("p1"), "nfs4", "192.0.2.20:/export")
		}, nil},
		{"tmpfs", func(h *fakeHost, _ *fakeSession) {
			h.mountOther(&h.host, podMount("p1"), "tmpfs", "tmpfs")
		}, nil},
		{"another target's disk", func(h *fakeHost, _ *fakeSession) {
			h.mountIn(&h.host, podMount("p1"), h.login(portal(addrA), targetOf("v_other")).disk, "ext4", "rw,relatime", "rw")
		}, nil},
		{"another LUN of the target", func(h *fakeHost, own *fakeSession) {
			h.mountIn(&h.host, podMount("p1"), h.addLUN(own, "1"), "ext4", "rw,relatime", "rw")
		}, nil},
		{"a disk that is gone", func(h *fakeHost, _ *fakeSession) {
			d := h.login(portal(addrA), targetOf("v_other")).disk
			h.mountIn(&h.host, podMount("p1"), d, "ext4", "rw,relatime", "rw")
			h.forget(d)
		}, nil},
		{"a disk that no session holds", func(h *fakeHost, _ *fakeSession) {
			h.mountIn(&h.host, "/", h.localDisk(), "ext4", "rw,relatime", "rw")
		}, nil},
		{"a copy under /host in the node's table", func(h *fakeHost, own *fakeSession) {
			h.mountIn(&h.node, "/host"+podMount("p1"), own.disk, "ext4", "rw,relatime", "rw")
		}, nil},
	} {
		h := newFakeHost(t)
		own := h.login(portal(addrA), target)
		c.mount(h, own)
		got := targetInUse(target, "0")
		if len(c.keeps) == 0 && got != "" {
			t.Errorf("%s: kept: %s", c.what, got)
		}
		if len(c.keeps) != 0 && got == "" {
			t.Errorf("%s: not kept", c.what)
		}
		for _, p := range c.keeps {
			if !strings.Contains(got, p) {
				t.Errorf("%s: %q, want a reason with %q", c.what, got, p)
			}
		}
	}

	for _, table := range []*string{&nodeMountInfo, &hostMountInfo} {
		h := newFakeHost(t)
		h.login(portal(addrA), target)
		*table = filepath.Join(h.root, "no-mountinfo")
		if got := targetInUse(target, "0"); !strings.Contains(got, "no-mountinfo do not read") {
			t.Errorf("a table that does not read: %q", got)
		}
	}
}

// growing gives the volume's LUN an ext4 of 1 GiB on a disk of 2 GiB, as a
// volume made from a source of 1 GiB and grown (question 66).
func growing(h *fakeHost) *fakeVolume {
	return holding(h, "ext4", 2<<30, 1<<30)
}

// A writable ext4 is grown to its disk after the mount, with resize2fs and
// no format; a stage sent again finds nothing to grow (question 81).
func TestStageGrowsAWritableExt4ToItsDisk(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	v := growing(h)
	req := stageRequest(volumeID, path, addrA)

	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if got := h.run.ranOf("resize2fs"); len(got) != 1 {
		t.Errorf("the grows %q, want one", got)
	}
	if got := h.run.ranOf("mkfs.ext4"); len(got) != 0 {
		t.Errorf("the stage formatted the volume: %q", got)
	}
	if v.fsSize != v.size {
		t.Errorf("the file system holds %d bytes of %d", v.fsSize, v.size)
	}
	h.run.forget()
	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage sent again: %v", err)
	}
	if got := h.run.ranOf("resize2fs", "iscsiadm", "mount"); len(got) != 0 {
		t.Errorf("the stage sent again ran %q", got)
	}
}

// A grow that fails after the mount answers Internal with its error,
// unmounts the staging path and leaves no session and no record of the
// target; the next stage logs in, mounts and grows again. With a pod's
// bind of the volume, the sessions and the records stay. A probe of the
// check that finds no file system answers FailedPrecondition, grows
// nothing, and cleans up the same way. An unmount that fails after the
// grow answers both errors, and logs out of nothing (question 178).
func TestStageWhoseGrowFails(t *testing.T) {
	target := targetOf(volumeID)

	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	v := growing(h)
	h.intercept = failResize
	err := stage(t, np, stageRequest(volumeID, path, addrA, addrB))
	wantCode(t, "a grow that fails", err, codes.Internal, "Unable to grow", "Permission denied to resize")
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("a grow that fails: the staging path holds %+v", at)
	}
	wantNoneOf(t, "a grow that fails", h, target)
	h.intercept = nil
	h.run.forget()
	if err := stage(t, np, stageRequest(volumeID, path, addrA, addrB)); err != nil {
		t.Fatalf("the next stage: %v", err)
	}
	if l, m, g := loginsRan(h), mountsRan(h), h.run.ranOf("resize2fs"); len(l) != 2 || len(m) != 1 || len(g) != 1 {
		t.Errorf("the next stage: logins at %q, mounts %+v, grows %q", l, m, g)
	}
	if v.fsSize != v.size {
		t.Errorf("the next stage: the file system holds %d bytes of %d", v.fsSize, v.size)
	}

	// a pod's bind of the volume keeps the target
	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	growing(h)
	s := h.login(portal(addrA), target)
	h.mountIn(&h.host, podMount("p1"), s.disk, "ext4", "rw,relatime", "rw")
	h.intercept = failResize
	err = stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "a grow that fails, a pod's bind", err, codes.Internal, "Permission denied to resize", "keeps its sessions")
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("a pod's bind: the staging path holds %+v", at)
	}
	if got := cleanupsRan(h); len(got) != 0 {
		t.Errorf("a pod's bind: the stage ran %q", got)
	}
	wantKept(t, "a pod's bind", h, target, portals(addrA), portals(addrA))

	// the probe of the check finds no file system
	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	growing(h)
	probes := 0
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name != "blkid" {
			return fakeReply{}, false
		}
		// the stage's probe and the library's before the mount read ext4
		if probes++; probes > 2 {
			return probeReply(""), true
		}
		return fakeReply{}, false
	}
	err = stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "a check whose probe finds nothing", err, codes.FailedPrecondition, "a probe reads no file system")
	if got := h.run.ranOf("resize2fs"); len(got) != 0 {
		t.Errorf("a check whose probe finds nothing: the stage ran %q", got)
	}
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("a check whose probe finds nothing: the staging path holds %+v", at)
	}
	wantNoneOf(t, "a check whose probe finds nothing", h, target)

	// the unmount after the failed grow fails
	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	growing(h)
	h.intercept = either(failResize, func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Out: "umount: " + path + ": target is busy.\n", Exit: 32}, c.Name == "umount"
	})
	err = stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "an unmount that fails", err, codes.Internal, "Permission denied to resize",
		"unmount after the failed grow", "target is busy")
	if got := cleanupsRan(h); len(got) != 0 {
		t.Errorf("an unmount that fails: the stage ran %q", got)
	}
	onlyMountOf(t, h, path, target)
	wantKept(t, "an unmount that fails", h, target, portals(addrA), portals(addrA))
}

// A call that ends after its mount, during the grow, answers the code of
// its context and leaves the mount and the sessions. Its retry grows the
// file system without a login, a format or a mount; a grow of that retry
// that fails unmounts the staging path and cleans up (questions 81 and
// 178).
func TestStageEndedAfterItsMount(t *testing.T) {
	target := targetOf(volumeID)
	for _, retryFails := range []bool{false, true} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		v := growing(h)
		req := stageRequest(volumeID, path, addrA, addrB)
		call := newEndingCall(true)
		h.intercept = func(c fakeCall) (fakeReply, bool) {
			if c.Name != "blockdev" {
				return fakeReply{}, false
			}
			call.end(context.DeadlineExceeded)
			return fakeReply{Hang: true}, true
		}

		err := stageWith(call, np, req)
		wantCode(t, "a call that ended after its mount", err, codes.DeadlineExceeded)
		onlyMountOf(t, h, path, target)
		if got := cleanupsRan(h); len(got) != 0 {
			t.Errorf("a call that ended: the stage ran %q", got)
		}
		wantKept(t, "a call that ended", h, target, portals(addrA, addrB), portals(addrA, addrB))
		if v.fsSize == v.size {
			t.Errorf("a call that ended grew the file system")
		}

		h.intercept = nil
		if retryFails {
			h.intercept = failResize
		}
		h.run.forget()
		err = stage(t, np, req)
		if got := h.run.ranOf("mkfs.ext4", "mount"); len(got) != 0 {
			t.Errorf("the retry ran %q", got)
		}
		if got := loginsRan(h); len(got) != 0 {
			t.Errorf("the retry logged in at %q", got)
		}
		if retryFails {
			wantCode(t, "a retry whose grow fails", err, codes.Internal, "Permission denied to resize")
			if at := h.mountsAt(path); len(at) != 0 {
				t.Errorf("a retry whose grow fails: the staging path holds %+v", at)
			}
			wantNoneOf(t, "a retry whose grow fails", h, target)
			continue
		}
		if err != nil {
			t.Errorf("the retry: %v", err)
		}
		if got := h.run.ranOf("resize2fs"); len(got) != 1 || v.fsSize != v.size {
			t.Errorf("the retry: grows %q, the file system holds %d bytes of %d", got, v.fsSize, v.size)
		}
		onlyMountOf(t, h, path, target)
	}
}

// A file system of another type, mounted with no type named, is not grown,
// at its first stage and at a stage sent again, whatever its probe reads
// (question 168).
func TestStageDoesNotGrowAMountOfAnotherType(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	v := holding(h, "xfs", 2<<30, 1<<30)
	req := untyped(stageRequest(volumeID, path, addrA))
	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if got := h.run.ranOf("blockdev", "dumpe2fs", "resize2fs"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
	h.run.forget()
	h.intercept = func(c fakeCall) (fakeReply, bool) { return probeReply("ext4"), c.Name == "blkid" }
	if err := stage(t, np, req); err != nil {
		t.Fatalf("the stage sent again: %v", err)
	}
	if got := h.run.ran(); len(got) != 0 {
		t.Errorf("the stage sent again ran %v", got)
	}
	if v.fsSize != 1<<30 {
		t.Errorf("the file system holds %d bytes", v.fsSize)
	}
}
