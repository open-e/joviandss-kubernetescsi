/*
Copyright (c) 2024 Open-E, Inc.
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

package common

import (
	"context"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	// "joviandss-kubernetescsi/pkg/rest"
	uuid "github.com/google/uuid"

	"github.com/sirupsen/logrus"
)

var (
	replacertojbase32   = strings.NewReplacer("=", "-")
	replacerfromjbase32 = strings.NewReplacer("-", "=")
)

type StorageAccessProtocolType string

const (
	ISCSI StorageAccessProtocolType = "iscsi"
	NFS   StorageAccessProtocolType = "nfs"
)

// RestEndpointCfg is the endpoint section of the configuration: how the
// plugin reaches the REST API of the appliance. Every key has a yaml tag
// with the name the configuration guide gives it.
type RestEndpointCfg struct {
	// Addrs holds the addresses of the appliance. Only the first is used.
	Addrs []string `json:"addrs,omitempty" yaml:"addrs"`
	Port  int      `json:"port,omitempty" yaml:"port"`
	// Prot is no longer needed: the plugin uses https only, and any other
	// value is refused.
	Prot string `json:"prot,omitempty" yaml:"prot"`
	User string `json:"user,omitempty" yaml:"user"`
	Pass string `json:"pass,omitempty" yaml:"pass"`
	// Insecure turns the check of the appliance's certificate off.
	Insecure bool `json:"insecure,omitempty" yaml:"insecure"`
	// CAFile names a file of PEM certificates to trust beside the system's:
	// the appliance's own certificate, or the CA that signed it.
	CAFile string `json:"cafile,omitempty" yaml:"cafile"`
	// IdleTimeOut is how long the plugin waits for the reply to one request,
	// a duration such as 30s: 120s when it is not set.
	IdleTimeOut string `json:"idletimeout,omitempty" yaml:"idletimeout"`
	// Tries is how many times a GET answered 204, without data, is sent in
	// all: 3 when it is not set, 1 for no second request.
	Tries int `json:"tries,omitempty" yaml:"tries"`
	// RetryDelay is the pause before such a GET is sent again, a duration
	// written like idletimeout: 1s when it is not set.
	RetryDelay string `json:"retrydelay,omitempty" yaml:"retrydelay"`
	// MaxReplySize is the largest reply the plugin reads, in bytes: 1 MiB
	// when it is not set. A larger reply fails its call.
	MaxReplySize int64 `json:"maxreplysize,omitempty" yaml:"maxreplysize"`
}

// ISCSIEndpointCfg is the iscsi section of the configuration.
type ISCSIEndpointCfg struct {
	Vnamelen int `json:"namelen,omitempty" yaml:"namelen"`
	Vpasslen int `json:"passlen,omitempty" yaml:"passlen"`
	// Iqn is the beginning of the name of every target the plugin makes.
	Iqn   string   `json:"iqn,omitempty" yaml:"iqn"`
	Addrs []string `json:"addrs,omitempty" yaml:"addrs"`
	Port  int      `json:"port,omitempty" yaml:"port"`
	// BlockSize is the block size of every volume the plugin makes without
	// a source, in bytes: 65536 when it is not set. JovianDSS takes 4096,
	// 8192, 16384, 32768, 65536, 131072, 262144, 524288 and 1048576, and
	// the controller's setup refuses any other value. A size such as 64K
	// fails the read of the configuration.
	BlockSize int64 `json:"blocksize,omitempty" yaml:"blocksize"`
}

// NFSEndpointCfg is the nfs section of the configuration.
type NFSEndpointCfg struct {
	Addrs []string `json:"addrs,omitempty" yaml:"addrs"`
}

// ControllerCfg stores configaration properties of controller instance
type JovianDSSCfg struct {
	LLevel string `yaml:"loglevel"`
	LDest  string `yaml:"logfile"`
	Pool   string `yaml:"pool"`

	RestEndpointCfg  RestEndpointCfg   `yaml:"endpoint"`
	ISCSIEndpointCfg *ISCSIEndpointCfg `yaml:"iscsi"`
	NFSEndpointCfg   *NFSEndpointCfg   `yaml:"nfs"`
}

func GetLogger(logLevel string, toFile string) (*logrus.Logger, error) {
	log := logrus.New()

	// fmt.Printf("Getting logger with loglevel %s and logfile path %s", logLevel, toFile)

	formater := logrus.TextFormatter{
		DisableColors: false,
		FullTimestamp: true,
	}
	logrus.SetFormatter(&formater)

	if len(toFile) > 0 {
		file, err := os.OpenFile(toFile, os.O_CREATE|os.O_WRONLY, 0o640)
		if err == nil {
			log.Out = file
		} else {
			fmt.Fprintf(os.Stderr, "Logging to file error: %s\n", err.Error())
			return nil, err
		}
	} else {
		fmt.Println("Print log to stdout")
		log.Out = os.Stdout
	}

	lvl, err := logrus.ParseLevel(logLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "LogLevel processing error: %s\n", err.Error())
		return nil, err
	}

	log.SetLevel(lvl)

	return log, nil
}

// GetConfing reads Config from config file
func SetupConfig(path string, c *JovianDSSCfg) error {
	// var c JovianDSSCfg
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	err = yaml.Unmarshal(source, &c)
	if err != nil {
		return err
	}
	return nil
}

type JDSSLoggerContextID int

const loggerKey JDSSLoggerContextID = iota

func WithLogger(ctx context.Context, logger *logrus.Entry) context.Context {
	var traceId string

	id := ctx.Value("traceId")

	switch t := id.(type) {

	case string:
		traceId = t
	case nil:
		traceId = uuid.Must(uuid.NewRandom()).String()
	default:
		traceId = uuid.Must(uuid.NewRandom()).String()
	}

	l := logger.WithFields(logrus.Fields{
		"traceId": traceId,
	})

	return context.WithValue(ctx, loggerKey, l)
}

// Logger From Context
func LFC(ctx context.Context) *logrus.Entry {
	l, ok := ctx.Value(loggerKey).(*logrus.Entry)

	if !ok {
		panic(fmt.Sprintf("Unable to get logger from context %+v", ctx))
	}

	return l
}

// The rule for the name of an iSCSI target: lower case only, which the
// appliance does not require but the plugin keeps to, and 220 characters at
// most, the longest name seen accepted.
const maxTargetName = 220

var targetNameRegexp = regexp.MustCompile(`^[a-z0-9]([a-z0-9.:-]*[a-z0-9])?$`)

// CheckIQNPrefix validates the controller or node setting at setup. The plugin
// builds the name of a target as <prefix>:<hash>, where the hash is 64
// lower-case hex digits, so the setting decides whether the name meets the
// rule for target names.
func CheckIQNPrefix(setting, prefix string) error {
	if !targetNameRegexp.MatchString(prefix) {
		return status.Errorf(codes.InvalidArgument,
			"%s: %q is refused: the prefix of a target name holds only a-z, 0-9, '.', ':' and '-', and starts and ends with a letter or a digit", setting, prefix)
	}
	if len(prefix)+1+64 > maxTargetName {
		return status.Errorf(codes.InvalidArgument,
			"%s: %q is refused: with ':' and the 64 characters of the hash a target name would have %d characters, and it has at most %d",
			setting, prefix, len(prefix)+1+64, maxTargetName)
	}
	return nil
}

// TargetNameHash is the part of a target's name that the driver takes from a
// volume ID at publish, and the node at unstage: the SHA-256 of the ID in
// lower-case hexadecimal. The target's name is the IQN prefix, ':' and it.
func TargetNameHash(volumeID string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(volumeID)))
}

// TargetName is the whole name of a volume's target: the IQN prefix, ':' and
// TargetNameHash of the volume ID. The node makes it at unstage with its flag
// --iqnprefix, which has to be the controller's iscsi.iqn (question 132).
func TargetName(prefix string, volumeID string) string {
	return prefix + ":" + TargetNameHash(volumeID)
}

// Takes inut string and converts it to JBase64 string
func JBase32FromStr(in string) (out string) {
	out = base32.StdEncoding.EncodeToString([]byte(in))
	out = replacertojbase32.Replace(out)
	return out
}

// Takes JBase64 input and extracts original string
func JBase32ToStr(in string) (out string, err error) {
	out = replacerfromjbase32.Replace(in)
	bout, err := base32.StdEncoding.DecodeString(out)
	return string(bout[:]), err
}

func GetContext(traceId string) context.Context {
	ctxuuid := uuid.Must(uuid.NewRandom()).String()
	ctx := context.Background()
	return context.WithValue(ctx, "traceId", ctxuuid)
}

func InitVars() error {
	PluginProtocol = StorageAccessProtocolType(PluginProtocolCompileString)
	if PluginProtocol == ISCSI {
		PluginName = "iscsi.csi.joviandss.open-e.com"
	} else if PluginProtocol == NFS {
		PluginName = "nfs.csi.joviandss.open-e.com"
	} else {
		return status.Errorf(codes.InvalidArgument, "Unable to identify driver type")
	}
	return nil
}

func init() {
	PluginProtocol = StorageAccessProtocolType(PluginProtocolCompileString)
	if PluginProtocol == ISCSI {
		PluginName = "iscsi.csi.joviandss.open-e.com"
	} else if PluginProtocol == NFS {
		PluginName = "nfs.csi.joviandss.open-e.com"
	}
}
