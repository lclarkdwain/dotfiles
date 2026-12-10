// A tray app's menu as a card under its icon, like the bar's other cards; submenus open in place with a
// back row. Hover-opened it floats free; pinned by a right-click it is wired to the icon and Esc closes it.
import QtQuick
import Quickshell
import Quickshell.Wayland
import Quickshell.Widgets
import qs.components
import qs.modules.cards
import qs.theme

PanelWindow {
    id: root

    // the SystemTrayItem whose menu is shown, or null
    property var item: null
    // the icon's centre x, in screen coordinates
    property real iconX: 0
    property bool pinned: false
    // submenu handles opened on top of the item's menu
    property var stack: []
    readonly property bool hovered: hover.hovered
    readonly property string title: item ? (item.tooltipTitle || item.title || item.id || "").toUpperCase() : ""

    signal done

    readonly property int cardWidth: 280
    readonly property int margin: 12
    readonly property int islandBottom: 38
    readonly property int drop: 18
    readonly property real cardLeft: Math.max(8, Math.min(iconX - cardWidth / 2, (screen ? screen.width : 1920) - cardWidth - 8)) - margin

    visible: item !== null
    onItemChanged: stack = []

    anchors.top: true
    anchors.left: true
    margins.top: islandBottom
    margins.left: cardLeft
    implicitWidth: cardWidth + 2 * margin
    implicitHeight: drop + card.height + margin
    exclusionMode: ExclusionMode.Ignore
    color: "transparent"
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "overdrive-traymenu"
    WlrLayershell.keyboardFocus: pinned ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

    HoverHandler { id: hover }

    Item {
        focus: root.pinned
        Keys.onEscapePressed: root.done()
    }

    readonly property int depth: 3
    QsMenuOpener { id: level0; menu: root.item && root.item.hasMenu ? root.item.menu : null }
    QsMenuOpener { id: level1; menu: root.stack.length > 0 ? root.stack[0] : null }
    QsMenuOpener { id: level2; menu: root.stack.length > 1 ? root.stack[1] : null }
    QsMenuOpener { id: level3; menu: root.stack.length > 2 ? root.stack[2] : null }
    readonly property QsMenuOpener opener: [level0, level1, level2, level3][Math.min(stack.length, depth)]

    HoloCard {
        id: card
        x: root.margin
        y: root.drop
        width: root.cardWidth
        height: implicitHeight
        title: root.title
        subtitle: root.stack.length > 0 ? "SUBMENU" : ""
        tag: "TRY-01"
        shown: root.item !== null
        tetherX: root.iconX - root.cardLeft - root.margin
        tetherLength: root.drop
        anchored: root.pinned

        Column {
            width: parent.width

            Entry {
                visible: root.stack.length > 0
                glyph: "\u{f004d}"
                label: "BACK"
                clickable: true
                onClicked: root.stack = root.stack.slice(0, -1)
            }

            Txt {
                visible: root.opener.children.values.length === 0
                role: "caption"
                text: root.item && root.item.hasMenu ? "EMPTY MENU" : "NO MENU · CLICK TO OPEN"
            }

            Repeater {
                model: root.opener.children

                Item {
                    id: entry

                    required property var modelData
                    readonly property bool checkable: modelData.buttonType !== QsMenuButtonType.None

                    width: parent.width
                    height: modelData.isSeparator ? Tokens.s3 : row.implicitHeight

                    Entry {
                        id: row
                        visible: !entry.modelData.isSeparator
                        opacity: entry.modelData.enabled ? 1 : 0.4
                        label: entry.modelData.text.replace(/_(?!_)/g, "").replace(/__/g, "_")
                        clickable: entry.modelData.enabled
                        selected: entry.checkable && entry.modelData.checkState === Qt.Checked
                        leads: entry.modelData.hasChildren && root.stack.length < root.depth
                        onClicked: {
                            if (!entry.modelData.enabled)
                                return;
                            if (entry.modelData.hasChildren && root.stack.length < root.depth) {
                                root.stack = root.stack.concat([entry.modelData]);
                            } else {
                                entry.modelData.triggered();
                                root.done();
                            }
                        }

                        IconImage {
                            visible: entry.modelData.icon !== ""
                            implicitSize: 16
                            source: entry.modelData.icon
                        }
                    }
                }
            }
        }
    }
}
