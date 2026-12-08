// The line along the bottom of a window: the last job, how it ended and when, plus a note on the right
import QtQuick
import qs.theme

Rectangle {
    id: root

    property Job job: null
    property string note: ""
    // ticks the "ago" text
    property double now: Date.now()

    readonly property string ago: {
        const s = Math.max(0, Math.round((now - (job ? job.endedAt : 0)) / 1000));
        return s < 60 ? s + "S AGO" : s < 3600 ? Math.round(s / 60) + "M AGO" : Math.round(s / 3600) + "H AGO";
    }
    readonly property string summary: {
        if (!job || job.status === "idle")
            return "READY";
        const what = (job.name || "ACTION").toUpperCase();
        if (job.working)
            return what + " · WORKING";
        return what + (job.status === "done" ? " · ✓ DONE " : " · ✕ FAILED ") + ago;
    }

    implicitHeight: Tokens.px(28)
    color: Qt.alpha(Theme.mantle, 0.9)

    Timer {
        interval: 1000
        repeat: true
        running: root.visible && root.job !== null && root.job.status !== "idle" && !root.job.working
        onTriggered: root.now = Date.now()
    }

    Rectangle {
        width: parent.width
        height: 1
        color: Theme.line
    }

    Row {
        x: Tokens.s6
        anchors.verticalCenter: parent.verticalCenter
        spacing: Tokens.s4

        Rectangle {
            width: Tokens.s3
            height: Tokens.s3
            anchors.verticalCenter: parent.verticalCenter
            color: !root.job || root.job.status === "idle" ? Theme.dim : root.job.working ? Theme.accent : root.job.status === "done" ? Theme.accentHi : Theme.alert
        }

        Txt {
            role: "caption"
            text: "LAST ACTION · " + root.summary
        }
    }

    Txt {
        anchors.right: parent.right
        anchors.rightMargin: Tokens.s6
        anchors.verticalCenter: parent.verticalCenter
        role: "caption"
        text: root.note
        color: Theme.dim
    }
}
