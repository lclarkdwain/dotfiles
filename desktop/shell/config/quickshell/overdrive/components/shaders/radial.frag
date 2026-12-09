// Today's audio waveform round a circle, drawn per pixel: 28 levels mirrored so the bass sits at the sides and
// the treble top and bottom; an outer lobe fading in from the centre and out to its reach, an inner lobe amber
// at the centre to coral (cyan while swelling, grown by jolt), a soft coral glow, and scanlines as rings every
// 3 px from base. Rebuild with:
//   /usr/lib/qt6/bin/qsb --glsl "100 es,120,150" --hlsl 50 --msl 12 -o radial.frag.qsb radial.frag
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 px;
    float base;
    float reach;
    float jolt;
    vec4 lv0;
    vec4 lv1;
    vec4 lv2;
    vec4 lv3;
    vec4 lv4;
    vec4 lv5;
    vec4 lv6;
    vec4 glitch;
    vec4 warn;
    vec4 accent;
    vec4 bg;
};

float level(int i) {
    vec4 v = i < 4 ? lv0 : i < 8 ? lv1 : i < 12 ? lv2 : i < 16 ? lv3 : i < 20 ? lv4 : i < 24 ? lv5 : lv6;
    int k = i - (i / 4) * 4;
    return k == 0 ? v.x : k == 1 ? v.y : k == 2 ? v.z : v.w;
}

float band(int i) {
    return i < 28 ? level(27 - i) : level(i - 28);
}

// level at x (0..1 round the circle from the bottom); each half sweeps the mirrored bands
float amp(float x) {
    float h = x < 0.5 ? x * 2.0 : (1.0 - x) * 2.0;
    float p = clamp(h, 0.0, 1.0) * 55.0;
    int a = int(floor(p));
    int b = min(55, a + 1);
    float t = (1.0 - cos((p - float(a)) * 3.14159265)) / 2.0;
    return min(1.0, mix(band(a), band(b), t) * 1.9);
}

vec4 over(vec4 under, vec3 c, float a) {
    float out_a = a + under.a * (1.0 - a);
    vec3 rgb = out_a > 0.0 ? (c * a + under.rgb * under.a * (1.0 - a)) / out_a : vec3(0.0);
    return vec4(rgb, out_a);
}

void main() {
    vec2 p = qt_TexCoord0 * px;
    vec2 v = p - px / 2.0;
    float d = length(v);
    // screen angle from the bottom, clockwise, as a fraction of a turn
    float x = fract((degrees(atan(v.y, v.x)) - 90.0) / 360.0 + 1.0);

    float a = amp(x);
    float ro = base + a * reach;
    float ri = base + a * reach * (0.6 + jolt);
    vec4 col = vec4(0.0);

    // the outer lobe's strength at radius r: clear at the centre, strongest just past base, clear at full reach
    float k = base / (base + reach) + 0.05;
    float fo = d / (base + reach);
    float fe = ro / (base + reach);
    float alo = max(0.0, fo < k ? 0.45 * fo / k : 0.45 * (1.0 - (fo - k) / (1.0 - k)));
    float ale = max(0.0, fe < k ? 0.45 * fe / k : 0.45 * (1.0 - (fe - k) / (1.0 - k)));

    // the glow: a blurred copy of the lobes, so only as strong as each lobe is at its edge
    if (d > ro)
        col = over(col, glitch.rgb, 0.5 * ale * exp(-(d - ro) / 1.4));
    if (d <= ro)
        col = over(col, glitch.rgb, alo);
    if (d > ri && d <= ro)
        col = over(col, glitch.rgb, 0.4 * exp(-(d - ri) / 1.6));
    // the inner lobe: amber at the centre to coral at its reach; all cyan while swelling
    if (d <= ri) {
        float f = clamp(d / (base + reach * 0.6), 0.0, 1.0);
        vec3 c = jolt != 0.0 ? accent.rgb : mix(warn.rgb, glitch.rgb, f);
        col = over(col, c, mix(0.9, 0.8, f));
    }
    // scanlines: rings one pixel wide every 3 px from base, as far as reach
    float s = d - base;
    if (s >= -0.5 && s < floor(reach / 3.0) * 3.0) {
        // coverage of the one-pixel ring at this distance, smoothed like an antialiased circle
        float cover = 1.0 - smoothstep(0.35, 1.0, abs(mod(s, 3.0) - 0.5));
        col = over(col, bg.rgb, 0.55 * cover);
    }

    fragColor = vec4(col.rgb * col.a, col.a) * qt_Opacity;
}
