// One notification pop-up; slides and tears in from the right, pauses while hovered
import QtQuick
import Quickshell
import Quickshell.Services.Notifications
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    required property var notif
    readonly property string level: Notifs.level(notif)
    readonly property bool critical: level === "critical"
    readonly property color accent: critical ? Theme.alert : level === "warning" ? Theme.warn : Theme.accent

    function close() {
        state = "leaving";
    }

    width: 400
    height: Math.max(plate.height, icon.visible ? icon.height : 0)
    // starts off to the right; "shown" slides it in, "leaving" slides it back out and then dismisses it
    x: width + 40
    opacity: 0
    Component.onCompleted: {
        state = "shown";
        if (critical)
            Sounds.play("alert");
    }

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
        interval: root.critical ? 12000 : root.notif.expireTimeout > 0 ? root.notif.expireTimeout : Config.notifications.duration * 1000
        running: !hovering.hovered && !(root.critical && Config.notifications.criticalStays)
        onTriggered: root.close()
    }

    Glitch {
        anchors.fill: parent
        shown: root.state === "shown"

        // icon for critical and warning toasts only
        Rectangle {
            id: icon

            visible: root.level !== ""
            width: 46
            height: 46
            color: root.accent

            Text {
                anchors.centerIn: parent
                text: root.critical ? "" : ""
                color: Theme.crust
                font.family: Theme.icon
                font.pixelSize: 28
            }
        }

        Item {
            id: plate

            anchors.left: icon.visible ? icon.right : parent.left
            anchors.leftMargin: icon.visible ? 8 : 0
            anchors.right: parent.right
            height: col.implicitHeight + 20

            HudFrame {
                anchors.fill: parent
                cut: 12
                sign: root.accent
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

                Row {
                    width: parent.width
                    spacing: 8

                    Text {
                        id: levelText
                        visible: root.level !== ""
                        text: root.level.toUpperCase()
                        color: root.accent
                        font.family: Theme.text
                        font.pixelSize: 13
                        font.bold: true
                        font.letterSpacing: 2
                    }

                    Text {
                        width: parent.width - (levelText.visible ? x : 0)
                        elide: Text.ElideRight
                        anchors.baseline: levelText.visible ? levelText.baseline : undefined
                        text: (levelText.visible ? "// " : "") + (root.notif.appName || "SYSTEM").toUpperCase()
                        color: Theme.glitch
                        font.family: Theme.mono
                        font.pixelSize: 11
                        font.letterSpacing: 1
                    }
                }

                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: root.notif.summary
                    color: Theme.head
                    font.family: Theme.text
                    font.pixelSize: 15
                    font.weight: Font.DemiBold

                    Redacted {}
                }

                Text {
                    width: parent.width
                    visible: text !== ""
                    text: root.notif.body
                    textFormat: Text.PlainText
                    wrapMode: Text.Wrap
                    maximumLineCount: 3
                    elide: Text.ElideRight
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 15

                    Redacted {}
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
