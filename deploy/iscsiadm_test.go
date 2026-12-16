/*
Copyright (c) 2026 Open-E, Inc.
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

package deploy

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// wrapper is the image's iscsiadm: a bash script that runs the host's
// iscsiadm through chroot or nsenter.
const wrapper = "container/scripts/iscsiadm"

// usualPaths are the paths the wrapper tries, in its order, when
// ISCSIADM_HOST_PATH is not set; the last is the path on Talos.
var usualPaths = []string{"/usr/sbin/iscsiadm", "/sbin/iscsiadm", "/usr/local/sbin/iscsiadm"}

// bashOf is the path of bash; the test is skipped without it.
func bashOf(t *testing.T) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash to run the wrapper with")
	}
	return bash
}

// fakeRoot makes a folder that stands for the root of a host: files are
// the executables it holds, mode 0755, unless mode gives another; links
// are relative symbolic links.
func fakeRoot(t *testing.T, files map[string]os.FileMode, links map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for path, mode := range files {
		p := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if mode == 0 {
			mode = 0o755
		}
		if err := os.WriteFile(p, []byte("not to be run\n"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
	for path, target := range links {
		p := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// hostPathEnv is the environment of a run: PATH alone, and
// ISCSIADM_HOST_PATH when set is not nil.
func hostPathEnv(path string, set *string) []string {
	env := []string{"PATH=" + path}
	if set != nil {
		env = append(env, "ISCSIADM_HOST_PATH="+*set)
	}
	return env
}

func str(s string) *string { return &s }

// The lookup of the wrapper, host_iscsiadm, run on its own under a root
// that the test makes: ISCSIADM_HOST_PATH when it is set, taken as it is;
// when it is not set, or empty, the first of /usr/sbin/iscsiadm,
// /sbin/iscsiadm and /usr/local/sbin/iscsiadm that is executable under the
// root, a link that stays in the root counted; and when there is none, a
// failure whose message names the paths tried and the variable (question
// 33; Testing step 23). The part of the wrapper before its case statement
// runs with an empty PATH: it runs no command.
func TestWrapperFindsIscsiadm(t *testing.T) {
	bash := bashOf(t)
	raw, err := os.ReadFile(wrapper)
	if err != nil {
		t.Fatal(err)
	}
	head, _, found := strings.Cut(string(raw), "\ncase ")
	if !found || !strings.Contains(head, "host_iscsiadm()") {
		t.Fatalf("%s: no function host_iscsiadm before a case statement", wrapper)
	}
	lookup := head + "\nhost_iscsiadm \"$1\"\n"
	noCommands := t.TempDir()

	for _, c := range []struct {
		what  string
		set   *string // ISCSIADM_HOST_PATH; nil: not set
		files map[string]os.FileMode
		links map[string]string
		want  string // the path printed; "" for a failure
	}{
		{"the variable names a path the root does not hold: taken as it is",
			str("/opt/iscsi/iscsiadm"), map[string]os.FileMode{"/usr/sbin/iscsiadm": 0}, nil, "/opt/iscsi/iscsiadm"},
		{"the variable names the path on Talos, and the root holds nothing",
			str("/usr/local/sbin/iscsiadm"), nil, nil, "/usr/local/sbin/iscsiadm"},
		{"all three usual paths: the first",
			nil, map[string]os.FileMode{"/usr/sbin/iscsiadm": 0, "/sbin/iscsiadm": 0, "/usr/local/sbin/iscsiadm": 0}, nil, "/usr/sbin/iscsiadm"},
		{"the second and the third: the second",
			nil, map[string]os.FileMode{"/sbin/iscsiadm": 0, "/usr/local/sbin/iscsiadm": 0}, nil, "/sbin/iscsiadm"},
		{"the path on Talos alone",
			nil, map[string]os.FileMode{"/usr/local/sbin/iscsiadm": 0}, nil, "/usr/local/sbin/iscsiadm"},
		{"a file that is not executable is passed over",
			nil, map[string]os.FileMode{"/usr/sbin/iscsiadm": 0o644, "/usr/local/sbin/iscsiadm": 0}, nil, "/usr/local/sbin/iscsiadm"},
		{"a link that stays in the root",
			nil, map[string]os.FileMode{"/opt/open-iscsi/iscsiadm": 0}, map[string]string{"/sbin/iscsiadm": "../opt/open-iscsi/iscsiadm"}, "/sbin/iscsiadm"},
		{"an empty variable counts as not set",
			str(""), map[string]os.FileMode{"/sbin/iscsiadm": 0}, nil, "/sbin/iscsiadm"},
		{"an empty root: none",
			nil, nil, nil, ""},
		{"iscsiadm at a path the wrapper does not try: none",
			nil, map[string]os.FileMode{"/usr/bin/iscsiadm": 0, "/usr/sbin/iscsiadm": 0o644}, nil, ""},
	} {
		root := fakeRoot(t, c.files, c.links)
		cmd := exec.Command(bash, "-c", lookup, "host_iscsiadm", root)
		cmd.Env = hostPathEnv(noCommands, c.set)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		if c.want != "" {
			if code != 0 || stdout.String() != c.want+"\n" || stderr.Len() != 0 {
				t.Errorf("%s: exit %d, printed %q, error %q; want %s", c.what, code, stdout.String(), stderr.String(), c.want)
			}
			continue
		}
		if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), strings.Join(usualPaths, " ")) ||
			!strings.Contains(stderr.String(), "ISCSIADM_HOST_PATH") {
			t.Errorf("%s: exit %d, printed %q, error %q; want exit 1 and an error that names %q and ISCSIADM_HOST_PATH",
				c.what, code, stdout.String(), stderr.String(), usualPaths)
		}
	}
}

// fakeTool is a chroot, an nsenter or a pgrep that only records its
// process ID and its arguments, in $FAKE_LOG/<name>. chroot and nsenter
// print a line and exit with $FAKE_EXIT; pgrep prints $FAKE_PID, and
// fails when it is empty, as pgrep does when no process matches. Bash
// runs it, and it uses builtins only.
const fakeTool = `
name=${0##*/}
{ printf '%s\n' "$$" "$#"; printf '%s\0' "$@"; } > "$FAKE_LOG/$name"
if [[ $name == pgrep ]]; then
  [[ -n $FAKE_PID ]] || exit 1
  printf '%s\n' "$FAKE_PID"
  exit 0
fi
printf 'the output of %s\n' "$name"
exit "${FAKE_EXIT:-0}"
`

// wrapperRun is what a run of the whole wrapper did.
type wrapperRun struct {
	pid            int // the wrapper's process
	code           int
	stdout, stderr string
	calls          map[string][]string // the arguments of each fake tool that ran
	pids           map[string]int      // the process of each fake tool that ran
}

// runWrapper runs the whole wrapper with bash and the arguments given.
// Its PATH holds the fake chroot, nsenter and pgrep alone, so it runs no
// host tool; env adds ISCSIADM_HOST_* and the fakes' settings.
func runWrapper(t *testing.T, env []string, args ...string) wrapperRun {
	t.Helper()
	bash := bashOf(t)
	bin, log := t.TempDir(), t.TempDir()
	for _, name := range []string{"chroot", "nsenter", "pgrep"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!"+bash+"\n"+fakeTool), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(bash, append([]string{wrapper}, args...)...)
	cmd.Env = append([]string{"PATH=" + bin, "FAKE_LOG=" + log}, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	run := wrapperRun{pid: cmd.Process.Pid, calls: map[string][]string{}, pids: map[string]int{}}
	err := cmd.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		run.code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	for _, name := range []string{"chroot", "nsenter", "pgrep"} {
		raw, err := os.ReadFile(filepath.Join(log, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		pid, rest, _ := strings.Cut(string(raw), "\n")
		n, rest, _ := strings.Cut(rest, "\n")
		run.pids[name], _ = strconv.Atoi(pid)
		count, _ := strconv.Atoi(n)
		var got []string
		if count > 0 {
			got = strings.Split(strings.TrimSuffix(rest, "\x00"), "\x00")
		}
		run.calls[name] = got
	}
	return run
}

// The whole wrapper, run with fake tools. The chroot strategy, the default,
// runs chroot /host with the path that ISCSIADM_HOST_PATH gives and the
// arguments as they came, by exec, so that the command the plugin stops is
// the host's tool; its exit code, such as chroot's 127 for a path the host
// does not hold, is the wrapper's (Testing step 23). Without the variable,
// and with no iscsiadm under /host, it fails with the paths it tried and
// runs nothing. The nsenter strategy takes the oldest iscsid process,
// pgrep -o, fails when there is none, and enters its namespaces with the
// path that the variable gives or, without it, the first usual path under
// the root of that process (questions 33 and 68;
// impl_plugin_node_commands_bound_by_their_call for the exec).
func TestWrapperRunsTheHostsIscsiadm(t *testing.T) {
	args := []string{"-m", "session", "-P", "3", "a b"}
	set := "ISCSIADM_HOST_PATH=/opt/iscsi/iscsiadm"

	for _, c := range []struct {
		what string
		env  []string
		code int
	}{
		{"the default strategy", []string{set}, 0},
		{"chroot, named", []string{"ISCSIADM_HOST_STRATEGY=chroot", set}, 0},
		{"chroot, which fails", []string{set, "FAKE_EXIT=127"}, 127},
	} {
		run := runWrapper(t, c.env, args...)
		want := append([]string{"/host", "/opt/iscsi/iscsiadm"}, args...)
		if run.code != c.code || !reflect.DeepEqual(run.calls["chroot"], want) || run.pids["chroot"] != run.pid ||
			run.stdout != "the output of chroot\n" || len(run.calls) != 1 {
			t.Errorf("%s: %+v; want chroot %q run by exec in the wrapper's process %d, exit %d, and nothing else",
				c.what, run, want, run.pid, c.code)
		}
	}

	if _, err := os.Stat("/host"); err == nil {
		t.Log("this host has a /host: the chroot strategy without the variable is not run")
	} else {
		run := runWrapper(t, nil, args...)
		if run.code != 1 || len(run.calls) != 0 || !strings.Contains(run.stderr, strings.Join(usualPaths, " ")) {
			t.Errorf("chroot without the variable, no /host: %+v; want exit 1, no command and the paths tried", run)
		}
	}

	run := runWrapper(t, []string{"ISCSIADM_HOST_STRATEGY=nsenter", set}, args...)
	if run.code != 1 || !strings.Contains(run.stderr, "iscsid") || run.calls["nsenter"] != nil ||
		!reflect.DeepEqual(run.calls["pgrep"], []string{"-o", "iscsid"}) {
		t.Errorf("nsenter, no iscsid: %+v; want pgrep -o iscsid, exit 1, an error that names iscsid and no nsenter", run)
	}

	run = runWrapper(t, []string{"ISCSIADM_HOST_STRATEGY=nsenter", set, "FAKE_PID=4242", "FAKE_EXIT=5"}, args...)
	want := append([]string{"--mount=/proc/4242/ns/mnt", "--net=/proc/4242/ns/net", "--", "/opt/iscsi/iscsiadm"}, args...)
	if run.code != 5 || !reflect.DeepEqual(run.calls["nsenter"], want) || run.pids["nsenter"] != run.pid ||
		!reflect.DeepEqual(run.calls["pgrep"], []string{"-o", "iscsid"}) || run.calls["chroot"] != nil {
		t.Errorf("nsenter, iscsid 4242: %+v; want nsenter %q run by exec in the wrapper's process %d, exit 5", run, want, run.pid)
	}

	// Without the variable the paths are tried under /proc/<pid>/root. The
	// fake pgrep names, in place of a pid, a path that leads from /proc to
	// a folder of the test, whose root holds the path on Talos alone.
	if _, err := os.Stat("/proc"); err != nil {
		t.Log("no /proc: the nsenter strategy without the variable is not run")
		return
	}
	iscsid := filepath.Join(t.TempDir(), "iscsid")
	root := filepath.Join(iscsid, "root")
	if err := os.MkdirAll(filepath.Join(root, "usr", "local", "sbin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "usr", "local", "sbin", "iscsiadm"), []byte("not to be run\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	pid := ".." + iscsid
	run = runWrapper(t, []string{"ISCSIADM_HOST_STRATEGY=nsenter", "FAKE_PID=" + pid}, args...)
	want = append([]string{"--mount=/proc/" + pid + "/ns/mnt", "--net=/proc/" + pid + "/ns/net", "--", "/usr/local/sbin/iscsiadm"}, args...)
	if run.code != 0 || !reflect.DeepEqual(run.calls["nsenter"], want) || run.pids["nsenter"] != run.pid {
		t.Errorf("nsenter without the variable, iscsid's root holding the path on Talos: %+v; want nsenter %q", run, want)
	}
}
