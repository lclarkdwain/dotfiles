pragma Singleton
// Who is using the microphone or sharing the screen, from the PipeWire graph
import QtQuick
import Quickshell
import Quickshell.Services.Pipewire

Singleton {
    id: root

    // app streams recording from a real input; sink monitors (cava, visualisers) do not count
    readonly property var micStreams: {
        const streams = [];
        for (const g of Pipewire.linkGroups.values) {
            if (g.source && g.target && g.source.type === PwNodeType.AudioSource && g.target.type === PwNodeType.AudioInStream && !streams.includes(g.target))
                streams.push(g.target);
        }
        return streams;
    }
    readonly property bool mic: micStreams.length > 0
    readonly property string micApps: names(micStreams)

    // xdg-desktop-portal-hyprland keeps a node per active screen share
    readonly property bool screen: Pipewire.nodes.values.some(n => n.name.startsWith("xdph-streaming-"))

    // distinct app names, upper-case, comma separated
    function names(nodes) {
        const out = [];
        for (const n of nodes) {
            const p = n.properties || {};
            const app = p["application.name"] || "", bin = p["application.process.binary"] || "";
            // a stream named after its app plus a part, like "ZOOM VoiceEngine", shows as the app
            const name = (bin && app.toLowerCase().startsWith(bin.toLowerCase()) ? bin : app || bin || n.name || "").toUpperCase();
            if (name && !out.includes(name))
                out.push(name);
        }
        return out.join(", ");
    }

    // bind the streams so their properties (app names) are filled in
    PwObjectTracker {
        objects: root.micStreams
    }
}
