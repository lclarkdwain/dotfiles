// One notification pop-up; slides in from the right, pauses while hovered
import QtQuick
import Quickshell
import Quickshell.Services.Notifications
import Quickshell.Widgets
import qs.components
import qs.theme

Item {
    id: root

    required property var notif
    readonly property bool critical: notif.urgency === NotificationUrgency.Critical
    readonly property color accent: critical ? Theme.alert : Theme.accent

    function close() {
        state = "leaving";
    }

    width: 400
    height: Math.max(plate.height, icon.height)
    // starts off to the right; "shown" slides it in, "leaving" slides it back out and then dismisses it
    x: width + 40
    opacity: 0
    Component.onCompleted: state = "shown"

    states: [
        State {
            name: "shown"
            PropertyChanges { target: root; x: 0; opacity: 1 }
        },
        State {
            name: "leaving"
            PropertyChanges { target: root; x: root.width + 40; opacity: 0 }
        }
    ]

    transitions: [
        Transition {
            to: "shown"
            NumberAnimation { properties: "x,opacity"; duration: 240; easing.type: Easing.OutQuart }
        },
        Transition {
            to: "leaving"
            SequentialAnimation {
                NumberAnimation { properties: "x,opacity"; duration: 180; easing.type: Easing.InQuad }
                ScriptAction { script: root.notif.dismiss() }
            }
        }
    ]

    // pauses the timeout while the pointer is anywhere on the toast, buttons included
    HoverHandler {
        id: hovering
    }

    Timer {
        interval: root.critical ? 12000 : root.notif.expireTimeout > 0 ? root.notif.expireTimeout : 6500
        running: !hovering.hovered
        onTriggered: root.close()
    }

    Rectangle {
        id: icon

        readonly property string src: root.notif.image !== "" ? root.notif.image : root.notif.appIcon !== "" ? Quickshell.iconPath(root.notif.appIcon, true) : ""

        width: 46
        height: 46
        color: Qt.alpha(Theme.bg, 0.9)
        border.color: root.accent

        IconImage {
            anchors.centerIn: parent
            implicitSize: 28
            visible: parent.src !== ""
            source: parent.src
        }

        Text {
            anchors.centerIn: parent
            visible: parent.src === ""
            text: root.critical ? "" : ""
            color: root.accent
            font.family: Theme.mono
            font.pixelSize: 20
        }
    }

    Item {
        id: plate

        anchors.left: icon.right
        anchors.leftMargin: 8
        anchors.right: parent.right
        height: col.implicitHeight + 20

        Chamfer {
            anchors.fill: parent
            topRight: 14
            fill: Qt.alpha(Theme.bg, 0.92)
            stroke: Qt.alpha(root.accent, 0.7)
        }

        Rectangle {
            width: 3
            height: parent.height
            color: root.accent
        }

        Column {
            id: col

            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.leftMargin: 14
            anchors.rightMargin: 18
            anchors.topMargin: 9
            spacing: 3

            Text {
                width: parent.width
                elide: Text.ElideRight
                text: (root.critical ? "CRITICAL  //  " : "") + (root.notif.appName || "SYSTEM").toUpperCase()
                color: root.accent
                font.family: Theme.ui
                font.pixelSize: 11
                font.bold: true
                font.letterSpacing: 2
            }

            Text {
                width: parent.width
                elide: Text.ElideRight
                text: root.notif.summary
                color: Theme.fg
                font.family: Theme.text
                font.pixelSize: 15
                font.weight: Font.DemiBold
            }

            Text {
                width: parent.width
                visible: text !== ""
                text: root.notif.body
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                maximumLineCount: 3
                elide: Text.ElideRight
                color: Theme.muted
                font.family: Theme.text
                font.pixelSize: 13
            }

            // actions other than the default one, which a click on the toast runs
            Row {
                visible: actions.count > 0
                topPadding: 4
                spacing: 6

                Repeater {
                    id: actions
                    model: root.notif.actions.filter(a => a.identifier !== "default")

                    Rectangle {
                        id: action

                        required property var modelData

                        z: 1
                        width: label.implicitWidth + 16
                        height: 20
                        color: area.containsMouse ? Qt.alpha(root.accent, 0.2) : "transparent"
                        border.color: root.accent

                        Text {
                            id: label
                            anchors.centerIn: parent
                            text: action.modelData.text.toUpperCase()
                            color: Theme.fg
                            font.family: Theme.ui
                            font.pixelSize: 11
                            font.bold: true
                            font.letterSpacing: 1
                        }

                        MouseArea {
                            id: area
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: {
                                // close before invoking, which destroys this toast
                                const picked = action.modelData;
                                root.close();
                                picked.invoke();
                            }
                        }
                    }
                }
            }
        }
    }

    MouseArea {
        id: hover
        z: -1
        anchors.fill: parent
        hoverEnabled: true
        onClicked: {
            const def = root.notif.actions.find(a => a.identifier === "default");
            root.close();
            if (def)
                def.invoke();
        }
    }
}
