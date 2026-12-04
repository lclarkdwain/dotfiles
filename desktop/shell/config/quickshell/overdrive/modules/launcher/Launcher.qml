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
            launchEntry(apps[i]);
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
            width: 1360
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
                            } else if (e.key === Qt.Key_P && (e.modifiers & Qt.ControlModifier)) {
                                win.togglePin(win.apps[win.sel]);
                                e.accepted = true;
                            } else if (e.key >= Qt.Key_1 && e.key <= Qt.Key_8 && (e.modifiers & Qt.ControlModifier)) {
                                win.launchEntry(win.pinned[e.key - Qt.Key_1]);
                                e.accepted = true;
                            }
                        }

                        Text {
                            visible: !parent.text
                            text: "SEARCH"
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

                        // right-click pins or unpins, like Ctrl+P
                        MouseArea {
                            anchors.fill: plate
                            hoverEnabled: true
                            acceptedButtons: Qt.LeftButton | Qt.RightButton
                            onEntered: win.sel = row.index
                            onClicked: m => m.button === Qt.RightButton ? win.togglePin(row.modelData) : win.launch(row.index)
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
                text: "[TYPE] FILTER   [↑↓] PICK   [ENTER] LAUNCH   [ALT+1-9] LAUNCH ROW   [TAB] FOCUS IF RUNNING   [CTRL+P / RMB] PIN   [ESC] CLOSE"
                color: Theme.glitch
                font.family: Theme.mono
                font.pixelSize: 12
                font.letterSpacing: 1
            }
        }
    }
}
