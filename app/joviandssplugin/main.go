package main

import (
	"flag"
	"fmt"
	"os"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
	"github.com/open-e/joviandss-kubernetescsi/pkg/pluginserver"

	"github.com/sirupsen/logrus"
	//"joviandss-kubernetescsi/pkg/joviandss"
)

func init() {
	flag.Set("logtostderr", "true")
}

var (
	address         string
	netType         string
	configPath      string
	logLevel        string
	logPath         string
	startController bool
	startNode       bool
	startIdentity   bool
)

func main() {
	cfg := handleArgs()

	// TODO: check if logging parametrs a properly parse
	var l *logrus.Entry
	if cfg != nil {
		l = initLogging(cfg.LLevel, cfg.LDest)
	} else {
		l = initLogging(logLevel, logPath)
	}
	l.Debugf("Version %s", jcom.Version)

	if err := jcom.InitVars(); err != nil {
		l.Errorf("Unable to start: %s", err)
		os.Exit(1)
	}
	l.Debugf("Version %s", jcom.Version)
	l.Debugf("Driver %s", jcom.PluginProtocol)

	// A setup that fails ends the process: its error is logged here, once,
	// and the status is not 0.
	if err := routine(cfg, l); err != nil {
		l.Errorf("Unable to start: %s", err)
		os.Exit(1)
	}
}

func initLogging(logLevel string, toFile string) *logrus.Entry {
	log := logrus.New()
	formater := logrus.TextFormatter{
		DisableColors: false,
		FullTimestamp: true,
	}
	log.SetFormatter(&formater)

	if len(toFile) > 0 {
		file, err := os.OpenFile(toFile, os.O_CREATE|os.O_WRONLY, 0o640)
		if err == nil {
			log.Out = file
		} else {
			fmt.Fprintf(os.Stderr, "Logging to file error: %s\n", err.Error())
			os.Exit(1)
		}
	} else {
		log.Out = os.Stdout
	}

	lvl, err := logrus.ParseLevel(logLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "LogLevel processing error: %s\n", err.Error())
		os.Exit(1)
	}

	log.SetLevel(lvl)

	l := log.WithFields(logrus.Fields{
		"section": "main",
	})

	return l
}

func handleArgs() *jcom.JovianDSSCfg {
	flag.StringVar(&address, "csi-address", "/var/lib/kubelet/plugins_registry/joviandss-csi-driver/csi.sock", "CSI endpoint socket address")
	flag.StringVar(&netType, "soc-type", "tcp", "CSI endpoint socket type")

	flag.BoolVar(&startController, "controller", false, "Start controller plugin")
	flag.BoolVar(&startNode, "node", false, "Start node plugin")
	flag.BoolVar(&startIdentity, "identity", false, "Start identity plugin")

	flag.StringVar(&jcom.NodeID, "nodeid", "", "Id of the kubernetes node")
	flag.StringVar(&jcom.IqnPrefix, "iqnprefix", jcom.DefaultIqnPrefix, "Prefix of the names of the iSCSI targets: the controller's iscsi.iqn")
	flag.DurationVar(&jcom.DiskReadTimeout, "diskreadtimeout", jcom.DefaultDiskReadTimeout, "How long a stage waits for the read of the first 4 KiB of a volume's disk")
	flag.IntVar(&jcom.UnmountAttempts, "unmountattempts", jcom.DefaultUnmountAttempts, "How many refused unmounts an unstage tries, a second apart")
	flag.StringVar(&configPath, "config", "", "Path to configuration file")
	flag.StringVar(&logLevel, "loglevel", "WARNING", "Log Level, default is Warning")
	flag.StringVar(&logPath, "logpath", "", "Log file location")
	flag.Parse()

	// The controller reads its pool and its appliance from the configuration.
	if startController && len(configPath) == 0 {
		fmt.Fprintln(os.Stderr, "--config: the controller needs the path of its configuration file")
		os.Exit(1)
	}

	if len(configPath) > 0 {
		var cfg jcom.JovianDSSCfg
		if err := jcom.SetupConfig(configPath, &cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Unable to process config: %s", err.Error())
			os.Exit(1)
		}
		return &cfg
	}
	return nil
}

func routine(cfg *jcom.JovianDSSCfg, l *logrus.Entry) error {
	l.Debug("Start app")
	jdss, err := pluginserver.GetPluginServer(cfg, l, &netType, &address, startController, startNode, startIdentity)
	if err != nil {
		return err
	}

	return jdss.Run()
}
