// App launcher and command palette: no panel, one line drawn from edge to edge of the screen, the pick opened in place. Plain typing finds apps and commands;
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
            return Commands.rank(list, q, x => x.kind === "app" ? favoured[x.entry.id] ?? 2 : x.tier ?? 3);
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

        // on a tie: after the apps and before the commands, worktrees last, the most recently used first
        readonly property var projectItems: Projects.list.map((p, i) => ({ kind: "project", project: p, name: p.name, words: p.of, tier: (p.of ? 4 : 2.5) + i / 10000,
            sub: (p.of ? "Worktree of " + p.of + "  ·  " : "") + p.short }))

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
            // empty: apps as before; typed: apps, projects and commands, best match first
            return term === "" ? appItems : ranked(appItems.concat(projectItems, cmdItems), term);
        }

        // the rows on screen show items[first] onwards; the pick is always one of them
        property int first: 0
        readonly property bool strip: query === "" && pinned.length > 0
        readonly property int slots: Math.min(strip ? 7 : 9, sheet.fits)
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
            if (it?.kind === "project") {
                Projects.terminal(it.project);
                Panels.close();
                return;
            }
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
            else if (it.kind === "project") {
                Projects.edit(it.project);
                Panels.close();
            } else if (it.kind === "cmd") {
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

        ColorQuantizer {
            id: paper
            depth: 0
            rescaleSize: 32
        }
        Process {
            id: paperPath
            running: true
            command: ["readlink", "-f", (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/wallpaper"]
            stdout: StdioCollector {
                onStreamFinished: if (text.trim() !== "") paper.source = "file://" + text.trim()
            }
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

        property var pointer: null // where PickArea last saw it

        name: "launcher"
        late: true
        exclusiveKeys: true
        // nothing but this lies behind the text: darker over windows, which may be white, and over a bright wallpaper
        backdrop: Qt.alpha(Theme.crust, (paper.colors[0]?.hslLightness ?? 0) > 0.45 || (Hyprland.focusedWorkspace?.toplevels.values.length ?? 0) > 0 ? 0.82 : 0.7)

        onItemsChanged: {
            sel = 0;
            first = 0;
        }
        // not onVisibleChanged: reopened while still closing, the window never went away
        onWantedChanged: {
            pointer = null;
            sheet.moving = false;
            if (!wanted) {
                firstFrames.stop();
                come.stop();
                leave.restart();
                return;
            }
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
            Projects.refresh();
            paperPath.running = true;
            input.forceActiveFocus();
            sheet.enter();
        }
        onVisibleChanged: {
            if (!visible && picked) {
                Hypr.focusWindow(picked);
                picked = null;
            }
        }

        // swallow clicks among the rows; the wheel moves the pick, which is always on screen
        MouseArea {
            property real turned: 0
            x: sheet.pickLeft
            y: sheet.head
            width: sheet.lineRight - x
            height: sheet.listTop + (win.slots - 1) * sheet.rowHeight + sheet.openHeight - y
            onWheel: w => {
                turned += w.angleDelta.y;
                const steps = Math.trunc(turned / 120);
                turned -= steps * 120;
                if (steps !== 0)
                    win.move(-steps);
            }
        }

        Item {
            id: sheet

            // sizes are of the whole drawing, which lies on the screen itself
            readonly property real rowHeight: Tokens.px(56)
            readonly property real inset: Tokens.px(14)
            readonly property real pickHeight: Tokens.px(138)
            readonly property real openHeight: pickHeight + 2 * inset
            readonly property real promptHeight: Tokens.px(86)
            readonly property real stripHeight: Tokens.px(138)
            readonly property real span: Math.min(Tokens.px(1080), width - Tokens.px(80))
            readonly property real pickLeft: Math.round((width - span) / 2)
            readonly property real lineRight: pickLeft + span
            readonly property real lineLeft: pickLeft + Tokens.px(26)
            readonly property real textLeft: pickLeft + Tokens.px(152)
            readonly property real textRight: lineRight - Tokens.px(46)
            readonly property real full: promptHeight + stripHeight + Tokens.px(26) + openHeight + 6 * rowHeight
            readonly property real head: Math.max(Tokens.px(24), Math.round((height - full) / 2 - Tokens.px(52)))
            // rows that fit under the search on this screen
            readonly property int fits: height > 0 ? Math.max(1, 1 + Math.floor((height - head - promptHeight - (win.strip ? stripHeight : inset) - Tokens.px(40) - openHeight) / rowHeight)) : 9

            // what moves: the strip folding away, the pick's place among the rows, the lines, and its landing
            property bool moving: false
            property real folded: win.strip ? 0 : 1
            property real pos: Math.max(0, win.sel - win.first)
            property real draw: 1
            property real flash: 0
            Behavior on folded { enabled: sheet.moving; NumberAnimation { duration: Tokens.dur(130); easing.type: Easing.OutCubic } }
            Behavior on pos { enabled: sheet.moving; NumberAnimation { duration: Tokens.dur(130); easing.type: Easing.OutCubic } }

            readonly property real shelf: Math.round(head + promptHeight + inset + (stripHeight - inset) * (1 - folded))
            readonly property real listTop: shelf + Tokens.px(26)
            readonly property real pickTop: Math.round(listTop + inset + pos * rowHeight)

            anchors.fill: parent

            function enter() {
                leave.stop();
                come.stop();
                // reopened while closing: the line goes on from where it is
                if (!win.visible)
                    draw = 0;
                flash = 0;
                firstFrames.reset();
                firstFrames.start();
                moving = true;
            }
            Connections {
                target: win
                function onSelChanged() {
                    if (sheet.moving)
                        land.restart();
                }
            }

            // the first frames are late, while the window appears: start after them, or they skip half of it
            FrameAnimation {
                id: firstFrames
                onTriggered: if (currentFrame >= 2) {
                    stop();
                    come.restart();
                }
            }
            NumberAnimation { id: come; target: sheet; property: "draw"; to: 1; duration: Tokens.dur(420); easing.type: Easing.OutSine }
            SequentialAnimation {
                id: land
                PauseAnimation { duration: Tokens.dur(110) }
                NumberAnimation { target: sheet; property: "flash"; from: 1; to: 0; duration: Tokens.dur(150); easing.type: Easing.OutQuad }
            }
            // the line runs back the way it came while the page tears out
            NumberAnimation { id: leave; target: sheet; property: "draw"; to: 0; duration: Tokens.dur(180); easing.type: Easing.InOutQuad }


            StreamLines {
                id: lines
                anchors.fill: parent
                lineLeft: sheet.lineLeft
                lineRight: sheet.lineRight
                pickLeft: sheet.pickLeft
                shelf: sheet.shelf
                pickTop: sheet.pickTop
                pickBottom: sheet.pickTop + sheet.pickHeight
                picked: win.items.length > 0
                tint: win.armed !== "" ? Theme.glitch : Theme.accent
                draw: sheet.draw
                flash: sheet.flash
            }

            Txt {
                x: sheet.lineLeft + Tokens.px(22)
                y: sheet.head + (sheet.promptHeight - height) / 2
                text: ({ all: "RUN", cmd: "CMD", calc: "CALC", clip: "CLIP", emoji: "EMOJI" })[win.mode]
                color: Theme.glitch
                font.family: Theme.text
                font.pixelSize: Tokens.px(17)
                font.bold: true
                font.letterSpacing: 2
            }

            // the typed prefix lies left of the clip, since the word beside it says the same
            Item {
                x: sheet.textLeft
                y: sheet.head
                width: sources.x - x - Tokens.s7
                height: sheet.promptHeight
                clip: true

                TextMetrics {
                    id: prefix
                    font: input.font
                    text: win.mode === "all" ? "" : win.query.charAt(0)
                }

                TextInput {
                    id: input

                    x: -Math.round(prefix.advanceWidth)
                    y: (parent.height - height) / 2
                    width: parent.width - x
                    focus: true
                    clip: true
                    color: Theme.bright
                    selectionColor: Theme.selection
                    // steady: nothing repaints while it waits
                    cursorDelegate: Item {
                        width: Tokens.px(6)
                        Rectangle { x: Tokens.px(3); y: Tokens.px(8); width: Tokens.px(3); height: parent.height - 2 * y; color: Theme.head }
                    }
                    font.family: Theme.text
                    font.pixelSize: Tokens.px(42)
                    font.bold: true
                    onTextChanged: win.query = text
                    // never behind the hidden prefix
                    onCursorPositionChanged: if (cursorPosition === 0 && win.mode !== "all" && selectedText === "") cursorPosition = 1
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
                }
                Txt {
                    visible: input.length <= (win.mode === "all" ? 0 : 1)
                    x: Tokens.px(18)
                    y: (parent.height - height) / 2
                    text: ({ all: "Search", cmd: "Search commands", calc: "Type a sum", clip: "Search the clipboard", emoji: "Search emoji" })[win.mode]
                    color: Theme.muted
                    font.family: Theme.text
                    font.pixelSize: Tokens.px(32)
                }
            }

            // the prefixes that search one source, the current one lit
            Row {
                id: sources
                x: sheet.textRight - width
                y: sheet.head + (sheet.promptHeight - height) / 2
                spacing: Tokens.px(24)

                Repeater {
                    model: [["cmd", ">", "commands"], ["calc", "=", "calc"], ["clip", "#", "clipboard"], ["emoji", ":", "emoji"]]
                    Row {
                        required property var modelData
                        spacing: Tokens.px(7)
                        Txt { role: "value"; text: parent.modelData[1]; font.pixelSize: Tokens.px(17) }
                        Txt { anchors.verticalCenter: parent.verticalCenter; text: parent.modelData[2]; color: win.mode === parent.modelData[0] ? Theme.accent : Theme.muted; font.pixelSize: Tokens.px(16) }
                    }
                }
            }

            // pinned apps stand on the line until something is typed; the lines between them cross it
            Item {
                id: pins

                readonly property int count: win.pinned.length
                // a few pins keep to the left rather than spread out
                readonly property real cell: (sheet.lineRight - sheet.lineLeft) / Math.max(4, count)

                visible: opacity > 0
                opacity: 1 - sheet.folded
                x: sheet.lineLeft
                y: sheet.head + sheet.promptHeight
                width: sheet.lineRight - x
                height: sheet.shelf - y

                Rectangle {
                    x: -lines.over
                    width: (parent.width + 2 * lines.over) * lines.part(0.15, 0.45)
                    height: 1
                    color: Qt.alpha(lines.tint, 0.2)
                }
                Repeater {
                    model: win.pinned
                    PinCell {
                        required property int index
                        required property var modelData
                        x: index * pins.cell
                        y: sheet.shelf - pins.y - height
                        width: pins.cell
                        height: sheet.stripHeight - sheet.inset
                        number: index + 1
                        entry: modelData
                        enabled: win.strip
                        running: win.windowsOf(entry).length > 0
                        onRun: win.launchEntry(entry)
                        onUnpin: win.togglePin(entry)
                    }
                }
                Repeater {
                    model: pins.count < 4 ? pins.count : pins.count - 1
                    Rectangle {
                        required property int index
                        x: Math.round((index + 1) * pins.cell)
                        y: -lines.over * 0.75
                        width: 1
                        height: (pins.height + lines.over * 1.75) * lines.part(0.25, 0.5)
                        color: Qt.alpha(lines.tint, 0.26)
                    }
                }
            }

            Repeater {
                model: 9

                LaunchRow {
                    required property int index

                    visible: index < win.slots && it !== null
                    x: sheet.pickLeft
                    y: sheet.listTop + index * sheet.rowHeight + (sheet.openHeight - sheet.rowHeight) * Math.max(0, Math.min(1, index - sheet.pos))
                    width: sheet.span
                    height: sheet.rowHeight + (sheet.openHeight - sheet.rowHeight) * open
                    host: win
                    it: win.items[win.first + index] ?? null
                    number: index + 1
                    open: Math.max(0, 1 - Math.abs(index - sheet.pos))
                    flash: sheet.flash
                    lineHeight: sheet.rowHeight
                    inset: sheet.inset
                    hintX: sheet.lineLeft - sheet.pickLeft + Tokens.px(22)
                    textX: sheet.textLeft - sheet.pickLeft
                    rightPad: sheet.lineRight - sheet.textRight
                }
            }

            // where the rows end up, not where they are while the pick slides: a still pointer would catch them passing.
            // Right-click pins or unpins, like Ctrl+P
            Repeater {
                model: 9

                PickArea {
                    required property int index
                    readonly property int at: win.first + index
                    readonly property var it: win.items[at] ?? null

                    x: sheet.pickLeft
                    y: sheet.listTop + index * sheet.rowHeight + (at > win.sel ? sheet.openHeight - sheet.rowHeight : 0)
                    width: sheet.span
                    height: at === win.sel ? sheet.openHeight : sheet.rowHeight
                    enabled: it !== null && index < win.slots
                    host: win
                    acceptedButtons: Qt.LeftButton | Qt.RightButton
                    onPointed: win.sel = at
                    onClicked: m => m.button === Qt.RightButton ? (it.kind === "app" && win.togglePin(it.entry)) : win.launch(at)
                }
            }

            Txt {
                visible: win.items.length === 0 && win.mode !== "calc" && (win.term !== "" || win.mode === "clip")
                x: sheet.textLeft
                y: sheet.shelf + Tokens.px(44)
                text: win.term !== "" ? "No match" : "Nothing copied yet"
                color: Theme.muted
                font.pixelSize: Tokens.px(20)
            }

            // what the calculator understands
            Column {
                visible: win.mode === "calc"
                x: sheet.textLeft
                y: sheet.listTop + (win.items.length > 0 ? sheet.openHeight : 0) + Tokens.px(18)
                spacing: Tokens.px(14)

                Repeater {
                    model: [["Operators", "+  -  *  /  %  ^  ( )"], ["Functions", "sqrt  abs  round  floor  ceil  pow  min  max"], ["Log, trig", "log (base 10)  ln  sin  cos  tan  (radians)"], ["Constants", "pi  e"]]
                    Row {
                        required property var modelData
                        Txt { width: Tokens.px(130); text: parent.modelData[0]; color: Theme.muted; font.pixelSize: Tokens.px(16) }
                        Txt { text: parent.modelData[1]; font.pixelSize: Tokens.px(16) }
                    }
                }
            }
        }
    }
}
