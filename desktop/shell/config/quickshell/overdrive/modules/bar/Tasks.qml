// Windows on this monitor's workspace as icons (or every window, per settings); click focuses,
// middle-click closes. Past maxWidth the rest fold into +N
import QtQuick
import Quickshell.Hyprland
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

Plate {
    id: root

    property real maxWidth: 100000
    // the bar's screen, whose active workspace is listed
    property var barScreen: null
    readonly property var monitor: barScreen ? Hyprland.monitorFor(barScreen) : null
    readonly property var wins: Config.bar.allWindows ? ToplevelManager.toplevels.values : Hyprland.toplevels.values.filter(t => t.wayland && t.workspace && monitor && monitor.activeWorkspace && t.workspace.id === monitor.activeWorkspace.id).map(t => t.wayland)
    // icons that fit beside the label and a +N count; 30px each with spacing
    readonly property int cap: Math.max(1, Math.floor((maxWidth - pad * 2 - label.implicitWidth - 8 - 40) / 30))
    readonly property int extra: Math.max(0, wins.length - cap)
    readonly property int activeIndex: wins.findIndex(t => t.activated)

    visible: Config.bar.windows && wins.length > 0

    Key {
        id: label
        text: "WIN"
    }

    Repeater {
        model: root.wins

        Item {
            id: task

            required property var modelData
            required property int index

            // the focused window always keeps its place
            visible: root.extra === 0 || (root.activeIndex >= root.cap ? task.index < root.cap - 1 || task.index === root.activeIndex : task.index < root.cap)
            width: 22
            height: 26
            anchors.verticalCenter: parent.verticalCenter

            AppIcon {
                anchors.centerIn: parent
                size: 18
                appId: task.modelData.appId
                opacity: task.modelData.activated ? 1 : 0.6
            }

            Rectangle {
                visible: task.modelData.activated
                anchors.bottom: parent.bottom
                anchors.horizontalCenter: parent.horizontalCenter
                width: 14
                height: 2
                color: Theme.accentHi
            }

            MouseArea {
                anchors.fill: parent
                acceptedButtons: Qt.LeftButton | Qt.MiddleButton
                cursorShape: Qt.PointingHandCursor
                onClicked: m => m.button === Qt.MiddleButton ? task.modelData.close() : task.modelData.activate()
            }
        }
    }

    Value {
        visible: root.extra > 0
        text: "+" + root.extra
        color: Theme.muted
    }
}
