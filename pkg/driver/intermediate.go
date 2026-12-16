package driver

import (
	"crypto/sha256"
	"fmt"
	"regexp"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// The intermediate snapshot of a clone (question 90).
//
// To clone a volume, the driver takes a snapshot of the source and makes
// the clone from it. The snapshot is named after the clone: a retry finds
// the one its first try left (question 64), the cleanup of DeleteVolume
// takes it for no CSI snapshot, since its name starts with "v", and
// ListVolumes reports the clone with its source (question 59). ListSnapshots
// lists it under its name, as any snapshot that the plugin did not name
// (questions 115 and 118).
//
// JovianDSS takes a snapshot only when its full name, <pool>/<source>@<name>,
// has at most 255 characters. A clone's own name counts only
// <pool>/<clone>, whatever its origin (jdss-rest-api-spec, run
// 20261130-095011). A pool of 12 characters and two volume names of 128
// make 270. So the snapshot takes the clone's name while its full name
// fits, and otherwise the hash form of the clone's CSI name, "vx_" and 64
// hexadecimal digits, the name the clone itself would take in that form.
// That always fits: 12 + 1 + 128 + 1 + 67 = 209. A clone already named in
// the hash form always fits, so its CSI name is known whenever the hash is
// taken, and no clone is refused for the length of a name.

// maxSnapshotFullName is the longest <pool>/<volume>@<snapshot> that
// JovianDSS takes.
const maxSnapshotFullName = 255

// IntermediateSnapshotName names the snapshot of source from which clone is
// made.
func IntermediateSnapshotName(pool string, source, clone *VolumeDesc) string {
	if len(pool)+1+len(source.VDS())+1+len(clone.VDS()) <= maxSnapshotFullName {
		return clone.VDS()
	}
	return volumeHashForm(clone.Name())
}

// IsIntermediateSnapshotOf tells whether the snapshot named name is the one
// that clone was made from: the clone's own name, or the hash form of its
// CSI name where the clone's name holds that CSI name.
func IsIntermediateSnapshotOf(name string, clone *VolumeDesc) bool {
	if name == clone.VDS() {
		return true
	}
	csiName, known, err := jcom.CSINameOf("v", clone.VDS())
	return err == nil && known && name == volumeHashForm(csiName)
}

// IsIntermediateSnapshotName tells whether the snapshot named name is taken
// for the intermediate snapshot of a clone when a volume made from it is
// deleted (question 121): its name is in a form of a volume's name, "v",
// lower-case letters or none, and "_", as v_, vh_ and vx_ are. Whoever made
// such a snapshot, it goes with the volume made from it. A CSI snapshot has
// a snapshot's form, and stays.
func IsIntermediateSnapshotName(name string) bool {
	return volumeFormName.MatchString(name)
}

var volumeFormName = regexp.MustCompile(`^v[a-z]*_`)

// volumeHashForm is the hash form of a volume's CSI name, as ApplianceName
// writes it.
func volumeHashForm(csiName string) string {
	return fmt.Sprintf("vx_%X", sha256.Sum256([]byte(csiName)))
}
