/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import "strconv"

// unitSymbols are the BACnetEngineeringUnits (ASHRAE 135 clause 21) by
// number; "" for no-units and the currencies.
var unitSymbols = [...]string{
	"m²", "ft²", "mA", "A", "Ω", "V", "kV", "MV", "VA", "kVA", "MVA", "var", // 0
	"kvar", "Mvar", "°", "PF", "J", "kJ", "Wh", "kWh", "BTU", "therm", "ton·h", "J/kg", // 12
	"BTU/lb", "cycles/h", "cycles/min", "Hz", "g/kg", "%RH", "mm", "m", "in", "ft", "W/ft²", "W/m²", // 24
	"lm", "lx", "fc", "kg", "lb", "t", "kg/s", "kg/min", "kg/h", "lb/min", "lb/h", "W", // 36
	"kW", "MW", "BTU/h", "hp", "TR", "Pa", "kPa", "bar", "psi", "cmH2O", "inH2O", "mmHg", // 48
	"cmHg", "inHg", "°C", "K", "°F", "°C·d", "°F·d", "years", "months", "weeks", "d", "h", // 60
	"min", "s", "m/s", "km/h", "ft/s", "ft/min", "mph", "ft³", "m³", "imp gal", "L", "gal", // 72
	"ft³/min", "m³/s", "imp gal/min", "L/s", "L/min", "gal/min", "°", "°C/h", "°C/min", "°F/h", "°F/min", "", // 84
	"ppm", "ppb", "%", "%/s", "/min", "/s", "psi/°F", "rad", "rpm", "", "", "", // 96
	"", "", "", "", "", "", "", "in²", "cm²", "BTU/lb", "cm", "lb/s", // 108
	"Δ°F", "ΔK", "kΩ", "MΩ", "mV", "kJ/kg", "MJ", "J/K", "J/kg·K", "kHz", "MHz", "/h", // 120
	"mW", "hPa", "mbar", "m³/h", "L/h", "kWh/m²", "kWh/ft²", "MJ/m²", "MJ/ft²", "W/m²·K", "ft³/s", "%/ft", // 132
	"%/m", "mΩ", "MWh", "kBTU", "MBTU", "kJ/kg", "MJ/kg", "kJ/K", "MJ/K", "N", "g/s", "g/min", // 144
	"t/h", "kBTU/h", "0.01 s", "ms", "N·m", "mm/s", "mm/min", "m/min", "m/h", "m³/min", "m/s²", "A/m", // 156
	"A/m²", "A·m²", "F", "H", "Ω·m", "S", "S/m", "T", "V/K", "V/m", "Wb", "cd", // 168
	"cd/m²", "K/h", "K/min", "J·s", "rad/s", "m²/N", "kg/m³", "N·s", "N/m", "W/m·K", "µS", "ft³/h", // 180
	"gal/h", "km", "µm", "g", "mg", "mL", "mL/s", "dB", "dBmV", "dBV", "mS", "varh", // 192
	"kvarh", "Mvarh", "mmH2O", "‰", "g/g", "kg/kg", "g/kg", "mg/g", "mg/kg", "g/mL", "g/L", "mg/L", // 204
	"µg/L", "g/m³", "mg/m³", "µg/m³", "ng/m³", "g/cm³", "Bq", "kBq", "MBq", "Gy", "mGy", "µGy", // 216
	"Sv", "mSv", "µSv", "µSv/h", "dB(A)", "NTU", "pH", "g/m²", "min/K", // 228
}

// moreUnits are the ones after a gap in the enumeration.
var moreUnits = map[uint32]string{239: "VAh", 240: "kVAh", 241: "MVAh"}

// unitName is the symbol of an engineering unit; a proprietary or unknown one
// gives "unit-<n>".
func unitName(n uint32) string {
	if int(n) < len(unitSymbols) {
		return unitSymbols[n]
	}
	if s, ok := moreUnits[n]; ok {
		return s
	}
	return "unit-" + strconv.FormatUint(uint64(n), 10)
}
