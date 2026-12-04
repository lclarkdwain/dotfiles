// A tray app's menu, drawn in the shell's frame style under its icon; submenus open in place with a back row
import QtQuick
import Quickshell
import Quickshell.Wayland
import Quickshell.Widgets
import qs.components
import qs.theme

PanelWindow {
    id: root

    // the SystemTrayItem whose menu is shown, or null
    property var item: null
    // left edge of the icon, in screen coordinates
    property real iconX: 0
    // submenu handles opened on top of the item's menu
    property var stack: []
    readonly property bool hovered: hover.hovered
    readonly property string title: item ? (item.tooltipTitle || item.title || item.id || "").toUpperCase() : ""

    signal done

    readonly property int menuWidth: 260

    visible: item !== null
    onItemChanged: stack = []

    anchors.top: true
    anchors.left: true
    // the same drop as the dashboard and the drop-down panels, lined up with the icon, kept on screen
    margins.top: 56
    margins.left: Math.max(8, Math.min(iconX - 12, (screen ? screen.width : 1920) - menuWidth - 8))
    implicitWidth: menuWidth
    implicitHeight: frame.height
    exclusionMode: ExclusionMode.Ignore
    color: "transparent"
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "overdrive-traymenu"

    QsMenuOpener {
        id: opener
        menu: root.stack.length > 0 ? root.stack[root.stack.length - 1] : root.item && root.item.hasMenu ? root.item.menu : null
    }

    Frame {
        id: frame

        width: root.menuWidth
        height: list.implicitHeight + 64
        title: root.stack.length > 0 ? "SUBMENU" : root.title

        HoverHandler { id: hover }

        Column {
            id: list
            width: parent.width
            spacing: 2

            // back out of a submenu
            ListRow {
                visible: root.stack.length > 0
                width: parent.width
                height: 28
                onClicked: root.stack = root.stack.slice(0, -1)

                Key {
                    x: 8
                    text: "‹  BACK"
                }
            }

            Note {
                visible: opener.children.values.length === 0
                width: parent.width
                text: root.item && root.item.hasMenu ? "EMPTY MENU" : "NO MENU · CLICK TO OPEN"
            }

            Repeater {
                model: opener.children

                Item {
                    id: entry

                    required property var modelData
                    readonly property bool separator: modelData.isSeparator
                    readonly property bool checkable: modelData.buttonType !== QsMenuButtonType.None

                    width: list.width
                    height: separator ? 9 : 30

                    Rectangle {
                        visible: entry.separator
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width
                        height: 1
                        color: Theme.line
                    }

                    Rectangle {
                        visible: !entry.separator
                        anchors.fill: parent
                        color: area.containsMouse && entry.modelData.enabled ? Qt.alpha(Theme.accent, 0.15) : "transparent"
                    }

                    Row {
                        visible: !entry.separator
                        anchors.left: parent.left
                        anchors.leftMargin: 8
                        anchors.right: parent.right
                        anchors.rightMargin: 8
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 8
                        opacity: entry.modelData.enabled ? 1 : 0.4

                        // check box or radio state
                        Rectangle {
                            visible: entry.checkable
                            width: 12
                            height: 12
                            radius: entry.modelData.buttonType === QsMenuButtonType.RadioButton ? 6 : 0
                            anchors.verticalCenter: parent.verticalCenter
                            color: entry.modelData.checkState === Qt.Checked ? Theme.accent : "transparent"
                            border.color: Theme.accent
                        }

                        IconImage {
                            visible: !entry.checkable && entry.modelData.icon !== ""
                            implicitSize: 16
                            source: entry.modelData.icon
                            anchors.verticalCenter: parent.verticalCenter
                        }

                        Text {
                            width: parent.width - 40
                            elide: Text.ElideRight
                            text: entry.modelData.text.replace(/_(?!_)/g, "").replace(/__/g, "_")
                            color: Theme.fg
                            font.family: Theme.text
                            font.pixelSize: 13
                            anchors.verticalCenter: parent.verticalCenter
                        }
                    }

                    Text {
                        visible: entry.modelData.hasChildren
                        anchors.right: parent.right
                        anchors.rightMargin: 8
                        anchors.verticalCenter: parent.verticalCenter
                        text: "›"
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 14
                    }

                    MouseArea {
                        id: area
                        anchors.fill: parent
                        enabled: !entry.separator && entry.modelData.enabled
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: {
                            if (entry.modelData.hasChildren) {
                                root.stack = root.stack.concat([entry.modelData]);
                            } else {
                                entry.modelData.triggered();
                                root.done();
                            }
                        }
                    }
                }
            }
        }
    }
}
