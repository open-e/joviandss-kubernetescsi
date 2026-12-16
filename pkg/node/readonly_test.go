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
)

// The tests of impl_plugin_node_stage_mounts_reader_only_volume_read_only
// (stage 5): SINGLE_NODE_READER_ONLY, and a writer whose mount flags end
// with ro, stage the volume read-only. A blank disk is formatted as ext4
// once by the node, an existing file system is mounted read-only as it
// is, and neither is repaired or grown (questions 104, 131 and 153).

const (
	writer = csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER
	reader = csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY
)

// A stage is read-only for SINGLE_NODE_READER_ONLY, whatever its flags, and
// for a writer whose flags hold ro as the last of ro and rw, each option
// of each flag read in order, a flag of several options among them.
func TestStageReadOnly(t *testing.T) {
	for _, c := range []struct {
		mode  csi.VolumeCapability_AccessMode_Mode
		flags []string
		ro    bool
	}{
		{reader, nil, true},
		{reader, []string{"rw"}, true},
		{writer, nil, false},
		{writer, []string{"noatime"}, false},
		{writer, []string{"ro"}, true},
		{writer, []string{"rw,ro"}, true},
		{writer, []string{"ro,rw"}, false},
		{writer, []string{"ro,noatime"}, true},
		{writer, []string{"noatime", "ro"}, true},
		{writer, []string{"ro", "rw"}, false},
		{writer, []string{"rw", "noatime, ro"}, true},
		{writer, []string{"rob"}, false},
	} {
		if got := stageReadOnly(capability("ext4", c.mode, c.flags...)); got != c.ro {
			t.Errorf("%s %q: read-only %t, want %t", c.mode, c.flags, got, c.ro)
		}
	}
}

// The mount flags reach the library in their order, without their options
// ro and rw, and with a standalone ro last when the stage is read-only:
// the library takes ro only as an option of its own.
func TestStageMountOptions(t *testing.T) {
	for _, c := range []struct {
		mode  csi.VolumeCapability_AccessMode_Mode
		flags []string
		want  []string
	}{
		{writer, nil, nil},
		{reader, nil, []string{"ro"}},
		{reader, []string{"rw"}, []string{"ro"}},
		{writer, []string{"ro,noatime", "nodiratime"}, []string{"noatime", "nodiratime", "ro"}},
		{writer, []string{"noatime,ro", "rw,sync"}, []string{"noatime", "sync"}},
		{writer, []string{"rw,ro"}, []string{"ro"}},
		{writer, []string{"ro,rw"}, nil},
		{writer, []string{"discard,noatime"}, []string{"discard,noatime"}},
	} {
		vc := capability("ext4", c.mode, c.flags...)
		if got := stageMountOptions(vc, stageReadOnly(vc)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: %q, want %q", c.mode, c.flags, got, c.want)
		}
	}
}

// unstage sends NodeUnstageVolume of the volume at path.
func unstage(t *testing.T, np *NodePlugin, path string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := np.NodeUnstageVolume(ctx, &csi.NodeUnstageVolumeRequest{VolumeId: volumeID, StagingTargetPath: path}); err != nil {
		t.Fatalf("the unstage: %v", err)
	}
}

// readOnlyMount fails the test unless the mounts that ran are one mount of
// fs whose last option is a standalone ro, and the staging path holds it
// read-only.
func readOnlyMount(t *testing.T, what string, h *fakeHost, path, fs string) {
	t.Helper()
	got := mountsRan(h)
	if len(got) != 1 || got[0].fs != fs || len(got[0].opts) == 0 || got[0].opts[len(got[0].opts)-1] != "ro" {
		t.Errorf("%s: the mounts %+v, want one read-only of %s", what, got, fs)
	}
	if at := h.mountsAt(path); len(at) != 1 || !strings.HasPrefix(at[0].Opts, "ro,") {
		t.Errorf("%s: the staging path holds %+v", what, at)
	}
}

// A first read-only stage of a blank disk, by the access mode or by the
// flags, formats it once as ext4 itself, with the library's arguments, and
// mounts it read-only, though the disk holds data past its first 4 KiB:
// no command but the probe reads it before the format, and nothing is
// repaired or grown. An identical retry answers OK and runs nothing. After
// the unstage the same stage, and a writable one, find the file system and
// format nothing. A writer with ro,rw stages writable (Testing step 28,
// questions 131, 153 and 172).
func TestStageReadOnlyFormatsABlankDiskOnceThenMountsItReadOnly(t *testing.T) {
	for _, c := range []struct {
		mode  csi.VolumeCapability_AccessMode_Mode
		flags []string
	}{
		{reader, nil},
		{reader, []string{"rw"}},
		{writer, []string{"ro"}},
		{writer, []string{"rw,ro"}},
		{writer, []string{"noatime,ro"}},
	} {
		what := c.mode.String() + " " + strings.Join(c.flags, " ")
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
		req := stageRequest(volumeID, path, addrA)
		req.VolumeCapability = capability("ext4", c.mode, c.flags...)

		if err := stage(t, np, req); err != nil {
			t.Errorf("%s: the stage: %v", what, err)
			continue
		}
		formats := 0
		for _, call := range h.run.ran() {
			switch {
			case call.Name == "mkfs.ext4":
				formats++
				if len(call.Args) != 3 || call.Args[0] != "-F" || call.Args[1] != "-m0" || !strings.HasPrefix(call.Args[2], "/proc/") {
					t.Errorf("%s: the format %s", what, call)
				}
			case formats == 0 && call.Name != "iscsiadm" && call.Name != "blkid":
				t.Errorf("%s: before the format the stage ran %s", what, call)
			case !slices.Contains([]string{"iscsiadm", "blkid", "mount"}, call.Name):
				t.Errorf("%s: the stage ran %s", what, call)
			}
		}
		if formats != 1 {
			t.Errorf("%s: %d formats, want one", what, formats)
		}
		readOnlyMount(t, what, h, path, "ext4")
		if v := h.volume(targetOf(volumeID)); v.fs != "ext4" {
			t.Errorf("%s: the disk holds %q", what, v.fs)
		}

		h.run.forget()
		if err := stage(t, np, req); err != nil {
			t.Errorf("%s: the identical retry: %v", what, err)
		}
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("%s: the identical retry ran %v", what, got)
		}

		unstage(t, np, path)
		h.run.forget()
		if err := stage(t, np, req); err != nil {
			t.Errorf("%s: the stage after the unstage: %v", what, err)
		}
		if got := h.run.ranOf("mkfs.ext4", "fsck", "blockdev", "resize2fs"); len(got) != 0 {
			t.Errorf("%s: the stage after the unstage ran %q", what, got)
		}
		readOnlyMount(t, what+", after the unstage", h, path, "ext4")

		unstage(t, np, path)
		h.run.forget()
		req.VolumeCapability = capability("ext4", writer)
		if err := stage(t, np, req); err != nil {
			t.Errorf("%s: the writable stage after the unstage: %v", what, err)
		}
		if got := h.run.ranOf("mkfs.ext4"); len(got) != 0 {
			t.Errorf("%s: the writable stage formatted the volume: %q", what, got)
		}
		if at := h.mountsAt(path); len(at) != 1 || !strings.HasPrefix(at[0].Opts, "rw,") {
			t.Errorf("%s: the writable stage: the staging path holds %+v", what, at)
		}
	}

	// ro,rw: the last of the two wins, and the stage is writable
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	req := stageRequest(volumeID, path, addrA)
	req.VolumeCapability = capability("ext4", writer, "ro,rw")
	if err := stage(t, np, req); err != nil {
		t.Fatalf("ro,rw: the stage: %v", err)
	}
	if got := mountsRan(h); len(got) != 1 || slices.Contains(got[0].opts, "ro") {
		t.Errorf("ro,rw: the mounts %+v, want one writable", got)
	}
	if got := h.run.ranOf("blockdev"); len(got) == 0 {
		t.Errorf("ro,rw: no check of the grow ran")
	}
}

// A read-only stage of a disk that holds a file system mounts it read-only
// as it is, with the type that it holds: ext4, or XFS when no type is
// named. It formats, repairs and grows nothing, though the disk is larger
// than the file system, and a retry runs no grow either (questions 104
// and 168).
func TestStageReadOnlyMountsAnExistingFileSystemAsItIs(t *testing.T) {
	for _, c := range []struct {
		fs    string
		mode  csi.VolumeCapability_AccessMode_Mode
		flags []string
	}{
		{"ext4", reader, nil},
		{"ext4", writer, []string{"ro"}},
		{"xfs", reader, nil},
		{"xfs", writer, []string{"noatime", "ro"}},
	} {
		what := c.fs + ", " + c.mode.String() + " " + strings.Join(c.flags, " ")
		h := newFakeHost(t)
		np := h.plugin()
		path := filepath.Join(t.TempDir(), "globalmount")
		v := holding(h, c.fs, 2<<30, 1<<30)
		req := stageRequest(volumeID, path, addrA)
		req.VolumeCapability = capability("ext4", c.mode, c.flags...)
		if c.fs != "ext4" {
			req = untyped(req)
		}

		if err := stage(t, np, req); err != nil {
			t.Errorf("%s: the stage: %v", what, err)
			continue
		}
		readOnlyMount(t, what, h, path, c.fs)
		if got := h.run.ranOf("mkfs.ext4", "fsck", "blockdev", "dumpe2fs", "resize2fs"); len(got) != 0 {
			t.Errorf("%s: the stage ran %q", what, got)
		}
		h.run.forget()
		if err := stage(t, np, req); err != nil {
			t.Errorf("%s: the retry: %v", what, err)
		}
		if got := h.run.ran(); len(got) != 0 {
			t.Errorf("%s: the retry ran %v", what, got)
		}
		if v.fs != c.fs || v.fsSize != 1<<30 {
			t.Errorf("%s: the disk holds %s of %d bytes", what, v.fs, v.fsSize)
		}
	}
}

// The flags reach the mount as sensitive options, the standalone ro last,
// which the error of a mount that fails names <masked>; and the format of
// a read-only stage that fails answers Internal with its output, mounts
// nothing, and cleans up. A probe of the library that disagrees with the
// stage's keeps its FailedPrecondition (TestStageProbesThatDisagree).
func TestStageReadOnlyMountsAndErrors(t *testing.T) {
	h := newFakeHost(t)
	np := h.plugin()
	path := filepath.Join(t.TempDir(), "globalmount")
	holding(h, "ext4", 1<<30, 1<<30)
	h.intercept = failMount
	req := stageRequest(volumeID, path, addrA)
	req.VolumeCapability = capability("ext4", writer, "noatime,ro", "nodiratime", "rw,sync", "ro")
	err := stage(t, np, req)
	wantCode(t, "a read-only mount that fails", err, codes.Internal, "defaults,<masked>,<masked>,<masked>,<masked>")
	for _, flag := range []string{"noatime", "nodiratime", "sync"} {
		if strings.Contains(err.Error(), flag) {
			t.Errorf("the error names the flag %s: %v", flag, err)
		}
	}
	if got := mountsRan(h); len(got) != 1 || !reflect.DeepEqual(got[0].opts, []string{"defaults", "noatime", "nodiratime", "sync", "ro"}) {
		t.Errorf("the mounts %+v", got)
	}

	h = newFakeHost(t)
	np = h.plugin()
	path = filepath.Join(t.TempDir(), "globalmount")
	h.intercept = func(c fakeCall) (fakeReply, bool) {
		return fakeReply{Out: "mkfs.ext4: Device size reported to be zero.\n", Exit: 1}, c.Name == "mkfs.ext4"
	}
	req = stageRequest(volumeID, path, addrA)
	req.VolumeCapability = capability("ext4", reader)
	err = stage(t, np, req)
	wantCode(t, "a format that fails", err, codes.Internal, "Unable to format", "Device size reported to be zero")
	if got := mountsRan(h); len(got) != 0 {
		t.Errorf("a format that fails: the mounts %+v", got)
	}
	wantNoneOf(t, "a format that fails", h, targetOf(volumeID))
}
