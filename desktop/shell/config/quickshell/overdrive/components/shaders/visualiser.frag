// The bar's audio waveform, drawn per pixel: 28 levels mirrored so the bass sits in the middle, eased
// between bands and shaped by a bell; an outer lobe fading to the edges, an inner lobe coral round an amber
// core (cyan while jolted, shifted by jolt), a soft coral glow and scanlines every 3 px. Stretches thinner
// than 1.5 px are left out. Rebuild with:
//   /usr/lib/qt6/bin/qsb --glsl "100 es,120,150" --hlsl 50 --msl 12 -o visualiser.frag.qsb visualiser.frag
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 px;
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

// the mirrored bands: 27..0 then 0..27
float band(int i) {
    return i < 28 ? level(27 - i) : level(i - 28);
}

// half-height at x (0..1) as a fraction of the half-height of the item
float amp(float x) {
    float p = clamp(x, 0.0, 1.0) * 55.0;
    int a = int(floor(p));
    int b = min(55, a + 1);
    float t = (1.0 - cos((p - float(a)) * 3.14159265)) / 2.0;
    float v = mix(band(a), band(b), t);
    float pos = x * 2.0 - 1.0;
    return min(1.0, v * 1.9) * exp(-pos * pos / 0.4);
}

// colour over a straight-alpha layer
vec4 over(vec4 under, vec3 c, float a) {
    float out_a = a + under.a * (1.0 - a);
    vec3 rgb = out_a > 0.0 ? (c * a + under.rgb * under.a * (1.0 - a)) / out_a : vec3(0.0);
    return vec4(rgb, out_a);
}

void main() {
    vec2 p = qt_TexCoord0 * px;
    float mid = px.y / 2.0;
    float dy = abs(p.y - mid);
    float x = qt_TexCoord0.x;

    float a = amp(x) * mid;
    float ai = amp(x + jolt) * mid * 0.6;
    vec4 col = vec4(0.0);

    // the glow round the outer lobe
    if (a >= 1.5) {
        float d = max(0.0, dy - a);
        col = over(col, glitch.rgb, 0.45 * exp(-d / 1.4) * step(0.001, d));
    }
    // the outer lobe, strongest at the middle line
    if (a >= 1.5 && dy <= a)
        col = over(col, glitch.rgb, 0.4 * (1.0 - dy / mid));
    // the inner lobe: coral, amber at the centre; all cyan while jolted
    if (ai >= 1.5 && dy <= ai) {
        bool jolted = jolt != 0.0;
        float t = clamp((x - 0.15) / 0.35, 0.0, 1.0);
        float u = clamp((x - 0.5) / 0.35, 0.0, 1.0);
        vec3 c = jolted ? accent.rgb : (x < 0.5 ? mix(glitch.rgb, warn.rgb, t) : mix(warn.rgb, glitch.rgb, u));
        float al = x < 0.5 ? mix(0.8, 0.9, t) : mix(0.9, 0.8, u);
        col = over(col, c, al);
    }
    // scanlines: every third row of the waveform dimmed by the background; the clear area stays clear
    if (mod(floor(p.y), 3.0) == 1.0)
        col.rgb = mix(col.rgb, bg.rgb, 0.55);

    fragColor = vec4(col.rgb * col.a, col.a) * qt_Opacity;
}
