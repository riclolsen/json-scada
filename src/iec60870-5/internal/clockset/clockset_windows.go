/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clockset

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procSetSystemTime = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetSystemTime")

// enableTimePrivilege enables SeSystemtimePrivilege in the process token.
// The services run as LocalSystem, which holds it disabled; a normal user
// does not hold it, and SetSystemTime then fails with "a required privilege
// is not held by the client".
func enableTimePrivilege() error {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeSystemtimePrivilege"), &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil)
}

func setSystem(u time.Time) error {
	if err := enableTimePrivilege(); err != nil {
		return fmt.Errorf("enabling SeSystemtimePrivilege: %w", err)
	}
	st := windows.Systemtime{
		Year: uint16(u.Year()), Month: uint16(u.Month()), DayOfWeek: uint16(u.Weekday()), Day: uint16(u.Day()),
		Hour: uint16(u.Hour()), Minute: uint16(u.Minute()), Second: uint16(u.Second()),
		Milliseconds: uint16(u.Nanosecond() / int(time.Millisecond)),
	}
	if r, _, err := procSetSystemTime.Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		return fmt.Errorf("SetSystemTime: %w", err)
	}
	return nil
}

func otherSource() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\W32Time`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	start, _, _ := k.GetIntegerValue("Start")
	k.Close()
	if start == 4 { // disabled
		return ""
	}
	p, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\W32Time\Parameters`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer p.Close()
	typ, _, _ := p.GetStringValue("Type")
	if typ == "" || typ == "NoSync" {
		return ""
	}
	srv, _, _ := p.GetStringValue("NtpServer")
	return fmt.Sprintf("Windows time service (Type %s, NtpServer %q)", typ, srv)
}
