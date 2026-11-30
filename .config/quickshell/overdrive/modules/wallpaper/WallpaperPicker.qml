// Wallpaper picker: carousel of the wallpaper folder; type to filter, Enter applies
import QtQuick
import QtQuick.Shapes
import Qt.labs.folderlistmodel
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    readonly property bool open: Panels.open === "wallpaper"
    readonly property string home: Quickshell.env("HOME")
    readonly property string folder: Quickshell.env("OVERDRIVE_WALLPAPERS") || (Quickshell.env("XDG_PICTURES_DIR") || home + "/Pictures") + "/Wallpapers"
    readonly property string thumbs: (Quickshell.env("XDG_CACHE_HOME") || home + "/.cache") + "/overdrive/thumbs"
    property string current: ""
    // bumped when new thumbnails are built, so failed images retry
    property int revision: 0

    function apply(path) {
        Quickshell.execDetached([home + "/.local/bin/overdrive-wallpaper", path]);
        current = path;
        Panels.close();
    }

    // the current wallpaper's path and the folder listing both arrive after the picker opens, so this runs
    // when either does; once it has found the image it stays put, so it never overrides the user's choice
    property bool preselected: false
    function preselect() {
        if (!open || preselected || current === "")
            return;
        for (let i = 0; i < images.count; i++)
            if (images.get(i, "filePath") === current) {
                list.currentIndex = i;
                preselected = true;
                return;
            }
    }

    onOpenChanged: {
        if (open) {
            preselected = false;
            readCurrent.running = true;
            buildThumbs.running = true;
        }
    }

    Process {
        id: readCurrent
        command: ["readlink", "-f", (Quickshell.env("XDG_STATE_HOME") || root.home + "/.local/state") + "/overdrive/wallpaper"]
        stdout: StdioCollector {
            onStreamFinished: {
                root.current = text.trim();
                root.preselect();
            }
        }
    }

    Process {
        id: buildThumbs
        command: [root.home + "/.local/bin/overdrive-wallpaper", "--thumbs"]
        onExited: root.revision++
    }

    IpcHandler {
        target: "wallpaper"
        function toggle(): void { Panels.toggle("wallpaper"); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "wallpaper"
        description: "Toggle the wallpaper picker"
        onPressed: Panels.toggle("wallpaper")
    }

    FolderListModel {
        id: images

        folder: "file://" + root.folder
        nameFilters: {
            const q = search.text.trim();
            return ["jpg", "jpeg", "png", "webp"].map(ext => "*" + q + "*." + ext);
        }
        caseSensitive: false
        showDirs: false
        sortField: FolderListModel.Name
        onCountChanged: root.preselect()
    }

    PanelWindow {
        id: win

        visible: root.open
        anchors.top: true
        anchors.bottom: true
        anchors.left: true
        anchors.right: true
        color: Qt.alpha(Theme.crust, 0.85)
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-wallpaper"
        WlrLayershell.keyboardFocus: root.open ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

        onVisibleChanged: {
            if (visible) {
                search.text = "";
                search.forceActiveFocus();
                root.preselect();
            }
        }

        MouseArea {
            anchors.fill: parent
            onClicked: Panels.close()
        }

        Column {
            anchors.centerIn: parent
            width: parent.width
            spacing: 22

            Column {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 4

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "//  " + String(images.count ? list.currentIndex + 1 : 0).padStart(3, "0") + " / " + String(images.count).padStart(3, "0")
                    color: Theme.accent
                    font.family: Theme.mono
                    font.pixelSize: 11
                    font.letterSpacing: 3
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "WALLPAPER"
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 30
                    font.bold: true
                    font.letterSpacing: 4
                }

                Row {
                    anchors.horizontalCenter: parent.horizontalCenter
                    spacing: 6

                    Text {
                        text: "›"
                        color: Theme.accent
                        font.family: Theme.mono
                        font.pixelSize: 15
                    }

                    TextInput {
                        id: search

                        width: 260
                        color: Theme.fg
                        selectionColor: Theme.selection
                        font.family: Theme.text
                        font.pixelSize: 15
                        Keys.onEscapePressed: Panels.close()
                        Keys.onLeftPressed: list.decrementCurrentIndex()
                        Keys.onRightPressed: list.incrementCurrentIndex()
                        Keys.onReturnPressed: if (list.currentItem) root.apply(list.currentItem.path)
                        Keys.onEnterPressed: if (list.currentItem) root.apply(list.currentItem.path)

                        Text {
                            visible: !parent.text
                            text: "FILTER_"
                            color: Theme.dim
                            font: parent.font
                        }
                    }
                }
            }

            ListView {
                id: list

                width: parent.width
                height: 300
                orientation: ListView.Horizontal
                spacing: 18
                model: images
                clip: false
                highlightRangeMode: ListView.StrictlyEnforceRange
                preferredHighlightBegin: (width - 400) / 2
                preferredHighlightEnd: (width + 400) / 2
                highlightMoveDuration: 220
                cacheBuffer: 2000

                // swallow clicks between cards
                MouseArea {
                    anchors.fill: parent
                    z: -1
                }

                delegate: Item {
                    id: card

                    required property int index
                    required property string fileName
                    required property string filePath
                    readonly property string path: filePath
                    readonly property bool cur: ListView.isCurrentItem
                    readonly property bool inUse: filePath === root.current

                    width: 400
                    height: 300
                    scale: cur ? 1 : 0.78
                    opacity: cur ? 1 : 0.5
                    Behavior on scale { NumberAnimation { duration: 200; easing.type: Easing.OutCubic } }
                    Behavior on opacity { NumberAnimation { duration: 200 } }

                    Image {
                        id: thumb

                        x: 8
                        y: 8
                        width: 384
                        height: 216
                        fillMode: Image.PreserveAspectCrop
                        asynchronous: true
                        cache: false
                        sourceSize: Qt.size(480, 270)
                        source: "file://" + root.thumbs + "/" + card.fileName + ".jpg?" + root.revision
                    }

                    Rectangle {
                        anchors.fill: thumb
                        visible: thumb.status !== Image.Ready
                        color: Theme.surface

                        Text {
                            anchors.centerIn: parent
                            text: "LOADING"
                            color: Theme.dim
                            font.family: Theme.mono
                            font.pixelSize: 11
                            font.letterSpacing: 2
                        }
                    }

                    // chamfered frame over the image
                    Shape {
                        x: 0
                        y: 0
                        width: 400
                        height: 232
                        preferredRendererType: Shape.CurveRenderer

                        ShapePath {
                            fillColor: "transparent"
                            strokeColor: card.cur ? Theme.accent : Theme.line
                            strokeWidth: card.cur ? 2 : 1
                            startX: 0
                            startY: 0
                            PathLine { x: 384; y: 0 }
                            PathLine { x: 400; y: 16 }
                            PathLine { x: 400; y: 232 }
                            PathLine { x: 16; y: 232 }
                            PathLine { x: 0; y: 216 }
                            PathLine { x: 0; y: 0 }
                        }
                    }

                    Hatch {
                        visible: card.cur
                        x: 300
                        y: 238
                        width: 92
                        height: 6
                        gap: 5
                        opacity: 0.6
                    }

                    Text {
                        x: 8
                        y: 252
                        width: 290
                        elide: Text.ElideRight
                        text: card.fileName.replace(/\.[^.]+$/, "").toUpperCase()
                        color: card.cur ? Theme.bright : Theme.muted
                        font.family: Theme.ui
                        font.pixelSize: 14
                        font.bold: true
                        font.letterSpacing: 1
                    }

                    Badge {
                        visible: card.inUse
                        x: 8
                        y: 274
                        text: "IN USE"
                        on: true
                    }

                    MouseArea {
                        width: 400
                        height: 232
                        cursorShape: Qt.PointingHandCursor
                        onClicked: card.cur ? root.apply(card.path) : list.currentIndex = card.index
                    }
                }

                WheelHandler {
                    onWheel: e => e.angleDelta.y < 0 ? list.incrementCurrentIndex() : list.decrementCurrentIndex()
                }
            }

            Note {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "[TYPE] FILTER    [← →] BROWSE    [ENTER / CLICK] APPLY    [ESC] CLOSE"
            }
        }
    }
}
