package driver

import (
	"context"
	"time"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// The IDs of a request that depend on the build or ask the pool. Those
// that do neither are in pkg/common/ids.go.

// SnapshotTries and SnapshotPause: the pool's list shows a new snapshot a
// moment after its create, so a search of CreateVolume from a snapshot
// that finds nothing is sent again, SnapshotTries in all, SnapshotPause
// apart. CreateSnapshot reads its new snapshot at its own path as many
// times (questions 135 and 145).
const (
	SnapshotTries = 7
	SnapshotPause = time.Second
)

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
