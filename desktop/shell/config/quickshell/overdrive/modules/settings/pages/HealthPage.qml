// overdrive doctor's checks: problems first with their fix hint, then notes, dismissed and passing ones
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: doctor.running && findings.length === 0

    property var findings: []
    property var counts: ({})
    property bool showPassing: false
    // false until a check answered
    property bool known: false
    property string failure: ""
    toast: failure
    toastBad: true
    readonly property var problems: findings.filter(f => !f.dismissed && (f.severity === "error" || f.severity === "warn"))
    readonly property var notes: findings.filter(f => !f.dismissed && f.severity === "info")
    readonly property var dismissed: findings.filter(f => f.dismissed)
    readonly property var passing: findings.filter(f => !f.dismissed && f.severity === "ok")

    // asked for while a check ran: that one may have read the state from before a fix
    property bool again: false
    function refresh() {
        if (doctor.running)
            again = true;
        else
            doctor.running = true;
    }

    IpcHandler {
        target: "healthpage"
        function reload(): void { root.refresh(); }
    }

    // the remedy names commands in backticks; the page shows them plain
    function plain(t) {
        return (t || "").replace(/`/g, "");
    }

    function describe(f) {
        return [f.detail, f.remedy ? "Fix: " + plain(f.remedy) : "", (f.evidence || []).slice(0, 4).map(e => "· " + Redact.mask(e)).join("\n")].filter(s => s).join("\n");
    }

    // the page checks again when the command ends
    function inTerminal(cmd) {
        Jobs.open("a terminal", [...Config.promptTerminal, "sh", "-c", cmd + "; qs -c overdrive ipc call healthpage reload >/dev/null 2>&1; printf '\\npress enter to close'; read -r _"]);
    }

    Component.onCompleted: refresh()

    Process {
        id: doctor
        command: ["overdrive", "--json", "doctor"]
        onRunningChanged: {
            if (!running && root.again) {
                root.again = false;
                Qt.callLater(root.refresh);
            }
        }
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse(text).data;
                    root.findings = d.findings || [];
                    root.counts = d.counts || {};
                    root.known = true;
                    root.failure = "";
                } catch (e) {
                    root.known = false;
                    root.failure = "The health check gave no answer; run overdrive doctor in a terminal";
                }
            }
        }
    }

    Process {
        id: dismissP
        onExited: root.refresh()
    }

    SettingRow {
        label: !root.known ? (doctor.running ? "CHECKING" : "CHECK FAILED") : root.problems.length > 0 ? root.problems.length + (root.problems.length === 1 ? " NEEDS ATTENTION" : " NEED ATTENTION") : "ALL CLEAR"
        description: !root.known ? "" : (root.counts.ok || 0) + " checks pass, " + (root.counts.info || 0) + " notes, " + (root.counts.dismissed || 0) + " dismissed. Checked after login too, with a notification when something new goes wrong."

        Button {
            text: doctor.running ? "CHECKING..." : "CHECK AGAIN"
            busy: doctor.running
            enabled: !doctor.running
            onClicked: root.refresh()
        }
    }

    component Finding: SettingRow {
        id: row

        required property var modelData
        property bool restore: false

        label: modelData.title.toUpperCase()
        description: root.describe(modelData) + "\n" + modelData.id

        Row {
            spacing: Tokens.s3

            Badge {
                anchors.verticalCenter: parent.verticalCenter
                text: row.modelData.severity.toUpperCase()
                on: row.modelData.severity === "error" || row.modelData.severity === "warn"
            }

            Button {
                visible: row.modelData.fixable && !row.restore
                text: "FIX"
                primary: true
                onClicked: root.inTerminal("overdrive doctor --fix --category " + row.modelData.category)
            }

            Button {
                // errors cannot be dismissed
                visible: row.restore || row.modelData.severity !== "error"
                text: row.restore ? "SHOW AGAIN" : "DISMISS"
                enabled: !dismissP.running
                onClicked: {
                    dismissP.command = ["overdrive", "doctor", row.restore ? "undismiss" : "dismiss", row.modelData.id];
                    dismissP.running = true;
                }
            }
        }
    }

    SettingsSection {
        visible: root.problems.length > 0
        title: "NEEDS ATTENTION : " + root.problems.length

        Repeater {
            model: root.problems
            Finding {}
        }
    }

    SettingsSection {
        visible: root.notes.length > 0
        title: "NOTES : " + root.notes.length

        Repeater {
            model: root.notes
            Finding {}
        }
    }

    SettingsSection {
        visible: root.dismissed.length > 0
        title: "DISMISSED : " + root.dismissed.length

        Repeater {
            model: root.dismissed
            Finding { restore: true }
        }
    }

    SettingsSection {
        title: "PASSING : " + root.passing.length

        headerRight: Button {
            text: root.showPassing ? "HIDE" : "SHOW"
            onClicked: root.showPassing = !root.showPassing
        }

        Repeater {
            model: root.showPassing ? root.passing : []

            SettingRow {
                required property var modelData

                label: modelData.title.toUpperCase()
                description: (modelData.detail ? modelData.detail + "\n" : "") + modelData.id
            }
        }
    }
}
