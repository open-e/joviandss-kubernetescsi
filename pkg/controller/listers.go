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
	//"fmt"
	//"strings"
	"context"

	log "github.com/sirupsen/logrus"

	// "encoding/base64"

	// "fmt"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/protobuf/types/known/timestamppb"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jdrvr "github.com/open-e/joviandss-kubernetescsi/pkg/driver"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

func completeListResponseFromSnapshotShort(ctx context.Context, lsr *csi.ListSnapshotsResponse, gsnaps interface{}) (err error) {
	l := jcom.LFC(ctx)
	l = l.WithFields(log.Fields{
		"func":    "completeListResponseFromSnapshotShort",
		"section": "controller",
	})
	i := 0

	switch snaps := gsnaps.(type) {
	case []jrest.ResourceSnapshotShort:
		entries := make([]*csi.ListSnapshotsResponse_Entry, len(snaps))

		lsr.Entries = entries
		for _, s := range snaps {
			ts := timestamppb.New(s.Properties.GetCreation())

			// the driver listed the entry by its names, which are its IDs
			sd := jdrvr.NewSnapshotDescOfNames(s.Parent.Name, s.Name)

			entries[i] = &csi.ListSnapshotsResponse_Entry{
				Snapshot: &csi.Snapshot{
					SnapshotId:     sd.CSIID(),
					SourceVolumeId: sd.GetVD().CSIID(),
					CreationTime:   ts,
					ReadyToUse:     true,
				},
			}
			i += 1
		}
		lsr.Entries = entries[:i]
	case []jrest.ResourceNASSnapshotShort:
		l.Debug("Processing NAS snapshot response")
		entries := make([]*csi.ListSnapshotsResponse_Entry, len(snaps))

		lsr.Entries = entries
		for _, s := range snaps {
			ts := timestamppb.New(s.Properties.GetCreation())

			// the driver listed the entry by its names, which are its IDs
			sd := jdrvr.NewSnapshotDescOfNames(s.Parent.Name, s.Name)

			entries[i] = &csi.ListSnapshotsResponse_Entry{
				Snapshot: &csi.Snapshot{
					SnapshotId:     sd.CSIID(),
					SourceVolumeId: sd.GetVD().CSIID(),
					CreationTime:   ts,
					ReadyToUse:     true,
				},
			}
			i += 1
		}
		lsr.Entries = entries[:i]
	}

	return nil
}

func completeListResponseFromVolumeSnapshots(ctx context.Context, lsr *csi.ListSnapshotsResponse, gsnaps interface{}, ld jdrvr.LunDesc) (err error) {
	l := jcom.LFC(ctx)
	l = l.WithFields(log.Fields{
		"func":    "completeListResponseFromNASVolumeSnapshotShort",
		"section": "controller",
	})
	i := 0

	switch snaps := gsnaps.(type) {
	case []jrest.ResourceSnapshotShort:
		entries := make([]*csi.ListSnapshotsResponse_Entry, len(snaps))
		lsr.Entries = entries
		for _, s := range snaps {
			ts := timestamppb.New(s.Properties.GetCreation())

			// the driver listed the entry by its names, which are its IDs
			sd := jdrvr.NewSnapshotDescOfNames(ld.VDS(), s.Name)

			entries[i] = &csi.ListSnapshotsResponse_Entry{
				Snapshot: &csi.Snapshot{
					SnapshotId:     sd.CSIID(),
					SourceVolumeId: sd.GetVD().CSIID(),
					CreationTime:   ts,
					ReadyToUse:     true,
				},
			}
			i += 1
		}
		lsr.Entries = entries[:i]
	case []jrest.ResourceNASSnapshotShort:
		entries := make([]*csi.ListSnapshotsResponse_Entry, len(snaps))
		lsr.Entries = entries

		for _, s := range snaps {
			ts := timestamppb.New(s.Properties.GetCreation())

			// the driver listed the entry by its names, which are its IDs
			sd := jdrvr.NewSnapshotDescOfNames(ld.VDS(), s.Name)

			entries[i] = &csi.ListSnapshotsResponse_Entry{
				Snapshot: &csi.Snapshot{
					SnapshotId:     sd.CSIID(),
					SourceVolumeId: sd.GetVD().CSIID(),
					CreationTime:   ts,
					ReadyToUse:     true,
				},
			}
			i += 1
		}
		lsr.Entries = entries[:i]
	}

	return nil
}

func completeListResponseFromVolume(ctx context.Context, lsr *csi.ListVolumesResponse, gvols interface{}) (err error) {
	l := jcom.LFC(ctx)
	l = l.WithFields(log.Fields{
		"func":    "completeListResponseFromVolume",
		"section": "controller",
	})

	i := 0

	switch vols := gvols.(type) {
	case []jrest.ResourceVolume:
		entries := make([]*csi.ListVolumesResponse_Entry, len(vols))
		for _, v := range vols {

			vd, err := jdrvr.NewVolumeDescFromVDS(v.Name)
			if err != nil {
				l.Warnf("Volume name has incompatible format %s", v.Name)
				continue
			}

			entries[i] = &csi.ListVolumesResponse_Entry{
				Volume: &csi.Volume{
					CapacityBytes: v.GetSize(),
					VolumeId:      vd.CSIID(),
					ContentSource: listedSource(vd, v.OriginVolume(), v.OriginSnapshot()),
				},
			}
			i += 1
		}
		lsr.Entries = entries[:i]
	case []jrest.ResourceNASVolume:
		entries := make([]*csi.ListVolumesResponse_Entry, len(vols))
		for _, v := range vols {

			vd, err := jdrvr.NewVolumeDescFromVDS(v.Name)
			if err != nil {
				l.Warnf("Volume name has incompatible format %s", v.Name)
				continue
			}

			entries[i] = &csi.ListVolumesResponse_Entry{
				Volume: &csi.Volume{
					CapacityBytes: v.GetSize(),
					VolumeId:      vd.CSIID(),
					ContentSource: listedSource(vd, v.OriginVolume(), v.OriginSnapshot()),
				},
			}
			i += 1
		}
		lsr.Entries = entries[:i]
	}

	return nil
}

// listedSource gives the source of the listed volume vd from its origin,
// <ovolume>@<osnapshot> (question 59):
//
//   - the snapshot vd was cloned from, which has vd's own name or the hash
//     form of its CSI name (question 90): vd is cloned from ovolume;
//   - a snapshot whose name the plugin reads as a snapshot: vd is made from
//     that snapshot, whose ID is its name;
//   - any other: no source.
//
// A source is reported only when the plugin reads the name of the origin
// volume too, and when the reported ID fits in an ID, so that the list
// holds no ID that another call refuses. No descriptor is built from a read
// that failed.
func listedSource(vd *jdrvr.VolumeDesc, ovolume, osnapshot string) *csi.VolumeContentSource {
	if len(ovolume) == 0 || len(osnapshot) == 0 {
		return nil
	}
	if len(ovolume) > jcom.MaxID || len(osnapshot) > jcom.MaxID {
		return nil
	}
	ovd, err := jdrvr.NewVolumeDescFromVDS(ovolume)
	if err != nil {
		return nil
	}
	if jdrvr.IsIntermediateSnapshotOf(osnapshot, vd) {
		// the intermediate snapshot of a clone: vd is a clone of ovolume
		return &csi.VolumeContentSource{
			Type: &csi.VolumeContentSource_Volume{
				Volume: &csi.VolumeContentSource_VolumeSource{VolumeId: ovd.CSIID()},
			},
		}
	}
	// a snapshot of the origin volume, whose ID is its name
	sd, err := jdrvr.NewSnapshotDescFromSDS(ovd, osnapshot)
	if err != nil {
		return nil
	}
	return &csi.VolumeContentSource{
		Type: &csi.VolumeContentSource_Snapshot{
			Snapshot: &csi.VolumeContentSource_SnapshotSource{SnapshotId: sd.CSIID()},
		},
	}
}
