// One notification pop-up in a Draft frame; pauses while hovered, closes like a TV switching off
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
    readonly property color sign: critical ? Theme.alert : level === "warning" ? Theme.warn : Theme.accent
    readonly property string time: Qt.formatTime(new Date(), "hh:mm")
    property bool leaving: false

    function close() {
        leaving = true;
    }

    width: Tokens.px(380)
    height: frame.height
    Component.onCompleted: if (critical)
        Sounds.play("alert")

    // pauses the timeout while the pointer is anywhere on the toast, buttons included
    HoverHandler {
        id: hovering
    }

    Timer {
        interval: root.critical ? 12000 : root.notif.expireTimeout > 0 ? root.notif.expireTimeout : Config.notifications.duration * 1000
        running: !root.leaving && !hovering.hovered && !(root.critical && Config.notifications.criticalStays)
        onTriggered: root.close()
    }

    MouseArea {
        anchors.fill: parent
        hoverEnabled: true
        onClicked: {
            const def = Notifs.defaultAction(root.notif);
            Notifs.read(root.notif.id);
            root.close();
            if (def)
                def.invoke();
        }
    }

    Draft {
        id: frame

        width: parent.width
        height: head + pad * 0.6 + col.implicitHeight + pad
        shown: !root.leaving
        tvOff: true
        title: (root.notif.appName || "SYSTEM").toUpperCase()
        tag: root.level !== "" ? root.level.toUpperCase() + " · " + root.time : root.time
        sign: root.sign

        onPresentChanged: if (!present && root.leaving)
            Notifs.fold(root.notif)

        Column {
            id: col

            width: parent.width
            spacing: Tokens.s2

            Txt {
                width: parent.width
                elide: Text.ElideRight
                role: "body"
                text: root.notif.summary
                color: Theme.bright
                font.bold: true

                Redacted {}
            }

            Txt {
                width: parent.width
                visible: text !== ""
                role: "body"
                text: root.notif.body
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                maximumLineCount: 3
                elide: Text.ElideRight
                color: Theme.muted

                Redacted {}
            }

            // actions other than the default one, which a click on the toast runs
            Row {
                visible: actions.count > 0
                topPadding: Tokens.s2
                spacing: Tokens.s2

                Repeater {
                    id: actions
                    model: root.notif.actions.filter(a => a.identifier !== "default")

                    Rectangle {
                        id: action

                        required property var modelData

                        width: label.implicitWidth + 2 * Tokens.s3
                        height: label.implicitHeight + Tokens.s2
                        color: area.containsMouse ? Qt.alpha(root.sign, 0.2) : "transparent"
                        border.color: Qt.alpha(root.sign, area.containsMouse ? 1 : 0.5)

                        Txt {
                            id: label
                            anchors.centerIn: parent
                            role: "caption"
                            text: action.modelData.text.toUpperCase()
                            color: area.containsMouse ? Theme.bright : Theme.fg
                        }

                        MouseArea {
                            id: area
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: {
                                // close before invoking, which can destroy this toast
                                const picked = action.modelData;
                                Notifs.read(root.notif.id);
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
