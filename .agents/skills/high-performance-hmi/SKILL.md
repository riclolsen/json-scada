---
name: high-performance-hmi
description: Design, build or review JSON-SCADA SVG operator displays following ANSI/ISA-101.01 and High Performance HMI practice (gray backgrounds, color only for abnormal states, analog indicators with normal ranges, redundant alarm priority coding, four-level display hierarchy). Use when the user asks for an ISA-101, ISA101, High Performance, HP-HMI, situational awareness, operator-effective or "modern" SCADA display, a display style guide or philosophy, or an audit or conversion of a legacy colorful display. Produces svg-scada markup; pair with the svg-scada skill for the markup reference.
---

# High Performance HMI displays for JSON-SCADA

Build displays that show the operator the process situation at a glance: what is abnormal, how far from normal, and what to do next. Everything normal is quiet gray; only abnormal conditions draw the eye. Output is an SVG with svg-scada markup (`inkscape:label` JSON) for the AdminUI Display Viewer.

## Choose the depth

Do only what the request needs; load the detailed references on demand.

| Request | Do | Read |
|---|---|---|
| One display or a quick fix | Steps 1–5 below, the template and the core rules | `assets/hp-l2-template.svg`, [widgets](references/widgets.md) |
| A set of displays for an area or plant | Also plan the hierarchy and navigation | [display hierarchy](references/display-hierarchy.md) |
| Style guide, philosophy or exact colors | Write or apply the palette and text standard | [color and text](references/color-and-text.md) |
| Alarm presentation or priority coding | Indicators, blinking, shelving, alarm lists | [alarms](references/alarms.md) |
| Audit or convert an existing display | Score it, then fix the worst items first | [review checklist](references/review-checklist.md) |

The svg-scada skill (`get_svg_scada_skill`, or `svg-scada/SKILL.md` in the skill catalog) is the markup reference. This skill decides what to draw; svg-scada says how to bind it.

## Core rules (always)

1. **Gray, low-contrast normal state.** Background `#DCDCDC`; equipment outlines `#505050`; process lines `#8C8C8C`; static labels `#333333`; live values `#1A3A7A`. No 3D, gradients, shadows, photos or animated flow.
2. **Color means abnormal.** Saturated red, orange, yellow and magenta are reserved for alarms and bad data. Never use red/green for running/stopped or open/closed: show state by fill (filled `#505050` = running/open/closed-breaker; hollow = stopped/open) and a text label.
3. **Redundant alarm coding.** Every alarm indicator combines color, shape and a priority number, so it reads without color vision. It is hidden while normal, steady while active and acknowledged, and blinks only until acknowledged (the Display Viewer blinks bound elements of a point with an unacknowledged alarm automatically).
4. **Analog values in context.** Important analogs get a moving indicator or bar with the normal operating band and alarm limits drawn from the point's `loLimit`/`hiLimit` (and `lolo`/`hihi`), plus the numeric value and unit. Add an embedded trend where the rate of change matters.
5. **Bad data is never silent.** A value with bad quality turns magenta (`f`) and a frozen analog (`c`) gets a dashed outline or marker; never let a stale number look valid.
6. **Hierarchy and navigation.** Level 1 overview, Level 2 unit control (the operator's main work display), Level 3 equipment detail, Level 4 diagnostics. A consistent header with title, navigation and alarm summary on every display.
7. **Readable layout.** 1920×1080 canvas (`viewBox="0 0 1920 1080"`), process flow left to right, sans-serif text, values at least 14 px, at most about 6 colors in use, generous whitespace; group related data in faint panels (`#E8E8E8`).

## Workflow

1. **Scope.** Ask (or infer) the display level, the area and its purpose: which decisions the operator makes here. List the key variables for those decisions (typically 10–40 on a Level 2 display).
2. **Discover points.** With the JSON-SCADA MCP server use `search_points` and `get_point` to get each tag, `type`, `unit`, `description`, `priority`, `alarmState` (digital) and the limits `loLimit`, `loloLimit`, `hiLimit`, `hihiLimit` (analog). For equipment groups, `list_data_models` / `get_data_model_templates` show bound attributes. Without MCP, ask for a tag list or use placeholders (`%n` in clone faceplates) and say so.
3. **Lay out.** Start from `assets/hp-l2-template.svg`: keep the header, panels and faceplates, change titles and clone maps, delete what is unused. Place equipment in process order; put each analog indicator next to its equipment.
4. **Bind.** Use the widget patterns in [widgets](references/widgets.md). Map the JSON-SCADA priority to the HMI alarm priority ([alarms](references/alarms.md)) and pick the indicator shape from it. Scale ranges and normal bands from the real limits; when a limit is missing (null/±Infinity), draw no mark and note it.
5. **Check and deliver.** Validate with `save_display` and `dryRun: true` (or `get_display` after saving): no invalid labels, no missing tags. Run the [review checklist](references/review-checklist.md) core items. Save with `save_display` only when the user asked to deploy; overwriting needs `overwrite: true` and replaces the display for every operator. Report the level, tags bound, limits used or missing, and checks run.

## Engine facts that shape the design

- Color lists: entries are tested in order and the **last** match wins. Data codes: digital `1` (off or on), `2` (on); analog numbers (value at or above); `a` unacknowledged alarm; `f` bad quality; `n` analog outside its limits (`alarmRange` ≠ 0); `c` frozen analog.
- `param` is `fill|stroke`, or `attrib: name=value` to set an SVG attribute (note the space after the colon), e.g. `attrib: visibility=hidden`. Show and hide alarm indicators with `visibility`, not `opacity`: blinking drives `opacity`.
- `bar` changes a rect's height downward from its top edge: flip it (`transform="scale(1,-1)"`) for a bottom-up bar or rotate it (`rotate(-90)`) for a left-to-right bar. `slider` moves an element toward the `translate(dx,dy)` of a `<use href="#id">` clone that marks full scale (the clone is hidden at run time).
- Clicking any bound element opens Point Info (values, limits, annotations, commands). Gray badges mark points with alarms disabled for 3 s after the display loads; yellow badges mark annotations (tag symbol), blocked commands (lock, instead of the tag) and substituted values (hand).
- A `#set_filter` binding naming the display's `group1` makes the Display Viewer show that group's current alarms in a compact top-right box: use it as the header alarm summary. No system tag counts alarms per unit.
- The template's placeholder tags (`AREA1.LT101`, `AREA1.P101.RUN`, `AREA1.P101.TRIP`, `AREA1.FIC101`, `AREA1.PT101`) and its scales, limits and priorities are examples: replace every one, or say which remain.
- Static elements need no markup; keep them in the template's `static` layer so reviewers can tell drawing from bindings.
