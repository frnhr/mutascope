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
// without saying: this computer, or the server whose ID is given as known.
function placeText(place, known = null) {
  return place.local || place.serverId === known ? place.path : `${place.server}:${place.path}`;
}

// arrowHeads are the ends of the line that stands for a session, which is
// length wide.
function arrowHeads(session, length, middle) {
  const head = (from, to) => `M${from} ${middle - 3.5}L${to} ${middle}L${from} ${middle + 3.5}`;
  return head(length - 4.5, length - 1) + (session.oneWay ? "" : head(4.5, 1));
}

// sizeText writes a number of bytes in the unit that fits.
function sizeText(bytes) {
  const units = ["bytes", "kB", "MB", "GB", "TB"];
  let unit = 0;
  while (bytes >= 999.5 && unit < units.length - 1) {
    bytes /= 1000;
    unit++;
  }
  const digits = unit > 0 && bytes < 9.95 ? 1 : 0;
  return `${bytes.toLocaleString("en", { maximumFractionDigits: digits })} ${units[unit]}`;
}

// updateList shows items in a list. An item that is there already, by its
// data-key, is changed in place instead of replaced. Views can arrive several
// times a second, and replacing a button that is being pressed would swallow
// the click.
function updateList(list, items) {
  const focused = document.activeElement;
  const known = new Map([...list.children].map((item) => [item.dataset.key, item]));
  items.forEach((item, position) => {
    const current = known.get(item.dataset.key);
    if (current) {
      known.delete(item.dataset.key);
      change(current, item);
    }
    const shown = current ?? item;
    if (list.children[position] !== shown) {
      list.insertBefore(shown, list.children[position] ?? null);
    }
  });
  known.forEach((item) => item.remove());
  // An item that has moved has lost the focus.
  if (focused !== document.activeElement && list.contains(focused)) {
    focused.focus({ preventScroll: true });
  }
}

// change makes an element look like another one of the same kind. It keeps the
// element and its event listeners, and as much of its content as it can.
function change(element, wanted) {
  for (const { name } of [...element.attributes]) {
    if (!wanted.hasAttribute(name)) {
      element.removeAttribute(name);
    }
  }
  for (const { name, value } of wanted.attributes) {
    if (element.getAttribute(name) !== value) {
      element.setAttribute(name, value);
    }
  }
  const nodes = [...element.childNodes];
  [...wanted.childNodes].forEach((node, position) => {
    const current = nodes[position];
    if (!current) {
      element.append(node);
    } else if (current.nodeName !== node.nodeName) {
      current.replaceWith(node);
    } else if (node.nodeType === Node.ELEMENT_NODE) {
      change(current, node);
    } else if (current.data !== node.data) {
      current.data = node.data;
    }
  });
  nodes.slice(wanted.childNodes.length).forEach((node) => node.remove());
}

// messageOf is the text to show instead of syncs, or "" if there are syncs.
function messageOf(view) {
  return view.message || (view.syncs.length === 0 ? "No syncs" : "");
}

// drawnSyncs is the list of syncs as it is on the page, for the desktop test.
function drawnSyncs() {
  const text = (item, part) => item.querySelector(part)?.textContent;
  return [...document.querySelectorAll("#syncs > li")].map((item) => `${text(item, ".name")}=${text(item, ".detail")}`).join(" ");
}

// emit sends an event to the Go side. It is replaced by connect.
let emit = () => {};

// connect draws every view that the Go side sends. The JSON form of a view is
// defined in view.go.
//
// handlers are functions for other events from the Go side, by event name.
//
// draw must build everything first and show it last, so that a failure cannot
// leave half of an old view on the screen.
async function connect(draw, handlers = {}) {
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
        emit("drawn", `${location.pathname} ${drawnSyncs()}`);
      } catch (error) {
        // Shown here and logged by the Go side: a view that cannot be drawn
        // must not look like a current one.
        showingView = false;
        drawUnavailable(error);
        emit("failed", String(error));
      }
    });
    for (const [name, handle] of Object.entries(handlers)) {
      wails.Events.On(name, (event) => handle(event.data));
    }
    await wails.Events.Emit("ready", location.pathname);
  } catch (error) {
    // Asking for the view can fail after a view has arrived anyway. A view
    // on the screen is not replaced by that failure.
    if (!showingView) {
      drawUnavailable(error);
    }
  }
}
