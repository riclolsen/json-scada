# Color and text standard

A site style guide may override any value here; keep the roles. Use explicit hex colors in new displays, not the legacy `-cor-NN` palette (it follows the old colorful OSHMI scheme).

## Palette

| Role | Hex | Use |
|---|---|---|
| Display background | `#DCDCDC` | Full-canvas rect, first element |
| Panel / grouping area | `#E8E8E8` | Faint rounded rects grouping related data; no border or `#C8C8C8` |
| Header bar | `#C8C8C8` | Title, navigation and alarm summary strip |
| Equipment outline | `#505050` | Vessels, pumps, valves, breakers (stroke 2 px) |
| Equipment fill, de-energized / stopped | `#DCDCDC` or none | Hollow look |
| Equipment fill, running / energized / closed | `#505050` | Solid look |
| Transitional state (opening, starting) | `#A0A0A0` | Half-tone fill |
| Process line, main | `#8C8C8C` | 3 px; secondary lines 1.5 px |
| Static label text | `#333333` | Names, units, scale numbers |
| Live value text | `#1A3A7A` | Every `get` value |
| Indicator track | `#F2F2F2` + `#8C8C8C` stroke | Background of bars and scales |
| Normal operating band | `#B4B4B4` | Between the low and high operating limits |
| Indicator pointer / bar fill | `#1A3A7A` | Moving triangle or bar |
| Limit mark | `#333333` | 2 px ticks at alarm limits |
| Alarm priority 1 (critical) | `#E00000` | Indicator only |
| Alarm priority 2 (high) | `#FF8C00` | Indicator only |
| Alarm priority 3 (medium) | `#F5D000` | Indicator only, dark text inside |
| Alarm priority 4 (low / advisory) | `#9370DB` | Indicator only |
| Bad quality / invalid data | `#C000C0` | Value text or outline of the affected element |
| Frozen value marker | `#C000C0` dashed | `stroke-dasharray:4,3` frame |
| Navigation button | `#E8E8E8` fill, `#8C8C8C` stroke | Text `#333333` |

Rules:

- Alarm colors appear only in alarm indicators, the alarm summary and alarm lists, never in static graphics, logos or decoration.
- Do not encode meaning with hue alone: pair every color change with shape, text or fill pattern.
- Keep normal-state contrast low and abnormal-state contrast high: a normal display should look almost monochrome.
- Theme: the gray scheme is a light theme; the AdminUI dark theme does not recolor SVG content, so keep the display background inside the SVG.

## Text

- Font: `font-family:Arial,'Liberation Sans',sans-serif`; never decorative or condensed fonts.
- Sizes on the 1920×1080 canvas: display title 22 px bold; panel titles 16 px bold; live values 16 px (14 px minimum); labels and units 13 px; scale numbers 11 px.
- Live values right-aligned (`"align":"Right"`, `text-anchor:end`) so digits line up; unit as a separate static text after the value.
- Number formats: show only meaningful precision (`%5.1f`, `%4.0f`); avoid more than 4 significant digits.
- Digital states: words, not colors (`STOPPED|RUNNING|FAIL`, `OPEN|CLOSED|FAIL`) using the get boolean format `off|on|failed`.
- Abbreviations from the site list only; no all-caps paragraphs; labels are sentence case or the tag description.

## Lines and shapes

- Stroke widths: equipment 2 px, main process 3 px, secondary 1.5 px, panel borders 1 px.
- Flow direction by arrowheads on lines, not animation.
- Simple 2D symbols: circle for pumps/motors, bow-tie for valves, square for breakers, rounded rect for vessels. The `scada_lib_*.svg` libraries are colorful; restyle any symbol taken from them to this palette.
