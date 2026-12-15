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

package node

// The fakes of the node's tests. A test runs no tool of the machine and reads
// none of its storage: every command that the node runs is a fake, and the
// mount tables, the host's /dev, /sys and /proc are files in a temporary
// directory.
//
// A fake command is a real process, so that the node meets the exit status,
// the output, the process group and the end of a call as it meets them on a
// host: the test binary starts itself in place of the tool (TestMain), prints
// the output that the test gave it and ends with the exit status that the
// test gave it. The test decides the reply when the node makes the command,
// in its own process.
//
// fakeRunner holds the replies of the tools, and the calls in their order.
// fakeHost stands for the host of the node plugin: its iSCSI sessions and
// node records, the disks of its sessions under /host/dev and /host/sys, and
// the mount tables of the node and of the host. Its fake tools, iscsiadm,
// mount, umount, blkid, fsck, mkfs.ext4, blockdev, dumpe2fs and resize2fs,
// change it as the real ones change a host. A test that wants a tool to fail
// sets intercept.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
	mount "k8s.io/mount-utils"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// fakeCommandEnv carries the reply of a fake command to the process that
// gives it.
const fakeCommandEnv = "JOVIANDSS_NODE_TEST_FAKE_COMMAND"

// fakeCommandBinary is the test binary, which a fake command runs.
var fakeCommandBinary string

func TestMain(m *testing.M) {
	if spec, ok := os.LookupEnv(fakeCommandEnv); ok {
		os.Exit(fakeCommandProcess(spec))
	}
	var err error
	if fakeCommandBinary, err = os.Executable(); err != nil {
		fmt.Fprintln(os.Stderr, "the test binary cannot be found:", err)
		os.Exit(2)
	}
	os.Exit(m.Run())
}

// fakeCommandProcess is the process of a fake command: it prints the output
// of its reply and ends with its exit status. A reply that hangs runs until
// its call kills it; with Child it first starts a child that hangs as well,
// in its process group, and holds its output open.
func fakeCommandProcess(spec string) int {
	var r fakeReply
	if err := json.Unmarshal([]byte(spec), &r); err != nil {
		fmt.Fprintln(os.Stderr, "fake command:", err)
		return 127
	}
	os.Stdout.WriteString(r.Out)
	if r.Child {
		self, _ := os.Executable()
		child := exec.Command(self)
		child.Env = append(os.Environ(), fakeCommandEnv+`={"Hang":true}`)
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "fake command: child:", err)
			return 127
		}
	}
	if r.Hang {
		time.Sleep(24 * time.Hour)
	}
	return r.Exit
}

// fakeCall is a command that the node ran.
type fakeCall struct {
	Name string
	Args []string
}

func (c fakeCall) String() string {
	return strings.Join(append([]string{c.Name}, c.Args...), " ")
}

// fakeReply is what a fake command does.
type fakeReply struct {
	Out   string `json:",omitempty"` // its output
	Exit  int    `json:",omitempty"` // its exit status
	Hang  bool   `json:",omitempty"` // it runs until its call ends it
	Child bool   `json:",omitempty"` // with Hang: it leaves a child in its group

	Missing bool `json:"-"` // the tool cannot be run at all
}

// fakeRunner puts a fake of each tool in place of the node's commands, and
// keeps the calls. A command of a tool that the test has no fake of fails
// the test, and exits with 127.
type fakeRunner struct {
	t       *testing.T
	missing string // a directory that does not exist

	mu    sync.Mutex
	calls []fakeCall
	tools map[string]func(args []string) fakeReply
}

func newFakeRunner(t *testing.T) *fakeRunner {
	t.Helper()
	r := &fakeRunner{t: t, missing: filepath.Join(t.TempDir(), "missing"),
		tools: map[string]func([]string) fakeReply{}}
	saved := execCommand
	execCommand = r.command
	t.Cleanup(func() { execCommand = saved })
	return r
}

// on sets the fake of a tool.
func (r *fakeRunner) on(name string, tool func(args []string) fakeReply) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools[name] = tool
}

// command stands for exec.CommandContext.
func (r *fakeRunner) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	r.mu.Lock()
	r.calls = append(r.calls, fakeCall{Name: name, Args: append([]string(nil), args...)})
	tool := r.tools[name]
	r.mu.Unlock()

	reply := fakeReply{Out: name + ": no fake of this tool\n", Exit: 127}
	if tool == nil {
		r.t.Errorf("the node ran %s, and the test has no fake of %s", fakeCall{name, args}, name)
	} else {
		reply = tool(args)
	}
	if reply.Missing {
		return exec.CommandContext(ctx, filepath.Join(r.missing, name), args...)
	}
	spec, err := json.Marshal(reply)
	if err != nil {
		r.t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, fakeCommandBinary)
	cmd.Args = append([]string{name}, args...)
	cmd.Env = append(os.Environ(), fakeCommandEnv+"="+string(spec))
	return cmd
}

// ran returns the calls so far.
func (r *fakeRunner) ran() []fakeCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]fakeCall(nil), r.calls...)
}

// ranOf returns the calls of the tools named, as lines.
func (r *fakeRunner) ranOf(names ...string) (lines []string) {
	for _, c := range r.ran() {
		if slices.Contains(names, c.Name) {
			lines = append(lines, c.String())
		}
	}
	return lines
}

// forget drops the calls so far.
func (r *fakeRunner) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = nil
}

// fakeVolume is the data of a target's LUN on the appliance, which every
// session to the target shows as a disk of its own.
type fakeVolume struct {
	fs     string // the file system that a probe reads, "" for none
	pttype string // a partition table, which a probe reads as well
	size   int64  // the size of the disk
	fsSize int64  // the size of its file system
}

// fakeSession is an iSCSI session of the host.
type fakeSession struct {
	sid    int
	portal string
	target string
	disk   *fakeDisk
}

// fakeDisk is a disk of the host: a SCSI disk of a session, or one that no
// session holds.
type fakeDisk struct {
	name         string // sdb, the name under /dev
	major, minor int
	anon         int // the minor of the device number 0:anon that btrfs shows
	lun          string
	target       string // "" for a disk of no session
	vol          *fakeVolume
	file         string // its file under the host's /dev
	ino          uint64
	gone         bool
	sysBlock     string // its entry in /sys/dev/block
	devices      string // the directory of its device under /sys/devices
}

// fakeMount is an entry of a mount table.
type fakeMount struct {
	ID, Parent   int
	Major, Minor int
	Root         string
	Point        string // as it is, the table holds it escaped
	Opts         string // the options of the mount
	FsType       string
	Source       string
	Super        string // the options of its file system
}

// fakeTable is a mount table, as /proc/<pid>/mountinfo shows it.
type fakeTable struct {
	file   string
	nextID int
	mounts []*fakeMount
}

// fakeHost is the host of a node plugin.
type fakeHost struct {
	t    *testing.T
	root string
	run  *fakeRunner

	// intercept, when set, answers a fake command in place of the fake
	// tool, when it returns true.
	intercept func(c fakeCall) (fakeReply, bool)

	mu        sync.Mutex
	volumes   map[string]*fakeVolume
	records   map[[2]string]bool // portal, target
	sessions  []*fakeSession
	disks     []*fakeDisk
	nextSID   int
	nextDisk  int
	nextAnon  int
	node      fakeTable // /proc/self/mountinfo of the node plugin
	host      fakeTable // /host/proc/1/mountinfo
	sysDevice string    // /host/sys/devices
}

// newFakeHost makes a host with no session, no record and no disk, whose
// mount tables hold their root alone, and points the node's paths and its
// commands at it. The build is iSCSI, with the default IQN prefix.
func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()
	root := t.TempDir()
	h := &fakeHost{t: t, root: root, run: newFakeRunner(t),
		volumes: map[string]*fakeVolume{}, records: map[[2]string]bool{}, nextSID: 1}

	paths := map[*string]string{
		&hostDev:        filepath.Join(root, "host/dev"),
		&hostSysBlock:   filepath.Join(root, "host/sys/dev/block"),
		&hostSysSession: filepath.Join(root, "host/sys/class/iscsi_session"),
		&nodeMountInfo:  filepath.Join(root, "proc/self/mountinfo"),
		&hostMountInfo:  filepath.Join(root, "host/proc/1/mountinfo"),
		&hostProc:       filepath.Join(root, "host/proc"),
	}
	for v, p := range paths {
		saved := *v
		*v = p
		t.Cleanup(func() { *v = saved })
	}
	h.sysDevice = filepath.Join(root, "host/sys/devices")
	for _, dir := range []string{hostDev + "/disk/by-path", hostSysBlock, hostSysSession,
		filepath.Dir(nodeMountInfo), filepath.Dir(hostMountInfo), h.sysDevice} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.node = fakeTable{file: nodeMountInfo, nextID: 100}
	h.host = fakeTable{file: hostMountInfo, nextID: 500}
	// the root of each table: a file system on no disk
	h.node.mounts = []*fakeMount{{ID: 1, Parent: 0, Major: 0, Minor: 30, Root: "/", Point: "/",
		Opts: "rw,relatime", FsType: "overlay", Source: "overlay", Super: "rw"}}
	h.host.mounts = []*fakeMount{{ID: 2, Parent: 0, Major: 0, Minor: 31, Root: "/", Point: "/",
		Opts: "rw,relatime", FsType: "tmpfs", Source: "rootfs", Super: "rw"}}
	h.writeTables()

	savedID := stageBlockID
	stageBlockID = h.blockID
	t.Cleanup(func() { stageBlockID = savedID })
	savedProtocol, savedPrefix := jcom.PluginProtocol, jcom.IqnPrefix
	jcom.PluginProtocol, jcom.IqnPrefix = jcom.ISCSI, jcom.DefaultIqnPrefix
	t.Cleanup(func() { jcom.PluginProtocol, jcom.IqnPrefix = savedProtocol, savedPrefix })

	for name, tool := range map[string]func([]string) fakeReply{
		"iscsiadm":  h.iscsiadm,
		"mount":     h.mount,
		"umount":    h.umount,
		"blkid":     h.blkid,
		"fsck":      func([]string) fakeReply { return fakeReply{} },
		"mkfs.ext4": h.mkfs,
		"blockdev":  h.blockdev,
		"dumpe2fs":  h.dumpe2fs,
		"resize2fs": h.resize2fs,
	} {
		h.run.on(name, h.tool(name, tool))
	}
	return h
}

// tool runs intercept first, and then the fake tool under the host's lock.
func (h *fakeHost) tool(name string, fake func([]string) fakeReply) func([]string) fakeReply {
	return func(args []string) fakeReply {
		if h.intercept != nil {
			if r, ok := h.intercept(fakeCall{Name: name, Args: args}); ok {
				return r
			}
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		return fake(args)
	}
}

// plugin gives a node plugin on the host, with a mounter whose checks read
// the node's mount table.
func (h *fakeHost) plugin() *NodePlugin {
	l := log.New()
	l.SetOutput(io.Discard)
	return &NodePlugin{l: l.WithField("test", h.t.Name()), mounter: fakeMounter{h: h},
		volumesInProcess: map[string]bool{}}
}

// volume is the LUN 0 of a target, a blank disk of 1 GiB until a test or a
// format gives it a file system.
func (h *fakeHost) volume(target string) *fakeVolume {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.volumeLocked(target)
}

func (h *fakeHost) volumeLocked(target string) *fakeVolume {
	v := h.volumes[target]
	if v == nil {
		v = &fakeVolume{size: 1 << 30}
		h.volumes[target] = v
	}
	return v
}

// login gives the host a node record and a session of target at portal, as
// an earlier stage, or a login by hand, leaves them.
func (h *fakeHost) login(portal, target string) *fakeSession {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records[[2]string{portal, target}] = true
	return h.loginLocked(portal, target)
}

func (h *fakeHost) loginLocked(portal, target string) *fakeSession {
	s := &fakeSession{sid: h.nextSID, portal: portal, target: target}
	h.nextSID++
	h.sessions = append(h.sessions, s)
	s.disk = h.addDiskLocked(s, "0", h.volumeLocked(target))
	link := stageDevicePath(portal, target, "0")
	if err := os.Symlink("../../"+s.disk.name, link); err != nil {
		h.t.Fatal(err)
	}
	return s
}

// logout ends a session as a logout by hand does, and keeps its node
// record: a mount of its disk stays, and is stale.
func (h *fakeHost) logout(s *fakeSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sessions = slices.DeleteFunc(h.sessions, func(e *fakeSession) bool { return e == s })
	h.forgetLocked(s.disk)
}

// addLUN gives session s a disk of another LUN of its target, with data of
// its own.
func (h *fakeHost) addLUN(s *fakeSession, lun string) *fakeDisk {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.addDiskLocked(s, lun, &fakeVolume{fs: "ext4", size: 1 << 30, fsSize: 1 << 30})
}

// localDisk gives the host a disk that no iSCSI session holds.
func (h *fakeHost) localDisk() *fakeDisk {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.addDiskLocked(nil, "0", &fakeVolume{fs: "ext4", size: 1 << 30, fsSize: 1 << 30})
}

// addDiskLocked makes a disk of session s, LUN lun, or of no session: its
// file under /host/dev, with 1 MiB to read, and its entries in /host/sys.
func (h *fakeHost) addDiskLocked(s *fakeSession, lun string, vol *fakeVolume) *fakeDisk {
	h.nextDisk++
	d := &fakeDisk{name: "sd" + string(rune('a'+h.nextDisk)), major: 8, minor: 16 * h.nextDisk,
		lun: lun, vol: vol}
	h.nextAnon++
	d.anon = 40 + h.nextAnon
	d.file = filepath.Join(hostDev, d.name)
	f, err := os.Create(d.file)
	if err == nil {
		err = f.Truncate(1 << 20)
		f.Close()
	}
	var st unix.Stat_t
	if err == nil {
		err = unix.Stat(d.file, &st)
	}
	if err != nil {
		h.t.Fatal(err)
	}
	d.ino = st.Ino
	if s != nil {
		d.target = s.target
		host := 2 + s.sid
		d.devices = filepath.Join(h.sysDevice, "platform", fmt.Sprintf("host%d", host),
			fmt.Sprintf("session%d", s.sid), fmt.Sprintf("target%d:0:0", host), fmt.Sprintf("%d:0:0:%s", host, lun))
		session := filepath.Join(hostSysSession, fmt.Sprintf("session%d", s.sid))
		if err := os.MkdirAll(session, 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(session, "targetname"), []byte(s.target+"\n"), 0o644); err != nil {
			h.t.Fatal(err)
		}
	} else {
		d.devices = filepath.Join(h.sysDevice, "pci0000:00", fmt.Sprintf("0000:00:%02x.0", h.nextDisk),
			"virtio1", "host0", "target0:0:0", "0:0:0:"+lun)
	}
	block := filepath.Join(d.devices, "block", d.name)
	if err := os.MkdirAll(block, 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.Symlink("../..", filepath.Join(block, "device")); err != nil {
		h.t.Fatal(err)
	}
	d.sysBlock = filepath.Join(hostSysBlock, fmt.Sprintf("%d:%d", d.major, d.minor))
	if err := os.Symlink(block, d.sysBlock); err != nil {
		h.t.Fatal(err)
	}
	h.disks = append(h.disks, d)
	return d
}

// forget takes a disk off the host, as a logout does, and leaves its
// session: a mount of it stays, and is stale.
func (h *fakeHost) forget(d *fakeDisk) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.forgetLocked(d)
}

func (h *fakeHost) forgetLocked(d *fakeDisk) {
	d.gone = true
	os.Remove(d.file)
	os.Remove(d.sysBlock)
	os.RemoveAll(d.devices)
	if links, err := os.ReadDir(filepath.Join(hostDev, "disk/by-path")); err == nil {
		for _, l := range links {
			p := filepath.Join(hostDev, "disk/by-path", l.Name())
			if dst, err := os.Readlink(p); err == nil && filepath.Base(dst) == d.name {
				os.Remove(p)
			}
		}
	}
}

// blockID stands for stageBlockID: the files of the host's disks are block
// devices, of their device numbers.
func (h *fakeHost) blockID(file *os.File) (mount.MountInfo, error) {
	var st unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &st); err != nil {
		return mount.MountInfo{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range h.disks {
		if !d.gone && d.ino == st.Ino {
			return mount.MountInfo{Major: d.major, Minor: d.minor}, nil
		}
	}
	return mount.MountInfo{}, fmt.Errorf("%s is not a block device", file.Name())
}

// diskOf finds the disk that a command names: a path under the host's /dev,
// or the descriptor of the node, /proc/<pid>/fd/<n>, that the stage passes.
func (h *fakeHost) diskOf(path string) *fakeDisk {
	if strings.HasPrefix(path, "/proc/") {
		if dst, err := os.Readlink(path); err == nil {
			path = dst
		}
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	for _, d := range h.disks {
		if !d.gone && d.file == path {
			return d
		}
	}
	return nil
}

// mountAt mounts a disk at path in the node's table, on top of what is
// there: with the type of its file system, or fs when it is set, and with
// the options of the mount and of its file system. A btrfs shows the device
// number 0, and its disk as its source.
func (h *fakeHost) mountAt(path string, d *fakeDisk, fs, opts, super string) *fakeMount {
	h.mu.Lock()
	defer h.mu.Unlock()
	if fs == "" {
		fs = d.vol.fs
	}
	m := &fakeMount{Major: d.major, Minor: d.minor, Root: "/", Point: filepath.Clean(path),
		Opts: opts, FsType: fs, Source: "/dev/" + d.name, Super: super}
	if fs == "btrfs" {
		m.Major, m.Minor = 0, d.anon
	}
	h.node.add(m)
	h.writeTables()
	return m
}

// mountOther mounts a file system on no disk at path in table: a tmpfs, or
// an NFS share.
func (h *fakeHost) mountOther(table *fakeTable, path, fs, source string) *fakeMount {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextAnon++
	m := &fakeMount{Major: 0, Minor: 80 + h.nextAnon, Root: "/", Point: filepath.Clean(path),
		Opts: "rw,relatime", FsType: fs, Source: source, Super: "rw"}
	table.add(m)
	h.writeTables()
	return m
}

// mountsAt returns the mounts at path in the node's table, the visible one
// first.
func (h *fakeHost) mountsAt(path string) []fakeMount {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []fakeMount
	for _, m := range h.node.at(filepath.Clean(path)) {
		out = append(out, *m)
	}
	return out
}

// sessionsOf lists the portals of the sessions of target.
func (h *fakeHost) sessionsOf(target string) (portals []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.sessions {
		if s.target == target {
			portals = append(portals, s.portal)
		}
	}
	sort.Strings(portals)
	return portals
}

// recordsOf lists the portals of the node records of target.
func (h *fakeHost) recordsOf(target string) (portals []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for pt := range h.records {
		if pt[1] == target {
			portals = append(portals, pt[0])
		}
	}
	sort.Strings(portals)
	return portals
}

// add puts m on top of what is mounted at its path.
func (tb *fakeTable) add(m *fakeMount) {
	tb.nextID++
	m.ID = tb.nextID
	m.Parent = tb.mounts[0].ID
	if at := tb.at(m.Point); len(at) > 0 {
		m.Parent = at[0].ID
	}
	tb.mounts = append(tb.mounts, m)
}

// at lists the mounts at path, the visible one first.
func (tb *fakeTable) at(path string) []*fakeMount {
	var out []*fakeMount
	for i := len(tb.mounts) - 1; i >= 0; i-- {
		if tb.mounts[i].Point == path {
			out = append(out, tb.mounts[i])
		}
	}
	return out
}

// remove takes m out of the table.
func (tb *fakeTable) remove(m *fakeMount) {
	tb.mounts = slices.DeleteFunc(tb.mounts, func(e *fakeMount) bool { return e == m })
}

// mountEscapes escapes a path as mountinfo does.
var mountEscapes = strings.NewReplacer(" ", `\040`, "\t", `\011`, "\n", `\012`, `\`, `\134`)

// writeTables writes both tables to their files, each in one rename, so
// that a reader never sees half of one.
func (h *fakeHost) writeTables() {
	for _, tb := range []*fakeTable{&h.node, &h.host} {
		var b strings.Builder
		for _, m := range tb.mounts {
			fmt.Fprintf(&b, "%d %d %d:%d %s %s %s shared:1 - %s %s %s\n", m.ID, m.Parent, m.Major, m.Minor,
				mountEscapes.Replace(m.Root), mountEscapes.Replace(m.Point), m.Opts, m.FsType,
				mountEscapes.Replace(m.Source), m.Super)
		}
		tmp := tb.file + ".new"
		if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
			h.t.Fatal(err)
		}
		if err := os.Rename(tmp, tb.file); err != nil {
			h.t.Fatal(err)
		}
	}
}

// iscsiadmArgs is a command of iscsiadm, read.
type iscsiadmArgs struct {
	mode, portal, target, op string
	login, logout            bool
}

func readISCSIADM(args []string) iscsiadmArgs {
	var a iscsiadmArgs
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "-m", "--mode":
			a.mode = next()
		case "-p", "--portal":
			a.portal = next()
		case "-T", "--targetname":
			a.target = next()
		case "-o", "--op":
			a.op = next()
		case "-l", "--login":
			a.login = true
		case "-u", "--logout":
			a.logout = true
		case "-n", "-v", "-t", "--name", "--value", "--type":
			next()
		}
	}
	return a
}

// iscsiadm is the fake of iscsiadm, with the exit statuses of open-iscsi:
// 21 for no session or no record, 15 for a login to a target that has a
// session at the portal.
func (h *fakeHost) iscsiadm(args []string) fakeReply {
	a := readISCSIADM(args)
	pt := [2]string{a.portal, a.target}
	switch {
	case a.mode == "session":
		var b strings.Builder
		for _, s := range h.sessions {
			fmt.Fprintf(&b, "tcp: [%d] %s,1 %s (non-flash)\n", s.sid, s.portal, s.target)
		}
		if b.Len() == 0 {
			return fakeReply{Out: "iscsiadm: No active sessions.\n", Exit: iscsiErrNoObjsFound}
		}
		return fakeReply{Out: b.String()}
	case a.mode != "node":
		// discovery, which the stage does not send
		return fakeReply{}
	case a.portal == "" && a.target == "":
		var lines []string
		for r := range h.records {
			lines = append(lines, fmt.Sprintf("%s,1 %s\n", r[0], r[1]))
		}
		if len(lines) == 0 {
			return fakeReply{Out: "iscsiadm: No records found\n", Exit: iscsiErrNoObjsFound}
		}
		sort.Strings(lines)
		return fakeReply{Out: strings.Join(lines, "")}
	case a.login:
		if !h.records[pt] {
			return fakeReply{Out: "iscsiadm: No records found\n", Exit: iscsiErrNoObjsFound}
		}
		for _, s := range h.sessions {
			if s.portal == a.portal && s.target == a.target {
				return fakeReply{Out: "iscsiadm: default: 1 session requested, but 1 already present.\n", Exit: iscsiErrSessExists}
			}
		}
		h.loginLocked(a.portal, a.target)
		return fakeReply{Out: fmt.Sprintf("Logging in to [iface: default, target: %s, portal: %s]\nLogin to [iface: default, target: %s, portal: %s] successful.\n",
			a.target, a.portal, a.target, a.portal)}
	case a.logout:
		for i, s := range h.sessions {
			if s.portal == a.portal && s.target == a.target {
				h.sessions = slices.Delete(h.sessions, i, i+1)
				h.forgetLocked(s.disk)
				return fakeReply{Out: fmt.Sprintf("Logout of [sid: %d, target: %s, portal: %s] successful.\n", s.sid, a.target, a.portal)}
			}
		}
		return fakeReply{Out: "iscsiadm: No matching sessions found\n", Exit: iscsiErrNoObjsFound}
	case a.op == "new":
		h.records[pt] = true
		return fakeReply{Out: fmt.Sprintf("New iSCSI node [tcp:[hw=,ip=,net_if=,iscsi_if=default] %s,-1 %s] added\n", a.portal, a.target)}
	case !h.records[pt]:
		return fakeReply{Out: "iscsiadm: No records found\n", Exit: iscsiErrNoObjsFound}
	case a.op == "delete":
		delete(h.records, pt)
		return fakeReply{}
	case a.op == "update":
		return fakeReply{}
	default:
		return fakeReply{Out: fmt.Sprintf("node.name = %s\nnode.conn[0].address = %s\n", a.target, a.portal)}
	}
}

// mountArgs reads a command of mount: [-t type] [-o options] source target.
func mountArgs(args []string) (fs string, opts []string, source, target string) {
	var rest []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-t" && i+1 < len(args):
			i++
			fs = args[i]
		case args[i] == "-o" && i+1 < len(args):
			i++
			opts = strings.Split(args[i], ",")
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) == 2 {
		source, target = rest[0], rest[1]
	}
	return fs, opts, source, target
}

// mount is the fake of mount: a mount of a disk with the type it holds, a
// bind of the mount at a path, or a remount of the bind on top of target.
func (h *fakeHost) mount(args []string) fakeReply {
	fs, opts, source, target := mountArgs(args)
	target = filepath.Clean(target)
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		return fakeReply{Out: fmt.Sprintf("mount: %s: mount point does not exist.\n", target), Exit: 32}
	}
	ro := slices.Contains(opts, "ro")
	mode := "rw"
	if ro {
		mode = "ro"
	}
	switch {
	case slices.Contains(opts, "remount"):
		at := h.node.at(target)
		if len(at) == 0 {
			return fakeReply{Out: fmt.Sprintf("mount: %s: not mounted.\n", target), Exit: 32}
		}
		at[0].Opts = mode + ",relatime"
	case slices.Contains(opts, "bind"):
		src := filepath.Clean(source)
		var m fakeMount
		if at := h.node.at(src); len(at) > 0 {
			m = *at[0]
		} else {
			// a directory on the root of the table
			m = *h.node.mounts[0]
			m.Root = src
		}
		m.Point, m.Opts = target, mode+",relatime"
		h.node.add(&m)
	default:
		d := h.diskOf(source)
		if d == nil {
			return fakeReply{Out: fmt.Sprintf("mount: %s: special device %s does not exist.\n", target, source), Exit: 32}
		}
		if d.vol.fs == "" || d.vol.fs != fs {
			return fakeReply{Out: fmt.Sprintf("mount: %s: wrong fs type, bad option, bad superblock on %s.\n", target, source), Exit: 32}
		}
		m := &fakeMount{Major: d.major, Minor: d.minor, Root: "/", Point: target,
			Opts: mode + ",relatime", FsType: fs, Source: "/dev/" + d.name, Super: mode}
		if fs == "btrfs" {
			m.Major, m.Minor = 0, d.anon
		}
		h.node.add(m)
	}
	h.writeTables()
	return fakeReply{}
}

// umount is the fake of umount, with or without -f: it takes the visible
// mount off the path.
func (h *fakeHost) umount(args []string) fakeReply {
	target := filepath.Clean(args[len(args)-1])
	at := h.node.at(target)
	if len(at) == 0 {
		return fakeReply{Out: fmt.Sprintf("umount: %s: not mounted.\n", target), Exit: 32}
	}
	h.node.remove(at[0])
	h.writeTables()
	return fakeReply{}
}

// blkid is the fake of the library's probe: the type of the file system,
// or the partition table, of a disk; exit status 2 when it finds neither.
func (h *fakeHost) blkid(args []string) fakeReply {
	device := args[len(args)-1]
	d := h.diskOf(device)
	if d == nil {
		return fakeReply{Out: "blkid: error: " + device + ": No such file or directory\n", Exit: 2}
	}
	switch {
	case d.vol.pttype != "":
		return fakeReply{Out: "DEVNAME=" + device + "\nPTTYPE=" + d.vol.pttype + "\n"}
	case d.vol.fs != "":
		return fakeReply{Out: "DEVNAME=" + device + "\nTYPE=" + d.vol.fs + "\n"}
	}
	return fakeReply{Exit: 2}
}

// mkfs is the fake of mkfs.ext4.
func (h *fakeHost) mkfs(args []string) fakeReply {
	d := h.diskOf(args[len(args)-1])
	if d == nil {
		return fakeReply{Out: "mkfs.ext4: No such file or directory\n", Exit: 1}
	}
	d.vol.fs, d.vol.pttype, d.vol.fsSize = "ext4", "", d.vol.size
	return fakeReply{Out: "Creating filesystem with 262144 4k blocks\n"}
}

// blockdev is the fake of blockdev --getro and --getsize64.
func (h *fakeHost) blockdev(args []string) fakeReply {
	d := h.diskOf(args[len(args)-1])
	if d == nil {
		return fakeReply{Out: "blockdev: cannot open device\n", Exit: 1}
	}
	if args[0] == "--getro" {
		return fakeReply{Out: "0\n"}
	}
	return fakeReply{Out: strconv.FormatInt(d.vol.size, 10) + "\n"}
}

// dumpe2fs is the fake of dumpe2fs -h, with the size of the file system.
func (h *fakeHost) dumpe2fs(args []string) fakeReply {
	d := h.diskOf(args[len(args)-1])
	if d == nil || d.vol.fs == "" {
		return fakeReply{Out: "dumpe2fs: Bad magic number in super-block\n", Exit: 1}
	}
	return fakeReply{Out: fmt.Sprintf("Block count:              %d\nBlock size:               4096\n", d.vol.fsSize/4096)}
}

// resize2fs is the fake of resize2fs: the file system takes the disk.
func (h *fakeHost) resize2fs(args []string) fakeReply {
	d := h.diskOf(args[len(args)-1])
	if d == nil {
		return fakeReply{Out: "resize2fs: No such file or directory\n", Exit: 1}
	}
	d.vol.fsSize = d.vol.size
	return fakeReply{}
}

// fakeMounter is the node plugin's mounter: its checks read the node's mount
// table. It mounts and unmounts nothing itself: the node does that through
// the mounter of its call, which runs mount and umount.
type fakeMounter struct {
	h *fakeHost
}

var _ mount.MounterForceUnmounter = fakeMounter{}

func (m fakeMounter) IsMountPoint(file string) (bool, error) {
	if _, err := os.Stat(file); err != nil {
		return false, err
	}
	return len(m.h.mountsAt(file)) > 0, nil
}

func (m fakeMounter) IsLikelyNotMountPoint(file string) (bool, error) {
	mp, err := m.IsMountPoint(file)
	return !mp, err
}

func (m fakeMounter) List() ([]mount.MountPoint, error) {
	m.h.mu.Lock()
	defer m.h.mu.Unlock()
	var out []mount.MountPoint
	for _, e := range m.h.node.mounts {
		out = append(out, mount.MountPoint{Device: e.Source, Path: e.Point, Type: e.FsType, Opts: strings.Split(e.Opts, ",")})
	}
	return out, nil
}

func (m fakeMounter) CanSafelySkipMountPointCheck() bool { return false }

func (m fakeMounter) GetMountRefs(string) ([]string, error) { return nil, nil }

func (m fakeMounter) unexpected(what string) error {
	m.h.t.Errorf("the node called %s of its mounter, which runs no command of its call", what)
	return fmt.Errorf("%s of the plugin's mounter", what)
}

func (m fakeMounter) Mount(string, string, string, []string) error { return m.unexpected("Mount") }

func (m fakeMounter) MountSensitive(string, string, string, []string, []string) error {
	return m.unexpected("MountSensitive")
}

func (m fakeMounter) MountSensitiveWithoutSystemd(string, string, string, []string, []string) error {
	return m.unexpected("MountSensitiveWithoutSystemd")
}

func (m fakeMounter) MountSensitiveWithoutSystemdWithMountFlags(string, string, string, []string, []string, []string) error {
	return m.unexpected("MountSensitiveWithoutSystemdWithMountFlags")
}

func (m fakeMounter) Unmount(string) error { return m.unexpected("Unmount") }

func (m fakeMounter) UnmountWithForce(string, time.Duration) error {
	return m.unexpected("UnmountWithForce")
}

// Addresses of the appliance, from a range for documentation, which no
// test reaches: the node resolves an address that it is given as it is.
const (
	addrA = "192.0.2.10"
	addrB = "192.0.2.11"
	addrC = "192.0.2.12"
)

// portal is an address at port 3260, as the stage names it.
func portal(addr string) string { return addr + ":3260" }

// targetOf is the target of a volume, as the controller names it.
func targetOf(volumeID string) string { return jcom.TargetName(jcom.IqnPrefix, volumeID) }

// capability is a mount capability of a file system type, "" for none, an
// access mode and mount flags.
func capability(fs string, mode csi.VolumeCapability_AccessMode_Mode, flags ...string) *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: fs, MountFlags: flags}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: mode},
	}
}

// stageRequest is a NodeStageVolume of volumeID at path, through the
// addresses given, with the publish context that ControllerPublishVolume
// gives: port 3260, LUN 0, the type ext4, and a writable ext4 capability.
func stageRequest(volumeID, path string, addrs ...string) *csi.NodeStageVolumeRequest {
	return &csi.NodeStageVolumeRequest{
		VolumeId:          volumeID,
		StagingTargetPath: path,
		PublishContext: map[string]string{
			"addrs": strings.Join(addrs, ","), "port": "3260", "iqn": targetOf(volumeID),
			"lun": "0", "fs_type": "ext4",
		},
		VolumeCapability: capability("ext4", csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER),
	}
}
