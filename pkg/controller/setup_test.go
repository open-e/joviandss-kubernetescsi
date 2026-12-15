package controller

import (
	"path/filepath"
	"strings"
	"testing"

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
