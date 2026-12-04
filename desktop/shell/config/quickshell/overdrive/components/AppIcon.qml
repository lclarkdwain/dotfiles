// Icon for an app id, trying desktop-entry and theme names; two letters if none load
import QtQuick
import Quickshell
import qs.theme

Item {
    id: root

    property string appId: ""
    property int size: 32
    property int ci: 0

    // reading applications re-runs the lookup once entries finish loading
    readonly property var entry: DesktopEntries.applications.values.length >= 0 ? DesktopEntries.heuristicLookup(appId) : null
    readonly property var cands: {
        const id = appId || "";
        const out = [];
        for (const n of [entry ? entry.icon : "", id, id.toLowerCase(), id.split(".").pop().toLowerCase()]) {
            if (!n)
                continue;
            if (n.startsWith("/")) {
                out.push("file://" + n);
                continue;
            }
            const p = Quickshell.iconPath(n, true);
            if (p)
                out.push(p);
        }
        return out;
    }

    width: size
    height: size
    onCandsChanged: ci = 0

    Image {
        anchors.fill: parent
        sourceSize: Qt.size(root.size * 2, root.size * 2)
        asynchronous: true
        smooth: true
        source: root.ci < root.cands.length ? root.cands[root.ci] : ""
        visible: status === Image.Ready
        onStatusChanged: if (status === Image.Error) root.ci++
    }

    Text {
        anchors.centerIn: parent
        visible: root.ci >= root.cands.length
        text: (root.appId || "?").split(".").pop().slice(0, 2).toUpperCase()
        color: Theme.muted
        font.family: Theme.ui
        font.pixelSize: root.size * 0.45
        font.bold: true
    }
}
