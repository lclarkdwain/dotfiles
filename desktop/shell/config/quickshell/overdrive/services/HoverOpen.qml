// Hover-open for one panel: hovering its trigger opens it unpinned; it closes 350ms after the pointer leaves trigger and panel
import QtQuick

QtObject {
    id: root

    required property string name
    property bool enabled: true
    // a key or click opened it: hover no longer closes it
    property bool pinned: false
    property bool triggerHovered: false
    property bool panelHovered: false

    function hoverTrigger(hovered) {
        triggerHovered = hovered;
        if (hovered && enabled && Panels.open !== name) {
            pinned = false;
            Panels.open = name;
        }
    }

    onTriggerHoveredChanged: closer.restart()
    onPanelHoveredChanged: closer.restart()

    readonly property Timer closer: Timer {
        interval: 350
        onTriggered: {
            if (Panels.open === root.name && !root.pinned && !root.triggerHovered && !root.panelHovered)
                Panels.open = "";
        }
    }
}
