package driver

import (
	"fmt"

	"github.com/sirupsen/logrus"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// What the two drivers share in their CSI lists: which two entries of one
// name are one object, and which entries a reply carries.

// sameVolume reports whether two entries of one name in a read of the
// volume list are one volume: the three fields identify the object and do
// not change with writes, as its sizes do. is_clone may be missing.
func sameVolume(a, b jrest.ResourceVolume) bool {
	return a.DefaultScsiId == b.DefaultScsiId && a.Guid == b.Guid && sameOptional(a.IsClone, b.IsClone)
}

// sameNASVolume always answers yes: an entry of the dataset list has no
// field that tells two datasets of one name apart, so a name that comes
// twice is dropped once.
func sameNASVolume(a, b jrest.ResourceNASVolume) bool { return true }

// sameSnapshot reports whether two entries of one name in a read of a
// snapshot list are one snapshot. Two snapshots of one name on two volumes
// differ in it.
func sameSnapshot(a, b jrest.ResourceSnapshotShort) bool {
	return a.Properties.Guid == b.Properties.Guid
}

func sameNASSnapshot(a, b jrest.ResourceNASSnapshotShort) bool {
	return a.Properties.Guid == b.Properties.Guid
}

// ownVolumeName reports whether the plugin made the name of a volume, and
// warns about one it did not make: the appliance's lists also hold objects
// that are not the plugin's, and a reply leaves them out.
func ownVolumeName(l *logrus.Entry, name string) bool {
	if _, err := NewVolumeDescFromVDS(name); err != nil {
		l.Warnf("Volume name has incompatible format %s", name)
		return false
	}
	return true
}

// listedSnapshot reports whether a list of snapshots gives the snapshot
// name of the volume volume an entry, whoever named them: each name is an
// ID of the entry, so each must be one that CSI takes and that the other
// calls read (jcom.SnapshotListed). It logs the volume, the snapshot and the
// reason of an entry it leaves out.
func listedSnapshot(l *logrus.Entry, volume, name string) bool {
	if jcom.SnapshotListed(volume, name) {
		return true
	}
	var reason string
	switch {
	case !jcom.ReadSourceVolumeID(volume):
		reason = fmt.Sprintf("the volume's name, of %d bytes, is no source volume ID: an ID has at most %d bytes, and a volume's name holds only ASCII letters and digits, _ and -", len(volume), jcom.MaxID)
	case jcom.ReadSnapshotID(name) != jcom.IDOK:
		reason = fmt.Sprintf("the snapshot's name, of %d bytes, is no snapshot ID: an ID has at most %d bytes, and a snapshot's name holds only ASCII letters and digits, _, -, ., : and a space", len(name), jcom.MaxID)
	default:
		reason = "the snapshot's name ends in a space, and JovianDSS reads no such snapshot by its name"
	}
	l.Warnf("Snapshot %q of volume %q is not listed: %s", name, volume, reason)
	return false
}
