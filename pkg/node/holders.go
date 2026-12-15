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
	"syscall"
	"time"

	log "github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	mount "k8s.io/mount-utils"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

var hostProc = "/host/proc"

// unmountPause is the second between two refused unmounts of an unstage, and
// unmountTimeout the second that its umount has before the unstage looks at
// the stack again and forces it (question 124). The node's tests shorten
// them.
var (
	unmountPause   = time.Second
	unmountTimeout = time.Second
)

// iscsiUnstage is NodeUnstageVolume of the iSCSI build. The mounts of the
// volume come off its staging path, the owner of each checked before its
// unmount, and then the node logs out of the volume's target and deletes its
// node records (question 132). The attempts run under a wait context as the
// stage's: the call's, or one of 60 seconds for a call without a deadline.
// When it ends first, the call answers its code and runs no logout
// (questions 73 and 124).
func (np *NodePlugin) iscsiUnstage(ctx context.Context, volumeID string, path string) error {
	l := jcom.LFC(ctx).WithFields(log.Fields{
		"func":    "iscsiUnstage",
		"section": "node",
	})
	target := jcom.TargetName(jcom.IqnPrefix, volumeID)

	waitCtx, cancelWait := waitContext(ctx)
	defer cancelWait()
	stuck, err := unmountStagingLayers(waitCtx, l, filepath.Clean(path), target, jcom.UnmountAttempts)
	if err != nil {
		return err
	}
	if err := np.ISCSiLogoutVolume(ctx, target); err != nil {
		return err
	}
	if stuck != "" {
		// every attempt on a mount of the volume was refused: the node
		// logged out all the same (question 124)
		return status.Errorf(codes.Internal, "Staging path %s: %s; the node logged out of target %s", path, stuck, target)
	}
	return nil
}

// nfsUnstage is NodeUnstageVolume of the NFS build. It unmounts the mount on
// top of the staging path until the path is no mount, in the attempts of
// question 124: each with UnmountWithForce and a timeout of one second. It
// checks the owner of no mount, which question 147 asks of the iSCSI build
// alone, and runs no iscsiadm (question 13). When the attempts are used up
// and a mount stays, the call answers Internal.
func (np *NodePlugin) nfsUnstage(ctx context.Context, path string) error {
	l := jcom.LFC(ctx).WithFields(log.Fields{
		"func":    "nfsUnstage",
		"section": "node",
	})
	path = filepath.Clean(path)
	ctx, cancelWait := waitContext(ctx)
	defer cancelWait()
	attempts := unmountAttempts(jcom.UnmountAttempts)
	refusals := 0
	var last string
	for {
		if err := ctx.Err(); err != nil {
			return status.FromContextError(err).Err()
		}
		layers, err := stagingLayers(path)
		if err != nil {
			return err
		}
		if len(layers) == 0 {
			return nil
		}
		top := layers[0]
		if refusals >= attempts {
			return status.Errorf(codes.Internal, "Staging path %s: the mount of %s stayed after %d refused unmounts: %s",
				path, top.Source, refusals, last)
		}
		if err := withCall(ctx, np.mounter).UnmountWithForce(path, unmountTimeout); err != nil {
			refusals++
			last = refusedUnmount(ctx, l, path, top, refusals, attempts, err)
			continue
		}
		l.Debugf("Unmounted %s from %s", top.Source, path)
	}
}

// unmountAttempts is the most refused unmounts an unstage tries: the
// setting, or 16 when it is at or below zero (question 124).
func unmountAttempts(setting int) int {
	if setting <= 0 {
		return jcom.DefaultUnmountAttempts
	}
	return setting
}

// refusedUnmount logs the Warn line of a refused unmount: the path, the
// attempt, its error, and each process that holds the file system of the
// mount (question 124). Unless it was the last attempt, it waits a second
// for the next one, or until ctx is done. It answers what the line names,
// which the error of the call names when every attempt is refused.
func refusedUnmount(ctx context.Context, l *log.Entry, path string, top mount.MountInfo, refusal int, attempts int, err error) string {
	last := fmt.Sprintf("%s; held by %s", err.Error(), strings.Join(mountHolders(top.Major, top.Minor), ", "))
	l.Warnf("Unmount %d of %d of %s refused: %s", refusal, attempts, path, last)
	if refusal < attempts {
		select {
		case <-ctx.Done():
		case <-time.After(unmountPause):
		}
	}
	return last
}

// unmountStagingLayers takes the mounts of the volume off path, the visible
// one first, and reads the stack again after each unmount (question 154). It
// unmounts a mount of the volume's target, and one whose device is gone
// (question 156). A mount of another volume on top, or one whose owner it
// cannot tell, a disk that no iSCSI session holds among them, answers
// Internal and leaves every mount, session and node record in place
// (questions 147 and 155). The volume is gone from path when no mount is left
// there, or when each one left is another volume's. A mount of device number
// 0, as btrfs shows, is told by the disk its source names (question 168).
//
// Only an unmount that fails counts as an attempt, attempts of them at most,
// a second apart (question 124). When they are used up and the volume's
// mount is still on top, it answers what stayed, and the caller logs out.
func unmountStagingLayers(ctx context.Context, l *log.Entry, path string, target string, attempts int) (string, error) {
	attempts = unmountAttempts(attempts)
	refusals := 0
	var last string
	for {
		if err := ctx.Err(); err != nil {
			return "", status.FromContextError(err).Err()
		}
		layers, err := stagingLayers(path)
		if err != nil {
			return "", err
		}
		others := 0
		for _, mi := range layers {
			if o, _ := ownerOf(mountDevice(mi), target, "0"); o == ownerOther {
				others++
			}
		}
		if others == len(layers) {
			return "", nil
		}

		top := layers[0]
		switch o, why := ownerOf(mountDevice(top), target, "0"); o {
		case ownerOther:
			return "", status.Errorf(codes.Internal,
				"Staging path %s: the mount on top, of %s, is another volume's (%s); nothing is unmounted", path, top.Source, why)
		case ownerUnknown, ownerNoSession:
			return "", status.Errorf(codes.Internal,
				"Staging path %s: the owner of the mount on top, of %s, cannot be told (%s); nothing is unmounted", path, top.Source, why)
		}

		if refusals >= attempts {
			return fmt.Sprintf("the mount of %s stayed after %d refused unmounts: %s", top.Source, refusals, last), nil
		}
		err = unmountOnce(ctx, path, top, target)
		if err == nil {
			l.Debugf("Unmounted %s from %s", top.Source, path)
			continue
		}
		refusals++
		last = refusedUnmount(ctx, l, path, top, refusals, attempts, err)
	}
}

// unmountOnce is one attempt on top, the visible mount at path: umount, and
// when it has not ended within a second, a look at the stack again. When top
// is gone, the umount took it off. When it is still there, and still the
// volume's or its stale mount, umount -f follows. The library's
// UnmountWithForce runs the two with nothing between them, so the unstage
// runs them itself (question 147).
func unmountOnce(ctx context.Context, path string, top mount.MountInfo, target string) error {
	tctx, cancel := context.WithTimeout(ctx, unmountTimeout)
	defer cancel()
	out, err := command(tctx, "umount", path).CombinedOutput()
	if err == nil {
		return nil
	}
	if tctx.Err() == nil || ctx.Err() != nil {
		return fmt.Errorf("umount %s: %w: %s", path, err, strings.TrimSpace(string(out)))
	}
	layers, err := stagingLayers(path)
	if err != nil {
		return err
	}
	if len(layers) == 0 || layers[0].ID != top.ID {
		// the next look at the stack checks what is there now
		return nil
	}
	if o, why := ownerOf(mountDevice(layers[0]), target, "0"); o != ownerVolume && o != ownerStale {
		// the next look at the stack answers the error
		return fmt.Errorf("umount %s did not end within a second, and the owner of its mount is no longer the volume's: %s", path, why)
	}
	out, err = command(ctx, "umount", "-f", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("umount -f %s: %w: %s", path, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// mountHolders names the processes of the host that hold the file system of
// the device major:minor: their current directory, their root, their
// executable, a file in fd/ or a file in maps is on it. It reads them in the
// host's /proc, and passes over a process it cannot read.
func mountHolders(major int, minor int) []string {
	procs, err := os.ReadDir(hostProc)
	if err != nil {
		return []string{fmt.Sprintf("unknown (%s)", err.Error())}
	}
	var held []string
	for _, p := range procs {
		if _, err := strconv.Atoi(p.Name()); err != nil {
			continue
		}
		dir := filepath.Join(hostProc, p.Name())
		file := holdsFile(dir, major, minor)
		if file == "" {
			continue
		}
		comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
		held = append(held, fmt.Sprintf("pid %s (%s) %s", p.Name(), strings.TrimSpace(string(comm)), file))
	}
	if len(held) == 0 {
		return []string{"no process found"}
	}
	return held
}

// holdsFile answers the first file of the process at dir that is on the
// device major:minor, and "" when it has none.
func holdsFile(dir string, major int, minor int) string {
	links := []string{"cwd", "root", "exe"}
	if fds, err := os.ReadDir(filepath.Join(dir, "fd")); err == nil {
		for _, fd := range fds {
			links = append(links, filepath.Join("fd", fd.Name()))
		}
	}
	for _, link := range links {
		var st syscall.Stat_t
		if syscall.Stat(filepath.Join(dir, link), &st) != nil {
			continue
		}
		if ma, mi := devNumbers(st.Dev); ma == major && mi == minor {
			target, _ := os.Readlink(filepath.Join(dir, link))
			return target
		}
	}
	maps, err := os.ReadFile(filepath.Join(dir, "maps"))
	if err != nil {
		return ""
	}
	// address perms offset major:minor inode path, the device in hexadecimal
	for _, line := range strings.Split(string(maps), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		maHex, miHex, ok := strings.Cut(f[3], ":")
		ma, err1 := strconv.ParseUint(maHex, 16, 32)
		mi, err2 := strconv.ParseUint(miHex, 16, 32)
		if ok && err1 == nil && err2 == nil && int(ma) == major && int(mi) == minor {
			return f[5]
		}
	}
	return ""
}
