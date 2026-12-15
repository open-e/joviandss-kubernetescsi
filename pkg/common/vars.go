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

package common

import "time"

// Plugin name
// This variable should be consistent with value that is used in StorageClass deffinition
var PluginName string

//"iscsi.csi.joviandss.open-e.com"

// CLI Protocol Type variable used in CLI
// Specifyes what protocol to use for providing volumes
// available iscsi and nfs
var (
	PluginProtocol              StorageAccessProtocolType
	PluginProtocolCompileString string
)

// Version of plugin
// Version gets initialized during compilation
var Version string

// Node ID
// Stores Node Identifier for host that is running plugin
// Get initialized during plugin start through arguments
// If nothing is provided, app will try to determine value by scanning
// machine environment
var NodeID string

// DiskReadTimeout is how long NodeStageVolume waits for the read of the first
// 4 KiB of a volume's disk (--diskreadtimeout), within the time of its call.
var DiskReadTimeout = DefaultDiskReadTimeout

// DefaultDiskReadTimeout is the value of --diskreadtimeout when it is not set.
const DefaultDiskReadTimeout = 60 * time.Second

// IqnPrefix is the prefix of the names of the plugin's iSCSI targets
// (--iqnprefix), which has to be the controller's iscsi.iqn.
var IqnPrefix = DefaultIqnPrefix

// DefaultIqnPrefix is the controller's iscsi.iqn when it is not set.
const DefaultIqnPrefix = "iqn.csi.2019-04"

// UnmountAttempts is how many refused unmounts an unstage tries, a second
// apart (--unmountattempts). A value at or below 0 counts as the default.
var UnmountAttempts = DefaultUnmountAttempts

// DefaultUnmountAttempts is the value of --unmountattempts when it is not set.
const DefaultUnmountAttempts = 16

// Log level
var LogLevel string

// Log Path
// Where to store log file
var LogPath string

// Controller Config Path
// Path to config file
var ControllerConfigPath string
