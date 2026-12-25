// The main window: the servers, and the syncs of the selected one.

const title = document.getElementById("title");
const address = document.getElementById("address");
const everything = document.getElementById("everything");
const serverSection = document.getElementById("server-section");
const servers = document.getElementById("servers");
const syncs = document.getElementById("syncs");
const message = document.getElementById("message");
const mutagen = document.getElementById("mutagen");

const oneWayArrow = "M1 4.5H39M35.5 1L39 4.5L35.5 8";
const twoWayArrow = `${oneWayArrow}M4.5 1L1 4.5L4.5 8`;

// selected is the ID of the server shown, or null for all syncs.
let selected = null;
// latest is the view on the screen.
let latest = null;

function select(server) {
  selected = server;
  draw(latest);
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
  button.addEventListener("click", () => select(id));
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
  item.querySelector("path").setAttribute("d", session.oneWay ? oneWayArrow : twoWayArrow);
  item.querySelector("svg").setAttribute("aria-label", session.oneWay ? "one way" : "both ways");
  return item;
}

function syncItem(sync, known) {
  const item = make("sync");
  item.dataset.key = sync.id;
  item.dataset.state = sync.state;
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
  // A server without syncs is not listed any more.
  const wanted = successor(view);
  const server = view.servers.find((item) => item.id === wanted) ?? null;
  const known = server ? server.id : null;
  const all = entry(null, view.state, view.syncs.length, !server);
  const entries = view.servers.map((item) => entry(item, item.state, item.count, item === server));
  const listed = view.syncs.filter((sync) => !server || sync.servers.includes(known));
  const items = listed.map((sync) => syncItem(sync, known));

  latest = view;
  selected = known;
  title.textContent = server ? server.name : "All syncs";
  address.textContent = server ? server.address : "";
  updateList(everything, [all]);
  updateList(servers, entries);
  serverSection.hidden = entries.length === 0;
  updateList(syncs, items);
  message.textContent = messageOf(view);
  message.hidden = message.textContent === "";
  mutagen.textContent = view.mutagen && `Mutagen ${view.mutagen}`;
}

connect(draw);
