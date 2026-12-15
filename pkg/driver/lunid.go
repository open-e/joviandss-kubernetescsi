package driver

import (
	"fmt"
	"regexp"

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

const allowedSymbolsPattern = `^[-\w]+$`

var allowedSymbolsRegexp = regexp.MustCompile(allowedSymbolsPattern)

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

// NewVolumeDescFromCSIID reads the ID of a volume that came in through a
// CSI request. The plugin does not control such an ID: it comes back from
// Kubernetes in every later request, and anyone allowed to create a static
// PersistentVolume can put any string there. So it is checked against the
// rules the appliance has for the name of a zvol or a NAS volume, and an ID
// that breaks them is refused with InvalidArgument before any REST call.
func NewVolumeDescFromCSIID(csiid string) (*VolumeDesc, error) {
	if err := checkApplianceName(csiid); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "Volume ID %q is refused: %s", csiid, err.Error())
	}
	return NewVolumeDescFromVDS(csiid)
}

// The rules for the name of a zvol, a clone, a NAS volume and a NAS clone
// on the appliance. It refuses any other character, and a name of more than
// 132; 131 keeps one character of margin.
const maxApplianceName = 131

var applianceNameRegexp = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// checkApplianceName says why a name cannot be the name of a volume on the
// appliance, and nil for one that can.
func checkApplianceName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("it is empty")
	case len(name) > maxApplianceName:
		return fmt.Errorf("it has %d characters, and a name on the appliance has at most %d", len(name), maxApplianceName)
	case !applianceNameRegexp.MatchString(name):
		return fmt.Errorf("a name on the appliance holds only a-z, A-Z, 0-9, _ and -")
	}
	return nil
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
