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

// selected is the name of the server shown, or null for all syncs.
let selected = null;
// latest is the view on the screen.
let latest = null;

function select(server) {
  selected = server;
  draw(latest);
  document.querySelector("main").scrollTop = 0;
}

function entry(server, name, state, count) {
  const item = make("entry");
  const button = item.firstElementChild;
  button.dataset.state = state;
  button.dataset.key = server ?? "";
  button.setAttribute("aria-current", server === selected);
  button.addEventListener("click", () => select(server));
  button.querySelector(".name").textContent = name;
  button.querySelector(".number").textContent = count;
  return item;
}

// link draws a session: its two places, and the direction between them.
function link(session) {
  const item = make("link");
  item.dataset.state = session.state;
  const [alpha, beta] = item.querySelectorAll(".path");
  setPath(alpha, placeText(session.alpha, selected));
  setPath(beta, placeText(session.beta, selected));
  item.querySelector("path").setAttribute("d", session.oneWay ? oneWayArrow : twoWayArrow);
  item.querySelector("svg").setAttribute("aria-label", session.oneWay ? "one way" : "both ways");
  return item;
}

function syncItem(sync) {
  const item = make("sync");
  item.dataset.state = sync.state;
  item.querySelector(".name").textContent = sync.name;
  item.querySelector(".detail").textContent = sync.detail || sync.state;
  item.querySelector(".links").replaceChildren(...sync.sessions.map(link));
  return item;
}

function draw(view) {
  // A server without syncs is not listed any more.
  const server = view.servers.find((item) => item.name === selected);
  if (!server) {
    selected = null;
  }
  const all = entry(null, "All syncs", view.state, view.syncs.length);
  const entries = view.servers.map((item) => entry(item.name, item.name, item.state, item.count));
  const items = view.syncs.filter((sync) => !server || sync.servers.includes(server.name)).map(syncItem);

  latest = view;
  title.textContent = server ? server.name : "All syncs";
  address.textContent = server ? server.address : "";
  replaceItems(everything, [all]);
  replaceItems(servers, entries);
  serverSection.hidden = entries.length === 0;
  syncs.replaceChildren(...items);
  message.textContent = messageOf(view);
  message.hidden = message.textContent === "";
  mutagen.textContent = view.mutagen && `Mutagen ${view.mutagen}`;
}

connect(draw);
