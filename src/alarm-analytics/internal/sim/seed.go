package sim

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"alarm-analytics/internal/scada"
)

// readDocs reads a MongoDB export: a JSON array or one document per line.
func readDocs(file string) ([]map[string]json.RawMessage, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimSpace(data)
	var docs []map[string]json.RawMessage
	if len(data) > 0 && data[0] == '[' {
		err = json.Unmarshal(data, &docs)
		return docs, err
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var d map[string]json.RawMessage
		if err := json.Unmarshal(line, &d); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		docs = append(docs, d)
	}
	return docs, sc.Err()
}

// number reads a plain or extended JSON number.
func number(raw json.RawMessage) (float64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	if s[0] == '{' {
		var m map[string]string
		if json.Unmarshal(raw, &m) != nil {
			return 0, false
		}
		for k, v := range m {
			if strings.HasPrefix(k, "$number") {
				s = v
			}
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsNaN(f)
}

func text(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func boolean(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "true" }

func count(raw json.RawMessage) int {
	var a []json.RawMessage
	_ = json.Unmarshal(raw, &a)
	return len(a)
}

// limit returns a limit that can be reached, nil otherwise.
func limit(raw json.RawMessage) *float64 {
	v, ok := number(raw)
	if !ok || math.Abs(v) >= math.MaxFloat64 {
		return nil
	}
	return &v
}

func pointOf(d map[string]json.RawMessage) *scada.Point {
	num := func(k string) float64 { v, _ := number(d[k]); return v }
	p := &scada.Point{
		ID: int(num("_id")), Tag: text(d["tag"]), Description: text(d["description"]),
		Group1: text(d["group1"]), Group2: text(d["group2"]), Group3: text(d["group3"]),
		Digital: text(d["type"]) == "digital", Unit: text(d["unit"]),
		Priority: int(num("priority")), AlarmState: int(num("alarmState")), IsEvent: boolean(d["isEvent"]),
		StateOn:    text(d["stateTextTrue"]),
		HasCommand: num("commandOfSupervised") != 0, Forwarded: count(d["protocolDestinations"]) > 0,
		Connection: int(num("protocolSourceConnectionNumber")), Hysteresis: num("hysteresis"),
		InvalidAfter: int(num("invalidDetectTimeout")), Initial: num("valueDefault"),
	}
	if !p.Digital {
		p.Hi = [3]*float64{limit(d["hiLimit"]), limit(d["hihiLimit"]), limit(d["hihihiLimit"])}
		p.Lo = [3]*float64{limit(d["loLimit"]), limit(d["loloLimit"]), limit(d["lololoLimit"])}
	}
	return p
}
