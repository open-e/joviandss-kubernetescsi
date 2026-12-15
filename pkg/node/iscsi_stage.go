/*
Copyright (c) 2024 Open-E, Inc.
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
	"errors"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	log "github.com/sirupsen/logrus"
	"golang.org/x/net/context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	mount "k8s.io/mount-utils"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// iscsiErrSessExists is the exit status of an iscsiadm login refused
// because a session to the target exists (ISCSI_ERR_SESS_EXISTS of
// open-iscsi); open-iscsi 2.1.10 does not answer it to a node record's -o new.
const iscsiErrSessExists = 15

// iscsiErrNoObjsFound is the exit status of an iscsiadm that finds no session
// or no node record to list (ISCSI_ERR_NO_OBJS_FOUND of open-iscsi).
const iscsiErrNoObjsFound = 21

// ISCSiStageVolume verifies or establishes the staging mount.
func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error {
	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "ISCSiStageVolume",
		"section": "node",
	})

	// One context bounds the waits of the stage, for the device and for the
	// read of it; the commands keep the call's own context.
	waitCtx, cancelWait := waitContext(ctx)
	defer cancelWait()

	pubContext := req.GetPublishContext()

	var addrs []string
	if len(pubContext["addrs"]) > 0 {
		l.Debugf("addrs %s", pubContext["addrs"])
		addrs = strings.Split(pubContext["addrs"], ",")
		if len(addrs) == 0 {
			return status.Errorf(codes.InvalidArgument, "Addrs are empty. No addresses provided.")
		}
	} else {
		l.Errorf("No JovianDSS address provideed in context %+v", pubContext)
		return status.Errorf(codes.InvalidArgument, "Request context does not contain joviandss addresses")
	}

	var port string
	if len(pubContext["port"]) > 0 {
		port = pubContext["port"]
	} else {
		l.Debug("use default port: 3260")
		port = "3260"
	}

	iqn := pubContext["iqn"]
	if len(iqn) == 0 {
		msg := fmt.Sprintf("Context do not contain iqn value")
		l.Error(msg)
		return status.Error(codes.InvalidArgument, msg)
	}

	lun := pubContext["lun"]
	if len(lun) == 0 {
		l.Debug("Using default lun 0")
		lun = "0"
	}

	if err := checkPublishedFsType(pubContext); err != nil {
		return err
	}
	if fs := req.GetVolumeCapability().GetMount().GetFsType(); fs != "" && fs != "ext4" {
		return status.Errorf(codes.FailedPrecondition, "Unsupported requested filesystem %q", fs)
	}
	// A type is named when the capability of the stage names one, or the
	// publish context does. Both passed the checks above, so a named type
	// is ext4. With no type named, the stage mounts the file system that
	// the disk holds (questions 166 to 168).
	named := req.GetVolumeCapability().GetMount().GetFsType() != "" || pubContext["fs_type"] == "ext4"
	wanted := jcom.TargetName(jcom.IqnPrefix, req.GetVolumeId())
	if iqn != wanted {
		return status.Errorf(codes.FailedPrecondition, "Target %s does not match %s (--iqnprefix=%s)", iqn, wanted, jcom.IqnPrefix)
	}
	path := filepath.Clean(req.GetStagingTargetPath())
	// fail leaves the node as an unstage leaves it, when a stage fails with
	// no mount at its staging path and its call goes on: no session and no
	// node record of the volume's target, whether this attempt made them or
	// an earlier one left them (questions 157 and 170). It answers err, with
	// the cleanup's own error added to its message. A wait or a read that
	// runs out while the call goes on comes here too (question 179). A mount
	// elsewhere on the node or the host that still uses the target, as a
	// pod's after a restart of the node plugin, keeps them, and so does one
	// whose owner cannot be told (question 176).
	fail := func(err error) error {
		if ctx.Err() != nil {
			return err
		}
		if stack, mErr := stagingLayers(path); mErr != nil || len(stack) != 0 {
			return err
		}
		if why := targetInUse(iqn, lun); why != "" {
			l.Warnf("Target %s keeps its sessions and node records: %s", iqn, why)
			st := status.Convert(err)
			return status.Errorf(st.Code(), "%s; target %s keeps its sessions: %s", st.Message(), iqn, why)
		}
		if cErr := np.ISCSiLogoutVolume(ctx, iqn); cErr != nil {
			st := status.Convert(err)
			return status.Errorf(st.Code(), "%s; cleanup after the failed stage: %s", st.Message(), status.Convert(cErr).Message())
		}
		return err
	}
	// failGrow ends a stage whose check or grow of the file system failed on
	// the volume's own mount at the staging path, whether this call made the
	// mount or an earlier one did: it unmounts the staging path, and then
	// cleans up as fail does, so that the final code it answers holds
	// (question 178). A call that ended leaves the mount, and its code tells
	// the kubelet to send the unstage. A mount that does not come off answers
	// err with the unmount's error, and logs out of nothing.
	failGrow := func(err error) error {
		if ctx.Err() != nil {
			return err
		}
		if uErr := withCall(ctx, np.mounter).Unmount(path); uErr != nil {
			st := status.Convert(err)
			return status.Errorf(st.Code(), "%s; unmount after the failed grow: %v", st.Message(), uErr)
		}
		return fail(err)
	}
	// Look at the staging path before any command (questions 100 and 103).
	// Each look unmounts at most one stale mount, so the stage looks at most
	// once more than the mounts that the path held at its first look, as
	// stage 1 does, and then answers Internal: another call mounts there.
	looks := -1
	for look := 0; ; look++ {
		if err := ctx.Err(); err != nil {
			return status.FromContextError(err).Err()
		}
		layers, err := stagingLayers(path)
		if err != nil {
			return err
		}
		if looks < 0 {
			looks = len(layers) + 1
		}
		if len(layers) == 0 {
			break
		}
		if look >= looks {
			return status.Errorf(codes.Internal, "Staging path %s still holds a mount after %d looks: another call mounts there", path, look)
		}
		top := layers[0]
		if top.Major == 0 {
			// Stage 1 compares a mount with no device number by its source.
			// It must never enter stale-mount cleanup.
			matched := false
			for _, addr := range addrs {
				portal := net.JoinHostPort(strings.Trim(addr, "[]"), port)
				if id, ok := stageSourceID(top.Source, portal, iqn, lun); ok {
					top.Major, top.Minor = id.Major, id.Minor
					matched = true
					break
				}
			}
			if !matched {
				return status.Errorf(codes.AlreadyExists, "Staging path %s holds another source %s", path, top.Source)
			}
		}
		owner, why := ownerOf(top, iqn, lun)
		switch owner {
		case ownerOther, ownerNoSession:
			return status.Errorf(codes.AlreadyExists, "Staging path %s belongs to another device: %s", path, why)
		case ownerUnknown:
			return status.Errorf(codes.Internal, "Cannot verify staging path %s: %s", path, why)
		case ownerStale:
			if err := withCall(ctx, np.mounter).Unmount(path); err != nil {
				return callError(ctx, status.Errorf(codes.Internal, "Cannot unmount stale staging path %s: %v", path, err))
			}
			continue
		}
		if _, err := mount.PathExists(path); err != nil {
			return status.Errorf(codes.Internal, "Cannot access staged volume at %s: %v", path, err)
		}
		if slices.Contains(top.MountOptions, "rw") && slices.Contains(top.SuperOptions, "ro") {
			return status.Errorf(codes.Internal, "Filesystem at %s became read-only", path)
		}
		mp := mount.MountPoint{Path: path, Type: top.FsType, Opts: top.MountOptions}
		if err := compareStagedMount(&mp, req.GetVolumeCapability(), named); err != nil {
			return err
		}
		// an ext4 mount whose grow an earlier call left, as one whose time ran
		// out after its mount (question 81)
		file, err := stagedExt4Device(top, iqn, lun)
		if err != nil || file == nil {
			return err
		}
		defer file.Close()
		if err := growFileSystem(ctx, req.GetVolumeCapability(), procDevice(file), path); err != nil {
			l.Error(err.Error())
			return failGrow(err)
		}
		return nil
	}

	failures := map[string]error{}

	// Step 3.1: the node record of every address first (question 136).
	var portals []string
	seen := make(map[string]bool)
	for _, addr := range addrs {
		fullPortal := net.JoinHostPort(strings.Trim(addr, "[]"), port)
		if seen[fullPortal] {
			continue
		}
		seen[fullPortal] = true
		if err := prepareRecord(ctx, iqn, fullPortal); err != nil {
			l.Warnf("Unable to prepare the node record of target %s at %s: %s", iqn, fullPortal, err.Error())
			failures[fullPortal] = err
			continue
		}
		portals = append(portals, fullPortal)
	}

	// Step 3.2: rounds of logins, 1 s apart, at most loginRounds of them,
	// until a round logs in at one address at least. A round tries every
	// address, after a success too, and keeps every session it gets
	// (question 165).
	var loggedIn []string
	for round := 1; len(portals) > 0 && len(loggedIn) == 0 && round <= loginRounds; round++ {
		if round > 1 {
			select {
			case <-ctx.Done():
				return status.FromContextError(ctx.Err()).Err()
			case <-time.After(time.Second):
			}
		}
		for _, p := range portals {
			if err := login(ctx, iqn, p); err != nil {
				l.Warnf("Round %d: unable to log in to target %s at %s: %s", round, iqn, p, err.Error())
				failures[p] = err
				continue
			}
			loggedIn = append(loggedIn, p)
		}
	}
	if len(loggedIn) == 0 {
		// Step 4: no address logged in. Nothing is mounted at the staging
		// path, so the stage cleans up and answers an error that names each
		// address with the error of its last command.
		var each []string
		for _, addr := range addrs {
			if err, ok := failures[net.JoinHostPort(strings.Trim(addr, "[]"), port)]; ok {
				each = append(each, fmt.Sprintf("%s:%s: %s", addr, port, err.Error()))
			}
		}
		msg := fmt.Sprintf("No address of target %s logged in: %s", iqn, strings.Join(each, "; "))
		l.Error(msg)
		return fail(status.Error(codes.Internal, msg))
	}

	// Step 3.3: the device of the first address that logged in whose path
	// is there, in the order of the addresses. One device is mounted.
	devicePaths := make([]string, 0, len(loggedIn))
	for _, p := range loggedIn {
		devicePaths = append(devicePaths, stageDevicePath(p, iqn, lun))
	}
	disk, err := waitForDevice(waitCtx, devicePaths, iqn, lun)
	if err != nil {
		l.Errorf("No device of target %s appeared: %s", iqn, err.Error())
		// a wait that ran out while the call goes on cleans up (question 179)
		return fail(err)
	}
	defer disk.Close()
	devicePath := procDevice(disk)
	if err = checkDeviceReads(waitCtx, disk, jcom.DiskReadTimeout); err != nil {
		l.Errorf("Device %s: %s", devicePath, err.Error())
		// a disk that does not read fails the stage, and so does a read that
		// runs out while the call goes on: the read is left behind, and the
		// sessions go (question 179)
		return fail(err)
	}
	// Step 3.4: a blank disk is formatted as ext4, and a disk that holds a
	// file system is mounted with the type it holds: ext4, or with no type
	// named, whatever the probe reads (question 168).
	diskFs, err := checkDiskFileSystem(ctx, devicePath, named)
	if err != nil {
		l.Error(err.Error())
		return fail(err)
	}
	if err = FormatMountVolume(ctx, *req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath(), diskFs); err != nil {
		return fail(err)
	}
	// Step 3.5: the node grows ext4 alone (question 164). A check or a grow
	// that fails unmounts the staging path and cleans up (question 178).
	if diskFs != "" && diskFs != "ext4" {
		return nil
	}
	if err = growFileSystem(ctx, req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath()); err != nil {
		l.Error(err.Error())
		return failGrow(err)
	}
	return nil
}

// iscsiadm runs iscsiadm with args, as a command that ends with the call of
// ctx, and returns what it printed. Its error names the command, wraps the
// error of the run, so that iscsiadmExitCode finds the exit status, and holds
// what the command printed. An iscsiadm that cannot be run at all fails the
// same way.
func iscsiadm(ctx context.Context, args ...string) ([]byte, error) {
	out, err := command(ctx, "iscsiadm", args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("iscsiadm %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// iscsiadmExitCode returns the exit status in an error of iscsiadm, and -1
// when the error holds none, as when iscsiadm could not be run.
func iscsiadmExitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

// checkPublishedFsType reads the file system type that ControllerPublishVolume
// put into the publish context (question 167). The value "undefined", an
// empty value, or no key, as in the publish context of an earlier release,
// names no type. A named type other than ext4 answers FailedPrecondition
// (question 164). The marker goes to no command: it tells the stage that
// publish named no type, and the stage then mounts what the disk holds
// (question 168).
func checkPublishedFsType(pubContext map[string]string) error {
	switch fs := pubContext["fs_type"]; fs {
	case "", "undefined", "ext4":
		return nil
	default:
		return status.Errorf(codes.FailedPrecondition,
			"The publish context names the file system type %s: only ext4 is supported", fs)
	}
}

// loginRounds is the most rounds of logins a stage tries while no address
// of the target logs in (question 136).
const loginRounds = 7

// prepareRecord finds the node record of the target at portal, or creates it,
// and sets its first login to give up after one login_timeout (question 136).
// It runs no -o new on a record that exists: that writes the defaults over
// the settings of a record that a session may use.
func prepareRecord(ctx context.Context, iqn, portal string) error {
	_, err := iscsiadm(ctx, "-m", "node", "-p", portal, "-T", iqn)
	if iscsiadmExitCode(err) == iscsiErrNoObjsFound {
		_, err = iscsiadm(ctx, "-m", "node", "-p", portal, "-T", iqn, "-o", "new")
	}
	if err != nil {
		return err
	}
	_, err = iscsiadm(ctx, "-m", "node", "-p", portal, "-T", iqn, "-o", "update",
		"-n", "node.session.initial_login_retry_max", "-v", "1")
	return err
}

// sessionIDs selects matching kernel SIDs. iscsiadm lists the persistent
// portal as address:port,tpgt and the SID as [number].
func sessionIDs(ctx context.Context, target, portal string) (map[string]bool, error) {
	out, err := iscsiadm(ctx, "-m", "session")
	ids := make(map[string]bool)
	if iscsiadmExitCode(err) == iscsiErrNoObjsFound {
		return ids, nil
	}
	if err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(portal)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 4 {
			return nil, fmt.Errorf("cannot identify sessions in iscsiadm output %q", line)
		}
		if fields[3] != target {
			continue
		}
		addr, _, _ := strings.Cut(fields[2], ",")
		h, p, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("cannot identify session portal %q: %w", addr, err)
		}
		if p != port {
			continue
		}
		matched := false
		for _, ip := range ips {
			if ip.IP.Equal(net.ParseIP(h)) || ip.String() == h {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		sid, ok := strings.CutPrefix(fields[1], "[")
		sid, closed := strings.CutSuffix(sid, "]")
		if _, err := strconv.ParseUint(sid, 10, 32); !ok || !closed || err != nil {
			return nil, fmt.Errorf("unrecognized session ID %q", fields[1])
		}
		ids[sid] = true
	}
	return ids, nil
}

// login logs in to the target at portal, unless a session to it is there
// already. The stage uses a session that it finds, one that an earlier
// attempt left among them, and opens no second one beside it, even when the
// record asks for several. A login that iscsiadm refuses with status 15,
// because a session exists, counts as logged in when the session is listed.
func login(ctx context.Context, iqn, portal string) error {
	before, err := sessionIDs(ctx, iqn, portal)
	if err != nil || len(before) > 0 {
		return err
	}
	_, loginErr := iscsiadm(ctx, "-m", "node", "-p", portal, "-T", iqn, "--login")
	after, err := sessionIDs(ctx, iqn, portal)
	if err != nil {
		return err
	}
	if len(after) == 0 {
		if loginErr != nil {
			return loginErr
		}
		return fmt.Errorf("no session for target %s at %s after login", iqn, portal)
	}
	if loginErr != nil && iscsiadmExitCode(loginErr) != iscsiErrSessExists {
		jcom.LFC(ctx).Warnf("Login to target %s at %s answered an error, and its session is there: %s", iqn, portal, loginErr.Error())
	}
	return nil
}

// StageVolume discovers iscsi target and attachs it
func (np *NodePlugin) ISCSiUnStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error {
	var msg string

	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "ISCSIUnStageVolume",
		"section": "node",
	})
	umounter := withCall(ctx, np.mounter)
	if mp, _ := umounter.IsMountPoint(req.GetStagingTargetPath()); mp == true {
		if err := umounter.UnmountWithForce(req.GetStagingTargetPath(), time.Minute); err != nil {
			msg = fmt.Sprintf("Failure in umounting %s unmounting %s", req.GetStagingTargetPath(), err.Error())
			l.Warn(msg)
			return status.Error(codes.Internal, msg)
		}
	}
	pubContext := req.GetPublishContext()

	var addrs []string
	if len(pubContext["addrs"]) > 0 {
		l.Debugf("addrs %s", pubContext["addrs"])
		addrs = strings.Split(pubContext["addrs"], ",")
		if len(addrs) == 0 {
			return status.Errorf(codes.InvalidArgument, "Addrs are empty. No addresses provided.")
		}
	} else {
		l.Errorf("No JovianDSS address provideed in context %+v", pubContext)
		return status.Errorf(codes.InvalidArgument, "Request context does not contain joviandss addresses")
	}

	var port string

	if len(pubContext["port"]) > 0 {
		port = pubContext["port"]
	} else {
		l.Debug("use default port: 3260")
		port = "3260"
	}

	iqn := pubContext["iqn"]
	if len(iqn) == 0 {
		msg := fmt.Sprintf("Context do not contain iqn value")
		l.Error(msg)
		return status.Error(codes.InvalidArgument, msg)
	}

	lun := pubContext["lun"]
	if len(lun) == 0 {
		l.Debug("Using default lun 0")
		lun = "0"
	}

	for _, addr := range addrs {
		fullPortal := addr + ":" + port

		devicePath := strings.Join([]string{deviceIPPath, fullPortal, "iscsi", iqn, "lun", lun}, "-")

		if exists, _ := mount.PathExists(devicePath); exists {

			UMountDevice(ctx, umounter, devicePath)
			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "--logout")
			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete")
			return nil
		}
	}

	return nil
}

// ISCSiLogoutVolume logs out of the target of a volume, portal by portal, and
// deletes its node records. An unstage carries no publish context, so the
// target is the one whose whole name is target, the node's prefix, ':' and
// the hash of the volume ID; a target whose name ends with the same hash
// under another prefix is not touched (question 132). A volume with no
// session and no record is unstaged already. A stage that fails with nothing
// mounted at its staging path calls it too (question 170). A command that
// fails answers Internal, with the command and its output.
func (np *NodePlugin) ISCSiLogoutVolume(ctx context.Context, target string) error {
	l := jcom.LFC(ctx).WithFields(log.Fields{
		"func":    "ISCSiLogoutVolume",
		"section": "node",
	})

	sessions, err := iscsiadmList(ctx, "session")
	if err != nil {
		return err
	}
	records, err := iscsiadmList(ctx, "node")
	if err != nil {
		return err
	}

	for pt := range sessions {
		if pt[1] == target {
			if _, err := iscsiadm(ctx, "-m", "node", "-p", pt[0], "-T", pt[1], "--logout"); err != nil {
				return status.Error(codes.Internal, err.Error())
			}
			l.Debugf("Logged out of target %s at %s", pt[1], pt[0])
		}
	}
	for pt := range records {
		if pt[1] == target {
			if _, err := iscsiadm(ctx, "-m", "node", "-p", pt[0], "-T", pt[1], "-o", "delete"); err != nil {
				return status.Error(codes.Internal, err.Error())
			}
		}
	}
	return nil
}

// iscsiadmList lists the portal and the target name of each session (mode
// "session") or node record (mode "node"), from lines such as
// "tcp: [1] <address>:<port>,1 <iqn> (non-flash)" and "<address>:<port>,1 <iqn>".
// No sessions, or no records, is an empty list.
func iscsiadmList(ctx context.Context, mode string) (map[[2]string]bool, error) {
	out, err := iscsiadm(ctx, "-m", mode)
	if iscsiadmExitCode(err) == iscsiErrNoObjsFound {
		return nil, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	found := map[[2]string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if mode == "session" && len(f) >= 4 {
			f = f[2:]
		}
		if len(f) >= 2 {
			portal, _, _ := strings.Cut(f[0], ",")
			found[[2]string{portal, f[1]}] = true
		}
	}
	return found, nil
}
