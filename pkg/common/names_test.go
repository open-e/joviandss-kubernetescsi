package common

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// hashForm is the name of the hash form: the kind, "x_", and the SHA-256 of
// the CSI name in upper-case hexadecimal.
func hashForm(kind, csiName string) string {
	return fmt.Sprintf("%sx_%X", kind, sha256.Sum256([]byte(csiName)))
}

// namesOf gives names of n bytes in the shapes a CO can send: plain, with
// a dot, with a space, and with letters outside ASCII.
func namesOf(n int) map[string]string {
	return map[string]string{
		"plain":        strings.Repeat("a", n),
		"with a dot":   strings.Repeat("a", n-1) + ".",
		"with a space": " " + strings.Repeat("a", n-1),
		"not ASCII":    strings.Repeat("ą", n/2) + strings.Repeat("a", n%2),
	}
}

// Every CSI name of 1 to 128 bytes, of a volume and of a snapshot, gives a
// name that JovianDSS takes and that reads back as that CSI name, or the
// hash form of it. The plain form is taken while it fits, then the
// sanitized form, then the hash form (questions 43 and 44). The name is
// the ID: a volume's reads as a volume ID, a snapshot's as a snapshot ID
// that the lists keep.
func TestEveryCSINameReadsBack(t *testing.T) {
	for _, k := range []struct {
		kind  string
		limit int
	}{{"v", MaxVolumeName}, {"s", MaxSnapshotName}} {
		for n := 1; n <= 128; n++ {
			for what, name := range namesOf(n) {
				if len(name) != n {
					t.Fatalf("the %s name %q has %d bytes, want %d", what, name, len(name), n)
				}
				got := ApplianceName(k.kind, name, k.limit)
				want := k.kind + "_" + name
				if !PlainName.MatchString(name) {
					want = k.kind + "h_" + NotPlain.ReplaceAllString(name, "_") + "_" + JBase32FromStr(name)
				}
				if len(want) > k.limit {
					want = hashForm(k.kind, name)
				}
				if got != want {
					t.Fatalf("kind %s, a %s name of %d bytes: %q, want %q", k.kind, what, n, got, want)
				}
				if len(got) > k.limit || !PlainName.MatchString(got) {
					t.Fatalf("kind %s, a %s name of %d bytes: %q is no name JovianDSS takes", k.kind, what, n, got)
				}
				back, known, err := CSINameOf(k.kind, got)
				switch {
				case err != nil:
					t.Fatalf("kind %s: %q does not read back: %v", k.kind, got, err)
				case known && back != name:
					t.Fatalf("kind %s: %q reads back as %q, want %q", k.kind, got, back, name)
				case !known && got != hashForm(k.kind, name):
					t.Fatalf("kind %s: %q reads as no CSI name and is not the hash form", k.kind, got)
				}
				if k.kind == "v" {
					if _, _, st := ReadID("v", got); st != IDOK || !ReadSourceVolumeID(got) {
						t.Fatalf("the volume name %q is no volume ID: state %d", got, st)
					}
				} else if ReadSnapshotID(got) != IDOK || !SnapshotListed("v_a", got) {
					t.Fatalf("the snapshot name %q is no snapshot ID the lists keep", got)
				}
			}
		}
	}
}

// The forms of an earlier release, vp_, vb_ and vs_ for a volume and sp_,
// sb_ and ss_ for a snapshot, are not the plugin's own: no call reads them
// as names it made (question 51). A volume ID in those forms is one the
// plugin cannot have made. A snapshot's ID is its name, so a name in those
// forms is still a snapshot ID, unless it holds a character that no
// snapshot's name holds, and a volume's name in those forms is still a
// source volume ID of ListSnapshots, whose snapshots are listed under
// their names (questions 52, 115 and 118).
func TestFormsOfAnEarlierReleaseAreNotThePlugins(t *testing.T) {
	hex := fmt.Sprintf("%X", sha256.Sum256([]byte("pvc-1")))
	for _, name := range []string{"vp_pvc-1", "vb_OB3GGLJR", "vs_" + hex, "vp_x"} {
		if _, _, err := CSINameOf("v", name); err != ErrNotOurs {
			t.Errorf("the volume name %q is read: %v", name, err)
		}
		if _, _, st := ReadID("v", name); st != IDNotOurs {
			t.Errorf("the volume ID %q has the state %d, want one the plugin cannot have made", name, st)
		}
		if !ReadSourceVolumeID(name) {
			t.Errorf("%q is no source volume ID of ListSnapshots", name)
		}
	}
	for _, name := range []string{"sp_daily", "sb_MJSWM33SMUQHK4DHOJQWIZI-", "ss_" + hex, "sp_daily_dnBfYWJj"} {
		if _, _, err := CSINameOf("s", name); err != ErrNotOurs {
			t.Errorf("the snapshot name %q is read: %v", name, err)
		}
		if ReadSnapshotID(name) != IDOK || !SnapshotListed("vp_pvc-1", name) {
			t.Errorf("the snapshot %q of vp_pvc-1 is not listed under its name", name)
		}
	}
	for _, id := range []string{"sp_x_dnBfYQ==", "sp_x_dnB+fY/Q"} {
		if ReadSnapshotID(id) != IDNotOurs {
			t.Errorf("the snapshot ID %q of an earlier release is read", id)
		}
	}
}

// The names of Testing step 20: a snapshot name of 128 characters with a
// dot takes the hash form, as one of 112 letters does, since s_<name>
// would have 114 characters; one of 111 letters keeps s_<name>, of 113
// bytes (questions 55 and 116).
func TestSnapshotNamesAtTheLimit(t *testing.T) {
	dotted := strings.Repeat("a", 60) + "." + strings.Repeat("b", 67)
	if len(dotted) != 128 {
		t.Fatalf("the dotted name has %d bytes", len(dotted))
	}
	if got := ApplianceName("s", dotted, MaxSnapshotName); got != hashForm("s", dotted) {
		t.Errorf("a name of 128 characters with a dot: %q, want the hash form", got)
	}
	if got := ApplianceName("s", strings.Repeat("a", 112), MaxSnapshotName); got != hashForm("s", strings.Repeat("a", 112)) {
		t.Errorf("a name of 112 letters: %q, want the hash form", got)
	}
	got := ApplianceName("s", strings.Repeat("a", 111), MaxSnapshotName)
	if got != "s_"+strings.Repeat("a", 111) || len(got) != 113 {
		t.Errorf("a name of 111 letters: %q of %d bytes, want s_ and the name, 113 bytes", got, len(got))
	}
}

// The names of Testing step 25: v_<name>, vh_ with the sanitized name and
// the base32 of the name for a name with another character, a letter
// outside ASCII such as "ą" among them, and vx_ for a name too long for
// those forms, a plain name of 127 characters among them (question 44).
func TestVolumeNamesOfTheNewForms(t *testing.T) {
	for name, want := range map[string]string{
		"pvc-1":                  "v_pvc-1",
		"ą":                      "vh___" + JBase32FromStr("ą"),
		"a.b":                    "vh_a_b_MEXGE---",
		strings.Repeat("a", 126): "v_" + strings.Repeat("a", 126),
		strings.Repeat("a", 127): hashForm("v", strings.Repeat("a", 127)),
	} {
		got := ApplianceName("v", name, MaxVolumeName)
		if got != want {
			t.Errorf("the volume %q is named %q, want %q", name, got, want)
		}
		if back, known, err := CSINameOf("v", got); err != nil || (known && back != name) {
			t.Errorf("%q reads back as %q, %v", got, back, err)
		}
	}
}

// A name with a prefix the plugin reads and a rest that does not fit it
// has a bad form; a name with no such prefix is one the plugin cannot have
// made (Testing step 6, question 51).
func TestNamesOfABadForm(t *testing.T) {
	for name, want := range map[string]error{
		"v_":              ErrBadForm, // nothing behind the prefix
		"vh_a_b_MEXGF---": ErrBadForm, // the base32 of "a.b" is MEXGE---
		"vh_a_b_MEXGE===": ErrBadForm,
		"vh_ab_MFRA----":  ErrBadForm, // "ab" takes the plain form
		"vh_a_MEXGE---":   ErrBadForm, // "a.b" sanitized is a_b
		"vh_":             ErrBadForm,
		"vx_1":            ErrBadForm,
		"vx_" + strings.ToLower(hashForm("v", "a")[3:]): ErrBadForm,
		"v_a.b":                         ErrBadForm,
		"v_" + strings.Repeat("a", 127): ErrBadForm, // 129 bytes
		"zz_x":                          ErrNotOurs,
		"vp_x":                          ErrNotOurs,
		"backup-volume":                 ErrNotOurs,
	} {
		if _, _, err := CSINameOf("v", name); err != want {
			t.Errorf("%q: %v, want %v", name, err, want)
		}
	}
	if name, known, err := CSINameOf("v", "vh_a_b_MEXGE---"); err != nil || !known || name != "a.b" {
		t.Errorf("vh_a_b_MEXGE--- reads as %q, %t, %v; want a.b", name, known, err)
	}
}

// The IDs of Testing step 6, read before any request: the state of a
// volume ID, a snapshot ID and a source volume ID of ListSnapshots.
func TestIDsOfAnyForm(t *testing.T) {
	for id, want := range map[string]IDState{
		"":                IDMissing,
		"zz_x":            IDNotOurs,
		"fake-vol-id":     IDNotOurs,
		"vp_x":            IDNotOurs,
		"v_":              IDBadForm,
		"vh_a_b_MEXGF---": IDBadForm,
		"v_missing":       IDOK,
	} {
		if _, _, st := ReadID("v", id); st != want {
			t.Errorf("the volume ID %q has the state %d, want %d", id, st, want)
		}
	}
	for id, want := range map[string]IDState{
		"":                            IDMissing,
		"zz_x":                        IDOK,
		"a.b:c":                       IDOK,
		"s_":                          IDOK,
		"sh_a_1":                      IDOK,
		"sp_daily_dnBfYWJj":           IDOK,
		"s_missing":                   IDOK,
		"hand 2:a":                    IDOK,
		strings.Repeat("a", 128):      IDOK,
		"a@b":                         IDNotOurs,
		"b[":                          IDNotOurs,
		"*":                           IDNotOurs,
		"zz_x_dnBfYQ==":               IDNotOurs,
		"sp_x_dnBfYQ==":               IDNotOurs,
		".":                           IDNotOurs,
		"..":                          IDNotOurs,
		strings.Repeat("a", 129):      IDNotOurs,
		"s_a/b":                       IDNotOurs,
		"s_" + strings.Repeat("ą", 2): IDNotOurs,
	} {
		if st := ReadSnapshotID(id); st != want {
			t.Errorf("the snapshot ID %q has the state %d, want %d", id, st, want)
		}
	}
	for id, want := range map[string]bool{
		"":                       false,
		"a.b":                    false,
		"a?b":                    false,
		"v_":                     true, // the name of a volume no one has
		"vp_x":                   true,
		"by-hand":                true,
		strings.Repeat("a", 128): true,
		strings.Repeat("a", 129): false,
	} {
		if got := ReadSourceVolumeID(id); got != want {
			t.Errorf("the source volume ID %q: %t, want %t", id, got, want)
		}
	}
}

// A list keeps an entry whose two names are IDs: not one of 129 bytes, of
// the snapshot or of its volume, and not a snapshot's name that ends in a
// space, which JovianDSS reads by no name; a space inside is kept
// (questions 140 and 142).
func TestSnapshotListed(t *testing.T) {
	long := strings.Repeat("a", 128)
	for _, c := range []struct {
		volume, name string
		want         bool
	}{
		{"v_a", "s_1", true},
		{"v_a", long, true},
		{"v_a", long + "a", false},
		{long, "s_1", true},
		{long + "a", "s_1", false},
		{"v_a", "daily 1", true},
		{"v_a", "daily ", false},
		{"v_a.b", "s_1", false},
		{"by-hand", "hand 2:a", true},
		{"v_a", "", false},
	} {
		if got := SnapshotListed(c.volume, c.name); got != c.want {
			t.Errorf("the snapshot %q of %q is listed: %t, want %t", c.name, c.volume, got, c.want)
		}
	}
}

// No example names a volume in a form of an earlier release: every
// volumeHandle of the deploy examples is a volume ID the plugin reads.
func TestExamplesNameVolumesInTheNewForms(t *testing.T) {
	root := filepath.Join("..", "..", "deploy")
	handle := regexp.MustCompile(`(?m)^[ \t]*volumeHandle:[ \t]+([^\s#]+)`)
	found := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range handle.FindAllStringSubmatch(string(raw), -1) {
			found++
			if _, _, st := ReadID("v", m[1]); st != IDOK {
				t.Errorf("%s: the volumeHandle %q is no volume ID the plugin reads: state %d", path, m[1], st)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found < 3 {
		t.Errorf("%d volumeHandle lines under deploy/, want the three examples", found)
	}
}
