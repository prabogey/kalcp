---
name: Kalcp setup
colors:
  desk: "#e8f1ef"
  paper: "#fff"
  ink: "#142f30"
  muted: "#46605f"
  line: "#d5e3df"
  edge: "#78918d"
  tint: "#f0f7f5"
  accent: "#006953"
  pressed: "#004b3c"
  error: "#ac321d"
  focus: "#166ac6"
  selection: "#b4efe0"
  placeholder: "#5c706e"
typography:
  title: {fontSize: "clamp(1.35rem, 4vw, 1.65rem)", lineHeight: 1.2, letterSpacing: "-.03em"}
  step: {fontSize: "1.06rem", letterSpacing: "-.015em"}
  body: {fontFamily: "system-ui, sans-serif", fontSize: ".9375rem", lineHeight: 1.45}
  pem: {fontFamily: 'ui-monospace, "SFMono-Regular", Consolas, monospace', fontSize: ".8125rem", lineHeight: 1.55}
rounded: {sheet: "16px", radius: "8px"}
spacing: {pad: "clamp(18px, 5vw, 36px)", step: "24px", control: "12px"}
components:
  primary: {backgroundColor: "{colors.accent}", textColor: "{colors.paper}", rounded: "{rounded.radius}", padding: "9px 15px"}
  primary-hover: {backgroundColor: "{colors.pressed}"}
  secondary: {backgroundColor: "{colors.paper}", textColor: "{colors.ink}", rounded: "{rounded.radius}"}
  cancel: {backgroundColor: "{colors.paper}", textColor: "{colors.ink}"}
  field: {width: "100%", rounded: "{rounded.radius}", padding: "9px 15px"}
  public-key: {backgroundColor: "{colors.tint}", typography: "{typography.pem}", rounded: "{rounded.radius}", padding: "12px 14px"}
  step-number: {backgroundColor: "{colors.tint}", textColor: "{colors.accent}", size: "28px"}
---

# Kalcp setup

## Overview

**Desktop setup sheet**

A single white sheet groups all three steps. The numbered line helps people find their place when they return from Kalshi.

- Numbered steps
- Selectable public key
- One primary action

## Colors

Teal marks the steps, the primary action and successful feedback. Blue outlines keyboard focus. Red pairs an invalid field with its message.

## Typography

Use the system font for instructions and controls. Set the PEM block in monospace and preserve its line breaks.

## Layout

Center the sheet at up to 40rem. Tighten vertical gaps on short desktops. At 540px and below, use the full width and let the footer buttons grow.

## Elevation & Depth

Only the sheet casts a shadow. Remove it and the outer corner radius on narrow screens.

## Components

Pair each step with its control. Keep Copy and the Kalshi link outlined, Cancel borderless and Verify filled. Mask the API Key ID. Show the checkmark only after connection succeeds.
