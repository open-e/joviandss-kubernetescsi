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

import "context"

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"

	mount "k8s.io/mount-utils"

	log "github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

func (np *NodePlugin) PublishVolume(ctx context.Context, req *csi.NodePublishVolumeRequest) error {
	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "PublishVolume",
		"proto":   "NFS",
		"section": "node",
	})

	l.Debugf("Publish volume %s: target path %s, staging path %s, read only %t", req.GetVolumeId(), req.GetTargetPath(), req.GetStagingTargetPath(), req.GetReadonly())

	// The bind is read-only when the request's readonly is set, or when the
	// stage mounted the volume read-only, for its access mode or its mount
	// flags: a bind of a read-only mount is read-only.
	ro := req.GetReadonly() || stageReadOnly(req.GetVolumeCapability())

	mp, err := np.mounter.IsMountPoint(req.GetTargetPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return status.Errorf(codes.Internal, "Unable to check whether target path %s is a mount: %s",
			req.GetTargetPath(), err.Error())
	}
	if mp {
		return checkPublishedBind(req.GetStagingTargetPath(), req.GetTargetPath(), ro)
	}

	// The publish binds the staging mount as it is, and does not look at
	// its state: a corrupted one is a mount too (question 112).
	staged, err := np.mounter.IsMountPoint(req.GetStagingTargetPath())
	if mount.IsCorruptedMnt(err) {
		staged, err = true, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return status.Errorf(codes.Internal, "Unable to check whether staging path %s is a mount: %s",
			req.GetStagingTargetPath(), err.Error())
	}
	if !staged {
		return status.Errorf(codes.FailedPrecondition, "Staging path %s is not a mount: the volume is not staged",
			req.GetStagingTargetPath())
	}

	if err := BindVolume(ctx, np.mounter, req.GetStagingTargetPath(), req.GetTargetPath(), ro); err != nil {
		// The target path was no mount before this call. A read-only bind
		// is a bind, then a remount with ro: when the second fails, or the
		// call's time is up between the two, a writable bind stays, which
		// every retry would answer AlreadyExists. So what the call left
		// goes, mount and path, and a retry starts from nothing
		// (question 123).
		if cerr := removeFailedTarget(ctx, np.mounter, req.GetTargetPath()); cerr != nil {
			l.Warnf("Publish failed, and its target path %s stays: %s", req.GetTargetPath(), cerr.Error())
		}
		return err
	}
	return nil
}

// checkPublishedBind compares the mount at the target path of a repeated
// publish with the volume's staging mount. A repeat answers OK only when the
// mount is a bind of the staging mount as a whole, read-only as the request
// asks (questions 78 and 173). The node's mount table shows whose a bind is
// by two marks alone: the device number of its file system and its root in
// that file system, which have to equal those of the staging mount. A bind
// of another volume, or of a directory inside the staging mount, answers
// AlreadyExists, and so does a bind whose read-only differs; the mount
// stays. With no mount at the staging path nothing shows whose the bind
// is, and the call answers FailedPrecondition.
func checkPublishedBind(staging, target string, ro bool) error {
	binds, err := stagingLayers(filepath.Clean(target))
	if err != nil {
		return err
	}
	if len(binds) == 0 {
		return status.Errorf(codes.Internal, "Target path %s is a mount, and the mount table of the node lists none there", target)
	}
	stages, err := stagingLayers(filepath.Clean(staging))
	if err != nil {
		return err
	}
	if len(stages) == 0 {
		return status.Errorf(codes.FailedPrecondition, "Staging path %s is not a mount: whose the mount at target path %s is cannot be told",
			staging, target)
	}
	bind, staged := binds[0], stages[0]
	if bind.Major != staged.Major || bind.Minor != staged.Minor || bind.Root != staged.Root {
		return status.Errorf(codes.AlreadyExists, "Target path %s holds root %s of device %d:%d, and staging path %s root %s of device %d:%d",
			target, bind.Root, bind.Major, bind.Minor, staging, staged.Root, staged.Major, staged.Minor)
	}
	// read-only as the kernel applies it: by the mount, or by its file system
	got := slices.Contains(bind.MountOptions, "ro") || slices.Contains(bind.SuperOptions, "ro")
	if got != ro {
		return status.Errorf(codes.AlreadyExists, "Target path %s is mounted with read-only %t, asked %t", target, got, ro)
	}
	return nil
}

// failedTargetTime bounds the cleanup of a failed publish: the minute that
// the unmount of an unpublish waits before it forces.
const failedTargetTime = time.Minute

// removeFailedTarget unmounts what a failed publish left at target, and
// removes the path, whoever made it: the publish makes it again (question
// 123). It runs with a time of its own, since the call's may be up.
func removeFailedTarget(ctx context.Context, mounter mount.Interface, target string) error {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failedTargetTime)
	defer cancel()
	mp, err := mounter.IsMountPoint(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if mp {
		if err := withCall(cctx, mounter).Unmount(target); err != nil {
			return err
		}
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (np *NodePlugin) UnpublishVolume(ctx context.Context, req *csi.NodeUnpublishVolumeRequest) error {
	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "PublishVolume",
		"proto":   "NFS",
		"section": "node",
	})
	l.Debugf("Unpublish volume %s: target path %s", req.GetVolumeId(), req.GetTargetPath())

	mounter, ok := np.mounter.(mount.MounterForceUnmounter)
	if !ok {
		return status.Error(codes.Internal, "Unable to unmount")
	}
	if err := UmountVolume(ctx, mounter, req.GetTargetPath()); err != nil {
		return err
	}

	// The publish made the target path, so the unpublish removes it.
	if err := os.Remove(req.GetTargetPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return status.Errorf(codes.Internal, "Unable to remove target path %s: %s", req.GetTargetPath(), err.Error())
	}
	return nil
}
