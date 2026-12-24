pragma Singleton
// Current weather and forecast from Open-Meteo for the city in Config.weather.city; refreshes every 30 min
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    readonly property string city: Config.weather.city
    // the geocoder matches only the town name, so "Town, Province" is split and the rest picks the result
    readonly property var cityParts: city.split(",").map(s => s.trim().toLowerCase()).filter(s => s !== "")
    readonly property bool fahrenheit: Config.weather.fahrenheit

    // First result whose province, region or country matches every part after the town name
    function pick(results) {
        const want = cityParts.slice(1);
        const match = results.find(r => {
            const areas = [r.admin1, r.admin2, r.admin3, r.admin4, r.country, r.country_code].filter(a => a).map(a => a.toLowerCase());
            return want.every(w => areas.some(a => a.includes(w)));
        });
        return match || results[0];
    }
    property string place: ""
    // province or region of the matched place
    property string area: ""
    property real lat: NaN
    property real lon: NaN
    property bool ready: false
    property string error: ""

    property real temp: 0
    property real feels: 0
    property int humidity: 0
    property real wind: 0
    property int code: 0
    property bool day: true
    // [{ time, code, temp, day }] for the next 12 hours; [{ date, code, max, min }] for 7 days
    property var hourly: []
    property var daily: []

    readonly property string unit: fahrenheit ? "°F" : "°C"
    readonly property string description: describe(code)
    readonly property string icon: glyph(code, day)

    function describe(c) {
        if (c === 0) return "CLEAR";
        if (c <= 2) return "PARTLY CLOUDY";
        if (c === 3) return "OVERCAST";
        if (c <= 48) return "FOG";
        if (c <= 57) return "DRIZZLE";
        if (c <= 67) return "RAIN";
        if (c <= 77) return "SNOW";
        if (c <= 82) return "SHOWERS";
        if (c <= 86) return "SNOW SHOWERS";
        return "THUNDERSTORM";
    }

    function glyph(c, isDay) {
        if (c === 0) return isDay ? "󰖙" : "󰖔";
        if (c <= 2) return isDay ? "󰖕" : "󰼱";
        if (c === 3) return "󰖐";
        if (c <= 48) return "󰖑";
        if (c <= 57) return "󰖗";
        if (c <= 67) return "󰖖";
        if (c <= 77) return "󰖘";
        if (c <= 82) return "󰖖";
        if (c <= 86) return "󰼶";
        return "󰖓";
    }

    function refresh() {
        if (!city) {
            ready = false;
            error = "";
            return;
        }
        if (isNaN(lat))
            geocode.running = true;
        else
            forecast.running = true;
    }

    onCityChanged: {
        lat = NaN;
        lon = NaN;
        ready = false;
        refresh();
    }
    onFahrenheitChanged: refresh()

    Process {
        id: geocode
        command: ["curl", "-fsS", "--max-time", "10", "https://geocoding-api.open-meteo.com/v1/search?count=20&format=json&name=" + encodeURIComponent(root.cityParts[0] || "")]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const r = JSON.parse(text).results;
                    if (!r || !r.length) {
                        root.error = "CITY NOT FOUND";
                        return;
                    }
                    const p = root.pick(r);
                    root.lat = p.latitude;
                    root.lon = p.longitude;
                    root.place = p.name + (p.country_code ? ", " + p.country_code : "");
                    root.area = p.admin2 || p.admin1 || "";
                    forecast.running = true;
                } catch (e) {
                    root.error = "OFFLINE";
                }
            }
        }
    }

    Process {
        id: forecast
        command: ["curl", "-fsS", "--max-time", "10", "https://api.open-meteo.com/v1/forecast?timezone=auto&forecast_days=7&forecast_hours=12"
            + "&latitude=" + root.lat + "&longitude=" + root.lon
            + "&current=temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,weather_code,is_day"
            + "&hourly=temperature_2m,weather_code,is_day&daily=weather_code,temperature_2m_max,temperature_2m_min,sunrise,sunset"
            + (root.fahrenheit ? "&temperature_unit=fahrenheit&wind_speed_unit=mph" : "")]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse(text);
                    const c = d.current;
                    root.temp = c.temperature_2m;
                    root.feels = c.apparent_temperature;
                    root.humidity = c.relative_humidity_2m;
                    root.wind = c.wind_speed_10m;
                    root.code = c.weather_code;
                    root.day = c.is_day === 1;
                    root.hourly = d.hourly.time.map((t, i) => ({ time: t.slice(11, 16), code: d.hourly.weather_code[i], temp: d.hourly.temperature_2m[i], day: d.hourly.is_day[i] === 1 }));
                    root.daily = d.daily.time.map((t, i) => ({ date: t, code: d.daily.weather_code[i], max: d.daily.temperature_2m_max[i], min: d.daily.temperature_2m_min[i], sunrise: (d.daily.sunrise[i] || "").slice(11, 16), sunset: (d.daily.sunset[i] || "").slice(11, 16) }));
                    root.error = "";
                    root.ready = true;
                } catch (e) {
                    root.error = "OFFLINE";
                }
            }
        }
    }

    Timer {
        interval: 30 * 60 * 1000
        running: root.city !== ""
        repeat: true
        triggeredOnStart: true
        onTriggered: root.refresh()
    }
}
