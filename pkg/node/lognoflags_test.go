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
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
)

// The tests of impl_plugin_node_log_names_no_mount_flags (stage 5): no
// mount flag of a capability reaches the node's log, at any level, nor an
// error that a call answers, which the server logs at Warn; the stage logs
// the capability by its access mode and its type alone. The mount library
// masks the flags in its own log, klog, which the tests do not read.

// secretFlags are mount flags that the log must not show, and secrets the
// words of them that it must not hold.
var (
	secretFlags = []string{"x-first=hunter2", "x-second-s3cr3t,noatime"}
	secrets     = []string{"hunter2", "s3cr3t"}
)

// wantNoSecret fails the test when a line of the log, or the error, holds a
// word of the flags.
func wantNoSecret(t *testing.T, what string, logged *fakeLog, err error) {
	t.Helper()
	for _, s := range secrets {
		for _, l := range logged.of("") {
			if strings.Contains(l, s) {
				t.Errorf("%s: the log line %q names a mount flag", what, l)
			}
		}
		if err != nil && strings.Contains(err.Error(), s) {
			t.Errorf("%s: the error %q names a mount flag", what, err)
		}
	}
}

// The flags reach the mount, and neither the log at the level Trace nor an
// error: of a stage that formats and mounts a blank disk, of the stage
// sent again, of a stage whose mount fails, whose answer writes <masked>
// for each flag, of a stage whose mkfs fails, of a read-only stage whose
// mount fails, and of a publish and an unpublish of the capability. The
// stage logs the access mode and whether the capability is a block one.
func TestNodeLogNamesNoMountFlag(t *testing.T) {
	failMkfs := func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Out: "mkfs.ext4: Device size reported to be zero.\n", Exit: 1}, c.Name == "mkfs.ext4"
	}
	for _, c := range []struct {
		what     string
		disk     string // the file system of the disk, "" for none
		mode     csi.VolumeCapability_AccessMode_Mode
		fail     func(c fakeCall) (fakeReply, bool)
		code     codes.Code
		masked   string // what the answer names in place of the flags
		publish  bool
		sentBack bool
	}{
		{what: "a stage that formats and mounts", mode: writer, code: codes.OK, publish: true, sentBack: true},
		{what: "a stage whose mount fails", disk: "ext4", mode: writer, fail: failMount, code: codes.Internal, masked: "<masked>,<masked>"},
		{what: "a stage whose mkfs fails", mode: writer, fail: failMkfs, code: codes.Internal, masked: "<masked>"},
		{what: "a read-only stage whose mount fails", disk: "ext4", mode: reader, fail: failMount, code: codes.Internal,
			masked: "<masked>,<masked>,<masked>"},
	} {
		h := newFakeHost(t)
		np, logged := h.pluginLogged()
		dir := t.TempDir()
		staging, target := filepath.Join(dir, "globalmount"), filepath.Join(dir, "mount")
		holding(h, c.disk, 1<<30, 1<<30)
		req := stageRequest(volumeID, staging, addrA)
		req.VolumeCapability = capability("ext4", c.mode, secretFlags...)
		h.intercept = c.fail
		err := stage(t, np, req)
		wantCode(t, c.what, err, c.code, c.masked)
		wantNoSecret(t, c.what, logged, err)
		if want := "access mode " + c.mode.String() + ", block false"; !slices.ContainsFunc(logged.of("debug"), func(l string) bool {
			return strings.Contains(l, want)
		}) {
			t.Errorf("%s: no Debug line names %q: %q", c.what, want, logged.of("debug"))
		}
		var flagged bool
		for _, m := range mountsRan(h) {
			flagged = flagged || slices.Contains(m.opts, "x-first=hunter2")
		}
		if !flagged && c.what != "a stage whose mkfs fails" {
			t.Errorf("%s: no mount carried the flags: %+v", c.what, mountsRan(h))
		}
		if c.sentBack {
			err := stage(t, np, req)
			if err != nil {
				t.Errorf("%s: sent again: %v", c.what, err)
			}
			wantNoSecret(t, c.what+", sent again", logged, err)
		}
		if c.publish {
			preq := publishOf(volumeID, staging, target, req.VolumeCapability, true)
			err := publish(t, np, preq)
			if err != nil {
				t.Errorf("%s: the publish: %v", c.what, err)
			}
			err = publish(t, np, publishOf(volumeID, staging, target, req.VolumeCapability, false))
			wantCode(t, c.what+": a publish of the other readonly", err, codes.AlreadyExists)
			wantNoSecret(t, c.what+": the publishes", logged, err)
			err = unpublishWith(call(t), np, volumeID, target)
			if err != nil {
				t.Errorf("%s: the unpublish: %v", c.what, err)
			}
			wantNoSecret(t, c.what+": the unpublish", logged, err)
		}
	}
}
