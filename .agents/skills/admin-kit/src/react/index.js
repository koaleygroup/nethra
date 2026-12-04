export function Btn({ variant = '', size = '', className = '', ...p }) {
  return <button className={`sak-btn ${variant} ${size} ${className}`.trim()} {...p} />;
}

export function Field({ label, required, help, error, children, ...p }) {
  return (
    <label className={`sak-field${required ? ' req' : ''}${error ? ' err' : ''}`}>
      {label && <span>{label}</span>}
      {children ?? <input {...p} />}
      {(error || help) && <div className={`sak-help${error ? ' err' : ''}`}>{error || help}</div>}
    </label>
  );
}

export function Area({ label, required, help, error, ...p }) {
  return <Field label={label} required={required} help={help} error={error}><textarea {...p} /></Field>;
}

export function Toggle({ checked, onChange, label, ...p }) {
  return (
    <span
      className="sak-toggle" role="switch" tabIndex={0}
      aria-checked={!!checked}
      onClick={() => onChange?.(!checked)}
      onKeyDown={(e) => { if (e.key === ' ' || e.key === 'Enter') { e.preventDefault(); onChange?.(!checked); } }}
      {...p}
    >
      <span className="tr"><span className="th" /></span>
      {label && <span>{label}</span>}
    </span>
  );
}

export function Pill({ tone = '', ...p }) {
  return <span className={`sak-pill ${tone}`.trim()} {...p} />;
}

export function Tabs({ items, value, onChange }) {
  return (
    <div className="sak-tabs" role="tablist">
      {items.map((t) => (
        <button key={t.key} role="tab" aria-selected={value === t.key}
          className={`sak-tab${value === t.key ? ' on' : ''}`}
          onClick={() => onChange?.(t.key)}>{t.label}</button>
      ))}
    </div>
  );
}

export function Shell({
  rail, sidebar, crumbs = [], actions, children, footer,
  sideOpen = false, onSideOpenChange, menuLabel = '☰ Menu',
}) {
  const setOpen = (next) => onSideOpenChange?.(next);
  return (
    <div className="sak sak-layout">
      <aside className="sak-rail">{rail}</aside>
      {sidebar && (
        <aside className={`sak-side${sideOpen ? ' open' : ''}`} id="sak-side">{sidebar}</aside>
      )}
      <main className="sak-main">
        {sidebar && (
          <button
            type="button"
            className="sak-btn secondary sm sak-menu-btn"
            aria-expanded={!!sideOpen}
            aria-controls="sak-side"
            onClick={() => setOpen(!sideOpen)}
          >
            {menuLabel}
          </button>
        )}
        {!!crumbs.length && (
          <nav className="sak-crumbs">{crumbs.map((c) => <span key={c} className="c">{c}</span>)}</nav>
        )}
        {actions && <div className="sak-head"><span style={{ flex: 1 }} /><span className="sp">{actions}</span></div>}
        {children}
        {footer && <div className="sak-foot">{footer}</div>}
      </main>
      {sidebar && (
        <button
          type="button"
          className={`sak-scrim${sideOpen ? ' on' : ''}`}
          hidden={!sideOpen}
          aria-label="Close menu"
          onClick={() => setOpen(false)}
        />
      )}
    </div>
  );
}

export function SideTitle({ children }) { return <div className="sak-side-title">{children}</div>; }
export function SideItem({ active, icon, children, ...p }) {
  return <button className={`sak-side-item${active ? ' on' : ''}`} {...p}><span>{icon}</span><span className="t">{children}</span></button>;
}
export function RailItem({ active, children, ...p }) {
  return <button className={`sak-rail-item${active ? ' on' : ''}`} {...p}>{children}</button>;
}

export function Panel({ ...p }) { return <div className="sak-panel" {...p} />; }

export function DataTable({ columns, rows, onRow, empty = 'No records found.' }) {
  if (!rows?.length) return <div className="sak-empty"><div className="ic">◍</div><div>{empty}</div></div>;
  return (
    <div className="sak-tblwrap">
      <table className="sak-tbl">
        <thead><tr>{columns.map((c) => <th key={c.key} className={c.align === 'right' ? 'r' : ''}>{c.title}</th>)}</tr></thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={r.id ?? i} className={onRow ? 'clickable' : ''} tabIndex={onRow ? 0 : undefined}
              onClick={() => onRow?.(r)}
              onKeyDown={(e) => { if (onRow && e.key === 'Enter') onRow(r); }}>
              {columns.map((c) => <td key={c.key} className={c.mono ? 'mono' : ''}>{c.render ? c.render(r) : r[c.key]}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function SearchBar({ value, onChange, onSubmit, placeholder = 'Search or filter…' }) {
  return (
    <form className="sak-search" onSubmit={(e) => { e.preventDefault(); onSubmit?.(value); }}>
      <label className="sak-field" style={{ margin: 0, flex: 1 }}>
        <span>Filter</span>
        <input value={value ?? ''} onChange={(e) => onChange?.(e.target.value)} placeholder={placeholder} />
      </label>
      <Btn className="secondary" type="submit">Search</Btn>
    </form>
  );
}

export function BulkBar({ count, onReset, onDelete }) {
  if (!count) return null;
  return (
    <div className="sak-bulk">
      <span>Selected <strong>{count}</strong></span>
      <Btn size="sm" variant="hint" onClick={onReset}>Reset</Btn>
      <span style={{ flex: 1 }} />
      <Btn size="sm" variant="danger" onClick={onDelete}>Delete selected</Btn>
    </div>
  );
}

export function Overlay({ title, onClose, footer, children, open, size = '', centered = false, colored = false }) {
  if (!open) return null;
  return (
    <div className={`sak sak-overlay${centered ? ' center' : ''}`} onClick={onClose}>
      <div className={`sak-sheet ${size}${colored ? ' colored' : ''}`.trim()} onClick={(e) => e.stopPropagation()} role="dialog" aria-modal="true" aria-label={title}>
        <div className="sak-sheet-h"><strong style={{ flex: 1 }}>{title}</strong><Btn size="sm" variant="hint" onClick={onClose}>✕</Btn></div>
        <div className="sak-sheet-b">{children}</div>
        {footer && <div className="sak-sheet-f">{footer}</div>}
      </div>
    </div>
  );
}

export function Confirm({ open, text, busy, onYes, onNo }) {
  return (
    <Overlay open={open} centered size="sm" title="" onClose={onNo}
      footer={<><Btn variant="hint" disabled={busy} onClick={onNo}>No</Btn><Btn variant="danger" loading={busy} onClick={onYes}>Yes</Btn></>}>
      <h4 className="sak-confirm-t">{text}</h4>
    </Overlay>
  );
}

export function Accordion({ title, icon, open, onToggle, children }) {
  return (
    <div className={`sak-acc${open ? ' open' : ''}`}>
      <button type="button" className="sak-acc-h" aria-expanded={!!open} onClick={onToggle}>
        {icon && <span>{icon}</span>}<span style={{ flex: 1, textAlign: 'left' }}>{title}</span>
      </button>
      {open && <div className="sak-acc-b">{children}</div>}
    </div>
  );
}

export function Accordions({ children }) { return <div className="sak-accs">{children}</div>; }

export function Toast({ error, children }) {
  return <div className={`sak-toast${error ? ' err' : ''}`}>{children}</div>;
}

export function Empty({ icon = '◍', title, action }) {
  return <div className="sak-empty"><div className="ic">{icon}</div><h3 style={{ margin: 0 }}>{title}</h3><div>{action}</div></div>;
}

export function Skeleton({ n = 3 }) {
  return <div style={{ display: 'grid', gap: 8 }}>{Array.from({ length: n }).map((_, i) => <div key={i} className="sak-skel" />)}</div>;
}
