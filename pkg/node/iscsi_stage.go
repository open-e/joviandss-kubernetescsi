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
	"os/exec"
	"path/filepath"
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

// ISCSiStageVolume logs in to the iSCSI target and mounts its device at the
// staging path. It answers success only when the device is mounted.
func (np *NodePlugin) ISCSiStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) error {
	// Scan for targets
	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "ISCSiStageVolume",
		"section": "node",
	})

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

	// A staging path that holds the volume's mount already answers OK and
	// runs no command, a repeat of a stage that succeeded among them
	// (question 100). A stale mount of the volume is unmounted first
	// (question 103).
	var portals []string
	for _, addr := range addrs {
		portals = append(portals, addr+":"+port)
	}
	staged, err := np.checkStagingPath(ctx, filepath.Clean(req.GetStagingTargetPath()), portals, iqn, lun)
	if err != nil {
		l.Error(err.Error())
		return err
	}
	if staged {
		l.Debugf("Staging path %s holds the volume's mount already", req.GetStagingTargetPath())
		return nil
	}

	// lastErr is the last command that failed, with its output. The stage
	// answers it when no address of the target logs in.
	var lastErr error

	for _, addr := range addrs {

		fullPortal := addr + ":" + port

		if _, err := iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "new"); err != nil {
			l.Warnf("Unable to create target record for target %s: %s", iqn, err.Error())
			lastErr = err
			continue
			// msg := fmt.Sprintf("Unable to create target record for target  %s error: %s", iqn, err.Error())
			// return errors.New(msg)
		}

		if _, err := iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "--login"); err != nil {
			// t.ClearChapCred()
			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete")
			l.Warnf("Unable to log in to target %s: %s", iqn, err.Error())
			lastErr = err
			continue
			// msg := fmt.Sprintf("Unable to togin into target %s error: %s (%v)", iqn, out, err.Error())
			// return status.Errorf(codes.Internal, msg)
		}

		devicePath := strings.Join([]string{deviceIPPath, fullPortal, "iscsi", iqn, "lun", lun}, "-")
		if err := FormatMountVolume(ctx, *req.GetVolumeCapability(), devicePath, req.GetStagingTargetPath()); err != nil {
			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "--logout")
			iscsiadm(ctx, "-m", "node", "-p", fullPortal, "-T", iqn, "-o", "delete")
			msg := fmt.Sprintf("Failure in disk attaching procedure, err %s", err.Error())
			l.Error(msg)
			return status.Errorf(codes.Internal, msg)
		}
		return nil
	}

	// No address logged in: nothing is mounted at the staging path, so the
	// stage must not answer success.
	msg := fmt.Sprintf("No address of target %s logged in, last failure: %s", iqn, lastErr.Error())
	l.Error(msg)
	return status.Error(codes.Internal, msg)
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
