// A view for looking at the design in a browser; see connect in common.js.
const sample = (() => {
  const here = "This computer";
  const session = (name, state, detail, path, server, remote, oneWay = false, more = {}) => {
    const reached = state !== "connecting" && state !== "paused" && !more.error;
    const found = { connected: reached, scanned: reached, files: 1204, size: 18_400_000 };
    return {
      id: name, name, state, detail, oneWay,
      activity: state === "syncing" || state === "connecting" ? detail : "",
      alpha: { serverId: here, server: here, path, local: true, ...found, connected: state !== "paused" },
      beta: { serverId: server, server, path: remote, local: server === here, ...found },
      error: "",
      conflicts: { total: 0, named: [] },
      problems: { total: 0, named: [] },
      ignores: ["node_modules", ".venv", "__pycache__", "*.pyc", ".DS_Store", "/.tmp/worktrees"],
      facts: [oneWay ? "one-way-safe" : "two-way-safe", "since 19 December 2026"],
      ...more,
    };
  };
  const sync = (id, state, detail, ...sessions) => ({
    id, name: id, state, detail, servers: [...new Set(sessions.map((item) => item.beta.server))], sessions,
  });
  return {
    state: "problem",
    message: "",
    mutagen: "0.18.1",
    counts: [
      { state: "problem", count: 2 },
      { state: "connecting", count: 1 },
      { state: "syncing", count: 1 },
      { state: "idle", count: 2 },
      { state: "paused", count: 1 },
    ],
    servers: [
      { id: "build-box", name: "build-box", address: "dev@build.example.com:2222", state: "problem", count: 2 },
      { id: "web-1", name: "web-1", address: "dev@192.0.2.10", state: "problem", count: 4 },
      { id: here, name: here, address: "", state: "idle", count: 1 },
    ],
    syncs: [
      sync("shop", "problem", "shop-media: 12 conflicts; 1 problem",
        session("shop-media", "problem", "12 conflicts; 1 problem", "~/projects/shop/media", "web-1", "/srv/shop/media", true, {
          conflicts: { total: 12, named: [{ path: "logo.svg", text: "unchanged here, changed on web-1" }, { path: "banners/december", text: "3 changes here, deleted on web-1" }] },
          problems: { total: 1, named: [{ path: "raw/scan.tiff", text: "permission denied, on web-1" }] },
        }),
        session("shop-code", "idle", "", "~/projects/shop", "web-1", "/srv/shop")),
      sync("engine", "problem", "connecting-beta; last error: exceeded allowed entry count",
        session("engine", "problem", "connecting-beta; last error: exceeded allowed entry count", "~/projects/engine", "build-box", "C:\\work\\engine", false, { activity: "connecting-beta", error: "exceeded allowed entry count" })),
      sync("assets", "connecting", "connecting-beta", session("assets", "connecting", "connecting-beta", "~/projects/assets", "build-box", "C:\\work\\assets", true)),
      sync("api", "syncing", "staging-beta 7/20 files", session("api", "syncing", "staging-beta 7/20 files", "~/projects/api", "web-1", "/srv/api")),
      sync("handbook", "idle", "", session("handbook", "idle", "", "~/projects/documentation/handbook/translations/current", "web-1", "/srv/documentation/handbook/translations/current")),
      sync("backup", "idle", "", session("backup", "idle", "", "~/notes", here, "/Volumes/Backup/notes", true)),
      sync("notes", "paused", "", session("notes", "paused", "", "~/notes", "web-1", "/home/dev/notes")),
    ],
  };
})();
