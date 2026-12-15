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
	"slices"
	"strings"
	"syscall"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	mount "k8s.io/mount-utils"
)

var (
	hostDev       = "/host/dev"
	hostSysBlock  = "/host/sys/dev/block"
	nodeMountInfo = "/proc/self/mountinfo"
	// Linux escapes space, tab, newline and backslash in the mountpoint
	// field of mountinfo. One Replacer decodes the four in a single pass,
	// so that a literal backslash sequence survives.
	mountPathEscapes = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
)

// stagingLayers lists the mounts at path, from the node's mountinfo, the
// visible one first. Of two mounts at one path, the one that names the other
// as its parent is above it.
func stagingLayers(path string) ([]mount.MountInfo, error) {
	infos, err := mount.ParseMountInfo(nodeMountInfo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "Unable to read the mounts of the node: %s", err.Error())
	}
	var at []mount.MountInfo
	for _, mi := range infos {
		mi.MountPoint = mountPathEscapes.Replace(mi.MountPoint)
		if mi.MountPoint == path {
			at = append(at, mi)
		}
	}
	return visibleFirst(at), nil
}

// visibleFirst orders the mounts of one path, the visible one first.
func visibleFirst(at []mount.MountInfo) []mount.MountInfo {
	var ordered []mount.MountInfo
	for len(at) > 0 {
		top := -1
		for i := range at {
			covered := false
			for j := range at {
				if j != i && at[j].ParentID == at[i].ID {
					covered = true
					break
				}
			}
			if !covered {
				top = i
				break
			}
		}
		if top < 0 {
			// a loop, which mountinfo does not hold: keep its order
			return append(ordered, at...)
		}
		ordered = append(ordered, at[top])
		at = append(at[:top], at[top+1:]...)
	}
	return ordered
}

// devNumbers splits a device number of Linux into its major and minor
// numbers, as glibc's major() and minor() do.
func devNumbers(dev uint64) (int, int) {
	major := ((dev >> 8) & 0xfff) | ((dev >> 32) &^ 0xfff)
	minor := (dev & 0xff) | ((dev >> 12) &^ 0xff)
	return int(major), int(minor)
}

func stageDevicePath(portal, target, lun string) string {
	return strings.Join([]string{filepath.Join(hostDev, "disk/by-path/ip"), portal, "iscsi", target, "lun", lun}, "-")
}

// linkDevice gives the device numbers and the path of the block device that
// the by-path link of portal, target and lun points to. The link exists only
// while the volume is attached. Its own st_dev is that of devtmpfs and never
// matches a mount, so the numbers are the st_rdev of the device it resolves
// to.
func linkDevice(portal, target, lun string) (int, int, string, bool) {
	link := stageDevicePath(portal, target, lun)
	dev, err := filepath.EvalSymlinks(link)
	if err != nil {
		return 0, 0, "", false
	}
	fi, err := os.Stat(dev)
	if err != nil || fi.Mode()&os.ModeDevice == 0 || fi.Mode()&os.ModeCharDevice != 0 {
		return 0, 0, "", false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, "", false
	}
	major, minor := devNumbers(st.Rdev)
	return major, minor, dev, true
}

// hostSource maps the source of a mount, as the kernel names it, to the
// host's /dev mounted at /host/dev.
func hostSource(source string) string {
	source = filepath.Clean(mountPathEscapes.Replace(source))
	if tail, ok := strings.CutPrefix(source, "/dev/"); ok {
		return filepath.Join(hostDev, tail)
	}
	return source
}

// stagedMountMatches tells whether the mount top at the staging path is the
// volume's: its device numbers are those of the device that the by-path link
// of one of the portals points to. A mount of major 0 shows no block device,
// and is compared by its source with the device name that a link resolves
// to.
func stagedMountMatches(top mount.MountInfo, portals []string, target, lun string) bool {
	for _, portal := range portals {
		major, minor, dev, ok := linkDevice(portal, target, lun)
		if !ok {
			continue
		}
		if top.Major == 0 {
			if hostSource(top.Source) == dev {
				return true
			}
			continue
		}
		if top.Major == major && top.Minor == minor {
			return true
		}
	}
	return false
}

// turnedReadOnly tells whether a file system turned read-only by itself: its
// mountinfo entry reads rw in its mount options and ro in its super options,
// as an ext4 that met I/O errors remounts itself. A mount made read-only by
// its flags reads ro in its mount options, and is not taken for damaged.
func turnedReadOnly(mi mount.MountInfo) bool {
	return slices.Contains(mi.MountOptions, "rw") && slices.Contains(mi.SuperOptions, "ro")
}

// checkStagingPath looks at the staging path before any command of the stage
// runs (questions 100 and 103). It answers staged true when the path holds
// the volume's own mount, and false when it holds none. It unmounts a stale
// mount of the volume, one whose device is gone, and looks again. Each look
// unmounts at most one mount, so it looks at most once more than the mounts
// the path held at its first look.
func (np *NodePlugin) checkStagingPath(ctx context.Context, path string, portals []string, target, lun string) (bool, error) {
	looks := -1
	for look := 0; ; look++ {
		layers, err := stagingLayers(path)
		if err != nil {
			return false, err
		}
		if looks < 0 {
			looks = len(layers) + 1
		}
		if len(layers) == 0 {
			return false, nil
		}
		if look >= looks {
			return false, status.Errorf(codes.Internal, "Staging path %s still holds a mount after %d looks: another call mounts there", path, look)
		}
		top := layers[0]
		// A stale XFS mount answers PathExists with an I/O error, which
		// IsCorruptedMnt recognises. The path is asked again at each look.
		_, pErr := mount.PathExists(path)
		if pErr != nil && !mount.IsCorruptedMnt(pErr) {
			return false, status.Errorf(codes.Internal, "Staging path %s error: %s", path, pErr.Error())
		}
		if stagedMountMatches(top, portals, target, lun) {
			if pErr != nil {
				return false, status.Errorf(codes.Internal, "Staged volume at %s is corrupted: %s", path, pErr.Error())
			}
			if turnedReadOnly(top) {
				return false, status.Errorf(codes.Internal, "File system at %s became read-only", path)
			}
			return true, nil
		}
		if top.Major == 0 {
			// a mount with no block device is never taken as stale
			return false, status.Errorf(codes.AlreadyExists, "Staging path %s holds another source %s", path, top.Source)
		}
		dev := fmt.Sprintf("%d:%d", top.Major, top.Minor)
		if _, err := os.Stat(filepath.Join(hostSysBlock, dev)); err == nil {
			return false, status.Errorf(codes.AlreadyExists, "Staging path %s holds another device %s (%s)", path, dev, top.Source)
		} else if !os.IsNotExist(err) {
			return false, status.Errorf(codes.Internal, "Cannot tell whether device %s of staging path %s exists: %s", dev, path, err.Error())
		}
		// No block device is behind the mount: it is the volume's own stale
		// mount, whose session was logged out while it was mounted, or came
		// back under another device. Unmount it without asking IsMountPoint,
		// which a stale mount answers with an error. The umount ends with the
		// call.
		if err := withCall(ctx, np.mounter).Unmount(path); err != nil {
			return false, status.Errorf(codes.Internal, "Cannot unmount stale staging path %s: %s", path, err.Error())
		}
	}
}
