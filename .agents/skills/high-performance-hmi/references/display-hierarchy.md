# Display hierarchy and navigation

ISA-101 organizes displays in levels of increasing detail. Plan the set before drawing; every display has one level and one purpose.

## Levels

| Level | Purpose | Content | Typical count |
|---|---|---|---|
| 1 Overview | Whole area of responsibility at a glance; spot where attention is needed | Key performance indicators as analog indicators with targets, unit status blocks, alarm counts per unit, a few trends | 1 per operator console |
| 2 Unit control | Main operating display: run a process unit or substation bay group | Simplified flow of the unit, all key controls and analogs with normal ranges, alarm indicators, embedded trends, navigation to Level 3 | 1 per unit (most work happens here) |
| 3 Equipment detail | One piece of equipment or a subsystem | Every point of the equipment, interlock and permissive states, faceplates, detailed trends | As needed |
| 4 Diagnostic | Troubleshooting and support, rarely used in operation | Sequence logic, I/O status, communication health (`_System.Conn.*` tags), help text | As needed |

Level 2 is the priority: design it first and make it complete enough that operators rarely need Level 3 for normal work.

## Navigation

- Header on every display (top 60 px of 1920×1080): display title and level at left, navigation buttons in the middle, alarm summary at right. For the summary, give the display a `#set_filter` binding naming its `group1` (station): the Display Viewer then shows that group's current alarms in a compact box at its top-right corner (see [widgets](widgets.md)). Keep the top-right 380 px of the header free of controls.
- Navigation buttons are `open` screen links: `{"attr":"open","istag":0,"src":"<display name without .svg>","type":"_self","width":0,"height":0,"x":0,"y":0}`. Hovering a screen link previews the target display.
- Always provide: up one level, the Level 1 overview, sibling units, the alarm list. Keep button positions identical on every display.
- Within a display, clicking an equipment symbol can open its Level 3 display (an `open` link on a transparent hit rect over the symbol); point details stay on the automatic Point Info dialog.
- At most three clicks from the overview to any equipment detail.
- Register displays in `svg/screen_list.js` (installation file) in hierarchy order so the Display Viewer list and its `,` `.` keys follow the hierarchy; number Level 1–2 displays first.

## Layout

- Canvas 1920×1080, `viewBox="0 0 1920 1080"`; the viewer scales to fit. Keep a 20 px margin.
- Process flow left to right, gravity top to bottom (feeds top-left, products bottom-right).
- Group by function in panels; align on a grid (multiples of 10 px); leave at least 30% empty space on Level 1–2.
- Put each analog indicator and alarm indicator next to the equipment it belongs to; put the value under or right of the indicator.
- Embedded alarm list on Level 1–2 when the area has no dedicated alarm screen: a `<rect>` with `{"attr":"set","tag":"#foreign_object","src":"/#/alarms-viewer?embed=1","prompt":"","align":"Right","type":"Data"}`.

## Naming

- File names: `<area>_l<level>_<name>.svg`, lowercase, e.g. `tankfarm_l2_storage.svg`; navigation `src` values use the name without `.svg`.
- Display `<title>` element and the header title text match the screen list title.
