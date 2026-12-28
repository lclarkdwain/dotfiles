// Scrolling page body for the settings window; children stack in a column
import QtQuick
import qs.components
import qs.services
import qs.theme

Flickable {
    id: root

    default property alias content: column.data
    property int spacing: 10
    // something is being filled in: Esc calls leaveForm() before it closes the window
    property bool inForm: false
    function leaveForm() {}
    property string leaveText: "LEAVE FORM"
    // a page with views of its own side by side moves the keyboard itself: true when it did
    function moveKey(control, dx, dy) { return false; }
    function scrollKey(by) { return false; }
    // buttons for the title's row, beside the close button
    property Component titleRight: null
    // the page's last action, running or ended, pinned to the top so it shows wherever you scrolled
    property string toast: ""
    property bool toastBad: false
    property bool toastBusy: false
    property bool toastHidden: false
    onToastChanged: {
        toastHidden = false;
        if (!acting)
            actText = "";
    }

    // a quick command run for this page: its outcome takes the strip, and acted() reports it. One at a time
    signal acted(string label, bool ok)
    property int actId: 0
    property bool acting: false
    property bool actBad: false
    property string actText: ""

    function act(label, command, okCodes) {
        if (acting)
            return;
        acting = true;
        actBad = false;
        actText = label + "…";
        toastHidden = false;
        actId = Jobs.act(label, command, okCodes);
    }

    // for a page's own reads: say why something is missing
    function fail(text) {
        actBad = true;
        actText = text;
        toastHidden = false;
    }

    Connections {
        target: Jobs
        function onActed(id, label, ok, why) {
            if (id !== root.actId)
                return;
            Jobs.seen = id;
            root.acting = false;
            root.actBad = !ok;
            root.actText = label + (ok ? ": done" : ": " + why);
            root.toastHidden = false;
            root.acted(label, ok);
        }
    }

    readonly property string stripText: actText !== "" ? actText : toast
    readonly property bool stripBad: actText !== "" ? actBad : toastBad
    readonly property bool stripBusy: actText !== "" ? acting : toastBusy
    // room at the top for what is pinned there; a page adds its own
    property real pinned: strip.visible ? strip.height + 8 : 0
    topMargin: pinned
    // at the top, make the room visible; further down, leave the reader where they are
    property real lastPinned: 0
    onPinnedChanged: {
        if (contentY <= -lastPinned + 1)
            contentY = -pinned;
        lastPinned = pinned;
    }
    // the page is reading what it shows: a line scans along the top
    property bool loading: false

    clip: true
    contentWidth: width
    contentHeight: column.implicitHeight + 8
    boundsBehavior: Flickable.StopAtBounds

    Column {
        id: column
        // inset so section lines that run past the edges are not clipped
        x: Tokens.s4
        width: root.width - 12 - 2 * Tokens.s4
        spacing: root.spacing
    }

    ScrollThumb { view: root }

    Item {
        parent: root
        z: 2
        visible: root.loading
        width: root.width - 6
        height: 2
        clip: true

        Rectangle {
            id: scanLine
            width: parent.width * 0.25
            height: parent.height
            color: Theme.accent
            NumberAnimation on x {
                running: root.loading && root.visible
                from: -scanLine.width
                to: scanLine.parent.width
                duration: 1100
                loops: Animation.Infinite
            }
        }
    }

    // success leaves on its own; a failure stays until dismissed
    Timer {
        interval: 6000
        running: strip.visible && !root.stripBad && !root.stripBusy
        onTriggered: root.toastHidden = true
    }

    Rectangle {
        id: strip

        readonly property color tone: root.stripBad ? Theme.alert : Theme.accent

        parent: root
        z: 3
        visible: root.stripText !== "" && !root.toastHidden
        width: root.width - 12
        height: Math.max(36, toastText.implicitHeight + 16)
        color: Theme.mantle
        border.color: tone

        Rectangle {
            width: 4
            height: parent.height
            color: strip.tone
            SequentialAnimation on opacity {
                running: root.stripBusy && strip.visible
                loops: Animation.Infinite
                alwaysRunToEnd: true
                NumberAnimation { to: 0.2; duration: 450 }
                NumberAnimation { to: 1; duration: 450 }
            }
        }

        Txt {
            id: toastText
            anchors.left: parent.left
            anchors.leftMargin: 16
            anchors.right: dismiss.left
            anchors.rightMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            role: "caption"
            font.pixelSize: 12
            wrapMode: Text.Wrap
            maximumLineCount: 10
            text: (root.stripBusy ? "" : root.stripBad ? "✕ " : "✓ ") + Redact.mask(root.stripText)
            color: strip.tone
        }

        Button {
            id: dismiss
            visible: !root.stripBusy
            anchors.right: parent.right
            anchors.rightMargin: 6
            y: 4
            text: "DISMISS"
            onClicked: root.toastHidden = true
        }
    }
}
