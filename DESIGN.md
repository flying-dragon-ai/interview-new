---
name: LGD Simulator
description: A calm first-light practice studio for AI group interviews.
colors:
  canvas: "#edf3ee"
  surface: "#fffdf8"
  subtle: "#eef4ed"
  ink: "#18211c"
  muted: "#627067"
  line: "#dce3dd"
  strong: "#a6b3aa"
  brand: "#111714"
  brand-soft: "#627067"
  accent: "#cfe0c3"
  success: "#3f6b4f"
  warning: "#956a2f"
  danger: "#a8493c"
  info: "#4d7c91"
typography:
  display-xl:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "66px"
    fontWeight: 600
    lineHeight: 1.08
    letterSpacing: "-0.035em"
  display:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "32px"
    fontWeight: 600
    lineHeight: 1.18
    letterSpacing: "-0.025em"
  headline:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "26px"
    fontWeight: 600
    lineHeight: 1.25
  title:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "21px"
    fontWeight: 600
    lineHeight: 1.3
  body:
    fontFamily: "PingFang SC, Microsoft YaHei, Noto Sans SC, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.65
  body-small:
    fontFamily: "PingFang SC, Microsoft YaHei, Noto Sans SC, system-ui, sans-serif"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: 1.7
  label:
    fontFamily: "PingFang SC, Microsoft YaHei, Noto Sans SC, system-ui, sans-serif"
    fontSize: "11px"
    fontWeight: 600
    lineHeight: 1.4
    letterSpacing: "0.02em"
  micro:
    fontFamily: "PingFang SC, Microsoft YaHei, Noto Sans SC, system-ui, sans-serif"
    fontSize: "11px"
    fontWeight: 700
    lineHeight: 1.4
    letterSpacing: "0.16em"
rounded:
  control: "12px"
  card: "16px"
  sheet: "22px"
  dialog: "24px"
  hero: "28px"
  pill: "999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "18px"
  xl: "24px"
  xxl: "32px"
components:
  panel:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.card}"
    padding: "16px 20px"
  button-primary:
    backgroundColor: "{colors.brand}"
    textColor: "{colors.surface}"
    rounded: "{rounded.pill}"
    padding: "11px 20px"
    height: "42px"
  button-primary-hover:
    backgroundColor: "#2d3931"
    textColor: "{colors.surface}"
  button-secondary:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.pill}"
    padding: "8px 16px"
    height: "42px"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "11px 13px"
    height: "46px"
  chip:
    backgroundColor: "#f1f6f0"
    textColor: "{colors.muted}"
    rounded: "{rounded.pill}"
    padding: "3px 9px"
---

# Design System: LGD Simulator

## Overview

**Creative North Star: "The Quiet Dawn Studio"**

A practice room at first light: pale sky above, sage mist below, a soft band of meadow green on the horizon, and the work laid out in clean warm-white sheets. The interface should feel like the calm before a real interview, not a corporate assessment dashboard. The user supplied an atmospheric reference; its lesson is *light and quiet confidence*, not its layout, imagery, or brand.

The product is still a working room. Setup, device checks, the live group interview, and the evidence report stay in the foreground. Atmosphere lives in the page ground and one hero wash on the home screen; it never becomes a marketing poster, a fake landscape, or a decorative illustration that competes with the task.

**Key Characteristics:**
- Dawn-sky wash over pale sage-mist ground, with sage as the only ambient accent.
- Oversized Chinese serif for the home promise and report numerals; plain sans for every control and dense transcript line.
- Soft floating surfaces: 16px cards, 22px working sheets, pill controls, ambient shadows.
- One signature gesture: the home hero rises like a horizon, with a blurred meadow band and a row of capability pills.
- Calm density: generous outer space, compact working rows, one primary action per task.

## Colors

A light, low-saturation palette. Ink does the hierarchy work; sky and sage set the mood; status colors appear only when they mean something.

### Primary
- **Ink** (`#18211c`): body text, headings, primary buttons, selected tabs, room progress. Near-black with a green cast, not pure black.
- **Dawn Sky** (`#dff2fb` to `#eaf5ef`): the fixed page wash and the top of the home hero. It is atmosphere, not a fill token; never paint a card with it.

### Secondary
- **Sage Light** (`#cfe0c3`): the meadow band, selected option tint, and soft emphasis. Used as a translucent or tinted ground, never as small text on white.
- **Deep Sage** (`#3f6b4f`): success, completed, speaking, and verified states.
- **Ochre** (`#956a2f`): warning, pending, and degraded states.
- **Coral** (`#a8493c`): errors, deletion, and blocked actions.
- **Rain Blue** (`#4d7c91`): links, focus, informational notes, and the thinking stage.

### Neutral
- **Morning Mist** (`#edf3ee`): the page ground under the sky wash, and the sticky navigation.
- **Warm White** (`#fffdf8`): working cards, dialogs, inputs, and reading sheets.
- **Mist** (`#eef4ed`): quiet fills, row hovers, user transcript bubbles, and selected draft rows.
- **Muted Green-Gray** (`#627067`): secondary text and metadata.
- **Hairline** (`#dce3dd`) and **Strong Line** (`#a6b3aa`): borders, dividers, and control outlines.

### Named Rules
**The Horizon Rule.** One ambient wash per page. The home screen adds exactly one hero horizon; inner screens keep the page ground. Never add a third gradient inside a card, button, or transcript bubble.

**The State Is Not Decoration Rule.** Sage, ochre, coral, and rain blue appear only when they label a real state or link. A screen with no state change stays ink, cream, and white.

## Typography

**Display Font:** Songti SC / Noto Serif SC / Source Han Serif SC / Georgia  
**Body Font:** PingFang SC / Microsoft YaHei / Noto Sans SC / system-ui

**Character:** A large, quiet Chinese serif gives the home promise and the report score a sense of occasion. The sans keeps forms, controls, timestamps, and the transcript effortless. The contrast is the point; do not blur the two voices.

### Hierarchy
- **Display XL** (600, clamp 40–66px, 1.08): the home hero promise only.
- **Display** (600, 32px, 1.18): page titles and the report title.
- **Headline** (600, 26px, 1.25): setup heading and major report sections.
- **Title** (600, 21px, 1.3): card and dialog titles; section headings inside a sheet.
- **Body** (400, 14px, 1.65): form copy, transcript, and report evidence.
- **Body Small** (400, 12px, 1.7): help text, metadata, and receipt rows.
- **Label** (600, 11px, 0.02em): field labels, chips, and control text.
- **Micro** (700, 11px, 0.16em, uppercase): tracked metadata and status pills only.

### Named Rules
**The Two-Voice Rule.** Serif is for the product promise, page titles, section titles, and score numerals. Sans is for buttons, inputs, labels, timestamps, transcript, and every line a user operates. Never set a button or field label in serif.

## Layout

A centered working shell: 1180px for setup and admin, 840px for device checks, 1040px for reports. The sticky top bar is 58–64px tall, cream, and fully opaque. The home screen opens with one 28px-radius hero, then the 1180px setup grid.

The setup surface is a working sheet plus a 294px receipt rail. The sheet holds the fields and choices; the rail carries session facts, phase order, and the privacy note as separate soft cards. At 1023px the rail narrows to 260px; at 767px it stacks below the sheet and every two-column form becomes one column. The room uses a conversation sheet plus a 288px reference rail, collapsing to the transcript and a full-width toolbar on mobile. The configuration surface is an 880px dialog, or a full-width sheet in the admin shell.

Spacing rhythm: 4 / 8 / 12 / 18 / 24 / 32px. Use 20–28px outer gutters on desktop, 12–16px on mobile. More space above a section than below its heading. Dense rows stay 36–44px; primary touch targets are at least 44px on mobile.

## Elevation & Depth

Depth is soft and ambient, not structural. Working cards lift a few millimetres off the mist ground with a wide, low-opacity shadow; the hero and modal lift further. Nothing uses glass, backdrop blur, hard offset shadows, or a colored halo. The hero's meadow band is a blurred atmosphere layer, not a card shadow.

### Shadow Vocabulary
- **Working card** (`0 20px 55px -42px #30483b66, 0 1px 2px #30483b0a`): setup sheet, aside cards, room column, report rows.
- **Hero horizon** (`0 40px 100px -70px #3a5b4c99`): the single home hero.
- **Lifted dialog** (`0 40px 100px -45px #1b2a2266`): configuration modal, evidence locator, reading sheet.
- **Status pill** (`0 8px 20px -18px #30483b55`): the compact nav status, used sparingly.

### Named Rules
**The Quiet Surface Rule.** Surfaces are flat in structure but softly lifted in light. A shadow indicates a working layer that floats above the page; it never substitutes for a border, a heading, or a hierarchy decision.

## Shapes

Cards use 16px corners; working sheets 22px; dialogs 24px; the home hero 28px. Buttons, chips, status stamps, toggles, and progress bars are fully rounded pills. Inputs and selected draft rows use 12px. Borders are one pixel and low-contrast; sections are separated by a hairline and space, not double rules or stamps.

There is one soft pebble silhouette: the 32px brand mark, an ink blob with a bold sans “L”. It is the only intentionally irregular shape; everything else is a clean radius or a pill.

## Components

### Buttons
- **Shape:** pill (999px), minimum 42px; 44px on touch.
- **Primary:** ink fill, warm-white text, 11px 20px padding, subtle ambient shadow. One per task footer.
- **Hover / Focus:** background lifts to `#2d3931`; visible 2px rain-blue focus ring with 3px offset.
- **Secondary:** warm-white fill, hairline border, ink text. **Ghost:** transparent, ink text, sage-tinted hover. **Danger:** coral-tinted fill with coral text, for delete and stop only.

### Chips / Status Pills
- **Chip:** pill, `#f1f6f0` fill, hairline border, 3px 9px, 11px text.
- **Status pill:** pill with a 5px state dot, 4px 10px, 11px tracked label. Success, muted, info, warning, and danger variants use their soft tinted grounds. No rotation, no double border; the dossier stamp is retired.
- **Selected chip:** ink fill with warm-white text.

### Cards / Containers
- **Corner Style:** 16px cards, 22px setup sheet, 24px modal, 28px hero.
- **Background:** warm white on the mist ground; the page wash shows through only in gutters.
- **Shadow Strategy:** quiet ambient lift; see Elevation.
- **Border:** one-pixel hairline; no dashed or double borders.
- **Internal Padding:** 16–24px; rows use 10–16px vertical rhythm and hairline dividers.

### Inputs / Fields
- **Style:** warm-white fill, hairline border, 12px corners, 46px minimum height, 11px 13px padding.
- **Focus:** rain-blue border plus a 4px low-opacity rain-blue ring.
- **Placeholder:** muted gray-green; masked secrets remain masked placeholders, never values.
- **Labels:** 12px semibold sans; the environment key is 11px muted sans.

### Navigation
- **Top bar:** sticky opaque morning mist, hairline bottom border. Brand mark + serif product name + tracked uppercase subtitle on the left; a compact status pill in the center; text actions at the right.
- **Configuration rail:** rounded group tabs; active tab turns ink with warm-white text. It becomes a horizontal scrollable row on mobile.
- **Room phases:** a soft white strip with a thin sage progress track; the active stage uses ink and a solid progress segment.

### Signature Component: The Dawn Hero
A single home-only horizon. Sky-blue at the top, sage mist through the middle, and a blurred meadow band along the bottom edge. The oversized serif promise sits over it, followed by one factual sentence and three small capability pills. No photograph, no faux landscape, no decorative person. The hero is the only place this atmosphere becomes a focal object.

## Do's and Don'ts

### Do:
- **Do** keep atmosphere in the page wash and the single home hero; working surfaces stay warm white.
- **Do** use the serif for the home promise, page titles, section titles, and score numerals only.
- **Do** use pills for actions and status; use 16px cards for working content.
- **Do** keep the primary action ink-filled and singular in each task footer.
- **Do** show masked secrets as masked placeholders; never render a real secret.
- **Do** preserve standard semantic controls, keyboard operation, visible focus, and reduced-motion behavior.

### Don't:
- **Don't** turn the app into a marketing poster; the working form, room, transcript, and report stay first.
- **Don't** copy the reference's landscape, logo, copy, or exact layout; borrow the light, not the scene.
- **Don't** use glass, backdrop blur, gradient text, colored halos, or hard offset shadows.
- **Don't** add a second ambient gradient inside a card, button, or modal.
- **Don't** put serif in buttons, field labels, table headers, or transcript body.
- **Don't** turn every row into a nested card; divide dense rows with hairlines and space.
- **Don't** use a status color as page decoration; sage, ochre, coral, and rain blue only carry state or links.
