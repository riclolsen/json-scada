# Review checklist

Use it to check a new display or to audit and convert an existing one. Score each item pass / fail / not applicable; report the failures with element ids and the fix.

## Core (every display)

- [ ] Background `#DCDCDC` (or the site gray); no gradients, 3D, shadows, photos or flow animation.
- [ ] Saturated colors appear only in alarm indicators and bad-data marking.
- [ ] Running/stopped and open/closed shown by fill and text, never by red/green.
- [ ] Every important analog has a scale with the normal band and alarm limits taken from the point limits, plus value and unit.
- [ ] Every alarmable point shown has a priority indicator with color, shape and number; hidden when normal.
- [ ] Values with bad quality turn magenta; frozen analogs are marked.
- [ ] Header with title, level, navigation and alarm summary; positions identical to sibling displays.
- [ ] Text at least 13 px (values 14 px), sans-serif, right-aligned values, units shown.
- [ ] `save_display` with `dryRun: true` (or `get_display`) reports no invalid labels and no missing tags.

## Hierarchy and set (multi-display work)

- [ ] Each display has one level and purpose; Level 2 exists for every unit.
- [ ] Overview reachable from every display in one click; any equipment within three clicks.
- [ ] Screen list ordered by hierarchy; file names follow `<area>_l<level>_<name>`.

## Converting a legacy display

1. Inventory its bindings with `get_display` (tags, animations, positions).
2. Classify each element: keep (needed for decisions), move to Level 3/4, or drop (decoration, duplicate values, unused tags).
3. Redraw on the template: gray palette, simplified symbols, process order, panels.
4. Replace color-coded states with fill/text states; replace numeric-only analogs with indicators using the point limits; add priority indicators.
5. Keep the original file until the operators accept the new one; save the new display under a new name, then switch the screen list.
6. List any point whose limits or priority are missing or look wrong (e.g. a normal band wider than the alarm limits) for the engineer to fix in the tag configuration.

## Severity for audit reports

- **High:** alarm shown by color alone, red/green state coding, missing bad-quality indication, unreadable text.
- **Medium:** analog without range context, missing navigation, colorful decoration, inconsistent header.
- **Low:** alignment, spacing, number precision, naming.
