// Dashboard media tab: cover and visualiser, track, progress, controls and the list of players
import QtQuick
import QtQuick.Layouts
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    readonly property var p: Media.player

    RowLayout {
        anchors.fill: parent
        spacing: 12

        Card {
            Layout.preferredWidth: 300
            Layout.fillHeight: true
            title: "NOW PLAYING"

            // square cover as wide as the card; the visualiser takes the height left below it
            ColumnLayout {
                anchors.fill: parent
                spacing: 10

                Cover {
                    Layout.fillWidth: true
                    Layout.preferredHeight: width
                }

                Visualiser {
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                }
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 12

            // the track takes the free height, its details and controls centred as one group
            Card {
                Layout.fillWidth: true
                Layout.fillHeight: true
                title: root.p ? (root.p.identity || "PLAYER").toUpperCase() : "MEDIA"
                note: !root.p ? "" : Media.playing ? "PLAYING  ●" : "PAUSED"

                ColumnLayout {
                    anchors.fill: parent
                    spacing: 6

                    Item { Layout.fillHeight: true }

                    Text {
                        Layout.fillWidth: true
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                        text: Media.plain(root.p ? (root.p.trackTitle || "UNKNOWN TRACK") : "NOTHING PLAYING")
                        textFormat: Text.PlainText
                        color: Theme.bright
                        font.family: Theme.text
                        font.pixelSize: 24
                        font.weight: Font.DemiBold
                    }

                    Text {
                        Layout.fillWidth: true
                        elide: Text.ElideRight
                        text: Media.plain(root.p ? (root.p.trackArtist || "") : "START MUSIC OR A VIDEO")
                        color: Theme.fg
                        font.family: Theme.text
                        font.pixelSize: 15
                    }

                    Text {
                        Layout.fillWidth: true
                        elide: Text.ElideRight
                        visible: text !== ""
                        text: root.p && root.p.trackAlbum ? root.p.trackAlbum.toUpperCase() : ""
                        color: Theme.dim
                        font.family: Theme.text
                        font.pixelSize: 11
                        font.letterSpacing: 1
                    }

                    Item { Layout.preferredHeight: 14 }

                    RowLayout {
                        Layout.fillWidth: true
                        spacing: 8

                        Text {
                            text: Media.fmt(root.p ? root.p.position : 0)
                            color: Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 11
                        }

                        Slider {
                            Layout.fillWidth: true
                            Layout.preferredHeight: 12
                            count: 40
                            on: Theme.sign.audio
                            value: root.p && root.p.length > 0 ? root.p.position / root.p.length * 100 : 0
                            onMoved: v => { if (root.p && root.p.canSeek && root.p.length > 0) root.p.position = v / 100 * root.p.length; }
                        }

                        Text {
                            text: Media.fmt(root.p ? root.p.length : 0)
                            color: Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 11
                        }
                    }

                    Row {
                        spacing: 14

                        MediaControls {}

                        Key { text: "VOL" }

                        Slider {
                            width: 100
                            height: 12
                            count: 12
                            on: Theme.sign.audio
                            anchors.verticalCenter: parent.verticalCenter
                            value: root.p && root.p.volumeSupported ? root.p.volume * 100 : 100
                            onMoved: v => { if (root.p && root.p.volumeSupported) root.p.volume = v / 100; }
                        }
                    }

                    Item { Layout.fillHeight: true }
                }
            }

            // as tall as its rows: 28 for the title strip and 12 bottom padding
            Card {
                Layout.fillWidth: true
                Layout.preferredHeight: 40 + playerList.implicitHeight
                title: "PLAYERS"
                note: Media.players.length + " FOUND"

                Column {
                    id: playerList
                    width: parent.width
                    spacing: 6

                    Repeater {
                        model: Media.players

                        ListRow {
                            id: row

                            required property var modelData
                            required property int index

                            width: parent.width
                            height: 32
                            active: modelData === Media.player
                            onClicked: Media.pick = modelData.dbusName

                            Text {
                                x: 12
                                width: parent.width - 110
                                anchors.verticalCenter: parent.verticalCenter
                                elide: Text.ElideRight
                                text: Media.plain((row.modelData.identity || "PLAYER").toUpperCase() + (row.modelData.trackTitle ? "  —  " + row.modelData.trackTitle : ""))
                                textFormat: Text.PlainText
                                color: row.active ? Theme.bright : Theme.fg
                                font.family: Theme.text
                                font.pixelSize: 12
                                font.weight: Font.DemiBold
                            }

                            Badge {
                                anchors.right: parent.right
                                anchors.rightMargin: 12
                                anchors.verticalCenter: parent.verticalCenter
                                text: row.modelData.isPlaying ? "PLAYING" : "IDLE"
                                on: row.modelData.isPlaying
                            }
                        }
                    }

                    Note {
                        visible: Media.players.length === 0
                        text: "NO PLAYERS"
                    }
                }
            }
        }
    }
}
