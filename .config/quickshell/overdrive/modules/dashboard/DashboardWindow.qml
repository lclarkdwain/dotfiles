// The dashboard drop-down for one screen: a Frame under the bar's clock with four tabs
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

PanelWindow {
    id: root

    required property var modelData
    readonly property bool shown: Panels.open === "dashboard" && (Panels.dashScreen === "" || Panels.dashScreen === modelData.name)
    readonly property var tabs: Panels.dashTabs

    // tell the services someone is watching, so they only poll while the dashboard is open
    readonly property bool watching: shown
    readonly property bool watchingMedia: shown && Panels.dashTab === 1
    // what this window has added to the viewer counts; a window can be created already shown, so sync from both
    property bool counted: false
    property bool countedMedia: false
    function syncViewers() {
        if (watching !== counted) {
            Gpu.viewers += watching ? 1 : -1;
            Telemetry.viewers += watching ? 1 : -1;
            counted = watching;
        }
        if (watchingMedia !== countedMedia) {
            Media.viewers += watchingMedia ? 1 : -1;
            countedMedia = watchingMedia;
        }
    }
    onWatchingChanged: syncViewers()
    onWatchingMediaChanged: syncViewers()
    Component.onCompleted: syncViewers()
    Component.onDestruction: {
        if (counted) {
            Gpu.viewers -= 1;
            Telemetry.viewers -= 1;
        }
        if (countedMedia)
            Media.viewers -= 1;
    }

    screen: modelData
    visible: shown || content.opacity > 0
    anchors.top: true
    margins.top: 6
    // design size, shrunk to fit a smaller screen; the tabs lay out to whatever this gives them
    implicitWidth: Math.min(1060, modelData.width - 40)
    implicitHeight: Math.min(540, modelData.height - 80)
    color: "transparent"
    exclusionMode: ExclusionMode.Normal
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.namespace: "overdrive-dashboard"
    // hover-opened: never takes the keyboard; pinned: Esc, the tab's number and Tab work
    WlrLayershell.keyboardFocus: shown && Panels.dashHover.pinned ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

    Item {
        id: content

        anchors.fill: parent
        opacity: root.shown ? 1 : 0
        y: root.shown ? 0 : -18
        Behavior on opacity { NumberAnimation { duration: 180; easing.type: Easing.OutCubic } }
        Behavior on y { NumberAnimation { duration: 220; easing.type: Easing.OutCubic } }

        HoverHandler {
            onHoveredChanged: Panels.dashHover.panelHovered = hovered
        }

        Item {
            id: keys
            focus: root.shown
            Keys.onEscapePressed: Panels.close()
            Keys.onTabPressed: Panels.dashTab = (Panels.dashTab + 1) % root.tabs.length
            Keys.onBacktabPressed: Panels.dashTab = (Panels.dashTab + root.tabs.length - 1) % root.tabs.length
            Keys.onPressed: e => {
                if (e.key >= Qt.Key_1 && e.key < Qt.Key_1 + root.tabs.length) {
                    Panels.dashTab = e.key - Qt.Key_1;
                    e.accepted = true;
                }
            }
        }

        Frame {
            anchors.fill: parent
            title: "DASHBOARD"
            subtitle: root.tabs[Panels.dashTab]

            headerRight: Tabs {
                labels: root.tabs
                current: Panels.dashTab
                onPicked: i => Panels.dashTab = i
            }

            // only the visible tab exists, so hidden tabs cost nothing
            Loader {
                anchors.fill: parent
                active: root.visible
                sourceComponent: [overview, media, performance, weather][Panels.dashTab]
            }
        }
    }

    Component { id: overview; Overview {} }
    Component { id: media; MediaTab {} }
    Component { id: performance; PerformanceTab {} }
    Component { id: weather; WeatherTab {} }
}
