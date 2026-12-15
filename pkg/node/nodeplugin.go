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
	"fmt"
	"os"
	"sync"

	"github.com/container-storage-interface/spec/lib/go/csi"
	log "github.com/sirupsen/logrus"
	"golang.org/x/net/context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	//"k8s.io/utils/mount"
	mount "k8s.io/mount-utils"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

var supportedNodeServiceCapabilities = []csi.NodeServiceCapability_RPC_Type{
	csi.NodeServiceCapability_RPC_STAGE_UNSTAGE_VOLUME,
}

// NodePlugin responsible for attaching and detaching volumes to host
type NodePlugin struct {
	// cfg *NodeCfg
	l       *log.Entry
	mounter mount.Interface

	// The IDs of the volumes that a call works on, under volumesAccess.
	volumesAccess    sync.Mutex
	volumesInProcess map[string]bool
}

// GetNodePlugin inits NodePlugin
func GetNodePlugin(l *log.Entry) (*NodePlugin, error) {
	if jcom.PluginProtocol == jcom.ISCSI {
		if err := jcom.CheckIQNPrefix("--iqnprefix", jcom.IqnPrefix); err != nil {
			return nil, err
		}
	}
	// TODO: rework getting node ID
	nid, err := GetNodeId(l)
	if err != nil {
		return nil, err
	}
	var np NodePlugin

	np.l = l.WithFields(log.Fields{
		"nodeid":  nid,
		"section": "node",
	})

	mounter := mount.New("")
	np.mounter = mounter
	np.volumesInProcess = make(map[string]bool)
	l.Debug("Init node plugin")
	return &np, nil
}

// lockVolume takes the lock of a volume for one call. It answers Aborted while
// another call holds it. An empty ID takes no lock: the calls answer it
// InvalidArgument before they take the lock.
func (np *NodePlugin) lockVolume(volumeID string) error {
	if volumeID == "" {
		return nil
	}
	np.volumesAccess.Lock()
	defer np.volumesAccess.Unlock()
	if np.volumesInProcess == nil {
		np.volumesInProcess = make(map[string]bool)
	}
	if np.volumesInProcess[volumeID] {
		return status.Errorf(codes.Aborted, "Volume %s is busy with another call", volumeID)
	}
	np.volumesInProcess[volumeID] = true
	return nil
}

// unlockVolume releases the lock that lockVolume took.
func (np *NodePlugin) unlockVolume(volumeID string) {
	np.volumesAccess.Lock()
	defer np.volumesAccess.Unlock()
	delete(np.volumesInProcess, volumeID)
}

// NodeExpandVolume is not offered: NodeGetCapabilities does not list
// EXPAND_VOLUME, and no CO is told that a file system grew. A stage grows an
// ext4 file system to its disk (question 81).
func (np *NodePlugin) NodeExpandVolume(ctx context.Context, in *csi.NodeExpandVolumeRequest) (*csi.NodeExpandVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "NodeExpandVolume is not supported")
}

// NodeGetInfo returns node info
func (np *NodePlugin) NodeGetInfo(
	ctx context.Context,
	req *csi.NodeGetInfoRequest,
) (*csi.NodeGetInfoResponse, error) {
	l := np.l.WithFields(log.Fields{
		"request": "NoneGetInfo",
		"func":    "NodeGetInfo",
		"section": "node",
		"version": jcom.Version,
	})

	if nid, err := GetNodeId(l); err != nil {
		return nil, err
	} else {
		l.Debugf("NodeGetInfo for node %s", nid)
		return &csi.NodeGetInfoResponse{
			NodeId: nid,
		}, nil
	}
}

// NodeStageVolume introduce volume to host
func (np *NodePlugin) NodeStageVolume(
	ctx context.Context,
	req *csi.NodeStageVolumeRequest,
) (*csi.NodeStageVolumeResponse, error) {
	l := np.l.WithFields(log.Fields{
		"request": "NoneStageVolume",
		"func":    "NodeStageVolume",
		"section": "node",
	})
	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("Node Stage Volume %s", req.VolumeId)
	l.Debugf("PublishContext %+v", req.GetPublishContext())
	l.Debugf("StagingTargetPath %s", req.GetStagingTargetPath())
	// The capability is logged by its access mode and type alone: its mount
	// flags come from a StorageClass and can hold a password.
	l.Debugf("VolumeCapability: access mode %s, block %t",
		req.GetVolumeCapability().GetAccessMode().GetMode(), req.GetVolumeCapability().GetBlock() != nil)

	// Check the request before any command runs or any directory is made.
	if len(req.GetVolumeId()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
	}
	if len(req.GetStagingTargetPath()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Staging target path missing in request")
	}
	if req.GetVolumeCapability() == nil {
		return nil, status.Error(codes.InvalidArgument, "Volume capability missing in request")
	}
	if reason := missingCapabilityField(req.GetVolumeCapability()); reason != "" {
		return nil, status.Errorf(codes.InvalidArgument, "Volume capability: %s", reason)
	}
	// A capability the build does not support exceeds the capabilities of
	// the volume (question 84). A block one is among them: a stage formats
	// the device, and a block volume would lose its data.
	if reason := jcom.UnsupportedCapability(req.GetVolumeCapability()); reason != "" {
		return nil, status.Errorf(codes.FailedPrecondition, "Volume capability: %s", reason)
	}

	// The volume's lock, once the request is checked and before any other
	// action: the sessions and node records of its target, and its mounts,
	// change under it alone (question 9).
	if err := np.lockVolume(req.GetVolumeId()); err != nil {
		return nil, err
	}
	defer np.unlockVolume(req.GetVolumeId())

	var msg string
	var err error
	var exists bool

	if exists, err = mount.PathExists(req.GetStagingTargetPath()); err != nil {
		// A stale XFS mount answers this check with an I/O error. The iSCSI
		// build takes an error that IsCorruptedMnt recognises as a path that
		// exists, so that its stage sees the stale mount and asks the path
		// again (question 103). The NFS build is left as it is.
		if jcom.PluginProtocol == jcom.ISCSI && mount.IsCorruptedMnt(err) {
			l.Warnf("Staging target path %s is a corrupted mount: %s", req.GetStagingTargetPath(), err.Error())
			exists = true
		} else {
			msg = fmt.Sprintf("Staging target path %s error: %s", req.GetStagingTargetPath(), err.Error())
			l.Warn(msg)
			return nil, status.Error(codes.Internal, msg)
		}
	}

	// Some activity are taking place with target staging path
	if exists == false {
		l.Debugf("STP dne, creating")
		if err = os.MkdirAll(req.GetStagingTargetPath(), 0o640); err != nil {
			msg = fmt.Sprintf("Unable to create directory %s, Error:%s", req.GetStagingTargetPath(), err.Error())
			return nil, status.Error(codes.Internal, msg)
		}
	}

	if err := np.StageVolume(ctx, req); err != nil {
		return nil, callError(ctx, err)
	}
	return &csi.NodeStageVolumeResponse{}, nil
}

// NodeUnstageVolume remove volume from host
func (np *NodePlugin) NodeUnstageVolume(
	ctx context.Context,
	req *csi.NodeUnstageVolumeRequest,
) (*csi.NodeUnstageVolumeResponse, error) {
	// Log out from specified target
	l := np.l.WithFields(log.Fields{
		"request": "NoneUnstageVolume",
		"func":    "NodeUnstageVolume",
		"section": "node",
	})
	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("Node Unstage Volume %s", req.GetVolumeId())

	if len(req.GetVolumeId()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
	}
	if len(req.GetStagingTargetPath()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Staging target path missing in request")
	}

	// The volume's lock, once the request is checked and before any other
	// action: the sessions and node records of its target, and its mounts,
	// change under it alone (question 9).
	if err := np.lockVolume(req.GetVolumeId()); err != nil {
		return nil, err
	}
	defer np.unlockVolume(req.GetVolumeId())

	// The iSCSI build checks the owner of each mount at the staging path
	// before it unmounts it, and then logs out of the volume's target
	// (questions 147 and 154 to 156). The NFS build unmounts its share in
	// the same attempts, and checks no owner (questions 13 and 124).
	if jcom.PluginProtocol == jcom.ISCSI {
		if err := np.iscsiUnstage(ctx, req.GetVolumeId(), req.GetStagingTargetPath()); err != nil {
			return nil, callError(ctx, err)
		}
		return &csi.NodeUnstageVolumeResponse{}, nil
	}
	if err := np.nfsUnstage(ctx, req.GetStagingTargetPath()); err != nil {
		return nil, callError(ctx, err)
	}

	return &csi.NodeUnstageVolumeResponse{}, nil
}

// NodePublishVolume mount volume to target
func (np *NodePlugin) NodePublishVolume(
	ctx context.Context,
	req *csi.NodePublishVolumeRequest,
) (*csi.NodePublishVolumeResponse, error) {
	l := np.l.WithFields(log.Fields{
		"request": "NodePublishVolume",
		"func":    "NodePublishVolume",
		"section": "node",
	})

	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("Node Publish Volume %s", req.GetVolumeId())

	// Check the request before anything is made on the node. The capability
	// comes before the staging path, its access type and its access mode
	// included: a request without a capability, or with one that lacks
	// either, may carry no staging path either, and answers
	// InvalidArgument (question 114).
	if len(req.GetVolumeId()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
	}
	if len(req.GetTargetPath()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Target path missing in request")
	}
	if req.GetVolumeCapability() == nil {
		return nil, status.Error(codes.InvalidArgument, "Volume capability missing in request")
	}
	if reason := missingCapabilityField(req.GetVolumeCapability()); reason != "" {
		return nil, status.Errorf(codes.InvalidArgument, "Volume capability: %s", reason)
	}
	// A capability the build does not support exceeds the capabilities of
	// the volume, a block one among them (question 84). The file system
	// type is left to the stage: a publish binds the mount that the stage
	// made, whatever type the request names (question 169).
	if reason := jcom.UnsupportedAccess(req.GetVolumeCapability()); reason != "" {
		return nil, status.Errorf(codes.FailedPrecondition, "Volume capability: %s", reason)
	}
	if len(req.GetStagingTargetPath()) == 0 {
		return nil, status.Error(codes.FailedPrecondition, "Staging target path not set")
	}

	// The volume's lock, once the request is checked and before any other
	// action (question 9).
	if err := np.lockVolume(req.GetVolumeId()); err != nil {
		return nil, err
	}
	defer np.unlockVolume(req.GetVolumeId())

	var msg string
	var err error
	var exists bool

	if exists, err = mount.PathExists(req.GetTargetPath()); err != nil {
		msg = fmt.Sprintf("Target path %s error: %s", req.GetTargetPath(), err.Error())
		l.Warn(msg)
		return nil, status.Error(codes.Internal, msg)
	}

	// Some activity are taking place with target staging path
	created := false
	if exists == false {
		l.Debugf("Target path do not exists, creating")
		if err = os.MkdirAll(req.GetTargetPath(), 0o640); err != nil {
			msg = fmt.Sprintf("Unable to create directory %s, Error:%s", req.GetTargetPath(), err.Error())
			return nil, status.Error(codes.Internal, msg)
		}
		created = true
	}

	if err := np.PublishVolume(ctx, req); err != nil {
		// A failed publish leaves no directory that this call made. The
		// cleanup of a failed bind has removed the path already, whoever
		// made it (question 123).
		if created {
			if rErr := os.Remove(req.GetTargetPath()); rErr != nil && !os.IsNotExist(rErr) {
				l.Warnf("Unable to remove target path %s: %s", req.GetTargetPath(), rErr.Error())
			}
		}
		return nil, callError(ctx, err)
	}

	return &csi.NodePublishVolumeResponse{}, nil
}

// NodeUnpublishVolume unmount volume
func (np *NodePlugin) NodeUnpublishVolume(
	ctx context.Context,
	req *csi.NodeUnpublishVolumeRequest,
) (*csi.NodeUnpublishVolumeResponse, error) {
	l := np.l.WithFields(log.Fields{
		"request": "NodeUnpublishVolume",
		"func":    "NodeUnpublishVolume",
		"section": "node",
	})

	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("Node Unpublish Volume %s", req.GetVolumeId())

	if len(req.GetVolumeId()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
	}
	if len(req.GetTargetPath()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Target path missing in request")
	}

	// The volume's lock, once the request is checked and before any other
	// action (question 9).
	if err := np.lockVolume(req.GetVolumeId()); err != nil {
		return nil, err
	}
	defer np.unlockVolume(req.GetVolumeId())

	if err := np.UnpublishVolume(ctx, req); err != nil {
		return nil, callError(ctx, err)
	}

	l.Debugf("Node Unpublish Volume %s from path %s Done.", req.GetVolumeId(), req.GetTargetPath())

	return &csi.NodeUnpublishVolumeResponse{}, nil
}

// NodeGetServiceCapability provides service capabilities
func NodeGetServiceCapability(cap csi.NodeServiceCapability_RPC_Type) *csi.NodeServiceCapability {
	return &csi.NodeServiceCapability{
		Type: &csi.NodeServiceCapability_Rpc{
			Rpc: &csi.NodeServiceCapability_RPC{
				Type: cap,
			},
		},
	}
}

// NodeGetCapabilities provides node capabilities
func (ns *NodePlugin) NodeGetCapabilities(
	ctx context.Context,
	req *csi.NodeGetCapabilitiesRequest,
) (*csi.NodeGetCapabilitiesResponse, error) {
	ns.l.Infof("Using default NodeGetCapabilities")

	var capabilities []*csi.NodeServiceCapability
	for _, c := range supportedNodeServiceCapabilities {
		capabilities = append(capabilities, NodeGetServiceCapability(c))
	}

	return &csi.NodeGetCapabilitiesResponse{
		Capabilities: capabilities,
	}, nil
}

// NodeGetVolumeStats is not offered: NodeGetCapabilities does not list
// GET_VOLUME_STATS (question 130).
func (np *NodePlugin) NodeGetVolumeStats(ctx context.Context, in *csi.NodeGetVolumeStatsRequest) (*csi.NodeGetVolumeStatsResponse, error) {
	return nil, status.Error(codes.Unimplemented, "NodeGetVolumeStats is not supported: the plugin does not offer GET_VOLUME_STATS")
}

// missingCapabilityField names the required field that a capability lacks:
// its access type, mount or block, or its access mode. The mode UNKNOWN is
// the empty value of the field, so it counts as missing. It returns "" when
// neither is missing.
func missingCapabilityField(vc *csi.VolumeCapability) string {
	if jcom.NoAccessType(vc) {
		return "the access type is missing"
	}
	if vc.GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_UNKNOWN {
		return "the access mode is missing"
	}
	return ""
}
