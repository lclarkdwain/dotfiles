import QtQuick
import qs.components
import qs.theme
import "../"

Column {
    id: page

    property string mode: "new"
    property var uses: ({})
    function usesOf(names: var): string {
        const n = names.reduce((sum, k) => sum + (page.uses[k] || 0), 0);
        return n + " OLD USES LEFT · " + names.join(", ").toUpperCase();
    }

    spacing: Tokens.s5

    Job { id: demo; name: "demo check" }

    Specimen {
        title: "JOB · STATES"
        note: "NEW · RUNS ANY COMMAND, KEEPS ITS OUTPUT"
        Sample {
            label: "RUN IT"
            ActionButton {
                width: Tokens.px(360)
                job: demo
                text: "CHECK"
                command: ["sh", "-c", "echo checking; sleep 1.2; echo all good"]
            }
        }
    }

    Specimen {
        title: "STATUSLINE · THE BOTTOM OF EVERY WINDOW"
        note: "NEW"
        Sample {
            label: "FOLLOWS THE JOB ABOVE"
            StatusLine { width: Tokens.px(620); job: demo; note: "GALLERY" }
        }
    }
}
