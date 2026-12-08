// The workspaces the bar folded into its range cell, dropped under that cell on hover through the panel host
import QtQuick
import qs.components
import qs.theme

Surface {
    name: "workspaces-rest"
    anchor: "top"
    keys: "none"

    body: Component {
        Panel {
            id: panel
            property var record: null
            readonly property var ids: record && record.data ? record.data.ids : []

            implicitWidth: Tokens.px(320)
            implicitHeight: list.implicitHeight + 2 * Tokens.s5
            padding: Tokens.s5

            Column {
                id: list
                width: parent.width
                spacing: Tokens.s3
                Repeater {
                    model: panel.ids
                    WsCell { required property var modelData; wsId: modelData }
                }
            }
        }
    }
}
