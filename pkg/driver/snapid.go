package driver

import (
	"encoding/base64"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

type SnapshotDesc struct {
	ld   LunDesc // volume that this snapshot is made from
	name string  // name given by user
	sds  string  // how snapshot is named inside joviandss
	// This id get formed by combining vds and sds encoded in base64 and separated by underscore
	csiID string // this id provided to kubernetes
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
	// TODO: reconsider using base64
	sd.csiID = fmt.Sprintf("%s_%s",
		sd.sds,
		base64.StdEncoding.EncodeToString([]byte(sd.ld.VDS())))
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

	sd.csiID = fmt.Sprintf("%s_%s",
		sd.sds,
		base64.StdEncoding.EncodeToString([]byte(sd.ld.VDS())))

	return &sd, nil
}

// NewSnapshotDescFromCSIID takes as argument csi snapshot id that is supplied to kubernetes and
// initialize desctiptor with it
func NewSnapshotDescFromCSIID(csiid string) (*SnapshotDesc, error) {
	var sd SnapshotDesc

	sd.csiID = csiid

	csiidl := strings.Split(csiid, "_")
	if len(csiidl) <= 2 {
		return nil, status.Errorf(codes.InvalidArgument, "Snapshot ID %s have bad format", csiid)
		// return nil, jrest.GetError(jrest.RestErrorArgumentIncorrect, fmt.Sprintf("Unable to process snapshot token %s", csiid))
	}

	if vds, err := base64.StdEncoding.DecodeString(csiidl[len(csiidl)-1:][0]); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "Unable to decode volume section of snapshot ID %s have bad format, %s", csiid, err.Error())
	} else {
		if sd.ld, err = NewVolumeDescFromVDS(string(vds)); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "Volume section of snapshot ID %s have bad format, %s", csiid, err.Error())
		}
	}

	sd.sds = strings.Join(csiidl[:len(csiidl)-1], "_")

	sd.parseSDS(sd.sds)
	return &sd, nil
}

func (ps *SnapshotDesc) String() string {
	return ps.CSIID()
}

func (sd *SnapshotDesc) Name() string {
	if len(sd.name) == 0 {
		panic(fmt.Sprintf("Unable to identify snapshot name %+v", sd))
	}
	return sd.name
}

func (sd *SnapshotDesc) SDS() string {
	if len(sd.sds) == 0 {
		panic(fmt.Sprintf("Unable to identify snapshot descriptor string %+v", sd))
	}
	return sd.sds
}

func (sd *SnapshotDesc) CSIID() string {
	if len(sd.csiID) == 0 {
		panic(fmt.Sprintf("Unable to identify snapshot csi id %+v", sd))
	}
	return sd.csiID
}

func (sd *SnapshotDesc) GetVD() LunDesc {
	return sd.ld
}
