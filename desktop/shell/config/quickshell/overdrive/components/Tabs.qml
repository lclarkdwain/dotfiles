// Row of tabs split by slashes, as on the bar; the current one is lit. Emits picked(index).
import QtQuick
import qs.theme

Row {
    id: root

    property var labels: []
    property int current: 0
    // the keyboard can stop on them, in a window that moves it
    property bool keys: false
    // each label starts with its place in the row
    property bool numbered: true
    signal picked(int index)

    spacing: 10

    Repeater {
        model: root.labels

        Row {
            id: tab

            required property string modelData
            required property int index
            readonly property bool active: index === root.current

            spacing: 10

            Text {
                visible: tab.index > 0
                anchors.verticalCenter: parent.verticalCenter
                text: "/"
                color: Theme.dim
                font.family: Theme.mono
                font.pixelSize: 13
            }

            Item {
                readonly property bool navigable: root.keys
                width: label.implicitWidth
                height: label.implicitHeight
                Keys.onPressed: event => ring.key(event)
                FocusRing { id: ring; onPressed: root.picked(tab.index) }

                Neon {
                    anchors.fill: parent
                    lit: tab.active
                    color: Theme.accent
                    dimmed: area.containsMouse ? 0.95 : 0.7

                    Text {
                        id: label
                        text: (root.numbered ? (tab.index + 1) + " " : "") + tab.modelData
                        color: tab.active ? Theme.accent : Theme.fg
                        font.family: Theme.mono
                        font.pixelSize: 12
                        font.letterSpacing: 1
                    }

                    MouseArea {
                        id: area
                        anchors.fill: parent
                        anchors.margins: -4
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.picked(tab.index)
                    }
                }
            }
        }
    }
}
