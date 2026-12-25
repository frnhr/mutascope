// The main window: the servers, and the syncs of the selected one, or the page
// of one sync.

const title = document.getElementById("title");
const address = document.getElementById("address");
const everything = document.getElementById("everything");
const serverSection = document.getElementById("server-section");
const servers = document.getElementById("servers");
const syncs = document.getElementById("syncs");
const syncPage = document.getElementById("sync-page");
const back = document.getElementById("back");
const message = document.getElementById("message");
const mutagen = document.getElementById("mutagen");

// selected is the ID of the server shown, or null for all syncs.
let selected = null;
// opened is the ID of the sync whose page is shown, or null for the list.
let opened = null;
// latest is the view on the screen.
let latest = null;

function show(server, sync = null) {
  selected = server;
  opened = sync;
  if (latest) {
    draw(latest);
  }
  document.querySelector("main").scrollTop = 0;
}

// entry draws a line of the sidebar, for a server or, without one, for all.
function entry(server, state, count, current) {
  const item = make("entry");
  const id = server ? server.id : null;
  const button = item.firstElementChild;
  item.dataset.key = id ?? "";
  button.dataset.state = state;
  button.setAttribute("aria-current", current);
  button.addEventListener("click", () => show(id));
  button.querySelector(".name").textContent = server ? server.name : "All syncs";
  button.querySelector(".number").textContent = count;
  return item;
}

// link draws a session: its two places, and the direction between them. known
// is the ID of the server that goes without saying, unless it has both places.
function link(session, known) {
  const item = make("link");
  item.dataset.state = session.state;
  const [alpha, beta] = item.querySelectorAll(".path");
  const unsaid = session.alpha.serverId === session.beta.serverId ? null : known;
  setPath(alpha, placeText(session.alpha, unsaid));
  setPath(beta, placeText(session.beta, unsaid));
  item.querySelector("path").setAttribute("d", `M1 4.5H39${arrowHeads(session, 40, 4.5)}`);
  item.querySelector("svg").setAttribute("aria-label", session.oneWay ? "one way" : "both ways");
  return item;
}

function syncItem(sync, known) {
  const item = make("sync");
  const button = item.firstElementChild;
  item.dataset.key = sync.id;
  button.dataset.state = sync.state;
  button.addEventListener("click", () => show(selected, sync.id));
  item.querySelector(".name").textContent = sync.name;
  item.querySelector(".detail").textContent = sync.detail || sync.state;
  item.querySelector(".links").replaceChildren(...sync.sessions.map((session) => link(session, known)));
  return item;
}

// successor is the ID of the selected server in another view. A server gets
// another ID when its SSH configuration has been read, or has changed. It is
// then where one of its sessions now is.
function successor(view) {
  if (!latest || view.servers.some((server) => server.id === selected)) {
    return selected;
  }
  const sessions = new Map(view.syncs.flatMap((sync) => sync.sessions).map((session) => [session.id, session]));
  for (const before of latest.syncs.flatMap((sync) => sync.sessions)) {
    const after = sessions.get(before.id);
    const side = ["alpha", "beta"].find((name) => before[name].serverId === selected);
    if (after && side) {
      return after[side].serverId;
    }
  }
  return null;
}

function draw(view) {
  // A server without syncs is not listed any more, and a terminated sync has
  // no page.
  const wanted = successor(view);
  const server = view.servers.find((item) => item.id === wanted) ?? null;
  const known = server ? server.id : null;
  const sync = view.syncs.find((item) => item.id === opened) ?? null;
  const place = server ? server.name : "All syncs";
  const all = entry(null, view.state, view.syncs.length, !server);
  const entries = view.servers.map((item) => entry(item, item.state, item.count, item === server));
  const listed = sync ? [] : view.syncs.filter((item) => !server || item.servers.includes(known));
  const items = listed.map((item) => syncItem(item, known));
  const sections = sync ? sync.sessions.map((session) => sessionSection(session, sync.sessions.length === 1)) : [];

  latest = view;
  selected = known;
  opened = sync ? sync.id : null;
  back.hidden = !sync;
  back.textContent = place;
  title.textContent = sync ? sync.name : place;
  address.textContent = server && !sync ? server.address : "";
  updateList(everything, [all]);
  updateList(servers, entries);
  serverSection.hidden = entries.length === 0;
  updateList(syncs, items);
  updateList(syncPage, sections);
  message.textContent = messageOf(view);
  message.hidden = message.textContent === "";
  mutagen.textContent = view.mutagen && `Mutagen ${view.mutagen}`;
}

back.addEventListener("click", () => show(selected));
connect(draw, { show: (id) => show(null, id) });
