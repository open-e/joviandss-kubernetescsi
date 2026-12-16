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
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	kexec "k8s.io/utils/exec"
)

// The tests of impl_plugin_node_commands_bound_by_their_call (stage 5):
// every command of a call, iscsiadm, the mount library's blkid, fsck, mkfs
// and resize2fs, mount and umount, starts in a process group of its own and
// ends with its call, its children with it; the call answers the code of
// its context and frees the volume's lock; the library reads the errors of
// the node's runner as those of k8s.io/utils/exec (questions 60 and 129,
// Testing step 27). A hung command here is a fake that sleeps, with a child
// that sleeps too; the test holds a pidfd of each, and kills what is left.

// lockFree fails the test while a call holds the lock of a volume.
func lockFree(t *testing.T, what string, np *NodePlugin) {
	t.Helper()
	np.volumesAccess.Lock()
	defer np.volumesAccess.Unlock()
	if len(np.volumesInProcess) != 0 {
		t.Errorf("%s: the calls left the locks of %v", what, np.volumesInProcess)
	}
}

// A command starts in a process group of its own, with a Cancel and the
// WaitDelay; when its call ends, the whole group is killed, the command and
// its child, and the command returns long before the WaitDelay, though the
// child held its output. A child that left the group is not killed: the
// WaitDelay bounds the wait for the output it holds (question 129).
func TestCommandStopsItsGroupWithItsCall(t *testing.T) {
	r := newFakeRunner(t)
	hg := newFakeHung(t)
	r.on("fsck", func([]string) fakeReply { return hg.reply(false) })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := command(ctx, "fsck", "-a", "/dev/sdb")
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid || cmd.Cancel == nil || cmd.WaitDelay != commandWaitDelay {
		t.Fatalf("the command: %+v, Cancel %t, WaitDelay %s", cmd.SysProcAttr, cmd.Cancel != nil, cmd.WaitDelay)
	}
	ended := make(chan time.Time, 1)
	go func() {
		hg.running()
		cancel()
		ended <- time.Now()
	}()
	_, err := cmd.CombinedOutput()
	took := time.Since(<-ended)
	if err == nil || took >= commandWaitDelay {
		t.Errorf("the command returned %v, %s after its call ended", err, took)
	}
	if left := hg.left(5 * time.Second); left != 0 {
		t.Errorf("%d processes of the command still run", left)
	}

	saved := commandWaitDelay
	commandWaitDelay = 300 * time.Millisecond
	defer func() { commandWaitDelay = saved }()
	escaped := newFakeHung(t)
	r.on("fsck", func([]string) fakeReply { return escaped.reply(true) })
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	go func() {
		escaped.running()
		cancel()
		ended <- time.Now()
	}()
	_, err = command(ctx, "fsck", "-a", "/dev/sdb").CombinedOutput()
	took = time.Since(<-ended)
	if err == nil || took < commandWaitDelay-50*time.Millisecond || took > 5*time.Second {
		t.Errorf("the command whose child left its group returned %v, %s after its call ended", err, took)
	}
	if left := escaped.left(0); left != 1 {
		t.Errorf("%d processes still run, want the child that left the group", left)
	}
}

// killGroup of a group that is gone answers os.ErrProcessDone. The number
// is above the largest PID of Linux, so no group can have it.
func TestKillGroupOfAGroupThatIsGone(t *testing.T) {
	if err := killGroup(&os.Process{Pid: 1<<22 + 7}); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("killGroup: %v", err)
	}
}

// The node's runner of the library gives an exit status as an
// ExitErrorWrapper, and a tool that cannot run as ErrExecutableNotFound,
// from CombinedOutput, Output, Run and Wait; CommandContext takes the
// context given, and Stop kills the command's group.
func TestCallExecGivesTheErrorsOfTheLibrary(t *testing.T) {
	r := newFakeRunner(t)
	r.on("fsck", func([]string) fakeReply { return fakeReply{Out: "fsck: errors left\n", Exit: 4} })
	r.on("mkfs.xfs", func([]string) fakeReply { return fakeReply{Missing: true} })
	e := callExec{Interface: kexec.New(), ctx: context.Background()}
	runs := map[string]func(c kexec.Cmd) error{
		"CombinedOutput": func(c kexec.Cmd) error { _, err := c.CombinedOutput(); return err },
		"Output":         func(c kexec.Cmd) error { _, err := c.Output(); return err },
		"Run":            func(c kexec.Cmd) error { return c.Run() },
		"Start and Wait": func(c kexec.Cmd) error {
			if err := c.Start(); err != nil {
				return err
			}
			return c.Wait()
		},
	}
	for name, run := range runs {
		err := run(e.Command("fsck", "-a", "/dev/sdb"))
		var exit kexec.ExitError
		if _, ok := err.(*kexec.ExitErrorWrapper); !ok || !errors.As(err, &exit) || exit.ExitStatus() != 4 {
			t.Errorf("%s of a status 4: %T %v", name, err, err)
		}
		if err := run(e.Command("mkfs.xfs", "/dev/sdb")); err != kexec.ErrExecutableNotFound {
			t.Errorf("%s of a missing tool: %T %v", name, err, err)
		}
	}
	if out, err := e.Command("fsck", "-a", "/dev/sdb").CombinedOutput(); !strings.Contains(string(out), "errors left") || err == nil {
		t.Errorf("the output %q, %v", out, err)
	}

	hg := newFakeHung(t)
	r.on("blkid", func([]string) fakeReply { return hg.reply(false) })
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		hg.running()
		cancel()
	}()
	if _, err := e.CommandContext(ctx, "blkid", "/dev/sdb").CombinedOutput(); err == nil {
		t.Errorf("a command of a context that ended answered no error")
	}
	if left := hg.left(5 * time.Second); left != 0 {
		t.Errorf("CommandContext: %d processes still run", left)
	}

	stopped := newFakeHung(t)
	r.on("blkid", func([]string) fakeReply { return stopped.reply(false) })
	c := e.Command("blkid", "/dev/sdb")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	stopped.running()
	c.Stop()
	if err := c.Wait(); err == nil {
		t.Errorf("a stopped command answered no error")
	}
	if left := stopped.left(5 * time.Second); left != 0 {
		t.Errorf("Stop: %d processes still run", left)
	}
}

// The library reads the exit status of fsck through the node's runner: 1,
// errors corrected, mounts; 4, errors left, answers Internal, mounts
// nothing and cleans up; an fsck that cannot run is passed over, and the
// disk is mounted.
func TestStageReadsTheStatusOfFsck(t *testing.T) {
	for _, c := range []struct {
		what  string
		reply fakeReply
		code  codes.Code
	}{
		{"errors corrected", fakeReply{Out: "/dev/sdb: 11/65536 files\n", Exit: 1}, codes.OK},
		{"errors left", fakeReply{Out: "/dev/sdb: UNEXPECTED INCONSISTENCY\n", Exit: 4}, codes.Internal},
		{"no fsck", fakeReply{Missing: true}, codes.OK},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		holding(h, "ext4", 1<<30, 1<<30)
		h.intercept = func(fc fakeCall) (fakeReply, bool) { return c.reply, fc.Name == "fsck" }
		err := stage(t, np, stageRequest(volumeID, path, addrA))
		wantCode(t, c.what, err, c.code)
		if c.code == codes.OK {
			onlyMountOf(t, h, path, targetOf(volumeID))
			continue
		}
		if !strings.Contains(err.Error(), "could not correct them") {
			t.Errorf("%s: %v", c.what, err)
		}
		if got := h.run.ranOf("mount"); len(got) != 0 {
			t.Errorf("%s: the stage ran %q", c.what, got)
		}
		wantNoneOf(t, c.what, h, targetOf(volumeID))
	}
}

// A stage whose deadline passes while iscsiadm logs in answers
// DeadlineExceeded within its deadline and the WaitDelay; neither iscsiadm
// nor its child is left running, the stage runs no logout and frees the
// lock. The session that the login opened stays, and the stage sent again
// uses it with no login, and leaves one staging mount (Testing step 27).
func TestStageWhoseDeadlinePassesDuringItsLogin(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	target := targetOf(volumeID)
	hg := newFakeHung(t)
	seen := make(chan bool, 1)
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		if c.Name != "iscsiadm" || !readISCSIADM(c.Args).login {
			return fakeReply{}, false
		}
		// the session comes up, and iscsiadm does not return
		h.mu.Lock()
		h.iscsiadm(c.Args)
		h.mu.Unlock()
		go func() { seen <- hg.running() }()
		return hg.reply(false), true
	}
	const deadline = 800 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	start := time.Now()
	err := stageWith(ctx, np, stageRequest(volumeID, path, addrA))
	took := time.Since(start)
	wantCode(t, "a deadline during the login", err, codes.DeadlineExceeded)
	if took > deadline+commandWaitDelay {
		t.Errorf("the stage took %s", took)
	}
	if !<-seen {
		t.Fatalf("iscsiadm did not run")
	}
	if left := hg.left(5 * time.Second); left != 0 {
		t.Errorf("%d processes of iscsiadm still run", left)
	}
	if got := cleanupsRan(h); len(got) != 0 {
		t.Errorf("the stage ran %q", got)
	}
	lockFree(t, "a deadline during the login", np)
	wantKept(t, "a deadline during the login", h, target, portals(addrA), portals(addrA))

	h.intercept = nil
	h.run.forget()
	if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
		t.Fatalf("the stage sent again: %v", err)
	}
	if got := loginsRan(h); len(got) != 0 {
		t.Errorf("the stage sent again logged in at %q", got)
	}
	onlyMountOf(t, h, path, target)
	wantKept(t, "the stage sent again", h, target, portals(addrA), portals(addrA))
}

// A stage whose call ends while a command of the mount library or its
// mount runs, a check of fsck whose checker runs as its child among them,
// answers the code of the call within the WaitDelay, leaves neither the
// command nor its child running, runs no cleanup and frees the lock: the
// probe, fsck, mkfs, resize2fs, the mount, and fsck once more with a call
// canceled. The stage sent again then mounts the volume once (Testing step
// 27, question 129).
func TestStageWhoseCallEndsDuringAFileSystemCommand(t *testing.T) {
	for _, c := range []struct {
		tool     string
		fs       string // the file system of the disk
		size     int64  // the size of the disk; its file system has 1 GiB
		err      error
		code     codes.Code
		mountRan bool // whether the staging path holds the mount after the call
	}{
		{"blkid", "", 1 << 30, context.DeadlineExceeded, codes.DeadlineExceeded, false},
		{"fsck", "ext4", 1 << 30, context.DeadlineExceeded, codes.DeadlineExceeded, false},
		{"fsck", "ext4", 1 << 30, context.Canceled, codes.Canceled, false},
		{"mkfs.ext4", "", 1 << 30, context.DeadlineExceeded, codes.DeadlineExceeded, false},
		{"resize2fs", "ext4", 2 << 30, context.DeadlineExceeded, codes.DeadlineExceeded, true},
		{"mount", "ext4", 1 << 30, context.DeadlineExceeded, codes.DeadlineExceeded, false},
	} {
		what := c.tool + ", " + c.err.Error()
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		target := targetOf(volumeID)
		holding(h, c.fs, c.size, 1<<30)
		ending := newEndingCall(true)
		hg := newFakeHung(t)
		var ended <-chan time.Time
		h.intercept = func(fc fakeCall) (fakeReply, bool) {
			if fc.Name != c.tool || ended != nil {
				return fakeReply{}, false
			}
			ended = hg.endWhenRunning(ending, c.err)
			return hg.reply(false), true
		}
		err := stageWith(ending, np, stageRequest(volumeID, path, addrA))
		returned := time.Now()
		wantCode(t, what, err, c.code)
		if ended == nil {
			t.Errorf("%s: the stage did not run it", what)
			continue
		}
		if took := returned.Sub(<-ended); took >= commandWaitDelay {
			t.Errorf("%s: the stage returned %s after its call ended", what, took)
		}
		if left := hg.left(5 * time.Second); left != 0 {
			t.Errorf("%s: %d processes still run", what, left)
		}
		if got := cleanupsRan(h); len(got) != 0 {
			t.Errorf("%s: the stage ran %q", what, got)
		}
		if got := len(h.mountsAt(path)) == 1; got != c.mountRan {
			t.Errorf("%s: the staging path holds %+v", what, h.mountsAt(path))
		}
		lockFree(t, what, np)
		wantKept(t, what, h, target, portals(addrA), portals(addrA))

		h.intercept = nil
		if err := stage(t, np, stageRequest(volumeID, path, addrA)); err != nil {
			t.Errorf("%s: the stage sent again: %v", what, err)
			continue
		}
		onlyMountOf(t, h, path, target)
	}
}

// A publish whose bind does not end, an unpublish whose umount does not
// end, an unstage whose umount or logout does not end, and a stage whose
// unmount of a stale mount at its staging path does not end, answer the
// code of the call once it ends, and leave no process running. The publish
// leaves no target path; the unpublish forces nothing and keeps the bind;
// the unstage runs no forced umount and no logout after its umount, and no
// delete after its logout; the stage keeps the stale mount and runs no
// iscsiadm. Each frees the lock, and its retry answers OK.
func TestOtherCallsEndTheirCommandsWithTheCall(t *testing.T) {
	for _, c := range []struct {
		what  string
		match func(fc fakeCall) bool
		run   func(ctx context.Context, np *NodePlugin, staging, target string) error
		check func(t *testing.T, h *fakeHost, staging, target string)
	}{
		{"a publish whose bind does not end", func(fc fakeCall) bool {
			return fc.Name == "mount" && slices.Contains(fc.Args, "bind")
		}, func(ctx context.Context, np *NodePlugin, staging, target string) error {
			_, err := np.NodePublishVolume(ctx, publishOf(volumeID, staging, target, capability("ext4", writer), false))
			return err
		}, func(t *testing.T, h *fakeHost, staging, target string) {
			absent(t, "a publish whose bind does not end", target)
		}},
		{"an unpublish whose umount does not end", func(fc fakeCall) bool {
			return fc.Name == "umount"
		}, func(ctx context.Context, np *NodePlugin, staging, target string) error {
			return unpublishWith(ctx, np, volumeID, target)
		}, func(t *testing.T, h *fakeHost, staging, target string) {
			if got := h.run.ranOf("umount"); len(got) != 1 {
				t.Errorf("an unpublish whose umount does not end ran %q", got)
			}
			if len(h.mountsAt(target)) != 1 {
				t.Errorf("an unpublish whose umount does not end: the target path holds %+v", h.mountsAt(target))
			}
		}},
		{"an unstage whose umount does not end", func(fc fakeCall) bool {
			return fc.Name == "umount"
		}, func(ctx context.Context, np *NodePlugin, staging, target string) error {
			return unstageWith(ctx, np, volumeID, staging)
		}, func(t *testing.T, h *fakeHost, staging, target string) {
			if got := h.run.ranOf("umount"); len(got) != 1 {
				t.Errorf("an unstage whose umount does not end ran %q", got)
			}
			if got := cleanupsRan(h); len(got) != 0 {
				t.Errorf("an unstage whose umount does not end ran %q", got)
			}
		}},
		{"an unstage whose logout does not end", func(fc fakeCall) bool {
			return fc.Name == "iscsiadm" && readISCSIADM(fc.Args).logout
		}, func(ctx context.Context, np *NodePlugin, staging, target string) error {
			return unstageWith(ctx, np, volumeID, staging)
		}, func(t *testing.T, h *fakeHost, staging, target string) {
			if got := h.run.ranOf("iscsiadm"); slices.ContainsFunc(got, func(l string) bool { return strings.HasSuffix(l, "-o delete") }) {
				t.Errorf("an unstage whose logout does not end ran %q", got)
			}
		}},
		{"a stage whose unmount of a stale mount does not end", func(fc fakeCall) bool {
			return fc.Name == "umount"
		}, func(ctx context.Context, np *NodePlugin, staging, target string) error {
			return stageWith(ctx, np, stageRequest(volumeID, staging, addrA))
		}, func(t *testing.T, h *fakeHost, staging, target string) {
			if got := h.run.ranOf("iscsiadm"); len(got) != 0 {
				t.Errorf("a stage whose unmount of a stale mount does not end ran %q", got)
			}
			if at := h.mountsAt(staging); len(at) != 1 {
				t.Errorf("a stage whose unmount of a stale mount does not end: the staging path holds %+v", at)
			}
		}},
	} {
		h := newFakeHost(t)
		np := h.plugin()
		dir := t.TempDir()
		staging, target := filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")
		s := stagedVolume(t, h, staging, "rw,relatime", "rw")
		switch {
		case strings.HasPrefix(c.what, "an unpublish"):
			if err := publish(t, np, publishRequest(staging, target)); err != nil {
				t.Fatalf("%s: the publish: %v", c.what, err)
			}
		case strings.HasPrefix(c.what, "a stage"):
			h.logout(s)
		}
		h.run.forget()
		ending := newEndingCall(true)
		hg := newFakeHung(t)
		var ended <-chan time.Time
		h.intercept = func(fc fakeCall) (fakeReply, bool) {
			if !c.match(fc) || ended != nil {
				return fakeReply{}, false
			}
			ended = hg.endWhenRunning(ending, context.DeadlineExceeded)
			return hg.reply(false), true
		}
		err := c.run(ending, np, staging, target)
		returned := time.Now()
		wantCode(t, c.what, err, codes.DeadlineExceeded)
		if ended == nil {
			t.Errorf("%s: the call did not run it", c.what)
			continue
		}
		if took := returned.Sub(<-ended); took >= commandWaitDelay {
			t.Errorf("%s: the call returned %s after it ended", c.what, took)
		}
		if left := hg.left(5 * time.Second); left != 0 {
			t.Errorf("%s: %d processes still run", c.what, left)
		}
		if got := h.run.ranOf("umount"); slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "-f") }) {
			t.Errorf("%s: the call ran %q", c.what, got)
		}
		c.check(t, h, staging, target)
		lockFree(t, c.what, np)

		h.intercept = nil
		if err := c.run(call(t), np, staging, target); err != nil {
			t.Errorf("%s: the retry: %v", c.what, err)
		}
	}
}
