// Component gallery (dev only, `qs ipc call gallery toggle`): every component of the set in every state,
// on a chosen backdrop, beside the old component it replaces. Loads nothing until opened.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
// pages load by path, so the modules they show join the import graph here
import qs.modules.bar
import qs.modules.cards
import qs.modules.monitor
import qs.modules.today

Scope {
    id: root

    property bool open: false
    property int page: 4
    // "new", "old" or "both"
    property string mode: "new"
    // "wallpaper", "solid" or "busy"
    property string backdrop: "wallpaper"
    property string wallpaper: ""
    // old component name -> uses left in the shell, counted when the gallery opens
    property var uses: ({})
    readonly property var old: ["Key", "Value", "Note", "Heading", "Frame", "Hatch", "Rule", "Toggle", "QuickToggle", "Badge", "AlertChip", "BarAlert", "Seg", "Gauge", "SettingRow", "ListRow", "PanelOverlay"]
    readonly property int usesLeft: old.reduce((sum, k) => sum + (uses[k] || 0), 0)

    readonly property var pages: [
        { name: "SIZES", file: "SizesPage" },
        { name: "TEXT", file: "TextPage" },
        { name: "OUTLINES", file: "OutlinesPage" },
        { name: "HOLOGRAM", file: "HoloPage" },
        { name: "PANELS", file: "PanelsPage" },
        { name: "CONTROLS", file: "ControlsPage" },
        { name: "STATUS", file: "StatusPage" },
        { name: "DATA", file: "DataPage" },
        { name: "EFFECTS", file: "EffectsPage" },
        { name: "MEDIA", file: "MediaPage" },
        { name: "ACTIONS", file: "ActionsPage" },
        { name: "PANEL HOST", file: "HostPage" },
        { name: "BAR", file: "IslandsPage" },
        { name: "CARDS", file: "CardsPage" },
        { name: "CONTROLS PANEL", file: "ControlsPanelPage" },
        { name: "TODAY", file: "TodayPage" },
        { name: "SYSTEM MONITOR", file: "MonitorPage" },
        { name: "COMPOSITIONS", file: "CompositionsPage" },
        { name: "DRAFT · PHASE 8", file: "DraftPage" }
    ]

    IpcHandler {
        target: "gallery"
        function toggle(): void { root.open = !root.open; }
        function page(name: string): void {
            const i = root.pages.findIndex(p => p.name === name.toUpperCase());
            if (i >= 0)
                root.page = i;
            root.open = true;
        }
    }

    onOpenChanged: if (open) {
        counter.running = true;
        wallpaperPath.running = true;
    }

    Process {
        id: counter
        workingDirectory: Quickshell.shellDir
        command: ["sh", "-c", "grep -rhoE '\\b(" + root.old.join("|") + ") \\{' modules components | sort | uniq -c"]
        stdout: StdioCollector {
            onStreamFinished: {
                const out = {};
                for (const line of text.trim().split("\n")) {
                    const m = line.trim().match(/^(\d+) (\w+) \{$/);
                    if (m)
                        out[m[2]] = parseInt(m[1]);
                }
                root.uses = out;
            }
        }
    }

    Process {
        id: wallpaperPath
        command: ["readlink", "-f", (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/wallpaper"]
        stdout: StdioCollector { onStreamFinished: root.wallpaper = text.trim() }
    }

    // the panel host's demo panels, alive only while the gallery is
    LazyLoader {
        active: root.open
        DemoSurfaces {}
    }

    LazyLoader {
        active: root.open

        FloatingWindow {
            id: win

            title: "Overdrive Gallery"
            visible: true
            implicitWidth: 1440
            implicitHeight: 900
            minimumSize: Qt.size(1000, 640)
            color: Theme.crust
            onClosed: root.open = false

            Shortcut {
                sequence: "Escape"
                onActivated: root.open = false
            }

            // ---- backdrop, to judge see-through panels
            Image {
                anchors.fill: parent
                visible: root.backdrop === "wallpaper" && root.wallpaper !== ""
                source: root.wallpaper !== "" ? "file://" + root.wallpaper : ""
                fillMode: Image.PreserveAspectCrop
                asynchronous: true
                sourceSize.width: 1440
            }

            Hatch {
                anchors.fill: parent
                visible: root.backdrop === "busy"
                stripe: Qt.alpha(Theme.sign.memory, 0.5)
                gap: 9
            }

            // ---- toolbar
            Rectangle {
                id: toolbar
                width: parent.width
                height: Tokens.px(48)
                color: Qt.alpha(Theme.crust, 0.92)

                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }

                Row {
                    x: Tokens.s6
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Tokens.s7

                    TornText {
                        text: "OD//"
                        font.family: Theme.text
                        font.pixelSize: Tokens.title
                        font.bold: true
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Txt { role: "title"; text: "GALLERY"; anchors.verticalCenter: parent.verticalCenter }

                    Choice {
                        label: "BACKDROP"
                        options: ["WALLPAPER", "SOLID", "BUSY"]
                        current: ["wallpaper", "solid", "busy"].indexOf(root.backdrop)
                        onPicked: i => root.backdrop = ["wallpaper", "solid", "busy"][i]
                    }

                    Choice {
                        label: "SHOW"
                        options: ["NEW", "OLD", "BOTH"]
                        current: ["new", "old", "both"].indexOf(root.mode)
                        onPicked: i => root.mode = ["new", "old", "both"][i]
                    }

                    Button {
                        text: "↻ REPLAY"
                        anchors.verticalCenter: parent.verticalCenter
                        onClicked: pageLoader.reload()
                    }
                }

                Txt {
                    anchors.right: parent.right
                    anchors.rightMargin: Tokens.s6
                    anchors.verticalCenter: parent.verticalCenter
                    role: "caption"
                    text: "SCHEME · " + (Config.style.scheme || "").toUpperCase() + " (FOLLOWS THE DESKTOP)"
                }
            }

            // ---- page list
            Rectangle {
                id: nav
                y: toolbar.height
                width: Tokens.px(210)
                height: parent.height - toolbar.height - status.height
                color: Qt.alpha(Theme.mantle, 0.88)

                Rectangle { anchors.right: parent.right; width: 1; height: parent.height; color: Theme.line }

                Column {
                    y: Tokens.s5
                    width: parent.width

                    Repeater {
                        model: root.pages

                        Entry {
                            required property var modelData
                            required property int index
                            label: modelData.name
                            clickable: true
                            divider: false
                            selected: root.page === index
                            onClicked: root.page = index
                        }
                    }
                }

                Column {
                    x: Tokens.s6
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: Tokens.s6
                    spacing: Tokens.s2

                    Txt { role: "label"; text: "MIGRATION" }
                    Txt { role: "caption"; text: "OLD USES LEFT · " + root.usesLeft }
                }
            }

            // ---- the page
            Flickable {
                id: scroller
                x: nav.width
                y: toolbar.height
                width: parent.width - nav.width
                height: parent.height - toolbar.height - status.height
                contentHeight: pageLoader.height + 2 * Tokens.s7
                clip: true
                boundsBehavior: Flickable.StopAtBounds

                Txt {
                    x: Tokens.s7
                    y: Tokens.s6
                    role: "heading"
                    text: "// " + root.pages[root.page].name
                    font.pixelSize: Tokens.lead
                }

                Loader {
                    id: pageLoader
                    x: Tokens.s7
                    y: Tokens.s7 + Tokens.s6
                    width: scroller.width - 2 * Tokens.s7
                    source: "pages/" + root.pages[root.page].file + ".qml"
                    onSourceChanged: scroller.contentY = 0

                    function reload(): void {
                        const s = source;
                        source = "";
                        source = s;
                    }

                    onLoaded: {
                        item.width = Qt.binding(() => pageLoader.width);
                        item.mode = Qt.binding(() => root.mode);
                        item.uses = Qt.binding(() => root.uses);
                    }
                }
            }

            StatusLine {
                id: status
                anchors.bottom: parent.bottom
                width: parent.width
                note: "GALLERY · DEV ONLY"
            }
        }
    }

    // a labelled set of options, one lit
    component Choice: Row {
        id: choice

        property string label: ""
        property var options: []
        property int current: 0
        signal picked(int index)

        spacing: Tokens.s4
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined

        Txt { role: "label"; text: choice.label; anchors.verticalCenter: parent.verticalCenter }

        Repeater {
            model: choice.options

            Chip {
                required property string modelData
                required property int index
                text: modelData
                tone: choice.current === index ? "on" : "neutral"
                anchors.verticalCenter: parent.verticalCenter

                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: choice.picked(parent.index)
                }
            }
        }
    }
}
