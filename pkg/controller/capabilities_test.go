package controller

import (
	"reflect"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

const (
	snw  = csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER
	snro = csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY
	mnmw = csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER
	mnro = csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY
)

func blockCap(m csi.VolumeCapability_AccessMode_Mode) *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: m},
	}
}

type capList = []*csi.VolumeCapability

// The lists of capabilities that the iSCSI build does not support, and a
// word that the message names of each: a multi-node mode, a block, a file
// system type other than ext4, alone or beside ext4 or no type, in either
// order (Testing step 5; questions 26, 150 and 164).
var iscsiRefused = map[string]struct {
	caps capList
	name []string
}{
	"xfs":                       {capList{mountCap(snw, "xfs")}, []string{`"xfs"`}},
	"ext3":                      {capList{mountCap(snw, "ext3")}, []string{`"ext3"`}},
	"btrfs":                     {capList{mountCap(snw, "btrfs")}, []string{`"btrfs"`}},
	"ext4, then xfs":            {capList{mountCap(snw, "ext4"), mountCap(snro, "xfs")}, []string{`"xfs"`}},
	"xfs, then ext4":            {capList{mountCap(snw, "xfs"), mountCap(snro, "ext4")}, []string{`"xfs"`}},
	"xfs and no type":           {capList{mountCap(snw, "xfs"), mountCap(snw, "")}, []string{`"xfs"`}},
	"xfs and btrfs":             {capList{mountCap(snw, "xfs"), mountCap(snw, "btrfs")}, []string{`"xfs"`, `"btrfs"`}},
	"a multi-node writer":       {capList{mountCap(mnmw, "")}, []string{"MULTI_NODE_MULTI_WRITER"}},
	"a multi-node reader":       {capList{mountCap(snw, "ext4"), mountCap(mnro, "ext4")}, []string{"MULTI_NODE_READER_ONLY"}},
	"a block":                   {capList{blockCap(snw)}, []string{"block"}},
	"a block beside a mount":    {capList{mountCap(snw, ""), blockCap(snro)}, []string{"block"}},
	"a capability without mode": {capList{{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}}}}, []string{"UNKNOWN"}},
}

// The lists that the iSCSI build supports: the positive controls.
var iscsiTaken = map[string]capList{
	"ext4 twice":           {mountCap(snw, "ext4"), mountCap(snro, "ext4")},
	"ext4 and no type":     {mountCap(snw, "ext4"), mountCap(snw, "")},
	"no type":              {mountCap(snw, "")},
	"a reader of no type":  {mountCap(snro, "")},
	"the CLI's two modes":  GetVolumeCapability([]csi.VolumeCapability_AccessMode_Mode{snw, snro}),
	"the default":          {defaultVolumeCapability},
	"a reader of ext4":     {mountCap(snro, "ext4")},
	"a writer with flags":  {{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "ext4", MountFlags: []string{"noatime"}}}, AccessMode: &csi.VolumeCapability_AccessMode{Mode: snw}}},
	"both modes, no types": {mountCap(snro, ""), mountCap(snw, "")},
}

// ValidateVolumeCapabilities confirms the capabilities of the request when
// the build supports all of them, and otherwise confirms nothing and
// answers OK with a message that names what it does not support. A
// capability without an access mode is checked with SINGLE_NODE_WRITER and
// keeps its access type, a block one too; one without an access type
// either, and a request without capabilities, is checked as the default
// capability, which is confirmed in its place (Testing step 5; questions
// 31, 89 and 150).
func TestValidateVolumeCapabilities(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	app.on("GET", "/volumes/v_a", volumeRead(volumeEntry("v_a", "")))
	validate := func(list capList) (*csi.ValidateVolumeCapabilitiesResponse, error) {
		return cp.ValidateVolumeCapabilities(bg, &csi.ValidateVolumeCapabilitiesRequest{VolumeId: "v_a", VolumeCapabilities: list,
			VolumeContext: map[string]string{"k": "v"}})
	}
	for what, c := range iscsiRefused {
		if what == "a capability without mode" {
			continue // checked with SINGLE_NODE_WRITER here, below
		}
		rsp, err := validate(c.caps)
		if err != nil || rsp.Confirmed != nil {
			t.Errorf("iSCSI, %s: %v, error %v; want OK with no confirmation", what, rsp, err)
			continue
		}
		for _, n := range c.name {
			if !strings.Contains(rsp.Message, n) {
				t.Errorf("iSCSI, %s: the message %q does not name %s", what, rsp.Message, n)
			}
		}
	}
	for what, list := range iscsiTaken {
		rsp, err := validate(list)
		if err != nil || rsp.Confirmed == nil || !reflect.DeepEqual(rsp.Confirmed.VolumeCapabilities, list) ||
			rsp.Confirmed.VolumeContext["k"] != "v" {
			t.Errorf("iSCSI, %s: %v, error %v; want the list confirmed", what, rsp, err)
		}
	}

	mountNoMode := &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "ext4"}}}
	blockNoMode := &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}}}
	for _, c := range []struct {
		what string
		caps capList
		want capList // the confirmed list, nil for none
	}{
		{"a mount without a mode", capList{mountNoMode}, capList{mountCap(snw, "ext4")}},
		{"neither type nor mode", capList{{}}, capList{defaultVolumeCapability}},
		{"no capability", nil, capList{defaultVolumeCapability}},
		{"an empty list", capList{}, capList{defaultVolumeCapability}},
		{"a block without a mode", capList{blockNoMode}, nil},
	} {
		rsp, err := validate(c.caps)
		switch {
		case err != nil:
			t.Errorf("%s: %v", c.what, err)
		case c.want == nil && (rsp.Confirmed != nil || !strings.Contains(rsp.Message, "block")):
			t.Errorf("%s: %v, want no confirmation and a message that names block", c.what, rsp)
		case c.want != nil && (rsp.Confirmed == nil || len(rsp.Confirmed.VolumeCapabilities) != len(c.want) ||
			!sameCap(rsp.Confirmed.VolumeCapabilities[0], c.want[0])):
			t.Errorf("%s: %v, want %v confirmed", c.what, rsp, c.want)
		}
	}

	// the NFS build takes the multi-node modes and any type, and no block
	app = newFakeJovian(t)
	cp = app.controller(jcom.NFS)
	app.on("GET", "/nas-volumes/v_a", func(applianceRequest) (int, interface{}) {
		return 200, data(object{"name": "v_a", "quota": "1073741824", "origin": nil})
	})
	for _, list := range []capList{{mountCap(mnmw, "")}, {mountCap(mnro, "xfs"), mountCap(snw, "ext4")}, {mountCap(snw, "nfs")}} {
		rsp, err := cp.ValidateVolumeCapabilities(bg, &csi.ValidateVolumeCapabilitiesRequest{VolumeId: "v_a", VolumeCapabilities: list})
		if err != nil || rsp.Confirmed == nil {
			t.Errorf("NFS, %v: %v, error %v; want it confirmed", list, rsp, err)
		}
	}
	rsp, err := cp.ValidateVolumeCapabilities(bg, &csi.ValidateVolumeCapabilitiesRequest{VolumeId: "v_a", VolumeCapabilities: capList{blockCap(mnmw)}})
	if err != nil || rsp.Confirmed != nil || !strings.Contains(rsp.Message, "block") {
		t.Errorf("NFS, a block: %v, error %v", rsp, err)
	}
}

// CreateVolume answers InvalidArgument to a list of capabilities that the
// build does not support, and names what it does not support, before it
// looks for the volume: no request goes to JovianDSS, for a new volume, a
// volume made from a snapshot, and a repeated request alike. A list
// without capabilities, or with one that has no access type, answers
// InvalidArgument too. The lists the build supports make a volume, the
// capabilities that the command-line tool builds among them (Testing step
// 5; questions 150 and 152).
func TestCreateVolumeChecksTheCapabilities(t *testing.T) {
	shortPause(t)
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	for what, c := range iscsiRefused {
		for _, src := range []*csi.VolumeContentSource{nil, fromSnapshot("s_1"), fromVolume("v_src")} {
			for range 2 {
				_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: c.caps, VolumeContentSource: src})
				wantCode(t, "CreateVolume, "+what, err, codes.InvalidArgument)
				for _, n := range c.name {
					if err != nil && !strings.Contains(err.Error(), n) {
						t.Errorf("CreateVolume, %s: %q does not name %s", what, err.Error(), n)
					}
				}
				noRequest(t, app, "CreateVolume, "+what)
			}
		}
	}
	noType := &csi.VolumeCapability{AccessMode: &csi.VolumeCapability_AccessMode{Mode: snw}}
	cli := GetVolumeCapability([]csi.VolumeCapability_AccessMode_Mode{snw, snro})
	cliCleared := capList{cli[0], {AccessMode: cli[1].AccessMode}}
	for what, list := range map[string]capList{
		"no capability":                  nil,
		"a capability without a type":    {noType},
		"the CLI's list, a type cleared": cliCleared,
		"a supported one beside no type": {mountCap(snw, "ext4"), noType},
	} {
		_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: list})
		wantCode(t, "CreateVolume, "+what, err, codes.InvalidArgument)
		noRequest(t, app, "CreateVolume, "+what)
	}

	// the CLI's capabilities: their modes, a mount, no type
	for i, mode := range []csi.VolumeCapability_AccessMode_Mode{snw, snro} {
		if cli[i].GetAccessMode().GetMode() != mode || cli[i].GetMount() == nil || cli[i].GetMount().GetFsType() != "" {
			t.Errorf("the CLI's capability %d: %v, want a mount of %s and no type", i, cli[i], mode)
		}
	}
	for what, list := range iscsiTaken {
		app := newFakeJovian(t)
		cp := app.controller(jcom.ISCSI)
		app.zvols("v_new")
		rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: list})
		if err != nil || rsp.Volume.CapacityBytes != gib {
			t.Errorf("CreateVolume, %s: %v, error %v; want a volume of 1 GiB", what, rsp, err)
		}
	}

	// the NFS build makes a volume for a multi-node writer
	app = newFakeJovian(t)
	cp = app.controller(jcom.NFS)
	pool := app.nasVolumes("v_new")
	app.on("POST", "/nas-volumes", func(r applianceRequest) (int, interface{}) {
		pool.put(r.Body["name"].(string), "1073741824", "")
		return 201, nil
	})
	rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: capRange(gib, gib), VolumeCapabilities: capList{mountCap(mnmw, "")}})
	if err != nil || rsp.Volume.VolumeId != "v_new" {
		t.Errorf("NFS, a multi-node writer: %v, error %v", rsp, err)
	}
}

// ControllerPublishVolume checks its one capability against the build's
// list before it calls the driver: one that the build does not support,
// and one without an access type, answer InvalidArgument and send
// JovianDSS nothing (Testing step 5; question 84).
func TestControllerPublishChecksTheCapability(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	for what, vc := range map[string]*csi.VolumeCapability{
		"xfs":                 mountCap(snw, "xfs"),
		"ext3":                mountCap(snw, "ext3"),
		"btrfs":               mountCap(snro, "btrfs"),
		"a multi-node writer": mountCap(mnmw, ""),
		"a block":             blockCap(snw),
		"no type":             {AccessMode: &csi.VolumeCapability_AccessMode{Mode: snw}},
		"no mode":             {AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}}},
	} {
		_, err := cp.ControllerPublishVolume(bg, &csi.ControllerPublishVolumeRequest{VolumeId: "v_a", NodeId: "node-1", VolumeCapability: vc})
		wantCode(t, "ControllerPublishVolume, "+what, err, codes.InvalidArgument)
		noRequest(t, app, "ControllerPublishVolume, "+what)
	}
}

// GetCapacity answers OK with an available capacity of 0 for capabilities
// that the build does not support, with no request; an empty list
// restricts nothing, and a list the build supports answers the pool's
// available capacity (Testing step 5; questions 94 and 150).
func TestGetCapacityOfTheCapabilities(t *testing.T) {
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	app.on("GET", "", func(applianceRequest) (int, interface{}) { return 200, data(object{"available": "5368709120"}) })
	for what, c := range iscsiRefused {
		rsp, err := cp.GetCapacity(bg, &csi.GetCapacityRequest{VolumeCapabilities: c.caps})
		if err != nil || rsp.AvailableCapacity != 0 {
			t.Errorf("GetCapacity, %s: %v, error %v; want 0", what, rsp, err)
		}
		noRequest(t, app, "GetCapacity, "+what)
	}
	for what, list := range map[string]capList{"no capability": nil, "ext4 twice": iscsiTaken["ext4 twice"], "no type": iscsiTaken["no type"]} {
		rsp, err := cp.GetCapacity(bg, &csi.GetCapacityRequest{VolumeCapabilities: list})
		if err != nil || rsp.AvailableCapacity != 5368709120 || rsp.MinimumVolumeSize.GetValue() != 16*mib {
			t.Errorf("GetCapacity, %s: %v, error %v; want the pool's 5 GiB", what, rsp, err)
		}
		if got := app.sent(); !reflect.DeepEqual(got, []string{"GET " + api}) {
			t.Errorf("GetCapacity, %s sent %q", what, got)
		}
	}
}

// The calls that the plugin does not offer answer Unimplemented, with a
// message that names the call and the capability it lacks (question 130).
func TestCallsNotOffered(t *testing.T) {
	cp := newFakeJovian(t).controller(jcom.ISCSI)
	_, e1 := cp.ControllerExpandVolume(bg, &csi.ControllerExpandVolumeRequest{VolumeId: "v_a"})
	_, e2 := cp.ControllerModifyVolume(bg, &csi.ControllerModifyVolumeRequest{VolumeId: "v_a"})
	_, e3 := cp.ControllerGetVolume(bg, &csi.ControllerGetVolumeRequest{VolumeId: "v_a"})
	for i, c := range []struct {
		err        error
		call, need string
	}{{e1, "ControllerExpandVolume", "EXPAND_VOLUME"}, {e2, "ControllerModifyVolume", "MODIFY_VOLUME"}, {e3, "ControllerGetVolume", "GET_VOLUME"}} {
		msg := status.Convert(c.err).Message()
		if status.Code(c.err) != codes.Unimplemented || !strings.Contains(msg, c.call) || !strings.Contains(msg, c.need) {
			t.Errorf("call %d: %v, want Unimplemented naming %s and %s", i, c.err, c.call, c.need)
		}
	}
}

// sameCap compares two capabilities by their mode, access type and file
// system type.
func sameCap(a, b *csi.VolumeCapability) bool {
	return a.GetAccessMode().GetMode() == b.GetAccessMode().GetMode() &&
		(a.GetBlock() == nil) == (b.GetBlock() == nil) && (a.GetMount() == nil) == (b.GetMount() == nil) &&
		a.GetMount().GetFsType() == b.GetMount().GetFsType()
}
