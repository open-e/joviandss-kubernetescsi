package rest

import (
	"encoding/json"
	"testing"
)

// An origin, <pool>/<volume>@<snapshot>, is read whole, with a pattern
// anchored at both ends: a snapshot's name may hold ":" and a space, and a
// name read short is another snapshot. An origin that the pattern does
// not take has no parts. Both kinds of volume read it so (question 121).
func TestOriginReadWhole(t *testing.T) {
	for origin, want := range map[string][2]string{
		"Pool-0/v_src@v_clone":     {"v_src", "v_clone"},
		"Pool-0/v_src@v_out:daily": {"v_src", "v_out:daily"},
		"Pool-0/v_src@v_out":       {"v_src", "v_out"},
		"Pool-0/v_src@hand 2:a":    {"v_src", "hand 2:a"},
		"Pool-3/z@a.b-c_d":         {"z", "a.b-c_d"},
		"Pool-0/v_src":             {"", ""},
		"v_src@s_1":                {"", ""},
		"Pool-0/a/b@s_1":           {"", ""},
		"Pool-0/v_src@s_1@s_2":     {"", ""},
		"Pool-0/v_src@":            {"", ""},
		"Pool-0/@s_1":              {"", ""},
		"":                         {"", ""},
	} {
		o := origin
		v := ResourceVolume{Origin: &o}
		n := ResourceNASVolume{Origin: &o}
		if v.OriginVolume() != want[0] || v.OriginSnapshot() != want[1] {
			t.Errorf("the origin %q of a zvol reads as %q and %q, want %q", origin, v.OriginVolume(), v.OriginSnapshot(), want)
		}
		if n.OriginVolume() != want[0] || n.OriginSnapshot() != want[1] {
			t.Errorf("the origin %q of a NAS volume reads as %q and %q, want %q", origin, n.OriginVolume(), n.OriginSnapshot(), want)
		}
	}
	var none ResourceVolume
	if none.OriginVolume() != "" || none.OriginSnapshot() != "" {
		t.Errorf("no origin reads as %q and %q", none.OriginVolume(), none.OriginSnapshot())
	}
}

// The block size of a zvol is its volblocksize, a string of digits; a
// zvol without one, or with one that does not convert, gives 0, and still
// decodes: the key is outside the keys a volume must have (question 105).
func TestVolumeBlockSize(t *testing.T) {
	for raw, want := range map[string]int64{
		`"65536"`:   65536,
		`"4096"`:    4096,
		`"1048576"`: 1048576,
		`null`:      0,
		`"64K"`:     0,
		`"-4096"`:   0,
		`65536`:     0,
		``:          0,
	} {
		body := `{"data": {"name": "v_a", "volsize": "1073741824", "guid": "g", "default_scsi_id": "s", "origin": null`
		if raw != "" {
			body += `, "volblocksize": ` + raw
		}
		body += `}, "error": null}`
		var v ResourceVolume
		if err := decodeData([]byte(body), &v); err != nil {
			t.Errorf("volblocksize %s: %s", raw, err.Error())
			continue
		}
		if got := v.GetBlockSize(); got != want {
			t.Errorf("volblocksize %s reads as %d, want %d", raw, got, want)
		}
	}
}

// The grow of a zvol sends its size, and the grow of a NAS volume its
// quota, each as the one key of the body, a string of digits (question
// 30).
func TestResizeBodies(t *testing.T) {
	app := newFakeAppliance(t)
	app.answer(201, "application/json", []byte(`{"data": null, "error": null}`))
	if err := app.ep.SetVolumeSize(app.ctx, "Pool-0", "v_a", 2000027648); err != nil {
		t.Fatal(err.Error())
	}
	if err := app.ep.SetNASVolumeQuota(app.ctx, "Pool-0", "v_a", 2147483648); err != nil {
		t.Fatal(err.Error())
	}
	reqs := app.seen()
	if len(reqs) != 2 {
		t.Fatalf("%d requests", len(reqs))
	}
	for i, want := range []map[string]interface{}{{"size": "2000027648"}, {"quota": "2147483648"}} {
		var got map[string]interface{}
		if err := json.Unmarshal(reqs[i].Body, &got); err != nil || len(got) != 1 || got[keyOf(want)] != want[keyOf(want)] {
			t.Errorf("%s %s sent %s, want %v", reqs[i].Method, reqs[i].Path, reqs[i].Body, want)
		}
	}
}

func keyOf(m map[string]interface{}) string {
	for k := range m {
		return k
	}
	return ""
}
