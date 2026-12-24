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
    loading: readCurrent.running

    readonly property string home: Quickshell.env("HOME")
    readonly property string schemes: (Quickshell.env("XDG_CONFIG_HOME") || home + "/.config") + "/overdrive/schemes"
    readonly property string folder: Quickshell.env("OVERDRIVE_WALLPAPERS") || (Quickshell.env("XDG_PICTURES_DIR") || home + "/Pictures") + "/Wallpapers"
    readonly property string thumbs: (Quickshell.env("XDG_CACHE_HOME") || home + "/.cache") + "/overdrive/thumbs"
    property string current: ""
    property string status: ""
    // the scheme to go back to when a render fails
    property string before: ""
    toast: status
    toastBad: status.includes("FAILED")
    toastBusy: Jobs.rendering
    // the wallpaper grid is a sub-page; the overview shows the current one and the schemes
    property bool browsing: false

    function browse(on) {
        browsing = on;
        contentY = 0;
    }

    function setWallpaper(path) {
        if (acting)
            return;
        wanted = path;
        act("WALLPAPER", ["overdrive", "wallpaper", "set", path]);
    }

    property string wanted: ""
    onActed: (label, ok) => {
        if (ok && label === "WALLPAPER")
            current = wanted;
    }

    // any wallpaper but the current one
    function randomWallpaper() {
        if (images.count < 2)
            return;
        let path = current;
        while (path === current)
            path = images.get(Math.floor(Math.random() * images.count), "filePath");
        setWallpaper(path);
    }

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
        command: ["overdrive", "wallpaper", "thumbs"]
    }

    // save the choice and render it; overdrive theme also reloads Hyprland, kitty and Zen
    function apply(name) {
        if (Jobs.rendering)
            return;
        before = Config.style.scheme;
        Config.style.scheme = name;
        status = "APPLYING " + name.toUpperCase() + "...";
        Jobs.render(name);
    }

    Connections {
        target: Jobs
        function onRendered(scheme, ok) {
            if (!ok && root.before !== "")
                Config.style.scheme = root.before;
            root.status = ok ? "SCHEME APPLIED  //  GTK, QT, BTOP AND ZEN ON THEIR NEXT LAUNCH" : "THEME RENDER FAILED  //  RUN overdrive theme render IN A TERMINAL";
        }
    }

    FolderListModel {
        id: images
        folder: "file://" + root.folder
        nameFilters: ["*.jpg", "*.jpeg", "*.png", "*.webp"]
        caseSensitive: false
        showDirs: false
        sortField: FolderListModel.Name
    }

    Row {
        visible: root.browsing
        spacing: 8

        Button {
            text: "‹  BACK"
            onClicked: root.browse(false)
        }

        Button {
            text: "RANDOM"
            onClicked: root.randomWallpaper()
        }

        Heading {
            text: "WALLPAPERS : " + images.count
            topPadding: 0
            anchors.verticalCenter: parent.verticalCenter
        }
    }

    Grid {
        id: grid
        visible: root.browsing
        columns: Math.max(1, Math.floor((root.width - 12) / 168))
        spacing: 8

        Repeater {
            model: images

            Item {
                id: tile

                required property string fileName
                required property string filePath
                readonly property bool inUse: filePath === root.current

                readonly property bool navigable: true
                Keys.onPressed: event => tileRing.key(event)
                FocusRing { id: tileRing; out: 0; onPressed: root.setWallpaper(tile.filePath) }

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
                    onClicked: root.setWallpaper(tile.filePath)
                }
            }
        }
    }

    Column {
        visible: !root.browsing
        width: parent.width
        spacing: 10

        SettingsSection {
            title: "WALLPAPER"

            Row {
                spacing: 16

                Item {
                    width: 320
                    height: 180

                    Image {
                        anchors.fill: parent
                        anchors.margins: 2
                        fillMode: Image.PreserveAspectCrop
                        asynchronous: true
                        sourceSize: Qt.size(640, 360)
                        source: root.current !== "" ? "file://" + root.current : ""
                    }

                    Rectangle {
                        anchors.fill: parent
                        color: "transparent"
                        border.color: Theme.accent
                    }
                }

                Column {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8

                    Text {
                        width: 360
                        elide: Text.ElideMiddle
                        text: root.current !== "" ? root.current.split("/").pop() : "NO WALLPAPER SET"
                        color: Theme.fg
                        font.family: Theme.ui
                        font.pixelSize: 16
                        font.bold: true
                        font.letterSpacing: 1
                    }

                    Note { text: images.count + " IN " + root.folder.replace(root.home, "~").toUpperCase() }

                    Row {
                        spacing: 8

                        Button {
                            text: "BROWSE  ›"
                            primary: true
                            onClicked: root.browse(true)
                        }

                        Button {
                            text: "RANDOM"
                            onClicked: root.randomWallpaper()
                        }
                    }
                }
            }
        }

        SettingsSection {
            title: "COLOUR SCHEME"

            Note {
                width: parent.width
                wrapMode: Text.Wrap
                text: "ONE SCHEME COLOURS THE SHELL, HYPRLAND, LOCK SCREEN, TERMINALS, EDITORS, GTK, QT AND ZEN. DYNAMIC TAKES ITS COLOURS FROM THE WALLPAPER AND FOLLOWS EVERY CHANGE. GTK, QT, BTOP AND ZEN PICK IT UP ON THEIR NEXT LAUNCH."
            }

            FolderListModel {
                id: schemeFiles
                folder: "file://" + root.schemes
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
                        names.sort((a, b) => (b === "signal") - (a === "signal") || a.localeCompare(b));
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
                            path: card.isDynamic ? "" : root.schemes + "/" + card.modelData + ".toml"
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

                        readonly property bool navigable: true
                        Keys.onPressed: event => cardRing.key(event)
                        FocusRing { id: cardRing; onPressed: root.apply(card.modelData) }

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
        }

        SettingsSection {
            title: "ACTIVE COLOURS"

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
                    onClicked: Jobs.open("a terminal", [...Config.promptTerminal, "nvim", root.schemes + "/" + Config.style.scheme + ".toml"])
                }

                Button {
                    text: "RE-RENDER THEME"
                    busy: Jobs.rendering
                    primary: true
                    onClicked: root.apply(Config.style.scheme)
                }
            }
        }

        SettingsSection {
            title: "MOTION"

            SettingRow {
                label: "GLITCH TRANSITIONS"
                description: "Tear panels in and out with a colour split. Off opens and closes them instantly."
                Toggle { on: Config.style.glitch; onToggled: Config.style.glitch = !Config.style.glitch }
            }

            SettingRow {
                label: "UI SOUNDS"
                description: "Short sounds for a screenshot, recording start and stop, critical notifications, and arming a kill."
                Toggle { on: Config.style.sounds; onToggled: Config.style.sounds = !Config.style.sounds }
            }
        }
    }
}
