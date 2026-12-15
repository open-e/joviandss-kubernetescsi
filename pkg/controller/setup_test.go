package controller

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// The iscsi.iqn setting is the beginning of every target name the plugin
// builds, <prefix>:<64 hex digits>. It is checked once against the rule for
// target names: lower case, digits, ".", ":" and "-", and 220 characters at
// most for the whole name.
func TestIQNPrefix(t *testing.T) {
	for _, prefix := range []string{
		"iqn.csi.2019-04", // the default
		"iqn.2026-11.com.example:storage",
		"a",
		"iqn." + strings.Repeat("a", 151), // 155 + 1 + 64 = 220
	} {
		if err := checkIQNPrefix(prefix); err != nil {
			t.Errorf("the prefix %q is refused: %v", prefix, err)
		}
	}
	for what, prefix := range map[string]string{
		"upper case":             "iqn.CSI.2019-04",
		"an underscore":          "iqn.csi_2019",
		"a space":                "iqn.csi 2019",
		"a slash":                "iqn.csi/2019",
		"a dot at the end":       "iqn.csi.",
		"a colon at the end":     "iqn.csi:",
		"a dash at the start":    "-iqn.csi",
		"nothing":                "",
		"too long with the hash": "iqn." + strings.Repeat("a", 152),
	} {
		err := checkIQNPrefix(prefix)
		if err == nil || status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "iscsi.iqn") {
			t.Errorf("%s: the prefix %q: error %v, want one that names iscsi.iqn", what, prefix, err)
		}
	}
}

// The setup refuses a pool of more than 12 characters, in both builds,
// with an error that names the pool and the limit, and takes one of 12; it
// sends no request (question 57).
func TestPoolNameCheckedAtStart(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "") // not in a cluster: no client of nodes
	app := newFakeJovian(t)
	saved := jcom.PluginProtocol
	t.Cleanup(func() { jcom.PluginProtocol = saved })
	for _, build := range []jcom.StorageAccessProtocolType{jcom.ISCSI, jcom.NFS} {
		jcom.PluginProtocol = build
		for pool, ok := range map[string]bool{"Pool-0": true, "Pool-0123456": true, "Pool-01234567": false} {
			cfg := jcom.JovianDSSCfg{
				LLevel: "Error", LDest: filepath.Join(t.TempDir(), "log"), Pool: pool,
				RestEndpointCfg:  app.cfg,
				ISCSIEndpointCfg: &jcom.ISCSIEndpointCfg{},
				NFSEndpointCfg:   &jcom.NFSEndpointCfg{},
			}
			var cp ControllerPlugin
			err := SetupControllerPlugin(&cp, &cfg)
			switch {
			case ok && (err != nil || cp.pool != pool):
				t.Errorf("%s: the pool %q is refused: %v", build, pool, err)
			case !ok && (status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), pool) || !strings.Contains(err.Error(), "12")):
				t.Errorf("%s: the pool %q: error %v, want one that names the pool and 12", build, pool, err)
			}
		}
	}
	if got := app.sent(); len(got) != 0 {
		t.Errorf("the setup sent %q", got)
	}
}

// Each fault of the setup returns an error that names its setting, and
// the setup neither panics nor makes the controller: an iSCSI build
// without an iscsi section, an NFS build without an nfs section, a
// blocksize that JovianDSS does not take, an iscsi.iqn that no target
// name takes, a REST setting that the REST client refuses, a pool of 13
// characters. The faults send JovianDSS nothing; a blocksize that it takes
// is the one the controller and its driver use, and none set is 64 KiB
// (Testing step 26; questions 12, 35, 57 and 105).
func TestSetupFaultsNameTheirSetting(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	app := newFakeJovian(t)
	saved := jcom.PluginProtocol
	t.Cleanup(func() { jcom.PluginProtocol = saved })
	base := func() jcom.JovianDSSCfg {
		return jcom.JovianDSSCfg{LLevel: "Error", LDest: filepath.Join(t.TempDir(), "log"), Pool: "Pool-0",
			RestEndpointCfg: app.cfg, ISCSIEndpointCfg: &jcom.ISCSIEndpointCfg{}, NFSEndpointCfg: &jcom.NFSEndpointCfg{}}
	}
	for _, c := range []struct {
		what   string
		build  jcom.StorageAccessProtocolType
		change func(cfg *jcom.JovianDSSCfg)
		words  []string
	}{
		{"no iscsi section", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.ISCSIEndpointCfg = nil }, []string{"iscsi"}},
		{"no nfs section", jcom.NFS, func(cfg *jcom.JovianDSSCfg) { cfg.NFSEndpointCfg = nil }, []string{"NFS"}},
		{"blocksize 5000", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.ISCSIEndpointCfg.BlockSize = 5000 }, []string{"iscsi.blocksize", "5000", "4096", "1048576"}},
		{"blocksize -1", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.ISCSIEndpointCfg.BlockSize = -1 }, []string{"iscsi.blocksize", "-1"}},
		{"blocksize 2 MiB", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.ISCSIEndpointCfg.BlockSize = 2 << 20 }, []string{"iscsi.blocksize"}},
		{"an iqn in upper case", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.ISCSIEndpointCfg.Iqn = "iqn.CSI" }, []string{"iscsi.iqn"}},
		{"prot http", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.RestEndpointCfg.Prot = "http" }, []string{"prot"}},
		{"no addrs", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.RestEndpointCfg.Addrs = nil }, []string{"addrs"}},
		{"an idletimeout that is no duration", jcom.ISCSI, func(cfg *jcom.JovianDSSCfg) { cfg.RestEndpointCfg.IdleTimeOut = "soon" }, []string{"idletimeout"}},
		{"a pool of 13 characters", jcom.NFS, func(cfg *jcom.JovianDSSCfg) { cfg.Pool = "Pool-01234567" }, []string{"Pool-01234567", "12"}},
	} {
		jcom.PluginProtocol = c.build
		cfg := base()
		c.change(&cfg)
		var cp ControllerPlugin
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: the setup panics: %v", c.what, r)
				}
			}()
			err = SetupControllerPlugin(&cp, &cfg)
		}()
		if err == nil {
			t.Errorf("%s: the setup succeeds", c.what)
			continue
		}
		for _, w := range c.words {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q does not name %s", c.what, err.Error(), w)
			}
		}
	}

	jcom.PluginProtocol = jcom.ISCSI
	for set, want := range map[int64]int64{0: 65536, 4096: 4096, 1 << 20: 1 << 20} {
		cfg := base()
		cfg.ISCSIEndpointCfg.BlockSize = set
		var cp ControllerPlugin
		if err := SetupControllerPlugin(&cp, &cfg); err != nil || cp.blockSize != want || cp.iqnPrefix != jcom.DefaultIqnPrefix {
			t.Errorf("blocksize %d: block size %d, prefix %q, error %v; want %d", set, cp.blockSize, cp.iqnPrefix, err, want)
			continue
		}
		if got := app.sent(); len(got) != 0 {
			t.Errorf("the setup sent %q", got)
		}
		// the driver sends the block size the setup chose
		app.zvols("v_new")
		if _, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps()}); err != nil {
			t.Errorf("blocksize %d: CreateVolume: %v", set, err)
		}
		for _, r := range app.requestsSent() {
			if r.Method == "POST" && r.Body["blocksize"] != float64(want) {
				t.Errorf("blocksize %d: the create sent %v", set, r.Body)
			}
		}
	}
}

// A controller whose configuration has no idletimeout starts, in both
// builds, and serves its requests: the REST client takes 120 s, where
// an empty key failed the setup of the iSCSI build and every request of
// the NFS build (question 11; Testing step 19).
func TestSetupWithoutIdleTimeoutServes(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	saved := jcom.PluginProtocol
	t.Cleanup(func() { jcom.PluginProtocol = saved })
	for _, build := range []jcom.StorageAccessProtocolType{jcom.ISCSI, jcom.NFS} {
		app := newFakeJovian(t)
		if build == jcom.ISCSI {
			app.zvols("v_new")
		} else {
			pool := app.nasVolumes("v_new")
			app.on("POST", "/nas-volumes", func(r applianceRequest) (int, interface{}) {
				pool.put(r.Body["name"].(string), "1073741824", "")
				return 201, nil
			})
		}
		jcom.PluginProtocol = build
		cfg := jcom.JovianDSSCfg{LLevel: "Error", LDest: filepath.Join(t.TempDir(), "log"), Pool: "Pool-0",
			RestEndpointCfg: app.cfg, ISCSIEndpointCfg: &jcom.ISCSIEndpointCfg{}, NFSEndpointCfg: &jcom.NFSEndpointCfg{}}
		cfg.RestEndpointCfg.IdleTimeOut = ""
		var cp ControllerPlugin
		if err := SetupControllerPlugin(&cp, &cfg); err != nil {
			t.Errorf("%s without idletimeout: the setup fails: %v", build, err)
			continue
		}
		rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: capRange(gib, gib), VolumeCapabilities: caps()})
		if err != nil || rsp.Volume.VolumeId != "v_new" {
			t.Errorf("%s without idletimeout: CreateVolume: %v, error %v", build, rsp, err)
		}
		posts := 0
		for _, r := range app.requestsSent() {
			if r.Method == "POST" {
				posts++
			}
		}
		if posts == 0 {
			t.Errorf("%s without idletimeout: no create reached JovianDSS", build)
		}
	}
}
