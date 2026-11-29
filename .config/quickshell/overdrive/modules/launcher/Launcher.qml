// App launcher: numbered list with a staircase offset, type to search
import QtQuick
import QtQuick.Shapes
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
    property real intro: 0

    onOpenChanged: {
        intro = 0;
        if (open)
            introAnim.restart();
        else
            introAnim.stop();
    }

    NumberAnimation {
        id: introAnim
        target: root
        property: "intro"
        from: 0
        to: 1
        duration: 650
        easing.type: Easing.OutCubic
    }

    IpcHandler {
        target: "launcher"
        function toggle(): void { Panels.toggle("launcher"); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "launcher"
        description: "Toggle the app launcher"
        onPressed: Panels.toggle("launcher")
    }

    PanelWindow {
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

        visible: root.open
        anchors.top: true
        anchors.bottom: true
        anchors.left: true
        anchors.right: true
        color: Qt.alpha(Theme.crust, 0.85)
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-launcher"
        WlrLayershell.keyboardFocus: root.open ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

        onAppsChanged: sel = 0
        onVisibleChanged: {
            if (visible) {
                input.text = "";
                sel = 0;
                input.forceActiveFocus();
            }
        }

        MouseArea {
            anchors.fill: parent
            onClicked: Panels.close()
        }

        Item {
            id: panel

            x: 90
            width: 640
            height: 640
            anchors.verticalCenter: parent.verticalCenter

            // swallow clicks inside the panel
            MouseArea { anchors.fill: parent }

            Rectangle {
                x: -20
                width: 3
                height: panel.height * Math.min(1, root.intro * 1.5)
                color: Theme.accent
                opacity: 0.85
            }

            Hatch {
                x: -20
                y: -12
                width: 52
                height: 9
                gap: 5
                opacity: 0.75 * Math.min(1, root.intro * 3)
            }

            Text {
                id: status
                text: "//  OVERDRIVE  —  READY"
                opacity: Math.min(1, root.intro * 3)
                color: Theme.accent
                font.family: Theme.mono
                font.pixelSize: 11
                font.letterSpacing: 2
            }

            Text {
                anchors.right: rule.right
                text: win.pad(Math.min(win.sel + 1, 999)) + " / " + win.pad(win.apps.length)
                opacity: Math.min(1, root.intro * 3)
                color: Theme.dim
                font.family: Theme.mono
                font.pixelSize: 11
                font.letterSpacing: 2
            }

            Row {
                id: head

                anchors.top: status.bottom
                anchors.topMargin: 10
                spacing: 14

                Text {
                    id: title
                    text: "APPS"
                    x: -(1 - Math.min(1, root.intro * 3)) * 24
                    opacity: Math.min(1, root.intro * 4)
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 32
                    font.bold: true
                    font.letterSpacing: 3
                }

                Row {
                    anchors.baseline: title.baseline
                    spacing: 6

                    Text {
                        text: "›"
                        color: Theme.accent
                        font.family: Theme.mono
                        font.pixelSize: 15
                    }

                    TextInput {
                        id: input

                        width: 340
                        color: Theme.fg
                        selectionColor: Theme.selection
                        font.family: Theme.text
                        font.pixelSize: 15
                        onTextChanged: win.query = text
                        Keys.onEscapePressed: Panels.close()
                        Keys.onDownPressed: win.sel = Math.min(win.sel + 1, win.apps.length - 1)
                        Keys.onUpPressed: win.sel = Math.max(win.sel - 1, 0)
                        Keys.onReturnPressed: win.launch(win.sel)
                        Keys.onEnterPressed: win.launch(win.sel)
                        Keys.onPressed: e => {
                            if (e.key === Qt.Key_PageDown) {
                                win.sel = Math.min(win.sel + 8, win.apps.length - 1);
                                e.accepted = true;
                            } else if (e.key === Qt.Key_PageUp) {
                                win.sel = Math.max(win.sel - 8, 0);
                                e.accepted = true;
                            } else if (e.key >= Qt.Key_1 && e.key <= Qt.Key_9 && (e.modifiers & Qt.AltModifier)) {
                                win.launch(list.topIdx + e.key - Qt.Key_1);
                                e.accepted = true;
                            }
                        }

                        Text {
                            visible: !parent.text
                            text: "SEARCH_"
                            color: Theme.dim
                            font: parent.font
                        }
                    }
                }
            }

            Rectangle {
                id: rule
                anchors.top: head.bottom
                anchors.topMargin: 8
                width: 540 * Math.min(1, root.intro * 1.8)
                height: 1
                color: Theme.accent
                opacity: 0.6
            }

            Repeater {
                model: 55

                Rectangle {
                    required property int index
                    x: index * 10
                    y: rule.y + 1
                    width: 1
                    height: index % 5 === 0 ? 6 : 3
                    color: Theme.accent
                    opacity: x < rule.width ? 0.5 : 0
                }
            }

            Rectangle {
                x: 586
                y: rule.y + 22
                width: 1
                height: 170 * Math.min(1, root.intro * 1.4)
                color: Theme.dim
                opacity: 0.6
            }

            ListView {
                id: list

                readonly property int topIdx: Math.max(0, indexAt(10, contentY + 4))

                function ensure(i) {
                    const top = i * 48;
                    const bottom = top + 40;
                    if (top < contentY)
                        contentY = top;
                    else if (bottom > contentY + height)
                        contentY = bottom - height;
                }

                anchors.top: rule.bottom
                anchors.topMargin: 16
                anchors.left: parent.left
                anchors.bottom: foot.top
                anchors.bottomMargin: 16
                width: 580
                clip: true
                spacing: 8
                model: win.apps
                highlightFollowsCurrentItem: false
                Behavior on contentY { NumberAnimation { duration: 190; easing.type: Easing.OutCubic } }

                Connections {
                    target: win
                    function onSelChanged() { list.ensure(win.sel); }
                }

                delegate: Item {
                    id: row

                    required property var modelData
                    required property int index
                    readonly property bool cur: index === win.sel
                    readonly property int vis: index - list.topIdx
                    // staircase offset by visible position
                    property real shift: [24, 14, 6, 0, 0, 4, 10, 20, 30][Math.max(0, Math.min(8, vis))]
                    // rows lower on screen arrive a beat later
                    readonly property real prog: Math.max(0, Math.min(1, (root.intro - 0.04 - Math.max(0, vis) * 0.045) / 0.4))

                    width: list.width
                    height: 40
                    Behavior on shift { NumberAnimation { duration: 190; easing.type: Easing.OutCubic } }

                    Item {
                        width: parent.width
                        height: parent.height
                        x: (1 - row.prog) * -90
                        opacity: row.prog

                        Rectangle {
                            id: num
                            x: row.shift
                            width: 26
                            height: 26
                            anchors.verticalCenter: parent.verticalCenter
                            color: "transparent"
                            border.color: row.cur ? Theme.accent : Theme.line

                            Text {
                                anchors.centerIn: parent
                                text: row.index + 1
                                color: row.cur ? Theme.fg : Theme.dim
                                font.family: Theme.mono
                                font.pixelSize: 12
                            }
                        }

                        Item {
                            id: plate

                            x: num.x + num.width + 10 + (row.cur ? 12 : 0)
                            width: 440
                            height: parent.height
                            Behavior on x { NumberAnimation { duration: 150; easing.type: Easing.OutCubic } }

                            Shape {
                                anchors.fill: parent
                                preferredRendererType: Shape.CurveRenderer

                                ShapePath {
                                    fillColor: row.cur ? Qt.alpha(Theme.accent, 0.16) : Qt.alpha(Theme.bg, 0.8)
                                    strokeColor: row.cur ? Theme.accent : Qt.alpha(Theme.accent, 0.3)
                                    strokeWidth: 1
                                    startX: 0
                                    startY: 0
                                    PathLine { x: plate.width - 12; y: 0 }
                                    PathLine { x: plate.width; y: 12 }
                                    PathLine { x: plate.width; y: plate.height }
                                    PathLine { x: 0; y: plate.height }
                                    PathLine { x: 0; y: 0 }
                                }
                            }

                            Rectangle {
                                visible: row.cur
                                width: 3
                                height: parent.height
                                color: Theme.accent
                            }

                            Hatch {
                                visible: row.cur
                                x: plate.width - 110
                                y: plate.height - 8
                                width: 56
                                height: 5
                                gap: 4
                                opacity: 0.55
                            }

                            AppIcon {
                                x: 12
                                anchors.verticalCenter: parent.verticalCenter
                                size: 22
                                appId: row.modelData.id
                            }

                            Text {
                                x: 44
                                y: 5
                                width: parent.width - 190
                                elide: Text.ElideRight
                                text: row.modelData.name
                                color: row.cur ? Theme.bright : Theme.fg
                                font.family: Theme.text
                                font.pixelSize: 14
                                font.weight: Font.DemiBold
                            }

                            Rectangle {
                                x: 44
                                y: 24
                                width: source.implicitWidth + 10
                                height: 12
                                color: "transparent"
                                border.color: row.cur ? Theme.accent : Theme.dim

                                Text {
                                    id: source
                                    anchors.centerIn: parent
                                    text: win.sourceOf(row.modelData)
                                    color: row.cur ? Theme.accent : Theme.dim
                                    font.family: Theme.ui
                                    font.pixelSize: 8
                                    font.bold: true
                                    font.letterSpacing: 1
                                }
                            }

                            Text {
                                anchors.right: code.left
                                anchors.rightMargin: 12
                                anchors.verticalCenter: parent.verticalCenter
                                text: (row.modelData.genericName || "").toUpperCase().slice(0, 20)
                                color: Theme.dim
                                font.family: Theme.text
                                font.pixelSize: 9
                                font.letterSpacing: 1
                            }

                            Rectangle {
                                id: code
                                anchors.right: parent.right
                                anchors.rightMargin: 16
                                anchors.verticalCenter: parent.verticalCenter
                                width: 52
                                height: 20
                                color: row.cur ? Theme.accent : "transparent"
                                border.color: row.cur ? Theme.accent : Theme.dim

                                Text {
                                    anchors.centerIn: parent
                                    text: win.codeOf(row.modelData)
                                    color: row.cur ? Theme.bg : Theme.muted
                                    font.family: Theme.ui
                                    font.pixelSize: 11
                                    font.bold: true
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

            Text {
                id: foot
                anchors.bottom: parent.bottom
                opacity: Math.min(1, root.intro * 2)
                text: "[TYPE] SEARCH    [↑ ↓] NAVIGATE    [ENTER] LAUNCH    [ESC] CLOSE        " + win.apps.length + " ENTRIES"
                color: Theme.dim
                font.family: Theme.mono
                font.pixelSize: 10
                font.letterSpacing: 1
            }
        }
    }
}
