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
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	mount "k8s.io/mount-utils"
	kexec "k8s.io/utils/exec"
)

// ext4FormatExec runs the mount library's commands on one disk, for a
// stage or for a grow, and holds the library to what the node knows of the
// disk: fs, the file system that the stage's own probe read, "" for none,
// or ext4 once ext4FormatExec has formatted the disk.
//
// Every probe of the disk, blkid, has to read fs. A probe that reads another
// file system, or none, answers FailedPrecondition, and the library then
// repairs, formats, mounts and grows nothing: two probes of one disk that
// disagree leave it as it is, for a retry to probe again. Without the check
// the library goes by its own probe alone: it formats a disk on which the
// stage found ext4, repairs and mounts one on which it found another type,
// and grows nothing on a mount whose probe finds none.
//
// It runs mkfs.ext4 alone, and only on a disk on which the probe found no
// file system (questions 164 and 172). The library formats with the type it
// is given, which for a disk that the stage mounts with the type it holds
// can be another (question 168).
type ext4FormatExec struct {
	kexec.Interface
	device  string
	fs      string
	refusal error
}

func (e *ext4FormatExec) Command(name string, args ...string) kexec.Cmd {
	cmd := e.Interface.Command(name, args...)
	switch {
	case name == "blkid":
		return &checkedProbe{Cmd: cmd, disk: e}
	case strings.HasPrefix(name, "mkfs."):
		return &checkedMkfs{Cmd: cmd, disk: e, name: name}
	}
	return cmd
}

// refuse records the refusal that the caller answers in place of the
// library's own error.
func (e *ext4FormatExec) refuse(format string, args ...any) error {
	e.refusal = status.Errorf(codes.FailedPrecondition, format, args...)
	return e.refusal
}

// checkedProbe is a probe of the disk, which has to read what the node knows
// of it.
type checkedProbe struct {
	kexec.Cmd
	disk *ext4FormatExec
}

func (c *checkedProbe) CombinedOutput() ([]byte, error) {
	out, err := c.Cmd.CombinedOutput()
	got, readErr := probeReading(c.disk.device, out, err)
	if readErr != nil || got == c.disk.fs {
		// a probe that fails is the library's error to answer
		return out, err
	}
	return nil, c.disk.refuse("Device %s: a probe reads %s where the node expects %s: the node repairs, formats, mounts and grows nothing on it until a probe agrees",
		c.disk.device, fsName(got), fsName(c.disk.fs))
}

// checkedMkfs is a format of the disk, which runs as mkfs.ext4 on a disk with
// no file system, and not otherwise.
type checkedMkfs struct {
	kexec.Cmd
	disk *ext4FormatExec
	name string
}

func (c *checkedMkfs) CombinedOutput() ([]byte, error) {
	if c.name != "mkfs.ext4" {
		return nil, c.disk.refuse("Device %s: %s is refused, the node formats ext4 alone", c.disk.device, c.name)
	}
	if c.disk.fs != "" {
		return nil, c.disk.refuse("Device %s holds %s: mkfs.ext4 is refused", c.disk.device, fsName(c.disk.fs))
	}
	out, err := c.Cmd.CombinedOutput()
	if err == nil {
		c.disk.fs = "ext4"
	}
	return out, err
}

// probeReading reads the output of a probe as the mount library reads it,
// by handing it to the library's own GetDiskFormat.
func probeReading(device string, out []byte, err error) (string, error) {
	m := mount.SafeFormatAndMount{Exec: replayExec{out: out, err: err}}
	return m.GetDiskFormat(device)
}

// replayExec answers every command with an output and an error that a
// command has already given.
type replayExec struct {
	kexec.Interface
	out []byte
	err error
}

func (r replayExec) Command(string, ...string) kexec.Cmd {
	return replayCmd{out: r.out, err: r.err}
}

// replayCmd is the command of replayExec. It has CombinedOutput alone, which
// is what the library's probe calls.
type replayCmd struct {
	kexec.Cmd
	out []byte
	err error
}

func (r replayCmd) CombinedOutput() ([]byte, error) {
	return r.out, r.err
}

// fsName names what a probe reads, in a message.
func fsName(fs string) string {
	if fs == "" {
		return "no file system"
	}
	return fs
}
