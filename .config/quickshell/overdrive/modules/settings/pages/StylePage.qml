// Wallpaper grid and the palette, with buttons to edit and re-render it
import QtQuick
import Qt.labs.folderlistmodel
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property string home: Quickshell.env("HOME")
    readonly property string folder: Quickshell.env("OVERDRIVE_WALLPAPERS") || (Quickshell.env("XDG_PICTURES_DIR") || home + "/Pictures") + "/Wallpapers"
    readonly property string thumbs: (Quickshell.env("XDG_CACHE_HOME") || home + "/.cache") + "/overdrive/thumbs"
    property string current: ""
    property string status: ""

    Component.onCompleted: {
        readCurrent.running = true;
        buildThumbs.running = true;
    }

    Process {
        id: readCurrent
        command: ["readlink", "-f", (Quickshell.env("XDG_STATE_HOME") || root.home + "/.local/state") + "/overdrive/wallpaper"]
        stdout: StdioCollector {
            onStreamFinished: root.current = text.trim()
        }
    }

    Process {
        id: buildThumbs
        command: [root.home + "/.local/bin/overdrive-wallpaper", "--thumbs"]
    }

    Process {
        id: render
        command: ["sh", "-c", "\"$HOME/.local/bin/overdrive-theme\" && \"$HOME/.local/bin/overdrive-zen\""]
        onExited: code => root.status = code === 0 ? "THEME RE-RENDERED  //  RESTART APPS TO SEE IT" : "OVERDRIVE-THEME FAILED  //  RUN IT IN A TERMINAL"
    }

    FolderListModel {
        id: images
        folder: "file://" + root.folder
        nameFilters: ["*.jpg", "*.jpeg", "*.png", "*.webp"]
        caseSensitive: false
        showDirs: false
        sortField: FolderListModel.Name
    }

    Heading { text: "◆  WALLPAPER  //  " + images.count; topPadding: 0 }

    Grid {
        id: grid
        columns: Math.max(1, Math.floor((root.width - 12) / 168))
        spacing: 8

        Repeater {
            model: images

            Item {
                id: tile

                required property string fileName
                required property string filePath
                readonly property bool inUse: filePath === root.current

                width: 160
                height: 90

                Image {
                    anchors.fill: parent
                    anchors.margins: 2
                    fillMode: Image.PreserveAspectCrop
                    asynchronous: true
                    sourceSize: Qt.size(320, 180)
                    source: "file://" + root.thumbs + "/" + tile.fileName + ".jpg"
                }

                Rectangle {
                    anchors.fill: parent
                    color: "transparent"
                    border.color: tile.inUse ? Theme.accent : area.containsMouse ? Theme.accentSoft : Theme.line
                    border.width: tile.inUse ? 2 : 1
                }

                Badge {
                    visible: tile.inUse
                    x: 6
                    y: 6
                    text: "IN USE"
                    on: true
                }

                MouseArea {
                    id: area
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: {
                        Quickshell.execDetached([root.home + "/.local/bin/overdrive-wallpaper", tile.filePath]);
                        root.current = tile.filePath;
                    }
                }
            }
        }
    }

    Heading { text: "◆  PALETTE" }

    Note {
        width: parent.width
        wrapMode: Text.Wrap
        text: "EVERY COLOUR COMES FROM ~/.config/overdrive/palette.toml. EDIT IT, THEN RE-RENDER TO UPDATE THE SHELL, TERMINALS, EDITORS, GTK, QT, ZEN AND THE REST."
    }

    Flow {
        width: parent.width
        spacing: 6

        Repeater {
            model: [
                { name: "BG", color: Theme.bg }, { name: "SURFACE", color: Theme.surface }, { name: "LINE", color: Theme.line },
                { name: "SELECTION", color: Theme.selection }, { name: "DIM", color: Theme.dim }, { name: "MUTED", color: Theme.muted },
                { name: "FG", color: Theme.fg }, { name: "ACCENT", color: Theme.accent }, { name: "ACCENT HI", color: Theme.accentHi },
                { name: "WARN", color: Theme.warn }, { name: "ALERT", color: Theme.alert }
            ]

            Column {
                required property var modelData
                spacing: 3

                Rectangle {
                    width: 70
                    height: 36
                    color: parent.modelData.color
                    border.color: Theme.line
                }

                Note { text: parent.modelData.name }
            }
        }
    }

    Row {
        spacing: 8

        Button {
            text: "EDIT PALETTE"
            onClicked: Quickshell.execDetached([...Config.terminal, "nvim", root.home + "/.config/overdrive/palette.toml"])
        }

        Button {
            text: "RE-RENDER THEME"
            primary: true
            onClicked: {
                root.status = "RENDERING...";
                render.running = true;
            }
        }
    }

    Note {
        visible: root.status !== ""
        text: root.status
        color: root.status.includes("FAILED") ? Theme.alert : Theme.accentHi
    }
}
