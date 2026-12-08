// System tray; hover or right-click shows the app's menu, left activates, middle is secondary action
import QtQuick
import Quickshell
import Quickshell.Services.SystemTray
import Quickshell.Widgets
import qs.components
import qs.services

Plate {
    id: root

    readonly property bool wanted: Config.bar.tray && SystemTray.items.values.length > 0
    // the bar's screen, for the menu window
    property var barScreen: null
    // the tray item under the pointer and its icon's left edge on screen
    property var hoverItem: null
    property real hoverX: 0
    readonly property bool hovering: hoverItem !== null || menu.hovered

    function show(item, x) {
        openTimer.stop();
        closeTimer.stop();
        menu.iconX = x;
        menu.item = item;
    }

    pad: 10
    visible: wanted
    onHoveringChanged: hovering ? closeTimer.stop() : closeTimer.restart()

    // a short pause before opening, so passing over the tray does not flash menus
    Timer {
        id: openTimer
        interval: 250
        onTriggered: if (root.hoverItem) root.show(root.hoverItem, root.hoverX)
    }

    Timer {
        id: closeTimer
        interval: 350
        onTriggered: menu.item = null
    }

    TrayMenu {
        id: menu
        screen: root.barScreen
        onDone: item = null
    }

    Key { text: "TRAY" }

    Repeater {
        model: SystemTray.items

        Item {
            id: item

            required property var modelData

            width: 18
            height: 24
            anchors.verticalCenter: parent.verticalCenter

            IconImage {
                anchors.centerIn: parent
                implicitSize: 16
                source: item.modelData.icon
            }

            MouseArea {
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
                cursorShape: Qt.PointingHandCursor
                onEntered: {
                    root.hoverItem = item.modelData;
                    root.hoverX = item.mapToItem(null, 0, 0).x;
                    // a menu is already open: switch to this icon's at once
                    if (menu.item !== null)
                        root.show(item.modelData, root.hoverX);
                    else
                        openTimer.restart();
                }
                onExited: {
                    if (root.hoverItem === item.modelData)
                        root.hoverItem = null;
                    openTimer.stop();
                }
                onClicked: m => {
                    if (m.button === Qt.MiddleButton) {
                        item.modelData.secondaryActivate();
                    } else if (m.button === Qt.RightButton || item.modelData.onlyMenu) {
                        root.show(item.modelData, item.mapToItem(null, 0, 0).x);
                    } else {
                        item.modelData.activate();
                    }
                }
            }
        }
    }
}
