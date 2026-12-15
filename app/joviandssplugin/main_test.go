package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// TestRunMain runs main in a process of its own, with the arguments and the
// build that the tests of main give it; it does nothing in the run of the
// tests themselves.
func TestRunMain(t *testing.T) {
	args, ok := os.LookupEnv("JOVIANDSS_MAIN_ARGS")
	if !ok {
		t.Skip("main runs in a process of its own, started by the tests of main")
	}
	jcom.PluginProtocolCompileString = os.Getenv("JOVIANDSS_MAIN_BUILD")
	os.Args = append([]string{"joviandssplugin"}, strings.Split(args, "\n")...)
	main()
	// main returns only to serve no more
	os.Exit(0)
}

// runMain runs main with args in the build, and returns its status and its
// output.
func runMain(t *testing.T, build string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRunMain$")
	cmd.Env = append(os.Environ(), "JOVIANDSS_MAIN_ARGS="+strings.Join(args, "\n"), "JOVIANDSS_MAIN_BUILD="+build,
		"KUBERNETES_SERVICE_HOST=")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		t.Fatalf("main with %q does not end: %s", args, out)
	case errors.As(err, &exit):
		return exit.ExitCode(), string(out)
	case err != nil:
		t.Fatalf("main with %q: %v", args, err)
	}
	return 0, string(out)
}

// configFile writes a configuration that the controller would take, with
// the sections of change in place of its own, a section of "" left out, and
// returns its path. The appliance's address is one that no host has, and
// the setup sends it nothing.
func configFile(t *testing.T, change map[string]string) string {
	t.Helper()
	sections := map[string]string{
		"pool":     "pool: Pool-0\n",
		"endpoint": "endpoint:\n  addrs: [192.0.2.1]\n  port: 82\n  prot: https\n  user: admin\n  pass: admin\n  insecure: true\n",
		"iscsi":    "iscsi:\n  iqn: iqn.csi.2019-04\n",
		"nfs":      "nfs:\n  addrs: [192.0.2.1]\n",
	}
	for k, v := range change {
		sections[k] = v
	}
	text := "loglevel: Warn\n" + sections["pool"] + sections["endpoint"] + sections["iscsi"] + sections["nfs"]
	path := filepath.Join(t.TempDir(), "cfg.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A setup that fails ends the process with a status other than 0 and one
// line that names the setting, and with no trace of a panic: a controller
// without --config, a configuration that does not parse, a build that is
// neither iSCSI nor NFS, and each fault of the controller's setup (Testing
// step 26; questions 12, 35, 57 and 105). The NFS driver's setup drops
// the error of its REST client, as the item leaves it (question 13), so
// the faults of the REST settings are those of the iSCSI build.
func TestFailedSetupEndsTheProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the plugin in processes of their own")
	}
	listen := []string{"-soc-type", "tcp", "-csi-address", "127.0.0.1:0"}
	cfgArgs := func(change map[string]string) []string {
		return append([]string{"-controller", "-config", configFile(t, change)}, listen...)
	}
	for _, c := range []struct {
		what  string
		build string
		args  []string
		words []string
	}{
		{"a controller without --config", "iscsi", append([]string{"-controller"}, listen...), []string{"--config"}},
		{"a configuration that does not parse", "iscsi", cfgArgs(map[string]string{"iscsi": "iscsi:\n  blocksize: 64K\n"}), []string{"Unable to process config", "64K"}},
		{"a build that is neither", "smb", append([]string{"-identity"}, listen...), []string{"Unable to start", "driver type"}},
		{"a socket that cannot be listened on", "iscsi", []string{"-identity", "-soc-type", "bogus", "-csi-address", "x"}, []string{"Unable to start", "bogus"}},
		{"blocksize 5000", "iscsi", cfgArgs(map[string]string{"iscsi": "iscsi:\n  blocksize: 5000\n"}), []string{"Unable to start", "iscsi.blocksize", "5000"}},
		{"no iscsi section", "iscsi", cfgArgs(map[string]string{"iscsi": ""}), []string{"Unable to start", "iscsi"}},
		{"no nfs section", "nfs", cfgArgs(map[string]string{"nfs": ""}), []string{"Unable to start", "NFS"}},
		{"an iqn that no target takes", "iscsi", cfgArgs(map[string]string{"iscsi": "iscsi:\n  iqn: IQN_X\n"}), []string{"Unable to start", "iscsi.iqn"}},
		{"prot http", "iscsi", cfgArgs(map[string]string{"endpoint": "endpoint:\n  addrs: [192.0.2.1]\n  prot: http\n"}), []string{"Unable to start", "prot"}},
		{"no addrs", "iscsi", cfgArgs(map[string]string{"endpoint": "endpoint:\n  prot: https\n"}), []string{"Unable to start", "addrs"}},
		{"a pool of 13 characters", "iscsi", cfgArgs(map[string]string{"pool": "pool: Pool-01234567\n"}), []string{"Unable to start", "Pool-01234567", "12"}},
	} {
		code, out := runMain(t, c.build, c.args...)
		if code == 0 {
			t.Errorf("%s: the process ends with status 0: %s", c.what, out)
		}
		for _, w := range c.words {
			if !strings.Contains(out, w) {
				t.Errorf("%s: the output does not name %s: %s", c.what, w, out)
			}
		}
		if strings.Count(out, "Unable to start") > 1 || strings.Contains(out, "panic:") || strings.Contains(out, "goroutine ") {
			t.Errorf("%s: the output: %s", c.what, out)
		}
		// the error is logged once: the setup logs it nowhere else
		for _, once := range []string{"iscsi.blocksize", "iscsi.iqn", "Pool-01234567"} {
			if n := strings.Count(out, once); n > 1 {
				t.Errorf("%s: the output names %s %d times: %s", c.what, once, n, out)
			}
		}
	}
}
