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
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
	"time"

	"google.golang.org/grpc/status"
	mount "k8s.io/mount-utils"
	kexec "k8s.io/utils/exec"
)

// commandWaitDelay bounds the wait for the output of a command that its call
// stopped, when a process that left its group keeps that output open. The
// node's tests shorten it.
var commandWaitDelay = 5 * time.Second

// execCommand makes the command that command sets up. The node's tests put a
// fake of each tool in its place.
var execCommand = exec.CommandContext

// command makes a command that ends with the call of ctx (questions 60 and
// 129). It starts in a process group of its own, and when ctx is done its
// Cancel kills the whole group, so that the children of the command, such as
// the checker that fsck starts, stop with it. A command that waits in the
// kernel ends only when that wait ends, and its call waits for it (question
// 137).
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := execCommand(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return killGroup(cmd.Process)
	}
	cmd.WaitDelay = commandWaitDelay
	return cmd
}

// killGroup kills the process group that p leads with SIGKILL: kill with the
// group's number, which is p's, made negative. A group that is gone answers
// os.ErrProcessDone, so that the command's own exit status stays its error.
func killGroup(p *os.Process) error {
	err := syscall.Kill(-p.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// callError answers the error of the call's context, DeadlineExceeded or
// Canceled, when the call ended before err came, and err otherwise.
func callError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err()
	}
	return err
}

// callExec is the node's runner of the mount library's commands, blkid, fsck,
// mkfs and resize2fs among them, in place of k8s.io/utils/exec. Each command
// is made by command with the call's context, so that it and its children end
// with the call (question 129). Its errors take the forms that
// k8s.io/utils/exec gives, which the library reads. LookPath is the
// library's.
type callExec struct {
	kexec.Interface
	ctx context.Context
}

func (e callExec) Command(cmd string, args ...string) kexec.Cmd {
	return (*callCmd)(command(e.ctx, cmd, args...))
}

// CommandContext makes the command with ctx in place of the call's. The
// library does not call it.
func (e callExec) CommandContext(ctx context.Context, cmd string, args ...string) kexec.Cmd {
	return (*callCmd)(command(ctx, cmd, args...))
}

// callCmd is a command of callExec.
type callCmd exec.Cmd

var _ kexec.Cmd = &callCmd{}

func (c *callCmd) Run() error {
	return execError((*exec.Cmd)(c).Run())
}

func (c *callCmd) CombinedOutput() ([]byte, error) {
	out, err := (*exec.Cmd)(c).CombinedOutput()
	return out, execError(err)
}

func (c *callCmd) Output() ([]byte, error) {
	out, err := (*exec.Cmd)(c).Output()
	return out, execError(err)
}

func (c *callCmd) SetDir(dir string)       { c.Dir = dir }
func (c *callCmd) SetStdin(in io.Reader)   { c.Stdin = in }
func (c *callCmd) SetStdout(out io.Writer) { c.Stdout = out }
func (c *callCmd) SetStderr(out io.Writer) { c.Stderr = out }
func (c *callCmd) SetEnv(env []string)     { c.Env = env }

func (c *callCmd) StdoutPipe() (io.ReadCloser, error) {
	r, err := (*exec.Cmd)(c).StdoutPipe()
	return r, execError(err)
}

func (c *callCmd) StderrPipe() (io.ReadCloser, error) {
	r, err := (*exec.Cmd)(c).StderrPipe()
	return r, execError(err)
}

func (c *callCmd) Start() error {
	return execError((*exec.Cmd)(c).Start())
}

func (c *callCmd) Wait() error {
	return execError((*exec.Cmd)(c).Wait())
}

// Stop kills the command's process group, as the end of its call does.
func (c *callCmd) Stop() {
	if c.Process != nil {
		killGroup(c.Process)
	}
}

// execError turns an error of os/exec as k8s.io/utils/exec does: an exit
// status into ExitErrorWrapper, and a tool that cannot be found or run into
// ErrExecutableNotFound. The library compares them by type and by value.
func execError(err error) error {
	if err == nil {
		return nil
	}
	switch e := err.(type) {
	case *exec.ExitError:
		return &kexec.ExitErrorWrapper{ExitError: e}
	case *fs.PathError:
		return kexec.ErrExecutableNotFound
	case *exec.Error:
		if e.Err == exec.ErrNotFound {
			return kexec.ErrExecutableNotFound
		}
	}
	return err
}

// callMounter runs mount and umount with the call's context, which the
// library's Mounter does not. Its other methods are the library's.
type callMounter struct {
	mount.Interface
	ctx context.Context
}

func withCall(ctx context.Context, mounter mount.Interface) *callMounter {
	return &callMounter{Interface: mounter, ctx: ctx}
}

func (m *callMounter) Mount(source, target, fstype string, options []string) error {
	return m.MountSensitive(source, target, fstype, options, nil)
}

// MountSensitive mounts as the library does: a bind first, then a remount
// with the options, which a bind ignores.
func (m *callMounter) MountSensitive(source, target, fstype string, options, sensitiveOptions []string) error {
	bind, bindOpts, remountOpts, remountSensitive := mount.MakeBindOptsSensitive(options, sensitiveOptions)
	if !bind {
		return m.mount(mount.MakeMountArgsSensitive(source, target, fstype, options, sensitiveOptions))
	}
	if err := m.mount(mount.MakeMountArgsSensitive(source, target, fstype, bindOpts, nil)); err != nil {
		return err
	}
	return m.mount(mount.MakeMountArgsSensitive(source, target, fstype, remountOpts, remountSensitive))
}

// mount runs mount(8); its error has logArgs, where each sensitive option is
// <masked>, as the library's error has.
func (m *callMounter) mount(args []string, logArgs string) error {
	if out, err := command(m.ctx, "mount", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("mount failed: %v\nMounting command: mount\nMounting arguments: %s\nOutput: %s",
			err, logArgs, out)
	}
	return nil
}

// Unmount runs umount. It answers every failure, "not mounted" among them,
// which the library can take as done.
func (m *callMounter) Unmount(target string) error {
	return umount(m.ctx, target)
}

// UnmountWithForce runs umount for umountTimeout at most, then umount -f, as
// the library does, both within the time of the call.
func (m *callMounter) UnmountWithForce(target string, umountTimeout time.Duration) error {
	ctx, cancel := context.WithTimeout(m.ctx, umountTimeout)
	defer cancel()
	err := umount(ctx, target)
	if err != nil && ctx.Err() != nil && m.ctx.Err() == nil {
		err = umount(m.ctx, "-f", target)
	}
	return err
}

func umount(ctx context.Context, args ...string) error {
	if out, err := command(ctx, "umount", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("unmount failed: %v\nUnmounting arguments: %v\nOutput: %s", err, args, out)
	}
	return nil
}
