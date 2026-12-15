package driver

import (
	"strings"
	"testing"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// The ID of a volume that comes in through a CSI request is read in the
// forms the plugin gives a volume. An empty ID is missing; an ID without a
// prefix the plugin reads is one it cannot have made; an ID with such a
// prefix and a rest that does not fit it, or of more than 128 bytes, has a
// bad form.
func TestVolumeIDFromACSIRequest(t *testing.T) {
	for _, id := range []string{
		"v_pvc-0a1b2c3d-4e5f-6789-abcd-ef0123456789",
		"vh_a_b_MEXGE---", // "a.b"
		"vx_9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08",
		"v_legacy",
		"v_" + strings.Repeat("a", 126), // 128 characters, the longest
	} {
		vd, st := NewVolumeDescFromCSIID(id)
		if st != jcom.IDOK || vd.VDS() != id || vd.CSIID() != id {
			t.Errorf("the ID %q is refused: state %d", id, st)
		}
	}
	for what, c := range map[string]struct {
		id string
		st jcom.IDState
	}{
		"an empty ID":           {"", jcom.IDMissing},
		"a dot":                 {".", jcom.IDNotOurs},
		"two dots":              {"..", jcom.IDNotOurs},
		"a slash":               {"v_a/b", jcom.IDBadForm},
		"a parent":              {"v_a/../b", jcom.IDBadForm},
		"a space":               {"v_a b", jcom.IDBadForm},
		"an escaped slash":      {"v_a%2Fb", jcom.IDBadForm},
		"a query":               {"v_a?x=1", jcom.IDBadForm},
		"a fragment":            {"v_a#b", jcom.IDBadForm},
		"a dot in the name":     {"v_a.b", jcom.IDBadForm},
		"an equals sign":        {"vh_a_b_MEXGE===", jcom.IDBadForm},
		"an earlier release":    {"vp_pvc-1", jcom.IDNotOurs},
		"its base32 form":       {"vb_MEXGE---", jcom.IDNotOurs},
		"its hash form":         {"vs_9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08", jcom.IDNotOurs},
		"a letter not in ASCII": {"v_ä", jcom.IDBadForm},
		"a line break":          {"v_a\nb", jcom.IDBadForm},
		"129 characters":        {"v_" + strings.Repeat("a", 127), jcom.IDBadForm},
		"1000 characters":       {"v_" + strings.Repeat("a", 997), jcom.IDBadForm},
		"no prefix":             {"backup-volume", jcom.IDNotOurs}, // a name the appliance takes
	} {
		vd, st := NewVolumeDescFromCSIID(c.id)
		if st != c.st || vd != nil {
			t.Errorf("%s: the ID %q has the state %d, want %d", what, c.id, st, c.st)
		}
	}
}

// The ID of a snapshot that comes in through a CSI request is its name on
// the appliance, whoever named it, and names no volume: the descriptor has
// none. An empty ID is missing; an ID that is no name JovianDSS takes for a
// snapshot is one the plugin cannot have given.
func TestSnapshotIDFromACSIRequest(t *testing.T) {
	vd, err := NewVolumeDescFromVDS("v_vol")
	if err != nil {
		t.Fatal(err)
	}
	made := NewSnapshotDescFromName(vd, "snap-1")
	if made.CSIID() != "s_snap-1" || made.SDS() != "s_snap-1" {
		t.Fatalf("the ID of the snapshot snap-1 is %q, its name %q; want s_snap-1 for both", made.CSIID(), made.SDS())
	}
	sd, st := NewSnapshotDescFromCSIID(made.CSIID())
	if st != jcom.IDOK || sd.SDS() != "s_snap-1" || sd.CSIID() != "s_snap-1" || sd.Name() != "snap-1" || sd.GetVD() != nil {
		t.Fatalf("the ID %q of a snapshot the plugin made: %+v, state %d", made.CSIID(), sd, st)
	}
	for _, id := range []string{"zz_x", "a.b:c", "s_", "sh_a_1", "sp_daily_dnBfYWJj", "next page please", strings.Repeat("a", 128)} {
		sd, st := NewSnapshotDescFromCSIID(id)
		if st != jcom.IDOK || sd.SDS() != id || sd.CSIID() != id || sd.Name() != id {
			t.Errorf("the ID %q is refused: state %d", id, st)
		}
	}
	for what, c := range map[string]struct {
		id string
		st jcom.IDState
	}{
		"an empty ID":    {"", jcom.IDMissing},
		"a dot":          {".", jcom.IDNotOurs},
		"two dots":       {"..", jcom.IDNotOurs},
		"an at sign":     {"a@b", jcom.IDNotOurs},
		"a bracket":      {"b[", jcom.IDNotOurs},
		"a star":         {"*", jcom.IDNotOurs},
		"base64":         {"zz_x_dnBfYQ==", jcom.IDNotOurs},
		"a slash":        {"s_a/b", jcom.IDNotOurs},
		"129 characters": {strings.Repeat("a", 129), jcom.IDNotOurs},
	} {
		sd, st := NewSnapshotDescFromCSIID(c.id)
		if st != c.st || sd != nil {
			t.Errorf("%s: the ID %q has the state %d, want %d", what, c.id, st, c.st)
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
			if !jcom.PlainName.MatchString(vds) {
				t.Fatalf("a %s name of %d bytes gives the appliance name %q, which a volume's name cannot be", what, len(name), vds)
			}
			if back, st := NewVolumeDescFromCSIID(vd.CSIID()); st != jcom.IDOK || back.VDS() != vds {
				t.Fatalf("the ID %q of a %s name of %d bytes does not read back: state %d", vd.CSIID(), what, len(name), st)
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
