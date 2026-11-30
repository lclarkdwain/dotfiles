// App launcher: numbered rows curving around the pick, type to search, Tab focuses an app already open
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

    PanelOverlay {
        id: win

        property string query: ""
        property int sel: 0
        readonly property var apps: {
            const q = query.toLowerCase().trim();
            let list = DesktopEntries.applications.values.filter(e => !e.noDisplay);
            if (q !== "")
                list = list.filter(e => [e.name, e.genericName, e.comment, ...(e.keywords || [])].join(" ").toLowerCase().includes(q));
            return list.sort((a, b) => {
                if (q !== "") {
                    const as = a.name.toLowerCase().startsWith(q);
                    const bs = b.name.toLowerCase().startsWith(q);
                    if (as !== bs)
                        return as ? -1 : 1;
                }
                return a.name.localeCompare(b.name);
            });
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

        function windowsOf(e) {
            return e ? (running[e.id] || []) : [];
        }

        function focusRunning(i) {
            const w = windowsOf(apps[i]);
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
            const e = apps[i];
            if (!e)
                return;
            e.execute();
            Panels.close();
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

        onAppsChanged: sel = 0
        onQueryChanged: if (Config.style.glitch) scrambleAnim.restart()
        onVisibleChanged: {
            if (visible) {
                input.text = "";
                sel = 0;
                input.forceActiveFocus();
            }
        }

        Item {
            id: panel

            readonly property var cur: win.apps[win.sel] || null

            x: 90
            width: 1000
            height: 660
            anchors.verticalCenter: parent.verticalCenter

            // swallow clicks inside the panel
            MouseArea { anchors.fill: parent }

            Text {
                id: status
                text: "// OVERDRIVE : " + DesktopEntries.applications.values.filter(e => !e.noDisplay).length + " APPS INDEXED"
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
                    text: "RUN"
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
                        cursorVisible: false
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
                            }
                        }

                        Text {
                            visible: !parent.text
                            text: "SEARCH"
                            color: Theme.dim
                            font: parent.font
                        }

                        // block cursor after the text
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

            Rectangle {
                id: rule
                anchors.top: head.bottom
                anchors.topMargin: 8
                width: 560 * root.reveal(0.05, 0.4)
                height: 1
                color: Theme.line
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
                    readonly property int windows: win.windowsOf(modelData).length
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
                                x: 20
                                anchors.verticalCenter: parent.verticalCenter
                                size: 24
                                appId: row.modelData.id
                            }

                            Text {
                                x: 56
                                y: 7
                                width: parent.width - 170
                                elide: Text.ElideRight
                                text: win.scrambled(row.modelData.name)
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
                                text: row.modelData.genericName || win.codeOf(row.modelData)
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
                                border.color: row.windows > 0 ? Theme.glitch : Theme.line

                                Text {
                                    id: tag
                                    anchors.centerIn: parent
                                    text: row.windows > 0 ? "RUNNING" : "READY"
                                    color: row.windows > 0 ? Theme.glitch : Theme.muted
                                    font.family: Theme.mono
                                    font.pixelSize: 11
                                    font.letterSpacing: 1
                                }
                            }
                        }

                        MouseArea {
                            anchors.fill: plate
                            hoverEnabled: true
                            onEntered: win.sel = row.index
                            onClicked: win.launch(row.index)
                        }
                    }
                }
            }

            // the pick, in detail
            Item {
                id: detail

                visible: panel.cur !== null
                x: 640
                y: rule.y + 18
                width: 340
                height: card.implicitHeight + 40
                opacity: root.reveal(0.2, 0.4)

                Rectangle {
                    anchors.fill: parent
                    color: Theme.surface
                    border.color: Theme.line
                }

                Ticks {
                    anchors.fill: parent
                    size: 12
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
                        text: panel.cur ? panel.cur.name : ""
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
                        text: panel.cur ? (panel.cur.comment || "") : ""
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
                                const e = panel.cur;
                                if (!e)
                                    return [];
                                const n = win.windowsOf(e).length;
                                return [
                                    ["STATE", n > 0 ? "RUNNING" : "READY", n > 0 ? Theme.glitch : Theme.fg],
                                    ["WINDOWS", n > 0 ? String(n) : "NONE", Theme.fg],
                                    ["TYPE", win.sourceOf(e), Theme.fg],
                                    ["CATEGORY", win.codeOf(e), Theme.fg],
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

            Text {
                id: foot
                anchors.bottom: parent.bottom
                opacity: root.reveal(0.3, 0.4)
                text: "[TYPE] FILTER   [↑↓] PICK   [ENTER] LAUNCH   [ALT+1-9] LAUNCH ROW   [TAB] FOCUS IF RUNNING   [ESC] CLOSE"
                color: Theme.glitch
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 1
            }
        }
    }
}
