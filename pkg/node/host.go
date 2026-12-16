package node

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	mount "k8s.io/mount-utils"
	kexec "k8s.io/utils/exec"

	"github.com/container-storage-interface/spec/lib/go/csi"
	log "github.com/sirupsen/logrus"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// var nodeId = ""
func GetNodeId(l *log.Entry) (string, error) {
	if len(jcom.NodeID) > 0 {
		l.Debugf("Node id identified %s", jcom.NodeID)

		return jcom.NodeID, nil
	}

	infostr := ""
	if out, err := exec.Command("hostname").Output(); err == nil {
		infostr = fmt.Sprintf("%s%s", infostr, out)
	}

	if out, err := exec.Command("cat", "/etc/machine-id").Output(); err == nil {
		infostr = fmt.Sprintf("%s%s", infostr, out)
	}

	if len(infostr) == 0 {
		return "", status.Errorf(codes.Internal, "Unable to identify node")
	}
	// l.Debugf("Node id %s", infostr)
	rawID := sha256.Sum256([]byte(infostr))
	jcom.NodeID = base64.StdEncoding.EncodeToString(rawID[:])

	// nodeId = string(rawID[:])

	return jcom.NodeID, nil
}

func waitForPathToExist(devicePath *string, maxRetries int, deviceTransport string) bool {
	return waitForPathToExistInternal(devicePath, maxRetries, deviceTransport, os.Stat, filepath.Glob)
}

func waitForPathToExistInternal(devicePath *string, maxRetries int, deviceTransport string, osStat statFunc, filepathGlob globFunc) bool {
	if devicePath == nil {
		return false
	}

	for i := 0; i < maxRetries; i++ {
		var err error
		if deviceTransport == "tcp" {
			_, err = osStat(*devicePath)
		} else {
			fpath, _ := filepathGlob(*devicePath)
			if fpath == nil {
				err = os.ErrNotExist
			} else {
				*devicePath = fpath[0]
			}
		}
		if err == nil {
			return true
		}
		if !os.IsNotExist(err) {
			return false
		}
		if i == maxRetries-1 {
			break
		}
		time.Sleep(time.Second)
	}
	return false
}

// waitWithoutDeadline bounds the waits of a stage that carries no deadline:
// the --timeout the manifests give the attacher. The node's tests shorten
// it.
var waitWithoutDeadline = 60 * time.Second

// waitContext gives the context that bounds the waits of a stage: the call's
// own, or one of 60 seconds when the call carries no deadline. Its error is
// set once it is done, which a timer beside a context without a deadline
// would not give.
func waitContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, waitWithoutDeadline)
}

// checkDeviceReads opens the device read-only and reads its first 4 KiB, in
// a goroutine of its own: a read of a block device takes no deadline, and can
// hang while open-iscsi recovers the session. It waits for the read until ctx
// is done or limit has passed, and then answers DeadlineExceeded or Canceled
// and leaves the read behind; the goroutine closes the device once its read
// returns. A read that fails or is short answers Internal.
func checkDeviceReads(ctx context.Context, device *os.File, limit time.Duration) error {
	// The read may outlive this call. Keep a separate descriptor until it ends.
	fd, err := unix.FcntlInt(device.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return status.Errorf(codes.Internal, "Cannot keep device open for read: %s", err)
	}
	pin := os.NewFile(uintptr(fd), device.Name())
	devicePath := procDevice(pin)
	if limit <= 0 {
		limit = jcom.DefaultDiskReadTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		defer pin.Close()
		f, err := os.Open(devicePath)
		if err != nil {
			done <- err
			return
		}
		defer f.Close()
		_, err = io.ReadFull(f, make([]byte, 4096))
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			return status.Errorf(codes.Internal, "Unable to read the first 4 KiB of %s: %s", devicePath, err.Error())
		}
		return nil
	case <-ctx.Done():
		return status.Errorf(status.FromContextError(ctx.Err()).Code(),
			"The read of the first 4 KiB of %s did not end within %s: %s", devicePath, limit, ctx.Err().Error())
	}
}

// mountIsReadOnly says whether a mount carries the option ro.
func mountIsReadOnly(mp *mount.MountPoint) bool {
	for _, o := range mp.Opts {
		if o == "ro" {
			return true
		}
	}
	return false
}

// compareStagedMount compares the mount at a staging path with a stage
// request. When the request names a type, which is ext4, a mount of another
// file system answers FailedPrecondition, and stays mounted (questions 150
// and 164). When it names none, a mount of any file system is the volume's
// (question 168). A mount that is read-only where the request is not, or the
// other way round, answers AlreadyExists. It leaves the mount flags out: the
// kernel lists them in its own form.
func compareStagedMount(mp *mount.MountPoint, vc *csi.VolumeCapability, named bool) error {
	if named && mp.Type != "ext4" {
		return status.Errorf(codes.FailedPrecondition, "Staging path %s holds %s, and the request names ext4", mp.Path, mp.Type)
	}
	if ro := stageReadOnly(vc); mountIsReadOnly(mp) != ro {
		return status.Errorf(codes.AlreadyExists, "Staging path %s is mounted with read-only %t, asked %t",
			mp.Path, mountIsReadOnly(mp), ro)
	}
	return nil
}

// stageReadOnly says whether a stage mounts the volume read-only: always for
// the access mode SINGLE_NODE_READER_ONLY, and otherwise when the last of the
// options ro and rw among the mount flags is ro, as the kernel reads them. A
// flag can hold several options joined by commas, as "ro,noatime".
func stageReadOnly(vc *csi.VolumeCapability) bool {
	if vc.GetAccessMode().GetMode() == csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY {
		return true
	}
	ro := false
	for _, flag := range vc.GetMount().GetMountFlags() {
		for _, o := range strings.Split(flag, ",") {
			switch strings.TrimSpace(o) {
			case "ro":
				ro = true
			case "rw":
				ro = false
			}
		}
	}
	return ro
}

// growFileSystem grows the file system mounted at location to the size of
// device, when the device is larger. A volume made from a source and grown
// to the size asked for keeps the file system of its source. A read-only
// mount, of the access mode SINGLE_NODE_READER_ONLY or of the flag ro, is
// not grown: the grow would fail on it at every stage (question 104).
func growFileSystem(ctx context.Context, vc *csi.VolumeCapability, device string, location string) error {
	if stageReadOnly(vc) {
		return nil
	}
	// The disk was checked before mounting. Only a writable ext4
	// filesystem reaches the resize path: the callers pass over a mount of
	// another type, which a stage that names no type can leave (question
	// 168). NeedResize checks whether resize2fs has work to do. Both it and
	// Resize probe the disk, and answer that nothing grows when the probe
	// finds no file system: the executor holds each probe to ext4, so such
	// a probe answers FailedPrecondition, and the stage unmounts and cleans
	// up as for any grow that fails (question 178).
	disk := &ext4FormatExec{Interface: callExec{Interface: kexec.New(), ctx: ctx}, device: device, fs: "ext4"}
	r := mount.NewResizeFs(disk)
	need, err := r.NeedResize(device, location)
	if disk.refusal != nil {
		return disk.refusal
	}
	if err != nil {
		return callError(ctx, status.Errorf(codes.Internal, "Unable to tell whether the file system of %s has to grow: %s", device, err.Error()))
	}
	if !need {
		return nil
	}
	if _, err := r.Resize(device, location); err != nil {
		if disk.refusal != nil {
			return disk.refusal
		}
		return callError(ctx, status.Errorf(codes.Internal, "Unable to grow the file system of %s: %s", device, err.Error()))
	}
	return nil
}

// diskWithPartitions is what the library's probe answers for a disk that
// holds a partition table and no file system of its own (k8s.io/mount-utils
// v0.30.0, mount_linux.go:678).
const diskWithPartitions = "unknown data, probably partitions"

// checkDiskFileSystem reads the file system of a disk before the stage mounts
// or formats it, and answers its type: "" for a disk on which the probe finds
// none. When the request names a type, which is ext4 (question 164), a disk
// that holds another file system answers FailedPrecondition, and nothing on
// it changes (question 150). When it names none, the stage mounts the file
// system that the disk holds, whatever its type (questions 166 and 168). A
// partition table is no file system, and answers FailedPrecondition either
// way. A disk on which the probe finds nothing is formatted as ext4, with
// no read of the rest of it (questions 110 and 172).
func checkDiskFileSystem(ctx context.Context, device string, named bool) (string, error) {
	m := mount.SafeFormatAndMount{Interface: mount.New(""), Exec: callExec{Interface: kexec.New(), ctx: ctx}}
	format, err := m.GetDiskFormat(device)
	if err != nil {
		return "", status.Errorf(codes.Internal, "Unable to read the file system of %s: %s", device, err.Error())
	}
	if format == diskWithPartitions {
		return "", status.Errorf(codes.FailedPrecondition,
			"Device %s holds a partition table and no file system: the node mounts and formats nothing", device)
	}
	if named && !jcom.SupportedFsType(format) {
		return "", status.Errorf(codes.FailedPrecondition,
			"Device %s holds the file system %s, and the request names ext4", device, format)
	}
	return format, nil
}

// FormatMountVolume mounts a disk with the file system that it holds, diskFs
// as the stage's probe read it, and formats one on which the probe finds
// none as ext4 first (questions 164, 168 and 172). Each probe of the library
// has to read diskFs too, or the call answers FailedPrecondition before any
// repair, format or mount.
func FormatMountVolume(ctx context.Context, volumeCapability csi.VolumeCapability, device string, location string, diskFs string) error {
	var err error
	var msg string
	// blkid, fsck, mkfs and mount end with the call, and each probe is
	// held to what the stage's own probe read.
	disk := &ext4FormatExec{Interface: callExec{Interface: kexec.New(), ctx: ctx}, device: device, fs: diskFs}
	m := mount.SafeFormatAndMount{Interface: withCall(ctx, mount.New("")), Exec: disk}

	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func": "FormatMountVolume",
	})

	l.Debugf("Mounting %s to %s", device, location)
	if exists, err := mount.PathExists(location); exists == false {
		if err = os.MkdirAll(location, 0o640); err != nil {
			msg = fmt.Sprintf("Unable to create directory %s, Error:%s", location, err.Error())
			return callError(ctx, status.Error(codes.Internal, msg))
		}
		l.Debugf("Create dirrectory %s", location)
	}

	if fs := volumeCapability.GetMount().GetFsType(); !jcom.SupportedFsType(fs) {
		return status.Errorf(codes.FailedPrecondition, "Unsupported filesystem %q", fs)
	}
	fsType := volumeCapability.GetMount().GetFsType()
	readOnly := stageReadOnly(&volumeCapability)
	mOpt := stageMountOptions(&volumeCapability, readOnly)

	// With ro among the options the library neither formats nor repairs the
	// device, and answers UnformattedReadOnly when it holds no file system.
	// So a read-only stage formats a blank disk itself, once, with the
	// library's arguments for ext4, and then mounts it read-only (questions
	// 131 and 153). The stage has read the disk and checked its file system
	// before this call. A disk that holds a file system is mounted read-only
	// as it is, with the type it holds (question 168).
	if readOnly {
		format, err := m.GetDiskFormat(device)
		if err != nil {
			// the stage's executor answers a probe that disagrees
			// with the stage's own with a status of its own
			if _, ok := status.FromError(err); ok {
				return err
			}
			return status.Errorf(codes.Internal, "Unable to read the file system of %s: %s", device, err.Error())
		}
		if format == "" {
			l.Debugf("Formatting blank device %s as ext4 before its read-only mount", device)
			// The stage's executor runs mkfs.ext4 and no other mkfs
			// (questions 168 and 172).
			if out, err := m.Exec.Command("mkfs.ext4", "-F", "-m0", device).CombinedOutput(); err != nil {
				if _, ok := status.FromError(err); ok {
					return err
				}
				return status.Errorf(codes.Internal, "Unable to format %s as ext4: %s: %s",
					device, err.Error(), strings.TrimSpace(string(out)))
			}
		}
	}

	// The capability's type, ext4 or none, is the type of a first format.
	// A disk that holds a file system is mounted with its own type, and
	// the executor refuses any mkfs but mkfs.ext4.
	if diskFs != "" {
		fsType = diskFs
	}
	if fsType == "" {
		fsType = "ext4"
	}
	// The mount flags go to the library as sensitive options: it writes
	// <masked> for each of them in its error and its log, and so does the
	// call's mounter.
	if err = m.FormatAndMountSensitive(device, location, fsType, nil, mOpt); err != nil {
		if disk.refusal != nil {
			return disk.refusal
		}
		msg = fmt.Sprintf("Unable to mount device %s, Err: %s",
			location, err.Error())
		return callError(ctx, status.Error(codes.Internal, msg))
	}

	l.Debugf("Mounting %s to %s done", device, location)

	return nil
}

// stageMountOptions gives the mount flags of a stage in their order, without
// their options ro and rw, and with a standalone ro last when the mount is
// read-only: the library sees ro only as an option of its own.
func stageMountOptions(vc *csi.VolumeCapability, readOnly bool) []string {
	var opts []string
	for _, flag := range vc.GetMount().GetMountFlags() {
		var kept []string
		for _, o := range strings.Split(flag, ",") {
			if t := strings.TrimSpace(o); t != "" && t != "ro" && t != "rw" {
				kept = append(kept, t)
			}
		}
		if len(kept) > 0 {
			opts = append(opts, strings.Join(kept, ","))
		}
	}
	if readOnly {
		opts = append(opts, "ro")
	}
	return opts
}

func MountNFSVolume(ctx context.Context, volumeCapability csi.VolumeCapability, addr string, nfsPath string, destination string) error {
	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "MountNFSVolume",
		"section": "node",
	})
	mounter := mount.New("") // empty string for the default mount path

	// if err := m.Mount(source, to, "", opts); err != nil {
	// 	l.Errorf("Unable to bind %s to %s: %s", from, to, err.Error())
	// 	return status.Error(codes.Internal, err.Error())
	// }
	// l.Debugf("Binded %s to %s with opts %s", from, to, opts)

	// Define the NFS server and the path
	// nfsServer := "192.168.1.100"
	// nfsPath := "/nfs/path"
	// mountPoint := "/local/mount/point"

	// Options that you need to pass to the mount command
	// options := []string{"vers=4.2"}

	// Mount the NFS share
	options := []string{
		"nolock",
	}
	if err := mounter.Mount(fmt.Sprintf("%s:%s", addr, nfsPath), destination, "nfs", options); err != nil {
		l.Warnf("Failed to mount NFS volume %s because of %v", nfsPath, err)
		return err
	}

	return nil
}

func BindVolume(ctx context.Context, mounter mount.Interface, from string, to string, ro bool) error {
	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "BindVolume",
		"section": "node",
	})

	opts := []string{"bind"}
	if ro {
		opts = append(opts, "ro")
	}
	if err := withCall(ctx, mounter).Mount(from, to, "", opts); err != nil {
		l.Errorf("Unable to bind %s to %s: %s", from, to, err.Error())
		return status.Error(codes.Internal, err.Error())
	}
	l.Debugf("Binded %s to %s with opts %s", from, to, opts)

	return nil
}

// UmountVolume unmounts mnt, the target path of an unpublish, when it is a
// mount, a corrupted one included. A path that does not exist, or that is no
// mount, is unmounted already. A check or an unmount that fails answers
// Internal.
func UmountVolume(ctx context.Context, umounter mount.MounterForceUnmounter, mnt string) error {
	l := jcom.LFC(ctx)

	l = l.WithFields(log.Fields{
		"func":    "UmountVolume",
		"section": "node",
	})

	l.Debugf("Umounting %s", mnt)
	// umount ends with the call.
	umounter = withCall(ctx, umounter)
	mp, err := umounter.IsMountPoint(mnt)
	if errors.Is(err, os.ErrNotExist) {
		l.Debugf("%s does not exist, so nothing is mounted there", mnt)
		return nil
	}
	if mount.IsCorruptedMnt(err) {
		// A mount whose file system hit I/O errors, or whose server is
		// gone, fails the check: it is a mount, and comes off, or every
		// retry would fail on it.
		l.Warnf("%s is a corrupted mount: %s", mnt, err.Error())
		mp, err = true, nil
	}
	if err != nil {
		return status.Errorf(codes.Internal, "Unable to check whether %s is a mount: %s", mnt, err.Error())
	}
	if !mp {
		l.Warnf("%s is not a mountpoint", mnt)
		return nil
	}
	if err := umounter.UnmountWithForce(mnt, time.Minute); err != nil {
		l.Warnf("Unmounting %s failed because of %s", mnt, err.Error())
		return status.Errorf(codes.Internal, "Unable to unmount %s: %s", mnt, err.Error())
	}

	return nil
}
