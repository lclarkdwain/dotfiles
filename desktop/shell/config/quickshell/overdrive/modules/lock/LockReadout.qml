// One line of a lock panel: a label, a value right-aligned, and an optional segment meter under them
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    property string label
    property string value
    property color tone: Theme.accent
    // 0..100, or -1 for no meter
    property real level: -1
    property bool hot: false

    implicitHeight: level >= 0 ? 34 : 20

    Text {
        text: root.label
        color: Theme.muted
        font.family: Theme.mono
        font.pixelSize: 11
        font.letterSpacing: 3
    }
    Text {
        anchors.right: parent.right
        text: root.value
        color: root.hot ? Theme.alert : root.tone
        font.family: Theme.mono
        font.pixelSize: 13
        font.letterSpacing: 1
    }
    Seg {
        visible: root.level >= 0
        y: 22
        width: parent.width
        height: 6
        count: 24
        stretch: true
        value: root.level
        on: root.tone
        off: Qt.alpha(root.tone, 0.14)
        hot: root.hot
        hotColor: Theme.alert
    }
}
