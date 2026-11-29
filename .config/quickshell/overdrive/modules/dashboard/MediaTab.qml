// Dashboard media tab: cover and visualiser, track, progress, controls and the list of players
import QtQuick
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    readonly property var p: Media.player

    Row {
        anchors.fill: parent
        spacing: 12

        Card {
            width: 300
            height: parent.height
            title: "NOW PLAYING"

            Column {
                spacing: 10

                Cover {
                    width: 274
                    height: 274
                }

                Visualiser {
                    width: 274
                    height: 36
                }
            }
        }

        Column {
            width: parent.width - 312
            height: parent.height
            spacing: 12

            Card {
                width: parent.width
                height: 210
                title: root.p ? (root.p.identity || "PLAYER").toUpperCase() : "MEDIA"
                note: !root.p ? "" : Media.playing ? "PLAYING  ●" : "PAUSED"

                Column {
                    width: parent.width
                    spacing: 6

                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        text: root.p ? (root.p.trackTitle || "UNKNOWN TRACK") : "NOTHING PLAYING"
                        color: Theme.bright
                        font.family: Theme.text
                        font.pixelSize: 24
                        font.weight: Font.DemiBold
                    }

                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        text: root.p ? (root.p.trackArtist || "") : "START MUSIC OR A VIDEO"
                        color: Theme.fg
                        font.family: Theme.text
                        font.pixelSize: 15
                    }

                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        text: root.p && root.p.trackAlbum ? root.p.trackAlbum.toUpperCase() : ""
                        color: Theme.dim
                        font.family: Theme.text
                        font.pixelSize: 11
                        font.letterSpacing: 1
                    }

                    Item { width: 1; height: 6 }

                    Row {
                        spacing: 8

                        Text {
                            text: Media.fmt(root.p ? root.p.position : 0)
                            color: Theme.muted
                            font.family: Theme.mono
                            font.pixelSize: 11
                            anchors.verticalCenter: parent.verticalCenter
                        }

                        Slider {
                            width: 380
                            height: 12
                            count: 40
                            anchors.verticalCenter: parent.verticalCenter
                            value: root.p && root.p.length > 0 ? root.p.position / root.p.length * 100 : 0
                            onMoved: v => { if (root.p && root.p.canSeek && root.p.length > 0) root.p.position = v / 100 * root.p.length; }
                        }

                        Text {
                            text: Media.fmt(root.p ? root.p.length : 0)
                            color: Theme.dim
                            font.family: Theme.mono
                            font.pixelSize: 11
                            anchors.verticalCenter: parent.verticalCenter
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
                            anchors.verticalCenter: parent.verticalCenter
                            value: root.p && root.p.volumeSupported ? root.p.volume * 100 : 100
                            onMoved: v => { if (root.p && root.p.volumeSupported) root.p.volume = v / 100; }
                        }
                    }
                }
            }

            Card {
                width: parent.width
                height: parent.height - 210 - 12
                title: "PLAYERS"
                note: Media.players.length + " FOUND"

                Column {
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
                            onClicked: Media.pick = index

                            Text {
                                x: 12
                                width: parent.width - 110
                                anchors.verticalCenter: parent.verticalCenter
                                elide: Text.ElideRight
                                text: (row.modelData.identity || "PLAYER").toUpperCase() + (row.modelData.trackTitle ? "  —  " + row.modelData.trackTitle : "")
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
