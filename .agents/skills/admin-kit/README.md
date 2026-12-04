# Sleek Admin Kit

Portable admin design system distilled from the PocketBase superuser UI — the filled inputs, quiet borders, 3-zone shell, dense tables, and right slide-overs that make it feel professional.

No build step required. Works in **vanilla HTML/JS**, React, Vue, Svelte, or any server-rendered stack — the CSS is the product; framework wrappers are optional.

## Use in any project

1. Copy `src/tokens.css` + `src/components.css` into your app and import once:

```css
@import "./tokens.css";
@import "./components.css";
```

2. (React, optional) Copy `src/react/` and import primitives:

```jsx
import { Shell, Btn, Field, Pill, Tabs, DataTable, Overlay, Toast } from "./react";
```

## Vanilla / non-React guidelines

The kit is class-based CSS. You do not need React, JSX, or a bundler.

### 1. Link the CSS

```html
<link rel="stylesheet" href="./tokens.css">
<link rel="stylesheet" href="./components.css">
```

Or `@import` them from your own stylesheet. Tokens must load before components.

### 2. Shell markup

Wrap the app in `.sak.sak-layout`. Put `.sak-scrim` inside the layout (after main). On narrow screens the icon rail moves to the bottom; the page sidebar becomes a left drawer.

```html
<div class="sak sak-layout">
  <aside class="sak-rail">
    <button class="sak-rail-item on" type="button" title="Collections">▦</button>
    <button class="sak-rail-item" type="button" title="Logs">◔</button>
  </aside>

  <aside class="sak-side" id="side">
    <div class="sak-side-title">Collections</div>
    <button class="sak-side-item on" type="button"><span>●</span><span class="t">posts</span></button>
    <button class="sak-side-item" type="button"><span>●</span><span class="t">users</span></button>
  </aside>

  <main class="sak-main">
    <div class="sak-head">
      <button class="sak-btn secondary sm sak-menu-btn" type="button" id="menu" aria-expanded="false" aria-controls="side">☰ Menu</button>
      <nav class="sak-crumbs"><span class="c">Collections</span><span class="c">posts</span></nav>
      <span class="sp">
        <button class="sak-btn outline sm" type="button">API</button>
        <button class="sak-btn sm" type="button">+ New</button>
      </span>
    </div>
    <!-- page content -->
  </main>

  <button type="button" class="sak-scrim" id="scrim" aria-label="Close menu" hidden></button>
</div>
```

### 3. Common widgets (copy-paste)

| Widget | Markup |
|---|---|
| Button | `<button class="sak-btn">Save</button>` · variants: `outline` `secondary` `danger` `hint` · sizes: `sm` `circle` `block` |
| Field | `<label class="sak-field req"><span>Name</span><input></label>` · add `err` + `.sak-help.err` for errors |
| Pill | `<span class="sak-pill ok">active</span>` · tones: `info` `ok` `bad` `warn` `dark` |
| Tabs | `<div class="sak-tabs"><button class="sak-tab on">Fields</button>…</div>` |
| Table | `.sak-tblwrap` > `table.sak-tbl` · row click: `tr.clickable` |
| Accordion | `.sak-accs` > `.sak-acc.open` > `.sak-acc-h` + `.sak-acc-b` |
| Toast | `<div class="sak-toast">Saved.</div>` · errors: `.sak-toast.err` |

### 4. Overlay / drawer (vanilla)

```html
<div class="sak sak-overlay" id="drawer" hidden>
  <div class="sak-sheet" role="dialog" aria-modal="true" aria-label="New record">
    <div class="sak-sheet-h">
      <strong style="flex:1">New record</strong>
      <button class="sak-btn sm hint" type="button" data-close>✕</button>
    </div>
    <div class="sak-sheet-b">
      <label class="sak-field req"><span>Title</span><input></label>
    </div>
    <div class="sak-sheet-f">
      <button class="sak-btn hint" type="button" data-close>Cancel</button>
      <button class="sak-btn" type="button">Save</button>
    </div>
  </div>
</div>
```

Sizes: default 580 · `sm` 460 · `lg` 700 · `xl` 850. Centered confirm: add `center` on `.sak-overlay`.

### 5. Minimal JS (no framework)

```js
// Mobile sidebar drawer (☰ covers under the open panel — always pair with scrim)
const side = document.getElementById('side');
const scrim = document.getElementById('scrim');
const menu = document.getElementById('menu');
function setSide(open) {
  side.classList.toggle('open', open);
  menu?.setAttribute('aria-expanded', open ? 'true' : 'false');
  if (scrim) { scrim.hidden = !open; scrim.classList.toggle('on', open); }
}
function closeSide() { setSide(false); }
menu?.addEventListener('click', (e) => { e.stopPropagation(); setSide(!side.classList.contains('open')); });
scrim?.addEventListener('click', closeSide);
side?.querySelectorAll('.sak-side-item').forEach((el) => el.addEventListener('click', closeSide));

// Overlay open / close / Esc
const open = (id) => { document.getElementById(id).hidden = false; };
const close = (el) => { el.hidden = true; };
document.querySelectorAll('[data-open]').forEach((b) =>
  b.addEventListener('click', () => open(b.dataset.open)));
document.querySelectorAll('.sak-overlay').forEach((o) => {
  o.addEventListener('click', (e) => { if (e.target === o) close(o); });
  o.querySelectorAll('[data-close]').forEach((b) =>
    b.addEventListener('click', () => close(o)));
});
document.addEventListener('keydown', (e) => {
  if (e.key !== 'Escape') return;
  closeSide();
  document.querySelectorAll('.sak-overlay:not([hidden])').forEach(close);
});

// Accordion + tabs
document.querySelectorAll('.sak-acc-h').forEach((h) => {
  h.addEventListener('click', () => {
    const acc = h.parentElement;
    const body = acc.querySelector('.sak-acc-b');
    const on = acc.classList.toggle('open');
    if (body) body.hidden = !on;
  });
});
document.querySelectorAll('.sak-tab').forEach((t) => {
  t.addEventListener('click', () => {
    t.parentElement.querySelectorAll('.sak-tab').forEach((x) => x.classList.remove('on'));
    t.classList.add('on');
  });
});
```

See `demo/index.html` for a full working vanilla page (open in a browser, no server required).

### 6. Theming without a framework

```html
<html data-theme="dark">  <!-- or "light" to force light -->
```

Or override tokens in your own CSS after the kit:

```css
:root {
  --primary: #0b1f33;
  --success: #2f9e77;
}
```

## What's inside

| File | What |
|---|---|
| `src/tokens.css` | Color, type, spacing, radius, motion tokens + light/dark |
| `src/components.css` | All widgets: buttons, fields, pills, tabs, tables, shell, overlay, toast, dropdown, tooltip, skeleton, empty state |
| `src/react/index.js` | Optional React wrappers (JSX — needs a bundler) |
| `demo/index.html` | Static showcase — open in a browser, no server needed |
| `SKILL.md` | Agent skill: when/how to apply this kit |

## Design DNA (the rules)

- **Shell:** 75px icon rail → 235px contextual sidebar → fluid content (`25px 30px` padding).
- **Inputs are filled slabs:** label + input share `--alt1`; focus deepens to `--alt2`, label turns dark.
- **Buttons:** 40px, 600 weight, 4px radius. Primary = filled dark; Outline = 2px currentColor; Secondary = grey wash.
- **Tables:** 56px rows, hint-grey 600 headers, whole-row click, sticky select/action columns.
- **Overlays:** 580px right sheet for all create/edit; centered popup only for confirms.
- **Motion:** 150ms base, 70ms tap, 250ms entrance. Toasts + bulkbar fly up.
- **Type:** Source Sans 3 (UI) + Ubuntu Mono (code/IDs). Titles calm, not shouty.
- **Mobile (≤720px):** icon rail becomes a **bottom tab bar**; page sidebar is a left drawer (close via ☰ toggle, `.sak-scrim`, Esc, or choosing an item); sheets go full-width.

## Theming

Override any token; dark mode flips automatically via `prefers-color-scheme` or `data-theme="dark"` on `<html>`.
