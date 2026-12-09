// A HUD panel: a Draft frame sized to the column it holds, which drags out when shown and switches off like
// a TV when hidden
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    default property alias body: inner.data
    property alias title: frame.title
    property alias tag: frame.tag
    property alias note: frame.note
    property alias beat: frame.beat
    property alias sign: frame.sign
    property alias shown: frame.shown

    implicitHeight: frame.height

    Draft {
        id: frame

        width: parent.width
        height: head + pad * 0.6 + inner.implicitHeight + pad
        tvOff: true

        Column {
            id: inner
            width: parent.width
            spacing: Tokens.s4
        }
    }
}
