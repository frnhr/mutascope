// The page of one sync in the main window: each of its sessions in full.

// contents says what Mutagen found in a place.
function contents(place, session) {
  if (place.scanned) {
    const files = place.files === 1 ? "1 file" : `${place.files.toLocaleString("en")} files`;
    return `${files}, ${sizeText(place.size)}`;
  }
  if (session.state === "paused") {
    return "";
  }
  return place.connected ? "Connected" : "Not connected";
}

function setPlace(element, place, session) {
  element.querySelector("strong").textContent = place.server;
  setPath(element.querySelector(".path"), place.path);
  element.querySelector(".contents").textContent = contents(place, session);
}

// setFindings lists paths. The daemon names only the first ones.
function setFindings(element, findings) {
  const item = (name, text) => {
    const line = make("finding");
    line.querySelector(".name").textContent = name;
    line.querySelector(".text").textContent = text;
    return line;
  };
  const items = findings.named.map((found) => item(found.path, found.text));
  if (findings.total > findings.named.length) {
    items.push(item(`${(findings.total - findings.named.length).toLocaleString("en")} more`, ""));
  }
  element.querySelector("ul").replaceChildren(...items);
  element.hidden = findings.total === 0;
}

function sessionSection(session, alone) {
  const section = make("session");
  const part = (selector) => section.querySelector(selector);
  section.dataset.key = session.id;
  section.dataset.state = session.state;
  part("h2").textContent = session.name;
  part("h2").hidden = alone;

  setPlace(part(".alpha"), session.alpha, session);
  setPlace(part(".beta"), session.beta, session);
  part(".wire").setAttribute("d", `M1 32H62M128 32H189${arrowHeads(session, 190, 32)}`);
  part("svg").setAttribute("aria-label", session.oneWay ? "one way" : "both ways");
  part(".state").textContent = session.state;
  part(".activity").textContent = session.activity;

  part(".error p").textContent = session.error;
  part(".error").hidden = session.error === "";
  setFindings(part(".conflicts"), session.conflicts);
  setFindings(part(".problems"), session.problems);

  const rules = session.ignores.map((rule) => {
    const item = document.createElement("li");
    item.textContent = rule;
    return item;
  });
  part(".ignored ul").replaceChildren(...rules);
  part(".ignored").hidden = rules.length === 0;
  part(".facts").textContent = session.facts.join(", ");
  return section;
}
