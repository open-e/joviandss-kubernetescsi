package common

import (
	"regexp"
	"strings"
)

// The IDs of volumes and snapshots. A volume's ID and a snapshot's ID are
// their names on JovianDSS. A snapshot's ID is its name whoever named it, so
// it is any name that JovianDSS takes for a snapshot. The rules are those of
// the names that JovianDSS's REST API takes. Each call turns the state of an
// ID into its own answer.

// IDState says how the plugin reads the ID of a request.
type IDState int

const (
	IDOK      IDState = iota // the plugin reads this ID
	IDMissing                // the field is empty: InvalidArgument
	IDNotOurs                // the plugin cannot have made it: the answer for a missing object
	IDBadForm                // a prefix the plugin reads, a rest that does not fit: InvalidArgument
)

// ReadID reads an ID of a request that is in the plugin's forms: the volume
// ID ("v"). A snapshot ID is any name that JovianDSS takes for a snapshot,
// and ReadSnapshotID reads it (questions 118 and 122).
func ReadID(kind, id string) (csiName string, known bool, st IDState) {
	if id == "" {
		return "", false, IDMissing
	}
	csiName, known, err := CSINameOf(kind, id)
	switch err {
	case nil:
		return csiName, known, IDOK
	case ErrNotOurs:
		return "", false, IDNotOurs
	default:
		return "", false, IDBadForm
	}
}

// MaxID is the maximum byte length this driver accepts for a CSI handle.
const MaxID = 128

// SnapshotName takes the characters that JovianDSS takes in a snapshot's
// name: ASCII letters and digits, _, -, ., : and a space (jdss-rest-api-spec,
// .../volumes/+volumename+/snapshots/POST.tsp:43-44). None of them breaks
// the pattern of a search. A volume's name takes those of PlainName.
var SnapshotName = regexp.MustCompile(`^[A-Za-z0-9_.: -]+$`)

// ReadSnapshotID validates an exact appliance snapshot name from a CSI request.
func ReadSnapshotID(id string) IDState {
	if id == "" {
		return IDMissing
	}
	if len(id) > MaxID || id == "." || id == ".." || !SnapshotName.MatchString(id) {
		return IDNotOurs
	}
	return IDOK
}

// SnapshotListed checks the two required IDs and the appliance's trailing-space case.
func SnapshotListed(volume, name string) bool {
	return ReadSourceVolumeID(volume) && ReadSnapshotID(name) == IDOK && !strings.HasSuffix(name, " ")
}

// ReadSourceVolumeID accepts an exact source volume name for ListSnapshots.
func ReadSourceVolumeID(id string) bool {
	return len(id) > 0 && len(id) <= MaxID && PlainName.MatchString(id)
}
