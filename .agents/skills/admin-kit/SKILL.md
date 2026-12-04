---
name: sleek-admin-kit
description: >-
  Apply the Sleek Admin Kit (PocketBase-derived admin UI) when building or
  restyling admin dashboards, CRUD shells, settings panels, or data tables.
  Use for tokens, shell layout, filled form fields, right drawers, accordions,
  vanilla HTML/JS, or React primitives from admin-kit/.
---

# Sleek Admin Kit

Portable admin UI distilled from the PocketBase superuser look. **CSS is the source of truth**; React wrappers are optional.

## When to use

- New admin / back-office screens that should feel like PocketBase
- Reusing kit tokens, shell, fields, tables, drawers, accordions
- Vanilla (no React) pages — prefer class markup + tiny JS over framework wrappers

## Files

| Path | Role |
|---|---|
| `src/tokens.css` | Colors, type, spacing, radius, motion, light/dark |
| `src/components.css` | Widgets (`.sak-*`) |
| `src/react/index.js` | Optional React primitives (needs JSX bundler) |
| `demo/index.html` | Vanilla reference implementation |
| `README.md` | Human docs incl. vanilla guidelines |

Canonical token names: `--primary`, `--body`, `--base`, `--alt1`…`--alt4`, `--hint`, semantic `--info` / `--success` / `--danger` / `--warning` (+ `Alt` variants). Do not invent `--bg` / `--fg` aliases in new code.

## Setup

```html
<link rel="stylesheet" href="…/tokens.css">
<link rel="stylesheet" href="…/components.css">
```

Import order: tokens, then components. No build step for CSS-only use.

## Design DNA (do not drift)

- Shell: **75px** icon rail → **235px** page sidebar → fluid main (`25px 30px`)
- Fields: filled `--alt1` slab; focus → `--alt2`, label turns primary
- Buttons: 40px / 600 / 4px radius; primary filled; outline 2px; secondary alt wash
- Tables: ~56px rows, hint headers, whole-row click
- Overlays: **580px** right sheet for create/edit; centered popup only for confirms
- Motion: 150ms / 70ms tap / 250ms enter
- Type: Source Sans 3 + Ubuntu Mono
- Mobile ≤720px: icon rail → **bottom tab bar**; page sidebar → left drawer (close via ☰, `.sak-scrim`, Esc, or item tap)

## Vanilla markup patterns

Prefer these over inventing new class names:

```html
<!-- Shell -->
<div class="sak sak-layout">
  <aside class="sak-rail">…</aside>
  <aside class="sak-side" id="side">…</aside>
  <main class="sak-main">…</main>
</div>

<!-- Field -->
<label class="sak-field req"><span>Name</span><input></label>

<!-- Accordion -->
<div class="sak-accs">
  <div class="sak-acc open">
    <button type="button" class="sak-acc-h">Title</button>
    <div class="sak-acc-b">…fields…</div>
  </div>
</div>

<!-- Drawer -->
<div class="sak sak-overlay" id="drawer" hidden>
  <div class="sak-sheet" role="dialog" aria-modal="true">
    <div class="sak-sheet-h">…</div>
    <div class="sak-sheet-b">…</div>
    <div class="sak-sheet-f">…</div>
  </div>
</div>
```

Button variants: `sak-btn` + `outline` | `secondary` | `danger` | `hint` | `sm` | `circle` | `block`.  
Pills: `sak-pill` + `info` | `ok` | `bad` | `warn` | `dark`.  
Sheet sizes: default | `sm` | `lg` | `xl`. Confirm: `.sak-overlay.center`.

## Layout rules agents must keep

1. Fields and accordions may appear **outside** `.sak` — components.css box-sizes all `.sak-*` nodes; still keep `max-width: 100%` / `min-width: 0` on nested flex children.
2. Mobile drawer closed state: `transform: translateX(-100%)` from `left: 0`, sitting above the bottom rail. Never leave a peeking strip.
3. Toggle with `.sak-side.open` + `.sak-scrim.on`. Always wire scrim / Esc / item-tap to close — the open drawer covers ☰, so toggle-alone is not enough.
4. Do not put cards in the hero of marketing pages; this kit is for **admin chrome**, not landing pages.
5. Dark mode: `data-theme="dark"` on `<html>` or `prefers-color-scheme`. Semantic hues are not retuned in dark — only surfaces/text/alts.

## React (optional)

Only if the host app already uses React + JSX transform. Copy `src/react/index.js`, rename to `.jsx` if the bundler requires it. Prefer fixing CSS first; thin wrappers only.

`Btn` loading state uses class `loading`, not a DOM `loading` attribute.

## Checklist when adding a screen

1. Tokens + fonts loaded  
2. Shell (rail / side / main) or embed widgets under existing layout  
3. Btn / Field / Pill / Tabs as needed  
4. Table + search/bulk if listing  
5. Overlay sheet for create/edit; Confirm for destructive  
6. Accordion for stacked settings  
7. Verify mobile: no sidebar peek, sheets full-width, inputs stay inside accordion
