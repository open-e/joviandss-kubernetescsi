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

package rest

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

// The search of the pool's snapshots sends GET pools/<pool>/snapshots with
// search=<name> and per_page=0, the name escaped into the query, so that a
// space, a colon or an "&" in it stays in the search and adds no
// parameter. It returns the entries of the reply as GetSnapshotsEntries
// returns them (question 28).
func TestSearchSnapshotsSendsTheSearch(t *testing.T) {
	app := newFakeAppliance(t)
	var page []byte
	for _, f := range loadReplyFixtures(t) {
		if f.Call == "GetSnapshotsEntries" {
			page = f.body(t)
			break
		}
	}
	if page == nil {
		t.Fatal("no reply fixture of GetSnapshotsEntries")
	}
	app.answer(200, "application/json", page)
	listed, err := app.ep.GetSnapshotsEntries(app.ctx, "Pool-0", 0, 100)
	if err != nil {
		t.Fatal(err.Error())
	}
	app.seen()
	for name, query := range map[string]string{
		"s_1":           "search=s_1&per_page=0",
		"hand 2:a":      "search=hand+2%3Aa&per_page=0",
		"a.b":           "search=a.b&per_page=0",
		"x&per_page=10": "search=x%26per_page%3D10&per_page=0",
	} {
		found, err := app.ep.SearchSnapshots(app.ctx, "Pool-0", name)
		if err != nil {
			t.Errorf("the search for %q: %s", name, err.Error())
			continue
		}
		if !reflect.DeepEqual(found, listed) {
			t.Errorf("the search for %q returns %+v, want the entries GetSnapshotsEntries returns: %+v", name, found, listed)
		}
		reqs := app.seen()
		if len(reqs) != 1 || reqs[0].Method != "GET" || reqs[0].Path != "/api/v4/pools/Pool-0/snapshots?"+query {
			t.Errorf("the search for %q sent %+v, want one GET of /api/v4/pools/Pool-0/snapshots?%s", name, reqs, query)
		}
	}

	// the pool's name stays one path segment, and an empty one sends nothing
	app.searchIn(t, "a/b", "/api/v4/pools/a%2Fb/snapshots?search=s_1&per_page=0")
	for _, bad := range []string{"", ".", ".."} {
		if _, err := app.ep.SearchSnapshots(app.ctx, bad, "s_1"); err == nil || err.GetCode() != RestErrorArgumentIncorrect {
			t.Errorf("the pool %q: error %v, want the code %d", bad, err, RestErrorArgumentIncorrect)
		}
	}
	if reqs := app.seen(); len(reqs) != 0 {
		t.Errorf("a search in a pool with no name sent %d requests", len(reqs))
	}
}

// searchIn sends a search for s_1 in pool and checks the path it sent.
func (app *fakeAppliance) searchIn(t *testing.T, pool, want string) {
	t.Helper()
	app.seen()
	app.ep.SearchSnapshots(app.ctx, pool, "s_1")
	if reqs := app.seen(); len(reqs) != 1 || reqs[0].Path != want {
		t.Errorf("the search in the pool %q sent %+v, want %s", pool, reqs, want)
	}
}

// The search takes the table of errors of GetSnapshotsEntries: the
// recordings answer a missing pool on its path as on that call's, and
// every error fixture of that call gives the search the same two codes.
func TestSearchSnapshotsTakesTheErrorsOfTheList(t *testing.T) {
	app := newFakeAppliance(t)
	n := 0
	for _, f := range loadErrorFixtures(t) {
		if f.Call != "GetSnapshotsEntries" {
			continue
		}
		n++
		contentType := "application/json"
		if f.Kind == "" {
			contentType = "text/html"
		}
		app.answer(f.Status, contentType, f.body(t))
		found, err := app.ep.SearchSnapshots(app.ctx, "Pool-0", "s_1")
		if err == nil || found != nil {
			t.Errorf("%s: the search returned %v and no error", f.File, found)
			continue
		}
		if err.GetCode() != f.Code || err.GetKindCode() != f.KindCode {
			t.Errorf("%s: the search returned the codes %d and %d, want %d (%s) and %d",
				f.File, err.GetCode(), err.GetKindCode(), f.Code, f.CodeName, f.KindCode)
		}
	}
	if n == 0 {
		t.Fatal("no error fixture of GetSnapshotsEntries")
	}
	// the reply of a missing pool, as the recordings give it on this path
	app.answer(404, "application/json", []byte(`{"data": null, "error": {"class": "opene.exceptions.ItemNotFoundError", "message": "Pool Pool-9 not found.", "url": "http://127.0.0.1:81/api/v4/pools/Pool-9/snapshots"}}`))
	if _, err := app.ep.SearchSnapshots(app.ctx, "Pool-9", "s_1"); err == nil || err.GetCode() != RestErrorResourceDNEPool {
		t.Errorf("a missing pool: error %v, want the code %d", err, RestErrorResourceDNEPool)
	}
}

// The request log line of a search shows the search that was sent, at
// Debug, with its query string (Testing step 22).
func TestSearchSnapshotsLogsItsSearch(t *testing.T) {
	app := newFakeAppliance(t)
	app.answer(200, "application/json", []byte(`{"data": {"results": 0, "entries": []}, "error": null}`))
	app.log.entries = nil
	if _, err := app.ep.SearchSnapshots(app.ctx, "Pool-0", "hand 2:a"); err != nil {
		t.Fatal(err.Error())
	}
	want := "GET api/v4/pools/Pool-0/snapshots?search=hand+2%3Aa&per_page=0: 200 ("
	lines := 0
	for _, e := range app.log.entries {
		if e.Level == logrus.DebugLevel && strings.HasPrefix(e.Message, want) {
			lines++
		}
	}
	if lines != 1 {
		var got []string
		for _, e := range app.log.entries {
			got = append(got, fmt.Sprintf("%s: %s", e.Level, e.Message))
		}
		t.Errorf("%d request log lines that begin %q, want 1: %q", lines, want, got)
	}
}
