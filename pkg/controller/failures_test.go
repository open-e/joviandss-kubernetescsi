package controller

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	log "github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jdrvr "github.com/open-e/joviandss-kubernetescsi/pkg/driver"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// failingDriver stands for a driver whose method fail answers err. The
// others succeed: the volume v_new does not exist, every other does, of
// 1 GiB; the snapshot s_new does not exist, every other is on v_a.
type failingDriver struct {
	jdrvr.CSIDriver
	fail string
	err  jrest.RestError
}

func (d *failingDriver) failed(method string) jrest.RestError {
	if method == d.fail {
		return d.err
	}
	return nil
}

func (d *failingDriver) CreateVolume(ctx context.Context, pool string, vd *jdrvr.VolumeDesc, r, l int64) jrest.RestError {
	return d.failed("CreateVolume")
}
func (d *failingDriver) ResizeVolume(ctx context.Context, pool string, vd *jdrvr.VolumeDesc, size int64) jrest.RestError {
	return d.failed("ResizeVolume")
}
func (d *failingDriver) DeleteVolume(ctx context.Context, pool string, vd *jdrvr.VolumeDesc) jrest.RestError {
	return d.failed("DeleteVolume")
}
func (d *failingDriver) GetVolume(ctx context.Context, pool string, vd *jdrvr.VolumeDesc) (*jdrvr.GeneralVolume, jrest.RestError) {
	if err := d.failed("GetVolume"); err != nil {
		return nil, err
	}
	if vd.VDS() == "v_new" {
		return nil, jrest.GetError(jrest.RestErrorResourceDNE, "volume v_new not found")
	}
	return &jdrvr.GeneralVolume{Name: vd.VDS(), Size: gib, BlockSize: 65536}, nil
}
func (d *failingDriver) ListAllVolumes(ctx context.Context, pool string, maxret int, token *jdrvr.CSIListingToken) (interface{}, *jdrvr.CSIListingToken, jrest.RestError) {
	return []jrest.ResourceVolume{}, nil, d.failed("ListAllVolumes")
}
func (d *failingDriver) CreateSnapshot(ctx context.Context, pool string, vd *jdrvr.VolumeDesc, sd *jdrvr.SnapshotDesc) jrest.RestError {
	return d.failed("CreateSnapshot")
}
func (d *failingDriver) DeleteSnapshot(ctx context.Context, pool string, ld jdrvr.LunDesc, sd *jdrvr.SnapshotDesc) jrest.RestError {
	return d.failed("DeleteSnapshot")
}
func (d *failingDriver) GetSnapshot(ctx context.Context, pool string, vd jdrvr.LunDesc, sd *jdrvr.SnapshotDesc) (*jdrvr.GeneralSnapshot, jrest.RestError) {
	if err := d.failed("GetSnapshot"); err != nil {
		return nil, err
	}
	return &jdrvr.GeneralSnapshot{Name: sd.SDS(), VolSize: gib}, nil
}
func (d *failingDriver) ListVolumeSnapshots(ctx context.Context, pool string, vid *jdrvr.VolumeDesc, maxret int, token *jdrvr.CSIListingToken) (interface{}, *jdrvr.CSIListingToken, jrest.RestError) {
	return []jrest.ResourceSnapshot{}, nil, d.failed("ListVolumeSnapshots")
}
func (d *failingDriver) ListAllSnapshots(ctx context.Context, pool string, maxret int, token *jdrvr.CSIListingToken) (interface{}, *jdrvr.CSIListingToken, jrest.RestError) {
	return []jrest.ResourceSnapshotShort{}, nil, d.failed("ListAllSnapshots")
}
func (d *failingDriver) FindSnapshot(ctx context.Context, pool, search string, match func(volume, name string) bool) (*jrest.ResourceSnapshotShort, bool, jrest.RestError) {
	if err := d.failed("FindSnapshot"); err != nil {
		return nil, false, err
	}
	if search == "s_new" || !match("v_a", search) {
		return nil, false, nil
	}
	return &jrest.ResourceSnapshotShort{Name: search, Parent: jrest.ResourceSnapshotParent{Name: "v_a", Type: jrest.SnapshotParentVolume}}, true, nil
}
func (d *failingDriver) CreateVolumeFromSnapshot(ctx context.Context, pool string, sd *jdrvr.SnapshotDesc, nvd *jdrvr.VolumeDesc) jrest.RestError {
	return d.failed("CreateVolumeFromSnapshot")
}
func (d *failingDriver) CreateVolumeFromVolume(ctx context.Context, pool string, vd *jdrvr.VolumeDesc, nvd *jdrvr.VolumeDesc) jrest.RestError {
	return d.failed("CreateVolumeFromVolume")
}
func (d *failingDriver) PublishVolume(ctx context.Context, pool string, ld jdrvr.LunDesc, prefix string, readonly bool) (*map[string]string, jrest.RestError) {
	if err := d.failed("PublishVolume"); err != nil {
		return nil, err
	}
	return &map[string]string{"iqn": "iqn.x:t", "target": "t", "lun": "0"}, nil
}
func (d *failingDriver) UnpublishVolume(ctx context.Context, pool string, prefix string, ld jdrvr.LunDesc) jrest.RestError {
	return d.failed("UnpublishVolume")
}
func (d *failingDriver) GetPool(ctx context.Context, pool string) (*jrest.ResourcePool, jrest.RestError) {
	if err := d.failed("GetPool"); err != nil {
		return nil, err
	}
	return &jrest.ResourcePool{}, nil
}

// An appliance that cannot be reached, a refused login, a missing pool and
// a timeout reach the CO as Internal, with the cause in the message, from
// each driver call of each controller call where the specification names
// no code for the case (Testing step 11; question 18).
func TestRESTFailureAnswersInternalWithItsCause(t *testing.T) {
	shortPause(t)
	saved := jcom.PluginProtocol
	jcom.PluginProtocol = jcom.ISCSI
	t.Cleanup(func() { jcom.PluginProtocol = saved })
	failures := map[string]jrest.RestError{
		"an appliance that cannot be reached": jrest.GetError(jrest.RestErrorUnableToConnect, "dial tcp 192.0.2.1:82: connection refused"),
		"a refused login":                     jrest.GetError(jrest.RestErrorAuthFailed, "authentication failed, status 401"),
		"a missing pool":                      jrest.GetError(jrest.RestErrorResourceDNEPool, "Pool Pool-0 not found."),
		"a timeout":                           jrest.GetError(jrest.RestErrorRequestTimeout, "request timed out"),
	}
	pub := &csi.ControllerPublishVolumeRequest{VolumeId: "v_a", NodeId: "node-1", VolumeCapability: defaultVolumeCapability}
	calls := []struct {
		call, fail string
		run        func(cp *ControllerPlugin) error
	}{
		{"CreateVolume", "GetVolume", func(cp *ControllerPlugin) error {
			_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "a", VolumeCapabilities: caps()})
			return err
		}},
		{"CreateVolume", "CreateVolume", func(cp *ControllerPlugin) error {
			_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps()})
			return err
		}},
		{"CreateVolume from a volume", "CreateVolumeFromVolume", func(cp *ControllerPlugin) error {
			_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromVolume("v_a")})
			return err
		}},
		{"CreateVolume from a snapshot", "FindSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot("s_1")})
			return err
		}},
		{"CreateVolume from a snapshot", "GetSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot("s_1")})
			return err
		}},
		{"CreateVolume from a snapshot", "CreateVolumeFromSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot("s_1")})
			return err
		}},
		{"DeleteVolume", "DeleteVolume", func(cp *ControllerPlugin) error {
			_, err := cp.DeleteVolume(bg, &csi.DeleteVolumeRequest{VolumeId: "v_a"})
			return err
		}},
		{"ControllerPublishVolume", "PublishVolume", func(cp *ControllerPlugin) error {
			_, err := cp.ControllerPublishVolume(bg, pub)
			return err
		}},
		{"ControllerUnpublishVolume", "UnpublishVolume", func(cp *ControllerPlugin) error {
			_, err := cp.ControllerUnpublishVolume(bg, &csi.ControllerUnpublishVolumeRequest{VolumeId: "v_a", NodeId: "node-1"})
			return err
		}},
		{"CreateSnapshot", "FindSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: "new", SourceVolumeId: "v_a"})
			return err
		}},
		{"CreateSnapshot", "CreateSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: "new", SourceVolumeId: "v_a"})
			return err
		}},
		{"CreateSnapshot", "GetSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.CreateSnapshot(bg, &csi.CreateSnapshotRequest{Name: "new", SourceVolumeId: "v_a"})
			return err
		}},
		{"DeleteSnapshot", "FindSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: "s_1"})
			return err
		}},
		{"DeleteSnapshot", "DeleteSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.DeleteSnapshot(bg, &csi.DeleteSnapshotRequest{SnapshotId: "s_1"})
			return err
		}},
		{"ListVolumes", "ListAllVolumes", func(cp *ControllerPlugin) error {
			_, err := cp.ListVolumes(bg, &csi.ListVolumesRequest{})
			return err
		}},
		{"ListSnapshots", "ListAllSnapshots", func(cp *ControllerPlugin) error {
			_, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{})
			return err
		}},
		{"ListSnapshots of a volume", "ListVolumeSnapshots", func(cp *ControllerPlugin) error {
			_, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SourceVolumeId: "v_a"})
			return err
		}},
		{"ListSnapshots by ID", "FindSnapshot", func(cp *ControllerPlugin) error {
			_, err := cp.ListSnapshots(bg, &csi.ListSnapshotsRequest{SnapshotId: "s_1"})
			return err
		}},
		{"ValidateVolumeCapabilities", "GetVolume", func(cp *ControllerPlugin) error {
			_, err := cp.ValidateVolumeCapabilities(bg, &csi.ValidateVolumeCapabilitiesRequest{VolumeId: "v_a", VolumeCapabilities: caps()})
			return err
		}},
		{"GetCapacity", "GetPool", func(cp *ControllerPlugin) error {
			_, err := cp.GetCapacity(bg, &csi.GetCapacityRequest{})
			return err
		}},
	}
	l := log.New()
	l.SetOutput(io.Discard)
	for what, failure := range failures {
		for _, c := range calls {
			d := &failingDriver{fail: c.fail, err: failure}
			cp := &ControllerPlugin{l: l, le: l.WithField("test", t.Name()), d: d, pool: "Pool-0", blockSize: 65536, iqnPrefix: jcom.DefaultIqnPrefix}
			err := c.run(cp)
			if status.Code(err) != codes.Internal || !strings.Contains(status.Convert(err).Message(), failure.Error()) {
				t.Errorf("%s, %s failing with %s: %v, want Internal with its cause", c.call, c.fail, what, err)
			}
		}
	}
}
