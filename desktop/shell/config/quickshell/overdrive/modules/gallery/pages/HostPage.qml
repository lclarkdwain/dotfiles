import QtQuick
import Quickshell.Hyprland
import qs.components
import qs.services
import qs.theme
import "../"

Column {
    id: page

    property string mode: "new"
    property var uses: ({})

    spacing: Tokens.s5

    // an item's centre in screen coordinates: Wayland hides a floating window's position, Hyprland knows it
    function screenX(item: Item): real {
        const at = Hyprland.activeToplevel?.lastIpcObject.at;
        const mon = Hyprland.focusedMonitor;
        return (at && mon ? at[0] - mon.x : 0) + item.mapToItem(null, item.width / 2, 0).x;
    }

    component Opener: Button {
        property string target: ""
        onClicked: Surfaces.toggle(target, "", {})
    }

    Specimen {
        title: "OPEN EACH KIND"
        note: "ONE PANEL PER ANCHOR AND SCREEN · AN OVERLAY CLEARS ITS SCREEN"
        Sample { label: "DROP · TOP-LEFT"; Opener { text: "OPEN"; target: "demo-drop-left" } }
        Sample { label: "DROP · TOP-RIGHT"; Opener { text: "OPEN"; target: "demo-drop-right" } }
        Sample { label: "EDGE · RIGHT"; Opener { text: "OPEN"; target: "demo-edge" } }
        Sample { label: "OVERLAY · CENTRE"; Opener { text: "OPEN"; target: "demo-overlay" } }
        Sample { label: "CLOSE EVERYTHING"; Button { text: "CLOSE ALL"; danger: true; onClicked: Surfaces.closeAll() } }
    }

    Specimen {
        title: "DROP UNDER ITS TRIGGER · HOVER OPEN"
        note: "HOVER OPENS UNPINNED · LEAVING CLOSES AFTER 350MS · CLICK PINS"
        Sample {
            label: "CLICK: A DROP CENTRED ON THIS BUTTON"
            Button {
                id: under
                text: "OPEN UNDER ME"
                onClicked: Surfaces.toggle("demo-drop", "", { x: page.screenX(under) })
            }
        }
        Sample {
            label: "HOVER ME"
            Chip {
                id: hoverChip
                text: "HOVER TRIGGER"
                tone: "on"
                HoverHandler {
                    onHoveredChanged: Surfaces.hoverTrigger("demo-hover", "", hovered, { x: page.screenX(hoverChip) })
                }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: Surfaces.toggle("demo-hover", "", {})
                }
            }
        }
    }

    Specimen {
        title: "STATE · LIVE"
        note: "qs ipc -c overdrive call surfaces list"
        Sample {
            label: "SURFACES.ACTIVE"
            Txt {
                width: Tokens.px(700)
                role: "caption"
                elide: Text.ElideNone
                wrapMode: Text.WrapAnywhere
                text: JSON.stringify(Surfaces.active)
                color: Theme.fg
            }
        }
    }

    Specimen {
        title: "RULES"
        note: "FROM RYOKU'S FRAME MANAGER AND OMARCHY'S OVERLAYS"
        Sample {
            label: ""
            Txt {
                width: Tokens.px(760)
                elide: Text.ElideNone
                wrapMode: Text.Wrap
                text: "Escape closes the panel; a click outside closes every panel on that screen; a window going fullscreen or a workspace change closes them all. Drops and edge panels leave the bar clickable, so another bar item takes over at once. Bodies load only while shown. Every open carries a token, so a late close cannot shut the panel that replaced it. Opening a new panel closes the old ones (launcher, sidebar, drop-downs) and the other way round."
            }
        }
    }
}
