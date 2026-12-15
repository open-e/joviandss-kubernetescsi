/*
Copyright (c) 2024 Open-E, Inc.
All Rights Reserved.

Licensed under the Apache License, Version 2.0 (the "License"); you may
not use this file except in compliance with the License. You may obtain
a copy of the License at

     http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
License for the specific language governing permissions and limitations
under the License.
*/

package controller

import (
	"crypto/rand"
	"encoding/binary"

	//"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/container-storage-interface/spec/lib/go/csi"

	log "github.com/sirupsen/logrus"
	"golang.org/x/net/context"

	// "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	// "google.golang.org/protobuf/ptypes/timestamp"
	"google.golang.org/protobuf/types/known/wrapperspb"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	// "joviandss-kubernetescsi/pkg/driver"
	jdrvr "github.com/open-e/joviandss-kubernetescsi/pkg/driver"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
	// jtypes "joviandss-kubernetescsi/pkg/types"
)

const (
	kib int64 = 1024
	mib int64 = kib * 1024
)

const (
	minSupportedVolumeSize = 16 * mib
)

var supportedControllerCapabilities = []csi.ControllerServiceCapability_RPC_Type{
	csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME,
	csi.ControllerServiceCapability_RPC_CLONE_VOLUME,
	csi.ControllerServiceCapability_RPC_LIST_VOLUMES,
	csi.ControllerServiceCapability_RPC_PUBLISH_UNPUBLISH_VOLUME,
	csi.ControllerServiceCapability_RPC_CREATE_DELETE_SNAPSHOT,
	csi.ControllerServiceCapability_RPC_LIST_SNAPSHOTS,
	csi.ControllerServiceCapability_RPC_GET_CAPACITY,

	// TODO:
	// csi.ControllerServiceCapability_RPC_PUBLISH_READONLY,
}

// defaultVolumeCapability is checked in place of a capability with neither
// an access type nor an access mode, and of a request without capabilities,
// in ValidateVolumeCapabilities (question 31).
var defaultVolumeCapability = &csi.VolumeCapability{
	AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
	AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
}

// ControllerPlugin provides CSI controller plugin interface
type ControllerPlugin struct {
	l                *log.Logger
	le               *log.Entry
	iqnPrefix        string
	volumesAccess    sync.Mutex
	volumesInProcess map[string]bool

	pool string
	d    jdrvr.CSIDriver

	iscsiEndpointCfg jcom.ISCSIEndpointCfg
	nfsEndpointCfg   jcom.NFSEndpointCfg

	// TODO: add iscsi endpoint
	// iscsiEndpoint    []*rest.StorageInterface
}

// The rule for the name of an iSCSI target: lower case only, which the
// appliance does not require but the plugin keeps to, and 220 characters at
// most, the longest name seen accepted.
const maxTargetName = 220

// maxPoolName is the longest name of the pool that the plugin takes.
const maxPoolName = 12

var targetNameRegexp = regexp.MustCompile(`^[a-z0-9]([a-z0-9.:-]*[a-z0-9])?$`)

// checkIQNPrefix checks the iscsi.iqn setting once, at setup. The plugin
// builds the name of a target as <prefix>:<hash>, where the hash is 64
// lower-case hex digits, so the setting decides whether the name meets the
// rule for target names.
func checkIQNPrefix(prefix string) error {
	if !targetNameRegexp.MatchString(prefix) {
		return status.Errorf(codes.InvalidArgument,
			"iscsi.iqn: %q is refused: the prefix of a target name holds only a-z, 0-9, '.', ':' and '-', and starts and ends with a letter or a digit", prefix)
	}
	if len(prefix)+1+64 > maxTargetName {
		return status.Errorf(codes.InvalidArgument,
			"iscsi.iqn: %q is refused: with ':' and the 64 characters of the hash a target name would have %d characters, and it has at most %d",
			prefix, len(prefix)+1+64, maxTargetName)
	}
	return nil
}

// SetupControllerPlugin set controller plugin struct with proper values
func SetupControllerPlugin(cp *ControllerPlugin, cfg *jcom.JovianDSSCfg) (err error) {
	// var vol csi_rest.Volume = csi_rest.Volume{Name: "test-1", Size: "1G"}
	var e error
	if cp.l, e = jcom.GetLogger(cfg.LLevel, cfg.LDest); e != nil {
		fmt.Fprintln(os.Stderr, "Unable to init loging because:", e)
		os.Exit(1)
	}
	cp.le = cp.l.WithFields(log.Fields{"section": "controller", "traceId": "setup"})

	// cp.le.Debugf("CFG %+v", cfg)
	// cp.le.Debugf("CFG nfs %+v", cfg.NFSEndpointCfg)
	// cp.le.Debugf("PluginProtocolCompileString %+v", jcom.PluginProtocolCompileString)
	// cp.le.Debugf("PluginProtocolCS %+v", jcom.StorageAccessProtocolType(jcom.PluginProtocolCompileString))
	// cp.le.Debugf("PluginProtocol %+v", jcom.PluginProtocol)

	if jcom.PluginProtocol == jcom.ISCSI {
		if cfg.ISCSIEndpointCfg != nil {
			// TODO: check what ip address nfs plugin takes
			cp.le.Debug("Setting driver iSCSI")
			if cp.d, err = jdrvr.NewJovianDSSCSIISCSiDriver(&cfg.RestEndpointCfg, cp.le); err != nil {
				return err
			}

			cp.iscsiEndpointCfg = *cfg.ISCSIEndpointCfg

			if len(cfg.ISCSIEndpointCfg.Iqn) == 0 {
				cfg.ISCSIEndpointCfg.Iqn = "iqn.csi.2019-04"
			}
			if err = checkIQNPrefix(cfg.ISCSIEndpointCfg.Iqn); err != nil {
				return err
			}
			cp.iqnPrefix = cfg.ISCSIEndpointCfg.Iqn
		} else {
			// without it there is no driver, and the first call that needs
			// one would crash the controller
			return status.Errorf(codes.InvalidArgument, "iscsi: the configuration has no iscsi section, and the iSCSI build needs one")
		}
	} else if jcom.PluginProtocol == jcom.NFS {
		cp.le.Debug("Plugin protocol NFS")
		if cfg.NFSEndpointCfg != nil {
			// TODO: check what ip address nfs plugin takes

			cp.nfsEndpointCfg = *cfg.NFSEndpointCfg
			cp.le.Debug("Setting driver NFS")
			if cp.d, err = jdrvr.NewJovianDSSCSINFSDriver(&cfg.RestEndpointCfg, cp.le); err != nil {
				return err
			}
		} else {
			return status.Errorf(codes.InvalidArgument, "Unable to identify NFS config section")
		}
	} else {
		cp.le.Warn("Unable to settup driver")

		err = status.Errorf(codes.InvalidArgument, "Unable to identify driver type")
		return err
	}

	// The pool's name is part of a snapshot's full name on JovianDSS,
	// <pool>/<volume>@<snapshot>, of at most 255 characters: with a volume
	// name of 128 and a snapshot name of 113, 12 are left for the pool.
	if len(cfg.Pool) > maxPoolName {
		return status.Errorf(codes.InvalidArgument,
			"pool: %q is refused: it has %d characters, and the name of a pool has at most %d",
			cfg.Pool, len(cfg.Pool), maxPoolName)
	}
	cp.pool = cfg.Pool

	return nil
}

func (cp *ControllerPlugin) lockVolume(vID string) error {
	var err error
	err = nil
	msg := fmt.Sprintf("Volume %s is busy", vID)
	errFail := status.Error(codes.Aborted, msg)

	cp.volumesAccess.Lock()
	if cp.volumesInProcess[vID] == false {
		cp.volumesInProcess[vID] = true
	} else {
		err = errFail
	}
	cp.volumesAccess.Unlock()

	return err
}

func (cp *ControllerPlugin) unlockVolume(vID string) error {
	var err error
	err = nil
	msg := fmt.Sprintf("Volume %s is not locked", vID)
	errFail := status.Error(codes.FailedPrecondition, msg)

	cp.volumesAccess.Lock()
	if cp.volumesInProcess[vID] == true {
		delete(cp.volumesInProcess, vID)
	} else {
		err = errFail
	}
	cp.volumesAccess.Unlock()

	return err
}

func (cp *ControllerPlugin) getRandomName(l int) (s string) {
	var v int64
	out := make([]byte, l)
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ01234567"

	for i := 0; i < l; i++ {
		err := binary.Read(rand.Reader, binary.BigEndian, &v)
		if err != nil {
			cp.l.Fatal(err)
		}
		out[i] = chars[v&31]
	}
	return string(out[:])
}

func (cp *ControllerPlugin) getRandomPassword(l int) (s string) {
	var v int64
	out := make([]byte, l)
	const chars = "abcdefghijklmnopqrstuvwxyz" +
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@"

	for i := 0; i < l; i++ {
		err := binary.Read(rand.Reader, binary.BigEndian, &v)
		if err != nil {
			cp.l.Fatal(err)
		}
		out[i] = chars[v&63]
	}
	return string(out[:])
}

// func (cp *ControllerPlugin) getVolume(ctx context.Context, vID string) (*jrest.ResourceVolume, error) {
// 	// return nil, nil
// 	l := cp.l.WithField("traceId", ctx.Value("traceId"))
// 	// Value("traceId").(string))
//
// 	l.Debugf("context %+v", ctx)
// 	l.Debugf("Get volume with id: %s", vID)
// 	var err error
//
// 	//////////////////////////////////////////////////////////////////////////////
// 	/// Checks
//
// 	if len(vID) == 0 {
// 		msg := "Volume name missing in request"
// 		l.Warn(msg)
// 		return nil, status.Error(codes.InvalidArgument, msg)
// 	}
//
// 	//////////////////////////////////////////////////////////////////////////////
//
// 	v, rErr := cp.re.GetVolume(ctx, cp.pool, vID) // v for Volume
//
// 	l.Debugf("%+v\n", v)
// 	l.Debugf("%+v\n", rErr)
// 	l.Debugf("%+v\n", rErr.GetCode())
// 	if rErr != nil {
// 		switch rErr.GetCode() {
// 		case jrest.RestErrorRequestMalfunction:
// 			// TODO: correctly process error messages
// 			err = status.Error(codes.NotFound, rErr.Error())
// 		case jrest.RestErrorRPM:
// 			err = status.Error(codes.Internal, rErr.Error())
// 		case jrest.RestErrorResourceDNE:
// 			err = status.Error(codes.NotFound, rErr.Error())
// 		default:
// 			err = status.Error(codes.Internal, rErr.Error())
// 		}
// 		return nil, err
// 	}
// 	return v, nil
// }

// idRefused answers InvalidArgument to an ID that is missing, or whose
// prefix the plugin reads and whose rest does not fit that prefix or that
// has more than 128 bytes. It is nil for any other ID: each call answers an
// ID the plugin cannot have made in its own way.
func idRefused(what, id string, st jcom.IDState) error {
	switch st {
	case jcom.IDMissing:
		return status.Errorf(codes.InvalidArgument, "%s missing in request", what)
	case jcom.IDBadForm:
		return status.Errorf(codes.InvalidArgument, "%s %q does not fit the form of its prefix, or has more than 128 bytes", what, id)
	}
	return nil
}

// sourceIDRefused reads the ID of a new volume's source, before any request
// goes to the appliance. A source that the plugin cannot have made does not
// exist: NotFound.
func sourceIDRefused(src *csi.VolumeContentSource) error {
	var what, id string
	var st jcom.IDState
	if s := src.GetSnapshot(); s != nil {
		what, id = "Source snapshot ID", s.GetSnapshotId()
		_, st = jdrvr.NewSnapshotDescFromCSIID(id)
	} else if v := src.GetVolume(); v != nil {
		what, id = "Source volume ID", v.GetVolumeId()
		_, st = jdrvr.NewVolumeDescFromCSIID(id)
	} else {
		return nil
	}
	if st == jcom.IDNotOurs {
		return status.Errorf(codes.NotFound, "%s %q not found: the plugin gives no such ID", what, id)
	}
	return idRefused(what, id, st)
}

func (cp *ControllerPlugin) createNewVolume(ctx context.Context, nvd *jdrvr.VolumeDesc, capr *csi.CapacityRange, vSource *csi.VolumeContentSource) (volumeSize int64, csierr error) {
	l := jcom.LFC(ctx)
	l = l.WithFields(log.Fields{
		"func":    "createNewVolume",
		"section": "controller",
	})

	var err jrest.RestError = nil
	if vSource != nil {
		l.Debugf("Creating volume from source %+v", vSource)
		if srcSnapshot := vSource.GetSnapshot(); srcSnapshot != nil {
			// Snapshot
			sourceSnapshotID := srcSnapshot.GetSnapshotId()
			sd, st := jdrvr.NewSnapshotDescFromCSIID(sourceSnapshotID)
			if st == jcom.IDOK {
				// the ID names no volume: the search of the pool finds it.
				// The pool's list shows a new snapshot a moment after its
				// create, so a search that finds nothing is sent again.
				fsd, ferr := cp.snapshotByID(ctx, sd.SDS(), jdrvr.SnapshotTries)
				if ferr != nil {
					return 0, ferr
				}
				if fsd == nil {
					return 0, status.Errorf(codes.NotFound, "Snapshot %s not found", sourceSnapshotID)
				}
				sd = fsd
				l.Debugf("Creating volume %s from snapshot %s", nvd.Name(), sd.Name())
				err = cp.d.CreateVolumeFromSnapshot(ctx, cp.pool, sd, nvd)
			} else {
				return 0, status.Error(codes.InvalidArgument, fmt.Sprintf("Unable to identify snapshot source %s", sourceSnapshotID))
			}

		} else if srcVolume := vSource.GetVolume(); srcVolume != nil {
			// Volume
			sourceVolumeID := srcVolume.GetVolumeId()
			// Check if volume exists
			vd, st := jdrvr.NewVolumeDescFromCSIID(sourceVolumeID)
			if st == jcom.IDOK {
				l.Debugf("Creating volume %s from volume %s", nvd.Name(), vd.Name())
				err = cp.d.CreateVolumeFromVolume(ctx, cp.pool, vd, nvd)
			} else {
				return 0, status.Error(codes.InvalidArgument, fmt.Sprintf("Unable to identify volume source %s", sourceVolumeID))
			}

		} else {
			return 0, status.Errorf(codes.Unimplemented, "Unable to create volume from other sources")
		}
	} else {
		l.Debugf("required bytes %d, limit bytes %d", capr.GetRequiredBytes(), capr.GetLimitBytes())

		if capr.GetLimitBytes() == capr.GetRequiredBytes() {
			volumeSize = capr.GetLimitBytes()
		} else if capr.GetRequiredBytes() < minSupportedVolumeSize {
			volumeSize = minSupportedVolumeSize
		} else {
			volumeSize = capr.GetRequiredBytes()
		}

		err = cp.d.CreateVolume(ctx, cp.pool, nvd, capr.GetRequiredBytes(), capr.GetLimitBytes())
	}

	switch jrest.ErrCode(err) {
	case jrest.RestErrorResourceBusy:
		return 0, status.Error(codes.FailedPrecondition, err.Error())
	case jrest.RestErrorResourceDNE:
		return 0, status.Error(codes.NotFound, err.Error())
	case jrest.RestErrorResourceExists:
		l.Warn("Specified volume already exists.")
		return 0, status.Error(codes.AlreadyExists, err.Error())
	case jrest.RestErrorOutOfSpace:
		emsg := fmt.Sprintf("Unable to create volume %s, storage out of space", nvd.Name())
		l.Warn(emsg)
		return 0, status.Error(codes.ResourceExhausted, emsg)
	case jrest.RestErrorOk:
		l.Debugf("Volume %s created", nvd.Name())
		return volumeSize, nil
	default:
		return 0, status.Error(codes.Internal, err.Error())
	}
}

// snapshotByID finds the snapshot whose ID is id in the pool, with up to
// tries searches 1 s apart (jdrvr.SnapshotByID), and gives it the names of
// the entry it found: its own and its volume's. It returns nil and no error
// when no snapshot of that exact name is on a volume of the build's kind
// whose name is a volume ID.
func (cp *ControllerPlugin) snapshotByID(ctx context.Context, id string, tries int) (*jdrvr.SnapshotDesc, error) {
	snap, found, rErr := jdrvr.SnapshotByID(ctx, cp.d, cp.pool, id, tries)
	if rErr != nil {
		return nil, status.Errorf(codes.Internal, "Unable to look for snapshot %s: %s", id, rErr.Error())
	}
	if !found {
		return nil, nil
	}
	return jdrvr.NewSnapshotDescOfNames(snap.Parent.Name, snap.Name), nil
}

// VolumeComply checks if volume with specified properties exists
//
// if volume with same name exists yet does not fall into requirments it fails with ALLREADY_EXISTS
// if volume does not exists it fails with NOT_FOUND
// if the volume cannot be read for any other reason it fails with INTERNAL
// if volume do exists and fit requirmnets it will return csi volume struct and nil as error
func (cp *ControllerPlugin) VolumeComply(ctx context.Context, vd *jdrvr.VolumeDesc, caprage *csi.CapacityRange, source *csi.VolumeContentSource) (*int64, error) {
	l := jcom.LFC(ctx)
	l = l.WithFields(log.Fields{
		"func":    "VolumeComply",
		"section": "controller",
	})

	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("Checking if volume %s exists and comply with requirments %+v %+v", vd.Name(), caprage, source)

	vdata, jerr := cp.d.GetVolume(ctx, cp.pool, vd)

	if jerr != nil {
		if jerr.GetCode() == jrest.RestErrorResourceDNE {
			return nil, status.Error(codes.NotFound, jerr.Error())
		}
		// Any other failure says nothing about the volume, and gives none to
		// read: an appliance that cannot be reached, a certificate that does
		// not verify, a failed login.
		return nil, status.Error(codes.Internal, jerr.Error())
	}
	if vdata == nil {
		return nil, status.Errorf(codes.Internal, "No data of volume %s", vd.Name())
	}

	s := vdata.GetSize()

	if caprage != nil {
		if minSize := caprage.GetRequiredBytes(); minSize > 0 && minSize > vdata.GetSize() {
			return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s have size %d that is less then minimal requested limit %d", vd.Name(), caprage.GetRequiredBytes(), minSize)
		}

		if maxSize := caprage.GetLimitBytes(); maxSize > 0 && maxSize < vdata.GetSize() {
			return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s have size %d that is more then upper limit %d", vd.Name(), caprage.GetRequiredBytes(), maxSize)
		}
	}

	if source != nil {

		if sv := source.GetVolume(); sv != nil {
			if ov := vdata.OriginVolume(); ov != sv.GetVolumeId() {
				if len(ov) == 0 && len(sv.GetVolumeId()) > 0 {
					return nil, status.Errorf(codes.AlreadyExists, "Volume with name %s exists and it is not derived from any volume", vd.Name())
				}
				return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s is derived from volume %s that is different from requested volume %s", vd.Name(), vdata.OriginVolume(), sv.GetVolumeId())
			}
		}

		if sv := source.GetSnapshot(); sv != nil {
			if vol, err := jdrvr.NewVolumeDescFromVDS(vdata.OriginVolume()); err != nil {
				return nil, status.Errorf(codes.AlreadyExists, "Volume %s exists, but driver is not able to identify correctly its origin %s", vd.Name(), vdata.OriginVolume())
			} else {
				if snap, err := jdrvr.NewSnapshotDescFromSDS(vol, vdata.OriginSnapshot()); err != nil {
					return nil, status.Errorf(codes.AlreadyExists, "Volume %s exists, but driver is not able to identify correctly its origin snapshot %s", vd.Name(), vdata.OriginSnapshot())
				} else {
					if snap.CSIID() != sv.GetSnapshotId() {
						return nil, status.Errorf(codes.AlreadyExists, "Existing volume %s is derived from snapshot %s, not from requested one %s", vd.Name(), snap.CSIID(), sv.GetSnapshotId())
					}
				}
			}
		}
	}

	l.Debugf("Volume %s check done, volume comply", vd.Name())

	return &s, status.Errorf(codes.OK, "")
}

// CreateVolume create volume with properties
func (cp *ControllerPlugin) CreateVolume(ctx context.Context, req *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "CreateVolume",
		"func":    "CreateVolume",
		"section": "controller",
	})
	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("Receiver create volume request with context %+v", ctx)
	var err error
	out := csi.CreateVolumeResponse{
		Volume: &csi.Volume{
			CapacityBytes: req.GetCapacityRange().GetRequiredBytes(),
			VolumeContext: req.GetParameters(),
		},
	}

	///////////////////////////////////////////////////////////////////////
	/// Check capability
	if false == cp.capSupported(csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME) {
		err = status.Errorf(codes.Internal, "Capability is not supported.")
		return nil, err
	}
	// vName := req.GetName()
	var nvid *jdrvr.VolumeDesc
	if nvid, err = jdrvr.NewVolumeDescFromName(req.GetName()); err != nil {
		return nil, err
	}

	caps := req.GetVolumeCapabilities()
	if len(caps) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Volume Capabilities missing in request")
	}
	for i, c := range caps {
		if jcom.NoAccessType(c) {
			return nil, status.Errorf(codes.InvalidArgument, "Volume capability %d has no access type: one of mount and block is required", i)
		}
	}
	// The capabilities are checked against the build's list before the
	// volume is looked for: a list that the build does not support makes
	// no volume and no clone (question 150).
	if reason := jcom.UnsupportedCapabilities(caps); reason != "" {
		return nil, status.Errorf(codes.InvalidArgument, "Volume capabilities are not supported: %s", reason)
	}
	if err = sourceIDRefused(req.GetVolumeContentSource()); err != nil {
		return nil, err
	}

	// volumeSize := req.GetCapacityRange().GetRequiredBytes()
	maxVSize := req.GetCapacityRange().GetLimitBytes()

	if maxVSize > 0 {
		if maxVSize < minSupportedVolumeSize {
			return nil, status.Error(codes.OutOfRange, fmt.Sprintf("Volume size must be at least %d bytes", minSupportedVolumeSize))
		}
	}

	l.Debugf("Create volume capability check done")

	// Check if volume exists and comply with requirments
	vsize, err := cp.VolumeComply(ctx, nvid, req.GetCapacityRange(), req.GetVolumeContentSource())
	switch status.Code(err) {
	case codes.AlreadyExists:
		return nil, err
	case codes.OK:
		l.Debugf("Volume %s already exist and comply with requirmnets", nvid.Name())
		out.Volume.VolumeId = nvid.VDS()
		out.Volume.CapacityBytes = *vsize
		return &out, nil
	case codes.NotFound:
		l.Debugf("Volume %s do not exists, creating", nvid.Name())
	default:
		return nil, status.Error(codes.Unknown, fmt.Sprintf("Unable to identify if volume exists or not: %s", err.Error()))
	}

	if vSize, err := cp.createNewVolume(ctx, nvid, req.GetCapacityRange(), req.GetVolumeContentSource()); err != nil {
		return nil, err
	} else {
		out.Volume.VolumeId = nvid.VDS()
		out.Volume.CapacityBytes = vSize
	}

	return &out, nil
}

// DeleteVolume deletes volume or hides it for later deletion
func (cp *ControllerPlugin) DeleteVolume(ctx context.Context, req *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "DeleteVolume",
		"func":    "DeleteVolume",
		"section": "controller",
	})
	ctx = jcom.WithLogger(ctx, l)

	// Check arguments
	if len(req.GetVolumeId()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Volume ID missing in request")
	}
	if false == cp.capSupported(csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME) {
		err := status.Errorf(codes.Internal, "Capability is not supported.")
		return nil, err
	}

	if vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId()); st == jcom.IDOK {

		l.Debugf("Deleting volume %s", vd.Name())

		// Try to delete without recursiuon
		if err := cp.d.DeleteVolume(ctx, cp.pool, vd); err == nil {
			return &csi.DeleteVolumeResponse{}, nil
		} else {
			switch err.GetCode() {
			case jrest.RestErrorResourceBusy:
				return nil, status.Error(codes.FailedPrecondition, err.Error())
			case jrest.RestErrorResourceDNE:
				l.Warnf("Volume %s was deleted before", vd)
				return &csi.DeleteVolumeResponse{}, nil
			default:
				return nil, status.Error(codes.Internal, err.Error())
			}
		}
	} else if st == jcom.IDNotOurs {
		// no volume has an ID the plugin cannot have made
		l.Warnf("Volume ID %q is not one the plugin makes: no such volume exists", req.GetVolumeId())
		return &csi.DeleteVolumeResponse{}, nil
	} else {
		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
	}
}

// ListVolumes return the list of volumes
func (cp *ControllerPlugin) ListVolumes(ctx context.Context, req *csi.ListVolumesRequest) (*csi.ListVolumesResponse, error) {
	var rErr jrest.RestError
	var token *jdrvr.CSIListingToken
	var resp csi.ListVolumesResponse

	l := cp.l.WithFields(log.Fields{
		"request": "ListVolumes",
		"func":    "ListVolumes",
		"section": "controller",
	})

	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("ListVolumes: max entries %d, starting token %q", req.GetMaxEntries(), req.GetStartingToken())

	maxEnt := int64(req.GetMaxEntries())
	startingToken := req.GetStartingToken()

	if maxEnt < 0 {
		return nil, status.Errorf(codes.InvalidArgument, "Number of Entries must not be negative.")
	}

	// A token that does not parse, has another version or was issued for
	// another list is answered Aborted, as CSI prescribes.
	token, rErr = jdrvr.NewCSIListingTokenFromTokenString(startingToken, jdrvr.VolumesList())
	if rErr != nil {
		return nil, status.Errorf(codes.Aborted, "Unable to operate with token %s Err: %s", startingToken, rErr.Error())
	}

	if volList, ts, rErr := cp.d.ListAllVolumes(ctx, cp.pool, int(maxEnt), token); rErr != nil {
		l.Debugf("Unable to comlete listing %s", rErr.Error())
		return nil, status.Errorf(codes.Internal, "Unable to complete listing request: %s", rErr.Error())
	} else {
		if ts != nil {
			resp.NextToken = ts.Token()
		}

		if err := completeListResponseFromVolume(ctx, &resp, volList); err != nil {
			return nil, err
		} else {
			return &resp, nil
		}
	}
}

// CreateSnapshot creates snapshot
func (cp *ControllerPlugin) CreateSnapshot(ctx context.Context, req *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "CreateSnapshot",
		"func":    "CreateSnapshot",
	})

	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("CreateSnapshot: name %s, source volume %s", req.GetName(), req.GetSourceVolumeId())
	var err error

	//////////////////////////////////////////////////////////////////////////////
	/// Checks

	if false == cp.capSupported(csi.ControllerServiceCapability_RPC_CREATE_DELETE_SNAPSHOT) {
		err = status.Errorf(codes.Internal, "Capability is not supported.")
		return nil, err
	}

	//////////////////////////////////////////////////////////////////////////////

	// CreateSnapshot answers InvalidArgument to a source ID it does not
	// read, one the plugin cannot have made as well
	vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetSourceVolumeId())
	if st == jcom.IDNotOurs {
		return nil, status.Errorf(codes.InvalidArgument, "Source volume ID %q is not one the plugin makes", req.GetSourceVolumeId())
	} else if st != jcom.IDOK {
		return nil, idRefused("Source volume ID", req.GetSourceVolumeId(), st)
	}
	if len(req.GetName()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "Snapshot name missing in request")
	}

	sd := jdrvr.NewSnapshotDescFromName(vd, req.GetName())

	// JovianDSS keeps a snapshot's name within its volume, and the ID of a
	// snapshot is its name alone: the name is looked for in the whole pool,
	// on any volume of the build's kind, whoever named it. One search, with
	// the test of SnapshotByID: every new name misses there.
	taken, found, rErr := jdrvr.SnapshotByID(ctx, cp.d, cp.pool, sd.SDS(), 1)
	switch {
	case rErr != nil:
		return nil, status.Errorf(codes.Internal, "Unable to look for snapshot %s in pool %s: %s", sd.SDS(), cp.pool, rErr.Error())
	case found && taken.Parent.Name != vd.VDS():
		return nil, status.Errorf(codes.AlreadyExists, "Snapshot name %s is taken by a snapshot of volume %s", req.GetName(), taken.Parent.Name)
	case found:
		// the source volume has it: the answer is that snapshot
	default:
		rErr = cp.d.CreateSnapshot(ctx, cp.pool, vd, sd)
	}

	switch jrest.ErrCode(rErr) {
	case jrest.RestErrorResourceBusy:
		return nil, status.Error(codes.Aborted, rErr.Error())
	case jrest.RestErrorResourceDNE:
		return nil, status.Error(codes.FailedPrecondition, rErr.Error())
	case jrest.RestErrorResourceExists:
		l.Warn("Specified snapshot already exists.")
	case jrest.RestErrorOutOfSpace:
		emsg := fmt.Sprintf("Unable to create snapshot %s for volume %s, storage out of space", sd.Name(), vd.Name())
		l.Warn(emsg)
		return nil, status.Error(codes.ResourceExhausted, emsg)
	case jrest.RestErrorOk:
		l.Debugf("Snapshot %s is on volume %s", sd.Name(), vd.Name())
	default:
		return nil, status.Error(codes.Internal, rErr.Error())
	}

	// The snapshot is read at its own path. While the path answers that it
	// does not exist, it is read again, SnapshotTries in all, SnapshotPause
	// apart, within the time of the call (question 135).
	var snap *jdrvr.GeneralSnapshot
	for try := 1; ; try++ {
		snap, rErr = cp.d.GetSnapshot(ctx, cp.pool, vd, sd)
		if jrest.ErrCode(rErr) != jrest.RestErrorResourceDNE || try >= jdrvr.SnapshotTries {
			break
		}
		if rErr = jdrvr.SleepWithin(ctx, jdrvr.SnapshotPause); rErr != nil {
			break
		}
	}

	switch jrest.ErrCode(rErr) {
	case jrest.RestErrorResourceBusy:
		return nil, status.Error(codes.Aborted, rErr.Error())
	case jrest.RestErrorResourceDNE:
		return nil, status.Error(codes.FailedPrecondition, rErr.Error())
	case jrest.RestErrorOk:
		l.Debugf("Got snapshot %s info %+v", sd.Name(), *snap)
	default:
		return nil, status.Error(codes.Internal, rErr.Error())
	}
	creationTime := &timestamppb.Timestamp{
		Seconds: snap.Creation.Unix(),
	}

	rsp := csi.CreateSnapshotResponse{
		Snapshot: &csi.Snapshot{
			SnapshotId:     sd.CSIID(),
			SourceVolumeId: vd.CSIID(),
			CreationTime:   creationTime,
			ReadyToUse:     true,
			SizeBytes:      snap.VolSize,
		},
	}
	return &rsp, nil
}

// DeleteSnapshot deletes snapshot
func (cp *ControllerPlugin) DeleteSnapshot(ctx context.Context, req *csi.DeleteSnapshotRequest) (*csi.DeleteSnapshotResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "DeleteSnapshot",
		"func":    "DeleteSnapshot",
	})

	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("DeleteSnapshot: snapshot %s", req.GetSnapshotId())
	var err error

	//////////////////////////////////////////////////////////////////////////////
	/// Checks
	if false == cp.capSupported(csi.ControllerServiceCapability_RPC_CREATE_DELETE_SNAPSHOT) {
		err = status.Errorf(codes.Internal, "Capability is not supported.")
		return nil, err
	}
	//////////////////////////////////////////////////////////////////////////////

	sd, st := jdrvr.NewSnapshotDescFromCSIID(req.GetSnapshotId())
	if st == jcom.IDNotOurs {
		// no snapshot has an ID the plugin cannot have given: a name that
		// JovianDSS does not take for a snapshot
		l.Warnf("Snapshot ID %q is not one the plugin gives: no such snapshot exists", req.GetSnapshotId())
		return &csi.DeleteSnapshotResponse{}, nil
	} else if st != jcom.IDOK {
		return nil, idRefused("Snapshot ID", req.GetSnapshotId(), st)
	}

	// the ID names no volume: the search of the pool finds it. One search:
	// one that finds nothing means that the snapshot is deleted.
	if sd, err = cp.snapshotByID(ctx, sd.SDS(), 1); err != nil {
		return nil, err
	} else if sd == nil {
		l.Debugf("Snapshot %s is not in pool %s", req.GetSnapshotId(), cp.pool)
		return &csi.DeleteSnapshotResponse{}, nil
	}
	if !jdrvr.DeletableSnapshot(sd.SDS()) {
		return nil, status.Errorf(codes.FailedPrecondition,
			"Snapshot %s of volume %s is not deleted: the NFS build deletes only the snapshots it named", sd.SDS(), sd.GetVD().VDS())
	}

	ld := sd.GetVD()

	rErr := cp.d.DeleteSnapshot(ctx, cp.pool, ld, sd)

	switch jrest.ErrCode(rErr) {
	case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusySnapshotHasClones:
		return nil, status.Error(codes.FailedPrecondition, rErr.Error())
	case jrest.RestErrorResourceDNE:
		l.Warnf("Snapshot %s do not exists", sd.Name())
	case jrest.RestErrorOk:
		l.Debugf("Snapshot %s deleted successfully ", sd.Name())
	default:
		return nil, status.Error(codes.Internal, rErr.Error())
	}

	return &csi.DeleteSnapshotResponse{}, nil
}

// noSnapshotsForID answers ListSnapshots for an ID it does not read: an
// empty list for an ID the plugin cannot have made, which no snapshot and
// no volume has, and InvalidArgument for any other.
func noSnapshotsForID(resp *csi.ListSnapshotsResponse, what, id string, st jcom.IDState) (*csi.ListSnapshotsResponse, error) {
	if st == jcom.IDNotOurs {
		return resp, nil
	}
	return nil, idRefused(what, id, st)
}

// ListSnapshots return the list of valid snapshots
func (cp *ControllerPlugin) ListSnapshots(ctx context.Context, req *csi.ListSnapshotsRequest) (rsp *csi.ListSnapshotsResponse, err error) {
	var rErr jrest.RestError
	var token *jdrvr.CSIListingToken
	var resp csi.ListSnapshotsResponse

	l := cp.l.WithFields(log.Fields{
		"request": "ListSnapshtos",
		"func":    "ListSnapshots",
	})
	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("ListSnapshots: source volume %s, snapshot %s, max entries %d, starting token %q", req.GetSourceVolumeId(), req.GetSnapshotId(), req.GetMaxEntries(), req.GetStartingToken())

	maxEnt := int64(req.GetMaxEntries())
	sourceVolumeId := req.GetSourceVolumeId()
	snapshotId := req.GetSnapshotId()
	startingToken := req.GetStartingToken()

	if maxEnt < 0 {
		return nil, status.Errorf(codes.InvalidArgument, "Number of Entries must not be negative.")
	}

	if len(sourceVolumeId) > 0 && len(snapshotId) == 0 {
		l.Debugf("for volume %s", sourceVolumeId)
		// the source volume ID is the exact name of any volume of the pool,
		// whoever named it; one that no volume can have names none
		if !jcom.ReadSourceVolumeID(sourceVolumeId) {
			l.Debugf("Source volume ID %q is no name of a volume: no snapshots", sourceVolumeId)
			return &resp, nil
		} else {
			vd := jdrvr.NewVolumeDescOfName(sourceVolumeId)
			// the token of the list of this volume's snapshots, and of no other
			token, rErr = jdrvr.NewCSIListingTokenFromTokenString(startingToken, jdrvr.VolumeSnapshotsList(vd.VDS()))
			if rErr != nil {
				return nil, status.Errorf(codes.Aborted, "Unable to operate with token %s Err: %s", startingToken, rErr.Error())
			}
			if snapList, ts, rErr := cp.d.ListVolumeSnapshots(ctx, cp.pool, vd, int(maxEnt), token); rErr != nil {
				if jrest.ErrCode(rErr) == jrest.RestErrorResourceDNE {
					// CSI: a source volume that does not exist is an empty
					// list, not an error.
					l.Debugf("Volume %s does not exist, it has no snapshots: %s", vd.Name(), rErr.Error())
					return &resp, nil
				}
				return nil, status.Errorf(codes.Internal, "Unable to complete listing request: %s", rErr.Error())
			} else {
				if ts != nil {
					resp.NextToken = ts.Token()
				}

				if err = completeListResponseFromVolumeSnapshots(ctx, &resp, snapList, vd); err != nil {
					return nil, err
				} else {
					return &resp, nil
				}
			}
		}
	} else if len(snapshotId) > 0 {
		// A request with a snapshot ID reads no starting token: no CO sends
		// both.
		l.Debugf("get snapshot %s", snapshotId)
		sd, st := jdrvr.NewSnapshotDescFromCSIID(snapshotId)
		if st != jcom.IDOK {
			return noSnapshotsForID(&resp, "Snapshot ID", snapshotId, st)
		}
		// the source volume ID is read before the search: one that no
		// volume can have names none, and no request is sent for it
		if len(sourceVolumeId) > 0 && !jcom.ReadSourceVolumeID(sourceVolumeId) {
			l.Debugf("Source volume ID %q is no name of a volume: no snapshots", sourceVolumeId)
			return &resp, nil
		}
		// The search of the pool gives the snapshot and the volume it belongs
		// to. One search: one that finds nothing means that there is no
		// snapshot (question 145).
		snap, found, rErr := jdrvr.SnapshotByID(ctx, cp.d, cp.pool, sd.SDS(), 1)
		if rErr != nil {
			return nil, status.Errorf(codes.Internal, "Unable to complete listing request: %s", rErr.Error())
		}
		// A snapshot that does not exist, or one of another volume than the
		// source volume the request names: no snapshot passes both filters.
		// The source volume ID is compared with the exact name of the
		// entry's volume (question 142).
		if !found || (len(sourceVolumeId) > 0 && sourceVolumeId != snap.Parent.Name) {
			return &resp, nil
		}
		// An entry that the lists leave out is left out here as well: a
		// volume's name that is no ID, a name that ends in a space
		// (questions 140 and 142).
		if !jcom.SnapshotListed(snap.Parent.Name, snap.Name) {
			l.Debugf("Snapshot %q of volume %q is not listed: no snapshots", snap.Name, snap.Parent.Name)
			return &resp, nil
		}
		// both IDs are the names of the entry
		sd = jdrvr.NewSnapshotDescOfNames(snap.Parent.Name, snap.Name)
		resp.Entries = append(resp.Entries, &csi.ListSnapshotsResponse_Entry{
			Snapshot: &csi.Snapshot{
				SnapshotId:     sd.CSIID(),
				SourceVolumeId: sd.GetVD().CSIID(),
				CreationTime:   timestamppb.New(snap.Properties.GetCreation()),
				ReadyToUse:     true,
			},
		})
		return &resp, nil
	} else {
		l.Debugln("listing all snapshots")
		token, rErr = jdrvr.NewCSIListingTokenFromTokenString(startingToken, jdrvr.SnapshotsList())
		if rErr != nil {
			return nil, status.Errorf(codes.Aborted, "Unable to operate with token %s Err: %s", startingToken, rErr.Error())
		}
		if snapList, ts, rErr := cp.d.ListAllSnapshots(ctx, cp.pool, int(maxEnt), token); rErr != nil {
			return nil, status.Errorf(codes.Internal, "Unable to complete listing request: %s", rErr.Error())
		} else {
			if ts != nil {
				resp.NextToken = ts.Token()
			}
			if err = completeListResponseFromSnapshotShort(ctx, &resp, snapList); err != nil {
				return nil, err
			} else {
				return &resp, nil
			}
		}
	}
}

// ControllerPublishVolume create iscsi target for the volume
func (cp *ControllerPlugin) ControllerPublishVolume(ctx context.Context, req *csi.ControllerPublishVolumeRequest) (*csi.ControllerPublishVolumeResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "ControllerPublishVolume",
		"func":    "ControllerPublishVolume",
	})
	ctx = jcom.WithLogger(ctx, l)

	// The capability is logged by its access mode and type alone: its mount
	// flags come from a StorageClass and can hold a password.
	l.Debugf("ControllerPublishVolume: volume %s, node %s, read only %t, access mode %s, block %t",
		req.GetVolumeId(), req.GetNodeId(), req.GetReadonly(),
		req.GetVolumeCapability().GetAccessMode().GetMode(), req.GetVolumeCapability().GetBlock() != nil)
	var err error

	// the missing fields first, then the ID the plugin does not read
	vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId())
	switch {
	case st == jcom.IDMissing:
		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
	case len(req.GetNodeId()) == 0:
		return nil, status.Error(codes.InvalidArgument, "Node ID missing in request")
	case req.GetVolumeCapability() == nil:
		return nil, status.Error(codes.InvalidArgument, "Volume Capabilities missing in request")
	case jcom.NoAccessType(req.GetVolumeCapability()):
		return nil, status.Error(codes.InvalidArgument, "Volume capability has no access type: one of mount and block is required")
	case st == jcom.IDNotOurs:
		return nil, status.Errorf(codes.NotFound, "Volume %q not found: the plugin makes no such ID", req.GetVolumeId())
	case st == jcom.IDBadForm:
		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
	}
	roMode := req.GetReadonly()

	//////////////////////////////////////////////////////////////////////////////
	/// Checks

	if false == cp.capSupported(csi.ControllerServiceCapability_RPC_PUBLISH_UNPUBLISH_VOLUME) {
		err = status.Errorf(codes.Internal, "Capability is not supported.")
		return nil, err
	}

	// the capability is checked against the build's list before the driver
	// is called (question 84)
	if reason := jcom.UnsupportedCapability(req.GetVolumeCapability()); reason != "" {
		return nil, status.Errorf(codes.InvalidArgument, "Volume capability is not supported: %s", reason)
	}

	//////////////////////////////////////////////////////////////////////////////

	context, rErr := cp.d.PublishVolume(ctx, cp.pool, vd, cp.iqnPrefix, roMode)

	switch jrest.ErrCode(rErr) {
	case jrest.RestErrorOk:
		if jcom.PluginProtocol == jcom.ISCSI {

			(*context)["addrs"] = strings.Join(cp.iscsiEndpointCfg.Addrs, ",")
			(*context)["port"] = fmt.Sprintf("%d", cp.iscsiEndpointCfg.Port)
		} else if jcom.PluginProtocol == jcom.NFS {
			(*context)["addrs"] = strings.Join(cp.nfsEndpointCfg.Addrs, ",")
		}
		resp := csi.ControllerPublishVolumeResponse{
			PublishContext: *context,
		}
		// TODO: Delete this log
		l.Debugf("Publish Response %+v", resp)
		return &resp, nil
	case jrest.RestErrorResourceBusy:
		// According to specification from
		return nil, status.Error(codes.FailedPrecondition, rErr.Error())
	case jrest.RestErrorFailureUnknown:
		err = status.Error(codes.Internal, rErr.Error())
		return nil, err
	case jrest.RestErrorResourceExists:
		// TODO: handle	FAILED_PRECONDITION
		// Indicates that a volume corresponding to the specified volume_id has already been published at another node and does not have MULTI_NODE volume capability.
		// If this error code is returned, the Plugin SHOULD specify the node_id of the node at which the volume is published as part of the gRPC status.message.
		// TODO: handle ALREADY_EXISTS
		// Indicates that a volume corresponding to the specified volume_id has already been published at the node corresponding to the specified node_id but is
		// incompatible with the specified volume_capability or readonly flag .
		err = status.Error(codes.AlreadyExists, rErr.Error())
		return nil, err
	case jrest.RestErrorResourceDNE, jrest.RestErrorResourceDNEVolume:
		msg := fmt.Sprintf("Resource not found: %s", rErr.Error())
		err = status.Error(codes.NotFound, msg)
		return nil, err

	default:
		err = status.Errorf(codes.Internal, "Unknown internal error")
		return nil, err
	}
}

// ControllerUnpublishVolume remove iscsi target for the volume
func (cp *ControllerPlugin) ControllerUnpublishVolume(ctx context.Context, req *csi.ControllerUnpublishVolumeRequest) (*csi.ControllerUnpublishVolumeResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "ControllerUnpublishVolume",
		"func":    "ControllerUnpublishVolume",
	})
	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("ControllerUnpublishVolume: volume %s, node %s", req.GetVolumeId(), req.GetNodeId())

	if vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId()); st == jcom.IDNotOurs {
		// no volume has an ID the plugin cannot have made, so none is published
		l.Warnf("Volume ID %q is not one the plugin makes: no such volume is published", req.GetVolumeId())
		return &csi.ControllerUnpublishVolumeResponse{}, nil
	} else if st != jcom.IDOK {
		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
	} else {
		rErr := cp.d.UnpublishVolume(ctx, cp.pool, cp.iqnPrefix, vd)
		switch jrest.ErrCode(rErr) {
		case jrest.RestErrorOk, jrest.RestErrorResourceDNE, jrest.RestErrorResourceDNETarget:
			return &csi.ControllerUnpublishVolumeResponse{}, nil
		default:
			return nil, status.Errorf(codes.Internal, "Unable to unpublish volume %s because of %s", vd.Name(), rErr.Error())
		}
	}
}

// ValidateVolumeCapabilities checks if volume have give capability
func (cp *ControllerPlugin) ValidateVolumeCapabilities(ctx context.Context, req *csi.ValidateVolumeCapabilitiesRequest) (*csi.ValidateVolumeCapabilitiesResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "ValidateVolumeCapabilities",
		"func":    "ValidateVolumeCapabilitiese",
	})

	ctx = jcom.WithLogger(ctx, l)

	vd, st := jdrvr.NewVolumeDescFromCSIID(req.GetVolumeId())
	if st == jcom.IDNotOurs {
		return nil, status.Errorf(codes.NotFound, "Volume %q not found: the plugin makes no such ID", req.GetVolumeId())
	} else if st != jcom.IDOK {
		return nil, idRefused("Volume ID", req.GetVolumeId(), st)
	}

	_, rErr := cp.d.GetVolume(ctx, cp.pool, vd)
	switch jrest.ErrCode(rErr) {
	case jrest.RestErrorOk:
		l.Debugf("volume %s present", vd.Name())
	case jrest.RestErrorResourceDNE, jrest.RestErrorResourceDNEVolume:
		return nil, status.Error(codes.NotFound, rErr.Error())
	default:
		return nil, status.Error(codes.Internal, fmt.Sprintf("Unable to verify volume %s because of %s ", vd.Name(), rErr.Error()))
	}

	// A capability without an access mode keeps its access type and is
	// checked with the access mode SINGLE_NODE_WRITER. A request without
	// capabilities, and a capability with neither, are checked as the
	// default volume capability (question 31).
	vcap := req.GetVolumeCapabilities()
	if len(vcap) == 0 {
		vcap = []*csi.VolumeCapability{defaultVolumeCapability}
	}
	checked := make([]*csi.VolumeCapability, 0, len(vcap))
	for _, c := range vcap {
		if c.GetAccessMode() == nil {
			if jcom.NoAccessType(c) {
				c = defaultVolumeCapability
			} else {
				c = &csi.VolumeCapability{
					AccessType: c.GetAccessType(),
					AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
				}
			}
		}
		checked = append(checked, c)
	}
	// Nothing is confirmed when the build does not support the list, and
	// the message names the first capability or the file system types it
	// does not support (question 150).
	if reason := jcom.UnsupportedCapabilities(checked); reason != "" {
		return &csi.ValidateVolumeCapabilitiesResponse{
			Message: fmt.Sprintf("Volume capabilities are not supported: %s", reason),
		}, nil
	}

	resp := &csi.ValidateVolumeCapabilitiesResponse{
		Confirmed: &csi.ValidateVolumeCapabilitiesResponse_Confirmed{
			VolumeCapabilities: checked,
			VolumeContext:      req.GetVolumeContext(),
		},
	}

	return resp, nil
}

// ControllerExpandVolume expands capacity of given volume
func (cp *ControllerPlugin) ControllerExpandVolume(ctx context.Context, in *csi.ControllerExpandVolumeRequest) (*csi.ControllerExpandVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "ControllerExpandVolume is not supported: the plugin does not offer EXPAND_VOLUME")
}

// ControllerModifyVolume allows to change mutable key attributes of a volume
func (cp *ControllerPlugin) ControllerModifyVolume(ctx context.Context, in *csi.ControllerModifyVolumeRequest) (*csi.ControllerModifyVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "ControllerModifyVolume is not supported: the plugin does not offer MODIFY_VOLUME")
}

// ControllerGetVolume provides current information about the volume
func (cp *ControllerPlugin) ControllerGetVolume(ctx context.Context, in *csi.ControllerGetVolumeRequest) (*csi.ControllerGetVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "ControllerGetVolume is not supported: the plugin does not offer GET_VOLUME")
}

// GetCapacity gets storage capacity
func (cp *ControllerPlugin) GetCapacity(ctx context.Context, req *csi.GetCapacityRequest) (*csi.GetCapacityResponse, error) {
	l := cp.l.WithFields(log.Fields{
		"request": "GetCapacity",
		"func":    "GetCapacity",
		"section": "controller",
	})
	ctx = jcom.WithLogger(ctx, l)

	l.Debugf("Received get capacity request with context %+v", ctx)

	// The capacity for capabilities that the build does not support is 0:
	// the specification has the plugin report the capacity that can make a
	// volume satisfying all of them, and no storage of the build makes such
	// a volume (questions 94 and 150). An empty list restricts nothing.
	if reason := jcom.UnsupportedCapabilities(req.GetVolumeCapabilities()); reason != "" {
		l.Debugf("Volume capabilities are not supported: %s; the available capacity is 0", reason)
		return &csi.GetCapacityResponse{
			AvailableCapacity: 0,
			MinimumVolumeSize: wrapperspb.Int64(minSupportedVolumeSize),
		}, nil
	}

	pool, rErr := cp.d.GetPool(ctx, cp.pool)
	if rErr != nil {
		return nil, status.Error(codes.Internal, rErr.Error())
	}
	var rsp csi.GetCapacityResponse

	rsp.AvailableCapacity = pool.GetAvailable()
	rsp.MinimumVolumeSize = wrapperspb.Int64(minSupportedVolumeSize)
	return &rsp, nil
}

// capSupported check if capability is supported
func (cp *ControllerPlugin) capSupported(c csi.ControllerServiceCapability_RPC_Type) bool {
	if c == csi.ControllerServiceCapability_RPC_UNKNOWN {
		cp.l.Warn("Unknown Capability")
		return false
	}

	for _, cap := range supportedControllerCapabilities {
		if c == cap {
			return true
		}
	}
	cp.l.Debugf("Capability %s isn't supported", c)
	return false
}

// GetVolumeCapability builds the capabilities that the command-line tool's
// createVolume sends: a mount capability for each access mode, with no file
// system type, so that CreateVolume finds the access type it requires and the
// iSCSI build formats the volume as ext4 (question 152).
func GetVolumeCapability(vcam []csi.VolumeCapability_AccessMode_Mode) []*csi.VolumeCapability {
	var out []*csi.VolumeCapability
	for _, c := range vcam {

		vc := csi.VolumeCapability{
			AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
			AccessMode: &csi.VolumeCapability_AccessMode{Mode: c},
		}

		out = append(out, &vc)
	}

	return out
}

// getControllerServiceCapability incapsulates rpc type of capability to ControllerServiceCapability
func getControllerServiceCapability(cap csi.ControllerServiceCapability_RPC_Type) *csi.ControllerServiceCapability {
	return &csi.ControllerServiceCapability{
		Type: &csi.ControllerServiceCapability_Rpc{
			Rpc: &csi.ControllerServiceCapability_RPC{
				Type: cap,
			},
		},
	}
}

// ControllerGetCapabilities all capabilities that controller supports
func (cp *ControllerPlugin) ControllerGetCapabilities(ctx context.Context, req *csi.ControllerGetCapabilitiesRequest) (
	*csi.ControllerGetCapabilitiesResponse,
	error,
) {
	cp.l.WithField("func", "ControllerGetCapabilities()").Info("request")

	var capabilities []*csi.ControllerServiceCapability
	for _, c := range supportedControllerCapabilities {
		capabilities = append(capabilities, getControllerServiceCapability(c))
	}

	return &csi.ControllerGetCapabilitiesResponse{
		Capabilities: capabilities,
	}, nil
}
