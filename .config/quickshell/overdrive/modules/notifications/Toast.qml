// One notification pop-up; slides in from the right, pauses while hovered
import QtQuick
import QtQuick.Shapes
import Quickshell
import Quickshell.Services.Notifications
import Quickshell.Widgets
import qs.theme

Item {
    id: root

    required property var notif
    readonly property bool critical: notif.urgency === NotificationUrgency.Critical
    readonly property color edge: critical ? Theme.alert : Theme.accent

    function close() {
        leave.start();
    }

    width: 400
    height: Math.max(plate.height, icon.height)
    x: width + 40
    opacity: 0
    Component.onCompleted: {
        x = 0;
        opacity = 1;
    }
    Behavior on x { NumberAnimation { duration: 260; easing.type: Easing.OutCubic } }
    Behavior on opacity { NumberAnimation { duration: 200 } }

    // pauses the timeout while the pointer is anywhere on the toast, buttons included
    HoverHandler {
        id: hovering
    }

    SequentialAnimation {
        id: leave
        ParallelAnimation {
            NumberAnimation { target: root; property: "x"; to: root.width + 40; duration: 220; easing.type: Easing.InCubic }
            NumberAnimation { target: root; property: "opacity"; to: 0; duration: 220 }
        }
        ScriptAction { script: root.notif.dismiss() }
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
        border.color: root.edge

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
            color: root.edge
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

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer

            ShapePath {
                fillColor: Qt.alpha(Theme.bg, 0.92)
                strokeColor: Qt.alpha(root.edge, 0.7)
                strokeWidth: 1
                startX: 0
                startY: 0
                PathLine { x: plate.width - 14; y: 0 }
                PathLine { x: plate.width; y: 14 }
                PathLine { x: plate.width; y: plate.height }
                PathLine { x: 0; y: plate.height }
                PathLine { x: 0; y: 0 }
            }
        }

        Rectangle {
            width: 3
            height: parent.height
            color: root.edge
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
                color: root.edge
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
                        color: area.containsMouse ? Qt.alpha(root.edge, 0.2) : "transparent"
                        border.color: root.edge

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
