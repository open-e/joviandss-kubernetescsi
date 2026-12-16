package driver

import (
	"context"
	"time"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// The IDs of a request. jcom.ReadID and jcom.ReadSnapshotID read them, in
// pkg/common/ids.go; the descriptors of the driver are made from them here,
// with what depends on the build or asks the pool. Each call turns the
// state it gets into its own answer, and sends the appliance no request for
// an ID whose state is not IDOK.

// NewVolumeDescFromCSIID reads the volume ID of a request, which is the
// volume's name on the appliance, in a form the plugin gives a volume. The
// plugin does not control such an ID: it comes back from Kubernetes in
// every later request, and anyone allowed to create a static
// PersistentVolume can put any string there. The descriptor is nil unless
// the state is IDOK.
func NewVolumeDescFromCSIID(id string) (*VolumeDesc, jcom.IDState) {
	name, _, st := jcom.ReadID("v", id)
	if st != jcom.IDOK {
		return nil, st
	}
	return &VolumeDesc{name: name, vds: id}, jcom.IDOK
}

// NewSnapshotDescFromCSIID reads the snapshot ID of a request, which is the
// snapshot's name on the appliance, whoever named it: any name that
// JovianDSS takes for a snapshot (jcom.ReadSnapshotID). The descriptor has
// no volume: SnapshotByID finds the volume the snapshot is under. It is nil
// unless the state is IDOK.
func NewSnapshotDescFromCSIID(id string) (*SnapshotDesc, jcom.IDState) {
	if st := jcom.ReadSnapshotID(id); st != jcom.IDOK {
		return nil, st
	}
	sd := SnapshotDesc{sds: id}
	if csiName, known, err := jcom.CSINameOf("s", id); err == nil && known {
		sd.name = csiName
	}
	return &sd, jcom.IDOK
}

// SnapshotTries and SnapshotPause: the pool's list shows a new snapshot a
// moment after its create, so a search of CreateVolume from a snapshot
// that finds nothing is sent again, SnapshotTries in all, SnapshotPause
// apart. CreateSnapshot reads its new snapshot at its own path as many
// times (questions 135 and 145). SnapshotPause is a variable so that the
// unit tests can shorten it.
const SnapshotTries = 7

var SnapshotPause = time.Second

// SnapshotByID finds the snapshot whose ID is id, read by ReadSnapshotID.
// It searches the pool for the ID as a name, up to tries times:
// SnapshotTries for CreateVolume, 1 for DeleteSnapshot, which takes a
// search that finds nothing as a snapshot already deleted, and 1 for
// ListSnapshots, which takes it as no snapshot (questions 135 and 145).
// The last miss has the same result for every literal name.
func SnapshotByID(ctx context.Context, d CSIDriver, pool, id string, tries int) (*jrest.ResourceSnapshotShort, bool, jrest.RestError) {
	match := func(volume, name string) bool {
		return name == id && jcom.ReadSourceVolumeID(volume)
	}
	for try := 1; ; try++ {
		s, found, err := d.FindSnapshot(ctx, pool, id, match)
		if err != nil || found || try >= tries {
			return s, found, err
		}
		if err := SleepWithin(ctx, SnapshotPause); err != nil {
			return nil, false, err
		}
	}
}

// SleepWithin sleeps for d, or answers the error of ctx when it ends
// first: the sleeps end with the time of the call. A request already sent
// ends within idletimeout (risk 20).
func SleepWithin(ctx context.Context, d time.Duration) jrest.RestError {
	select {
	case <-ctx.Done():
		return jrest.GetError(jrest.RestErrorRequestTimeout, ctx.Err().Error())
	case <-time.After(d):
		return nil
	}
}

// DeletableSnapshot tells whether this build's DeleteSnapshot deletes the
// snapshot named name, once SnapshotByID has found it. The NFS build deletes
// only a snapshot that the plugin named, in a form of a snapshot's name,
// until the record on the NFS build: JovianDSS deletes the clones of a NAS
// snapshot, and their shares, with it (question 126, kub-testing D15). DeleteSnapshot answers
// FailedPrecondition to another, and names it.
func DeletableSnapshot(name string) bool {
	if jcom.PluginProtocol != jcom.NFS {
		return true
	}
	_, _, err := jcom.CSINameOf("s", name)
	return err == nil
}
