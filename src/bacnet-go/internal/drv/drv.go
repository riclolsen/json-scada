/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package drv is the start-up scaffolding of the driver: command line and
// environment handling, the config file, the log adapter, the driver instance
// document and the permissive BSON conversions of the config reader. It
// follows modbus-go's internal/drv.
package drv

import (
	"context"
	"fmt"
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

// AppDefs identify a driver.
type AppDefs struct {
	Name      string // protocolDriver
	EnvPrefix string // JS_BACNET_
	Version   string
	Msg       string
}

// Setup is the outcome of start-up.
type Setup struct {
	Config     jsconfig.Config
	ConfigPath string
	Instance   int
	LogLevel   int
}

// configCandidates are tried, in order, when neither the command line nor the
// environment names the config file: ../conf from bin/ (where the services
// run the binaries), ../../conf from src/bacnet-go, and the Windows install path.
var configCandidates = []string{
	"../conf/json-scada.json",
	"../../conf/json-scada.json",
	"c:/json-scada/conf/json-scada.json",
}

// Start parses `<instance> <logLevel> <configFile>` (each also settable as
// <EnvPrefix>INSTANCE, <EnvPrefix>LOGLEVEL, <EnvPrefix>CONFIG_FILE, and
// JS_CONFIG_FILE for the file), loads the config file and logs the banner.
// A missing or invalid config file is fatal.
func Start(app AppDefs, argv []string) Setup {
	args := argv[1:]
	getenv := func(k string) string { return strings.TrimSpace(os.Getenv(app.EnvPrefix + k)) }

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

	path := ""
	switch {
	case len(args) > 2 && strings.TrimSpace(args[2]) != "":
		path = strings.TrimSpace(args[2])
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
	path = jsconfig.ExpandHome(path)
	jslog.Log(jslog.LevelNoLog, "Config - Config File: %s", path)
	if !jsconfig.FileExists(path) {
		jslog.Fatal("Config - Error: config file not found!")
	}
	cfg, err := jsconfig.Load(path)
	if err != nil {
		jslog.Fatal("Error reading config file. %v", err)
	}
	if err := jsconfig.Validate(cfg, path); err != nil {
		jslog.Fatal("Error reading config file. %v", err)
	}
	jslog.Log(jslog.LevelNoLog, "Config - %s Version %s", app.Msg, app.Version)
	jslog.Log(jslog.LevelNoLog, "Config - Instance: %d", instance)
	jslog.Log(jslog.LevelNoLog, "Config - Log level: %d", level)
	return Setup{Config: cfg, ConfigPath: path, Instance: instance, LogLevel: level}
}

// EnsureInstance creates the protocolDriverInstances document when it does
// not exist, with this node as the active one on first start. It reports whether a document was created.
func EnsureInstance(ctx context.Context, db *mongo.Database, app AppDefs, s Setup) (bool, error) {
	coll := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName)
	fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	n, err := coll.CountDocuments(fctx, jsmodel.InstanceFilter(app.Name, s.Instance))
	if err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	jslog.Log(jslog.LevelNoLog, "Redundancy - Instance config not found, creating one...")
	_, err = coll.InsertOne(fctx, bson.M{
		"protocolDriver":               app.Name,
		"protocolDriverInstanceNumber": float64(s.Instance),
		"enabled":                      true,
		"logLevel":                     float64(s.LogLevel),
		"nodeNames":                    bson.A{},
		"activeNodeName":               s.Config.NodeName,
		"activeNodeKeepAliveTimeTag":   jsmongo.Now(),
	})
	return err == nil, err
}

// KeepRunning reads keepProtocolRunningWhileInactive from the instance document.
func KeepRunning(ctx context.Context, db *mongo.Database, app AppDefs, instance int, node string, conns []bson.M) bool {
	fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var doc bson.M
	if err := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName).
		FindOne(fctx, jsmodel.InstanceFilter(app.Name, instance)).Decode(&doc); err != nil {
		jslog.Log(jslog.LevelNoLog, "Redundancy - Instance config not read: %v", err)
	}
	keep, ignored := keepRunning(doc, node, conns)
	for _, name := range ignored {
		jslog.Log(jslog.LevelNoLog, "%s: keepProtocolRunningWhileInactive of the connection is ignored, set it in the protocolDriverInstances document", name)
	}
	return keep
}

// keepRunning is the setting of the instance for a node that may run it, and the names of the connections
// that ask for it while the instance does not: it is not a connection key.
func keepRunning(inst bson.M, node string, conns []bson.M) (keep bool, ignored []string) {
	i := jsmodel.InstanceFromDoc(inst)
	keep = i.KeepProtocolRunningWhileInactive
	for _, c := range conns {
		if !keep && jsmongo.GetBool(c, "keepProtocolRunningWhileInactive", false) {
			ignored = append(ignored, jsmongo.GetString(c, "name", ""))
		}
	}
	return keep && jsmodel.NodeAllowed(i, node), ignored
}

// InstanceDisabled reports whether the instance document says enabled: false.
func InstanceDisabled(ctx context.Context, db *mongo.Database, app AppDefs, instance int) bool {
	fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var doc bson.M
	if err := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName).
		FindOne(fctx, jsmodel.InstanceFilter(app.Name, instance)).Decode(&doc); err != nil {
		return false
	}
	return !jsmodel.InstanceFromDoc(doc).Enabled
}

// ConnLogger prefixes every line with a connection name and maps the three
// severities to log levels 3 (debug), 2 (info) and 1 (error).
type ConnLogger struct{ Prefix string }

// Debug logs at level 3.
func (l ConnLogger) Debug(msg string) { jslog.Log(jslog.LevelDebug, "%s: %s", l.Prefix, msg) }

// Info logs at level 2.
func (l ConnLogger) Info(msg string) { jslog.Log(jslog.LevelDetailed, "%s: %s", l.Prefix, msg) }

// Error logs at level 1.
func (l ConnLogger) Error(msg string) { jslog.Log(jslog.LevelBasic, "%s: %s", l.Prefix, msg) }

// DebugEnabled is true at log level 3, so callers can skip building traces.
func (l ConnLogger) DebugEnabled() bool { return jslog.Level() >= jslog.LevelDebug }

// Conversions of the config reader: a missing, null, empty or wrong-typed
// value takes the default.

// Num is a finite number, or def for null, missing, "" and non-numbers.
func Num(doc bson.M, key string, def float64) float64 {
	v, ok := doc[key]
	if !ok || v == nil {
		return def
	}
	if s, ok := v.(string); ok && s == "" {
		return def
	}
	f := jsmongo.ToFloat(v, def)
	if f != f || f > 1.7e308 || f < -1.7e308 {
		return def
	}
	return f
}

// Str is a non-empty string, or def.
func Str(doc bson.M, key string, def string) string {
	if s, ok := doc[key].(string); ok && s != "" {
		return s
	}
	return def
}

// Bool is a boolean, or def for anything that is not one.
func Bool(doc bson.M, key string, def bool) bool {
	if b, ok := doc[key].(bool); ok {
		return b
	}
	return def
}

// StrArr is an array rendered as strings, empty when not an array.
func StrArr(doc bson.M, key string) []string {
	var out []string
	switch a := doc[key].(type) {
	case bson.A:
		for _, x := range a {
			out = append(out, AnyString(x))
		}
	case []any:
		for _, x := range a {
			out = append(out, AnyString(x))
		}
	case []string:
		out = append(out, a...)
	}
	return out
}

// AnyString is JavaScript's String(x) for the BSON values a document holds.
func AnyString(x any) string {
	switch v := x.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64, float32, int, int32, int64:
		return JSNumberString(jsmongo.ToFloat(v, 0))
	}
	return fmt.Sprint(x)
}

// InstanceCheckPeriod is how often WatchInstanceEnabled re-reads the instance.
var InstanceCheckPeriod = 30 * time.Second

// WatchInstanceEnabled calls stop when the instance document becomes
// enabled: false.
func WatchInstanceEnabled(ctx context.Context, db *mongo.Database, app AppDefs, instance int, stop func()) {
	t := time.NewTicker(InstanceCheckPeriod)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if InstanceDisabled(ctx, db, app, instance) {
				jslog.Log(jslog.LevelNoLog, "Instance %d of %s is disabled. Exiting.", instance, app.Name)
				stop()
				return
			}
		}
	}
}

// ToNum is a finite number: null, missing and "" give def, as do values
// that are not finite numbers.
func ToNum(v any, present bool, def float64) float64 {
	if !present || v == nil {
		return def
	}
	if s, ok := v.(string); ok && s == "" {
		return def
	}
	f := JSNumber(v, true)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}

// JSNumber is JavaScript's Number(v) of a BSON value; a missing field is
// undefined, which is NaN.
func JSNumber(v any, present bool) float64 {
	if !present {
		return math.NaN()
	}
	switch x := v.(type) {
	case nil:
		return 0
	case string:
		return JSNumberFromString(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case float64:
		return x
	case float32:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case int:
		return float64(x)
	}
	return math.NaN()
}

// JSNumberString renders a float64 exactly as JavaScript's String(number)
// does ("12.5", "1e+21", "1.5e-7", "NaN").
func JSNumberString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0" // also -0
	}
	a := math.Abs(f)
	if a >= 1e-6 && a < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	s := strconv.FormatFloat(f, 'e', -1, 64) // e.g. 1.5e-07, 1e+21
	mant, exp, _ := strings.Cut(s, "e")
	sign := exp[0]
	digits := strings.TrimLeft(exp[1:], "0")
	if digits == "" {
		digits = "0"
	}
	return mant + "e" + string(sign) + digits
}

// JSNumberFromString is JavaScript's Number(string) for the forms that matter
// here: decimal, exponent and hex literals, surrounding whitespace, "" as 0,
// anything else NaN.
func JSNumberFromString(s string) float64 {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0
	}
	switch t {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	lower := strings.ToLower(t)
	if strings.HasPrefix(lower, "0x") || strings.HasPrefix(lower, "0b") || strings.HasPrefix(lower, "0o") {
		if n, err := strconv.ParseUint(lower[2:], map[byte]int{'x': 16, 'b': 2, 'o': 8}[lower[1]], 64); err == nil {
			return float64(n)
		}
		return math.NaN()
	}
	if strings.ContainsAny(lower, "xpn_") || strings.Contains(lower, "inf") {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return f
		}
		return math.NaN()
	}
	return f
}
