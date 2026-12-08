// The panel host's kinds, for the gallery: drops at each top anchor, an edge panel and an overlay
import QtQuick
import Quickshell
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    readonly property var ids: ["demo-drop-left", "demo-drop", "demo-drop-right", "demo-edge", "demo-overlay", "demo-hover"]

    Component.onDestruction: ids.forEach(id => Surfaces.hide(id, 0))

    component DemoBody: Panel {
        property string kindText: ""
        implicitWidth: Tokens.px(360)
        implicitHeight: Tokens.px(220)
        title: "DEMO"
        subtitle: kindText
        Column {
            width: parent.width
            Entry { label: "ESCAPE"; description: "closes this panel" }
            Entry { label: "CLICK OUTSIDE"; description: "closes every panel on this screen" }
        }
    }

    Surface { name: "demo-drop-left"; anchor: "top-left"; body: Component { DemoBody { kindText: "DROP · TOP-LEFT" } } }
    Surface { name: "demo-drop"; anchor: "top"; body: Component { DemoBody { kindText: "DROP · UNDER ITS TRIGGER" } } }
    Surface { name: "demo-drop-right"; anchor: "top-right"; body: Component { DemoBody { kindText: "DROP · TOP-RIGHT" } } }
    Surface { name: "demo-hover"; anchor: "top"; keys: "none"; body: Component { DemoBody { kindText: "HOVER · CLICK PINS" } } }
    Surface {
        name: "demo-edge"
        kind: "edge"
        bodyWidth: Tokens.px(400)
        body: Component {
            Panel {
                title: "EDGE"
                subtitle: "CONTROLS WILL LIVE HERE"
                Column {
                    width: parent.width
                    spacing: Tokens.s3
                    Section { title: "SOUND"; Entry { label: "SPEAKERS"; description: "Built-in audio" } }
                    Section { title: "NETWORK"; expanded: false; Entry { label: "[NETWORK]"; description: "Connected" } }
                }
            }
        }
    }
    Surface { name: "demo-overlay"; kind: "overlay"; body: Component { DemoBody { kindText: "OVERLAY · CENTRE" } } }
}
