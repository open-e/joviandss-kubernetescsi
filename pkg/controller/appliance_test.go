package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	entries := []object{}
	for _, s := range app.snapshots {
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
