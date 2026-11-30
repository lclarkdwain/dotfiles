// Corner ticks: short L marks on the top-left and bottom-right corners, laid over a frame's hairline
import QtQuick
import qs.theme

Item {
    id: root

    property color color: Theme.accent
    property real size: 10
    property bool topLeft: true
    property bool bottomRight: true

    Rectangle { visible: root.topLeft; width: root.size; height: 1; color: root.color }
    Rectangle { visible: root.topLeft; width: 1; height: root.size; color: root.color }
    Rectangle { visible: root.bottomRight; x: root.width - width; y: root.height - 1; width: root.size; height: 1; color: root.color }
    Rectangle { visible: root.bottomRight; x: root.width - 1; y: root.height - height; width: 1; height: root.size; color: root.color }
}
