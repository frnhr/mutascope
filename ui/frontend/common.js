// What the window and the dropdown share.
//
// Text from a view is only ever written with textContent: names, paths and
// error messages come from outside Mutascope.

// make copies the element in a <template>.
function make(template) {
  return document.getElementById(template).content.firstElementChild.cloneNode(true);
}

// A path is shown right to left so that it is cut at its start. The marks
// keep the path itself, with its slashes and dots, in left-to-right order.
// The Go side has escaped any such marks inside the path.
function setPath(element, path) {
  element.textContent = path === "" ? "" : `\u2066${path}\u2069`;
  element.title = path;
}

// placeText names one side of a session. The server is left out if it goes
// without saying: this computer, or the server given as known.
function placeText(place, known = null) {
  return place.local || place.server === known ? place.path : `${place.server}:${place.path}`;
}

// replaceItems shows other items in a list and keeps the keyboard focus on the
// button it was on, by the button's data-key.
function replaceItems(list, items) {
  const key = list.contains(document.activeElement) ? document.activeElement.dataset.key : undefined;
  list.replaceChildren(...items);
  if (key !== undefined) {
    const buttons = [...list.querySelectorAll("[data-key]")];
    buttons.find((button) => button.dataset.key === key)?.focus({ preventScroll: true });
  }
}

// messageOf is the text to show instead of syncs, or "" if there are syncs.
function messageOf(view) {
  return view.message || (view.syncs.length === 0 ? "No syncs" : "");
}

// emit sends an event to the Go side. It is replaced by connect.
let emit = () => {};

// connect draws every view that the Go side sends. The JSON form of a view is
// defined in view.go.
//
// draw must build everything first and show it last, so that a failure cannot
// leave half of an old view on the screen.
async function connect(draw) {
  // For looking at the design in a browser: open the page with ?preview
  if (new URLSearchParams(location.search).has("preview")) {
    draw(sample);
    return;
  }

  const drawUnavailable = (reason) => {
    draw({ state: "unavailable", message: String(reason), mutagen: "", counts: [], servers: [], syncs: [] });
  };
  // Whether a view from the Go side is on the screen.
  let showingView = false;
  try {
    const wails = await import("/wails/runtime.js");
    emit = (name, data) => wails.Events.Emit(name, data).catch(() => {});
    wails.Events.On("view", (event) => {
      try {
        draw(event.data);
        showingView = true;
      } catch (error) {
        // Shown here and logged by the Go side: a view that cannot be drawn
        // must not look like a current one.
        showingView = false;
        drawUnavailable(error);
        emit("failed", String(error));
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
