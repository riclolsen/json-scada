# Widget patterns

Copy-ready svg-scada snippets for High Performance displays. They are shown with plain JSON for readability. In the SVG, every `inkscape:label` value is HTML-escaped (`"` becomes `&quot;`). Use the template `assets/hp-l2-template.svg` for exact escaping and complete examples.

Conventions:

- Each widget is a clone faceplate `<g>` with `{"attr":"clone","map":["%n=TAG"]}`; its inner bindings use `%n` (and `%m`, `%p`, … for more tags). To reuse it, copy the group, then change its `transform="translate(x,y)"`, map and element ids.
- Coordinates below are local to the faceplate group.
- Ids must be unique in the whole display. A slider pointer and its `<use>` clone are paired by id.
- `get` text needs a `<tspan>` holding the format (`%5.1f`, `STOPPED|RUNNING|FAIL`).

## Value with quality

A live value turns magenta on bad quality. A dashed frame appears while an analog is frozen.

```xml
<text id="v_fic101" x="80" y="16" style="font-family:Arial,'Liberation Sans',sans-serif;font-size:16px;text-anchor:end;fill:#1A3A7A"
  inkscape:label='{"attr":"get","tag":"%n","align":"Right","type":"Good"},{"attr":"color","tag":"%n","list":[{"data":"-1e30","param":"#1A3A7A|","tag":"%n"},{"data":"f","param":"#C000C0|","tag":"%n"}]}'><tspan>%5.1f</tspan></text>
<text x="84" y="16" style="font-size:13px;fill:#333333">m³/h</text>
<rect id="fz_fic101" x="2" y="0" width="80" height="20" visibility="hidden" style="fill:none;stroke:#C000C0;stroke-width:1.5;stroke-dasharray:4,3"
  inkscape:label='{"attr":"color","tag":"%n","list":[{"data":"-1e30","param":"attrib: visibility=hidden","tag":"%n"},{"data":"c","param":"attrib: visibility=visible","tag":"%n"}]}'/>
```

The `-1e30` entry matches every analog value, so it sets the normal state; later entries (`f`, `c`) override it because the last match wins. For a digital value use `"data":"1"` as the first entry.

## Analog moving indicator (vertical)

This is the preferred ISA-101 analog: a gray track, the normal band, limit ticks and a pointer that moves along the scale. Scale `min`..`max` maps to `y = 160`..`y = 0`. For a limit `L`, `y(L) = 160 * (1 - (L - min) / (max - min))`.

```xml
<g transform="translate(400,300)" inkscape:label='{"attr":"clone","map":["%n=LT101"]}'>
  <rect x="0" y="0" width="12" height="160" style="fill:#F2F2F2;stroke:#8C8C8C;stroke-width:1"/>
  <!-- normal band between loLimit and hiLimit -->
  <rect x="1" y="40" width="10" height="72" style="fill:#B4B4B4;stroke:none"/>
  <!-- alarm limit ticks (hihi, hi, lo, lolo); omit a tick when the limit is null or infinite -->
  <path d="M -4,16 H 16 M -4,40 H 16 M -4,112 H 16 M -4,136 H 16" style="stroke:#333333;stroke-width:2"/>
  <!-- pointer drawn at the min position (y = 160) -->
  <path id="ptr_lt101" d="M -2,160 L -12,154 L -12,166 Z" style="fill:#1A3A7A;stroke:none"
    inkscape:label='{"attr":"slider","tag":"%n","min":0,"max":100,"readonly":0}'/>
  <!-- full-scale displacement: hidden at run time -->
  <use xlink:href="#ptr_lt101" href="#ptr_lt101" transform="translate(0,-160)"/>
  <text x="6" y="-8" style="font-size:11px;fill:#333333;text-anchor:middle">100</text>
  <text x="6" y="178" style="font-size:11px;fill:#333333;text-anchor:middle">0</text>
</g>
```

- The `<use>` transform must be exactly `translate(dx,dy)`. The engine reads `dx,dy` as the full-scale travel and hides the clone. Values outside `min`..`max` are clamped, so the pointer stops at the scale ends.
- For a horizontal indicator, draw the track wide, put the pointer under it at the left end, and use `translate(<length>,0)`.
- Add the alarm indicator and the value with quality next to the scale (see the template).

## Bar (fill level)

`bar` sets a rect's `height` to `initialHeight * (v - min) / (max - min)` (clamped), growing down from the rect's top edge. Flip or rotate it so it grows the way the operator expects.

Bottom-up bar, bottom at `y = 200`, 160 px tall:

```xml
<rect x="0" y="40" width="40" height="160" style="fill:#F2F2F2;stroke:#8C8C8C"/>
<rect id="bar_lt101" x="0" y="-200" width="40" height="160" transform="scale(1,-1)" style="fill:#1A3A7A;stroke:none"
  inkscape:label='{"attr":"bar","tag":"%n","min":0,"max":100}'/>
```

Left-to-right bar from `X0` with length `L`, at `Y0` with thickness `T`: draw `<rect x="-(Y0+T)" y="X0" width="T" height="L" transform="rotate(-90)"/>`. For example, X0 = 20, L = 200, Y0 = 50, T = 12 gives `x="-62" y="20" width="12" height="200"`.

A bar alone shows level but not limits. Draw the limit ticks beside it, as on the moving indicator.

## Digital equipment state

The state is shown by fill: hollow means stopped or open, solid means running or closed. A word label repeats the state. A magenta outline marks bad quality. Do not use red or green.

```xml
<g transform="translate(600,420)" inkscape:label='{"attr":"clone","map":["%n=P101.RUN"]}'>
  <circle id="pmp_p101" cx="20" cy="20" r="18" style="fill:#DCDCDC;stroke:#505050;stroke-width:2"
    inkscape:label='{"attr":"color","tag":"%n","list":[{"data":"1","param":"#DCDCDC|#505050","tag":"%n"},{"data":"2","param":"#505050|#505050","tag":"%n"},{"data":"f","param":"#DCDCDC|#C000C0","tag":"%n"}]}'/>
  <text id="st_p101" x="20" y="56" style="font-size:13px;fill:#1A3A7A;text-anchor:middle"
    inkscape:label='{"attr":"get","tag":"%n","align":"Right","type":"Good"}'><tspan>STOPPED|RUNNING|FAIL</tspan></text>
</g>
```

For a breaker or valve, draw a square or a bow-tie and use the same list. Use `#A0A0A0` for a transitional state when a separate status point exists.

## Alarm indicator

One indicator per alarmable point. Use the shape and color of the HMI priority (see [alarms](alarms.md)) and put the priority number inside. Both the shape and the number carry the same visibility list, start with `visibility="hidden"` and must not use `opacity`, because blinking drives opacity.

Priority 1 (square), analog point:

```xml
<path id="al_lt101" d="M 0,0 H 16 V 16 H 0 Z" visibility="hidden" style="fill:#E00000;stroke:#333333;stroke-width:1"
  inkscape:label='{"attr":"color","tag":"%n","list":[{"data":"-1e30","param":"attrib: visibility=hidden","tag":"%n"},{"data":"n","param":"attrib: visibility=visible","tag":"%n"},{"data":"a","param":"attrib: visibility=visible","tag":"%n"}]}'/>
<text id="aln_lt101" x="8" y="12.5" visibility="hidden" style="font-size:12px;font-weight:bold;fill:#FFFFFF;text-anchor:middle"
  inkscape:label='{"attr":"color","tag":"%n","list":[{"data":"-1e30","param":"attrib: visibility=hidden","tag":"%n"},{"data":"n","param":"attrib: visibility=visible","tag":"%n"},{"data":"a","param":"attrib: visibility=visible","tag":"%n"}]}'><tspan>1</tspan></text>
```

Shapes in a 16×16 box:

| Priority | Shape | `d` | Fill | Number |
|---|---|---|---|---|
| 1 | Square | `M 0,0 H 16 V 16 H 0 Z` | `#E00000` | white |
| 2 | Diamond | `M 8,-1 L 17,8 L 8,17 L -1,8 Z` | `#FF8C00` | black |
| 3 | Upward triangle | `M 8,-1 L 17,16 L -1,16 Z` | `#F5D000` | black, `y="14"` |
| 4 | Circle | `<circle cx="8" cy="8" r="8.5"/>` | `#9370DB` | white |

For digital points, replace the list with the `alarmState` variant from [alarms](alarms.md).

## Embedded trend (sparkline)

`open` with `istag: 1` on a `<rect>` draws a live line trend inside it and loads the point's recent history. Fields:

- `src`: the tag, optionally followed by `|` and a polyline style.
- `y`: the value at the bottom of the rect.
- `height`: the value span from the bottom to the top.
- `width`: the time window in seconds.
- `x` and `type`: not used for trends.

```xml
<rect id="tr_lt101" x="0" y="0" width="240" height="60" style="fill:#F2F2F2;stroke:#8C8C8C;stroke-width:1"
  inkscape:label='{"attr":"open","istag":1,"src":"%n|fill:none;stroke:#1A3A7A;stroke-width:1.5","type":"_self","x":0,"y":0,"width":3600,"height":100}'/>
```

Draw the normal band behind the trend as a static `#B4B4B4` rect, using the same value scale.

## Navigation button

`open` with `istag: 0` and a screen name (without `.svg`) links to that display. Hovering it previews the target.

```xml
<g id="nav_l1">
  <rect x="0" y="0" width="120" height="32" rx="3" style="fill:#E8E8E8;stroke:#8C8C8C;stroke-width:1"
    inkscape:label='{"attr":"open","istag":0,"src":"plant_l1_overview","type":"_self","x":0,"y":0,"width":0,"height":0}'/>
  <text x="60" y="21" style="font-size:13px;fill:#333333;text-anchor:middle;pointer-events:none">Overview</text>
</g>
```

## Alarm summary and alarm list

- **Header alarm box.** A `#set_filter` binding on any element (a hidden rect in the header) names the display's `group1` (station). The Display Viewer then shows a compact list of that group's current alarms at the top-right corner while any are active. Rows open Point Info. The same filter turns on the pinned annotations panel (points whose notes contain `#PIN`). Use one per display:

  ```xml
  <rect id="almfilter" x="1700" y="10" width="1" height="1" visibility="hidden"
    inkscape:label='{"attr":"set","tag":"#set_filter","src":"STATION1","prompt":"","align":"Right","type":"Data"}'/>
  ```

- **Embedded alarm list.** A `<rect>` with `{"attr":"set","tag":"#foreign_object","src":"/#/alarms-viewer?embed=1","prompt":"","align":"Right","type":"Data"}` shows the full Alarms Viewer inside the display. It lists every alarm (it has no station URL filter). Give it at least 600×200 px.
- **Alarms button.** A navigation button with `"src":"new:/#/alarms-viewer"` opens the Alarms Viewer in a new window.

## Static drawing

Elements without a label need no markup. Keep them in a layer `<g inkscape:groupmode="layer" inkscape:label="static">`, so bindings stay easy to review. A label that starts with `{` is read as markup and must be valid JSON (the MCP display check reports it otherwise); plain names such as `static` are fine.
