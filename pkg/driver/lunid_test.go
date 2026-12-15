package driver

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The ID of a volume that comes in through a CSI request is checked against
// the rules the appliance has for a name, and refused with InvalidArgument
// when it breaks them.
func TestVolumeIDFromACSIRequest(t *testing.T) {
	for _, id := range []string{
		"v_pvc-0a1b2c3d-4e5f-6789-abcd-ef0123456789",
		"vh_a_b_MEXGE---", // "a.b"
		"vx_9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08",
		"v_legacy",
		"v_" + strings.Repeat("a", 126), // 128 characters, the longest
	} {
		vd, err := NewVolumeDescFromCSIID(id)
		if err != nil || vd.VDS() != id || vd.CSIID() != id {
			t.Errorf("the ID %q is refused: %v", id, err)
		}
	}
	for what, id := range map[string]string{
		"an empty ID":           "",
		"a dot":                 ".",
		"two dots":              "..",
		"a slash":               "v_a/b",
		"a parent":              "v_a/../b",
		"a space":               "v_a b",
		"an escaped slash":      "v_a%2Fb",
		"a query":               "v_a?x=1",
		"a fragment":            "v_a#b",
		"a dot in the name":     "v_a.b",
		"an equals sign":        "vh_a_b_MEXGE===",
		"an earlier release":    "vp_pvc-1",
		"its base32 form":       "vb_MEXGE---",
		"its hash form":         "vs_9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08",
		"a letter not in ASCII": "v_ä",
		"a line break":          "v_a\nb",
		"129 characters":        "v_" + strings.Repeat("a", 127),
		"1000 characters":       "v_" + strings.Repeat("a", 997),
	} {
		vd, err := NewVolumeDescFromCSIID(id)
		if err == nil || vd != nil || status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: the ID %q is taken, error %v", what, id, err)
		}
	}
	// a name the appliance takes, in a form the plugin does not make
	if _, err := NewVolumeDescFromCSIID("backup-volume"); status.Code(err) != codes.InvalidArgument {
		t.Errorf("an ID without the plugin's prefix: %v", err)
	}
}

// The ID of a snapshot that comes in through a CSI request is its name on
// the appliance, and names no volume: the descriptor has none. An ID that
// is no name the plugin reads is refused with InvalidArgument.
func TestSnapshotIDFromACSIRequest(t *testing.T) {
	vd, err := NewVolumeDescFromVDS("v_vol")
	if err != nil {
		t.Fatal(err)
	}
	made := NewSnapshotDescFromName(vd, "snap-1")
	if made.CSIID() != "s_snap-1" || made.SDS() != "s_snap-1" {
		t.Fatalf("the ID of the snapshot snap-1 is %q, its name %q; want s_snap-1 for both", made.CSIID(), made.SDS())
	}
	sd, err := NewSnapshotDescFromCSIID(made.CSIID())
	if err != nil || sd.SDS() != "s_snap-1" || sd.CSIID() != "s_snap-1" || sd.Name() != "snap-1" || sd.GetVD() != nil {
		t.Fatalf("the ID %q of a snapshot the plugin made: %+v, error %v", made.CSIID(), sd, err)
	}
	for what, id := range map[string]string{
		"an empty ID":                        "",
		"a dot":                              ".",
		"two dots":                           "..",
		"a character the form does not take": "s_snap-1_!!!",
		"an earlier release":                 "sp_snap-1",
		"text":                               "next page please",
	} {
		sd, err := NewSnapshotDescFromCSIID(id)
		if err == nil || sd != nil || status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: the ID %q is taken, error %v", what, id, err)
		}
	}
}

// No name the plugin generates for a volume, and so no CSI ID of a volume
// it creates, is longer than 128 bytes; every one of them is a name the
// appliance takes, and reads back as the ID of the same volume.
func TestGeneratedVolumeNames(t *testing.T) {
	longest := 0
	for n := 1; n <= 300; n++ {
		for what, name := range map[string]string{
			"plain":      strings.Repeat("a", n),
			"with a dot": strings.Repeat("a", n-1) + ".",
			"not ASCII":  strings.Repeat("ä", (n+1)/2),
		} {
			vd, err := NewVolumeDescFromName(name)
			if err != nil {
				t.Fatalf("a %s name of %d bytes: %v", what, len(name), err)
			}
			vds := vd.VDS()
			if len(vds) > longest {
				longest = len(vds)
			}
			if len(vds) > 128 {
				t.Fatalf("a %s name of %d bytes gives the appliance name %q of %d bytes", what, len(name), vds, len(vds))
			}
			if err := checkApplianceName(vds); err != nil {
				t.Fatalf("a %s name of %d bytes gives the appliance name %q: %v", what, len(name), vds, err)
			}
			if back, err := NewVolumeDescFromCSIID(vd.CSIID()); err != nil || back.VDS() != vds {
				t.Fatalf("the ID %q of a %s name of %d bytes does not read back: %v", vd.CSIID(), what, len(name), err)
			}
		}
	}
	if longest != 128 {
		t.Errorf("the longest generated name has %d bytes, want 128", longest)
	}

	for _, c := range []struct {
		name string
		form string
	}{
		{"pvc-0a1b2c3d-4e5f-6789-abcd-ef0123456789", "v_"},
		{strings.Repeat("a", 126), "v_"}, // the longest plain name
		{strings.Repeat("a", 127), "vx_"},
		{strings.Repeat(".", 45), "vh_"}, // its sanitized form has 121 characters
		{strings.Repeat(".", 46), "vx_"}, // and that of 46 bytes would have 130
	} {
		vd, _ := NewVolumeDescFromName(c.name)
		if !strings.HasPrefix(vd.VDS(), c.form) {
			t.Errorf("a name of %d bytes takes the form %s, want %s", len(c.name), vd.VDS()[:3], c.form)
		}
	}
}
