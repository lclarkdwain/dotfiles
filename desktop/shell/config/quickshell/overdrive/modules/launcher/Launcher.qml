// App launcher and command palette: numbered rows curving around the pick. Plain typing finds apps and commands;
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

    readonly property bool open: Panels.open === "launcher"
    // 0 -> 1 while the launcher opens; reveal(from, span) gives one element its own slice of that, as 0 -> 1
    property real opening: 0
    function reveal(from, span) {
        return Math.max(0, Math.min(1, (opening - from) / span));
    }

    onOpenChanged: {
        opening = 0;
        if (open)
            openingAnim.restart();
        else
            openingAnim.stop();
    }

    NumberAnimation {
        id: openingAnim
        target: root
        property: "opening"
        to: 1
        duration: 560
        easing.type: Easing.OutQuart
    }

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

        // 0 name starts with the term, 1 a word in the name does, 2 the name holds it, 3 only the other words do
        function score(name, words, q) {
            const n = name.toLowerCase();
            if (n.startsWith(q))
                return 0;
            if (n.split(/[\s:·&/-]+/).some(w => w.startsWith(q)))
                return 1;
            if (n.includes(q))
                return 2;
            return words.toLowerCase().includes(q) ? 3 : -1;
        }
        function ranked(list, q) {
            if (q === "")
                return list;
            return list.map(x => ({ x: x, s: score(x.name, x.words || "", q) })).filter(r => r.s >= 0)
                .sort((a, b) => a.s - b.s || (a.x.kind === "app" ? 0 : 1) - (b.x.kind === "app" ? 0 : 1) || a.x.name.localeCompare(b.x.name)).map(r => r.x);
        }

        readonly property var appItems: allApps.map(e => ({ kind: "app", entry: e, name: e.name, words: [e.genericName, e.comment, ...(e.keywords || [])].join(" ") }))
            .sort((a, b) => a.name.localeCompare(b.name))
        readonly property var cmdItems: Commands.all.map(c => ({ kind: "cmd", cmd: c, name: c.name, words: c.words + " " + c.sub }))

        readonly property var items: {
            if (mode === "calc")
                return calcItems;
            if (mode === "clip")
                return ranked(clipItems, term);
            if (mode === "emoji")
                return emojiItems;
            if (mode === "cmd")
                return ranked(cmdItems, term);
            // empty: apps as before; typed: apps and commands, best match first
            return term === "" ? appItems : ranked(appItems.concat(cmdItems), term);
        }
        readonly property var apps: items

        // calculator: arithmetic and Math's functions only; anything else is not evaluated
        readonly property var calcItems: {
            const e = term.replace(/,/g, "").replace(/\^/g, "**").replace(/×/g, "*").replace(/÷/g, "/");
            if (e === "" || !/^[\d\s+\-*/().%a-z]*$/.test(e))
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
        onSelChanged: armed = ""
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
        // short code per freedesktop category, shown on each row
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

        // open windows per desktop entry id, for the RUNNING tag and Tab
        readonly property var running: {
            const out = {};
            for (const t of ToplevelManager.toplevels.values) {
                const e = DesktopEntries.heuristicLookup(t.appId);
                if (e)
                    (out[e.id] = out[e.id] || []).push(t);
            }
            return out;
        }
        // 1 -> 0 after each keystroke; names scramble while it is above 0
        property real scramble: 0
        readonly property string glyphs: "!<>-_/[]{}=+*^?#"

        // pinned entries in pin order; uninstalled apps drop out
        readonly property var pinned: Config.launcher.pinned.map(id => DesktopEntries.applications.values.find(e => e.id === id)).filter(e => e)
        readonly property int maxPins: 8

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

        function focusRunning(i) {
            const it = items[i];
            const w = it && it.kind === "app" ? windowsOf(it.entry) : [];
            if (w.length === 0)
                return;
            Panels.close();
            w[0].activate();
        }

        function scrambled(name) {
            if (scramble <= 0.03)
                return name;
            let out = "";
            for (const c of name)
                out += c === " " || Math.random() > scramble * 0.85 ? c : glyphs[Math.floor(Math.random() * glyphs.length)];
            return out;
        }

        NumberAnimation {
            id: scrambleAnim
            target: win
            property: "scramble"
            from: 1
            to: 0
            duration: 220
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

        function pad(n) {
            return String(n).padStart(3, "0");
        }

        name: "launcher"
        exclusiveKeys: true
        backdrop: Qt.alpha(Theme.crust, 0.85)

        onItemsChanged: sel = 0
        onTermChanged: if (Config.style.glitch) scrambleAnim.restart()
        onVisibleChanged: {
            if (visible) {
                input.text = startWith;
                startWith = "";
                sel = 0;
                Commands.refresh();
                input.forceActiveFocus();
            }
        }

        Item {
            id: panel

            readonly property var cur: win.apps[win.sel] || null

            x: 90
            width: 1360
            height: 660
            anchors.verticalCenter: parent.verticalCenter

            // swallow clicks inside the panel
            MouseArea { anchors.fill: parent }

            Text {
                id: status
                text: "// OVERDRIVE : " + win.allApps.length + " APPS · " + Commands.all.length + " COMMANDS INDEXED"
                opacity: root.reveal(0, 0.35)
                color: Theme.glitch
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 1.5
            }

            Text {
                anchors.right: rule.right
                text: win.pad(Math.min(win.sel + 1, 999)) + " / " + win.pad(win.apps.length)
                opacity: root.reveal(0, 0.35)
                color: Theme.muted
                font.family: Theme.mono
                font.pixelSize: 12
            }

            Row {
                id: head

                anchors.top: status.bottom
                anchors.topMargin: 8
                spacing: 16

                Text {
                    id: title
                    text: ({ all: "RUN", cmd: "CMD", calc: "CALC", clip: "CLIP", emoji: "EMOJI" })[win.mode]
                    color: Theme.head
                    font.family: Theme.text
                    font.pixelSize: 34
                    font.bold: true
                    font.letterSpacing: 3
                }

                Row {
                    anchors.bottom: title.bottom
                    anchors.bottomMargin: 6
                    spacing: 8

                    Text {
                        text: ">"
                        color: Theme.accent
                        font.family: Theme.mono
                        font.pixelSize: 17
                    }

                    TextInput {
                        id: input

                        width: 400
                        color: Theme.fg
                        selectionColor: Theme.selection
                        // the blinking _ below is the cursor; focus would turn this one back on
                        cursorDelegate: Item {}
                        font.family: Theme.mono
                        font.pixelSize: 17
                        onTextChanged: win.query = text
                        Keys.onEscapePressed: Panels.close()
                        Keys.onDownPressed: win.sel = Math.min(win.sel + 1, win.apps.length - 1)
                        Keys.onUpPressed: win.sel = Math.max(win.sel - 1, 0)
                        Keys.onReturnPressed: win.launch(win.sel)
                        Keys.onEnterPressed: win.launch(win.sel)
                        Keys.onTabPressed: win.focusRunning(win.sel)
                        Keys.onPressed: e => {
                            if (e.key === Qt.Key_PageDown) {
                                win.sel = Math.min(win.sel + 8, win.apps.length - 1);
                                e.accepted = true;
                            } else if (e.key === Qt.Key_PageUp) {
                                win.sel = Math.max(win.sel - 8, 0);
                                e.accepted = true;
                            } else if (e.key >= Qt.Key_1 && e.key <= Qt.Key_9 && (e.modifiers & Qt.AltModifier)) {
                                win.launch(list.firstShown + e.key - Qt.Key_1);
                                e.accepted = true;
                            } else if (e.key === Qt.Key_P && (e.modifiers & Qt.ControlModifier)) {
                                if (win.items[win.sel]?.kind === "app")
                                    win.togglePin(win.items[win.sel].entry);
                                e.accepted = true;
                            } else if (e.key === Qt.Key_Delete && (e.modifiers & Qt.ControlModifier)) {
                                win.forget(win.sel);
                                e.accepted = true;
                            } else if (e.key >= Qt.Key_1 && e.key <= Qt.Key_8 && (e.modifiers & Qt.ControlModifier)) {
                                win.launchEntry(win.pinned[e.key - Qt.Key_1]);
                                e.accepted = true;
                            }
                        }

                        Text {
                            visible: !parent.text
                            text: "SEARCH   > CMD   = CALC   # CLIP   : EMOJI"
                            color: Theme.dim
                            font: parent.font
                        }

                        Text {
                            x: parent.contentWidth + (parent.text ? 2 : 62)
                            text: "_"
                            color: Theme.accent
                            font: parent.font

                            SequentialAnimation on opacity {
                                running: win.visible
                                loops: Animation.Infinite
                                NumberAnimation { to: 0; duration: 1; }
                                PauseAnimation { duration: 500 }
                                NumberAnimation { to: 1; duration: 1; }
                                PauseAnimation { duration: 500 }
                            }
                        }
                    }
                }
            }

            Rule {
                id: rule
                anchors.top: head.bottom
                anchors.topMargin: 6
                width: 560 * root.reveal(0.05, 0.4)
            }

            ListView {
                id: list

                // rows are 50px apart by 8px of spacing
                readonly property int firstShown: Math.max(0, Math.round(contentY / 58))

                anchors.top: rule.bottom
                anchors.topMargin: 18
                anchors.left: parent.left
                anchors.bottom: foot.top
                anchors.bottomMargin: 18
                width: 600
                clip: true
                spacing: 8
                model: win.apps
                highlightFollowsCurrentItem: false
                Behavior on contentY { NumberAnimation { duration: 190; easing.type: Easing.OutCubic } }

                Connections {
                    target: win
                    function onSelChanged() { list.positionViewAtIndex(win.sel, ListView.Contain); }
                }

                delegate: Item {
                    id: row

                    required property var modelData
                    required property int index
                    readonly property bool cur: index === win.sel
                    readonly property bool isApp: modelData.kind === "app"
                    readonly property int windows: isApp ? win.windowsOf(modelData.entry).length : 0
                    readonly property bool armedRow: modelData.kind === "cmd" && win.armed === modelData.cmd.id
                    // what the right-hand tag says and its colour
                    readonly property string state: modelData.kind === "cmd" ? modelData.cmd.state() : ""
                    readonly property var tagInfo: {
                        const k = modelData.kind;
                        if (armedRow)
                            return ["PRESS AGAIN", Theme.glitch];
                        if (k === "app")
                            return windows > 0 ? ["RUNNING", Theme.glitch] : ["READY", Theme.muted];
                        if (k === "cmd")
                            return state !== "" ? [state, ["ON", "LIVE", "ACTIVE", "REC"].includes(state) ? Theme.accent : Theme.muted] : [modelData.cmd.group, Theme.muted];
                        return [({ calc: "COPY", emoji: "COPY", clip: "PASTE", fetch: "FETCH" })[k], Theme.muted];
                    }
                    // position among the rows on screen, 0 at the top
                    readonly property int slot: index - list.firstShown
                    // rows bend away from the pick, like a curved display
                    readonly property int away: index - win.sel
                    property real shift: Math.min(60, 4 * away * away)
                    // each row starts its slide a little after the one above
                    readonly property real prog: root.reveal(0.04 + Math.min(Math.max(slot, 0), 8) * 0.035, 0.34)

                    width: list.width
                    height: 50
                    Behavior on shift { NumberAnimation { duration: 180; easing.type: Easing.OutCubic } }

                    Item {
                        width: parent.width
                        height: parent.height
                        x: -40 * (1 - row.prog)
                        opacity: row.prog * (row.cur ? 1 : Math.max(0.5, 1 - Math.abs(row.away) * 0.09))

                        Rectangle {
                            id: num
                            x: row.shift
                            width: 28
                            height: 28
                            anchors.verticalCenter: parent.verticalCenter
                            color: row.cur ? Theme.accent : "transparent"
                            border.color: row.cur ? Theme.accent : Theme.line

                            Text {
                                anchors.centerIn: parent
                                text: row.slot >= 0 && row.slot < 9 ? row.slot + 1 : ""
                                color: row.cur ? Theme.bg : Theme.accent
                                font.family: Theme.mono
                                font.pixelSize: 15
                            }
                        }

                        Item {
                            id: plate

                            x: num.x + num.width + 12
                            width: 460
                            height: parent.height

                            Chamfer {
                                anchors.fill: parent
                                topRight: 8
                                notch: 6
                                fill: row.cur ? Theme.surface : Qt.alpha(Theme.bg, 0.85)
                                stroke: row.cur ? Theme.accent : Theme.line
                            }

                            AppIcon {
                                visible: row.isApp
                                x: 20
                                anchors.verticalCenter: parent.verticalCenter
                                size: 24
                                appId: row.isApp ? row.modelData.entry.id : ""
                            }
                            // commands show their glyph; emoji show themselves
                            Text {
                                visible: !row.isApp
                                x: 20
                                width: 24
                                horizontalAlignment: Text.AlignHCenter
                                anchors.verticalCenter: parent.verticalCenter
                                text: row.modelData.kind === "emoji" ? row.modelData.char : row.modelData.kind === "cmd" ? row.modelData.cmd.glyph : row.modelData.kind === "calc" ? "=" : row.modelData.kind === "clip" ? "\u{f014c}" : "\u{f0b9a}"
                                color: row.armedRow ? Theme.glitch : row.cur ? Theme.accent : Theme.fg
                                font.family: row.modelData.kind === "calc" ? Theme.mono : Theme.icon
                                font.pixelSize: row.modelData.kind === "emoji" ? 22 : 20
                            }

                            Text {
                                x: 56
                                y: 7
                                width: parent.width - 170
                                elide: Text.ElideRight
                                text: row.modelData.kind === "clip" ? Redact.mask(row.modelData.name.replace(/\s+/g, " ")) : win.scrambled(row.modelData.name)
                                color: row.cur ? Theme.bright : Theme.fg
                                font.family: Theme.ui
                                font.pixelSize: 18
                                font.bold: true
                            }

                            Text {
                                x: 56
                                y: 29
                                width: parent.width - 170
                                elide: Text.ElideRight
                                text: row.isApp ? (row.modelData.entry.genericName || win.codeOf(row.modelData.entry)) : row.modelData.kind === "cmd" ? row.modelData.cmd.sub : row.modelData.kind === "clip" ? "CLIPBOARD HISTORY" : (row.modelData.sub || "")
                                color: Theme.muted
                                font.family: Theme.ui
                                font.pixelSize: 13
                            }

                            Rectangle {
                                anchors.right: parent.right
                                anchors.rightMargin: 16
                                anchors.verticalCenter: parent.verticalCenter
                                width: tag.implicitWidth + 12
                                height: 18
                                color: "transparent"
                                border.color: row.tagInfo[1] === Theme.muted ? Theme.line : row.tagInfo[1]

                                Text {
                                    id: tag
                                    anchors.centerIn: parent
                                    text: row.tagInfo[0]
                                    color: row.tagInfo[1]
                                    font.family: Theme.mono
                                    font.pixelSize: 11
                                    font.letterSpacing: 1
                                }
                            }
                        }

                        // right-click pins or unpins, like Ctrl+P
                        MouseArea {
                            anchors.fill: plate
                            hoverEnabled: true
                            acceptedButtons: Qt.LeftButton | Qt.RightButton
                            onEntered: win.sel = row.index
                            onClicked: m => m.button === Qt.RightButton ? (row.isApp && win.togglePin(row.modelData.entry)) : win.launch(row.index)
                        }
                    }
                }
            }

            Item {
                id: detail

                visible: panel.cur !== null
                x: 640
                y: rule.y + 18
                width: 340
                height: card.implicitHeight + 40
                opacity: root.reveal(0.2, 0.4)

                HudFrame {
                    anchors.fill: parent
                    fill: Theme.surface
                }

                Column {
                    id: card

                    x: 20
                    y: 20
                    width: parent.width - 40
                    spacing: 10

                    Text {
                        text: "SELECTED // " + win.pad(win.sel + 1)
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 12
                        font.letterSpacing: 1.5
                    }

                    Text {
                        width: parent.width
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                        text: !panel.cur ? "" : panel.cur.kind === "clip" ? Redact.mask(panel.cur.name) : panel.cur.kind === "emoji" ? panel.cur.char + "  " + panel.cur.name : panel.cur.name
                        color: Theme.head
                        font.family: Theme.text
                        font.pixelSize: 24
                        font.bold: true
                    }

                    Text {
                        width: parent.width
                        visible: text !== ""
                        wrapMode: Text.Wrap
                        maximumLineCount: 3
                        elide: Text.ElideRight
                        text: !panel.cur ? "" : panel.cur.kind === "app" ? (panel.cur.entry.comment || "") : panel.cur.kind === "cmd" ? panel.cur.cmd.sub : panel.cur.kind === "clip" ? "" : (panel.cur.sub || "")
                        color: Theme.fg
                        font.family: Theme.ui
                        font.pixelSize: 16
                    }

                    Grid {
                        columns: 2
                        columnSpacing: 16
                        rowSpacing: 8
                        topPadding: 6

                        Repeater {
                            model: {
                                const it = panel.cur;
                                if (!it)
                                    return [];
                                const pair = rows => rows.reduce((out, r) => out.concat([{ t: r[0], c: Theme.muted, mono: false }, { t: r[1], c: r[2], mono: true }]), []);
                                if (it.kind === "cmd") {
                                    const st = it.cmd.state();
                                    return pair([["TYPE", it.cmd.group, Theme.fg], ["STATE", st || "—", st ? Theme.accent : Theme.fg], ["CONFIRM", it.cmd.confirm ? "TWO PRESSES" : "NO", Theme.fg]]);
                                }
                                if (it.kind !== "app")
                                    return pair([["ENTER", ({ calc: "COPY RESULT", emoji: "COPY", clip: "COPY BACK", fetch: "DOWNLOAD" })[it.kind], Theme.fg]].concat(it.kind === "clip" ? [["CTRL+DEL", "FORGET", Theme.fg]] : []));
                                const e = it.entry;
                                const n = win.windowsOf(e).length;
                                const pinned = Config.launcher.pinned.includes(e.id);
                                return [
                                    ["STATE", n > 0 ? "RUNNING" : "READY", n > 0 ? Theme.glitch : Theme.fg],
                                    ["WINDOWS", n > 0 ? String(n) : "NONE", Theme.fg],
                                    ["TYPE", win.sourceOf(e), Theme.fg],
                                    ["CATEGORY", win.codeOf(e), Theme.fg],
                                    ["PIN", pinned ? "PINNED" : "NOT PINNED", pinned ? Theme.accent : Theme.fg],
                                    ["EXEC", (e.command || []).join(" "), Theme.fg]
                                ].reduce((out, r) => out.concat([{ t: r[0], c: Theme.muted, mono: false }, { t: r[1], c: r[2], mono: true }]), []);
                            }

                            Text {
                                required property var modelData
                                required property int index
                                width: index % 2 === 0 ? 76 : 228
                                elide: Text.ElideRight
                                text: modelData.t
                                color: modelData.c
                                font.family: modelData.mono ? Theme.mono : Theme.ui
                                font.pixelSize: 14
                                font.bold: !modelData.mono
                            }
                        }
                    }
                }
            }

            // pinned apps beside the info card; click launches, right-click unpins
            Item {
                id: pins

                x: detail.x + detail.width + 20
                y: detail.y
                width: 340
                height: pinCol.implicitHeight + 36
                opacity: root.reveal(0.25, 0.4)

                HudFrame {
                    anchors.fill: parent
                    fill: Qt.alpha(Theme.bg, 0.9)
                }

                Column {
                    id: pinCol

                    x: 20
                    y: 18
                    width: parent.width - 40
                    spacing: 10

                    Row {
                        spacing: 8

                        Text {
                            id: pinsTitle
                            text: "PINNED"
                            color: Theme.head
                            font.family: Theme.text
                            font.pixelSize: 15
                            font.bold: true
                            font.letterSpacing: 2
                        }

                        Text {
                            anchors.baseline: pinsTitle.baseline
                            text: "// " + win.pinned.length + " / " + win.maxPins
                            color: Theme.glitch
                            font.family: Theme.mono
                            font.pixelSize: 11
                            font.letterSpacing: 1
                        }
                    }

                    Note {
                        visible: win.pinned.length === 0
                        width: parent.width
                        wrapMode: Text.Wrap
                        text: "NO PINNED APPS"
                    }

                    Grid {
                        visible: win.pinned.length > 0
                        columns: 4
                        spacing: 8

                        Repeater {
                            model: win.pinned

                            Item {
                                id: tile

                                required property var modelData
                                required property int index

                                width: (pinCol.width - 24) / 4
                                height: 78

                                Chamfer {
                                    anchors.fill: parent
                                    topRight: 8
                                    fill: tileArea.containsMouse ? Theme.surface : Qt.alpha(Theme.bg, 0.85)
                                    stroke: tileArea.containsMouse ? Theme.accent : Theme.line
                                }

                                Text {
                                    x: 6
                                    y: 4
                                    text: tile.index + 1
                                    color: Theme.accent
                                    font.family: Theme.mono
                                    font.pixelSize: 11
                                }

                                AppIcon {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    y: 14
                                    size: 32
                                    appId: tile.modelData.id
                                }

                                Text {
                                    anchors.bottom: parent.bottom
                                    anchors.bottomMargin: 6
                                    x: 4
                                    width: parent.width - 8
                                    horizontalAlignment: Text.AlignHCenter
                                    elide: Text.ElideRight
                                    text: tile.modelData.name
                                    color: tileArea.containsMouse ? Theme.bright : Theme.fg
                                    font.family: Theme.ui
                                    font.pixelSize: 12
                                    font.bold: true
                                }

                                MouseArea {
                                    id: tileArea
                                    anchors.fill: parent
                                    hoverEnabled: true
                                    acceptedButtons: Qt.LeftButton | Qt.RightButton
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: m => m.button === Qt.RightButton ? win.togglePin(tile.modelData) : win.launchEntry(tile.modelData)
                                }
                            }
                        }
                    }
                }
            }

            Text {
                anchors.top: pins.bottom
                anchors.topMargin: 10
                x: pins.x
                opacity: root.reveal(0.3, 0.4)
                text: "[CTRL+1-8] LAUNCH   [RMB] UNPIN"
                color: Theme.glitch
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 1
            }

            Text {
                id: foot
                anchors.bottom: parent.bottom
                opacity: root.reveal(0.3, 0.4)
                text: win.mode === "clip" ? "[TYPE] FILTER   [↑↓] PICK   [ENTER] COPY BACK   [CTRL+DEL] FORGET   [ESC] CLOSE"
                    : win.mode === "all" ? "[TYPE] APPS + COMMANDS   [> = # :] ONE SOURCE   [ENTER] RUN   [ALT+1-9] ROW   [TAB] FOCUS IF RUNNING   [CTRL+P / RMB] PIN   [ESC] CLOSE"
                    : "[TYPE] FILTER   [↑↓] PICK   [ENTER] " + (win.mode === "cmd" ? "RUN" : "COPY") + "   [BACKSPACE] LEAVE MODE   [ESC] CLOSE"
                color: Theme.glitch
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 1
            }
        }
    }
}
