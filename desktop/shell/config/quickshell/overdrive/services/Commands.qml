pragma Singleton
// What the launcher's command mode reaches: toggles, panels, session and power, every Settings page and the
// settings on them. Each command: { id, name, sub, words, group, glyph, run(), state() ("" or ON/OFF/…),
// confirm (two presses), stay (the launcher stays open to show the new state) }.
import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Networking

Singleton {
    id: root

    // power-profiles-daemon's current profile; read when the launcher opens
    property string profile: ""
    // [{ page, label, description }] from the Settings pages' rows
    property var settingRows: []

    function refresh() {
        if (!profileGet.running)
            profileGet.running = true;
    }

    readonly property var fixed: [
        // toggles
        { id: "wifi", name: "Wi-Fi", sub: "Turn wireless networking on or off", words: "wireless network internet", group: "TOGGLE", glyph: "\u{f05a9}", stay: true,
            state: () => Networking.wifiEnabled ? "ON" : "OFF", run: () => Networking.wifiEnabled = !Networking.wifiEnabled },
        { id: "bt", name: "Bluetooth", sub: "Turn the Bluetooth adapter on or off", words: "bluetooth adapter", group: "TOGGLE", glyph: "\u{f00af}", stay: true,
            state: () => Bt.adapter ? (Bt.enabled ? "ON" : "OFF") : "NONE", run: () => { if (Bt.adapter) Bt.adapter.enabled = !Bt.adapter.enabled; } },
        { id: "mic", name: "Microphone", sub: "Mute or unmute the default microphone", words: "mic mute input", group: "TOGGLE", glyph: "\u{f036c}", stay: true,
            state: () => Audio.source && Audio.source.audio ? (Audio.source.audio.muted ? "MUTED" : "LIVE") : "NONE", run: () => { if (Audio.source && Audio.source.audio) Audio.source.audio.muted = !Audio.source.audio.muted; } },
        { id: "dnd", name: "Do Not Disturb", sub: "Hold notifications back", words: "dnd silent notifications quiet", group: "TOGGLE", glyph: "\u{f009b}", stay: true,
            state: () => Toggles.dnd ? "ON" : "OFF", run: () => Toggles.dnd = !Toggles.dnd },
        { id: "game", name: "Game Mode", sub: "Turn off effects, bar lights, music visuals and the HUD", words: "game performance", group: "TOGGLE", glyph: "\u{f0297}", stay: true,
            state: () => Toggles.gameMode ? "ON" : "OFF", run: () => Toggles.gameMode = !Toggles.gameMode },
        { id: "awake", name: "Keep Awake", sub: "Stop the screen from locking or sleeping", words: "caffeine idle inhibit sleep", group: "TOGGLE", glyph: "\u{f0176}", stay: true,
            state: () => Toggles.keepAwake ? "ON" : "OFF", run: () => Toggles.keepAwake = !Toggles.keepAwake },
        { id: "redact", name: "Redact", sub: "Mask names, addresses and other private text in the shell", words: "privacy hide screen share streaming", group: "TOGGLE", glyph: "\u{f0209}", stay: true,
            state: () => Toggles.redact ? "ON" : "OFF", run: () => Toggles.redact = !Toggles.redact },
        { id: "vpn", name: "VPN", sub: "Connect or disconnect the default VPN", words: "vpn tunnel wireguard", group: "TOGGLE", glyph: "\u{f0582}", stay: true,
            state: () => Vpn.active !== null ? "ON" : Vpn.unchecked !== null ? "NOT CHECKED" : "OFF", run: () => Vpn.toggle() },
        { id: "night", name: "Night Light", sub: "Turn the warmer evening colours on or off", words: "gammastep redshift blue light warm", group: "TOGGLE", glyph: "\u{f0594}", stay: true,
            state: () => NightLight.busy ? "…" : NightLight.on ? "ON" : "OFF", run: () => NightLight.toggle() },
        { id: "record", name: "Record Screen", sub: "Start or stop a screen recording", words: "record capture video", group: "TOGGLE", glyph: "\u{f044b}",
            state: () => Recorder.recording ? "REC" : "", run: () => Recorder.run([]) },
        { id: "recordSound", name: "Record Screen With Sound", sub: "Start a screen recording with desktop audio", words: "record capture video audio", group: "TOGGLE", glyph: "\u{f044b}",
            state: () => "", run: () => Recorder.run(["--sound"]) },
        { id: "recordRegion", name: "Record Region", sub: "Pick an area of the screen to record", words: "record capture video area", group: "TOGGLE", glyph: "\u{f044b}",
            state: () => "", run: () => Recorder.run(["--region"]) },

        // panels
        { id: "today", name: "Today", sub: "Time, world clocks, calendar, weather and media", words: "dashboard clock calendar weather media", group: "PANEL", glyph: "\u{f00ed}",
            state: () => "", run: () => Panels.toggleDash() },
        { id: "monitor", name: "System Monitor", sub: "CPU, GPU, memory, thermals, power, storage, network, processes", words: "task manager top htop performance processes temperature", group: "PANEL", glyph: "\u{f035b}",
            state: () => "", run: () => Panels.toggleMonitor() },
        { id: "controls", name: "Controls", sub: "Quick toggles, recording and notifications", words: "sidebar quick settings notifications", group: "PANEL", glyph: "\u{f0493}",
            state: () => "", run: () => Panels.toggle("sidebar") },
        { id: "wallpaper", name: "Wallpaper", sub: "Pick a wallpaper", words: "background picker", group: "PANEL", glyph: "\u{f0e09}",
            state: () => "", run: () => Panels.toggle("wallpaper") },
        { id: "keys", name: "Keybindings", sub: "The cheat sheet of every shortcut", words: "shortcuts keys help cheat sheet", group: "PANEL", glyph: "\u{f030c}",
            state: () => "", run: () => Panels.toggle("keys") },
        { id: "kill", name: "Kill a Window", sub: "Click a window to end its app", words: "xkill force quit close", group: "PANEL", glyph: "\u{f01b4}",
            state: () => "", run: () => Panels.toggle("kill") },
        { id: "powerMenu", name: "Power Menu", sub: "Lock, log out, suspend, reboot, shut down", words: "session", group: "PANEL", glyph: "⏻",
            state: () => "", run: () => Panels.toggle("power") },

        { id: "clipClear", name: "Clear Clipboard History", sub: "Forget everything copied so far; it cannot be undone", words: "clipboard wipe delete forget password", group: "ACTION", glyph: "\u{f014c}", confirm: true,
            state: () => "", run: () => { Panels.close(); Jobs.act("Clearing the clipboard history", ["sh", "-c", 'rm -f -- "${XDG_CACHE_HOME:-$HOME/.cache}/cliphist/db"']); } },

        // session and power
        { id: "lock", name: "Lock", sub: "Lock the screen", words: "lock screen", group: "POWER", glyph: "\u{f033e}",
            state: () => "", run: () => { Panels.close(); Session.run(Session.lock); } },
        { id: "logout", name: "Log Out", sub: "End the session; unsaved work is lost", words: "logout exit quit session", group: "POWER", glyph: "\u{f0343}", confirm: true,
            state: () => "", run: () => Session.run(Session.logout) },
        { id: "suspend", name: "Suspend", sub: "Sleep to RAM", words: "sleep", group: "POWER", glyph: "\u{f04b2}",
            state: () => "", run: () => { Panels.close(); Session.run(Session.suspend); } },
        { id: "reboot", name: "Reboot", sub: "Restart the computer", words: "restart", group: "POWER", glyph: "\u{f0709}", confirm: true,
            state: () => "", run: () => Session.run(Session.reboot) },
        { id: "poweroff", name: "Shut Down", sub: "Power the computer off", words: "poweroff shutdown halt", group: "POWER", glyph: "⏻", confirm: true,
            state: () => "", run: () => Session.run(Session.poweroff) },
        { id: "profileBalanced", name: "Power Profile: Balanced", sub: "The default trade-off of speed and battery", words: "power profile balanced", group: "POWER", glyph: "\u{f04c5}", stay: true,
            state: () => root.profile === "balanced" ? "ACTIVE" : "", run: () => root.setProfile("balanced") },
        { id: "profilePerformance", name: "Power Profile: Performance", sub: "Full speed, more heat and less battery", words: "power profile performance fast", group: "POWER", glyph: "\u{f04c5}", stay: true,
            state: () => root.profile === "performance" ? "ACTIVE" : "", run: () => root.setProfile("performance") },
        { id: "profileSaver", name: "Power Profile: Power Saver", sub: "Slower and cooler, for battery", words: "power profile saver battery low eco", group: "POWER", glyph: "\u{f04c5}", stay: true,
            state: () => root.profile === "power-saver" ? "ACTIVE" : "", run: () => root.setProfile("power-saver") },

        { id: "settings", name: "Settings", sub: "Open the Settings window", words: "preferences config", group: "SETTINGS", glyph: "\u{f0493}",
            state: () => "", run: () => Panels.openSettings() },
        { id: "system", name: "Overdrive", sub: "Open the Overdrive window: modules, updates, services", words: "system modules updates", group: "SETTINGS", glyph: "\u{f0493}",
            state: () => "", run: () => Panels.openSystem() },
        { id: "agents", name: "Agents", sub: "Tasks for coding agents, projects, worktrees and accounts", words: "claude tasks bots worktrees projects accounts", group: "SETTINGS", glyph: "\u{f06a9}",
            state: () => "", run: () => Agents.show("") }
    ]

    // one command per page of either window and per setting on it; system says which window
    function pageCommands(pages, system) {
        const open = i => system ? Panels.openSystem(i) : Panels.openSettings(i);
        const where = system ? "Overdrive" : "Settings";
        const out = pages.map((p, i) => ({
            id: "page:" + p.file, name: titled(p.name), sub: where + " page", words: where.toLowerCase() + " " + p.name.toLowerCase() + " " + (p.words || ""), group: "SETTINGS", glyph: "\u{f0493}",
            state: () => "", run: () => open(i)
        }));
        for (const r of settingRows) {
            const i = pages.findIndex(p => p.file === r.page);
            if (i < 0)
                continue;
            out.push({
                id: "row:" + r.page + ":" + r.label + ":" + r.description, name: titled(r.label), sub: titled(pages[i].name) + (r.description ? " · " + r.description : ""),
                words: where.toLowerCase() + " " + pages[i].name.toLowerCase(), group: "SETTING", glyph: "\u{f0493}",
                state: () => "", run: () => { Panels.settingsFocus = r.label + "\n" + r.description; open(i); }
            });
        }
        return out;
    }
    readonly property var settings: pageCommands(SettingsPages.pages, false)
    readonly property var system: pageCommands(SettingsPages.systemPages, true)

    readonly property var all: fixed.concat(settings, system)

    // 0 the name starts with q, 1 a word in it does, 2 the name holds it, 3 only the other words do, 4 every
    // word of q is somewhere in either; -1 no match
    // punctuation is ignored, so "wifi" finds "Wi-Fi"
    function score(name, words, q) {
        const bare = t => t.toLowerCase().replace(/[-_.,:;'"·&/()+!?]/g, "");
        const n = bare(name), b = bare(q);
        if (b === "")
            return -1;
        if (n.startsWith(b) || n.replace(/\s/g, "").startsWith(b))
            return 0;
        if (n.split(/\s+/).some(w => w.startsWith(b)))
            return 1;
        if (n.includes(b) || n.replace(/\s/g, "").includes(b))
            return 2;
        const w = bare(words || "");
        if (w.includes(b))
            return 3;
        const parts = b.split(/\s+/).filter(p => p);
        return parts.length > 1 && parts.every(p => n.includes(p) || w.includes(p)) ? 4 : -1;
    }
    // items with a name and words, matching q, best first; on a tie, lower tiers, then names. tier(item) is optional
    function rank(list, q, tier = x => x.kind === "app" ? 0 : 1) {
        if (q === "")
            return list;
        return list.map(x => ({ x: x, s: score(x.name, (x.words || "") + " " + (x.sub || ""), q), t: tier(x) })).filter(r => r.s >= 0)
            .sort((a, b) => a.s - b.s || a.t - b.t || a.x.name.localeCompare(b.x.name)).map(r => r.x);
    }

    // "WALLPAPER & STYLE" reads better as "Wallpaper & Style" in a list of names
    function titled(s) {
        return s.toLowerCase().replace(/(^|[\s/(-])(\w)/g, (m, a, b) => a + b.toUpperCase()).replace(/\bSsh\b/, "SSH").replace(/\bVpn\b/, "VPN").replace(/\bGpu\b/, "GPU").replace(/\bCpu\b/, "CPU");
    }

    function setProfile(p) {
        profile = p;
        Jobs.act("Power profile", ["powerprofilesctl", "set", p]);
    }

    // show the profile that is really set, whether or not the change took
    Connections {
        target: Jobs
        function onActed(id, label) {
            if (label === "Power profile")
                root.refresh();
        }
    }

    Process {
        id: profileGet
        command: ["powerprofilesctl", "get"]
        stdout: StdioCollector {
            onStreamFinished: root.profile = text.trim()
        }
    }

    // the rows' labels and descriptions, read from the page files once
    Process {
        running: true
        command: ["sh", "-c", "cd \"$1\" && grep -n -A3 'SettingRow {' *.qml", "sh", Quickshell.shellDir + "/modules/settings/pages"]
        stdout: StdioCollector {
            onStreamFinished: {
                const out = [];
                let cur = null;
                for (const line of text.split("\n")) {
                    const m = line.match(/^(\w+)\.qml[:-]\d+[:-](.*)$/);
                    if (!m)
                        continue;
                    if (m[2].includes("SettingRow {")) {
                        // a row whose description is not a plain string still counts, by its label
                        if (cur && cur.label)
                            out.push(cur);
                        cur = { page: m[1], label: "", description: "" };
                    }
                    if (!cur)
                        continue;
                    // only plain strings: a label built with + or a binding is not a name to list
                    const l = m[2].match(/label:\s*"([^"]+)"(?!\s*[+?])/), d = m[2].match(/description:\s*"([^"]+)"(?!\s*[+?])/);
                    if (l && !cur.label)
                        cur.label = l[1];
                    if (d && !cur.description)
                        cur.description = d[1];
                    if (cur.label && cur.description) {
                        out.push(cur);
                        cur = null;
                    }
                }
                if (cur && cur.label)
                    out.push(cur);
                root.settingRows = out;
            }
        }
    }
}
