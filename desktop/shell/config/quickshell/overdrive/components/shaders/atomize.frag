// Breaks a round item down from its centre outward: first its lines fracture into short arc fragments that slip
// out of place, then the fragments collapse into dots that drift outward and wink out. progress 0 is untouched,
// 1 is gone. The source carries a margin round the item, `inset` of the texture, for the drift. Rebuild with:
//   /usr/lib/qt6/bin/qsb --glsl "100 es,120,150" --hlsl 50 --msl 12 -o atomize.frag.qsb atomize.frag
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float progress;
    float seed;
    vec2 px;
    vec4 tint;
};

layout(binding = 1) uniform sampler2D source;

const float PI = 3.14159265;

float hash(float n) {
    return fract(sin(n * 12.9898 + seed * 78.233) * 43758.5453);
}

vec2 toUv(float r, float a) {
    return vec2(0.5) + vec2(cos(a), sin(a)) * r / px;
}

void main() {
    float p = clamp(progress, 0.0, 1.0);
    if (p <= 0.0) {
        fragColor = texture(source, qt_TexCoord0) * qt_Opacity;
        return;
    }
    vec2 d = (qt_TexCoord0 - 0.5) * px;
    float r = length(d);
    float a = atan(d.y, d.x);

    // fracture: arc fragments ~18px long in 10px bands, each slipping round by its own amount; some drop out
    float s1 = clamp(p / 0.4, 0.0, 1.0);
    if (p < 0.4) {
        float band = floor(r / 10.0);
        float n = max(6.0, floor(2.0 * PI * (band + 0.5) * 10.0 / 18.0));
        float slip = (hash(band * 3.1 + 1.0) - 0.5) * 0.22 * s1;
        float a1 = a - slip;
        float seg = floor((a1 + PI) / (2.0 * PI) * n);
        float id = band * 977.0 + seg;
        if (hash(id) < s1 * 0.45) {
            fragColor = vec4(0.0);
            return;
        }
        // a hairline gap between fragments, so the lines read as broken
        float f = fract((a1 + PI) / (2.0 * PI) * n);
        if (s1 > 0.1 && (f < 0.06 || f > 0.94)) {
            fragColor = vec4(0.0);
            return;
        }
        vec4 c = texture(source, toUv(r, a1));
        fragColor = vec4(mix(c.rgb, tint.rgb * c.a, 0.3 * s1), c.a) * qt_Opacity;
        return;
    }

    // atoms: each 4px cell of the source becomes a dot; every angular sector drifts out at its own speed
    float s2 = (p - 0.4) / 0.6;
    float sector = floor((a + PI) / (2.0 * PI) * 240.0);
    float speed = 0.35 + hash(sector + 50.0) * 0.65;
    float grow = 1.0 + speed * 0.55 * s2 * s2;
    float rs = r / grow;
    float cell = 4.0;
    float band = floor(rs / cell);
    float rc = (band + 0.5) * cell;
    float n = max(6.0, floor(2.0 * PI * rc / cell));
    float ai = floor((a + PI) / (2.0 * PI) * n);
    float ac = (ai + 0.5) / n * 2.0 * PI - PI;
    float id = band * 1931.0 + ai;
    // winks out at a random moment
    if (hash(id) < s2 * 1.15 - 0.1) {
        fragColor = vec4(0.0);
        return;
    }
    // faint fills fade rather than turn into a grid of dark atoms
    vec4 c = texture(source, toUv(rc, ac));
    if (c.a < 0.12) {
        fragColor = vec4(0.0);
        return;
    }
    vec2 here = vec2(cos(a), sin(a)) * rs;
    vec2 centre = vec2(cos(ac), sin(ac)) * rc;
    float rad = cell * (0.5 - 0.22 * s2);
    float dot = 1.0 - smoothstep(rad - 0.6, rad + 0.6, length(here - centre));
    float glow = max(c.r, max(c.g, c.b));
    vec3 col = mix(c.rgb / max(c.a, 0.001), tint.rgb, 0.45 + 0.4 * s2) * (0.7 + 0.6 * glow);
    float alpha = dot * min(1.0, c.a * 1.6) * (1.0 - s2 * s2);
    fragColor = vec4(col * alpha, alpha) * qt_Opacity;
}
