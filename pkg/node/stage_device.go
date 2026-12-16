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
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	mount "k8s.io/mount-utils"
)

var (
	hostDev          = "/host/dev"
	hostSysBlock     = "/host/sys/dev/block"
	hostSysSession   = "/host/sys/class/iscsi_session"
	nodeMountInfo    = "/proc/self/mountinfo"
	hostMountInfo    = "/host/proc/1/mountinfo"
	mountPathEscapes = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
)

// mountOwner is what the node knows of the owner of a mount.
type mountOwner int

const (
	ownerUnknown   mountOwner = iota // the node cannot tell
	ownerVolume                      // LUN 0 of the volume's target
	ownerOther                       // another target, or another LUN
	ownerStale                       // the device is gone from the host's sysfs
	ownerNoSession                   // a disk that no iSCSI session holds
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

// ownerOf tells whose a mount is by its device, as the stage tells whose a
// device is: the device's entry in the host's sysfs resolves under a
// session<N> whose targetname is target, and the last field of its SCSI
// address, H:C:T:L, equals the requested LUN. A device whose entry is gone, while the
// directory of the entries reads, is the volume's own stale mount at its own
// path (question 156). A device whose entry is there, and has no SCSI device
// or one under no session, is a disk that no iSCSI session holds: the stage
// takes it for another device, and the unstage stops at it, as at a mount
// whose owner it cannot tell. A device of major 0 and an entry that does not
// read are mounts whose owner the node cannot tell. It answers, beside the
// owner, what an error's message can name.
func ownerOf(mi mount.MountInfo, target, expectedLUN string) (mountOwner, string) {
	if mi.Major == 0 {
		return ownerUnknown, fmt.Sprintf("device %d:%d is no disk", mi.Major, mi.Minor)
	}
	dev := fmt.Sprintf("%d:%d", mi.Major, mi.Minor)
	link, err := filepath.EvalSymlinks(filepath.Join(hostSysBlock, dev, "device"))
	if err != nil {
		if _, lErr := os.Lstat(filepath.Join(hostSysBlock, dev)); os.IsNotExist(lErr) {
			if _, dErr := os.ReadDir(hostSysBlock); dErr == nil {
				return ownerStale, fmt.Sprintf("device %s is gone", dev)
			}
		} else if lErr == nil && os.IsNotExist(err) {
			return ownerNoSession, fmt.Sprintf("device %s is no SCSI disk", dev)
		}
		return ownerUnknown, fmt.Sprintf("device %s: %s", dev, err.Error())
	}
	session := ""
	for _, part := range strings.Split(link, string(filepath.Separator)) {
		if n, ok := strings.CutPrefix(part, "session"); ok {
			if _, err := strconv.Atoi(n); err == nil {
				session = part
			}
		}
	}
	if session == "" {
		return ownerNoSession, fmt.Sprintf("device %s belongs to no iSCSI session", dev)
	}
	name, err := os.ReadFile(filepath.Join(hostSysSession, session, "targetname"))
	if err != nil {
		return ownerUnknown, fmt.Sprintf("device %s: %s", dev, err.Error())
	}
	hctl := strings.Split(filepath.Base(link), ":")
	if len(hctl) != 4 {
		return ownerUnknown, fmt.Sprintf("invalid SCSI address %s", filepath.Base(link))
	}
	lun := hctl[3]
	got := strings.TrimSuffix(string(name), "\n")
	if got == target && lun == expectedLUN {
		return ownerVolume, ""
	}
	return ownerOther, fmt.Sprintf("device %s is LUN %s of target %s", dev, lun, got)
}

// devNumbers splits a device number of Linux into its major and minor
// numbers, as glibc's major() and minor() do.
func devNumbers(dev uint64) (int, int) {
	major := ((dev >> 8) & 0xfff) | ((dev >> 32) &^ 0xfff)
	minor := (dev & 0xff) | ((dev >> 12) &^ 0xff)
	return int(major), int(minor)
}

// Keep kernel device identification separate so the node tests can supply a
// device number for a temporary file without creating a block device.
var stageBlockID = func(file *os.File) (mount.MountInfo, error) {
	var st unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &st); err != nil {
		return mount.MountInfo{}, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFBLK {
		return mount.MountInfo{}, fmt.Errorf("%s is not a block device", file.Name())
	}
	major, minor := devNumbers(st.Rdev)
	return mount.MountInfo{Major: major, Minor: minor}, nil
}

// Pin the resolved device inode before checking it. All downstream probes,
// mkfs, mount and resize reopen this descriptor path rather than a udev link.
func pinStageDevice(path, target, lun string, expected *mount.MountInfo) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	id, err := stageBlockID(file)
	if err != nil {
		file.Close()
		return nil, err
	}
	if expected != nil && (expected.Major != id.Major || expected.Minor != id.Minor) {
		file.Close()
		return nil, fmt.Errorf("%s is not the mounted device", path)
	}
	if owner, why := ownerOf(id, target, lun); owner != ownerVolume {
		file.Close()
		return nil, fmt.Errorf("cannot verify %s: %s", path, why)
	}
	return file, nil
}

func procDevice(file *os.File) string {
	return fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), file.Fd())
}

func stageDevicePath(portal, target, lun string) string {
	return strings.Join([]string{filepath.Join(hostDev, "disk/by-path/ip"), portal, "iscsi", target, "lun", lun}, "-")
}

// A major-zero mount has no block dev_t in mountinfo. Accept its source
// only if it resolves to the same block device as a verified portal link.
func stageSourceID(source, portal, target, lun string) (mount.MountInfo, bool) {
	source = filepath.Clean(mountPathEscapes.Replace(source))
	if tail, ok := strings.CutPrefix(source, "/dev/"); ok {
		source = filepath.Join(hostDev, tail)
	}
	if !strings.HasPrefix(source, hostDev+"/") {
		return mount.MountInfo{}, false
	}
	src, err := pinStageDevice(source, target, lun, nil)
	if err != nil {
		return mount.MountInfo{}, false
	}
	defer src.Close()
	id, err := stageBlockID(src)
	if err != nil {
		return mount.MountInfo{}, false
	}
	link, err := pinStageDevice(stageDevicePath(portal, target, lun), target, lun, &id)
	if err != nil {
		return mount.MountInfo{}, false
	}
	link.Close()
	return id, true
}

func waitForDevice(ctx context.Context, paths []string, target, lun string) (*os.File, error) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, status.FromContextError(err).Err()
		}
		for _, path := range paths {
			if file, err := pinStageDevice(path, target, lun, nil); err == nil {
				return file, nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, status.FromContextError(ctx.Err()).Err()
		case <-tick.C:
		}
	}
}

// stagedExt4Device opens the device of an ext4 mount of the volume that a
// stage finds at its staging path, so that the stage grows it: an earlier
// stage whose time ran out after its mount left its grow (question 81).
// The type is the mount's, as the kernel lists it, and not a probe's: a
// mount of another file system, which a stage that names no type leaves,
// stands and does not grow (questions 164 and 168), and gets no file. The
// device is the mounted major:minor, even if the by-path link now resolves
// elsewhere.
func stagedExt4Device(top mount.MountInfo, target, lun string) (*os.File, error) {
	if top.FsType != "ext4" {
		return nil, nil
	}
	link := filepath.Join(hostSysBlock, fmt.Sprintf("%d:%d", top.Major, top.Minor))
	block, err := filepath.EvalSymlinks(link)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "Cannot locate mounted device: %s", err)
	}
	file, err := pinStageDevice(filepath.Join(hostDev, filepath.Base(block)), target, lun, &top)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "Cannot verify mounted device: %s", err)
	}
	return file, nil
}

// targetInUse tells why a failed stage keeps the sessions and the node
// records of target (question 176): a mount whose disk is the volume's, as a
// pod's mount or subpath bind that outlived a restart of the node plugin, a
// mount whose owner cannot be told, or a table of mounts that does not read.
// It reads the table of the node and that of the host afresh at each call.
// In the node's own table it passes over the copies under /host, which the
// container took when it started, and which the host's table shows as they
// are now. A file system on no disk, such as NFS or tmpfs, a disk of another
// target, and a disk that is gone or that no session holds let the cleanup
// go on: it answers "" then.
func targetInUse(target, lun string) string {
	for _, table := range []string{nodeMountInfo, hostMountInfo} {
		infos, err := mount.ParseMountInfo(table)
		if err != nil {
			return fmt.Sprintf("the mounts in %s do not read: %s", table, err.Error())
		}
		for _, mi := range infos {
			point := mountPathEscapes.Replace(mi.MountPoint)
			if table == nodeMountInfo && (point == "/host" || strings.HasPrefix(point, "/host/")) {
				continue
			}
			dev := mountDevice(mi)
			if dev.Major == 0 {
				source := filepath.Clean(mountPathEscapes.Replace(mi.Source))
				if !strings.HasPrefix(source, "/dev/") {
					continue
				}
				return fmt.Sprintf("the disk %s of %s in %s does not open", source, point, table)
			}
			switch owner, why := ownerOf(dev, target, lun); owner {
			case ownerVolume:
				return fmt.Sprintf("%s in %s is a mount of its disk", point, table)
			case ownerUnknown:
				return fmt.Sprintf("the owner of %s in %s cannot be told: %s", point, table, why)
			}
		}
	}
	return ""
}

// mountDevice gives the owner checks the disk of a mount. A file system such
// as btrfs shows the device number 0 in mountinfo, which names no disk, and
// a stage that names no type mounts it (question 168). Its source names the
// disk then, as the stage reads it: a path under /dev, which the node sees
// under /host/dev, of a block device. A mount whose source names none keeps
// its number 0, and its owner cannot be told.
func mountDevice(mi mount.MountInfo) mount.MountInfo {
	if mi.Major != 0 {
		return mi
	}
	source := filepath.Clean(mountPathEscapes.Replace(mi.Source))
	if tail, ok := strings.CutPrefix(source, "/dev/"); ok {
		source = filepath.Join(hostDev, tail)
	}
	if !strings.HasPrefix(source, hostDev+"/") {
		return mi
	}
	fd, err := unix.Open(source, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return mi
	}
	file := os.NewFile(uintptr(fd), source)
	defer file.Close()
	id, err := stageBlockID(file)
	if err != nil {
		return mi
	}
	mi.Major, mi.Minor = id.Major, id.Minor
	return mi
}
