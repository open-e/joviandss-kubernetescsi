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
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

// The tests of impl_plugin_node_lock_per_volume_taken (stage 5): each of
// NodeStageVolume, NodeUnstageVolume, NodePublishVolume and
// NodeUnpublishVolume takes the lock of its volume once its request is
// checked, before any other action, answers Aborted while another call
// holds it, and frees it on every path out (question 9, Testing step 15).

// holdAt holds the first command that match accepts until the test lets it
// go: entered closes when a call reaches it, and the call goes on once
// release closes. A later command that match accepts runs at once, so that
// a call that the lock fails to stop shows itself instead of waiting.
type holdAt struct {
	entered, release chan struct{}
	first            atomic.Bool
}

func hold(h *fakeHost, match func(c fakeCall) bool) *holdAt {
	hd := &holdAt{entered: make(chan struct{}), release: make(chan struct{})}
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if match(c) && hd.first.CompareAndSwap(false, true) {
			close(hd.entered)
			<-hd.release
		}
		return fakeReply{}, false
	}
	h.t.Cleanup(hd.letGo)
	return hd
}

// reached waits up to 10 s for a call to reach the command held.
func (hd *holdAt) reached(t *testing.T) {
	t.Helper()
	select {
	case <-hd.entered:
	case <-time.After(10 * time.Second):
		t.Fatalf("no call reached the command held")
	}
}

func (hd *holdAt) letGo() {
	select {
	case <-hd.release:
	default:
		close(hd.release)
	}
}

// inBackground runs a call of the test in a goroutine, and gives its error.
func inBackground(run func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- run() }()
	return done
}

// A second NodeStageVolume sent while the first runs answers Aborted, at
// the same staging path or at another, which it does not make; so do the
// other calls of the volume. Calls whose request fails a check answer
// that, before the lock. None runs a command. A stage of another volume
// runs meanwhile. The first stage ends with one staging mount and one
// session at each portal, and frees the lock (Testing step 15).
func TestSecondStageWhileTheFirstRunsAnswersAborted(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	dir := t.TempDir()
	path, other := filepath.Join(dir, "globalmount"), filepath.Join(dir, "globalmount-2")
	target := targetOf(volumeID)
	req := stageRequest(volumeID, path, addrA, addrB)
	hd := hold(h, func(c fakeCall) bool {
		a := readISCSIADM(c.Args)
		return c.Name == "iscsiadm" && a.login && a.target == target
	})
	first := inBackground(func() error { return stage(t, np, req) })
	hd.reached(t)
	ran := len(h.run.ran())

	wantCode(t, "the stage sent again", stage(t, np, req), codes.Aborted, volumeID)
	wantCode(t, "a stage at another path", stage(t, np, stageRequest(volumeID, other, addrA, addrB)), codes.Aborted)
	absentPath(t, "a stage at another path", other)
	wantCode(t, "an unstage", unstageWith(call(t), np, volumeID, path), codes.Aborted)
	wantCode(t, "a publish", publish(t, np, publishRequest(path, filepath.Join(dir, "mount"))), codes.Aborted)
	absent(t, "a publish", filepath.Join(dir, "mount"))
	wantCode(t, "an unpublish", unpublishWith(call(t), np, volumeID, filepath.Join(dir, "mount")), codes.Aborted)
	noCapability := stageRequest(volumeID, other, addrA)
	noCapability.VolumeCapability = nil
	wantCode(t, "a stage without a capability", stage(t, np, noCapability), codes.InvalidArgument)
	noStaging := publishRequest("", filepath.Join(dir, "mount"))
	wantCode(t, "a publish without a staging path", publish(t, np, noStaging), codes.FailedPrecondition)
	if got := h.run.ran()[ran:]; len(got) != 0 {
		t.Errorf("the calls of the volume ran %v", got)
	}

	if err := stage(t, np, stageRequest(otherID, other, addrC)); err != nil {
		t.Errorf("the stage of another volume: %v", err)
	}
	onlyMountOf(t, h, other, targetOf(otherID))

	hd.letGo()
	if err := <-first; err != nil {
		t.Fatalf("the first stage: %v", err)
	}
	onlyMountOf(t, h, path, target)
	wantKept(t, "the first stage", h, target, portals(addrA, addrB), portals(addrA, addrB))
	lockFree(t, "the stages", np)
}

// Each of the other calls holds the lock while it runs: during a publish,
// a publish of the volume to another pod's target path answers Aborted and
// makes nothing, and its retry, once the first ends, answers OK; during an
// unpublish a publish answers Aborted; during an unstage a stage and a
// publish answer Aborted. A call of another volume is not stopped.
func TestEachCallHoldsTheLockOfItsVolume(t *testing.T) {
	for _, c := range []struct {
		what   string
		match  func(c fakeCall) bool
		run    func(np *NodePlugin, staging, target string) error
		others []string
	}{
		{"a publish", func(c fakeCall) bool { return c.Name == "mount" && slices.Contains(c.Args, "bind") },
			func(np *NodePlugin, staging, target string) error {
				_, err := np.NodePublishVolume(context.Background(), publishRequest(staging, target))
				return err
			}, []string{"publish", "unpublish", "stage", "unstage"}},
		{"an unpublish", func(c fakeCall) bool { return c.Name == "umount" },
			func(np *NodePlugin, staging, target string) error {
				return unpublishWith(context.Background(), np, volumeID, target)
			}, []string{"publish", "unpublish"}},
		{"an unstage", func(c fakeCall) bool { return c.Name == "umount" },
			func(np *NodePlugin, staging, target string) error {
				return unstageWith(context.Background(), np, volumeID, staging)
			}, []string{"stage", "publish", "unstage"}},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		staging, target, pod2 := filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount"), filepath.Join(dir, "mount-2")
		stagedVolume(t, h, staging, "rw,relatime", "rw")
		if c.what == "an unpublish" {
			if err := publish(t, np, publishRequest(staging, target)); err != nil {
				t.Fatalf("%s: the publish: %v", c.what, err)
			}
		}
		h.run.forget()
		hd := hold(h, c.match)
		first := inBackground(func() error { return c.run(np, staging, target) })
		hd.reached(t)
		ran := len(h.run.ran())

		for _, o := range c.others {
			var err error
			switch o {
			case "publish":
				err = publish(t, np, publishRequest(staging, pod2))
				absent(t, c.what+": the publish to another pod", pod2)
			case "unpublish":
				err = unpublishWith(call(t), np, volumeID, pod2)
			case "stage":
				err = stage(t, np, stageRequest(volumeID, staging, addrA))
			case "unstage":
				err = unstageWith(call(t), np, volumeID, staging)
			}
			wantCode(t, c.what+": "+o, err, codes.Aborted)
		}
		if got := h.run.ran()[ran:]; len(got) != 0 {
			t.Errorf("%s: the calls of the volume ran %v", c.what, got)
		}
		otherStaging := filepath.Join(dir, "globalmount-B")
		if err := stage(t, np, stageRequest(otherID, otherStaging, addrC)); err != nil {
			t.Errorf("%s: the stage of another volume: %v", c.what, err)
		}

		hd.letGo()
		if err := <-first; err != nil {
			t.Errorf("%s: %v", c.what, err)
		}
		lockFree(t, c.what, np)
		if c.what == "a publish" {
			if err := publish(t, np, publishRequest(staging, pod2)); err != nil {
				t.Errorf("%s: the publish to another pod, sent again: %v", c.what, err)
			}
			if len(h.mountsAt(target)) != 1 || len(h.mountsAt(pod2)) != 1 {
				t.Errorf("%s: the target paths hold %+v and %+v", c.what, h.mountsAt(target), h.mountsAt(pod2))
			}
		}
	}
}

// The lock is freed on every path out of a call: after a stage whose mount
// fails, a publish with nothing staged, an unpublish whose unmount fails,
// an unstage stopped by another volume's mount and one whose logout fails,
// the next call of the volume is not answered Aborted. An empty volume ID
// takes no lock (the calls of a DeadlineExceeded free it too:
// commands_test.go).
func TestLockFreedOnEveryPathOut(t *testing.T) {
	if err := (&NodePlugin{}).lockVolume(""); err != nil {
		t.Errorf("the lock of an empty ID: %v", err)
	}
	for _, c := range []struct {
		what string
		run  func(h *fakeHost, np *NodePlugin, dir string) error
		code codes.Code
	}{
		{"a stage whose mount fails", func(h *fakeHost, np *NodePlugin, dir string) error {
			h.intercept = failMount
			return stage(h.t, np, stageRequest(volumeID, filepath.Join(dir, "globalmount"), addrA))
		}, codes.Internal},
		{"a publish with nothing staged", func(h *fakeHost, np *NodePlugin, dir string) error {
			return publish(h.t, np, publishRequest(filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")))
		}, codes.FailedPrecondition},
		{"an unpublish whose unmount fails", func(h *fakeHost, np *NodePlugin, dir string) error {
			stagedVolume(h.t, h, filepath.Join(dir, "globalmount"), "rw,relatime", "rw")
			if err := publish(h.t, np, publishRequest(filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount"))); err != nil {
				h.t.Fatal(err)
			}
			h.intercept = refuseUmount
			return unpublishWith(call(h.t), np, volumeID, filepath.Join(dir, "mount"))
		}, codes.Internal},
		{"an unstage stopped by another volume's mount", func(h *fakeHost, np *NodePlugin, dir string) error {
			path := filepath.Join(dir, "globalmount")
			mountedDisk(h.t, h, path, addrA, targetOf(volumeID), "ext4")
			mountedDisk(h.t, h, path, addrB, targetOf(otherID), "ext4")
			return unstageWith(call(h.t), np, volumeID, path)
		}, codes.Internal},
		{"an unstage whose logout fails", func(h *fakeHost, np *NodePlugin, dir string) error {
			mountedDisk(h.t, h, filepath.Join(dir, "globalmount"), addrA, targetOf(volumeID), "ext4")
			h.intercept = func(c fakeCall) (fakeReply, bool) {
				return fakeReply{Out: "iscsiadm: Could not logout\n", Exit: 8}, c.Name == "iscsiadm" && readISCSIADM(c.Args).logout
			}
			return unstageWith(call(h.t), np, volumeID, filepath.Join(dir, "globalmount"))
		}, codes.Internal},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		wantCode(t, c.what, c.run(h, np, dir), c.code)
		lockFree(t, c.what, np)
		h.intercept = nil
		if err := np.lockVolume(volumeID); err != nil {
			t.Errorf("%s: the lock after it: %v", c.what, err)
		}
		np.unlockVolume(volumeID)
	}
}

// The lock answers Aborted to a second call of one volume ID, not to a call
// of another, and is free again once released.
func TestLockVolume(t *testing.T) {
	np := &NodePlugin{}
	if err := np.lockVolume(volumeID); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "the second lock", np.lockVolume(volumeID), codes.Aborted, volumeID)
	if err := np.lockVolume(otherID); err != nil {
		t.Errorf("the lock of another volume: %v", err)
	}
	np.unlockVolume(volumeID)
	if err := np.lockVolume(volumeID); err != nil {
		t.Errorf("the lock once released: %v", err)
	}
}
