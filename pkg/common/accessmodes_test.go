package common

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

type mode = csi.VolumeCapability_AccessMode_Mode

const (
	snw  = csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER
	snro = csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY
	mnro = csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY
	mnsw = csi.VolumeCapability_AccessMode_MULTI_NODE_SINGLE_WRITER
	mnmw = csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER
)

func mount(m mode, fs string) *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: fs}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: m},
	}
}

func block(m mode) *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: m},
	}
}

// withBuild sets the build for a test.
func withBuild(t *testing.T, build StorageAccessProtocolType) {
	t.Helper()
	saved := PluginProtocol
	PluginProtocol = build
	t.Cleanup(func() { PluginProtocol = saved })
}

// Each build checks a capability against its own list: the iSCSI build
// takes SINGLE_NODE_WRITER and SINGLE_NODE_READER_ONLY, a mount that names
// ext4 or no type, and no block; the NFS build takes the multi-node modes
// too, any type, and no block. The reason names the block type, the file
// system type or the access mode, and nothing of the mount flags. A
// capability without an access type is judged by its mode alone, and one
// without a mode by the mode UNKNOWN (questions 26, 84, 164 and 169).
func TestUnsupportedCapability(t *testing.T) {
	noType := &csi.VolumeCapability{AccessMode: &csi.VolumeCapability_AccessMode{Mode: snw}}
	noMode := &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}}}
	secret := mount(snw, "xfs")
	secret.GetMount().MountFlags = []string{"password=hunter2"}
	cases := []struct {
		vc          *csi.VolumeCapability
		iscsi, nfs  string // a word of the reason, "" for a supported capability
		accessISCSI string // the same for UnsupportedAccess in the iSCSI build
	}{
		{mount(snw, ""), "", "", ""},
		{mount(snro, "ext4"), "", "", ""},
		{mount(snw, "ext4"), "", "", ""},
		{mount(snw, "xfs"), `"xfs"`, "", ""},
		{mount(snw, "ext3"), `"ext3"`, "", ""},
		{mount(snro, "btrfs"), `"btrfs"`, "", ""},
		{mount(mnmw, ""), "MULTI_NODE_MULTI_WRITER", "", "MULTI_NODE_MULTI_WRITER"},
		{mount(mnro, ""), "MULTI_NODE_READER_ONLY", "", "MULTI_NODE_READER_ONLY"},
		{mount(mnsw, "ext4"), "MULTI_NODE_SINGLE_WRITER", "", "MULTI_NODE_SINGLE_WRITER"},
		{block(snw), "block", "block", "block"},
		{block(mnmw), "block", "block", "block"},
		{noType, "", "", ""},
		{noMode, "UNKNOWN", "UNKNOWN", "UNKNOWN"},
		{secret, `"xfs"`, "", ""},
	}
	for _, build := range []StorageAccessProtocolType{ISCSI, NFS} {
		withBuild(t, build)
		for _, c := range cases {
			want := c.iscsi
			if build == NFS {
				want = c.nfs
			}
			got := UnsupportedCapability(c.vc)
			if (want == "") != (got == "") || !strings.Contains(got, want) || strings.Contains(got, "hunter2") {
				t.Errorf("%s: UnsupportedCapability(%v) = %q, want a reason with %q", build, c.vc, got, want)
			}
			if build == ISCSI {
				got := UnsupportedAccess(c.vc)
				if (c.accessISCSI == "") != (got == "") || !strings.Contains(got, c.accessISCSI) {
					t.Errorf("UnsupportedAccess(%v) = %q, want a reason with %q", c.vc, got, c.accessISCSI)
				}
			}
		}
	}
}

// The capabilities of one request: the access type and mode of each first,
// and the first that is not supported named with its place; then, in the
// iSCSI build, the file system types of the list, an omitted type counted
// as ext4, so that an unsupported type refuses the list in any order and
// is named, and ext4 beside no type is one type. The NFS build checks no
// type. An empty list restricts nothing (question 150).
func TestUnsupportedCapabilities(t *testing.T) {
	type list = []*csi.VolumeCapability
	withBuild(t, ISCSI)
	for _, c := range []struct {
		caps  list
		names []string // "" for a list the build supports
	}{
		{list{}, nil},
		{list{mount(snw, "ext4"), mount(snro, "ext4")}, nil},
		{list{mount(snw, "ext4"), mount(snw, "")}, nil},
		{list{mount(snw, ""), mount(snro, "")}, nil},
		{list{mount(snw, "ext4"), mount(snw, "xfs")}, []string{`"xfs"`}},
		{list{mount(snw, "xfs"), mount(snw, "ext4")}, []string{`"xfs"`}},
		{list{mount(snw, "xfs"), mount(snw, "")}, []string{`"xfs"`}},
		{list{mount(snw, ""), mount(snw, "xfs")}, []string{`"xfs"`}},
		{list{mount(snw, "xfs"), mount(snw, "btrfs")}, []string{`"xfs"`, `"btrfs"`}},
		{list{mount(snw, "btrfs")}, []string{`"btrfs"`}},
		{list{mount(snw, "ext4"), mount(mnmw, "ext4")}, []string{"volume capability 1", "MULTI_NODE_MULTI_WRITER"}},
		{list{block(snw), mount(snw, "xfs")}, []string{"volume capability 0", "block"}},
	} {
		got := UnsupportedCapabilities(c.caps)
		if (len(c.names) == 0) != (got == "") {
			t.Errorf("iSCSI: UnsupportedCapabilities(%v) = %q, want names %q", c.caps, got, c.names)
		}
		for _, n := range c.names {
			if !strings.Contains(got, n) {
				t.Errorf("iSCSI: UnsupportedCapabilities(%v) = %q, does not name %s", c.caps, got, n)
			}
		}
	}

	withBuild(t, NFS)
	if got := UnsupportedCapabilities(list{mount(mnmw, "xfs"), mount(snw, "ext4"), mount(mnro, "")}); got != "" {
		t.Errorf("NFS: a list of multi-node modes and two types: %q", got)
	}
	if got := UnsupportedCapabilities(list{mount(snw, ""), block(mnmw)}); !strings.Contains(got, "block") {
		t.Errorf("NFS: a block capability: %q", got)
	}
}

// A capability with neither a mount nor a block type has no access type,
// which the specification requires.
func TestNoAccessType(t *testing.T) {
	if !NoAccessType(&csi.VolumeCapability{AccessMode: &csi.VolumeCapability_AccessMode{Mode: snw}}) || !NoAccessType(nil) {
		t.Error("a capability without an access type has one")
	}
	if NoAccessType(mount(snw, "")) || NoAccessType(block(snw)) {
		t.Error("a mount or a block capability has no access type")
	}
}

// The key blocksize of the iscsi section takes a number of bytes: 64K,
// which JovianDSS takes, does not parse, and the configuration fails
// (question 105).
func TestBlockSizeKey(t *testing.T) {
	read := func(text string) (JovianDSSCfg, error) {
		path := filepath.Join(t.TempDir(), "cfg.yaml")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		var cfg JovianDSSCfg
		return cfg, SetupConfig(path, &cfg)
	}
	if cfg, err := read("iscsi:\n  blocksize: 16384\n"); err != nil || cfg.ISCSIEndpointCfg.BlockSize != 16384 {
		t.Errorf("blocksize 16384: %v, error %v", cfg.ISCSIEndpointCfg, err)
	}
	if cfg, err := read("iscsi:\n  iqn: iqn.csi.2019-04\n"); err != nil || cfg.ISCSIEndpointCfg.BlockSize != 0 {
		t.Errorf("no blocksize: %v, error %v; want 0, which the setup reads as 64 KiB", cfg.ISCSIEndpointCfg, err)
	}
	if _, err := read("iscsi:\n  blocksize: 64K\n"); err == nil {
		t.Error("blocksize 64K parsed")
	}
}
