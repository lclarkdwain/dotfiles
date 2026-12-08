// A button that runs a Job and shows how it goes: a meter while it works (filling when the job knows its
// progress, sweeping when not), then DONE or FAILED with the time, and the output behind a LOG toggle.
import QtQuick
import qs.theme

Column {
    id: root

    required property Job job
    property string text: ""
    property string workingText: text + "…"
    property bool primary: false
    property bool danger: false
    // the command to run on click; leave empty to handle clicked yourself
    property var command: []
    property bool logOpen: false
    signal clicked

    readonly property string seconds: (job.elapsed / 1000).toFixed(1) + "S"

    spacing: Tokens.s3

    Row {
        spacing: Tokens.s5

        Button {
            text: root.job.working ? root.workingText : root.job.status === "failed" ? "RETRY" : root.text
            primary: root.primary && !root.job.working
            danger: root.danger || root.job.status === "failed"
            enabled: root.enabled && !root.job.working
            onClicked: {
                root.logOpen = false;
                if (root.command.length > 0)
                    root.job.run(root.command);
                root.clicked();
            }
        }

        Txt {
            visible: root.job.status === "done" || root.job.status === "failed"
            role: "caption"
            text: root.job.status === "done" ? "✓ DONE · " + root.seconds : "✕ FAILED · EXIT " + root.job.exitCode
            color: root.job.status === "done" ? Theme.accentHi : Theme.alert
            anchors.verticalCenter: parent.verticalCenter
        }

        Txt {
            visible: root.job.log.length > 0 && !root.job.working
            role: "caption"
            text: (root.logOpen ? "▾" : "▸") + " LOG"
            color: logArea.containsMouse ? Theme.accent : Theme.muted
            anchors.verticalCenter: parent.verticalCenter

            MouseArea {
                id: logArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.logOpen = !root.logOpen
            }
        }
    }

    Meter {
        visible: root.job.working
        width: Math.max(Tokens.px(160), parent.width * 0.4)
        height: Tokens.s2
        stretch: true
        count: 20
        busy: root.job.progress < 0
        value: Math.max(0, root.job.progress)
        color: Theme.accent
    }

    Txt {
        visible: root.job.working && root.job.lastLine !== ""
        width: Math.max(Tokens.px(160), parent.width)
        role: "caption"
        text: root.job.lastLine
    }

    Rectangle {
        visible: root.logOpen && !root.job.working
        width: Math.max(Tokens.px(320), parent.width)
        height: Math.min(logText.implicitHeight + 2 * Tokens.s4, Tokens.px(180))
        color: Qt.alpha(Theme.crust, 0.8)
        border.color: Theme.line
        clip: true

        Flickable {
            anchors.fill: parent
            anchors.margins: Tokens.s4
            contentHeight: logText.implicitHeight
            // newest lines in view
            contentY: Math.max(0, contentHeight - height)

            Txt {
                id: logText
                width: parent.width
                role: "caption"
                elide: Text.ElideNone
                wrapMode: Text.WrapAnywhere
                text: root.job.log.join("\n")
                color: Theme.fgSoft
            }
        }
    }
}
