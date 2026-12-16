package driver

import (
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

type LunDesc interface {
	Name() string
	VDS() string
	CSIID() string
}

// type SnapshotId struct {
// 	name	string
// 	vds	string
// 	id	string
// }

type VolumeDesc struct {
	name string
	vds  string
}

// NewVolumeDescFromName gives a new volume its name on the appliance. The
// name is also the volume's CSI ID, so it has at most jcom.MaxVolumeName
// characters, the 128 bytes CSI allows for an ID.
func NewVolumeDescFromName(name string) (*VolumeDesc, error) {
	if len(name) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Name missing in request")
	}
	return &VolumeDesc{name: name, vds: jcom.ApplianceName("v", name, jcom.MaxVolumeName)}, nil
}

// func NewVolumeDescFromId(id string) (*VolumeDesc, error) {
//
// 	// Get universal volume ID
// 	var vid VolumeDesc
//
// 	if len(id) != 64 {
// 		return nil, status.Error(codes.InvalidArgument, "Incorrect snapshot ID")
// 	}
// 	vid.name = ""
// 	vid.id = id
// 	vid.vid = "csi_s_" + vid.id
// 	return &vid, nil
// }

func IsVDS(vds string) bool {
	return vds[0] == 'v'
}

// NewVolumeDescFromVDS reads the name of a volume on the appliance: v_, vh_
// or vx_, of at most jcom.MaxReadName characters. A hash form gives no CSI name,
// and Name then returns the name on the appliance.
func NewVolumeDescFromVDS(vds string) (*VolumeDesc, error) {
	name, _, err := jcom.CSINameOf("v", vds)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "Volume name %q is not read: %s", vds, err.Error())
	}
	return &VolumeDesc{name: name, vds: vds}, nil
}

// NewVolumeDescOfName gives the descriptor of a volume named name on the
// appliance, as it is, whoever named it: VDS and CSIID return name. It is
// the volume of a snapshot in a list or a search of the pool, and the
// source volume of ListSnapshots, which may be any volume of the pool.
// Name returns the CSI name when the plugin reads it from name, and name
// otherwise.
func NewVolumeDescOfName(name string) *VolumeDesc {
	vd := VolumeDesc{vds: name}
	if csiName, known, err := jcom.CSINameOf("v", name); err == nil && known {
		vd.name = csiName
	}
	return &vd
}

func (vid *VolumeDesc) Name() string {

	if len(vid.name) == 0 {
		return vid.VDS()
	}
	return vid.name
}

func (vid *VolumeDesc) VDS() string {

	if len(vid.vds) == 0 {
		panic(fmt.Sprintf("Unable to identify volume sid %+v", vid))
	}
	return vid.vds
}

func (vid *VolumeDesc) CSIID() string {

	if len(vid.vds) == 0 {
		panic(fmt.Sprintf("Unable to identify volume sid and give proper CSIID %+v", vid))
	}
	return vid.vds
}
