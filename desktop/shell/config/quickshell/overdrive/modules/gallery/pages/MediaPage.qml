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

    Specimen {
        title: "APPICON"
        note: page.usesOf(["AppIcon"])
        Sample { label: "TERMINAL"; AppIcon { appId: "org.wezfurlong.wezterm"; size: Tokens.px(32) } }
        Sample { label: "BROWSER"; AppIcon { appId: "zen"; size: Tokens.px(32) } }
        Sample { label: "UNKNOWN"; AppIcon { appId: "no-such-app"; size: Tokens.px(32) } }
    }

    Specimen {
        title: "COVER · MEDIA CONTROLS · VISUALISER"
        note: page.usesOf(["Cover", "MediaControls", "Visualiser"])
        Sample { label: "COVER"; Cover { width: Tokens.px(72); height: Tokens.px(72) } }
        Sample { label: "CONTROLS"; MediaControls {} }
        Sample { label: "VISUALISER"; Visualiser { width: Tokens.px(200); height: Tokens.px(40) } }
    }
}
