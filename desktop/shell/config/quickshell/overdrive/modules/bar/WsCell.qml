// One workspace cell: its number, then every window's icon. The active window's icon has a faint halo. Clicking the
// number focuses the workspace; clicking an icon focuses that window, middle-click closes it. Red corner
// when urgent.
import QtQuick
import QtQuick.Effects
import Quickshell.Hyprland
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    required property int wsId
    // off: no box and no focus underline; the island around it marks the focused one
    property bool framed: true
    readonly property var ws: Hyprland.workspaces.values.find(w => w.id === wsId) ?? null
    readonly property bool focused: ws !== null && ws.focused
    readonly property var wins: Hyprland.toplevels.values.filter(t => t.workspace && t.workspace.id === wsId)

    implicitWidth: content.implicitWidth + 16
    implicitHeight: 26

    Rectangle {
        anchors.fill: parent
        visible: root.framed
        color: root.focused ? Qt.alpha(Theme.accent, 0.18) : numberArea.containsMouse ? Qt.alpha(Theme.accent, 0.08) : "transparent"
        border.color: root.focused ? Theme.accent : root.wins.length > 0 ? Theme.line : Qt.alpha(Theme.line, 0.5)
        border.width: 1
    }

    Rectangle {
        visible: root.framed && root.focused
        anchors.bottom: parent.bottom
        width: parent.width
        height: 2
        color: Theme.accentHi
    }

    Rectangle {
        visible: root.ws !== null && root.ws.urgent
        anchors.right: parent.right
        anchors.top: parent.top
        width: 5
        height: 5
        color: Theme.alert
    }

    // under the icons, so the gaps between them still focus the workspace
    MouseArea {
        id: numberArea
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: Hypr.focusWorkspace(root.wsId)
    }

    Row {
        id: content
        x: 8
        anchors.verticalCenter: parent.verticalCenter
        spacing: Tokens.s3

        Txt {
            role: "value"
            font.family: Theme.ui
            font.pixelSize: 13
            text: String(root.wsId).padStart(2, "0")
            color: root.focused ? Theme.bright : root.wins.length > 0 ? Theme.muted : Theme.dim
            anchors.verticalCenter: parent.verticalCenter
        }

        Repeater {
            model: Config.bar.windows ? root.wins : []

            Item {
                id: task
                required property var modelData
                readonly property bool active: (modelData.wayland?.activated ?? modelData.activated) === true
                width: 18
                height: 22
                anchors.verticalCenter: parent.verticalCenter

                AppIcon {
                    anchors.centerIn: parent
                    size: 16
                    appId: task.modelData.wayland ? task.modelData.wayland.appId : (task.modelData.lastIpcObject?.class ?? "")
                    opacity: task.active || root.focused ? 1 : 0.65
                    layer.enabled: task.active
                    layer.effect: MultiEffect {
                        shadowEnabled: true
                        shadowColor: Theme.accentHi
                        shadowOpacity: 0.55
                        shadowBlur: 0.45
                        shadowScale: 1.06
                        shadowHorizontalOffset: 0
                        shadowVerticalOffset: 0
                        blurMax: 8
                    }
                }

                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.LeftButton | Qt.MiddleButton
                    cursorShape: Qt.PointingHandCursor
                    onClicked: m => {
                        const w = task.modelData.wayland;
                        if (!w)
                            return;
                        if (m.button === Qt.MiddleButton)
                            w.close();
                        else
                            w.activate();
                    }
                }
            }
        }
    }
}
