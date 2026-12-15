package common

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The names of volumes and snapshots on JovianDSS, in the format of the
// JovianDSS plugin for Proxmox: v_<name> or s_<name> for a CSI name of
// letters, digits, _ and -; vh_ or sh_, the sanitized name, _ and the base32
// of the name for any other; vx_ or sx_ and the SHA-256 of the name for one
// that would be too long. The NFS build shares this code.

// The longest names the plugin gives. A volume's name is its CSI ID, which
// CSI holds to 128 bytes. A snapshot's name of 113 fits under a volume's
// name of 128 in a pool whose name has 12: 12+1+128+1+113 = 255.
const (
	MaxVolumeName   = 128
	MaxSnapshotName = 113
	MaxReadName     = 128 // no name the plugin reads is longer
)

// PlainName matches a CSI name that a name on the appliance holds as it is:
// ASCII letters and digits, _ and -, as JovianDSS takes them. NotPlain
// matches a character that the sanitized form writes as _, as the Proxmox
// plugin's [^A-Za-z0-9_-] does. HashName matches the rest of a hash form.
var (
	PlainName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	NotPlain  = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	HashName  = regexp.MustCompile(`^[0-9A-F]{64}$`)

	ErrNotOurs = errors.New("the plugin cannot have made this name")
	ErrBadForm = errors.New("the name does not fit the form of its prefix")
)

// ApplianceName gives the name on the appliance of a CSI name. kind is "v"
// for a volume and "s" for a snapshot. limit is the longest name of that
// kind.
func ApplianceName(kind, csiName string, limit int) string {
	n := kind + "_" + csiName
	if !PlainName.MatchString(csiName) {
		n = kind + "h_" + NotPlain.ReplaceAllString(csiName, "_") + "_" + JBase32FromStr(csiName)
	}
	if len(n) > limit {
		n = fmt.Sprintf("%sx_%X", kind, sha256.Sum256([]byte(csiName)))
	}
	return n
}

// CSINameOf reads a name on the appliance back. known is false for a hash
// form, which holds no CSI name.
func CSINameOf(kind, n string) (csiName string, known bool, err error) {
	var rest, form string
	switch {
	case strings.HasPrefix(n, kind+"_"):
		rest, form = n[len(kind)+1:], "plain"
	case strings.HasPrefix(n, kind+"h_"):
		rest, form = n[len(kind)+2:], "sanitized"
	case strings.HasPrefix(n, kind+"x_"):
		rest, form = n[len(kind)+2:], "hash"
	default:
		return "", false, ErrNotOurs
	}
	if len(n) > MaxReadName {
		return "", false, ErrBadForm
	}
	switch form {
	case "plain":
		if !PlainName.MatchString(rest) {
			return "", false, ErrBadForm
		}
		return rest, true, nil
	case "sanitized":
		// the sanitized name may hold underscores: the base32 is the
		// part behind the last one. It must be the one the name gives,
		// so = in place of -, line breaks and trailing bits are refused
		i := strings.LastIndex(rest, "_")
		if i < 1 {
			return "", false, ErrBadForm
		}
		name, derr := JBase32ToStr(rest[i+1:])
		if derr != nil || name == "" || PlainName.MatchString(name) ||
			JBase32FromStr(name) != rest[i+1:] ||
			NotPlain.ReplaceAllString(name, "_") != rest[:i] {
			return "", false, ErrBadForm
		}
		return name, true, nil
	default:
		if !HashName.MatchString(rest) {
			return "", false, ErrBadForm
		}
		return "", false, nil
	}
}
