// One state of a component in a Specimen, with its label underneath
import QtQuick
import qs.components
import qs.theme

Column {
    id: root

    property string label: ""
    default property alias content: holder.data

    spacing: Tokens.s4

    Row {
        id: holder
    }

    Txt {
        role: "caption"
        text: root.label
        color: Theme.dim
    }
}
