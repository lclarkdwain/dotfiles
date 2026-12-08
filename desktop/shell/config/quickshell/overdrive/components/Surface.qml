// One panel of the panel host, on every screen: a drop under the bar (top-left, top, top-right; "top"
// follows the trigger's x), an edge panel down the right side, or an overlay in the centre. Its body loads
// only while it shows, so nothing samples behind a closed panel. Escape closes it, a click outside closes
// everything on that screen, and it tears in and out.
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.services
import qs.theme

Scope {
    id: root

    required property string name
    property string kind: "drop"
    property string anchor: kind === "edge" ? "right" : kind === "overlay" ? "center" : "top-right"
    // "none" for pointer-only panels, "ondemand" when it has fields, "exclusive" for overlays
    property string keys: kind === "overlay" ? "exclusive" : "ondemand"
    // screen dim behind an overlay
    property color backdrop: kind === "overlay" ? Qt.alpha(Theme.crust, 0.55) : "transparent"
    // the body; its implicit size sets the panel's, unless width or height is given here. A body with a
    // `record` property gets the open request (its `data` comes from the opener), one with `screenName` the screen
    property Component body
    property real bodyWidth: 0
    property real bodyHeight: 0

    Component.onCompleted: Surfaces.register(name, { kind: kind, anchor: anchor, keys: keys })

    Variants {
        model: Quickshell.screens

        PanelWindow {
            id: win

            required property var modelData
            readonly property var record: {
                const a = Surfaces.active;
                return a[modelData.name + "/" + root.anchor] ?? null;
            }
            readonly property bool wanted: record !== null && record.id === root.name

            screen: modelData
            visible: wanted || tear.present
            color: "transparent"
            anchors.top: true
            anchors.bottom: true
            anchors.left: true
            anchors.right: true
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "overdrive-" + root.name
            WlrLayershell.keyboardFocus: !wanted || root.keys === "none" ? WlrKeyboardFocus.None : root.keys === "exclusive" ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.OnDemand
            // drops and edge panels leave the bar clickable, so another bar item can take over at once
            mask: Region { item: catcher }

            onWantedChanged: if (wanted)
                escapeCatcher.forceActiveFocus()

            Item {
                id: catcher
                y: root.kind === "overlay" ? 0 : Tokens.bar
                width: parent.width
                height: parent.height - y
            }

            MouseArea {
                anchors.fill: catcher
                onClicked: Surfaces.closeScreen(win.modelData.name)
            }

            Item {
                id: escapeCatcher
                focus: true
                Keys.onEscapePressed: Surfaces.hide(root.name, 0)
            }

            Glitch {
                id: tear
                anchors.fill: parent
                shown: win.wanted

                Rectangle {
                    anchors.fill: parent
                    color: root.backdrop
                }

                Item {
                    id: holder

                    readonly property real w: root.bodyWidth > 0 ? root.bodyWidth : (loader.item?.implicitWidth ?? 0)
                    readonly property real h: root.kind === "edge" && root.bodyHeight <= 0 ? win.height - Tokens.bar - 2 * Tokens.gap : root.bodyHeight > 0 ? root.bodyHeight : (loader.item?.implicitHeight ?? 0)
                    // a drop at "top" centres on its trigger, kept on screen
                    readonly property real triggerX: win.record && win.record.x >= 0 ? win.record.x : win.width / 2

                    width: w
                    height: h
                    x: root.anchor === "top-left" ? Tokens.gap
                        : root.anchor === "top" ? Math.max(Tokens.gap, Math.min(win.width - w - Tokens.gap, triggerX - w / 2))
                        : root.anchor === "center" ? (win.width - w) / 2
                        : win.width - w - Tokens.gap
                    y: root.anchor === "center" ? (win.height - h) / 2 : Tokens.bar + Tokens.gap

                    // edge panels slide in from the side as they tear in
                    transform: Translate {
                        x: root.kind === "edge" ? tear.progress * Tokens.px(60) : 0
                    }

                    // clicks inside the body stay there
                    MouseArea {
                        anchors.fill: parent
                    }

                    HoverHandler {
                        onHoveredChanged: Surfaces.hoverPanel(root.name, hovered)
                    }

                    Loader {
                        id: loader
                        anchors.fill: parent
                        active: win.visible
                        sourceComponent: root.body
                        onLoaded: {
                            if ("record" in item)
                                item.record = Qt.binding(() => win.record);
                            if ("screenName" in item)
                                item.screenName = win.modelData.name;
                        }
                    }
                }
            }
        }
    }
}
