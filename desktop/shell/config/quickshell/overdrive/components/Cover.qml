// Album art in an accent frame, a music glyph when there is none
import QtQuick
import qs.services
import qs.theme

Rectangle {
    id: root

    readonly property string art: Media.player && Media.player.trackArtUrl ? Media.player.trackArtUrl : ""

    color: Theme.surface
    border.color: Theme.accent

    Image {
        anchors.fill: parent
        anchors.margins: 2
        fillMode: Image.PreserveAspectCrop
        asynchronous: true
        source: root.art
    }

    Text {
        anchors.centerIn: parent
        visible: root.art === ""
        text: "\u{f075a}"
        color: Theme.dim
        font.family: Theme.mono
        font.pixelSize: root.width * 0.3
    }
}
