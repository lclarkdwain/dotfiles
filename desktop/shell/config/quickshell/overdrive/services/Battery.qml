pragma Singleton
// Laptop battery state from UPower
import QtQuick
import Quickshell
import Quickshell.Services.UPower

Singleton {
    readonly property var device: UPower.displayDevice
    readonly property bool present: device !== null && device.isLaptopBattery
    readonly property int percent: device ? Math.round(device.percentage * 100) : 0
    readonly property bool charging: device !== null && [UPowerDeviceState.Charging, UPowerDeviceState.FullyCharged, UPowerDeviceState.PendingCharge].includes(device.state)
    readonly property bool full: device !== null && device.state === UPowerDeviceState.FullyCharged
    // watts, positive while discharging or charging
    readonly property real rate: device ? Math.abs(device.changeRate) : 0
    // seconds until empty (discharging) or full (charging); 0 when unknown
    readonly property int timeLeft: !device ? 0 : charging ? device.timeToFull : device.timeToEmpty
    readonly property int health: device && device.healthSupported ? Math.round(device.healthPercentage) : 0

    // warn once per discharge at each level; plugging in re-arms them
    readonly property int lowAt: 20
    readonly property int criticalAt: 5
    property int warned: 0 // 0 none, 1 low, 2 critical
    // discharging at or below the low warning; the bar, HUD and dashboard turn red
    readonly property bool low: present && !charging && percent <= lowAt

    function check() {
        if (!present)
            return;
        if (charging) {
            warned = 0;
        } else if (percent <= criticalAt && warned < 2) {
            warned = 2;
            Quickshell.execDetached(["sh", "-c", '[ "$(notify-send -a overdrive -u critical -i battery-empty -A suspend=Suspend "Battery critical" "$1% left. Plug in now or suspend.")" = suspend ] && systemctl suspend', "sh", String(percent)]);
        } else if (percent <= lowAt && warned < 1) {
            warned = 1;
            Quickshell.execDetached(["notify-send", "-a", "overdrive", "-i", "battery-caution", "-h", "string:x-overdrive-level:warning", "Battery low", percent + "% left (" + duration(timeLeft) + ")."]);
        }
    }

    onPercentChanged: check()
    onChargingChanged: check()
    onPresentChanged: check()
    Component.onCompleted: check()

    function duration(s) {
        if (s <= 0)
            return "--";
        const h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60);
        return h > 0 ? h + "h " + m + "m" : m + "m";
    }
}
