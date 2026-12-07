/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package drv is the start-up scaffolding of the IEC61131 driver: command
// line and environment, the config file, the driver instance document and
// permissive (JavaScript-like) reads of configuration documents.
package drv

import (
	"context"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Driver identity.
const (
	DriverName = "IEC61131"
	EnvPrefix  = "JS_IEC61131_"
	Version    = "0.1.0"
	Msg        = "{json:scada} IEC 61131-3 runtime driver"
)

// Setup is the outcome of start-up.
type Setup struct {
	Config     jsconfig.Config
	ConfigPath string
	Instance   int
	LogLevel   int
}

// configCandidates are tried, in order, when neither the command line nor
// the environment names the config file.
var configCandidates = []string{
	"../conf/json-scada.json",
	"../../conf/json-scada.json",
	"c:/json-scada/conf/json-scada.json",
}

func getenv(k string) string { return strings.TrimSpace(os.Getenv(EnvPrefix + k)) }

// ConfigPath resolves the config file: the explicit path, then
// JS_IEC61131_CONFIG_FILE, JS_CONFIG_FILE and the default locations.
func ConfigPath(explicit string) string {
	path := ""
	switch {
	case strings.TrimSpace(explicit) != "":
		path = strings.TrimSpace(explicit)
	case getenv("CONFIG_FILE") != "":
		path = getenv("CONFIG_FILE")
	case strings.TrimSpace(os.Getenv(jsconfig.ConfigFileEnvVar)) != "":
		path = strings.TrimSpace(os.Getenv(jsconfig.ConfigFileEnvVar))
	default:
		path = configCandidates[0]
		for _, c := range configCandidates {
			if jsconfig.FileExists(c) {
				path = c
				break
			}
		}
	}
	return jsconfig.ExpandHome(path)
}

// LoadConfig reads and validates the config file at path.
func LoadConfig(path string) (jsconfig.Config, error) {
	cfg, err := jsconfig.Load(path)
	if err != nil {
		return cfg, err
	}
	return cfg, jsconfig.Validate(cfg, path)
}

// Start parses `<instance> <logLevel> <configFile>` (each also settable as
// JS_IEC61131_INSTANCE, JS_IEC61131_LOGLEVEL, JS_IEC61131_CONFIG_FILE),
// loads the config file and logs the banner. A missing or invalid config
// file is fatal.
func Start(args []string) Setup {
	level := jslog.LevelBasic
	if v := getenv("LOGLEVEL"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			level = n
		}
	}
	if len(args) > 1 {
		if n, err := strconv.Atoi(strings.TrimSpace(args[1])); err == nil {
			level = n
		}
	}
	jslog.SetLevel(level)

	instance := 0
	if len(args) > 0 {
		instance, _ = strconv.Atoi(strings.TrimSpace(args[0]))
	}
	if instance == 0 {
		instance, _ = strconv.Atoi(getenv("INSTANCE"))
	}
	if instance == 0 {
		instance = 1
	}
	explicit := ""
	if len(args) > 2 {
		explicit = args[2]
	}
	path := ConfigPath(explicit)
	jslog.Log(jslog.LevelNoLog, "Config - Config File: %s", path)
	if !jsconfig.FileExists(path) {
		jslog.Fatal("Config - Error: config file not found!")
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		jslog.Fatal("Error reading config file. %v", err)
	}
	jslog.Log(jslog.LevelNoLog, "Config - %s Version %s", Msg, Version)
	jslog.Log(jslog.LevelNoLog, "Config - Instance: %d", instance)
	jslog.Log(jslog.LevelNoLog, "Config - Log level: %d", level)
	return Setup{Config: cfg, ConfigPath: path, Instance: instance, LogLevel: level}
}

// EnsureInstance creates the protocolDriverInstances document when it does
// not exist, with this node as the active one.
func EnsureInstance(ctx context.Context, db *mongo.Database, s Setup) error {
	coll := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName)
	fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	n, err := coll.CountDocuments(fctx, jsmodel.InstanceFilter(DriverName, s.Instance))
	if err != nil || n > 0 {
		return err
	}
	jslog.Log(jslog.LevelNoLog, "Redundancy - Instance config not found, creating one...")
	_, err = coll.InsertOne(fctx, bson.M{
		"protocolDriver":                   DriverName,
		"protocolDriverInstanceNumber":     float64(s.Instance),
		"enabled":                          true,
		"logLevel":                         float64(s.LogLevel),
		"nodeNames":                        bson.A{},
		"activeNodeName":                   s.Config.NodeName,
		"activeNodeKeepAliveTimeTag":       jsmongo.Now(),
		"keepProtocolRunningWhileInactive": false,
	})
	return err
}

// InstanceDisabled reports whether the instance document says enabled: false.
func InstanceDisabled(ctx context.Context, db *mongo.Database, instance int) bool {
	fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var doc bson.M
	if err := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName).
		FindOne(fctx, jsmodel.InstanceFilter(DriverName, instance)).Decode(&doc); err != nil {
		return false
	}
	return !jsmodel.InstanceFromDoc(doc).Enabled
}

// InstanceCheckPeriod is how often the instance document is re-read.
var InstanceCheckPeriod = 30 * time.Second

// WatchInstanceEnabled calls stop when the instance becomes disabled.
func WatchInstanceEnabled(ctx context.Context, db *mongo.Database, instance int, stop func()) {
	t := time.NewTicker(InstanceCheckPeriod)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if InstanceDisabled(ctx, db, instance) {
				jslog.Log(jslog.LevelNoLog, "Instance %d of %s is disabled. Exiting.", instance, DriverName)
				stop()
				return
			}
		}
	}
}

// Num reads a number the way JavaScript would: missing, null, "" and
// non-finite values give def; numeric strings are parsed.
func Num(doc bson.M, key string, def float64) float64 {
	v, ok := doc[key]
	if !ok || v == nil {
		return def
	}
	var f float64
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return def
		}
		p, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return def
		}
		f = p
	case bool:
		if t {
			return 1
		}
		return 0
	default:
		f = jsmongo.ToFloat(v, math.NaN())
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}

// Str reads a string; missing or null gives def, numbers are formatted.
func Str(doc bson.M, key string, def string) string {
	v, ok := doc[key]
	if !ok || v == nil {
		return def
	}
	if s, ok := v.(string); ok {
		return s
	}
	if f := jsmongo.ToFloat(v, math.NaN()); !math.IsNaN(f) {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return def
}

// Bool reads a boolean; missing or null gives def, other values are truthy.
func Bool(doc bson.M, key string, def bool) bool {
	v, ok := doc[key]
	if !ok || v == nil {
		return def
	}
	return jsmongo.ToBool(v)
}
