// The dropdown of the tray icon: a quick look at all syncs.

const summaryState = document.getElementById("summary-state");
const counts = document.getElementById("counts");
const syncs = document.getElementById("syncs");
const message = document.getElementById("message");

function draw(view) {
  const countItems = view.counts.map((group) => {
    const item = make("count");
    item.dataset.state = group.state;
    item.title = group.state;
    item.setAttribute("aria-label", `${group.count} ${group.state}`);
    item.querySelector(".number").textContent = group.count;
    return item;
  });

  const names = new Map(view.servers.map((server) => [server.id, server.name]));
  const syncItems = view.syncs.map((sync) => {
    const item = make("sync");
    const button = item.firstElementChild;
    item.dataset.key = sync.id;
    button.dataset.state = sync.state;
    button.addEventListener("click", () => emit("open", sync.id));
    button.querySelector(".name").textContent = sync.name;
    button.querySelector(".state").textContent = sync.state;
    const [first] = sync.sessions;
    const several = `${sync.sessions.length} sessions, ${sync.servers.map((id) => names.get(id)).join(", ")}`;
    setPath(button.querySelector(".path"), sync.sessions.length === 1 ? placeText(first.beta) : several);
    button.querySelector(".detail").textContent = sync.detail;
    return item;
  });

  document.querySelector("header").dataset.state = view.state;
  summaryState.textContent = view.state;
  counts.replaceChildren(...countItems);
  updateList(syncs, syncItems);
  message.textContent = messageOf(view);
  message.hidden = message.textContent === "";
}

document.getElementById("open").addEventListener("click", () => emit("open"));
connect(draw);
