---
name: LGD Simulator
description: An AI interview practice room kept as a working assessment dossier.
colors:
  manila: "#e7dfd0"
  sheet: "#fbf8f1"
  washed-paper: "#f1ebdf"
  ink: "#211d16"
  pencil: "#6d6150"
  rule: "#cdc1ae"
  rule-strong: "#8e806b"
  oxblood-stamp: "#a33b2b"
  highlighter: "#d8a03d"
  moss: "#2f6a4e"
  ochre: "#8a5a12"
  ledger-blue: "#2c5573"
  selected-paper: "#efe8db"
  hover-ink: "#3b3328"
  placeholder: "#7d7160"
  on-ink-muted: "#d8cebf"
  toggle-track: "#b9ad9b"
  success-soft: "#eaf1eb"
  warning-soft: "#f7eedb"
  danger-soft: "#f3e2dd"
  danger-soft-strong: "#f5e6e2"
  info-soft: "#e8eef2"
typography:
  display-xl:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "58px"
    fontWeight: 700
    lineHeight: 0.9
  display-large:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "43px"
    fontWeight: 700
    lineHeight: 0.95
    letterSpacing: "-0.045em"
  display:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "34px"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.015em"
  headline:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "30px"
    fontWeight: 600
    lineHeight: 1.3
  headline-small:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "27px"
    fontWeight: 600
    lineHeight: 1.3
  title:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "23px"
    fontWeight: 600
    lineHeight: 1.3
  title-small:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "19px"
    fontWeight: 600
    lineHeight: 1.4
  subtitle-large:
    fontSize: "20px"
    fontWeight: 400
    lineHeight: 1.8
  subtitle:
    fontSize: "18px"
    fontWeight: 400
    lineHeight: 1.8
  title-large:
    fontSize: "24px"
    fontWeight: 600
    lineHeight: 1.3
  body-strong:
    fontSize: "13px"
    fontWeight: 600
    lineHeight: 1.6
  headline-mobile:
    fontFamily: "Songti SC, Noto Serif SC, Source Han Serif SC, Georgia, serif"
    fontSize: "26px"
    fontWeight: 600
    lineHeight: 1.3
  body-large:
    fontSize: "16px"
    fontWeight: 400
    lineHeight: 1.6
  body-medium:
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.6
  body:
    fontFamily: "PingFang SC, Microsoft YaHei, Noto Sans SC, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.6
    letterSpacing: "0em"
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
  label-small:
    fontFamily: "PingFang SC, Microsoft YaHei, Noto Sans SC, system-ui, sans-serif"
    fontSize: "10px"
    fontWeight: 700
    lineHeight: 1.4
    letterSpacing: "0.16em"
  micro:
    fontFamily: "PingFang SC, Microsoft YaHei, Noto Sans SC, system-ui, sans-serif"
    fontSize: "9px"
    fontWeight: 600
    lineHeight: 1.4
    letterSpacing: "0.18em"
rounded:
  hairline: "1px"
  stamp: "2px"
  control: "3px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "18px"
  xl: "24px"
  xxl: "32px"
components:
  panel:
    backgroundColor: "{colors.sheet}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "16px 20px"
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.sheet}"
    rounded: "{rounded.control}"
    padding: "10px 18px"
    height: "40px"
  button-primary-hover:
    backgroundColor: "#3b3328"
    textColor: "{colors.sheet}"
  button-secondary:
    backgroundColor: "{colors.sheet}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "8px 14px"
    height: "40px"
  input:
    backgroundColor: "{colors.sheet}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "10px 12px"
    height: "44px"
  config-tab-active:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.sheet}"
    rounded: "{rounded.stamp}"
    padding: "8px 12px"
---

# Design System: LGD Simulator

## Overview

**Creative North Star: "The Interview Dossier"**

This is a working case file on the desk before a real interview: manila paper, a clean sheet for the task at hand, ink rules, and a small number of oxblood stamps that say what is verified, pending, or closed. The interface should feel like something a candidate and an assessor could both pick up and use, not a dashboard dressed as an office.

The system is deliberately flat. Depth belongs to the one thing that temporarily leaves the desk: a dialog, a sheet lifted over the page, or a reading card. Every other surface is paper on paper, separated by rules rather than shadows.

**Key Characteristics:**
- Manila ground, warm sheet surfaces, ink text, oxblood status stamps.
- Chinese serif for document titles and score numerals; system CJK sans for every control and every line of body copy.
- One-pixel rules, dotted receipt lines, 2–3px corners; no glass, no gradient text, no decorative blur.
- Dense but calm: information is grouped by rules and stamps, not by floating cards.

## Colors

A restrained document palette: warm paper neutrals carry 90% of the screen, ink carries hierarchy, and oxblood is reserved for state that must be noticed.

### Primary
- **Oxblood Stamp** (`#a33b2b`): double-rule status stamps, destructive actions, error states. It should appear as a mark, never as a page field.
- **Ink** (`#211d16`): primary text, primary buttons, active tabs, rules that define the page.

### Secondary
- **Moss** (`#2f6a4e`): success and verified states.
- **Ochre** (`#8a5a12`): pending, degraded, or warning states.
- **Ledger Blue** (`#2c5573`): links, focus rings, informational notes.

### Neutral
- **Manila** (`#e7dfd0`): the page ground and navigation.
- **Sheet** (`#fbf8f1`): the working paper surface.
- **Washed Paper** (`#f1ebdf`): selected rows, quiet fills, inset areas.
- **Pencil** (`#6d6150`): secondary text and labels; it must stay readable on sheet and manila.
- **Rule** (`#cdc1ae`) and **Rule Strong** (`#8e806b`): borders and dividers; strong rules are never used for small text.

### Named Rules
**The Stamp Rule.** Status is a stamp, not a pill. A stamp is allowed only when it names a real state; it never decorates a section heading.

## Typography

**Display Font:** Songti SC / Noto Serif SC / Source Han Serif SC / Georgia (serif fallback)  
**Body Font:** PingFang SC / Microsoft YaHei / Noto Sans SC / system-ui

**Character:** A Chinese document voice for titles, paired with a plain workhorse sans for controls. The serif makes the report and task headings feel filed and accountable; the sans keeps dense forms and transcript text effortless.

### Hierarchy
- **Display** (700, 30–34px, 1.25): page titles and the report score numeral.
- **Headline** (600, 19–23px, 1.3): section titles inside a sheet and the admin/config title.
- **Title** (600, 14–16px, 1.5): card names, field groups, dialog titles.
- **Body** (400, 12–14px, 1.6–1.8): form copy, transcript, report evidence, help text.
- **Label** (600–700, 10–11px, 0.12–0.18em, uppercase for English labels): field keys, receipt metadata, status stamps.

### Named Rules
**The Two-Voice Rule.** Serif is for the document's name and its score, never for buttons, inputs, labels, or body copy. Sans is for everything a user operates.

## Layout

A standard working shell: a 58px top bar with product identity, current file status, and task actions; the page body is a centered sheet with a maximum of 1180px for the setup surface, 840px for device checks, 1040px for reports, and 1180px for the admin shell.

The setup surface is a two-column desk: the working sheet takes the remaining width, and a 294px receipt rail carries the session summary, phase list, and privacy note. At 1023px the rail narrows; at 767px it stacks below the sheet, and all two-column forms become one column. The room uses a conversation sheet plus a 288px reference rail; the room collapses to the transcript and toolbar on mobile. The configuration surface is a 880px dialog, or a full-width sheet in the admin shell with its group rail on the left.

Spacing rhythm: 4 / 8 / 12 / 18 / 24 / 32px. Separate groups with rules and space, not nested cards. More space above a heading than below it.

## Elevation & Depth

The system is flat by default. Paper layers are communicated by background tint, a one-pixel rule, and a change of sheet color.

### Shadow Vocabulary
- **Lifted dialog** (`0 18px 50px #211d1633`): only the configuration modal, privacy dialog, and other protected overlays.
- **Reading card** (`0 14px 36px #211d1622`): the room's reading sheet when it lifts over the transcript.

### Named Rules
**The Flat-By-Default Rule.** Cards do not cast shadows. If a surface needs depth, it is temporary and interrupting, not part of the page composition.

## Shapes

Corners are nearly square: 2px for stamps, chips, and inset marks; 3px for panels, buttons, inputs, and dialogs. Borders are one pixel, full perimeter, and visible. Dotted lines are reserved for receipts, evidence, and metadata rows. Double lines are reserved for stamps. There are no pills except small circular radio/choice marks and the existing toggle track.

## Components

### Buttons
- **Shape:** 3px corners; 40px minimum height (44px on touch); full border or ink fill.
- **Primary:** ink fill, sheet text; 10px 18px padding. Used once per task footer.
- **Secondary:** sheet fill, rule-strong border, ink text.
- **Ghost:** transparent, ink text; used for “返回”, “清除”, and low-priority actions.
- **Danger:** transparent with oxblood border and text, for delete/stop only.
- **Focus:** 2px ledger-blue outline, 3px offset; never removed.

### Chips / Stamps
- **Chip:** transparent or washed-paper fill, 1px rule border, 2px radius, 10–11px text.
- **Status stamp:** double oxblood/moss/blue border, 10px tracked label, rotated -1deg; only for verified, pending, admin, or completed states.
- **Selected chip:** ink fill, sheet text.

### Panels / Sheets
- **Corner:** 3px; **border:** 1px rule; **background:** sheet; **shadow:** none.
- **Internal padding:** 16–24px; rows use 12–18px vertical rhythm and a dotted or solid bottom rule.
- **Nested containers:** avoid. A panel inside a panel is replaced by a rule-separated block.

### Inputs / Fields
- **Style:** sheet fill, 1px rule-strong border, 3px radius, 44px minimum height, 10px 12px padding.
- **Focus:** ledger-blue border plus the global focus ring.
- **Placeholder:** `#7d7160`; configured secret values are shown as masked placeholders, never values.
- **Labels:** 12px semibold; the environment key sits beside the label in 10–11px pencil.

### Navigation
- **Top bar:** sticky manila ground, 1px ink bottom rule; serif product name and a tracked sans subtitle; current file status in the center; text actions at the right.
- **Configuration rail:** vertical group tabs on a 1px rule; active tab becomes an ink block with sheet text.
- **Room phases:** the phase strip sits directly on the page with a full ink bottom rule; the active stage uses ink text and a solid progress rule.
- **Mobile:** status text hides; actions remain; the config rail becomes horizontal scrollable tabs.

### Signature Component: The Receipt Row
A dotted row with a 10px tracked label on the left and a real value on the right. Used in the setup rail, config validation panel, and report evidence. It is the primary way the dossier proves what it knows.

## Do's and Don'ts

### Do:
- **Do** use rules, dotted receipt lines, and paper tints to group information.
- **Do** use the serif display voice for page titles, section titles, and score numerals only.
- **Do** make status a stamp with a real verb: 已配置, 待保存, 评估完成, 管理员.
- **Do** keep the primary action ink-filled and singular in each task footer.
- **Do** show masked secrets as masked placeholders; never render a real secret.
- **Do** preserve the standard web controls and focus behavior the user already knows.

### Don't:
- **Don't** use glass, backdrop blur, gradient text, or colored halos.
- **Don't** use hard offset shadows or one-sided accent bars.
- **Don't** turn every row into a rounded card; cards inside cards are banned.
- **Don't** put a stamp above a heading as an eyebrow or kicker; it belongs beside the heading or in the action row.
- **Don't** use serif in buttons, field labels, table headers, or transcript body.
- **Don't** use a status color as page decoration; oxblood, moss, and ochre only carry state.
