// Wallpaper grid and colour schemes; picking a scheme renders it into every app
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

    // save the choice and render it; overdrive-theme also reloads Hyprland, kitty and Zen
    function apply(name) {
        Config.style.scheme = name;
        status = "APPLYING " + name.toUpperCase() + "...";
        render.command = [home + "/.local/bin/overdrive-theme", "--scheme", name];
        render.running = true;
    }

    Process {
        id: render
        onExited: code => root.status = code === 0 ? "SCHEME APPLIED  //  GTK, QT, BTOP, ZEN AND SPOTIFY ON THEIR NEXT LAUNCH" : "OVERDRIVE-THEME FAILED  //  RUN IT IN A TERMINAL"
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

    Heading { text: "◆  COLOUR SCHEME" }

    Note {
        width: parent.width
        wrapMode: Text.Wrap
        text: "ONE SCHEME COLOURS THE SHELL, HYPRLAND, LOCK SCREEN, TERMINALS, EDITORS, GTK, QT, ZEN AND SPOTIFY. DYNAMIC TAKES ITS COLOURS FROM THE WALLPAPER AND FOLLOWS EVERY CHANGE. GTK, QT, BTOP, ZEN AND SPOTIFY PICK IT UP ON THEIR NEXT LAUNCH."
    }

    FolderListModel {
        id: schemeFiles
        folder: "file://" + root.home + "/.config/overdrive/schemes"
        nameFilters: ["*.toml"]
        showDirs: false
        sortField: FolderListModel.Name
    }

    Flow {
        width: parent.width
        spacing: 8

        Repeater {
            // the default first, then the rest by name, then dynamic
            model: {
                const names = [];
                for (let i = 0; i < schemeFiles.count; i++)
                    names.push(schemeFiles.get(i, "fileBaseName"));
                names.sort((a, b) => (b === "overdrive") - (a === "overdrive") || a.localeCompare(b));
                return names.concat(["dynamic"]);
            }

            Item {
                id: card

                required property string modelData
                readonly property bool active: Config.style.scheme === modelData
                readonly property bool isDynamic: modelData === "dynamic"
                property string src: ""

                // a colour from the scheme file; dynamic shows the live colours while it is active
                function pick(key, live) {
                    if (isDynamic)
                        return active ? live : Theme.line;
                    const m = src.match(new RegExp("^" + key + "\\s*=\\s*\"(#[0-9a-fA-F]{6})\"", "m"));
                    return m ? m[1] : Theme.line;
                }

                width: 156
                height: 92

                FileView {
                    path: card.isDynamic ? "" : root.home + "/.config/overdrive/schemes/" + card.modelData + ".toml"
                    watchChanges: true
                    onFileChanged: reload()
                    onLoaded: card.src = text()
                }

                Rectangle {
                    anchors.fill: parent
                    color: card.active ? Qt.alpha(Theme.accent, 0.12) : pickArea.containsMouse ? Theme.surface : "transparent"
                    border.color: card.active ? Theme.accent : Theme.line
                }

                Column {
                    anchors.fill: parent
                    anchors.margins: 10
                    spacing: 8

                    Text {
                        text: card.modelData.toUpperCase()
                        color: card.active ? Theme.accentHi : Theme.fg
                        font.family: Theme.ui
                        font.pixelSize: 15
                        font.bold: true
                        font.letterSpacing: 2
                    }

                    Row {
                        spacing: 0

                        Repeater {
                            model: [
                                card.pick("bg", Theme.bg), card.pick("surface", Theme.surface), card.pick("muted", Theme.muted),
                                card.pick("accent", Theme.accent), card.pick("accent_hi", Theme.accentHi)
                            ]

                            Rectangle {
                                required property var modelData
                                width: 27
                                height: 22
                                color: modelData
                            }
                        }
                    }

                    Note {
                        text: card.isDynamic ? "FROM WALLPAPER" : card.active ? "ACTIVE" : ""
                    }
                }

                MouseArea {
                    id: pickArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.apply(card.modelData)
                }
            }
        }
    }

    Heading { text: "◆  ACTIVE COLOURS" }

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
            visible: Config.style.scheme !== "dynamic"
            text: "EDIT SCHEME"
            onClicked: Quickshell.execDetached([...Config.terminal, "nvim", root.home + "/.config/overdrive/schemes/" + Config.style.scheme + ".toml"])
        }

        Button {
            text: "RE-RENDER THEME"
            primary: true
            onClicked: root.apply(Config.style.scheme)
        }
    }

    Note {
        visible: root.status !== ""
        text: root.status
        color: root.status.includes("FAILED") ? Theme.alert : Theme.accentHi
    }
}
