pragma Singleton
// The panel host's state: which panel is open at each anchor of each screen. Opening a panel at a busy
// anchor replaces the one there; an overlay clears its screen. Every request carries a token, so a late
// close cannot shut the panel that replaced it. Panels hovered open close 350ms after the pointer leaves
// trigger and panel; a click or key pins them. Old panels (Panels.open) and these close each other.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io

Singleton {
    id: root

    // id -> { kind: "drop" | "edge" | "overlay", anchor, keys: "none" | "ondemand" | "exclusive" }
    property var registry: ({})
    // "screen/anchor" -> { id, token, pinned, x, data }
    property var active: ({})
    property int lastToken: 0
    // id -> { trigger: bool, panel: bool }
    property var hover: ({})

    readonly property bool any: Object.keys(active).length > 0

    function focusedScreen(): string {
        return Hyprland.focusedMonitor ? Hyprland.focusedMonitor.name : (Quickshell.screens[0]?.name ?? "");
    }

    function register(id: string, spec: var): void {
        const next = Object.assign({}, registry);
        next[id] = spec;
        registry = next;
    }

    // the open record of id on screen (any screen when empty), or null
    function entry(id: string, screen: string): var {
        for (const key in active) {
            const rec = active[key];
            if (rec.id === id && (screen === "" || key.startsWith(screen + "/")))
                return rec;
        }
        return null;
    }

    function isOpen(id: string, screen: string): bool {
        return entry(id, screen) !== null;
    }

    // opts: { pinned (default true), x: the trigger's centre for a drop under it, data: handed to the body }
    function show(id: string, screen: string, opts: var): int {
        const spec = registry[id];
        if (!spec) {
            console.warn(`Surfaces: no panel named "${id}"`);
            return 0;
        }
        screen = screen || focusedScreen();
        opts = opts || {};
        if (Panels.open !== "")
            Panels.close();
        const next = {};
        for (const key in active) {
            const onScreen = key.startsWith(screen + "/");
            const rec = active[key];
            // an overlay clears its screen; anything else clears an overlay there
            if (onScreen && (spec.kind === "overlay" || registry[rec.id]?.kind === "overlay"))
                continue;
            if (rec.id === id)
                continue;
            next[key] = rec;
        }
        lastToken += 1;
        next[screen + "/" + spec.anchor] = { id: id, token: lastToken, pinned: opts.pinned ?? true, x: opts.x ?? -1, data: opts.data ?? null };
        active = next;
        return lastToken;
    }

    // closes id everywhere; with a token, only if that request is still the one showing
    function hide(id: string, token: int): void {
        const next = {};
        let changed = false;
        for (const key in active) {
            const rec = active[key];
            if (rec.id === id && (!token || rec.token === token)) {
                changed = true;
                continue;
            }
            next[key] = rec;
        }
        if (changed)
            active = next;
    }

    function toggle(id: string, screen: string, opts: var): void {
        screen = screen || focusedScreen();
        const rec = entry(id, screen);
        // a hovered-open panel gets pinned by the click instead of closing under the pointer
        if (rec && !rec.pinned)
            pin(id);
        else if (rec)
            hide(id, 0);
        else
            show(id, screen, opts);
    }

    function pin(id: string): void {
        const next = Object.assign({}, active);
        for (const key in next)
            if (next[key].id === id)
                next[key] = Object.assign({}, next[key], { pinned: true });
        active = next;
    }

    function closeScreen(screen: string): void {
        const next = {};
        for (const key in active)
            if (!key.startsWith(screen + "/"))
                next[key] = active[key];
        active = next;
    }

    function closeAll(): void {
        if (any)
            active = {};
    }

    // ---- hover open
    function hoverTrigger(id: string, screen: string, hovered: bool, opts: var): void {
        setHover(id, "trigger", hovered);
        if (hovered && !isOpen(id, screen))
            show(id, screen, Object.assign({}, opts || {}, { pinned: false }));
    }

    function hoverPanel(id: string, hovered: bool): void {
        setHover(id, "panel", hovered);
    }

    function setHover(id: string, part: string, value: bool): void {
        const next = Object.assign({}, hover);
        next[id] = Object.assign({ trigger: false, panel: false }, next[id] || {});
        next[id][part] = value;
        hover = next;
        closer.restart();
    }

    Timer {
        id: closer
        interval: 350
        onTriggered: {
            for (const key in root.active) {
                const rec = root.active[key];
                const h = root.hover[rec.id] || {};
                if (!rec.pinned && !h.trigger && !h.panel)
                    root.hide(rec.id, rec.token);
            }
        }
    }

    // ---- what closes panels besides Escape and a click outside
    Connections {
        target: Panels
        function onOpenChanged() {
            if (Panels.open !== "")
                root.closeAll();
        }
    }

    Connections {
        target: Hyprland
        function onRawEvent(event) {
            if (!root.any)
                return;
            // a window going fullscreen or a workspace change takes the panels away
            if ((event.name === "fullscreen" && event.data === "1") || event.name === "workspacev2")
                root.closeAll();
        }
    }

    IpcHandler {
        target: "surfaces"
        function toggle(id: string): void { root.toggle(id, "", {}); }
        function show(id: string): void { root.show(id, "", {}); }
        function hide(id: string): void { root.hide(id, 0); }
        function closeAll(): void { root.closeAll(); }
        function list(): string { return JSON.stringify({ registered: Object.keys(root.registry), open: root.active }); }
    }
}
