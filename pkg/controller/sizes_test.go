package controller

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

const gib = int64(1 << 30)

func capRange(required, limit int64) *csi.CapacityRange {
	return &csi.CapacityRange{RequiredBytes: required, LimitBytes: limit}
}

// The size of a volume made without a source is chosen in one place: 1 GiB
// without a capacity range, or the limit where that is smaller; at least
// 16 MiB; rounded up to whole blocks of the setting blocksize, 64 KiB by
// default, or to the largest whole block within the limit. A range that no
// such size meets answers OutOfRange and makes nothing: a required size
// above the limit or above 1 EiB, a limit below 16 MiB, a range that holds
// no whole block. A bound below 0 is no bound. The create sends the block
// size, and no create asks for 0 bytes. The call answers the size that the
// appliance holds, read back after the create, never 0 (questions 63, 98
// and 105; Testing steps 4 and 29).
func TestCreateVolumeSize(t *testing.T) {
	for _, c := range []struct {
		what  string
		capr  *csi.CapacityRange
		block int64 // the setting blocksize
		size  int64 // the size made and answered, 0 for OutOfRange
	}{
		{"no capacity range", nil, 65536, gib},
		{"an empty capacity range", capRange(0, 0), 65536, gib},
		{"bounds below 0", capRange(-5, -7), 65536, gib},
		{"1,000,000,000 bytes", capRange(1000000000, 0), 65536, 1000013824},
		{"1,000,000,000 bytes in blocks of 4 KiB", capRange(1000000000, 0), 4096, 1000001536},
		{"1,000,000,000 bytes in blocks of 1 MiB", capRange(1000000000, 0), mib, 1000341504},
		{"2 GiB", capRange(2*gib, 2*gib), 65536, 2 * gib},
		{"a range of one whole block", capRange(1000000000, 1000013824), 65536, 1000013824},
		{"a required size below 16 MiB", capRange(1, 0), 65536, 16 * mib},
		{"a limit alone below 1 GiB", capRange(0, 512*mib), 65536, 512 * mib},
		{"a limit alone above 1 GiB", capRange(0, 4*gib), 65536, gib},
		{"a limit alone of no whole block", capRange(0, 100000000), 65536, 99942400},
		{"a range that holds no whole block", capRange(1000000000, 1000000000), 65536, 0},
		{"a range that holds no whole block of 1 MiB", capRange(1000000000, 1000013824), mib, 0},
		{"a required size above the limit", capRange(2*gib, gib), 65536, 0},
		{"a limit below 16 MiB", capRange(0, 8*mib), 65536, 0},
		{"a limit below 16 MiB above the required size", capRange(mib, 8*mib), 65536, 0},
		{"a required size above 1 EiB", capRange(1<<60+1, 0), 65536, 0},
		{"the largest required size", capRange(math.MaxInt64, 0), 65536, 0},
	} {
		app := newFakeJovian(t)
		cp := app.controllerOfBlockSize(c.block)
		app.zvols("v_new")
		rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: c.capr, VolumeCapabilities: caps()})
		reqs := app.requestsSent()
		if c.size == 0 {
			wantCode(t, c.what, err, codes.OutOfRange)
			if len(reqs) != 1 || reqs[0].String() != "GET "+api+"/volumes/v_new" {
				t.Errorf("%s: the requests %q, want the read of the volume alone", c.what, reqs)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		if rsp.Volume.CapacityBytes != c.size || rsp.Volume.VolumeId != "v_new" || rsp.Volume.ContentSource != nil {
			t.Errorf("%s: the volume %v, want %d bytes", c.what, rsp.Volume, c.size)
		}
		if len(reqs) != 3 || reqs[1].String() != "POST "+api+"/volumes" {
			t.Errorf("%s: the requests %q", c.what, reqs)
			continue
		}
		want := object{"name": "v_new", "size": strconv.FormatInt(c.size, 10), "blocksize": float64(c.block)}
		if !reflect.DeepEqual(reqs[1].Body, want) {
			t.Errorf("%s: the create sent %v, want %v", c.what, reqs[1].Body, want)
		}
	}

	// the answer is the size that the appliance holds, read back
	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	pool := app.zvols("v_new")
	app.on("POST", "/volumes", func(r applianceRequest) (int, interface{}) {
		pool.put("v_new", 3*gib, 65536, "")
		return 201, nil
	})
	if rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps()}); err != nil || rsp.Volume.CapacityBytes != 3*gib {
		t.Errorf("a volume that the appliance holds at 3 GiB: %v, error %v", rsp, err)
	}
}

// The configured block size applies to a volume made without a source. A
// volume that exists already is compared with the request before any
// refusal of its range, so that a retry after a change of blocksize
// answers as its first call did, where a first call under the new block
// size answers OutOfRange (question 105).
func TestCreateVolumeRetryAfterAChangeOfBlockSize(t *testing.T) {
	app := newFakeJovian(t)
	pool := app.zvols("v_new", "v_other")
	req := &csi.CreateVolumeRequest{Name: "new", CapacityRange: capRange(1000000000, 1000013824), VolumeCapabilities: caps()}
	if rsp, err := app.controllerOfBlockSize(65536).CreateVolume(bg, req); err != nil || rsp.Volume.CapacityBytes != 1000013824 {
		t.Fatalf("the first call: %v, error %v", rsp, err)
	}
	app.sent()

	cp := app.controllerOfBlockSize(mib)
	for _, capr := range []*csi.CapacityRange{req.CapacityRange, capRange(1000000000, 0), nil} {
		rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: capr, VolumeCapabilities: caps()})
		if err != nil || rsp.Volume.CapacityBytes != 1000013824 {
			t.Errorf("the retry of %v under blocks of 1 MiB: %v, error %v", capr, rsp, err)
		}
		if got := app.sent(); !reflect.DeepEqual(got, []string{"GET " + api + "/volumes/v_new"}) {
			t.Errorf("the retry of %v sent %q, want the read alone", capr, got)
		}
	}
	_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "other", CapacityRange: req.CapacityRange, VolumeCapabilities: caps()})
	wantCode(t, "a first call of that range under blocks of 1 MiB", err, codes.OutOfRange)
	if size, _ := pool.size("v_other"); size != 0 {
		t.Errorf("a refused range made a volume of %d bytes", size)
	}
}

// A volume made from a snapshot or from a volume answers the content
// source of the request and the size the appliance holds, on its first
// call and on a compatible repeat, which sends only the read of the
// volume. It keeps the source's size and block size: a request that the
// source's size meets is not rounded to the configured block size, and is
// not grown, a limit above it included. A content source of neither type
// answers InvalidArgument and makes nothing (questions 66, 105, 130 and
// 175; Testing step 4).
func TestCreateVolumeFromASourceAnswersItsSourceAndSize(t *testing.T) {
	shortPause(t)
	for _, src := range []*csi.VolumeContentSource{fromSnapshot("s_1"), fromVolume("v_src")} {
		for _, capr := range []*csi.CapacityRange{nil, capRange(gib, 0), capRange(gib, 2*gib), capRange(1000000000, 0), capRange(0, 2*gib)} {
			app := newFakeJovian(t)
			cp := app.controllerOfBlockSize(16384)
			pool := app.zvols("v_new", "v_src")
			pool.put("v_src", gib, 65536, "")
			app.snapshots = []object{snapshotEntry("v_src", "s_1", 4)}
			app.on("GET", "/volumes/v_src/snapshots/s_1", snapshotRead)
			req := &csi.CreateVolumeRequest{Name: "new", CapacityRange: capr, VolumeCapabilities: caps(), VolumeContentSource: src}
			for _, call := range []string{"first call", "repeat"} {
				rsp, err := cp.CreateVolume(bg, req)
				if err != nil {
					t.Errorf("%v, %v, %s: %v", src, capr, call, err)
					continue
				}
				if rsp.Volume.CapacityBytes != gib || !reflect.DeepEqual(rsp.Volume.ContentSource, src) || rsp.Volume.VolumeId != "v_new" {
					t.Errorf("%v, %v, %s: the volume %v, want 1 GiB from the source", src, capr, call, rsp.Volume)
				}
				for _, line := range app.sent() {
					if strings.HasPrefix(line, "PUT ") || strings.HasPrefix(line, "DELETE ") {
						t.Errorf("%v, %v, %s sent %s", src, capr, call, line)
					}
				}
			}
			if size, bs := pool.size("v_new"); size != gib || bs != 65536 {
				t.Errorf("%v, %v: the volume holds %d bytes in blocks of %d", src, capr, size, bs)
			}
		}
	}

	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: &csi.VolumeContentSource{}})
	wantCode(t, "a content source of neither type", err, codes.InvalidArgument)
	noRequest(t, app, "a content source of neither type")
}

// An iSCSI volume made from a source cannot be made larger than its
// source: the controller cannot be sure that the file system grows, for
// any capability, an explicit ext4 and a read-only one included. Such a
// request answers OutOfRange before any write, on a first call and on a
// retry that finds the volume left at the source's size, which stays as
// it is: no clone, no intermediate snapshot, no grow and no delete, so a
// source snapshot named like a volume stays too. A limit below the
// source's size, a required size above the limit or above 1 EiB answer
// OutOfRange as well. The retry from a snapshot that the plugin did not
// name answers AlreadyExists, since the volume's origin is not read as the
// plugin's (questions 74, 117, 139 and 175; Testing steps 4 and 29).
func TestLargerISCSIVolumeFromASourceIsRefused(t *testing.T) {
	shortPause(t)
	ro := mountCap(csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER, "")
	ro.GetMount().MountFlags = []string{"ro"}
	capsOf := map[string]*csi.VolumeCapability{
		"no type":                 mountCap(csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER, ""),
		"ext4":                    mountCap(csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER, "ext4"),
		"SINGLE_NODE_READER_ONLY": mountCap(csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY, ""),
		"the flag ro":             ro,
	}
	sources := map[string]*csi.VolumeContentSource{
		"a snapshot":                     fromSnapshot("s_1"),
		"a snapshot named like a volume": fromSnapshot("v_hand"),
		"a volume":                       fromVolume("v_src"),
	}
	for what, src := range sources {
		for capName, vc := range capsOf {
			for _, capr := range []*csi.CapacityRange{capRange(2*gib, 0), capRange(2*gib, 4*gib), capRange(gib+1, 0)} {
				app := newFakeJovian(t)
				cp := app.controller(jcom.ISCSI)
				pool := app.zvols("v_new", "v_src")
				pool.put("v_src", gib, 65536, "")
				app.snapshots = []object{snapshotEntry("v_src", "s_1", 4), snapshotEntry("v_src", "v_hand", 4)}
				app.on("GET", "/volumes/v_src/snapshots/s_1", snapshotRead)
				app.on("GET", "/volumes/v_src/snapshots/v_hand", snapshotRead)
				req := &csi.CreateVolumeRequest{Name: "new", CapacityRange: capr, VolumeCapabilities: []*csi.VolumeCapability{vc}, VolumeContentSource: src}
				_, err := cp.CreateVolume(bg, req)
				wantCode(t, what+", "+capName, err, codes.OutOfRange)
				noWrite(t, app, what+", "+capName)
				if pool.get("v_new") != nil {
					t.Errorf("%s, %s: a volume was made", what, capName)
				}

				// the retry finds the volume that a call before the
				// question 175 left at the source's size
				origin := "Pool-0/v_src@v_new"
				if s := src.GetSnapshot(); s != nil {
					origin = "Pool-0/v_src@" + s.GetSnapshotId()
				}
				// that a snapshot the plugin did not name is not
				// recognised answers AlreadyExists first (question 117)
				pool.put("v_new", gib, 65536, origin)
				_, err = cp.CreateVolume(bg, req)
				retryCode := codes.OutOfRange
				if src.GetSnapshot().GetSnapshotId() == "v_hand" {
					retryCode = codes.AlreadyExists
				}
				wantCode(t, what+", "+capName+", the retry", err, retryCode)
				if got := app.sent(); !reflect.DeepEqual(got, []string{"GET " + api + "/volumes/v_new"}) {
					t.Errorf("%s, %s: the retry sent %q, want the read of the volume alone", what, capName, got)
				}
				if size, _ := pool.size("v_new"); size != gib {
					t.Errorf("%s, %s: the volume left holds %d bytes", what, capName, size)
				}
			}
		}
		for rangeName, capr := range map[string]*csi.CapacityRange{
			"a limit below the source's size": capRange(0, 512*mib),
			"a required size above the limit": capRange(2*gib, gib),
			"a required size above 1 EiB":     capRange(1<<60+1, 0),
		} {
			app := newFakeJovian(t)
			cp := app.controller(jcom.ISCSI)
			pool := app.zvols("v_new", "v_src")
			pool.put("v_src", gib, 65536, "")
			app.snapshots = []object{snapshotEntry("v_src", "s_1", 4), snapshotEntry("v_src", "v_hand", 4)}
			app.on("GET", "/volumes/v_src/snapshots/s_1", snapshotRead)
			app.on("GET", "/volumes/v_src/snapshots/v_hand", snapshotRead)
			_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: capr, VolumeCapabilities: caps(), VolumeContentSource: src})
			wantCode(t, what+", "+rangeName, err, codes.OutOfRange)
			noWrite(t, app, what+", "+rangeName)
		}
	}
}

// noWrite checks that no request but a read went to JovianDSS.
func noWrite(t *testing.T, app *fakeJovian, what string) {
	t.Helper()
	for _, line := range app.sent() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("%s sent %s", what, line)
		}
	}
}

func mountCap(m csi.VolumeCapability_AccessMode_Mode, fs string) *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: fs}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: m},
	}
}

// A volume that exists answers AlreadyExists when it was not made from the
// source of the request: another source, none, or, for a volume source, a
// snapshot of that volume, not the volume's own intermediate snapshot; and
// a volume made from a snapshot that the plugin did not name is not
// recognised, so its repeat answers AlreadyExists (question 117). The
// message of a size that does not fit names the size of the volume that
// exists (Testing steps 2 and 4).
func TestCreateVolumeComparesAVolumeThatExists(t *testing.T) {
	shortPause(t)
	for _, c := range []struct {
		what   string
		origin string // of the volume that exists
		src    *csi.VolumeContentSource
	}{
		{"a clone of another volume", "Pool-0/v_other@v_new", fromVolume("v_src")},
		{"a volume made from nothing", "", fromVolume("v_src")},
		{"a volume made from a snapshot of the source volume", "Pool-0/v_src@s_1", fromVolume("v_src")},
		{"a volume made from another snapshot", "Pool-0/v_src@s_2", fromSnapshot("s_1")},
		{"a clone, asked from a snapshot", "Pool-0/v_src@v_new", fromSnapshot("s_1")},
		{"a volume made from a snapshot made by hand", "Pool-0/v_src@hand-1", fromSnapshot("hand-1")},
	} {
		app := newFakeJovian(t)
		cp := app.controller(jcom.ISCSI)
		pool := app.zvols("v_new")
		pool.put("v_new", gib, 65536, c.origin)
		_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", VolumeCapabilities: caps(), VolumeContentSource: c.src})
		wantCode(t, c.what, err, codes.AlreadyExists)
		if got := app.sent(); !reflect.DeepEqual(got, []string{"GET " + api + "/volumes/v_new"}) {
			t.Errorf("%s sent %q, want the read alone", c.what, got)
		}
	}

	app := newFakeJovian(t)
	cp := app.controller(jcom.ISCSI)
	pool := app.zvols("v_new")
	pool.put("v_new", gib, 65536, "")
	for _, capr := range []*csi.CapacityRange{capRange(2*gib, 0), capRange(0, 512*mib)} {
		_, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: capr, VolumeCapabilities: caps()})
		if status.Code(err) != codes.AlreadyExists || !strings.Contains(err.Error(), "1073741824") {
			t.Errorf("a volume of 1 GiB asked with %v: %v, want AlreadyExists naming its size", capr, err)
		}
	}
}

// sourceFits checks the range of a volume made from a source: the NFS
// build grows such a volume to the required size, rounded up to whole
// blocks of the source's own block size, or to the largest whole block
// within the limit, and answers OutOfRange when that is below the required
// size; it reads the block size only for a grow. The iSCSI build grows
// none (questions 66, 105 and 175).
func TestSourceFits(t *testing.T) {
	saved := jcom.PluginProtocol
	t.Cleanup(func() { jcom.PluginProtocol = saved })
	jcom.PluginProtocol = jcom.NFS
	for _, c := range []struct {
		capr  *csi.CapacityRange
		block int64
		grow  int64 // the size to grow to, 0 for none, -1 for OutOfRange
	}{
		{nil, 16384, 0},
		{capRange(gib, 0), 16384, 0},
		{capRange(1000000000, 2*gib), 16384, 0},
		{capRange(2*gib, 0), 16384, 2 * gib},
		{capRange(2000000000, 0), 16384, 2000011264},
		{capRange(2000000000, 0), mib, 2000683008},
		{capRange(2000000000, 0), 65536, 2000027648},
		{capRange(2000000000, 0), 0, 2000027648}, // a NAS volume gives none: 64 KiB
		{capRange(2000000000, 2000000000), mib, -1},
		{capRange(2000000000, 2000683008), mib, 2000683008},
		{capRange(0, 512*mib), 16384, -1},
	} {
		reads := 0
		block := func() (int64, error) { reads++; return c.block, nil }
		grow, err := sourceFits(gib, c.capr, block)
		switch {
		case c.grow < 0:
			wantCode(t, "NFS, a source of 1 GiB", err, codes.OutOfRange)
		case err != nil || grow != c.grow:
			t.Errorf("NFS, %v in blocks of %d: grow %d, error %v; want %d", c.capr, c.block, grow, err, c.grow)
		case (grow > 0) != (reads == 1):
			t.Errorf("NFS, %v: the block size read %d times for a grow to %d", c.capr, reads, grow)
		}
	}

	jcom.PluginProtocol = jcom.ISCSI
	read := false
	if _, err := sourceFits(gib, capRange(gib+1, 0), func() (int64, error) { read = true; return 65536, nil }); status.Code(err) != codes.OutOfRange || read {
		t.Errorf("iSCSI, 1 byte more than the source: %v, block size read %t", err, read)
	}
}

// nasPool holds the NAS volumes of a test's pool, as quotas and origins,
// and answers their read, clone, share and grow as JovianDSS does: a clone
// has the quota of the volume it was made from.
type nasPool struct {
	mu   sync.Mutex
	vols map[string]object
}

func (app *fakeJovian) nasVolumes(names ...string) *nasPool {
	p := &nasPool{vols: map[string]object{}}
	app.onPath("POST", "/api/v4/shares", created)
	for _, n := range names {
		n := n
		app.on("GET", "/nas-volumes/"+n, func(r applianceRequest) (int, interface{}) {
			if v := p.get(n); v != nil {
				return 200, data(v)
			}
			return recorded(app.t, "errors", "GetNASVolume", "500_ZfsResourceError1ZfsResourceNotFoundInThis_3b952d.json")(r)
		})
		app.on("PUT", "/nas-volumes/"+n, func(r applianceRequest) (int, interface{}) {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.vols[n]["quota"] = r.Body["quota"]
			return 201, nil
		})
		app.on("POST", "/nas-volumes/"+n+"/snapshots", created)
		app.on("GET", "/nas-volumes/"+n+"/snapshots", pages(func() []object { return nil }))
		app.on("DELETE", "/nas-volumes/"+n, func(applianceRequest) (int, interface{}) {
			p.mu.Lock()
			defer p.mu.Unlock()
			delete(p.vols, n)
			return 204, nil
		})
	}
	return p
}

// cloneFrom answers the clone of the snapshot snap of the NAS volume src.
func (app *fakeJovian) cloneFrom(p *nasPool, src, snap string) {
	app.on("POST", "/nas-volumes/"+src+"/snapshots/"+snap+"/clones", func(r applianceRequest) (int, interface{}) {
		quota, _ := p.get(src)["quota"].(string)
		p.put(r.Body["name"].(string), quota, "Pool-0/"+src+"@"+snap)
		return 201, nil
	})
}

func (p *nasPool) put(name, quota, origin string) {
	v := object{"name": name, "quota": quota, "origin": nil}
	if origin != "" {
		v["origin"] = origin
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.vols[name] = v
}

func (p *nasPool) get(name string) object {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.vols[name]
}

// The NFS build grows a volume made from a source to the required size,
// by its quota, sent as a string of digits, rounded up to whole blocks of
// 64 KiB, since a NAS volume gives no block size; a NAS snapshot gives no
// size, so a volume made from one grows to any required size. A limit
// below the size of a source volume answers OutOfRange and makes nothing.
// When the grow fails, the volume this call made is deleted, and no
// other, and the call answers Internal with the error of the grow; its
// retry makes the volume again. A retry that finds the volume at the
// source's size grows it, and a grow of a retry that fails deletes
// nothing (questions 66, 74, 99, 105 and 127; Testing steps 4 and 29).
func TestNFSVolumeFromASourceGrows(t *testing.T) {
	shortPause(t)
	src := fromVolume("v_src")
	req := &csi.CreateVolumeRequest{Name: "new", CapacityRange: capRange(2000000000, 0), VolumeCapabilities: caps(), VolumeContentSource: src}
	newVolume := func() (*fakeJovian, *ControllerPlugin, *nasPool) {
		app := newFakeJovian(t)
		cp := app.controller(jcom.NFS)
		pool := app.nasVolumes("v_new", "v_src")
		pool.put("v_src", "1073741824", "")
		app.cloneFrom(pool, "v_src", "v_new")
		app.cloneFrom(pool, "v_src", "s_1")
		app.snapshots = []object{snapshotEntry("v_src", "s_1", 1)}
		app.on("GET", "/nas-volumes/v_src/snapshots/s_1", func(applianceRequest) (int, interface{}) {
			return 200, data(object{"name": "s_1", "creation": "2026-11-04 23:41:00"})
		})
		return app, cp, pool
	}

	app, cp, pool := newVolume()
	rsp, err := cp.CreateVolume(bg, req)
	if err != nil || rsp.Volume.CapacityBytes != 2000027648 || !reflect.DeepEqual(rsp.Volume.ContentSource, src) {
		t.Fatalf("1,000,000,000 bytes from a volume of 1 GiB: %v, error %v", rsp, err)
	}
	reqs := app.requestsSent()
	var grows []applianceRequest
	for _, r := range reqs {
		if r.Method == "PUT" {
			grows = append(grows, r)
		}
		if r.Method == "DELETE" {
			t.Errorf("the create sent %s", r)
		}
	}
	if len(grows) != 1 || grows[0].Path != api+"/nas-volumes/v_new" || !reflect.DeepEqual(grows[0].Body, object{"quota": "2000027648"}) {
		t.Errorf("the grows %v, want one quota of 2,000,027,648 bytes on v_new", grows)
	}
	if q := pool.get("v_new")["quota"]; q != "2000027648" {
		t.Errorf("the volume holds a quota of %v", q)
	}

	// from a snapshot, which gives no size: without a required size, the
	// clone's own quota; with one, a grow to it
	for _, c := range []struct {
		capr *csi.CapacityRange
		want int64
	}{{nil, gib}, {capRange(1000000000, 0), 1000013824}, {capRange(gib, 2*gib), gib}} {
		app, cp, _ := newVolume()
		rsp, err := cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: c.capr, VolumeCapabilities: caps(), VolumeContentSource: fromSnapshot("s_1")})
		if err != nil || rsp.Volume.CapacityBytes != c.want || !reflect.DeepEqual(rsp.Volume.ContentSource, fromSnapshot("s_1")) {
			t.Errorf("%v from a snapshot: %v, error %v; want %d bytes", c.capr, rsp, err, c.want)
		}
		noDelete(t, app, "a volume made from a snapshot")
	}

	// a limit below the source's size
	app, cp, pool = newVolume()
	_, err = cp.CreateVolume(bg, &csi.CreateVolumeRequest{Name: "new", CapacityRange: capRange(0, 512*mib), VolumeCapabilities: caps(), VolumeContentSource: src})
	wantCode(t, "NFS, a limit below the source's size", err, codes.OutOfRange)
	noWrite(t, app, "NFS, a limit below the source's size")

	// a grow that fails, as JovianDSS refuses a quota
	for _, refusal := range []string{"400_ValidationError_6317af.json", "500_ZfsResourceError1ZfsResourceNotFoundInThis_3b952d.json"} {
		app, cp, pool = newVolume()
		app.on("PUT", "/nas-volumes/v_new", recorded(t, "errors", "SetNASVolumeQuota", refusal))
		_, err = cp.CreateVolume(bg, req)
		wantCode(t, "a grow that fails with "+refusal, err, codes.Internal)
		if err != nil && !strings.Contains(err.Error(), "2000027648") {
			t.Errorf("a grow that fails: %q names not its size", err.Error())
		}
		var deletes []string
		for _, line := range app.sent() {
			if strings.HasPrefix(line, "DELETE ") {
				deletes = append(deletes, line)
			}
		}
		if !reflect.DeepEqual(deletes, []string{"DELETE " + api + "/nas-volumes/v_new"}) {
			t.Errorf("a grow that fails with %s: the deletes %q, want the volume the call made alone", refusal, deletes)
		}
		if pool.get("v_new") != nil || pool.get("v_src") == nil {
			t.Errorf("a grow that fails: the volumes left %v", pool.vols)
		}
		// the retry makes the volume again
		app.on("PUT", "/nas-volumes/v_new", func(r applianceRequest) (int, interface{}) {
			pool.mu.Lock()
			defer pool.mu.Unlock()
			pool.vols["v_new"]["quota"] = r.Body["quota"]
			return 201, nil
		})
		if rsp, err := cp.CreateVolume(bg, req); err != nil || rsp.Volume.CapacityBytes != 2000027648 {
			t.Errorf("the retry of a grow that failed: %v, error %v", rsp, err)
		}
	}

	// a retry that finds the volume at the source's size
	app, cp, pool = newVolume()
	pool.put("v_new", "1073741824", "Pool-0/v_src@v_new")
	if rsp, err := cp.CreateVolume(bg, req); err != nil || rsp.Volume.CapacityBytes != 2000027648 {
		t.Errorf("a retry that finds the volume at the source's size: %v, error %v", rsp, err)
	}
	want := []string{"GET " + api + "/nas-volumes/v_new", "PUT " + api + "/nas-volumes/v_new", "GET " + api + "/nas-volumes/v_new"}
	if got := app.sent(); !reflect.DeepEqual(got, want) {
		t.Errorf("the retry sent %q, want %q", got, want)
	}
	pool.put("v_new", "1073741824", "Pool-0/v_src@v_new")
	app.on("PUT", "/nas-volumes/v_new", recorded(t, "errors", "SetNASVolumeQuota", "400_ValidationError_6317af.json"))
	_, err = cp.CreateVolume(bg, req)
	wantCode(t, "a retry whose grow fails", err, codes.Internal)
	if got := app.sent(); !reflect.DeepEqual(got, want[:2]) {
		t.Errorf("a retry whose grow fails sent %q, want %q: no delete", got, want[:2])
	}
	if pool.get("v_new") == nil {
		t.Error("a retry whose grow fails deleted the volume")
	}
}

// noDelete checks that no delete went to JovianDSS.
func noDelete(t *testing.T, app *fakeJovian, what string) {
	t.Helper()
	for _, line := range app.sent() {
		if strings.HasPrefix(line, "DELETE ") {
			t.Errorf("%s sent %s", what, line)
		}
	}
}
