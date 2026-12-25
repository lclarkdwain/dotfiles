// App launcher and command palette: one Draft frame, the pick opened in place. Plain typing finds apps and commands;
// a prefix picks one source: > commands, = calculator, # clipboard history, : emoji. Tab focuses an app already open.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    ShellAction {
        name: "launcher"
        description: "Toggle the app launcher"
        onTriggered: Panels.toggle("launcher")
    }
    ShellAction {
        name: "clipboard"
        description: "Clipboard history in the launcher"
        onTriggered: win.openWith("#")
    }
    ShellAction {
        name: "emoji"
        description: "Emoji in the launcher"
        onTriggered: win.openWith(":")
    }

    PanelOverlay {
        id: win

        property string query: ""
        property int sel: 0
        // the prefix picks the source; plain typing searches apps and commands together
        readonly property string mode: ({ ">": "cmd", "=": "calc", "#": "clip", ":": "emoji" })[query.charAt(0)] ?? "all"
        readonly property string term: (mode === "all" ? query : query.slice(1)).toLowerCase().trim()
        readonly property var allApps: DesktopEntries.applications.values.filter(e => !e.noDisplay)

        function ranked(list, q) {
            return Commands.rank(list, q, x => x.kind === "app" ? favoured[x.entry.id] ?? 2 : 3);
        }
        // app id -> 0 pinned, 1 running: first among equal matches. Taken when the launcher opens, so that
        // pinning a result or a window opening does not reorder the list under the pick
        property var favoured: ({})
        function noteFavoured() {
            const out = {};
            for (const id in running)
                out[id] = 1;
            for (const e of pinned)
                out[e.id] = 0;
            favoured = out;
        }

        readonly property var appItems: allApps.map(e => ({ kind: "app", entry: e, name: e.name, words: [e.genericName, e.comment, ...(e.keywords || [])].join(" ") }))
            .sort((a, b) => a.name.localeCompare(b.name))
        readonly property var cmdItems: Commands.all.map(c => ({ kind: "cmd", cmd: c, name: c.name, words: c.words + " " + c.sub }))

        readonly property var items: {
            if (mode === "calc")
                return calcItems;
            if (mode === "clip")
                // newest first, however good the match
                return term === "" ? clipItems : clipItems.filter(x => Commands.score(x.name, "", term) >= 0);
            if (mode === "emoji")
                return emojiItems;
            if (mode === "cmd")
                return ranked(cmdItems, term);
            // empty: apps as before; typed: apps and commands, best match first
            return term === "" ? appItems : ranked(appItems.concat(cmdItems), term);
        }

        // the rows on screen show items[first] onwards; the pick is always one of them
        property int first: 0
        readonly property bool strip: query === "" && pinned.length > 0
        readonly property int slots: strip ? 7 : 9
        function follow() {
            first = Math.max(0, Math.min(sel, Math.max(first, sel - slots + 1)));
        }
        onSlotsChanged: follow()
        function move(d) {
            sel = Math.max(0, Math.min(sel + d, items.length - 1));
        }

        // calculator: arithmetic and Math's functions only; anything else is not evaluated
        readonly property var calcItems: {
            // commas group thousands, except inside a call, where they separate arguments
            const e = (term.indexOf("(") < 0 ? term.replace(/,/g, "") : term).replace(/\^/g, "**").replace(/×/g, "*").replace(/÷/g, "/");
            if (e === "" || !/^[\d\s+\-*/().%a-z,]*$/.test(e))
                return [];
            const fns = { sqrt: "Math.sqrt", sin: "Math.sin", cos: "Math.cos", tan: "Math.tan", log: "Math.log10", ln: "Math.log", abs: "Math.abs", round: "Math.round", floor: "Math.floor", ceil: "Math.ceil", pow: "Math.pow", min: "Math.min", max: "Math.max", pi: "Math.PI", e: "Math.E" };
            let bad = false;
            const js = e.replace(/[a-z]+/g, w => fns[w] ?? (bad = true, w));
            if (bad)
                return [];
            try {
                const v = Function('"use strict"; return (' + js + ");")();
                if (typeof v !== "number" || !isFinite(v))
                    return [];
                const out = Number.isInteger(v) ? String(v) : String(+v.toPrecision(12));
                return [{ kind: "calc", name: out, value: out, sub: term + " =" }];
            } catch (err) {
                return [];
            }
        }

        // clipboard history: "id\tpreview" lines from cliphist, read when the mode opens
        property var clipLines: []
        readonly property var clipItems: clipLines.map(l => {
            const t = l.indexOf("\t"), text = l.slice(t + 1);
            const img = text.match(/^\[\[ binary data (.+?) \]\]$/);
            return { kind: "clip", line: l, name: img ? "Image · " + img[1] : text, words: "", image: img !== null };
        })
        onModeChanged: {
            armed = "";
            if (mode === "clip")
                clipList.running = true;
        }
        function copy(text) {
            Quickshell.execDetached(["wl-copy", "--", text]);
        }

        // emoji and Nerd Font glyphs, one per line: the character, then its words
        readonly property var emojiLines: emojiFile.loaded ? emojiFile.text().split("\n").filter(l => l !== "") : []
        readonly property var emojiItems: {
            if (!emojiFile.loaded)
                return [{ kind: "fetch", name: "Fetch the emoji list", sub: "Downloads emoji and Nerd Font names once (overdrive-emoji --fetch)" }];
            const words = term.split(/\s+/).filter(w => w !== "");
            const out = [];
            for (const l of emojiLines) {
                const s = l.toLowerCase();
                if (words.every(w => s.includes(w))) {
                    const sp = l.indexOf(" ");
                    out.push({ kind: "emoji", char: l.slice(0, sp), name: l.slice(sp + 1).trim() });
                    if (out.length >= 200)
                        break;
                }
            }
            return out;
        }

        // a command that asks for a second press, armed by the first
        property string armed: ""
        onSelChanged: {
            armed = "";
            follow();
        }
        onQueryChanged: armed = ""

        property string startWith: ""
        function openWith(prefix) {
            if (Panels.open === "launcher") {
                input.text = prefix;
                return;
            }
            startWith = prefix;
            Panels.toggle("launcher");
        }
        // short code per freedesktop category
        readonly property var codes: ({
                Game: "GAME",
                Network: "NET",
                AudioVideo: "MEDIA",
                Audio: "AUDIO",
                Video: "VIDEO",
                Development: "DEV",
                Graphics: "GFX",
                Office: "OFFICE",
                Settings: "SET",
                System: "SYS",
                Utility: "UTIL",
                Education: "EDU",
                Science: "SCI"
            })

        // open windows per desktop entry id, for their count and Tab
        readonly property var running: {
            const out = {};
            for (const t of ToplevelManager.toplevels.values) {
                const e = DesktopEntries.heuristicLookup(t.appId);
                if (e)
                    (out[e.id] = out[e.id] || []).push(t);
            }
            return out;
        }
        // pinned entries in pin order; uninstalled apps drop out
        readonly property var pinned: Config.launcher.pinned.map(id => DesktopEntries.applications.values.find(e => e.id === id)).filter(e => e)
        readonly property int maxPins: 8

        function pinOf(e) {
            return pinned.findIndex(p => p.id === e.id);
        }

        function togglePin(e) {
            if (!e)
                return;
            const ids = Config.launcher.pinned;
            if (ids.includes(e.id))
                Config.launcher.pinned = ids.filter(id => id !== e.id);
            else if (pinned.length < maxPins)
                Config.launcher.pinned = ids.concat([e.id]);
        }

        function launchEntry(e) {
            if (!e)
                return;
            Apps.run(e);
            Panels.close();
        }

        function windowsOf(e) {
            return e ? (running[e.id] || []) : [];
        }

        // the window Tab picked, focused once the overlay is gone; see the switcher
        property var picked: null

        function focusRunning(i) {
            const it = items[i];
            const w = it && it.kind === "app" ? windowsOf(it.entry) : [];
            if (w.length === 0)
                return;
            picked = w[0];
            Panels.close();
        }

        function launch(i) {
            const it = items[i];
            if (!it)
                return;
            if (it.kind === "app")
                launchEntry(it.entry);
            else if (it.kind === "cmd") {
                const c = it.cmd;
                if (c.confirm && armed !== c.id) {
                    armed = c.id;
                    Sounds.play("armed");
                    return;
                }
                armed = "";
                c.run();
                if (!c.stay && Panels.open === "launcher")
                    Panels.close();
            } else if (it.kind === "calc") {
                copy(it.value);
                Panels.close();
            } else if (it.kind === "emoji") {
                copy(it.char);
                Panels.close();
            } else if (it.kind === "clip") {
                Quickshell.execDetached(["sh", "-c", "printf '%s' \"$1\" | cliphist decode | wl-copy", "sh", it.line]);
                Panels.close();
            } else if (it.kind === "fetch") {
                fetchEmoji.running = true;
            }
        }

        function forget(i) {
            const it = items[i];
            if (!it || it.kind !== "clip")
                return;
            Quickshell.execDetached(["sh", "-c", "printf '%s' \"$1\" | cliphist delete", "sh", it.line]);
            clipLines = clipLines.filter(l => l !== it.line);
        }

        Process {
            id: clipList
            command: ["cliphist", "list"]
            stdout: StdioCollector {
                onStreamFinished: win.clipLines = text.split("\n").filter(l => l.includes("\t"))
            }
        }
        FileView {
            id: emojiFile
            path: (Quickshell.env("XDG_DATA_HOME") || Quickshell.env("HOME") + "/.local/share") + "/overdrive/emojis.txt"
            printErrors: false
        }
        Process {
            id: fetchEmoji
            command: ["overdrive-emoji", "--fetch"]
            onExited: emojiFile.reload()
        }

        function codeOf(e) {
            for (const c of (e.categories || []))
                if (codes[c])
                    return codes[c];
            return "APP";
        }

        function sourceOf(e) {
            const c = (e.command || [])[0] || "";
            return e.runInTerminal ? "TERMINAL" : c.endsWith("flatpak") ? "FLATPAK" : "NATIVE";
        }

        property var pointer: null // where PickArea last saw it

        name: "launcher"
        frame: sheet
        exclusiveKeys: true
        backdrop: Qt.alpha(Theme.crust, 0.8)

        onItemsChanged: {
            sel = 0;
            first = 0;
        }
        // not onVisibleChanged: reopened while still closing, the window never went away
        onWantedChanged: {
            pointer = null;
            if (!wanted)
                return;
            picked = null;
            noteFavoured();
            input.text = startWith;
            startWith = "";
            sel = 0;
            first = 0;
            // reopened in the same mode, onModeChanged does not fire: what was copied since is new
            if (mode === "clip")
                clipList.running = true;
            Commands.refresh();
            input.forceActiveFocus();
        }
        onVisibleChanged: {
            if (!visible && picked) {
                Hypr.focusWindow(picked);
                picked = null;
            }
        }

        // swallow clicks inside the frame; the wheel moves the pick, which is always on screen
        MouseArea {
            property real turned: 0
            anchors.fill: sheet
            onWheel: w => {
                turned += w.angleDelta.y;
                const steps = Math.trunc(turned / 120);
                turned -= steps * 120;
                if (steps !== 0)
                    win.move(-steps);
            }
        }

        Draft {
            id: sheet

            readonly property real promptHeight: Tokens.px(64)
            readonly property real stripHeight: Tokens.px(80)
            readonly property real rowHeight: Tokens.px(40)
            readonly property real openHeight: Tokens.px(116)

            anchors.centerIn: parent
            width: Tokens.px(800)
            height: head + promptHeight + openHeight + 8 * rowHeight + 1
            shown: win.wanted
            quick: true
            tvOff: true
            // one cell: the body is the whole area under the header
            cells: 1
            title: ({ all: "RUN", cmd: "COMMANDS", calc: "CALCULATOR", clip: "CLIPBOARD", emoji: "EMOJI" })[win.mode]
            tag: win.items.length > 0 ? (win.sel + 1) + " / " + win.items.length : win.term !== "" ? "NO MATCH" : ""

            Item {
                id: area

                // 0,0 is where the margin line crosses the header rule
                x: -1
                y: -1
                width: sheet.width - sheet.margin
                height: sheet.height - sheet.head

                Text {
                    id: mark
                    // a typed prefix takes its place
                    visible: win.mode === "all"
                    x: Tokens.px(14)
                    y: (sheet.promptHeight - height) / 2
                    text: ">"
                    color: Theme.accent
                    font: input.font
                }

                TextInput {
                    id: input

                    x: mark.visible ? mark.x + mark.width + Tokens.s5 : mark.x
                    y: (sheet.promptHeight - height) / 2
                    width: sources.x - x - Tokens.s7
                    focus: true
                    clip: true
                    color: Theme.bright
                    selectionColor: Theme.selection
                    // a steady block under the letter: nothing repaints while it waits
                    cursorDelegate: Item {
                        z: -1
                        Rectangle {
                            x: 1
                            y: 3
                            width: input.font.pixelSize / 2
                            height: parent.height - 6
                            color: Qt.alpha(Theme.accent, input.cursorPosition < input.length ? 0.45 : 0.75)
                        }
                    }
                    font.family: Theme.mono
                    font.pixelSize: Tokens.px(24)
                    onTextChanged: win.query = text
                    onVisibleChanged: if (visible) forceActiveFocus()
                    Keys.onEscapePressed: Panels.close()
                    Keys.onDownPressed: win.move(1)
                    Keys.onUpPressed: win.move(-1)
                    Keys.onReturnPressed: win.launch(win.sel)
                    Keys.onEnterPressed: win.launch(win.sel)
                    Keys.onTabPressed: win.focusRunning(win.sel)
                    Keys.onPressed: e => {
                        const n = e.key - Qt.Key_0, it = win.items[win.sel];
                        if (e.key === Qt.Key_PageDown)
                            win.move(8);
                        else if (e.key === Qt.Key_PageUp)
                            win.move(-8);
                        else if (n >= 1 && n <= 9 && (e.modifiers & Qt.AltModifier))
                            n <= win.slots && win.launch(win.first + n - 1);
                        else if (n >= 1 && n <= win.maxPins && (e.modifiers & Qt.ControlModifier))
                            win.launchEntry(win.pinned[n - 1]);
                        else if (e.key === Qt.Key_P && (e.modifiers & Qt.ControlModifier))
                            it?.kind === "app" && win.togglePin(it.entry);
                        else if (e.key === Qt.Key_Delete && (e.modifiers & Qt.ControlModifier))
                            win.forget(win.sel);
                        else
                            return;
                        e.accepted = true;
                    }

                    Text {
                        visible: !parent.text
                        x: parent.font.pixelSize
                        anchors.verticalCenter: parent.verticalCenter
                        text: "APP OR COMMAND"
                        color: Theme.dim
                        font.family: Theme.mono
                        font.pixelSize: Tokens.px(19)
                    }
                }

                // the prefixes that search one source, the current one lit
                Row {
                    id: sources
                    anchors.right: parent.right
                    anchors.rightMargin: Tokens.s6
                    y: (sheet.promptHeight - height) / 2
                    spacing: Tokens.s6

                    Repeater {
                        model: [["cmd", ">", "COMMANDS"], ["calc", "=", "CALC"], ["clip", "#", "CLIPBOARD"], ["emoji", ":", "EMOJI"]]
                        Row {
                            required property var modelData
                            readonly property bool on: win.mode === modelData[0]
                            spacing: Tokens.s3
                            Txt { role: "value"; text: parent.modelData[1]; color: parent.on ? Theme.accent : Theme.fg }
                            Txt { role: "caption"; anchors.verticalCenter: parent.verticalCenter; text: parent.modelData[2]; color: parent.on ? Theme.accent : Theme.muted }
                        }
                    }
                }

                SheetLine {
                    x: -sheet.margin - sheet.over
                    y: sheet.promptHeight
                    len: sheet.width + 2 * sheet.over
                }

                // pinned apps, until something is typed
                Item {
                    id: pins

                    readonly property real cell: width / win.maxPins

                    visible: win.strip
                    y: sheet.promptHeight
                    width: parent.width
                    height: sheet.stripHeight

                    Repeater {
                        model: win.maxPins
                        PinCell {
                            required property int index
                            x: index * pins.cell
                            width: pins.cell
                            height: pins.height
                            number: index + 1
                            entry: win.pinned[index] ?? null
                            windows: win.windowsOf(entry).length
                            onRun: win.launchEntry(entry)
                            onUnpin: win.togglePin(entry)
                        }
                    }
                    Repeater {
                        model: win.maxPins - 1
                        SheetLine {
                            required property int index
                            x: (index + 1) * pins.cell
                            vertical: true
                            len: pins.height
                            crossStart: true
                            crossEnd: true
                        }
                    }
                }

                Repeater {
                    model: 9

                    LaunchRow {
                        id: row

                        required property int index
                        readonly property int at: win.first + index

                        visible: index < win.slots
                        y: sheet.promptHeight + (win.strip ? sheet.stripHeight : 0) + index * sheet.rowHeight + (at > win.sel && win.items.length > 0 ? sheet.openHeight - sheet.rowHeight : 0)
                        width: area.width
                        height: on ? sheet.openHeight : sheet.rowHeight
                        host: win
                        it: win.items[at] ?? null
                        number: index + 1
                        on: it !== null && at === win.sel
                        lineHeight: sheet.rowHeight

                        SheetLine {
                            visible: row.index > 0 || win.strip
                            len: row.width
                            // the lines fade out below the last item, and stay clear of the calculator's words
                            strength: row.it ? 0.12 : win.mode === "calc" ? 0 : Math.max(0.02, 0.1 - 0.03 * (row.at - win.items.length))
                        }
                        // right-click pins or unpins, like Ctrl+P
                        PickArea {
                            anchors.fill: parent
                            enabled: row.it !== null
                            host: win
                            acceptedButtons: Qt.LeftButton | Qt.RightButton
                            onPointed: win.sel = row.at
                            onClicked: m => m.button === Qt.RightButton ? (row.isApp && win.togglePin(row.it.entry)) : win.launch(row.at)
                        }
                    }
                }

                // what the calculator understands
                Column {
                    visible: win.mode === "calc"
                    x: Tokens.px(34)
                    y: sheet.promptHeight + (win.items.length > 0 ? sheet.openHeight : 0) + Tokens.s7
                    spacing: Tokens.px(10)

                    Repeater {
                        model: [["OPERATORS", "+  -  *  /  %  ^  ( )"], ["FUNCTIONS", "sqrt  abs  round  floor  ceil  pow  min  max"], ["LOG, TRIG", "log (base 10)  ln  sin  cos  tan  (radians)"], ["CONSTANTS", "pi  e"]]
                        Row {
                            required property var modelData
                            Txt { width: Tokens.px(130); anchors.verticalCenter: parent.verticalCenter; role: "label"; text: parent.modelData[0] }
                            Txt { role: "value"; text: parent.modelData[1]; color: Theme.fg; font.bold: false }
                        }
                    }
                }
            }
        }

        Txt {
            anchors.horizontalCenter: sheet.horizontalCenter
            anchors.top: sheet.bottom
            anchors.topMargin: Tokens.s5 + sheet.over
            visible: win.wanted
            role: "caption"
            text: ["↑ ↓ PICK", "ALT+1-" + win.slots + " DIRECT", win.mode === "all" ? "RIGHT CLICK PIN" : "BACKSPACE LEAVE MODE", "ESC CLOSE"].join("  ·  ")
            color: Qt.alpha(Theme.accent, 0.6)
        }
    }
}
