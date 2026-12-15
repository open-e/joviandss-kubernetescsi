package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	log "github.com/sirupsen/logrus"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	jdrvr "github.com/open-e/joviandss-kubernetescsi/pkg/driver"
)

// The controller with the driver of its build, before a fake JovianDSS: an
// HTTPS server that answers the requests of the driver from the routes a
// test gives it, and the search of the pool's snapshots from the snapshots
// the test gives it. A request without a route fails the test.

const api = "/api/v4/pools/Pool-0"

type applianceRequest struct {
	Method string
	Path   string
	Query  url.Values
	Body   map[string]interface{}
	raw    string
}

// String writes a request as the tests compare it.
func (r applianceRequest) String() string {
	if r.raw == "" {
		return r.Method + " " + r.Path
	}
	return r.Method + " " + r.Path + "?" + r.raw
}

type object = map[string]interface{}

type fakeJovian struct {
	t   *testing.T
	srv *httptest.Server
	cfg jcom.RestEndpointCfg

	mu        sync.Mutex
	routes    map[string]func(r applianceRequest) (int, interface{})
	requests  []applianceRequest
	snapshots []object // the snapshots of the pool, of both kinds
	searches  int      // the searches of the pool's snapshots so far
	warned    []string // the Warn lines of the controller
}

// recordWarnings keeps the Warn lines of the controller.
type recordWarnings struct{ app *fakeJovian }

func (recordWarnings) Levels() []log.Level { return []log.Level{log.WarnLevel} }

func (h recordWarnings) Fire(e *log.Entry) error {
	h.app.mu.Lock()
	defer h.app.mu.Unlock()
	h.app.warned = append(h.app.warned, e.Message)
	return nil
}

func newFakeJovian(t *testing.T) *fakeJovian {
	t.Helper()
	app := &fakeJovian{t: t, routes: map[string]func(applianceRequest) (int, interface{}){}}
	app.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := applianceRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), raw: r.URL.RawQuery}
		json.Unmarshal(raw, &req.Body)
		app.mu.Lock()
		app.requests = append(app.requests, req)
		route := app.routes[r.Method+" "+r.URL.Path]
		if route == nil && r.Method == "GET" && r.URL.Path == api+"/snapshots" {
			route = app.search
		}
		app.mu.Unlock()
		if route == nil {
			t.Errorf("the driver sent a request this test has no answer for: %s", req)
			w.WriteHeader(404)
			return
		}
		status, reply := route(req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if reply != nil {
			json.NewEncoder(w).Encode(reply)
		}
	}))
	t.Cleanup(app.srv.Close)
	u, _ := url.Parse(app.srv.URL)
	port, _ := strconv.Atoi(u.Port())
	app.cfg = jcom.RestEndpointCfg{Addrs: []string{u.Hostname()}, Port: port, Prot: "https",
		User: "admin", Pass: "admin", IdleTimeOut: "30s", RetryDelay: "1ms", Insecure: true}
	return app
}

// controller gives a controller of the build, iSCSI or NFS, whose driver
// talks to the fake. The build is set for the test.
func (app *fakeJovian) controller(build jcom.StorageAccessProtocolType) *ControllerPlugin {
	app.t.Helper()
	saved := jcom.PluginProtocol
	jcom.PluginProtocol = build
	app.t.Cleanup(func() { jcom.PluginProtocol = saved })
	l := log.New()
	l.SetOutput(io.Discard)
	l.AddHook(recordWarnings{app})
	le := l.WithField("test", app.t.Name())
	var d jdrvr.CSIDriver
	var err error
	if build == jcom.NFS {
		d, err = jdrvr.NewJovianDSSCSINFSDriver(&app.cfg, le)
	} else {
		d, err = jdrvr.NewJovianDSSCSIISCSiDriver(&app.cfg, 65536, le)
	}
	if err != nil {
		app.t.Fatal(err)
	}
	return &ControllerPlugin{l: l, le: le, d: d, pool: "Pool-0", blockSize: 65536, iqnPrefix: jcom.DefaultIqnPrefix}
}

// on sets the answer to a method and a path under the pool.
func (app *fakeJovian) on(method, path string, route func(r applianceRequest) (int, interface{})) {
	app.mu.Lock()
	defer app.mu.Unlock()
	app.routes[method+" "+api+path] = route
}

// sent returns the requests so far, as lines, and forgets them.
func (app *fakeJovian) sent() (lines []string) {
	app.mu.Lock()
	defer app.mu.Unlock()
	for _, r := range app.requests {
		lines = append(lines, r.String())
	}
	app.requests = nil
	return lines
}

// search answers the search of the pool's snapshots as JovianDSS does: every
// snapshot whose name holds the search, whatever the case, in one reply.
func (app *fakeJovian) search(r applianceRequest) (int, interface{}) {
	if r.Query.Get("per_page") != "0" {
		app.t.Errorf("a search without per_page=0: %s", r)
	}
	want := strings.ToLower(r.Query.Get("search"))
	if want == "" {
		app.t.Errorf("an empty search: %s", r)
	}
	app.mu.Lock()
	app.searches++
	pool := app.snapshots
	app.mu.Unlock()
	entries := []object{}
	for _, s := range pool {
		if strings.Contains(strings.ToLower(s["name"].(string)), want) {
			entries = append(entries, s)
		}
	}
	return 200, data(object{"results": len(entries), "entries": entries})
}

// data is the reply of a success with data.
func data(v interface{}) object { return object{"data": v, "error": nil} }

// snapshotEntry is an entry of the pool's snapshots: a snapshot of a zvol,
// kind 4, or of a NAS volume, kind 1.
func snapshotEntry(volume, name string, kind int) object {
	return object{"name": name, "parent": object{"name": volume, "type": kind},
		"properties": object{"creation": 1762000000, "guid": "guid-" + volume + "@" + name}}
}

func noContent(applianceRequest) (int, interface{}) { return 204, nil }

// searchFor is the line of a search of the pool for name.
func searchFor(name string) string {
	return "GET " + api + "/snapshots?search=" + url.QueryEscape(name) + "&per_page=0"
}

// pages answers a list request from entries, page by page, as JovianDSS
// does.
func pages(entries func() []object) func(r applianceRequest) (int, interface{}) {
	return func(r applianceRequest) (int, interface{}) {
		all := entries()
		page, _ := strconv.Atoi(r.Query.Get("page"))
		per, err := strconv.Atoi(r.Query.Get("per_page"))
		if err != nil || per <= 0 {
			per = 10
		}
		from := min(page*per, len(all))
		to := min(from+per, len(all))
		return 200, data(object{"results": len(all), "entries": append([]object{}, all[from:to]...)})
	}
}

// volumeEntry is a zvol as JovianDSS gives it, in a list and read by name:
// of 1 GiB and a block size of 64 KiB, and a clone of origin, in the form
// <pool>/<volume>@<snapshot>, when origin is not "".
func volumeEntry(name, origin string) object {
	v := object{"name": name, "volsize": "1073741824", "volblocksize": "65536", "is_clone": origin != "",
		"guid": "guid-" + name, "default_scsi_id": "scsi-" + name, "origin": nil}
	if origin != "" {
		v["origin"] = origin
	}
	return v
}

// volumeRead answers the read of a volume with entry.
func volumeRead(entry object) func(applianceRequest) (int, interface{}) {
	return func(applianceRequest) (int, interface{}) { return 200, data(entry) }
}

// snapshotRead answers the read of a zvol snapshot by its name.
func snapshotRead(applianceRequest) (int, interface{}) {
	return 200, data(object{"volsize": "1073741824", "creation": "2026-11-04 23:41:00"})
}

// missing answers 404 without an error body, as JovianDSS answers the
// read of a volume or of a snapshot that does not exist.
func missing(applianceRequest) (int, interface{}) { return 404, nil }

func created(applianceRequest) (int, interface{}) { return 201, nil }

// warnings returns the Warn lines so far and forgets them.
func (app *fakeJovian) warnings() []string {
	app.mu.Lock()
	defer app.mu.Unlock()
	out := app.warned
	app.warned = nil
	return out
}

// onPath sets the answer to a method and a path outside the pool, such as
// /api/v4/shares.
func (app *fakeJovian) onPath(method, path string, route func(r applianceRequest) (int, interface{})) {
	app.mu.Lock()
	defer app.mu.Unlock()
	app.routes[method+" "+path] = route
}

// requestsSent returns the requests so far, with their bodies, and forgets
// them.
func (app *fakeJovian) requestsSent() []applianceRequest {
	app.mu.Lock()
	defer app.mu.Unlock()
	out := app.requests
	app.requests = nil
	return out
}

// recorded answers with a reply of JovianDSS that jdss-rest-api-spec
// recorded, as pkg/rest/testdata keeps it: errors/<call>/<file>, whose
// status is the start of the file's name, or replies/<call>/<file>, a
// success.
func recorded(t *testing.T, kind, call, file string) func(applianceRequest) (int, interface{}) {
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
	return func(applianceRequest) (int, interface{}) { return status, json.RawMessage(body) }
}

// controllerOfBlockSize gives an iSCSI controller whose setting blocksize
// is bs, in the controller and in its driver, as the setup gives them.
func (app *fakeJovian) controllerOfBlockSize(bs int64) *ControllerPlugin {
	app.t.Helper()
	cp := app.controller(jcom.ISCSI)
	d, err := jdrvr.NewJovianDSSCSIISCSiDriver(&app.cfg, bs, cp.le)
	if err != nil {
		app.t.Fatal(err)
	}
	cp.d, cp.blockSize = d, bs
	return cp
}

// zvolPool holds the zvols of a test's pool, and answers their create,
// read, grow and clone as JovianDSS does: a create makes a zvol of the size
// asked for rounded down to whole blocks of its blocksize, 64 KiB without
// one, and a clone has the size and the block size of its source.
type zvolPool struct {
	mu   sync.Mutex
	vols map[string]object
}

// zvols makes the pool's zvols, and answers the requests of the zvols of
// names.
func (app *fakeJovian) zvols(names ...string) *zvolPool {
	p := &zvolPool{vols: map[string]object{}}
	app.on("POST", "/volumes", func(r applianceRequest) (int, interface{}) {
		size, _ := strconv.ParseInt(r.Body["size"].(string), 10, 64)
		bs := int64(65536)
		if b, ok := r.Body["blocksize"].(float64); ok {
			bs = int64(b)
		}
		p.put(r.Body["name"].(string), size/bs*bs, bs, "")
		return 201, nil
	})
	for _, n := range names {
		n := n
		app.on("GET", "/volumes/"+n, func(applianceRequest) (int, interface{}) {
			if v := p.get(n); v != nil {
				return 200, data(v)
			}
			return 404, nil
		})
		app.on("PUT", "/volumes/"+n, func(r applianceRequest) (int, interface{}) {
			size, _ := strconv.ParseInt(r.Body["size"].(string), 10, 64)
			p.mu.Lock()
			defer p.mu.Unlock()
			p.vols[n]["volsize"] = strconv.FormatInt(size, 10)
			return 201, nil
		})
		app.on("POST", "/volumes/"+n+"/snapshots", created)
		app.on("POST", "/volumes/"+n+"/clone", func(r applianceRequest) (int, interface{}) {
			size, bs := p.size(n)
			p.put(r.Body["name"].(string), size, bs, "Pool-0/"+n+"@"+r.Body["snapshot"].(string))
			return 201, nil
		})
	}
	return p
}

// put makes the zvol name of size bytes and blocks of bs bytes, a clone
// of origin when origin is not "".
func (p *zvolPool) put(name string, size, bs int64, origin string) {
	v := volumeEntry(name, origin)
	v["volsize"], v["volblocksize"] = strconv.FormatInt(size, 10), strconv.FormatInt(bs, 10)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.vols[name] = v
}

func (p *zvolPool) get(name string) object {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.vols[name]
}

// size gives the size and the block size of the zvol name, and 0 for one
// that is not there.
func (p *zvolPool) size(name string) (size, bs int64) {
	v := p.get(name)
	if v == nil {
		return 0, 0
	}
	size, _ = strconv.ParseInt(v["volsize"].(string), 10, 64)
	bs, _ = strconv.ParseInt(v["volblocksize"].(string), 10, 64)
	return size, bs
}
