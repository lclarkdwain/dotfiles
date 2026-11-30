// Sidebar (Super+N): quick toggles, screen recording and notification history, right edge
import QtQuick
import Qt.labs.folderlistmodel
import Quickshell
import Quickshell.Networking
import qs.components
import qs.services
import qs.theme

PanelOverlay {
    id: root

    readonly property bool shown: Panels.open === "sidebar"
    property string confirmDelete: ""

    onShownChanged: {
        Vpn.viewers += shown ? 1 : -1;
        Recorder.viewers += shown ? 1 : -1;
        confirmDelete = "";
    }

    name: "sidebar"

    ShellAction {
        name: "sidebar"
        description: "Toggle the sidebar: quick toggles, recordings and notifications"
        onTriggered: Panels.toggle("sidebar")
    }

    FolderListModel {
        id: recordings
        folder: "file://" + Recorder.folder
        nameFilters: ["*.mp4", "*.mkv", "*.webm"]
        showDirs: false
        sortField: FolderListModel.Time
    }

    // the panel plus its margins down to the screen corner, so the pointer can travel from corner to panel;
    // the panel sits inside it because its buttons block hover from reaching items behind them
    Item {
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.topMargin: 64
        anchors.bottom: parent.bottom
        width: 432 + 24

        HoverHandler {
            onHoveredChanged: Panels.sidebarHover.panelHovered = hovered
        }

        Frame {
            anchors.right: parent.right
            anchors.rightMargin: 12
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 24
            width: 432
            title: "CONTROL"
            subtitle: Qt.formatDate(today.date, "ddd dd.MM").toUpperCase()

            // the window lives all session, so the date needs a clock to roll over at midnight
            SystemClock {
                id: today
                precision: SystemClock.Hours
            }

            // swallow clicks inside the panel
            MouseArea { anchors.fill: parent }

            Column {
                id: top
                width: parent.width
                spacing: 8

                Heading { text: "◆  QUICK TOGGLES"; topPadding: 0 }

                Grid {
                    columns: 4
                    spacing: 8

                    QuickToggle {
                        glyph: Networking.wifiEnabled ? "󰖩" : "󰖪"
                        label: "WI-FI"
                        on: Networking.wifiEnabled
                        detail: !Networking.wifiEnabled ? "OFF" : Net.wifi ? Net.wifi.name : "ON"
                        onToggled: Networking.wifiEnabled = !Networking.wifiEnabled
                    }

                    QuickToggle {
                        glyph: Bt.enabled ? "󰂯" : "󰂲"
                        label: "BLUETOOTH"
                        on: Bt.enabled
                        available: Bt.adapter !== null
                        detail: !Bt.enabled ? "OFF" : Bt.connected > 0 ? Bt.connected + " CONNECTED" : "ON"
                        onToggled: Bt.adapter.enabled = !Bt.adapter.enabled
                    }

                    QuickToggle {
                        readonly property bool live: Audio.source !== null && Audio.source.audio !== null && !Audio.source.audio.muted
                        glyph: live ? "󰍬" : "󰍭"
                        label: "MIC"
                        on: live
                        available: Audio.source !== null && Audio.source.audio !== null
                        detail: live ? "LIVE" : "MUTED"
                        onToggled: Audio.source.audio.muted = !Audio.source.audio.muted
                    }

                    QuickToggle {
                        glyph: "󰂛"
                        label: "SILENT"
                        on: Toggles.dnd
                        detail: Toggles.dnd ? "NO POP-UPS" : "OFF"
                        onToggled: Toggles.dnd = !Toggles.dnd
                    }

                    QuickToggle {
                        glyph: "󰊗"
                        label: "GAME"
                        on: Toggles.gameMode
                        detail: Toggles.gameMode ? "NO EFFECTS" : "OFF"
                        onToggled: Toggles.gameMode = !Toggles.gameMode
                    }

                    QuickToggle {
                        glyph: "󰅶"
                        label: "AWAKE"
                        on: Toggles.keepAwake
                        detail: Toggles.keepAwake ? "NO SLEEP" : "OFF"
                        onToggled: Toggles.keepAwake = !Toggles.keepAwake
                    }

                    QuickToggle {
                        glyph: "󰖂"
                        label: "VPN"
                        on: Vpn.active !== null
                        available: Vpn.providers.length > 0 || Vpn.connections.length > 0
                        detail: Vpn.active ? Vpn.active.name : Vpn.providers.length || Vpn.connections.length ? "OFF" : "NONE"
                        onToggled: Vpn.toggle()
                    }

                    QuickToggle {
                        glyph: "󰒓"
                        label: "SETTINGS"
                        detail: "OPEN"
                        onToggled: Panels.openSettings()
                    }
                }

                Item { width: 1; height: 4 }

                Heading { text: "◆  RECORDING"; topPadding: 0 }

                Row {
                    spacing: 6

                    Repeater {
                        model: Recorder.recording ? [{ label: "■  STOP", args: [] }] : [
                            { label: "SCREEN", args: [] },
                            { label: "WITH SOUND", args: ["--sound"] },
                            { label: "REGION", args: ["--region"] }
                        ]

                        Rectangle {
                            id: rec
                            required property var modelData
                            width: label.implicitWidth + 20
                            height: 26
                            color: Recorder.recording ? Qt.alpha(Theme.alert, 0.25) : recArea.containsMouse ? Qt.alpha(Theme.accent, 0.15) : "transparent"
                            border.color: Recorder.recording ? Theme.alert : Theme.accent

                            Text {
                                id: label
                                anchors.centerIn: parent
                                text: rec.modelData.label
                                color: Recorder.recording ? Theme.alert : Theme.fg
                                font.family: Theme.ui
                                font.pixelSize: 11
                                font.bold: true
                                font.letterSpacing: 1
                            }

                            MouseArea {
                                id: recArea
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    Recorder.run(rec.modelData.args);
                                    // region needs the screen to pick from
                                    if (!Recorder.recording)
                                        Panels.close();
                                }
                            }
                        }
                    }

                    Note {
                        visible: Recorder.recording
                        anchors.verticalCenter: parent.verticalCenter
                        text: "●  RECORDING"
                        color: Theme.alert
                    }
                }

                Repeater {
                    model: recordings

                    ListRow {
                        id: file

                        required property string fileName
                        required property string filePath
                        required property int index

                        visible: index < 3
                        width: top.width
                        height: visible ? 28 : 0
                        onClicked: Quickshell.execDetached(["xdg-open", filePath])

                        Text {
                            x: 10
                            width: parent.width - 120
                            anchors.verticalCenter: parent.verticalCenter
                            elide: Text.ElideMiddle
                            text: file.fileName
                            color: Theme.fg
                            font.family: Theme.mono
                            font.pixelSize: 10
                        }

                        // two clicks to delete
                        Rectangle {
                            anchors.right: parent.right
                            anchors.rightMargin: 6
                            anchors.verticalCenter: parent.verticalCenter
                            width: del.implicitWidth + 12
                            height: 18
                            color: root.confirmDelete === file.filePath ? Theme.alert : "transparent"
                            border.color: root.confirmDelete === file.filePath ? Theme.alert : Theme.dim

                            Text {
                                id: del
                                anchors.centerIn: parent
                                text: root.confirmDelete === file.filePath ? "CONFIRM?" : "DELETE"
                                color: root.confirmDelete === file.filePath ? Theme.bright : Theme.dim
                                font.family: Theme.ui
                                font.pixelSize: 9
                                font.bold: true
                                font.letterSpacing: 1
                            }

                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    if (root.confirmDelete === file.filePath) {
                                        Quickshell.execDetached(["rm", "-f", "--", file.filePath]);
                                        root.confirmDelete = "";
                                    } else {
                                        root.confirmDelete = file.filePath;
                                    }
                                }
                            }
                        }
                    }
                }

                Note {
                    visible: recordings.count === 0
                    text: "NO RECORDINGS IN " + Recorder.folder.replace(Quickshell.env("HOME"), "~").toUpperCase()
                }

                Item { width: 1; height: 4 }

                Item {
                    width: parent.width
                    height: notifHeading.implicitHeight

                    Heading { id: notifHeading; text: "◆  NOTIFICATIONS  //  " + Notifs.history.count; topPadding: 0 }

                    Rectangle {
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        width: clearText.implicitWidth + 16
                        height: 20
                        color: "transparent"
                        border.color: clearArea.containsMouse ? Theme.accent : Theme.line

                        Text {
                            id: clearText
                            anchors.centerIn: parent
                            text: "CLEAR"
                            color: Theme.muted
                            font.family: Theme.ui
                            font.pixelSize: 10
                            font.bold: true
                            font.letterSpacing: 2
                        }

                        MouseArea {
                            id: clearArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: Notifs.clearHistory()
                        }
                    }
                }
            }

            ListView {
                anchors.top: top.bottom
                anchors.topMargin: 8
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                clip: true
                spacing: 8
                model: Notifs.history

                delegate: Rectangle {
                    required property var model

                    width: ListView.view.width
                    height: entry.implicitHeight + 16
                    color: Qt.alpha(Theme.surface, 0.8)
                    border.color: Theme.line

                    Rectangle {
                        width: 3
                        height: parent.height
                        color: model.critical ? Theme.alert : Theme.accent
                    }

                    Column {
                        id: entry

                        x: 14
                        y: 8
                        width: parent.width - 28
                        spacing: 2

                        Row {
                            spacing: 8

                            Text {
                                text: model.time
                                color: Theme.dim
                                font.family: Theme.mono
                                font.pixelSize: 10
                            }

                            Text {
                                text: model.app
                                color: model.critical ? Theme.alert : Theme.accent
                                font.family: Theme.ui
                                font.pixelSize: 11
                                font.bold: true
                                font.letterSpacing: 2
                            }
                        }

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: model.summary
                            color: Theme.fg
                            font.family: Theme.text
                            font.pixelSize: 13
                            font.weight: Font.DemiBold
                        }

                        Text {
                            width: parent.width
                            visible: text !== ""
                            text: model.body
                            textFormat: Text.PlainText
                            wrapMode: Text.Wrap
                            maximumLineCount: 3
                            elide: Text.ElideRight
                            color: Theme.muted
                            font.family: Theme.text
                            font.pixelSize: 11
                        }
                    }
                }

                Note {
                    visible: Notifs.history.count === 0
                    anchors.centerIn: parent
                    text: "NO NOTIFICATIONS"
                }
            }
        }
    }
}
