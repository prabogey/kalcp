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

<!-- impeccable:design-map -->
Name: Kalcp setup
Colors: primary: accent #006953; neutral: desk #e8f1ef; error: error #ac321d; focus: focus #166ac6; primary: pressed #004b3c; neutral: paper #fff; neutral: ink #142f30; neutral: muted #46605f (+5 more in the sidecar)
Components (6): Primary action, Secondary action, Cancel, API Key ID, Public key, Step number
Full: .impeccable/design-full.md (read a section when you need its detail)
