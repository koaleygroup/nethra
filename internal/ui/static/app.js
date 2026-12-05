const types = ["unknown", "computer", "laptop", "desktop", "phone", "tablet", "television", "printer", "router", "access_point", "network_device", "iot", "server", "other"];
const state = {
  page: "devices", filter: "all", query: "", devices: [], events: [], networks: [],
  agents: [], users: [], groups: [], activity: [], hub: false, user: null, current: null,
};

const view = document.getElementById("view");
const summary = document.getElementById("summary");
const side = document.getElementById("side");
const scrim = document.getElementById("scrim");
const menu = document.getElementById("menu");
const loginScreen = document.getElementById("login-screen");
const appShell = document.getElementById("app-shell");
const tokenInput = document.getElementById("token");
const tokenWrap = document.getElementById("token-wrap");
const sessionWrap = document.getElementById("session-wrap");
tokenInput.value = sessionStorage.getItem("nethra.token") || "";
tokenInput.addEventListener("change", () => {
  sessionStorage.setItem("nethra.token", tokenInput.value.trim());
  load();
});

function headers(json) {
  const out = { Accept: "application/json" };
  if (!state.hub) {
    const token = tokenInput.value.trim();
    if (token) out.Authorization = "Bearer " + token;
  }
  if (json) out["Content-Type"] = "application/json";
  return out;
}

async function api(path, options) {
  const opts = Object.assign({ credentials: "include", headers: headers(options && options.body) }, options || {});
  const response = await fetch(path, opts);
  if (response.status === 401) {
    if (state.hub) {
      showLogin("Session expired. Sign in again.");
    } else {
      toast("The API token was rejected.", true);
    }
    throw new Error("unauthorized");
  }
  if (response.status === 204) return null;
  const body = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(body.error || response.statusText);
  return body;
}

function toast(message, err) {
  const node = document.getElementById("toast");
  node.className = "sak-toast" + (err ? " err" : "");
  node.textContent = message;
  node.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { node.hidden = true; }, 2400);
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
}

function when(value) {
  if (!value || value.startsWith("0001")) return "";
  return value.replace("T", " ").replace(/\.\d+Z$/, "Z");
}

function pill(online, label) {
  return `<span class="sak-pill ${online ? "ok" : "bad"}">${esc(label || (online ? "online" : "offline"))}</span>`;
}

function showLogin(message) {
  state.user = null;
  loginScreen.hidden = false;
  appShell.hidden = true;
  const err = document.getElementById("login-error");
  if (message) {
    err.textContent = message;
    err.hidden = false;
  } else {
    err.hidden = true;
  }
}

function showApp() {
  loginScreen.hidden = true;
  appShell.hidden = false;
  tokenWrap.hidden = state.hub;
  sessionWrap.hidden = !state.hub;
  document.getElementById("agents-nav").hidden = !state.hub;
  document.getElementById("users-nav").hidden = !(state.hub && state.user && state.user.role === "admin");
  if (state.user) {
    document.getElementById("session-user").textContent = state.user.username + " · " + state.user.role;
  }
}

function setSide(open) {
  side.classList.toggle("open", open);
  menu.setAttribute("aria-expanded", open ? "true" : "false");
  scrim.hidden = !open;
  scrim.classList.toggle("on", open);
}
menu.addEventListener("click", (event) => { event.stopPropagation(); setSide(!side.classList.contains("open")); });
scrim.addEventListener("click", () => setSide(false));
side.addEventListener("click", (event) => {
  const item = event.target.closest("[data-filter]");
  if (!item) return;
  state.filter = item.dataset.filter;
  side.querySelectorAll(".sak-side-item").forEach((el) => el.classList.toggle("on", el === item));
  setSide(false);
  render();
});

document.querySelectorAll("[data-page]").forEach((button) => {
  button.addEventListener("click", () => {
    state.page = button.dataset.page;
    state.filter = "all";
    document.querySelectorAll("[data-page]").forEach((el) => el.classList.toggle("on", el === button));
    document.getElementById("crumb").textContent = button.title;
    if (state.page === "events") side.dataset.mode = "";
    else if (state.page === "agents" || state.page === "users") setSideNav(button.title, false);
    else setSideNav(button.title, state.page === "devices");
    setSide(false);
    load();
  });
});

function setSideNav(title, filters) {
  side.dataset.mode = title;
  const items = filters ? [["all", "All"], ["online", "Online"], ["offline", "Offline"]] : [["all", "All"]];
  side.innerHTML = `<div class="sak-side-title">${esc(title)}</div>` + items.map(([id, label]) =>
    `<button class="sak-side-item${id === "all" ? " on" : ""}" type="button" data-filter="${id}"><span>●</span><span class="t">${label}</span></button>`).join("");
}

document.getElementById("search").addEventListener("input", (event) => {
  state.query = event.target.value.trim().toLowerCase();
  render();
});

document.getElementById("refresh").addEventListener("click", async () => {
  try {
    await api("/api/v1/discovery/refresh", { method: "POST" });
    toast("Refresh requested.");
    await load();
  } catch (err) { toast(err.message, true); }
});

document.getElementById("theme").addEventListener("click", () => {
  const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("nethra.theme", next);
});
const savedTheme = localStorage.getItem("nethra.theme");
if (savedTheme) document.documentElement.dataset.theme = savedTheme;

document.getElementById("login-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  try {
    const body = await api("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify({
        username: document.getElementById("login-user").value,
        password: document.getElementById("login-pass").value,
      }),
    });
    state.hub = true;
    state.user = body.user;
    showApp();
    await load();
  } catch (err) {
    showLogin(err.message === "unauthorized" ? "Invalid credentials." : err.message);
  }
});

document.getElementById("logout").addEventListener("click", async () => {
  try { await api("/api/v1/auth/logout", { method: "POST" }); } catch (_) { }
  showLogin("");
});

function openOverlay(id) { document.getElementById(id).hidden = false; }
function closeOverlay(node) { node.hidden = true; }
document.querySelectorAll(".sak-overlay").forEach((overlay) => {
  overlay.addEventListener("click", (event) => { if (event.target === overlay) closeOverlay(overlay); });
  overlay.querySelectorAll("[data-close]").forEach((button) => button.addEventListener("click", () => closeOverlay(overlay)));
});
document.addEventListener("keydown", (event) => {
  if (event.key !== "Escape") return;
  setSide(false);
  document.querySelectorAll(".sak-overlay:not([hidden])").forEach(closeOverlay);
});

document.getElementById("copy-key").addEventListener("click", async () => {
  const value = document.getElementById("key-value").textContent;
  try {
    await navigator.clipboard.writeText(value);
    toast("API key copied.");
  } catch (_) {
    toast("Copy failed.", true);
  }
});

function showKey(key) {
  document.getElementById("key-value").textContent = key;
  openOverlay("key-modal");
}

function matches(device) {
  if (state.filter === "online" && !device.is_online) return false;
  if (state.filter === "offline" && device.is_online) return false;
  if (!state.query) return true;
  const haystack = [device.primary_mac, device.hostname, device.display_name, device.group, device.vendor, device.device_type, device.agent_id, ...(device.aliases || []), ...(device.ip_addresses || [])].join(" ").toLowerCase();
  return haystack.includes(state.query);
}

function render() {
  if (state.page === "devices") renderDevices();
  else if (state.page === "events") renderEvents();
  else if (state.page === "networks") renderNetworks();
  else if (state.page === "report") renderReport();
  else if (state.page === "users") renderUsers();
  else renderAgents();
}

function renderDevices() {
  const rows = state.devices.filter(matches);
  summary.textContent = rows.length + " device" + (rows.length === 1 ? "" : "s");
  if (!rows.length) { view.innerHTML = `<div class="empty">No devices match.</div>`; return; }
  view.innerHTML = `<div class="sak-tblwrap"><table class="sak-tbl"><thead><tr><th>MAC</th><th>Hostname</th><th>Type</th><th>State</th><th>IP</th></tr></thead><tbody>
    ${rows.map((device, index) => `<tr class="clickable" data-index="${index}"><td class="mono">${esc(device.primary_mac)}</td><td>${esc(device.display_name || device.hostname || "")}</td><td>${esc(device.device_type)}</td><td>${pill(device.is_online, device.state)}</td><td class="mono">${esc((device.ip_addresses || []).join(", "))}</td></tr>`).join("")}
  </tbody></table></div>`;
  view.querySelectorAll("tr.clickable").forEach((row) => row.addEventListener("click", () => openDevice(rows[Number(row.dataset.index)])));
}

function renderEvents() {
  const rows = state.events.filter((event) => {
    if (state.filter !== "all" && event.type !== state.filter) return false;
    if (!state.query) return true;
    return (event.type + " " + event.device_id).toLowerCase().includes(state.query);
  });
  summary.textContent = rows.length + " event" + (rows.length === 1 ? "" : "s");
  if (!rows.length) { view.innerHTML = `<div class="empty">No events.</div>`; return; }
  view.innerHTML = `<div class="sak-tblwrap"><table class="sak-tbl"><thead><tr><th>Time</th><th>Type</th><th>Device</th></tr></thead><tbody>
    ${rows.map((event) => `<tr><td class="mono">${esc(when(event.timestamp))}</td><td>${esc(event.type)}</td><td class="mono">${esc(event.device_id || "")}</td></tr>`).join("")}
  </tbody></table></div>`;
}

function renderNetworks() {
  const rows = state.networks.filter((item) => !state.query || (item.name + " " + item.mac_address).toLowerCase().includes(state.query));
  summary.textContent = rows.length + " interface" + (rows.length === 1 ? "" : "s");
  if (!rows.length) { view.innerHTML = `<div class="empty">No interfaces recorded yet.</div>`; return; }
  view.innerHTML = `<div class="sak-tblwrap"><table class="sak-tbl"><thead><tr><th>Name</th><th>MAC</th><th>State</th><th>Last seen</th></tr></thead><tbody>
    ${rows.map((item) => `<tr><td>${esc(item.name)}</td><td class="mono">${esc(item.mac_address || "")}</td><td>${pill(item.is_active, item.is_active ? "active" : "down")}</td><td class="mono">${esc(when(item.last_seen))}</td></tr>`).join("")}
  </tbody></table></div>`;
}

function renderReport() {
  const groups = state.groups.filter((group) => !state.query || group.name.toLowerCase().includes(state.query) || (group.devices || []).some((device) => matches(device)));
  const activity = state.activity || [];
  const deviceCount = groups.reduce((sum, group) => sum + (group.devices || []).length, 0);
  summary.textContent = groups.length + " network" + (groups.length === 1 ? "" : "s") + " · " + deviceCount + " placement" + (deviceCount === 1 ? "" : "s");
  const groupHTML = groups.length ? groups.map((group) => `<section style="margin-bottom:18px"><h2 style="font-size:15px;margin:0 0 8px">${esc(group.name)}</h2><div class="sak-tblwrap"><table class="sak-tbl"><thead><tr><th>MAC</th><th>Name</th><th>State</th></tr></thead><tbody>
    ${(group.devices || []).map((device) => `<tr><td class="mono">${esc(device.primary_mac)}</td><td>${esc(device.display_name || device.hostname || "")}</td><td>${pill(device.is_online, device.state)}</td></tr>`).join("")}
  </tbody></table></div></section>`).join("") : `<div class="empty">No devices to place.</div>`;
  const activityHTML = `<h2 style="font-size:15px;margin:18px 0 8px">Activity</h2>` + (activity.length ? `<div class="sak-tblwrap"><table class="sak-tbl"><thead><tr><th>Event</th><th>Count</th></tr></thead><tbody>
    ${activity.map((item) => `<tr><td>${esc(item.type)}</td><td class="mono">${esc(String(item.count))}</td></tr>`).join("")}
  </tbody></table></div>` : `<div class="empty">No events recorded.</div>`);
  view.innerHTML = groupHTML + activityHTML;
}

function renderAgents() {
  const rows = state.agents.filter((agent) => !state.query || (agent.id + " " + agent.name + " " + (agent.location || "")).toLowerCase().includes(state.query));
  summary.textContent = rows.length + " agent" + (rows.length === 1 ? "" : "s");
  const form = `<form id="agent-form" style="margin-bottom:18px;display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));align-items:end">
    <label class="sak-field"><span>Name</span><input id="agent-name" required placeholder="Home lab"></label>
    <label class="sak-field"><span>Location / room</span><input id="agent-location" placeholder="Living room"></label>
    <label class="sak-field"><span>Description</span><input id="agent-desc" placeholder="Optional notes"></label>
    <label class="sak-field"><span>Agent ID</span><input id="agent-id" placeholder="optional stable id"></label>
    <button class="sak-btn" type="submit">Register agent</button>
  </form>`;
  const table = rows.length ? `<div class="sak-tblwrap"><table class="sak-tbl"><thead><tr><th>Name</th><th>ID</th><th>Location</th><th>Version</th><th>Last seen</th><th></th></tr></thead><tbody>
    ${rows.map((agent) => `<tr>
      <td>${esc(agent.name)}</td>
      <td class="mono">${esc(agent.id)}</td>
      <td>${esc(agent.location || "")}</td>
      <td>${esc(agent.version || "")}</td>
      <td class="mono">${esc(when(agent.seen_at))}</td>
      <td><button class="sak-btn outline sm" type="button" data-mint="${esc(agent.id)}">Mint key</button>
          <button class="sak-btn hint sm" type="button" data-open-agent="${esc(agent.id)}">Devices</button></td>
    </tr>`).join("")}
  </tbody></table></div>` : `<div class="empty">No agents yet. Register one to mint a push key.</div>`;
  view.innerHTML = form + table;
  document.getElementById("agent-form").addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const body = await api("/api/v1/agents", {
        method: "POST",
        body: JSON.stringify({
          name: document.getElementById("agent-name").value,
          location: document.getElementById("agent-location").value,
          description: document.getElementById("agent-desc").value,
          id: document.getElementById("agent-id").value,
        }),
      });
      toast("Agent registered.");
      showKey(body.key);
      await load();
    } catch (err) { toast(err.message, true); }
  });
  view.querySelectorAll("[data-mint]").forEach((button) => button.addEventListener("click", async () => {
    try {
      const body = await api("/api/v1/agents/" + encodeURIComponent(button.dataset.mint) + "/tokens", { method: "POST" });
      showKey(body.key);
      toast("New push key minted.");
    } catch (err) { toast(err.message, true); }
  }));
  view.querySelectorAll("[data-open-agent]").forEach((button) => button.addEventListener("click", () => {
    state.page = "devices";
    state.filter = "all";
    state.query = button.dataset.openAgent;
    document.getElementById("search").value = button.dataset.openAgent;
    document.querySelectorAll("[data-page]").forEach((el) => el.classList.toggle("on", el.dataset.page === "devices"));
    document.getElementById("crumb").textContent = "Devices";
    load();
  }));
}

function renderUsers() {
  const rows = state.users.filter((user) => !state.query || (user.username + " " + user.role).toLowerCase().includes(state.query));
  summary.textContent = rows.length + " user" + (rows.length === 1 ? "" : "s");
  const form = `<form id="user-form" style="margin-bottom:18px;display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));align-items:end">
    <label class="sak-field"><span>Username</span><input id="user-name" required></label>
    <label class="sak-field"><span>Password</span><input id="user-pass" type="password" required></label>
    <label class="sak-field"><span>Role</span><select id="user-role"><option value="user">user</option><option value="admin">admin</option></select></label>
    <button class="sak-btn" type="submit">Create user</button>
  </form>
  <form id="bind-form" style="margin-bottom:18px;display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));align-items:end">
    <label class="sak-field"><span>User</span><select id="bind-user">${state.users.map((user) => `<option value="${esc(user.id)}">${esc(user.username)}</option>`).join("")}</select></label>
    <label class="sak-field"><span>Agent</span><select id="bind-agent">${state.agents.map((agent) => `<option value="${esc(agent.id)}">${esc(agent.name)} (${esc(agent.id)})</option>`).join("")}</select></label>
    <button class="sak-btn outline" type="submit">Bind agent</button>
  </form>`;
  const table = rows.length ? `<div class="sak-tblwrap"><table class="sak-tbl"><thead><tr><th>Username</th><th>Role</th><th>Created</th></tr></thead><tbody>
    ${rows.map((user) => `<tr><td>${esc(user.username)}</td><td>${esc(user.role)}</td><td class="mono">${esc(when(user.created_at))}</td></tr>`).join("")}
  </tbody></table></div>` : `<div class="empty">No users.</div>`;
  view.innerHTML = form + table;
  document.getElementById("user-form").addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      await api("/api/v1/users", {
        method: "POST",
        body: JSON.stringify({
          username: document.getElementById("user-name").value,
          password: document.getElementById("user-pass").value,
          role: document.getElementById("user-role").value,
        }),
      });
      toast("User created.");
      await load();
    } catch (err) { toast(err.message, true); }
  });
  document.getElementById("bind-form").addEventListener("submit", async (event) => {
    event.preventDefault();
    const userID = document.getElementById("bind-user").value;
    const agentID = document.getElementById("bind-agent").value;
    if (!userID || !agentID) { toast("Select a user and agent.", true); return; }
    try {
      await api("/api/v1/users/" + encodeURIComponent(userID) + "/agents/" + encodeURIComponent(agentID), { method: "POST" });
      toast("Agent bound to user.");
    } catch (err) { toast(err.message, true); }
  });
}

async function load() {
  try {
    if (state.page === "devices") {
      const body = await api("/api/v1/devices?limit=200");
      state.devices = body.devices || [];
    } else if (state.page === "events") {
      const body = await api("/api/v1/events?limit=200");
      state.events = body.events || [];
      fillEventFilters();
    } else if (state.page === "networks") {
      const body = await api("/api/v1/interfaces");
      state.networks = body.interfaces || [];
    } else if (state.page === "report") {
      const topology = await api("/api/v1/topology");
      const activity = await api("/api/v1/reports/activity");
      state.groups = topology.groups || [];
      state.activity = activity.activity || [];
    } else if (state.page === "users") {
      const users = await api("/api/v1/users");
      const agents = await api("/api/v1/agents");
      state.users = users.users || [];
      state.agents = agents.agents || [];
    } else {
      const body = await api("/api/v1/agents");
      state.agents = body.agents || [];
    }
    render();
  } catch (err) {
    if (err.message === "unauthorized" && state.hub) return;
    summary.textContent = "";
    view.innerHTML = `<div class="empty">${esc(err.message)}</div>`;
  }
}

function fillEventFilters() {
  if (side.dataset.mode === "events") return;
  side.dataset.mode = "events";
  const typesSeen = [...new Set(state.events.map((event) => event.type))];
  side.innerHTML = `<div class="sak-side-title">Events</div>` +
    [`all`, ...typesSeen].map((type) => `<button class="sak-side-item${type === state.filter ? " on" : ""}" type="button" data-filter="${esc(type)}"><span>●</span><span class="t">${esc(type)}</span></button>`).join("");
}

async function openDevice(device) {
  state.current = device;
  document.getElementById("save").hidden = state.hub;
  document.getElementById("delete").hidden = state.hub;
  document.getElementById("drawer-title").textContent = device.display_name || device.hostname || device.primary_mac;
  document.getElementById("drawer-body").innerHTML = `<p class="meta">${esc(device.primary_mac)} · ${esc(device.vendor || "unknown vendor")} · confidence ${Number(device.confidence || 0).toFixed(2)}</p>
    <label class="sak-field"><span>Hostname</span><input id="edit-host" value="${esc(device.hostname || "")}"></label>
    <label class="sak-field"><span>Display name</span><input id="edit-name" value="${esc(device.display_name || "")}"></label>
    <label class="sak-field"><span>Aliases</span><input id="edit-aliases" value="${esc((device.aliases || []).join(", "))}"></label>
    <label class="sak-field"><span>Group</span><input id="edit-group" value="${esc(device.group || "")}"></label>
    <label class="sak-field"><span>Type</span><select id="edit-type">${types.map((type) => `<option${type === device.device_type ? " selected" : ""}>${esc(type)}</option>`).join("")}</select></label>
    <p class="meta">${esc((device.ip_addresses || []).join(", ") || "no addresses")}${device.agent_id ? " · agent " + esc(device.agent_id) : ""}</p>
    <div class="sak-accs">
      <div class="sak-acc open"><button type="button" class="sak-acc-h">Sessions</button><div class="sak-acc-b" id="sessions">Loading…</div></div>
      <div class="sak-acc"><button type="button" class="sak-acc-h">Events</button><div class="sak-acc-b" id="history" hidden>Loading…</div></div>
    </div>`;
  document.querySelectorAll("#drawer .sak-acc-h").forEach((header) => {
    header.addEventListener("click", () => {
      const acc = header.parentElement;
      const body = acc.querySelector(".sak-acc-b");
      const on = acc.classList.toggle("open");
      body.hidden = !on;
    });
  });
  openOverlay("drawer");
  const id = encodeURIComponent(device.id);
  try {
    const sessions = await api("/api/v1/devices/" + id + "/sessions");
    const list = sessions.sessions || [];
    document.getElementById("sessions").innerHTML = list.length ? list.map((session) => `<div>${esc(when(session.connected_at))} → ${esc(when(session.disconnected_at) || "active")}</div>`).join("") : "No sessions.";
    const history = await api("/api/v1/devices/" + id + "/history");
    const events = history.events || [];
    document.getElementById("history").innerHTML = events.length ? events.map((event) => `<div>${esc(when(event.timestamp))} · ${esc(event.type)}</div>`).join("") : "No events.";
  } catch (err) {
    document.getElementById("sessions").textContent = err.message;
  }
}

document.getElementById("save").addEventListener("click", async () => {
  if (!state.current) return;
  try {
    await api("/api/v1/devices/" + encodeURIComponent(state.current.id), {
      method: "PATCH",
      body: JSON.stringify({
        hostname: document.getElementById("edit-host").value,
        display_name: document.getElementById("edit-name").value,
        aliases: document.getElementById("edit-aliases").value,
        group: document.getElementById("edit-group").value,
        device_type: document.getElementById("edit-type").value,
      }),
    });
    toast("Device saved.");
    closeOverlay(document.getElementById("drawer"));
    await load();
  } catch (err) { toast(err.message, true); }
});

document.getElementById("delete").addEventListener("click", () => {
  if (!state.current) return;
  document.getElementById("confirm-text").textContent = "Remove " + (state.current.hostname || state.current.primary_mac) + " from this database?";
  openOverlay("confirm");
});
document.getElementById("confirm-yes").addEventListener("click", async () => {
  if (!state.current) return;
  try {
    await api("/api/v1/devices/" + encodeURIComponent(state.current.id), { method: "DELETE" });
    closeOverlay(document.getElementById("confirm"));
    closeOverlay(document.getElementById("drawer"));
    toast("Device deleted.");
    await load();
  } catch (err) { toast(err.message, true); }
});

async function boot() {
  const me = await fetch("/api/v1/auth/me", { credentials: "include", headers: { Accept: "application/json" } });
  if (me.status === 200) {
    const body = await me.json();
    state.hub = true;
    state.user = body.user;
    showApp();
    await load();
    return;
  }
  if (me.status === 401) {
    state.hub = true;
    showLogin("");
    return;
  }
  // Daemon / older hosts: no hub auth routes.
  state.hub = false;
  showApp();
  await load();
}
boot();
