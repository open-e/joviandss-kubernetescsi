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
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	mount "k8s.io/mount-utils"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// The tests of impl_plugin_node_stage_finds_session_waits_for_device_and_mounts
// (stage 5) on the wait for the device and on the read of its first 4 KiB,
// under the wait context of the stage: the call's deadline, or 60 seconds
// for a call without one (questions 67, 73, 113 and 179).

// shortWait shortens the wait of a call without a deadline.
func shortWait(t *testing.T, d time.Duration) {
	saved := waitWithoutDeadline
	waitWithoutDeadline = d
	t.Cleanup(func() { waitWithoutDeadline = saved })
}

// diskReadTimeout sets the node's flag --diskreadtimeout.
func diskReadTimeout(t *testing.T, d time.Duration) {
	saved := jcom.DiskReadTimeout
	jcom.DiskReadTimeout = d
	t.Cleanup(func() { jcom.DiskReadTimeout = saved })
}

// deviceWatch keeps each file that the node identifies as a device,
// through stageBlockID, so that a test sees whether it was closed.
type deviceWatch struct {
	mu    sync.Mutex
	files []*os.File
}

// watchDevices puts a deviceWatch around stageBlockID; look, when set,
// runs after each identification.
func watchDevices(t *testing.T, look func(id mount.MountInfo)) *deviceWatch {
	w := &deviceWatch{}
	saved := stageBlockID
	stageBlockID = func(f *os.File) (mount.MountInfo, error) {
		id, err := saved(f)
		w.mu.Lock()
		w.files = append(w.files, f)
		w.mu.Unlock()
		if look != nil && err == nil {
			look(id)
		}
		return id, err
	}
	t.Cleanup(func() { stageBlockID = saved })
	return w
}

// open names the files of the watch that are still open.
func (w *deviceWatch) open() (names []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, f := range w.files {
		if _, err := f.Stat(); !errors.Is(err, os.ErrClosed) {
			names = append(names, f.Name())
		}
	}
	return names
}

// is tells whether id is the device number of disk d.
func is(id mount.MountInfo, d *fakeDisk) bool {
	return d != nil && id.Major == d.major && id.Minor == d.minor
}

// After an unstage frees a device and another volume takes it, the old link
// can lead to the other volume's disk until udev removes it. The stage
// keeps waiting, as for a missing link, and takes the volume's disk at a
// later look, once the link leads to it.
func TestStageWaitsWhileTheLinkIsAnothers(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	other := h.login(portal(addrA), targetOf("v_other")).disk
	var own *fakeDisk
	h.onLogin = func(s *fakeSession) {
		if s.target == target {
			own = s.disk
			h.linkLocked(s.portal, target, "0", other)
		}
	}
	looks := 0
	watchDevices(t, func(id mount.MountInfo) {
		if is(id, other) {
			looks++
			// udev puts the link right after the first look
			h.link(portal(addrA), target, "0", own)
		}
	})

	if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
		t.Fatalf("the stage: %v", err)
	}
	if looks != 1 {
		t.Errorf("%d looks at the other target's disk, want one", looks)
	}
	if d := topDisk(h, path); d == nil || d != own {
		t.Errorf("the staging path holds %+v, want the volume's disk", d)
	}
}

// When no link of a portal that logged in leads to LUN 0 of the volume's
// target, one to another target's disk and one to another LUN, the stage
// keeps looking until the call's deadline. Its call has ended then: it
// answers DeadlineExceeded, runs no cleanup, and leaves the sessions and
// the records for a retry, and no device open.
func TestStageWaitsForItsDeviceUntilTheCallEnds(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	other := h.login(portal(addrA), targetOf("v_other")).disk
	h.onLogin = func(s *fakeSession) {
		switch {
		case s.target != target:
		case s.portal == portal(addrA):
			h.linkLocked(s.portal, target, "0", other)
		default:
			h.linkLocked(s.portal, target, "0", h.addLUNLocked(s, "1"))
		}
	}
	call := newEndingCall(true)
	looks := 0
	w := watchDevices(t, func(mount.MountInfo) {
		// two looks at both links, a second apart, and then the deadline
		if looks++; looks == 4 {
			call.end(context.DeadlineExceeded)
		}
	})

	err := stageWith(call, np, stageRequest(volumeID, path, addrA, addrB))
	wantCode(t, "no device", err, codes.DeadlineExceeded)
	if looks < 4 {
		t.Errorf("%d looks at the links, want 4", looks)
	}
	if got := cleanupsRan(h); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
	wantKept(t, "no device", h, target, portals(addrA, addrB), portals(addrA, addrB))
	if at := h.mountsAt(path); len(at) != 0 {
		t.Errorf("the staging path holds %+v", at)
	}
	if open := w.open(); len(open) != 0 {
		t.Errorf("the stage left open %q", open)
	}
}

// In a call without a deadline the wait for the device lasts 60 seconds
// (shortened here). When the device has not appeared by then, the stage
// answers DeadlineExceeded, and, since its call still runs, logs out of
// the target and deletes its records; it leaves no device open and no
// read of the disk that a link led to. With a pod's bind of the volume in
// the host's table the sessions and the records stay, and the error says
// why (questions 73, 176 and 179).
func TestStageWithoutADeadlineWaitsAMinuteForItsDevice(t *testing.T) {
	shortWait(t, 300*time.Millisecond)
	target := targetOf(volumeID)

	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	other := h.login(portal(addrA), targetOf("v_other")).disk
	h.mu.Lock()
	hung := h.hangLocked(other)
	h.mu.Unlock()
	h.onLogin = func(s *fakeSession) {
		if s.target == target {
			h.linkLocked(s.portal, target, "0", other)
		}
	}
	w := watchDevices(t, nil)
	start := time.Now()
	err := stageWith(context.Background(), np, stageRequest(volumeID, path, addrA))
	wantCode(t, "no device", err, codes.DeadlineExceeded)
	if d := time.Since(start); d < 300*time.Millisecond {
		t.Errorf("the stage answered after %s", d)
	}
	wantNoneOf(t, "no device", h, target)
	wantKept(t, "another target", h, targetOf("v_other"), portals(addrA), portals(addrA))
	if open := w.open(); len(open) != 0 {
		t.Errorf("the stage left open %q", open)
	}
	if wr, err := hung.openWriter(); err != unix.ENXIO {
		t.Errorf("a read of the other target's disk is left: %v", err)
		if wr != nil {
			wr.Close()
		}
	}

	// a pod's bind of the volume keeps the target
	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	s := h.login(portal(addrA), target)
	h.mountIn(&h.host, "/var/lib/kubelet/pods/p1/volumes/kubernetes.io~csi/pvc-1/mount", s.disk, "ext4", "rw,relatime", "rw")
	h.link(portal(addrA), target, "0", nil)
	err = stageWith(context.Background(), np, stageRequest(volumeID, path, addrA))
	wantCode(t, "no device, a pod's bind", err, codes.DeadlineExceeded, "keeps its sessions", "/var/lib/kubelet/pods/p1")
	if got := cleanupsRan(h); len(got) != 0 {
		t.Errorf("a pod's bind: the stage ran %q", got)
	}
	wantKept(t, "a pod's bind", h, target, portals(addrA), portals(addrA))
}

// A device that does not read, here one whose first 4 KiB are not there,
// answers Internal, is neither probed nor formatted, and the stage logs
// out of the target and deletes its records.
func TestStageOfADeviceThatDoesNotRead(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	h.onLogin = func(s *fakeSession) {
		if err := os.Truncate(s.disk.file, 100); err != nil {
			t.Error(err)
		}
	}

	err := stage(t, np, stageRequest(volumeID, path, addrA))
	wantCode(t, "a short read", err, codes.Internal, "Unable to read the first 4 KiB")
	if got := h.run.ranOf("blkid", "mkfs.ext4", "fsck", "mount"); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
	wantNoneOf(t, "a short read", h, targetOf(volumeID))
}

// stageInBackground sends NodeStageVolume in the call of ctx, and gives its
// answer on the channel.
func stageInBackground(ctx context.Context, np *NodePlugin, path string) <-chan error {
	done := make(chan error, 1)
	go func() { done <- stageWith(ctx, np, stageRequest(volumeID, path, addrA)) }()
	return done
}

// A read of the device that does not return is left behind in its
// goroutine, which closes the device once the read returns; the stage
// answers DeadlineExceeded when --diskreadtimeout passes in a call with a
// longer deadline, and when the wait of a call without a deadline, 60
// seconds (2 here), passes before --diskreadtimeout. In both its
// call still runs, and it logs out of the target and deletes its records,
// without waiting for the read; with a pod's bind of the volume they stay.
// A call that ends itself during the read answers its own code, and runs
// no cleanup. A retry does not wait for the read left behind: it takes the
// volume's lock, logs in and mounts (questions 113, 176 and 179).
func TestStageWhoseReadOfTheDeviceHangs(t *testing.T) {
	target := targetOf(volumeID)
	for _, c := range []struct {
		what     string
		readTime time.Duration // --diskreadtimeout
		deadline bool          // the call has a deadline
		podBind  bool          // a pod's bind of the volume is in the host's table
		end      error         // the call ends during the read
		code     codes.Code
		message  string
		retry    bool // a retry follows while the read is left
	}{
		{"--diskreadtimeout passes", 200 * time.Millisecond, true, false, nil, codes.DeadlineExceeded, "within 200ms", true},
		{"the minute of a call without a deadline passes", jcom.DefaultDiskReadTimeout, false, false, nil, codes.DeadlineExceeded, "within 1m0s", false},
		{"--diskreadtimeout passes, a pod's bind", 200 * time.Millisecond, true, true, nil, codes.DeadlineExceeded, "keeps its sessions", false},
		{"the call is canceled", jcom.DefaultDiskReadTimeout, true, false, context.Canceled, codes.Canceled, "", false},
		{"the call's deadline passes", jcom.DefaultDiskReadTimeout, true, false, context.DeadlineExceeded, codes.DeadlineExceeded, "", false},
	} {
		// the minute of a call without a deadline starts with the stage: two
		// seconds leave the logins time to end before it, also on a host
		// under load
		shortWait(t, 2*time.Second)
		diskReadTimeout(t, c.readTime)
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		// the disk that hangs, made at the login of the stage, or before it
		// for the session that the pod uses
		hangs := make(chan *fakeHangingDisk, 1)
		if c.podBind {
			s := h.login(portal(addrA), target)
			h.mu.Lock()
			hangs <- h.hangLocked(s.disk)
			h.mu.Unlock()
			h.mountIn(&h.host, "/var/lib/kubelet/pods/p1/volumes/kubernetes.io~csi/pvc-1/mount", s.disk, "ext4", "rw,relatime", "rw")
		} else {
			h.onLogin = func(s *fakeSession) {
				if s.target == target {
					hangs <- h.hangLocked(s.disk)
				}
			}
		}
		call := newEndingCall(c.deadline)

		done := stageInBackground(call, np, path)
		var hung *fakeHangingDisk
		select {
		case hung = <-hangs:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the stage logged in nowhere", c.what)
		}
		if c.end != nil {
			if !hung.reading() {
				t.Fatalf("%s: no read of the device came", c.what)
			}
			call.end(c.end)
		}
		var err error
		select {
		case err = <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the stage did not answer", c.what)
		}

		if status.Code(err) != c.code {
			t.Errorf("%s: %v, want %s", c.what, err, c.code)
		} else if c.message != "" {
			wantCode(t, c.what, err, c.code, c.message)
		}
		switch {
		case c.end != nil:
			if got := cleanupsRan(h); len(got) != 0 {
				t.Errorf("%s: the stage ran %q", c.what, got)
			}
			wantKept(t, c.what, h, target, portals(addrA), portals(addrA))
		case c.podBind:
			if got := cleanupsRan(h); len(got) != 0 {
				t.Errorf("%s: the stage ran %q", c.what, got)
			}
			wantKept(t, c.what, h, target, portals(addrA), portals(addrA))
		default:
			wantNoneOf(t, c.what, h, target)
		}
		if got := h.run.ranOf("blkid", "mkfs.ext4", "mount"); len(got) != 0 {
			t.Errorf("%s: the stage ran %q", c.what, got)
		}
		if c.retry {
			h.onLogin = nil
			if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
				t.Errorf("%s: the retry: %v", c.what, err)
			}
			onlyMountOf(t, h, path, target)
		}
		// the read is still there after the answer, and closes the device
		// once it returns
		if !hung.feed() {
			t.Errorf("%s: no read of the device was left", c.what)
		}
		if !hung.closed() {
			t.Errorf("%s: the read left the device open", c.what)
		}
	}
}

// checkDeviceReads waits for the read for --diskreadtimeout, and for 60
// seconds when the flag is not above 0; a read that returns its 4 KiB
// answers nothing, and a short one Internal.
func TestCheckDeviceReads(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "sdb")
	if err := unix.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	hung := &fakeHangingDisk{t: t, link: fifo}
	t.Cleanup(hung.letGo)
	device := func(path string) *os.File {
		fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		return os.NewFile(uintptr(fd), path)
	}

	for _, limit := range []time.Duration{0, -time.Second, 150 * time.Millisecond} {
		want := "within 1m0s"
		if limit > 0 {
			want = "within 150ms"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		f := device(fifo)
		err := checkDeviceReads(ctx, f, limit)
		cancel()
		f.Close()
		wantCode(t, "a read that hangs, --diskreadtimeout "+limit.String(), err, codes.DeadlineExceeded, want)
		if !hung.feed() || !hung.closed() {
			t.Errorf("--diskreadtimeout %s: the read was not left, or left the device open", limit)
		}
	}

	whole := filepath.Join(dir, "sdc")
	short := filepath.Join(dir, "sdd")
	if err := os.WriteFile(whole, make([]byte, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(short, make([]byte, 4095), 0o644); err != nil {
		t.Fatal(err)
	}
	f := device(whole)
	if err := checkDeviceReads(context.Background(), f, time.Second); err != nil {
		t.Errorf("a disk that reads: %v", err)
	}
	f.Close()
	f = device(short)
	wantCode(t, "a short read", checkDeviceReads(context.Background(), f, time.Second), codes.Internal, "Unable to read the first 4 KiB")
	f.Close()
}
