package driver

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

type SnapshotDesc struct {
	ld   LunDesc // volume that this snapshot is made from
	name string  // name given by user
	sds  string  // how snapshot is named inside joviandss
	// The ID given to Kubernetes is sds, the name on JovianDSS alone.
}

func IsSDS(vds string) bool {
	return vds[0] == 's'
}

func NewSnapshotDescFromName(lid LunDesc, name string) *SnapshotDesc {
	// Get universal volume ID
	var sd SnapshotDesc

	sd.ld = lid
	sd.name = name
	// the form depends on the CSI name alone: one CSI name gives one name
	// on the appliance, on every volume
	sd.sds = jcom.ApplianceName("s", name, jcom.MaxSnapshotName)
	// the snapshot's ID is its name on JovianDSS: CSIID returns sd.sds
	return &sd
}

// NewSnapshotDescOfNames gives the descriptor of the snapshot name of the
// volume volume, as JovianDSS names them, whoever named them: SDS and CSIID
// return name, and the VDS and the CSIID of its volume return volume. A list
// builds it from the names of an entry that jcom.SnapshotListed takes, and a
// search of the pool from the names of the entry it found. Name returns the
// CSI name when the plugin reads it from name, and name otherwise.
func NewSnapshotDescOfNames(volume, name string) *SnapshotDesc {
	sd := SnapshotDesc{ld: NewVolumeDescOfName(volume), sds: name}
	if csiName, known, err := jcom.CSINameOf("s", name); err == nil && known {
		sd.name = csiName
	}
	return &sd
}

// parseSDS reads the name of a snapshot on the appliance: s_, sh_ or sx_,
// of at most jcom.MaxReadName characters. A hash form gives no CSI name.
func (sd *SnapshotDesc) parseSDS(sds string) error {
	name, _, err := jcom.CSINameOf("s", sds)
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "Snapshot name %q is not read: %s", sds, err.Error())
	}
	sd.sds = sds
	sd.name = name
	return nil
}

func NewSnapshotDescFromSDS(ld LunDesc, sds string) (*SnapshotDesc, error) {
	var sd SnapshotDesc

	sd.ld = ld

	if err := sd.parseSDS(sds); err != nil {
		return nil, err
	}

	return &sd, nil
}

// NewSnapshotDescFromCSIID reads a snapshot ID, which is the snapshot's
// name on the appliance and holds no name of its volume. The descriptor
// has no volume: the search of the pool for the name gives it one.
func NewSnapshotDescFromCSIID(csiid string) (*SnapshotDesc, error) {
	return NewSnapshotDescFromSDS(nil, csiid)
}

func (ps *SnapshotDesc) String() string {
	return ps.CSIID()
}

// Name returns the CSI name of the snapshot, or its name on the appliance
// where the CSI name is not known, as for a hash form.
func (sd *SnapshotDesc) Name() string {
	if len(sd.name) == 0 {
		return sd.sds
	}
	return sd.name
}

func (sd *SnapshotDesc) SDS() string {
	return sd.sds
}

// CSIID returns the snapshot's ID, which is its name on the appliance.
func (sd *SnapshotDesc) CSIID() string {
	return sd.sds
}

func (sd *SnapshotDesc) GetVD() LunDesc {
	return sd.ld
}
