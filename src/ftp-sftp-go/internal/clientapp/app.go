// Package clientapp is the FTP_SFTP driver: files of devices over SFTP, FTPS
// or FTP, run by go-common/jsfiles. It has no tags and no commands.
package clientapp

import (
	"context"
	"crypto/x509"
	"errors"
	"net/textproto"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"
	"github.com/riclolsen/json-scada/src/go-common/jsstats"
)

const (
	DriverName = "FTP_SFTP"
	Version    = "0.1.0"
)

// configPaths are tried when neither the command line nor the environment names
// the config file: from bin/, from the module folder, the Windows install path.
var configPaths = []string{"../conf/json-scada.json", "../../conf/json-scada.json", "c:/json-scada/conf/json-scada.json"}

// start reads the arguments <instance> <logLevel> <configFile>.
func start(argv []string) (cfg jsconfig.Config, instance, level int) {
	args := jsconfig.ParseArgs(argv)
	instance = max(args.InstanceNumber, 1)
	level = jslog.LevelBasic
	if len(argv) > 2 {
		if n, err := strconv.Atoi(strings.TrimSpace(argv[2])); err == nil {
			level = n
		}
	}
	jslog.SetLevel(level)

	path := args.ConfigFilePath
	if path == "" {
		path = strings.TrimSpace(os.Getenv(jsconfig.ConfigFileEnvVar))
	}
	for _, p := range configPaths {
		if path == "" && jsconfig.FileExists(p) {
			path = p
		}
	}
	path = jsconfig.ExpandHome(path)
	jslog.Log(jslog.LevelNoLog, "Config - FTP/SFTP client driver version %s, config file %s", Version, path)
	cfg, err := jsconfig.Load(path)
	if err == nil {
		err = jsconfig.Validate(cfg, path)
	}
	if err != nil {
		jslog.Fatal("Error reading config file. %v", err)
	}
	jslog.Log(jslog.LevelNoLog, "Config - Instance %d, log level %d", instance, level)
	return cfg, instance, level
}

// instanceEnabled creates the driver instance document when missing and tells
// whether it is enabled.
func instanceEnabled(ctx context.Context, db *mongo.Database, node string, instance, level int) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	coll := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName)
	var doc bson.M
	err := coll.FindOne(ctx, jsmodel.InstanceFilter(DriverName, instance)).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		_, err = coll.InsertOne(ctx, bson.M{
			"protocolDriver":               DriverName,
			"protocolDriverInstanceNumber": float64(instance),
			"enabled":                      true,
			"logLevel":                     float64(level),
			"nodeNames":                    bson.A{},
			"activeNodeName":               node,
			"activeNodeKeepAliveTimeTag":   jsmongo.Now(),
		})
		return true, err
	}
	if err != nil {
		return true, err
	}
	return jsmodel.InstanceFromDoc(doc).Enabled, nil
}

// securityEvents turns the failures to connect that matter for security into
// secEvents documents, once every ten minutes per kind.
func securityEvents(w *jssecevents.Writer, origin jssecevents.Origin, cfg Config) func(error, string) {
	throttle := jssecevents.Throttle{Every: 10 * time.Minute}
	return func(err error, address string) {
		e := jssecevents.Event{
			Category: "access", Severity: "warning", Action: "disconnected", Source: "driver",
			Protocol: strings.ToUpper(cfg.Protocol), Role: "client",
			PeerAddress: address, Error: err.Error(),
		}
		var hostKey *HostKeyError
		var cert *x509.UnknownAuthorityError
		var invalid x509.CertificateInvalidError
		var host x509.HostnameError
		var reply *textproto.Error
		switch {
		case errors.As(err, &hostKey) && hostKey.Changed:
			e.Kind, e.Category, e.Severity, e.Value = "sftp.hostkey.changed", "peer", "critical", hostKey.Presented
			e.Previous = cfg.HostKeyFingerprint
		case errors.As(err, &hostKey):
			e.Kind, e.Category, e.Severity, e.Value = "sftp.hostkey.unknown", "peer", "notice", hostKey.Presented
		case errors.As(err, &cert), errors.As(err, &invalid), errors.As(err, &host),
			strings.Contains(err.Error(), "server certificate"):
			e.Kind, e.Category, e.Severity = "tls.certificate.rejected", "tls", "alert"
		case strings.Contains(err.Error(), "unable to authenticate"), errors.As(err, &reply) && reply.Code == 530:
			e.Kind = "auth.failed"
		default:
			return // unreachable or protocol errors
		}
		if ok, _ := throttle.Allow(e.Kind+address, time.Now()); ok {
			e.TimeTag = time.Now()
			w.Emit(origin, e)
		}
	}
}

// Main runs the driver with the full os.Args; it returns the process exit code.
func Main(argv []string) int {
	cfg, instance, level := start(argv)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer jslog.Flush()

	cli, db, err := jsmongo.ConnectAndWait(ctx, cfg)
	if err != nil {
		return 0
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()

	enabled, err := instanceEnabled(ctx, db, cfg.NodeName, instance, level)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Redundancy - Error: %v", err)
	}
	if !enabled {
		jslog.Log(jslog.LevelNoLog, "Instance %d of %s is disabled. Exiting.", instance, DriverName)
		return 0
	}

	connColl := db.Collection(jsmongo.ProtocolConnectionsCollectionName)
	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	docs, err := jsmongo.FindAll(fctx, connColl, bson.M{
		"protocolDriver": DriverName, "protocolDriverInstanceNumber": instance, "enabled": true,
	})
	cancel()
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Error reading connections: %v", err)
		return -1
	}

	secWriter := jssecevents.NewWriter(0)
	wctx, stopWriter := context.WithCancel(context.Background())
	defer stopWriter()
	go secWriter.Run(wctx, cfg)

	ctl := &jsredundancy.Controller{
		Config:                cfg,
		DriverName:            DriverName,
		InstanceNumber:        instance,
		MissingInstanceActive: true,
	}
	manager := &jsfiles.Manager{
		DB: db, Driver: DriverName, Instance: instance, Node: cfg.NodeName, Active: ctl.Active,
	}
	var sessions []*Session
	for _, d := range docs {
		c := ParseConfig(d)
		if !c.Files.Enabled {
			jslog.Log(jslog.LevelNoLog, "%s - File transfer is not enabled, nothing to do", c.Name)
			continue
		}
		origin := jssecevents.Origin{
			ProtocolDriver: DriverName, ProtocolDriverInstanceNumber: instance, NodeName: cfg.NodeName,
			ProtocolConnectionNumber: c.Number, ConnectionName: c.Name,
		}
		s := &Session{Cfg: c, Report: securityEvents(secWriter, origin, c)}
		sessions = append(sessions, s)
		manager.Add(&jsfiles.Connection{
			Number: c.Number, Name: c.Name, Settings: c.Files,
			// the session connects when an operation needs it
			Open: func(context.Context) (jsfiles.Remote, func(), error) { return s, func() {}, nil },
		})
		jslog.Log(jslog.LevelNoLog, "Loaded connection %d %q, %s", c.Number, c.Name, c.Protocol)
		if c.Protocol == ProtoFTP {
			jslog.Log(jslog.LevelNoLog, "%s - Plain FTP: the password is sent unencrypted", c.Name)
		}
		if c.LegacyAlgorithms {
			jslog.Log(jslog.LevelNoLog, "%s - Weak legacy algorithms are allowed", c.Name)
		}
	}
	if len(sessions) == 0 {
		jslog.Log(jslog.LevelNoLog, "No enabled connections found for driver %s instance %d. Exiting.", DriverName, instance)
		return 0
	}

	statsWriter := jsstats.Writer{NodeName: cfg.NodeName, Timeout: 10 * time.Second}
	ctl.OnTick = func(db *mongo.Database) {
		entries := make([]jsstats.Entry, 0, len(sessions))
		for _, s := range sessions {
			e := jsstats.Entry{ConnectionNumber: s.Cfg.Number, Label: s.Cfg.Name, Stats: bson.M{}}
			if contacted, ok, lastError := s.Status(); contacted {
				e.IsConnected = jsstats.Bool(ok)
				e.Stats["lastError"] = lastError
			}
			entries = append(entries, e)
		}
		statsWriter.Write(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), entries)
	}
	go ctl.Run(ctx)
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if on, err := instanceEnabled(ctx, db, cfg.NodeName, instance, level); err == nil && !on {
					jslog.Log(jslog.LevelNoLog, "Instance disabled. Exiting.")
					stop()
					return
				}
			}
		}
	}()

	manager.Run(ctx)
	<-ctx.Done()
	jslog.Log(jslog.LevelNoLog, "Driver - shutting down...")
	for _, s := range sessions {
		s.Close()
	}
	stopWriter()
	select {
	case <-secWriter.Done():
	case <-time.After(3 * time.Second):
	}
	return 0
}
