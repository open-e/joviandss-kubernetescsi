package driver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jrest "github.com/open-e/joviandss-kubernetescsi/pkg/rest"
)

// recorded answers with a reply of JovianDSS that jdss-rest-api-spec
// recorded, as pkg/rest/testdata keeps it: errors/<call>/<file>, whose
// status is the start of the file's name, or replies/<call>/<file>, a
// success.
func recorded(t *testing.T, kind, call, file string) func(fakeRequest) (int, interface{}) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "rest", "testdata", kind, call, file))
	if err != nil {
		t.Fatal(err)
	}
	status := 200
	if kind == "errors" {
		if status, err = strconv.Atoi(file[:3]); err != nil {
			t.Fatal(err)
		}
	}
	return func(fakeRequest) (int, interface{}) { return status, json.RawMessage(body) }
}

const testPrefix = "iqn.2026-11.com.example"

// publishPaths are the paths of the target of v_a.
type publishPaths struct {
	iqn, hash, targets, target, luns string
}

func pathsOfA() publishPaths {
	hash := jcom.TargetNameHash("v_a")
	iqn := testPrefix + ":" + hash
	targets := pool0 + "/san/iscsi/targets"
	return publishPaths{iqn: iqn, hash: hash, targets: targets, target: targets + "/" + iqn, luns: targets + "/" + iqn + "/luns"}
}

func targetActive(active bool) func(fakeRequest) (int, interface{}) {
	return func(fakeRequest) (int, interface{}) { return 200, data(object{"name": "t", "active": active}) }
}

// lunsOf answers the read of a target's volumes with one volume, in the
// shape the recordings show.
func lunsOf(entries ...object) func(fakeRequest) (int, interface{}) {
	return func(fakeRequest) (int, interface{}) {
		out := []object{}
		for _, e := range entries {
			e = object{"name": e["name"], "lun": e["lun"], "mode": e["mode"], "scsi_id": "97fc7a61c7612c1a",
				"block_size": 512, "prod_id": "Storage", "device_handler": "vdisk_blockio", "eui": "3937666337613631",
				"thin_provisioned": true}
			out = append(out, e)
		}
		return 200, data(out)
	}
}

func lun(name string, n int, mode string) object { return object{"name": name, "lun": n, "mode": mode} }

// A publish makes the target, active, under its IQN, attaches the volume
// as LUN 0 in the mode of the readonly flag, and answers once the target
// reads as active; a target that exists already is taken; a target that
// cannot be made fails the publish with its error.
func TestISCSIPublish(t *testing.T) {
	p := pathsOfA()
	for _, readonly := range []bool{false, true} {
		app := newFakeAppliance(t)
		d := app.iscsi()
		app.on("POST", p.targets, func(fakeRequest) (int, interface{}) { return 201, data(object{"name": p.iqn}) })
		app.on("POST", p.luns, func(fakeRequest) (int, interface{}) { return 201, nil })
		app.on("GET", p.target, targetActive(true))
		ctxt, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, readonly)
		if err != nil {
			t.Fatalf("readonly %t: %s", readonly, err.Error())
		}
		want := map[string]string{"iqn": p.iqn, "target": p.hash, "lun": "0"}
		if !reflect.DeepEqual(*ctxt, want) {
			t.Errorf("readonly %t: the context %v, want %v", readonly, *ctxt, want)
		}
		reqs := app.sent()
		if got := lines(reqs); !reflect.DeepEqual(got, []string{"POST " + p.targets, "POST " + p.luns, "GET " + p.target}) {
			t.Fatalf("readonly %t: the requests %q", readonly, got)
		}
		if reqs[0].Body["name"] != p.iqn || reqs[0].Body["active"] != true {
			t.Errorf("readonly %t: the target is made as %v", readonly, reqs[0].Body)
		}
		mode := "wt"
		if readonly {
			mode = "ro"
		}
		if reqs[1].Body["name"] != "v_a" || reqs[1].Body["mode"] != mode || reqs[1].Body["lun"] != float64(0) {
			t.Errorf("readonly %t: the attach %v, want v_a as LUN 0 in mode %s", readonly, reqs[1].Body, mode)
		}
	}

	app := newFakeAppliance(t)
	d := app.iscsi()
	app.on("POST", p.targets, recorded(t, "errors", "CreateTarget", "409_TargetNameConflictErrorTargetWithNameIsAlreadyPresent_7a89c4.json"))
	app.on("POST", p.luns, func(fakeRequest) (int, interface{}) { return 201, nil })
	app.on("GET", p.target, targetActive(true))
	if _, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, false); err != nil {
		t.Errorf("a target that exists: %s", err.Error())
	}
	app.sent()

	app.on("POST", p.targets, recorded(t, "errors", "CreateTarget", "500_ValueErrorDoesNotAppearToBeAn.json"))
	if _, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, false); jrest.ErrCode(err) != jrest.RestErrorFailureUnknown {
		t.Errorf("a target that cannot be made: error %v", err)
	}
	if got := app.seen(); !reflect.DeepEqual(got, []string{"POST " + p.targets}) {
		t.Errorf("a target that cannot be made: the requests %q, want no attach", got)
	}
}

// When the attach fails because the volume does not exist, the target goes,
// deleted by the IQN it was made under, not by its hash, and the publish
// answers the error of the attach: no target is left behind.
func TestISCSIPublishOfAVolumeThatDoesNotExist(t *testing.T) {
	p := pathsOfA()
	app := newFakeAppliance(t)
	d := app.iscsi()
	app.on("POST", p.targets, func(fakeRequest) (int, interface{}) { return 201, nil })
	app.on("POST", p.luns, recorded(t, "errors", "AttachVolumeToTarget", "404_ItemNotFoundErrorVolumeNotFoundInPool.json"))
	app.on("DELETE", p.target, noContent)
	_, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, false)
	if jrest.ErrCode(err) != jrest.RestErrorResourceDNEVolume {
		t.Errorf("a volume that does not exist: error %v, want the code %d", err, jrest.RestErrorResourceDNEVolume)
	}
	want := []string{"POST " + p.targets, "POST " + p.luns, "DELETE " + p.target}
	if got := app.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("the requests %q, want %q", got, want)
	}
}

// An attach that JovianDSS refuses busy, "Volume ... is already used", as
// it answers a repeated attach, or ResourceExists, "LUN 0 is already used",
// reads the volumes of the target: the volume there as LUN 0 in the mode of
// the request goes on, and the publish answers the same context; there in
// the other mode answers ResourceExists, which names both modes; anywhere
// else, or not there, answers the error of the attach; and a read of the
// volumes that fails answers its own error (question 87).
func TestISCSIPublishOfAnAttachedVolume(t *testing.T) {
	p := pathsOfA()
	refusals := map[string]struct {
		file string
		code int
	}{
		"busy":           {"409_ItemConflictErrorVolumeDevIsAlreadyUsed.json", jrest.RestErrorResourceBusy},
		"ResourceExists": {"409_ItemConflictErrorLunIsAlreadyUsedIn.json", jrest.RestErrorResourceExists},
	}
	for what, refusal := range refusals {
		for _, c := range []struct {
			what     string
			luns     func(fakeRequest) (int, interface{})
			readonly bool
			code     int // the code of the answer, 0 for none
		}{
			{"attached in the mode asked for", lunsOf(lun("v_a", 0, "wt")), false, jrest.RestErrorOk},
			{"attached read-only, asked read-only", lunsOf(lun("v_b", 1, "wt"), lun("v_a", 0, "ro")), true, jrest.RestErrorOk},
			{"attached in the other mode", lunsOf(lun("v_a", 0, "wt")), true, jrest.RestErrorResourceExists},
			{"attached read-only, asked writable", lunsOf(lun("v_a", 0, "ro")), false, jrest.RestErrorResourceExists},
			{"another volume as LUN 0", lunsOf(lun("v_b", 0, "wt")), false, refusal.code},
			{"the volume as another LUN", lunsOf(lun("v_a", 1, "wt")), false, refusal.code},
			{"no volume on the target", lunsOf(), false, refusal.code},
			{"a read of the volumes that fails", recorded(t, "errors", "GetTargetLuns", "404_ItemNotFoundErrorTargetNotExists.json"), false, jrest.RestErrorResourceDNETarget},
		} {
			app := newFakeAppliance(t)
			d := app.iscsi()
			app.on("POST", p.targets, recorded(t, "errors", "CreateTarget", "409_TargetNameConflictErrorTargetWithNameIsAlreadyPresent_7a89c4.json"))
			app.on("POST", p.luns, recorded(t, "errors", "AttachVolumeToTarget", refusal.file))
			app.on("GET", p.luns, c.luns)
			app.on("GET", p.target, targetActive(true))
			ctxt, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, c.readonly)
			if jrest.ErrCode(err) != c.code {
				t.Errorf("%s, %s: error %v, want the code %d", what, c.what, err, c.code)
				continue
			}
			want := []string{"POST " + p.targets, "POST " + p.luns, "GET " + p.luns}
			if c.code == jrest.RestErrorOk {
				want = append(want, "GET "+p.target)
				if !reflect.DeepEqual(*ctxt, map[string]string{"iqn": p.iqn, "target": p.hash, "lun": "0"}) {
					t.Errorf("%s, %s: the context %v", what, c.what, *ctxt)
				}
			}
			if c.code == jrest.RestErrorResourceExists && strings.Contains(c.what, "mode") &&
				!(strings.Contains(err.Error(), "wt") && strings.Contains(err.Error(), "ro")) {
				t.Errorf("%s, %s: the error %q names not both modes", what, c.what, err.Error())
			}
			if got := app.seen(); !reflect.DeepEqual(got, want) {
				t.Errorf("%s, %s: the requests %q, want %q", what, c.what, got, want)
			}
		}
	}
}

// shortWait makes the pause between two reads of the target and the wait
// of a call without a deadline short for a test, after it checks the
// plugin's own: 1 s and 60 s (questions 67 and 73).
func shortWait(t *testing.T, pause, wait time.Duration) {
	t.Helper()
	if targetWaitPause != time.Second || targetWaitWithoutDeadline != 60*time.Second {
		t.Fatalf("targetWaitPause %v, targetWaitWithoutDeadline %v; want 1 s and 60 s", targetWaitPause, targetWaitWithoutDeadline)
	}
	targetWaitPause, targetWaitWithoutDeadline = pause, wait
	t.Cleanup(func() { targetWaitPause, targetWaitWithoutDeadline = time.Second, 60*time.Second })
}

// The publish reads its target, a pause apart, while JovianDSS answers
// that it does not exist, ResourceDNETarget, or that it is not active, and
// answers once it is active; another failure of the read ends the wait
// with its own error; the wait ends with the time of the call, and lasts
// 60 seconds at most in a call that carries no deadline, and no longer
// than that call's deadline in one that does.
func TestISCSIPublishWaitsForItsTarget(t *testing.T) {
	shortWait(t, 5*time.Millisecond, 100*time.Millisecond)
	p := pathsOfA()
	app := newFakeAppliance(t)
	d := app.iscsi()
	app.on("POST", p.targets, func(fakeRequest) (int, interface{}) { return 201, nil })
	app.on("POST", p.luns, func(fakeRequest) (int, interface{}) { return 201, nil })
	notThere := recorded(t, "errors", "GetTarget", "404_ItemNotFoundErrorTargetNotExists.json")
	read := func(showFrom int, then func(fakeRequest) (int, interface{})) *int {
		reads := 0
		app.on("GET", p.target, func(r fakeRequest) (int, interface{}) {
			reads++
			switch {
			case reads >= showFrom:
				return then(r)
			case reads == showFrom-1:
				return targetActive(false)(r)
			default:
				return notThere(r)
			}
		})
		return &reads
	}

	reads := read(4, targetActive(true))
	if _, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, false); err != nil || *reads != 4 {
		t.Errorf("a target active at the fourth read: error %v, %d reads", err, *reads)
	}
	reads = read(2, somethingNew)
	if _, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, false); jrest.ErrCode(err) != jrest.RestErrorFailureUnknown || *reads != 2 {
		t.Errorf("a read that fails: error %v after %d reads, want its own error after 2", err, *reads)
	}

	// a target that never comes: the call without a deadline waits 100 ms
	// here in place of 60 s, the call with one waits until it
	reads = read(1<<30, targetActive(true))
	start := time.Now()
	_, err := d.PublishVolume(app.ctx, "Pool-0", volumeA(t), testPrefix, false)
	if took := time.Since(start); jrest.ErrCode(err) != jrest.RestErrorRequestTimeout || took < 100*time.Millisecond || took > 5*time.Second || *reads < 2 {
		t.Errorf("a target that never comes, without a deadline: error %v after %v and %d reads", err, took, *reads)
	}
	ctx, cancel := context.WithTimeout(app.ctx, 300*time.Millisecond)
	defer cancel()
	start = time.Now()
	_, err = d.PublishVolume(ctx, "Pool-0", volumeA(t), testPrefix, false)
	if took := time.Since(start); jrest.ErrCode(err) != jrest.RestErrorRequestTimeout || took < 300*time.Millisecond || took > 5*time.Second {
		t.Errorf("a target that never comes, with a deadline of 300 ms: error %v after %v", err, took)
	}
	// a deadline longer than the wait of a call without one is the limit
	reads = read(30, targetActive(true))
	ctx, cancel = context.WithTimeout(app.ctx, 10*time.Second)
	defer cancel()
	if _, err := d.PublishVolume(ctx, "Pool-0", volumeA(t), testPrefix, false); err != nil || *reads != 30 {
		t.Errorf("a target active after 150 ms, in a call of 10 s: error %v, %d reads", err, *reads)
	}
}
