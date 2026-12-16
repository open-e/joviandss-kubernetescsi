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

package driver

import (
	"fmt"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/net/context"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// JovianDSS CSI plugin
type CSIISCSiDriver struct {
	re jrest.RestEndpoint
	l  *logrus.Entry
	// blockSize is the setting blocksize of the iscsi section, sent with
	// every volume create (question 105)
	blockSize int64
}

// CreateVolume makes a zvol of requiredBytes, which the controller chose
// in whole blocks, with the configured block size; limitBytes is not read.
func (d *CSIISCSiDriver) CreateVolume(ctx context.Context, pool string, nvd *VolumeDesc, requiredBytes int64, limitBytes int64) jrest.RestError {
	vd := jrest.CreateVolumeDescriptor{
		Name: nvd.VDS(),
		Size: fmt.Sprintf("%d", requiredBytes),
	}
	// JovianDSS refuses a blocksize of 0, and takes its own default
	// without one
	if d.blockSize > 0 {
		bs := d.blockSize
		vd.Blocksize = &bs
	}

	return d.re.CreateVolume(ctx, pool, vd)
}

// ResizeVolume sets the size of the zvol. A thin zvol stays thin, and the
// reservation of a thick one grows with it.
func (d *CSIISCSiDriver) ResizeVolume(ctx context.Context, pool string, vd *VolumeDesc, size int64) jrest.RestError {
	return d.re.SetVolumeSize(ctx, pool, vd.VDS(), size)
}

func (d *CSIISCSiDriver) CreateVolumeFromSnapshot(ctx context.Context, pool string, sd *SnapshotDesc, nvd *VolumeDesc) jrest.RestError {
	clonedata := jrest.CloneVolumeDescriptor{Name: nvd.VDS(), Snapshot: sd.SDS()}
	return d.re.CreateClone(ctx, pool, sd.ld.VDS(), clonedata)
}

// deleteIntermediateSnapshot deletes the snapshot sds of the volume vds that
// the clone named clone is made from. A snapshot that the appliance keeps
// for its one clone, the clone named clone, is that clone's own: the clone
// exists already. The snapshot takes the clone's name or the hash form of
// its CSI name (IntermediateSnapshotName), so the two names are given apart.
func (d *CSIISCSiDriver) deleteIntermediateSnapshot(ctx context.Context, pool string, vds string, sds string, clone string) (err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "deleteIntermediateSnapshot",
		"proto":   "iSCSI",
		"section": "driver",
	})
	// force_umount false: a delete never detaches a zvol from its target;
	// only DettachVolumeFromTarget does that.
	forceUmount := false
	snapdeldata := jrest.DeleteSnapshotDescriptor{ForceUmount: &forceUmount}
	// Just in case lets delete this snapshot and do everything from groud up
	if err = d.re.DeleteSnapshot(ctx, pool, vds, sds, snapdeldata); err != nil {
		code := err.GetCode()
		// Removing this snapshot is not possible

		// May be somebody is using this snapshot already to make volumes from it
		if code == jrest.RestErrorResourceBusySnapshotHasClones {
			// We gona check if volume name is exactly volume that we have to create before returning success
			if snap, errGS := d.re.GetVolumeSnapshot(ctx, pool, vds, sds); errGS != nil {
				// That is a weird, previously we failed because snapshot existed and now it is gone
				// looks like some king of race condition
				if errGS.GetCode() == jrest.RestErrorResourceDNE {
					return jrest.GetError(jrest.RestErrorStorageFailureUnknown,
						fmt.Sprintf("It looks like there is a race condition"))
				}
				return jrest.GetError(jrest.RestErrorStorageFailureUnknown,
					fmt.Sprintf("Unable to delete intermediate snapshot %s for volume %s as clean up operation because of %s",
						vds, sds, errGS.Error()))
			} else {
				// Target volume already created
				if clones := snap.ClonesNames(); len(clones) == 1 {
					if clones[0] == clone {
						return jrest.GetError(jrest.RestErrorResourceExists, fmt.Sprintf("Volume %s created from volume %s already exists", clone, vds))
					}
				} else {
					return jrest.GetError(jrest.RestErrorStorageFailureUnknown, fmt.Sprintf("Intermediate snapshot have multiple clones: %+v, that should never happen", clones))
				}
			}
		} else {
			// some unexpected error
			return jrest.GetError(
				jrest.RestErrorStorageFailureUnknown,
				fmt.Sprintf("Unablet to clear intermediate snapshot %s, please delete it manualy for volume %s. Error %+v ", sds, vds, err.Error()))
		}
	}
	return err
}

// CreateVolumeFromVolume creates volume from another volume
//
//	Takes as arguments:
//
//	- ctx context
//	- pool pool name
//	- vd source volume descripto
//	- nvd new volume desctiptor
func (d *CSIISCSiDriver) CreateVolumeFromVolume(ctx context.Context, pool string, vd *VolumeDesc, nvd *VolumeDesc) (err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "CreateVolumeFromVolume",
		"proto":   "iSCSI",
		"section": "driver",
	})

	// the snapshot the clone is made from, named after it (question 90)
	isn := IntermediateSnapshotName(pool, vd, nvd)
	snapdata := jrest.CreateSnapshotDescriptor{SnapshotName: isn}

	err = d.re.CreateSnapshot(ctx, pool, vd.VDS(), &snapdata)
	if jrest.ErrCode(err) == jrest.RestErrorResourceExists {
		// The snapshot carries the new volume's name: an earlier try of this
		// request left it, or a person or another tool gave a snapshot that
		// name. It is replaced, and the clone then holds the source's data as
		// of this call. When the appliance refuses to delete it, nothing is
		// made (question 64).
		l.Debugf("Replacing intermediate snapshot %s of volume %s left by an earlier try", isn, vd.VDS())
		if derr := d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), isn, nvd.VDS()); derr != nil {
			return derr
		}
		err = d.re.CreateSnapshot(ctx, pool, vd.VDS(), &snapdata)
	}
	if err != nil {
		return err
	}

	clonedata := jrest.CloneVolumeDescriptor{Name: nvd.VDS(), Snapshot: isn}
	if err = d.re.CreateClone(ctx, pool, vd.VDS(), clonedata); err != nil {
		l.Warnf("Unable to create volume %s from snapshot %s of volume %s, because of error %+v. Removing intermediate snapshot", nvd.VDS(), isn, vd.VDS(), err.Error())

		d.deleteIntermediateSnapshot(ctx, pool, vd.VDS(), isn, nvd.VDS())
		return err
	}

	return nil
}

// cleanIntermediateSnapshots request list of snapshots related to particular volume and check if there are intermediate one that can be deleted
//
//	return list of snapshots that does not contain 'handing' one or error
func (d *CSIISCSiDriver) cleanIntermediateSnapshots(ctx context.Context, pool string, vd *VolumeDesc) (out []keptSnapshot, err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "cleanIntermediateSnapshots",
		"proto":   "iSCSI",
		"section": "driver",
	})
	snaps, gserr := d.volumeSnapshots(ctx, pool, vd)
	if gserr != nil {
		l.Debugf("Unable to get list of snapshots for volume %s", vd.Name())
		return nil, gserr
	}

	l.Debugf("Clean intermediate snapshots return %d records", len(snaps))

	for _, snap := range snaps {
		if isIntermediate(snap.Name) {
			// An intermediate snapshot. A list entry does not say whether
			// the snapshot has clones, so the appliance is asked, and the
			// snapshot is deleted only when it answers that there is none.
			sname := snap.Name
			deleted, clones, derr := deleteSnapshotWithoutClones(ctx,
				func(ctx context.Context) ([]jrest.ResourceVolumeSnapshotClones, jrest.RestError) {
					return d.re.GetVolumeSnapshotClones(ctx, pool, vd.VDS(), sname)
				},
				func(ctx context.Context) jrest.RestError {
					// force_umount false: a delete never detaches a zvol from its target;
					// only DettachVolumeFromTarget does that.
					forceUmount := false
					snapdeldata := jrest.DeleteSnapshotDescriptor{ForceUmount: &forceUmount}
					return d.re.DeleteSnapshot(ctx, pool, vd.VDS(), sname, snapdeldata)
				})
			if derr != nil {
				if derr.GetCode() == jrest.RestErrorResourceDNE {
					// The snapshot went away after the list was read: it is
					// in the way no longer. Only "not found" for the list
					// itself says that the volume is gone; passed on from
					// here, it would let the volume go with the snapshots
					// that are still to be looked at.
					l.Debugf("Intermediate snapshot %s of volume %s is gone: %s", sname, vd.Name(), derr.Error())
					continue
				}
				return nil, derr
			}
			if !deleted {
				out = append(out, keptSnapshot{Name: sname, Clones: clonesNames(clones)})
			}
		} else {
			// a CSI snapshot, or a snapshot the plugin did not make: it stays
			out = append(out, keptSnapshot{Name: snap.Name})
		}
	}

	return out, nil
}

// deleteLUN deletes a volume. The appliance refuses the delete of a zvol
// that has a snapshot, "volume has children", or a clone. Either refusal
// can come from an intermediate snapshot that a clone no longer needs, so
// the cleanup of intermediate snapshots runs for both, and the delete is
// sent again when the cleanup leaves no snapshot. A volume that still has
// snapshots is not deleted: the error names them, and its code is the one
// the controller answers FailedPrecondition. Once the volume is deleted,
// removeSourceSnapshot deletes the snapshot it was made from when that
// snapshot's name is in a form of a volume's name.
func (d *CSIISCSiDriver) deleteLUN(ctx context.Context, pool string, vd *VolumeDesc) (err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "deleteLUN",
		"proto":   "iSCSI",
		"section": "driver",
	})

	// The origin of a clone names the intermediate snapshot it was made
	// from, which goes with it (questions 97 and 121). The origin is read
	// before the delete, since nothing holds it after.
	v, gerr := d.re.GetVolume(ctx, pool, vd.VDS())
	switch jrest.ErrCode(gerr) {
	case jrest.RestErrorOk:
	case jrest.RestErrorResourceDNE:
		return nil
	default:
		return gerr
	}

	// force_umount false: a delete never detaches a zvol from its target;
	// only DettachVolumeFromTarget does that.
	forceUmount := false
	deldata := jrest.DeleteVolumeDescriptor{ForceUmount: &forceUmount}
	err = d.re.DeleteVolume(ctx, pool, vd.VDS(), deldata)

	switch jrest.ErrCode(err) {
	case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
		break
	case jrest.RestErrorResourceDNE:
		return nil
	case jrest.RestErrorOk:
		return d.removeSourceSnapshot(ctx, pool, vd, v)
	default:
		l.Debugf("Unable to delete lun %s, error had happaned %+v", vd.Name(), err.Error())
		return err
	}
	l.Debugf("Volume %s is busy, indentifying relaying resources", vd.Name())

	snaps, gserr := d.cleanIntermediateSnapshots(ctx, pool, vd)
	if gserr != nil {
		switch gserr.GetCode() {
		case jrest.RestErrorResourceDNE:
			return gserr
		default:
			// TODO: think about providing better error information for cases
			// when we are not able to provide proper list of dependent snapshots
			return err
		}
	}
	l.Debugf("Snapshots after cleaning intermediate one %+v", snaps)

	if len(snaps) > 0 {
		// the volume has snapshots, and stays
		return volumeHasSnapshots(vd.Name(), snaps)
	}

	// The cleanup left no snapshot: what refused the delete is gone, or
	// was never a snapshot of this volume.
	err = d.re.DeleteVolume(ctx, pool, vd.VDS(), deldata)
	switch jrest.ErrCode(err) {
	case jrest.RestErrorOk, jrest.RestErrorResourceDNE:
		return d.removeSourceSnapshot(ctx, pool, vd, v)
	case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
		// still refused, with no snapshot to name: the appliance's own words
		return jrest.GetError(jrest.RestErrorResourceBusy,
			fmt.Sprintf("Volume %s is dependent upon by: %s", vd.Name(), err.Error()))
	default:
		return err
	}
}

// removeSourceSnapshot deletes the snapshot that the deleted volume vd was
// made from when its name is in a form of a volume's name, as a clone's
// intermediate snapshot is (questions 97 and 121), whoever made it. A
// snapshot in a snapshot's form, as a CSI snapshot is, stays. The delete
// sends no recursively_dependents, the one flag that deletes the clones of
// a snapshot, so it never takes another volume: when other volumes were
// made from the snapshot, JovianDSS refuses it, the snapshot stays, and the
// call answers FailedPrecondition. The volume is gone either way, so the
// retry of the call answers OK. The cleanup of the source's DeleteVolume
// removes the snapshot once it has no clone only when the plugin reads its
// name (question 82); another stays until a DeleteSnapshot deletes it.
func (d *CSIISCSiDriver) removeSourceSnapshot(ctx context.Context, pool string, vd *VolumeDesc, v *jrest.ResourceVolume) jrest.RestError {
	if v == nil {
		return nil
	}
	ovol, osnap := v.OriginVolume(), v.OriginSnapshot()
	if ovol == "" || !IsIntermediateSnapshotName(osnap) {
		return nil
	}
	forceUmount := false
	deldata := jrest.DeleteSnapshotDescriptor{ForceUmount: &forceUmount}
	err := d.re.DeleteSnapshot(ctx, pool, ovol, osnap, deldata)
	switch jrest.ErrCode(err) {
	case jrest.RestErrorOk, jrest.RestErrorResourceDNE:
		return nil
	case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusySnapshotHasClones:
		// ResourceBusy: DeleteVolume answers it FailedPrecondition
		return jrest.GetError(jrest.RestErrorResourceBusy,
			fmt.Sprintf("Volume %s is deleted, and the snapshot %s@%s it was made from stays: other volumes were made from it: %s", vd.Name(), ovol, osnap, err.Error()))
	default:
		return err
	}
}

func (d *CSIISCSiDriver) DeleteVolume(ctx context.Context, pool string, vid *VolumeDesc) jrest.RestError {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "DeleteVolume",
		"proto":   "iSCSI",
		"section": "driver",
	})

	return d.deleteLUN(ctx, pool, vid)
}

// ListAllVolumes returns the volumes of the plugin on the pool that follow
// the place the token gives, maxret of them at most, all when maxret is 0,
// and the token of the next call when volumes follow.
func (d *CSIISCSiDriver) ListAllVolumes(ctx context.Context, pool string, maxret int, token *CSIListingToken) (vols interface{}, tnew *CSIListingToken, err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "ListAllVolumes",
		"proto":   "iSCSI",
		"section": "driver",
	})

	entries, tnew, err := listEntries(ctx,
		func(ctx context.Context, page, perPage int) ([]jrest.ResourceVolume, jrest.RestError) {
			return d.re.GetVolumesEntries(ctx, pool, page, perPage)
		},
		func(v jrest.ResourceVolume) string { return v.Name },
		sameVolume,
		func(v jrest.ResourceVolume) bool { return ownVolumeName(l, v.Name) },
		func(v jrest.ResourceVolume) string { return keyPart(v.Name) },
		token, maxret)
	if err != nil {
		return nil, nil, err
	}
	return entries, tnew, nil
}

// ownSnapshot reports whether an entry of a snapshot list is a snapshot of
// a zvol. Both lists of all snapshots return the snapshots of zvols and of
// NAS volumes together, so this driver drops those of NAS volumes; another
// kind of parent is kept.
func (d *CSIISCSiDriver) ownSnapshot(s jrest.ResourceSnapshotShort) bool {
	return s.Parent.Type != jrest.SnapshotParentNASVolume
}

// ListAllSnapshots does for the snapshots of the pool what ListAllVolumes
// does for its volumes, in the order of the parent's name and then of the
// snapshot's.
func (d *CSIISCSiDriver) ListAllSnapshots(ctx context.Context, pool string, maxret int, token *CSIListingToken) (snaps interface{}, tnew *CSIListingToken, err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "ListAllSnapshots",
		"proto":   "iSCSI",
		"section": "driver",
	})

	entries, tnew, err := listEntries(ctx,
		func(ctx context.Context, page, perPage int) ([]jrest.ResourceSnapshotShort, jrest.RestError) {
			return d.re.GetSnapshotsEntries(ctx, pool, page, perPage)
		},
		func(s jrest.ResourceSnapshotShort) string { return s.Name },
		sameSnapshot,
		func(s jrest.ResourceSnapshotShort) bool {
			return d.ownSnapshot(s) && listedSnapshot(l, s.Parent.Name, s.Name)
		},
		func(s jrest.ResourceSnapshotShort) string { return snapshotsListKey(s.Parent.Name, s.Name) },
		token, maxret)
	if err != nil {
		return nil, nil, err
	}
	return entries, tnew, nil
}

// ListVolumeSnapshots provides maxret records of snapshots of volume starting from token
// if no token nor limit on number of snapshot is given it will list all snapshots of particular volume
func (d *CSIISCSiDriver) ListVolumeSnapshots(ctx context.Context, pool string, vid *VolumeDesc, maxret int, token *CSIListingToken) (snaps interface{}, tnew *CSIListingToken, err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "ListVolumeSnapshots",
		"proto":   "iSCSI",
		"section": "driver",
	})

	entries, tnew, err := listEntries(ctx,
		func(ctx context.Context, page, perPage int) ([]jrest.ResourceSnapshotShort, jrest.RestError) {
			return d.re.GetVolumeSnapshotsEntries(ctx, pool, vid.VDS(), page, perPage)
		},
		func(s jrest.ResourceSnapshotShort) string { return s.Name },
		sameSnapshot,
		func(s jrest.ResourceSnapshotShort) bool {
			return d.ownSnapshot(s) && listedSnapshot(l, vid.VDS(), s.Name)
		},
		func(s jrest.ResourceSnapshotShort) string { return keyPart(s.Name) },
		token, maxret)
	if err != nil {
		return nil, nil, err
	}
	return entries, tnew, nil
}

// volumeSnapshots reads every snapshot of one volume, with no token and no
// limit, and whatever its name: the cleanup looks at the snapshots the
// plugin did not make too.
func (d *CSIISCSiDriver) volumeSnapshots(ctx context.Context, pool string, vd *VolumeDesc) ([]jrest.ResourceSnapshotShort, jrest.RestError) {
	read, err := readList(ctx,
		func(ctx context.Context, page, perPage int) ([]jrest.ResourceSnapshotShort, jrest.RestError) {
			return d.re.GetVolumeSnapshotsEntries(ctx, pool, vd.VDS(), page, perPage)
		})
	if err != nil {
		return nil, err
	}
	var snaps []jrest.ResourceSnapshotShort
	for _, s := range mergePages(read, func(s jrest.ResourceSnapshotShort) string { return s.Name }, sameSnapshot) {
		if d.ownSnapshot(s) {
			snaps = append(snaps, s)
		}
	}
	return snaps, nil
}

// NewJovianDSSCSIISCSiDriver makes the iSCSI driver. blockSize is the setting
// blocksize of the iscsi section, which the controller's setup has checked,
// and which the driver sends with every volume create.
func NewJovianDSSCSIISCSiDriver(cfg *jcom.RestEndpointCfg, blockSize int64, l *logrus.Entry) (d CSIDriver, err error) {
	var drvr CSIISCSiDriver
	drvr.blockSize = blockSize
	// a REST client that cannot be set up fails the start
	if err = jrest.SetupEndpoint(&drvr.re, cfg, l); err != nil {
		return nil, err
	}

	return &drvr, nil
}

func (d *CSIISCSiDriver) GetVolume(ctx context.Context, pool string, vd *VolumeDesc) (out *GeneralVolume, err jrest.RestError) {
	// return nil, nil

	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "GetVolume",
		"proto":   "iSCSI",
		"section": "driver",
	})

	l.Debugf("Get volume with id: %s", vd.VDS())

	if v, err := d.re.GetVolume(ctx, pool, vd.VDS()); err != nil {
		return nil, err
	} else {

		gv := GeneralVolume{
			Name:      v.Name,
			Size:      v.GetSize(),
			OVolume:   v.OriginVolume(),
			OSnapshot: v.OriginSnapshot(),
			BlockSize: v.GetBlockSize(),
		}
		// A volume that does not give its block size grows in whole MiB,
		// which every block size that JovianDSS takes divides.
		if gv.BlockSize <= 0 {
			gv.BlockSize = unknownBlockSize
		}
		return &gv, nil
	}
}

func (d *CSIISCSiDriver) GetSnapshot(ctx context.Context, pool string, vd LunDesc, sd *SnapshotDesc) (out *GeneralSnapshot, err jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "GetSnapshot",
		"proto":   "iSCSI",
		"section": "driver",
	})

	l.Debugf("Get snapshot %s of volume %s", sd.SDS(), vd.VDS())

	if nv, err := d.re.GetVolumeSnapshot(ctx, pool, vd.VDS(), sd.SDS()); err != nil {
		return nil, err
	} else {
		gv := GeneralSnapshot{
			// the reply of a zvol snapshot read by name carries no name:
			// the name is the one that was asked for
			Name:     sd.SDS(),
			VolSize:  nv.GetSize(),
			Creation: nv.GetCreation(),
		}
		return &gv, nil
	}
}

// FindSnapshot returns the first snapshot of a zvol in the pool, among those
// whose name matches the requested search and passes match.
// It is a method of the driver's interface, so
// the controller can call it. The entry names the snapshot's volume in
// Parent.Name. found is false when no snapshot of a zvol fits.
func (d *CSIISCSiDriver) FindSnapshot(ctx context.Context, pool, search string, match func(volume, name string) bool) (snap *jrest.ResourceSnapshotShort, found bool, err jrest.RestError) {
	ents, err := d.re.SearchSnapshots(ctx, pool, search) // search=<search>, per_page=0
	if err != nil {
		return nil, false, err
	}
	for i := range ents {
		// the search ignores case and matches anywhere in a name, and the
		// list holds the snapshots of NAS volumes as well
		if ents[i].Parent.Type != jrest.SnapshotParentVolume || !match(ents[i].Parent.Name, ents[i].Name) {
			continue
		}
		return &ents[i], true, nil
	}
	return nil, false, nil
}

func (d *CSIISCSiDriver) CreateSnapshot(ctx context.Context, pool string, vd *VolumeDesc, sd *SnapshotDesc) jrest.RestError {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "CreateSnapshot",
		"proto":   "iSCSI",
		"section": "driver",
	})

	l.Debugf("Create snapshot %s for volume %s", sd.SDS(), vd.VDS())

	snapdata := jrest.CreateSnapshotDescriptor{SnapshotName: sd.SDS()}

	return d.re.CreateSnapshot(ctx, pool, vd.VDS(), &snapdata)
}

func (d *CSIISCSiDriver) DeleteSnapshot(ctx context.Context, pool string, ld LunDesc, sd *SnapshotDesc) jrest.RestError {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "DeleteSnapshot",
		"proto":   "iSCSI",
		"section": "driver",
	})

	l.Debugf("Delete snapshot %s for volume %s", sd.SDS(), ld.VDS())

	// force_umount false: a delete never detaches a zvol from its target;

	// only DettachVolumeFromTarget does that.

	forceUmount := false
	deldata := jrest.DeleteSnapshotDescriptor{ForceUmount: &forceUmount}

	err := d.re.DeleteSnapshot(ctx, pool, ld.VDS(), sd.SDS(), deldata)
	if err == nil {
		// the snapshot is gone: a successful delete returns no error,
		// and there is no code to read
		return nil
	}

	if jrest.ErrCode(err) != jrest.RestErrorResourceBusy && jrest.ErrCode(err) != jrest.RestErrorResourceBusySnapshotHasClones {
		return err
	}

	clones, rErr := d.re.GetVolumeSnapshotClones(ctx, pool, ld.VDS(), sd.SDS())
	if rErr != nil {
		return rErr
	}

	// the clones that keep the snapshot: every clone that is not an attach
	// clone, and every attach clone that JovianDSS refuses to delete
	var keep []string
	var attach []string
	for _, clone := range clones {
		if isAttachClone(clone.Name) {
			attach = append(attach, clone.Name)
		} else {
			keep = append(keep, clone.Name)
		}
	}

	// the attach clones go first, whether or not another clone keeps the
	// snapshot
	delclone := jrest.DeleteVolumeDescriptor{ForceUmount: &forceUmount}
	for _, ac := range attach {
		rErr := d.re.DeleteClone(ctx, pool, ld.VDS(), sd.SDS(), ac, delclone)
		switch jrest.ErrCode(rErr) {
		case jrest.RestErrorOk, jrest.RestErrorResourceDNE:
			// deleted, or gone already: nothing is in the way
		case jrest.RestErrorResourceBusy, jrest.RestErrorResourceBusyVolumeHasSnapshots:
			// the clone has clones or snapshots of its own
			keep = append(keep, ac)
		default:
			// any other failure keeps its own meaning: a lost
			// connection is not "busy"
			return rErr
		}
	}

	if len(keep) > 0 {
		msg := fmt.Sprintf("Snapshot %s with ID %s is kept by its clones: %s", sd.Name(), sd.CSIID(), strings.Join(keep, ","))
		return jrest.GetError(jrest.RestErrorResourceBusy, msg)
	}

	return d.re.DeleteSnapshot(ctx, pool, ld.VDS(), sd.SDS(), deldata)
}

// isAttachClone reports whether a clone of a snapshot is one made to attach
// that snapshot. Such a clone is named
// se_<snapshot name>_<base32 of the volume's name>,
// shv_<sanitized snapshot name>_<base32 of the snapshot name>_<base32 of the volume's name>,
// or sj_ and the SHA-256 in upper-case hexadecimal. A name with one of these
// prefixes whose rest does not fit is no attach clone.
func isAttachClone(name string) bool {
	switch {
	case strings.HasPrefix(name, "se_"):
		rest := name[len("se_"):]
		i := strings.LastIndex(rest, "_")
		return i > 0 && jcom.PlainName.MatchString(rest[:i]) && isBase32Name(rest[i+1:])
	case strings.HasPrefix(name, "shv_"):
		parts := strings.Split(name[len("shv_"):], "_")
		n := len(parts)
		if n < 3 || !isBase32Name(parts[n-1]) {
			return false
		}
		snap, err := jcom.JBase32ToStr(parts[n-2])
		return err == nil && snap != "" &&
			jcom.NotPlain.ReplaceAllString(snap, "_") == strings.Join(parts[:n-2], "_")
	case strings.HasPrefix(name, "sj_"):
		return jcom.HashName.MatchString(name[len("sj_"):])
	default:
		return false
	}
}

// isBase32Name reports whether s is the plugin's base32 of a name.
func isBase32Name(s string) bool {
	n, err := jcom.JBase32ToStr(s)
	return err == nil && n != ""
}

func (d *CSIISCSiDriver) GetPool(ctx context.Context, pool string) (out *jrest.ResourcePool, err jrest.RestError) {
	// return nil, nil

	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "GetPool",
		"proto":   "iSCSI",
		"section": "driver",
	})

	l.Debugf("Get pool with id: %s", pool)

	return d.re.GetPool(ctx, pool)
}

func (d *CSIISCSiDriver) PublishVolume(ctx context.Context, pool string, ld LunDesc, iqnPrefix string, readonly bool) (iscsiContext *map[string]string, rErr jrest.RestError) {
	// Create target

	iContext := map[string]string{}

	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "PublishVolume",
		"proto":   "iSCSI",
		"section": "driver",
	})

	// We want target name to be uniquee
	tname := jcom.TargetNameHash(ld.VDS())
	iqn := fmt.Sprintf("%s:%s", iqnPrefix, tname)

	var ctDesc jrest.CreateTargetDescriptor
	active := true
	ctDesc.Name = iqn
	ctDesc.Active = &active

	rErr = d.re.CreateTarget(ctx, pool, &ctDesc)

	switch jrest.ErrCode(rErr) {
	case jrest.RestErrorOk:
		l.Debugf("target %s created", tname)
	case jrest.RestErrorResourceExists:
		l.Debugf("target %s already exists", tname)
	default:
		return nil, rErr
	}

	// Attach to target
	var mode string = "wt"
	if readonly == true {
		mode = "ro"
	}

	var attachLun jrest.TargetLunDescriptor

	attachLun.Name = ld.VDS()
	attachLun.Mode = &mode
	lunID := 0
	attachLun.LUN = &lunID

	rErr = d.re.AttachVolumeToTarget(ctx, pool, iqn, &attachLun)

	if rErr != nil {
		code := rErr.GetCode()
		switch code {
		case jrest.RestErrorResourceDNEVolume:
			// the target was made for a volume that does not exist: it
			// goes, by the IQN it was made under
			d.re.DeleteTarget(ctx, pool, iqn)
			return nil, rErr
		case jrest.RestErrorResourceBusy, jrest.RestErrorResourceExists:
			// A repeated publish sends the same attach again, and
			// JovianDSS refuses it: busy, "Volume ... is already used",
			// in the recordings, or ResourceExists, "LUN 0 is already
			// used in ..." (question 87). The target's volumes tell
			// whether this volume is attached already.
			if aErr := d.attachedAlready(ctx, pool, iqn, ld, lunID, mode, rErr); aErr != nil {
				return nil, aErr
			}
			l.Debugf("Volume %s already attached to target %s as LUN %d in mode %s", ld.Name(), iqn, lunID, mode)
		default:
			return nil, rErr
		}
	}

	iContext["iqn"] = iqn
	iContext["target"] = tname
	iContext["lun"] = fmt.Sprintf("%d", lunID)

	// wait for the target as long as the call lasts, and 60 seconds at most
	// for a call that carries no deadline
	wctx := ctx
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		wctx, cancel = context.WithTimeout(ctx, targetWaitWithoutDeadline)
		defer cancel()
	}
	for {
		target, rErr := d.re.GetTarget(wctx, pool, iqn)
		switch jrest.ErrCode(rErr) {
		case jrest.RestErrorOk:
			if target.Active {
				return &iContext, nil
			}
		case jrest.RestErrorResourceDNETarget:
			// not there yet
		default:
			return nil, rErr
		}
		select {
		case <-wctx.Done():
			return nil, jrest.GetError(jrest.RestErrorRequestTimeout, fmt.Sprintf("Unable to ensure that target %s is up and running: %s", iqn, wctx.Err()))
		case <-time.After(targetWaitPause):
		}
	}
}

// attachedAlready tells, after an attach was refused with attachErr,
// whether the volume ld is on the target iqn as LUN lunID in mode: it
// answers nil then, and the publish goes on. A volume there in another
// mode answers ResourceExists, which ControllerPublishVolume answers
// AlreadyExists, and names both modes. A volume that is not there as that
// LUN answers attachErr, and a failed read its own error.
func (d *CSIISCSiDriver) attachedAlready(ctx context.Context, pool string, iqn string, ld LunDesc, lunID int, mode string, attachErr jrest.RestError) jrest.RestError {
	luns, lErr := d.re.GetTargetLuns(ctx, pool, iqn)
	if lErr != nil {
		return lErr
	}
	for _, lun := range luns {
		if lun.Name != ld.VDS() || lun.Lun != int64(lunID) {
			continue
		}
		if lun.Mode == mode {
			return nil
		}
		return jrest.GetError(jrest.RestErrorResourceExists,
			fmt.Sprintf("Volume %s is published on target %s in mode %s, and the request asks for mode %s", ld.Name(), iqn, lun.Mode, mode))
	}
	return attachErr
}

// targetWaitWithoutDeadline is how long PublishVolume waits for its target
// when its call carries no deadline: the --timeout that the manifests give
// the attacher. targetWaitPause is the time between two reads of the
// target (question 67). Both are variables so that the unit tests can
// shorten them.
var (
	targetWaitWithoutDeadline = 60 * time.Second
	targetWaitPause           = time.Second
)

func (d *CSIISCSiDriver) UnpublishVolume(ctx context.Context, pool string, prefix string, ld LunDesc) (rErr jrest.RestError) {
	l := jcom.LFC(ctx)
	l = l.WithFields(logrus.Fields{
		"func":    "UnpublishVolume",
		"section": "driver",
	})

	// We want target name to be uniquee
	iqn, rErr := TargetIQN(prefix, ld)

	if rErr != nil {
		return rErr
	}

	rErr = d.re.DettachVolumeFromTarget(ctx, pool, *iqn, ld.VDS())

	if rErr != nil {
		code := rErr.GetCode()
		switch code {
		case jrest.RestErrorOk:
			l.Debugf("Volume %s was detached from target %s", ld.Name(), *iqn)
		case jrest.RestErrorResourceDNELun, jrest.RestErrorResourceDNEVolume, jrest.RestErrorResourceDNE:
			// The volume is not attached, but the target can still be
			// there: go on and delete it.
			l.Debugf("Volume %s is not attached from target %s", ld.Name(), *iqn)
		case jrest.RestErrorResourceDNETarget:
			// The target is gone: nothing is left to do.
			return nil
		default:
			return rErr
		}
	}

	rErr = d.re.DeleteTarget(ctx, pool, *iqn)

	switch jrest.ErrCode(rErr) {
	case jrest.RestErrorOk:
		l.Debugf("target %s deleted", *iqn)
	case jrest.RestErrorResourceDNE, jrest.RestErrorResourceDNETarget:
		l.Debugf("target %s do not exists", *iqn)
	default:
		return rErr
	}

	return nil
}
