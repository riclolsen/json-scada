/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package app

import (
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"iec61131-go/internal/drv"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Project sources.
const (
	SourceMongoDB = "mongodb"
	SourceFile    = "file"
)

// Run modes.
const (
	ModeRun  = "run"
	ModeStop = "stop"
)

// Config is one normalized IEC61131 protocolConnections document. Every key
// read here is documented in the driver README (TestReadmeDocumentsEveryConfigKey).
type Config struct {
	Number                   int
	Name                     string
	Enabled                  bool
	CommandsEnabled          bool
	ProjectName              string
	ProjectSource            string
	ProjectDir               string
	RunMode                  string
	ScanPeriodMs             float64
	InputReadTimeoutMs       float64
	InputMaxAgeMs            float64
	InvalidateOutputsOnFault bool
	OutputMinIntervalMs      float64
	AutoCreateTags           bool
	AllowPlcCommands         bool
}

// ConfigKeys are the driver-specific protocolConnections keys.
var ConfigKeys = []string{
	"projectName", "projectSource", "projectDir", "runMode", "scanPeriodMs",
	"inputReadTimeoutMs", "inputMaxAgeMs", "invalidateOutputsOnFault",
	"outputMinIntervalMs", "autoCreateTags", "allowPlcCommands",
}

// Normalize reads a connection document with the driver's defaults.
// confDir is the directory of json-scada.json (file projects default to
// <confDir>/iec61131/<projectName>).
func Normalize(doc bson.M, confDir string) Config {
	c := Config{
		Number:                   int(drv.Num(doc, "protocolConnectionNumber", 0)),
		Enabled:                  drv.Bool(doc, "enabled", true),
		CommandsEnabled:          drv.Bool(doc, "commandsEnabled", true),
		ProjectName:              strings.TrimSpace(drv.Str(doc, "projectName", "")),
		ProjectSource:            strings.ToLower(strings.TrimSpace(drv.Str(doc, "projectSource", SourceMongoDB))),
		ProjectDir:               strings.TrimSpace(drv.Str(doc, "projectDir", "")),
		RunMode:                  strings.ToLower(strings.TrimSpace(drv.Str(doc, "runMode", ModeRun))),
		ScanPeriodMs:             drv.Num(doc, "scanPeriodMs", 0),
		InputReadTimeoutMs:       drv.Num(doc, "inputReadTimeoutMs", 0),
		InputMaxAgeMs:            drv.Num(doc, "inputMaxAgeMs", 0),
		InvalidateOutputsOnFault: drv.Bool(doc, "invalidateOutputsOnFault", true),
		OutputMinIntervalMs:      drv.Num(doc, "outputMinIntervalMs", 0),
		AutoCreateTags:           drv.Bool(doc, "autoCreateTags", true),
		AllowPlcCommands:         drv.Bool(doc, "allowPlcCommands", false),
	}
	c.Name = strings.TrimSpace(drv.Str(doc, "name", "IEC61131-"+strconv.Itoa(c.Number)))
	if c.ProjectSource != SourceFile {
		c.ProjectSource = SourceMongoDB
	}
	if c.RunMode != ModeStop {
		c.RunMode = ModeRun
	}
	if c.ScanPeriodMs < 0 || math.IsNaN(c.ScanPeriodMs) {
		c.ScanPeriodMs = 0
	}
	if c.ProjectSource == SourceFile && c.ProjectDir == "" && c.ProjectName != "" {
		c.ProjectDir = filepath.Join(confDir, "iec61131", c.ProjectName)
	}
	if c.ProjectDir != "" && !filepath.IsAbs(c.ProjectDir) && confDir != "" {
		c.ProjectDir = filepath.Join(confDir, c.ProjectDir)
	}
	return c
}

// ScanPeriod is the main task period override (0: the project's).
func (c Config) ScanPeriod() time.Duration {
	return time.Duration(c.ScanPeriodMs * float64(time.Millisecond))
}

// ReadTimeout is the deadline of the per-scan input read.
func (c Config) ReadTimeout(scan time.Duration) time.Duration {
	if c.InputReadTimeoutMs > 0 {
		return time.Duration(c.InputReadTimeoutMs * float64(time.Millisecond))
	}
	t := time.Duration(float64(scan) * 0.8)
	return min(max(t, 50*time.Millisecond), 2*time.Second)
}

// buildKey changes when a connection setting needs a new runtime.
func (c Config) buildKey() string {
	return strconv.FormatFloat(c.ScanPeriodMs, 'g', -1, 64) + "|" + c.ProjectName + "|" + c.ProjectSource + "|" + c.ProjectDir +
		"|" + strconv.FormatFloat(c.InputReadTimeoutMs, 'g', -1, 64) + "|" + strconv.FormatFloat(c.InputMaxAgeMs, 'g', -1, 64) +
		"|" + strconv.FormatFloat(c.OutputMinIntervalMs, 'g', -1, 64)
}
