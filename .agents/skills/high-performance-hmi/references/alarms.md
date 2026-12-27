# Alarm presentation

Alarm presentation follows ISA-101 with ISA-18.2 alarm management: few priorities, redundant coding, blinking only for unacknowledged alarms.

## Priority mapping

JSON-SCADA `priority` runs from 0 (highest) to 9 (lowest). Map it to at most four HMI priorities; use the site mapping when one exists, else:

| JSON-SCADA priority | HMI priority | Color | Shape | Text |
|---|---|---|---|---|
| 0 | 1 Critical | `#E00000` | Square | `1`, white |
| 1 | 2 High | `#FF8C00` | Diamond | `2`, black |
| 2–3 | 3 Medium | `#F5D000` | Upward triangle | `3`, black |
| 4–9 | 4 Low / advisory | `#9370DB` | Circle | `4`, white |

Read each point's `priority` with `get_point` and draw the matching indicator. If the priority later changes, the indicator shape must be updated in the display.

## Indicator behavior

| Point condition | Indicator |
|---|---|
| Normal | Hidden |
| Alarm active, unacknowledged | Visible, blinking (automatic) |
| Alarm active, acknowledged | Visible, steady |
| Returned to normal, unacknowledged | Visible, blinking until acknowledged |
| Bad quality | Value magenta; indicator follows the last alarm state |
| Alarms disabled / shelved | Gray badge on display load and point access (automatic); indicator hidden |
| Value substituted | Yellow hand badge while substituted (automatic); alarm limits are not evaluated |

The indicator is a small group (16×16 px) next to the value. Bind visibility on the shape and on its number text with the same color list.

- Analog point: `{"attr":"color","tag":"%n","list":[{"data":"-1e30","param":"attrib: visibility=hidden","tag":"%n"},{"data":"n","param":"attrib: visibility=visible","tag":"%n"},{"data":"a","param":"attrib: visibility=visible","tag":"%n"}]}`. The first entry always matches (any value at or above -1e30) and hides it; `n` (outside limits) and `a` (unacknowledged) show it.
- Digital point that alarms when on (`alarmState` 1): `[{"data":"1","param":"attrib: visibility=hidden"},{"data":"2","param":"attrib: visibility=visible"},{"data":"a","param":"attrib: visibility=visible"}]` (each entry with `"tag":"%n"`).
- Digital point that alarms when off (`alarmState` 0): `[{"data":"1","param":"attrib: visibility=visible"},{"data":"2","param":"attrib: visibility=hidden"},{"data":"a","param":"attrib: visibility=visible"}]`.
- `alarmState` 2 (both states) or 3 (transitions): show only on `a`: `[{"data":"1","param":"attrib: visibility=hidden"},{"data":"a","param":"attrib: visibility=visible"}]`.

The Display Viewer blinks every element bound to a point with an unacknowledged alarm, including its value text and state graphic. That matches the "blink until acknowledged" rule; do not add other animation.

## Where alarms show

- Indicator next to the affected value or equipment on Level 2–3.
- Alarm counts or the highest active priority per unit on Level 1 and in the header summary.
- The embedded alarm list (`#foreign_object` with `/#/alarms-viewer?embed=1`) or the AdminUI Alarms Viewer for acknowledgement; operators acknowledge in the list, in Point Info, or with Shift+click on a point.
- The audible beep follows the alarm beep settings; F9 silences it in the viewers.

## Do not

- Color process lines, vessels or text red for alarms; use the indicator.
- Blink anything that is not an unacknowledged alarm.
- Show more than four priorities, or use alarm colors for non-alarm information.
