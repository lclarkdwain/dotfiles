// The HUD's SECURITY panel: every check as a readout in its group, warn and alert values in their colours, hardening
// facts that are not scored, then recent auth events.
import QtQuick
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    property color sign: Theme.sign.security

    // days since the last full upgrade; -1 when unknown. tick re-reads the clock each hour.
    property int tick: 0
    readonly property int days: tick >= 0 && Security.lastUpgrade > 0 ? Math.floor((Date.now() - Security.lastUpgrade) / 86400000) : -1
    Timer {
        interval: 3600000
        running: true
        repeat: true
        onTriggered: root.tick++
    }

    // { code, label, value, level }: level OK, WARN or ALERT is scored; "--" is not known yet
    readonly property var checks: {
        const ready = Security.postureReady;
        const fresh = l => ready ? l : "--";
        const n = Security.newListeners;
        return [
            { code: "FW", label: "FIREWALL", value: Security.firewall ? Security.firewall.toUpperCase() + " ACTIVE" : "NONE RUNNING", level: fresh(Security.firewall ? "OK" : "ALERT") },
            { code: "SSH", label: "SSH SERVER", value: Security.sshd ? "LISTENING" : "OFF", level: fresh(Security.sshd ? "WARN" : "OK") },
            { code: "PORTS", label: "EXPOSED PORTS", value: Security.exposed > 0 ? Security.exposed + " ON THE NETWORK" : "NONE", level: Security.exposed > 0 ? "WARN" : "OK" },
            { code: "NEW", label: "NEW LISTENER", value: n.length ? n.map(l => ":" + l.port + " " + (l.proc || "?").toUpperCase() + " " + l.since).join(" · ") : "NONE", level: n.length ? "ALERT" : "OK" },
            { code: "CVE", label: "CVES", value: !Security.auditInstalled ? "ARCH-AUDIT NOT INSTALLED" : !Security.auditReady ? "CHECKING" : Security.vulnerable === 0 ? "NONE KNOWN" : Security.vulnerable + " PKGS · " + Security.fixable + " FIXABLE", level: !Security.auditInstalled ? "INFO" : !Security.auditReady ? "--" : Security.fixable > 0 ? "ALERT" : Security.vulnerable > 0 ? "WARN" : "OK" },
            { code: "UPD", label: "UPDATES", value: (Updates.total > 0 ? Updates.total + " PENDING" : "UP TO DATE") + (root.days >= 0 ? " · " + (root.days === 0 ? "TODAY" : root.days + "D AGO") : ""), level: root.days > 30 ? "ALERT" : root.days > 7 ? "WARN" : root.days >= 0 || Updates.total === 0 ? "OK" : "WARN" },
            { code: "BOOT", label: "REBOOT", value: Updates.reboot.length ? Updates.reboot.join(" · ").toUpperCase() : "NOT NEEDED", level: Updates.reboot.length ? "WARN" : "OK" },
            { code: "UNITS", label: "FAILED UNITS", value: Security.failedUnits > 0 ? String(Security.failedUnits) : "NONE", level: fresh(Security.failedUnits > 0 ? "ALERT" : "OK") },
            { code: "AUTH", label: "FAILED LOGINS 24H", value: String(Security.authFailures), level: fresh(Security.authFailures >= 10 ? "ALERT" : Security.authFailures > 0 ? "WARN" : "OK") },
            { code: "LOCK", label: "AUTO-LOCK", value: Toggles.keepAwake ? "HELD OFF BY KEEP-AWAKE" : "ARMED", level: Toggles.keepAwake ? "WARN" : "OK" }
        ];
    }
    readonly property var scored: checks.filter(c => c.level === "OK" || c.level === "WARN" || c.level === "ALERT")
    readonly property int passing: scored.filter(c => c.level === "OK").length

    // [label, value, flag] rows for HudGroup, in the order the codes are given
    function rows(codes) {
        return codes.map(code => checks.find(c => c.code === code)).map(c => [c.label, c.value, c.level === "ALERT" ? "ALERT" : c.level === "WARN"]);
    }

    spacing: Tokens.s4

    Row {
        id: cols
        readonly property real colW: (root.width - spacing) / 2
        spacing: Tokens.px(28)

        Column {
            width: cols.colW
            spacing: Tokens.s4
            HudGroup { width: parent.width; sign: root.sign; title: "POSTURE"; rows: root.rows(["FW", "SSH", "LOCK", "UNITS", "AUTH"]) }
            HudGroup { width: parent.width; sign: root.sign; title: "EXPOSURE"; rows: root.rows(["PORTS", "NEW"]) }
        }
        Column {
            width: cols.colW
            spacing: Tokens.s4
            HudGroup { width: parent.width; sign: root.sign; title: "PATCHING"; rows: root.rows(["UPD", "CVE", "BOOT"]) }
            // shown but not scored: they rarely change, and would hold the count down for good
            HudGroup {
                width: parent.width
                sign: root.sign
                title: "HARDENING"
                rows: [
                    ["SECURE BOOT", Security.secureBoot === 1 ? "ON" : Security.secureBoot === 0 ? "OFF" : "N/A", false],
                    ["ROOT DISK", Security.rootEncrypted ? "ENCRYPTED" : "NOT ENCRYPTED", false],
                    ["VPN", Vpn.active ? Redact.mask(Vpn.active.name.toUpperCase()) : "OFF", false]
                ]
            }
        }
    }

    // who asked for privileges, newest first
    HudGroup {
        width: parent.width
        sign: root.sign
        title: "EVENTS" + (Security.authFailures > 0 ? " · " + Security.authFailures + " FAILED IN 24H" : "")
        rows: Security.auth.slice(-5).reverse().map(e => [e.time + "  " + e.source, Redact.mask(e.text), e.failed ? "ALERT" : false])
    }
    Txt {
        visible: Security.auth.length === 0
        role: "caption"
        text: "NO RECENT AUTH EVENTS"
        color: Theme.muted
    }
}
