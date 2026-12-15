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

package common

import (
	"fmt"
	"slices"
	"strings"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

// The access modes each build supports. A volume of the iSCSI build is a LUN
// that one node logs in to. A volume of the NFS build is a share that every
// node can mount (question 26). Neither build supports the block type.
var (
	iscsiAccessModes = []csi.VolumeCapability_AccessMode_Mode{
		csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
		csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY,
	}
	nfsAccessModes = []csi.VolumeCapability_AccessMode_Mode{
		csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
		csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY,
		csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY,
		csi.VolumeCapability_AccessMode_MULTI_NODE_SINGLE_WRITER,
		csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER,
	}
)

// The iSCSI build accepts ext4 or an omitted request type (question 164).
// With ext4 named, the node requires ext4 on an existing disk. With the type
// omitted, it mounts the file system that the disk holds (question 168).
// Only a verified blank disk can be formatted, and as ext4.
// The NFS build performs its own capability checks.
var iscsiFsTypes = []string{"", "ext4"}

// SupportedFsType tells whether the iSCSI build supports the file system
// type fs, of a capability or of a disk.
func SupportedFsType(fs string) bool {
	return slices.Contains(iscsiFsTypes, fs)
}

// UnsupportedCapability returns "" for a capability the build supports, and
// otherwise a short reason that names the block type, the file system type
// or the access mode. A capability of neither type is judged by its access
// mode alone, and one without an access mode has the mode UNKNOWN, which
// no build supports. The reason names nothing else: the mount flags of a
// capability can hold a password.
func UnsupportedCapability(vc *csi.VolumeCapability) string {
	if vc.GetBlock() == nil && PluginProtocol != NFS && !SupportedFsType(vc.GetMount().GetFsType()) {
		return fmt.Sprintf("the file system type %q is not supported: only ext4 is supported",
			vc.GetMount().GetFsType())
	}
	return UnsupportedAccess(vc)
}

// UnsupportedAccess is UnsupportedCapability without the file system type: it
// judges the access type and the access mode. NodePublishVolume checks no
// more than these. It binds the mount that the stage made, whatever file
// system that holds and whatever type its request names (question 169).
func UnsupportedAccess(vc *csi.VolumeCapability) string {
	if vc.GetBlock() != nil {
		return "the access type block is not supported"
	}
	modes := iscsiAccessModes
	if PluginProtocol == NFS {
		modes = nfsAccessModes
	}
	for _, m := range modes {
		if vc.GetAccessMode().GetMode() == m {
			return ""
		}
	}
	return fmt.Sprintf("the access mode %s is not supported", vc.GetAccessMode().GetMode())
}

// defaultFsType is the type of a mount capability that names none: a
// verified blank disk is formatted as ext4.
const defaultFsType = "ext4"

// UnsupportedCapabilities is the check of the capabilities of one request
// (question 150). It returns "" when the build supports every capability of
// caps, and otherwise a short reason. It checks the access type and the
// access mode of each capability first, and names the first that the build
// does not support. In the iSCSI build it then checks the file system
// types of the list, with an omitted type counted as ext4: a type the build
// does not support, or two types in one list, which no one volume can
// hold, refuse the list whatever its order, and the reason names them. The
// NFS build checks no type.
func UnsupportedCapabilities(caps []*csi.VolumeCapability) string {
	for i, c := range caps {
		if reason := UnsupportedAccess(c); reason != "" {
			return fmt.Sprintf("volume capability %d: %s", i, reason)
		}
	}
	if PluginProtocol == NFS {
		return ""
	}
	var types, unsupported []string
	for _, c := range caps {
		fs := c.GetMount().GetFsType()
		if fs == "" {
			fs = defaultFsType
		}
		if slices.Contains(types, fs) {
			continue
		}
		types = append(types, fs)
		if !SupportedFsType(fs) {
			unsupported = append(unsupported, fmt.Sprintf("%q", fs))
		}
	}
	if len(unsupported) > 0 {
		return fmt.Sprintf("the file system type %s is not supported: only ext4 is supported",
			strings.Join(unsupported, ", "))
	}
	if len(types) > 1 {
		return fmt.Sprintf("the file system types %q conflict: a volume holds one file system", types)
	}
	return ""
}

// NoAccessType tells whether the capability vc has neither a mount nor a
// block access type. The specification requires one: CreateVolume,
// ControllerPublishVolume and the node's calls answer InvalidArgument to
// such a capability, as to a missing field.
func NoAccessType(vc *csi.VolumeCapability) bool {
	return vc.GetBlock() == nil && vc.GetMount() == nil
}
