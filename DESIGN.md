---
name: Me2 Everyday Workspace
description: Luminous porcelain three-column personal assistant workspace with obsidian primary actions and calm zero-trust approval surfaces.
colors:
  obsidian: "#14171f"
  iris-focus: "#6d63e6"
  porcelain-surface: "#ffffff"
  mist-surface: "#f8f9fb"
  rail-ground: "#f7f8fa"
  muted-pill: "#f0f2f5"
  slate-profile: "#dfe4ec"
  ink-primary: "#12151c"
  ink-secondary: "#545b68"
  ink-muted: "#767d8a"
  hairline-border: "#e5e8ee"
  border-strong: "#d3d8e2"
  safe-emerald: "#116b45"
  safe-emerald-bg: "#e6f6ee"
  review-amber: "#9a5d07"
  review-amber-bg: "#fef3dc"
  risk-rose: "#a62626"
  risk-rose-bg: "#fdeceb"
typography:
  display:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "2rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.015em"
  title:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "1rem"
    fontWeight: 600
    lineHeight: 1.35
  body:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.6
  label:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1.3
  mono:
    fontFamily: "JetBrains Mono, ui-monospace, monospace"
    fontSize: "0.75rem"
    fontWeight: 400
    lineHeight: 1.4
rounded:
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "22px"
  frame: "24px"
  pill: "9999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "24px"
components:
  button-primary:
    backgroundColor: "{colors.obsidian}"
    textColor: "{colors.porcelain-surface}"
    rounded: "{rounded.pill}"
    padding: "10px 20px"
  button-secondary:
    backgroundColor: "{colors.porcelain-surface}"
    textColor: "{colors.ink-primary}"
    rounded: "{rounded.md}"
    padding: "8px 14px"
  card-surface:
    backgroundColor: "{colors.porcelain-surface}"
    rounded: "{rounded.lg}"
    padding: "20px"
  input-search:
    backgroundColor: "{colors.mist-surface}"
    textColor: "{colors.ink-primary}"
    rounded: "{rounded.md}"
    height: "36px"
---

## Overview

The Me2 Everyday Workspace is a calm, three-column personal chief-of-staff interface designed for everyday computer users rather than terminal specialists. Inspired by `not_comit/Design/interface.jpeg`, it pairs luminous porcelain surfaces with crisp `1px` hairline borders, high-contrast obsidian primary actions, and plain-English Zero-Trust approval cards so users can delegate inbox, calendar, file, and web chores in a single click.

## Colors

### Primary
- **Obsidian** (`#14171f`): Primary action buttons (`Create new chat`, `Approve & Run`, `Send`), active filter pills, and notification count badges.
- **Iris Focus** (`#6d63e6`): Keyboard focus rings, unread indicator dots, and subtle active accents.

### Semantic State
- **Safe Emerald** (`#116b45` on `#e6f6ee`): Approved actions, connected accounts, and supervised safety status.
- **Review Amber** (`#9a5d07` on `#fef3dc`): Pending 1-click Human-in-the-Loop (HITL) approvals and paused task steps.
- **Risk Rose** (`#a62626` on `#fdeceb`): High-impact safety rules and destructive actions (delete/send).

### Neutral
- **Porcelain Surface** (`#ffffff`): Cards, composer box, active nav pill, and right history rail.
- **Mist Surface** (`#f8f9fb`): Main workspace stage ground and subtle input backgrounds.
- **Rail Ground** (`#f7f8fa`): Left navigation rail surface.
- **Slate Profile** (`#dfe4ec`): Bottom-left user and safety status card.
- **Ink Primary / Secondary / Muted** (`#12151c` / `#545b68` / `#767d8a`): Clear three-step typographic hierarchy.
- **Hairline Border** (`#e5e8ee`) & **Border Strong** (`#d3d8e2`): Primary structural separation.

### Named Rules
**The Restrained Signal Rule.** Saturated emerald, amber, and rose appear strictly on status badges, safety cards, and unread indicators—never as decorative chrome.

## Typography

**Display Font:** Figtree (self-hosted WOFF2)
**Body Font:** Figtree (self-hosted WOFF2)
**Label/Mono Font:** JetBrains Mono (self-hosted WOFF2, strictly for model IDs and tool keys)

**Character:** Clean geometric-humanist sans with open counters and tabular numerals (`tabular-nums`) for timestamps, counts, and step counters.

### Hierarchy
- **Display** (`600`, `2rem` / `32px`, `1.2`): Welcome stage greeting (`Welcome, Alex!`).
- **Headline** (`600`, `1.5rem` / `24px`, `1.25`): Secondary route titles (`Configuration`, `Daily Hub`, `Memory Vault`).
- **Title** (`600`, `1rem` / `16px`, `1.35`): Panel headers (`Chat history`) and card titles.
- **Body** (`400`, `0.875rem` / `14px`, `1.6`): Conversation prose (`max-width: 68ch`) and composer input.
- **Label** (`500`, `0.75rem` / `12px`, `1.3`): Helper chips, action pills, timestamps, and metadata.

## Layout

Desktop (`1440x900`) renders inside a framed rounded shell (`max-w-[1440px]`, `24px` outer radius):
1. **Left Navigation Rail (`240px`):** Brand mark, primary navigation, collapsible `Quick helpers` list, and bottom profile/safety card.
2. **Center Stage (`flex-1`):** Switches between Welcome Starter Stage, Active Conversation Thread, Expanded Chat History, Daily Hub, Helpers, Memory Vault, Notifications, and Configuration.
3. **Right Chat History Rail (`312px`):** Searchable compact session list with checkboxes, inline preview cards, helper avatars, expand/collapse toggle, and pinned bottom `Create new chat` button.

Below `1024px` (`lg`), the side rails collapse cleanly into slide-over drawers accessible from the mobile top header.

## Elevation & Depth

Surfaces rely primarily on tonal contrast (`#f7f8fa` vs `#f8f9fb` vs `#ffffff`) and `1px` `#e5e8ee` borders. Shadows are reserved for floating overlays and interactive focus:
- **Shell Frame:** `0 20px 60px rgba(18, 21, 28, 0.08)`
- **Floating Composer:** `0 6px 22px rgba(18, 21, 28, 0.05)`
- **Card Hover:** `0 8px 20px rgba(18, 21, 28, 0.06)`
- **Popover Menu:** `0 12px 32px rgba(18, 21, 28, 0.12)`

## Shapes

Consistent rounded rectangles scale with container hierarchy: `8px` (`sm`) for inline buttons and checkboxes, `12px` (`md`) for nav items and inputs, `16px` (`lg`) for starter and content cards, `22px` (`xl`) for the floating composer, `24px` for the outer workspace frame, and `9999px` (`pill`) for status badges, composer tool chips, and primary full-width CTAs.

## Components

### Buttons
- **Primary:** Solid `#14171f` obsidian fill with white text, subtle top inner highlight, `#222836` hover.
- **Secondary:** `#ffffff` fill with `1px solid #e5e8ee`, `#f8f9fb` hover.

### Cards / Containers
- **Corner Style:** `16px` (`rounded-2xl`)
- **Background:** `#ffffff` (or `#fffdf7` with `#f0ce89` border for pending HITL approval cards)
- **Internal Padding:** `14px`–`24px` depending on density.

### Signature Component: Zero-Trust HITL Approval Card
- Appears inline inside conversation turns and in the Notifications queue whenever Me2 stages an external or file-modifying step.
- Displays risk badge, helper attribution, plain-English impact summary, 2-column key/value preview grid, and one-click `Approve & Run` / `Decline` controls.

## Do's and Don'ts

### Do:
- **Do** keep everyday plain-language copy ahead of internal tool names or model identifiers.
- **Do** preserve `1px solid #e5e8ee` structural borders and `150ms` state transitions across interactive controls.
- **Do** keep `Chat history` available in both compact rail and expanded management views.

### Don't:
- **Don't** introduce dark terminal aesthetics, neon glow gradients, or gradient heading text on this workspace.
- **Don't** place modals in front of simple inline confirmations when an inline card or popover serves the flow.
- **Don't** truncate labels or wrap multi-word helper pills across two lines.
