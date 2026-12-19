// Draws the view that the Go side sends. The JSON form of a view is defined
// in view.go.
//
// Text from a view is only ever written with textContent: names, paths and
// error messages come from outside Mutascope.

const summaryMark = document.getElementById("summary-mark");
const summaryState = document.getElementById("summary-state");
const counts = document.getElementById("counts");
const sessions = document.getElementById("sessions");
const message = document.getElementById("message");
const countTemplate = document.getElementById("count");
const sessionTemplate = document.getElementById("session");

// draw builds the whole view first and shows it last, so that a failure
// cannot leave half of an old view on the screen.
function draw(view) {
  const countItems = view.counts.map((group) => {
    const item = countTemplate.content.firstElementChild.cloneNode(true);
    item.dataset.state = group.state;
    item.title = group.state;
    item.setAttribute("aria-label", `${group.count} ${group.state}`);
    item.querySelector(".number").textContent = group.count;
    return item;
  });

  const sessionRows = view.sessions.map((session) => {
    const row = sessionTemplate.content.firstElementChild.cloneNode(true);
    row.dataset.state = session.state;
    row.querySelector(".name").textContent = session.name;
    row.querySelector(".state").textContent = session.state;
    setPath(row.querySelector(".alpha"), session.alpha);
    setPath(row.querySelector(".beta"), session.beta);
    row.querySelector(".detail").textContent = session.detail;
    return row;
  });

  const text = view.message || (view.sessions.length === 0 ? "No sessions" : "");

  document.querySelector("header").dataset.state = view.state;
  summaryState.textContent = view.state;
  counts.replaceChildren(...countItems);
  sessions.replaceChildren(...sessionRows);
  message.textContent = text;
  message.hidden = text === "";
}

function drawUnavailable(reason) {
  draw({ state: "unavailable", message: String(reason), counts: [], sessions: [] });
}

// A path is shown right to left so that it is cut at its start. The marks
// keep the path itself, with its slashes and dots, in left-to-right order.
// The Go side has escaped any such marks inside the path.
function setPath(element, path) {
  element.textContent = path === "" ? "" : `\u2066${path}\u2069`;
  element.title = path;
}

// A view for looking at the design in a browser: open index.html?preview
const preview = {
  state: "problem",
  message: "",
  counts: [
    { state: "problem", count: 1 },
    { state: "connecting", count: 1 },
    { state: "syncing", count: 1 },
    { state: "idle", count: 2 },
    { state: "paused", count: 1 },
  ],
  sessions: [
    { name: "web", state: "problem", alpha: "/Users/dev/projects/web", beta: "dev@example.com:/srv/web", detail: "1 conflict; 2 problems" },
    { name: "far", state: "connecting", alpha: "/Users/dev/projects/far", beta: "dev@far.example.com:/srv/far", detail: "connecting-beta" },
    { name: "api", state: "syncing", alpha: "/Users/dev/projects/api", beta: "dev@example.com:/srv/api", detail: "staging-beta 7/20 files" },
    { name: "docs", state: "idle", alpha: "/Users/dev/projects/documentation/handbook/current", beta: "dev@example.com:/srv/documentation/handbook/current", detail: "" },
    { name: "notes", state: "idle", alpha: "/Users/dev/notes", beta: "dev@example.com:/home/dev/notes", detail: "" },
    { name: "old", state: "paused", alpha: "/Users/dev/projects/old", beta: "dev@example.com:/srv/old", detail: "" },
  ],
};

async function start() {
  if (new URLSearchParams(location.search).has("preview")) {
    draw(preview);
    return;
  }
  // Whether a view from the Go side is on the screen.
  let showingView = false;
  try {
    const wails = await import("/wails/runtime.js");
    wails.Events.On("view", (event) => {
      try {
        draw(event.data);
        showingView = true;
      } catch (error) {
        // Shown here and logged by the Go side: a view that cannot be drawn
        // must not look like a current one.
        showingView = false;
        drawUnavailable(error);
        wails.Events.Emit("failed", String(error)).catch(() => {});
      }
    });
    await wails.Events.Emit("ready");
  } catch (error) {
    // Asking for the view can fail after a view has arrived anyway. A view
    // on the screen is not replaced by that failure.
    if (!showingView) {
      drawUnavailable(error);
    }
  }
}

start();
