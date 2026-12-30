/**
 * The planet is drawn by one full-screen shader that solves the sphere for
 * every pixel, so its edge stays perfectly round at any zoom. Everything else
 * is laid over it like symbology on a glass display, and hides itself behind
 * the horizon with a little arithmetic instead of a depth buffer.
 */
const common = /* glsl */ `
#define PI 3.14159265359
uniform vec3 uEye;     // camera position, in Earth radii
uniform vec3 uSun;     // unit vector toward the sun
uniform vec2 uRes;     // drawing buffer size, px
uniform float uRatio;  // device px per css px
uniform float uAnim;   // seconds, for animation
uniform float uPaper;  // 1 on a pale map, where light cannot be added, only mixed in

vec3 lay(vec3 under, vec3 ink, float k) { return mix(under + ink * k, mix(under, ink, clamp(k, 0.0, 1.0)), uPaper); }

vec3 place(vec2 lonlat) {
  vec2 r = radians(lonlat);
  float c = cos(r.y);
  return vec3(c * sin(r.x), sin(r.y), c * cos(r.x));
}
// Above 0 for points on this side of the horizon, 1 straight below the eye.
float facing(vec3 p) {
  float d = length(uEye);
  return (dot(p, uEye) / d - 1.0 / d) / (1.0 - 1.0 / d);
}
// Whether the globe covers a raised point.
bool hidden(vec3 p) {
  vec3 ray = p - uEye;
  float len = length(ray);
  ray /= len;
  float b = dot(uEye, ray);
  float h = b * b - dot(uEye, uEye) + 1.0;
  return h > 0.0 && b < 0.0 && -b - sqrt(h) < len - 0.002;
}
`

export const QUAD_VERT = /* glsl */ `
varying vec2 vNdc;
void main() { vNdc = position.xy; gl_Position = vec4(position.xy, 0.0, 1.0); }
`

/** Light, land, sea, clouds, city lights and the graticule. Shared with tiles. */
const surface = /* glsl */ `
uniform sampler2D uNight, uCloud, uField, uAurora, uIds;
uniform float uNightOn, uCloudOn, uFieldOn, uAuroraOn, uGridOn, uGrid, uPick, uHover, uPicked, uAlt;
uniform sampler2D uShade; // one colour per country, looked up by its number
uniform float uShadeOn;
uniform vec3 uLamp, uCloudInk, uGridInk, uAir, uGlow, uVoid, uAuroraInk;
uniform vec2 uShine;  // light at the edge of day, and what full sun adds
uniform float uDusk;  // the ground's light at night

float same(vec4 t, float id) { return id < 0.5 ? 0.0 : 1.0 - min(1.0, abs(t.r * 255.0 - id)); }
// Country fill with the raster's stair steps smoothed away.
float inside(vec2 uv, float id) {
  vec2 size = vec2(4096.0, 2048.0);
  vec2 p = uv * size - 0.5, f = fract(p), b = (floor(p) + 0.5) / size, s = 1.0 / size;
  return mix(mix(same(textureLod(uIds, b, 0.0), id), same(textureLod(uIds, b + vec2(s.x, 0.0), 0.0), id), f.x),
             mix(same(textureLod(uIds, b + vec2(0.0, s.y), 0.0), id), same(textureLod(uIds, b + s, 0.0), id), f.x), f.y);
}
vec4 tint(vec2 at) {
  vec4 c = texelFetch(uShade, ivec2(int(textureLod(uIds, at, 0.0).r * 255.0 + 0.5), 0), 0);
  return vec4(c.rgb * c.a, c.a);
}
// The same smoothing for a map where every country has its own colour.
vec4 shading(vec2 uv) {
  vec2 size = vec2(4096.0, 2048.0);
  vec2 p = uv * size - 0.5, f = fract(p), b = (floor(p) + 0.5) / size, s = 1.0 / size;
  return mix(mix(tint(b), tint(b + vec2(s.x, 0.0)), f.x), mix(tint(b + vec2(0.0, s.y)), tint(b + s), f.x), f.y);
}
float gridline(float v, float gap, float px) {
  float w = fwidth(v) * px;
  float d = abs(fract(v / gap - 0.5) - 0.5) * gap;
  return 1.0 - smoothstep(w * 0.4, w * 1.4, d);
}
vec3 dress(vec3 ground, vec3 n, vec2 uv, vec2 dx, vec2 dy, vec3 view, float photo) {
  float ndl = dot(n, uSun);
  float day = smoothstep(-0.09, 0.16, ndl);
  float lat = uv.y * 180.0 - 90.0, lon = uv.x * 360.0 - 180.0;
  float cloud = 0.0;
  if (uCloudOn > 0.0) {
    float v = textureGrad(uCloud, uv, dx, dy).r;
    float cold = smoothstep(18.0, 62.0, abs(lat));
    cloud = smoothstep(0.40 + 0.20 * cold, 0.86, v) * uCloudOn * (1.0 - smoothstep(68.0, 73.0, abs(lat)));
  }
  // Fields and clouds sit on the lit surface, and stay readable at night.
  vec3 lit = ground * (uShine.x + uShine.y * pow(max(ndl, 0.0), 0.55));
  lit = mix(lit, ground * (0.80 + 0.24 * max(ndl, 0.0)), photo);
  vec3 dark = ground * mix(uDusk, 0.66, photo);
  if (uNightOn > 0.0) {
    vec3 lamp = textureGrad(uNight, uv, dx, dy).rgb;
    float glow = max(0.0, max(lamp.r, lamp.g) - 0.16) * 1.35;
    glow *= mix(0.22, 1.0, smoothstep(0.03, 0.45, uAlt)); // the picture runs out of detail up close
    dark = lay(dark, uLamp, glow * uNightOn * (1.0 - 0.75 * cloud) * mix(1.0, 1.25, uPaper));
  }
  vec3 c = mix(dark, lit, day);
  c += vec3(0.16, 0.13, 0.16) * exp(-pow((ndl - 0.02) / 0.07, 2.0)) * 0.10 * (1.0 - uPaper);
  c = mix(c, uCloudInk * mix(0.13 + 0.62 * day * (0.35 + 0.65 * max(ndl, 0.0)), mix(min(1.0, uDusk + 0.1), 1.0, day), uPaper), cloud * mix(mix(0.5, 0.62, day), 0.8, uPaper));
  if (uFieldOn > 0.0) {
    vec4 f = texture2D(uField, vec2(uv.x, 1.0 - uv.y));
    c = mix(c, f.rgb * mix(0.62 + 0.38 * day, 0.88 + 0.12 * day, uPaper), f.a * uFieldOn);
  }
  if (uAuroraOn > 0.0) {
    float a = texture2D(uAurora, vec2(fract(uv.x + 0.5), 1.0 - uv.y)).r * 2.55; // chance, 0 to 1
    float far = mix(0.25, 1.0, smoothstep(0.1, 1.2, uAlt)); // up close it would paint over the map
    c = lay(c, uAuroraInk, smoothstep(0.02, 0.55, a) * uAuroraOn * mix(0.75, 0.16, day) * far);
  }
  if (uShadeOn > 0.0) {
    vec4 s = shading(uv);
    c = c * (1.0 - s.a * uShadeOn) + s.rgb * mix(0.70 + 0.30 * day, 0.88 + 0.12 * day, uPaper) * uShadeOn;
  }
  float on = inside(uv, uPick);
  c = mix(c, mix(c * 1.14 + uGlow * 0.075, mix(c, uGlow, 0.13), uPaper), on * uPicked * smoothstep(0.03, 0.22, uAlt));
  c = mix(c, mix(c * 0.62, mix(c, uVoid, 0.42), uPaper), (1.0 - on) * uPicked * step(0.5, uPick));
  if (uHover > 0.5 && abs(uHover - uPick) > 0.5) c = lay(c, uGlow, 0.06 * (1.0 + uPaper) * inside(uv, uHover));
  if (uGridOn > 0.0) {
    float g = gridline(lat, uGrid, uRatio);
    if (abs(lat) < 89.0 - uGrid * 0.5) g = max(g, gridline(lon, uGrid, uRatio));
    c = lay(c, uGridInk, g * 0.105 * (1.0 + uPaper * 1.3) * uGridOn);
    c = lay(c, uGridInk, gridline(lat, 180.0, uRatio) * 0.13 * (1.0 + uPaper) * uGridOn);
  }
  float rim = pow(1.0 - max(0.0, dot(n, -view)), 3.6);
  c = lay(c, uAir, 0.8 * rim * (0.16 + 0.72 * smoothstep(-0.25, 0.45, ndl)) * smoothstep(0.02, 0.5, uAlt));
  return c;
}
`

export const EARTH_FRAG = /* glsl */ `
precision highp float;
${common}
uniform vec3 uRight, uUp, uFwd;
uniform sampler2D uDay;
uniform float uTone; // 0 natural colour, 1 tactical
uniform vec3 uSky, uSea0, uSea1, uLand0, uLand1;
uniform float uStars, uSweep;
${surface}
varying vec2 vNdc;

float hash(vec3 p) { p = fract(p * vec3(443.897, 441.423, 437.195)); p += dot(p, p.yzx + 19.19); return fract((p.x + p.y) * p.z); }

void main() {
  vec3 ray = normalize(uFwd + uRight * vNdc.x + uUp * vNdc.y);
  float b = dot(uEye, ray);
  float gap2 = dot(uEye, uEye) - b * b;          // squared distance of the ray from the centre
  float gap = sqrt(max(gap2, 0.0));
  float px = fwidth(gap);
  float edge = clamp((1.0 - gap) / max(px, 1e-6) + 0.5, 0.0, 1.0);
  if (b > 0.0) edge = 0.0;

  // Space: near black, a few faint stars, and the thin glowing line of air.
  vec3 near = normalize(uEye - ray * b);
  float sunny = smoothstep(-0.45, 0.35, dot(near, uSun));
  vec3 sky = uSky;
  vec3 cell = floor(ray * 520.0);
  float star = step(0.99915, hash(cell)) * smoothstep(0.62, 0.1, length(fract(ray * 520.0) - 0.5));
  sky += vec3(0.75, 0.85, 1.0) * star * (0.12 + 0.55 * hash(cell + 7.0)) * uStars;
  float h = max(0.0, gap - 1.0);
  float thin = max(0.35, min(1.0, uAlt * 1.4));
  sky = lay(sky, uAir, (exp(-h * 62.0 / thin) * 0.62 + exp(-h * 13.0 / thin) * mix(0.13, 0.30, uPaper)) * mix(0.10 + 0.90 * sunny, 0.55 + 0.45 * sunny, uPaper) * step(b, 0.0));

  vec3 col = sky;
  if (edge > 0.0) {
    float t = -b - sqrt(max(1.0 - gap2, 0.0));
    vec3 n = normalize(uEye + ray * t);
    vec2 uv = vec2(atan(n.x, n.z) / (2.0 * PI) + 0.5, asin(clamp(n.y, -1.0, 1.0)) / PI + 0.5);
    vec2 dx = dFdx(uv), dy = dFdy(uv);
    dx.x -= floor(dx.x + 0.5); dy.x -= floor(dy.x + 0.5); // no seam at the date line
    vec3 g = textureGrad(uDay, uv, dx, dy).rgb;
    float lum = dot(g, vec3(0.30, 0.59, 0.11));
    float land = step(0.5, textureLod(uIds, uv, 0.0).r * 255.0);
    vec3 tact = mix(mix(uSea0, uSea1, lum), mix(uLand0, uLand1, lum), land);
    vec3 ground = mix(g * 0.98, tact, uTone);
    col = mix(sky, dress(ground, n, uv, dx, dy, ray, 1.0 - uTone), edge);
  }
  if (uSweep > 0.0) { // a beam going round once in nine seconds, with what it lit fading behind it
    vec2 q = vNdc * vec2(uRes.x / uRes.y, 1.0);
    float behind = fract(atan(q.x, q.y) / (2.0 * PI) - uAnim / 9.0);
    float beam = 1.0 - smoothstep(0.0, 0.0022, 1.0 - behind);
    col = lay(col, uGlow, uSweep * edge * (pow(behind, 9.0) * 0.17 + beam * 0.30));
  }
  gl_FragColor = vec4(col, 1.0);
}
`

// ------------------------------------------------------------- imagery tiles

export const TILE_VERT = /* glsl */ `
${common}
uniform vec4 uTile; // west, north, width, height in degrees
varying vec2 vIn;
varying vec3 vPos;
void main() {
  vIn = uv;
  vPos = place(vec2(uTile.x + uv.x * uTile.z, uTile.y - uv.y * uTile.w));
  gl_Position = projectionMatrix * viewMatrix * vec4(vPos, 1.0);
}
`
export const TILE_FRAG = /* glsl */ `
precision highp float;
${common}
${surface}
uniform sampler2D uMap;
uniform vec4 uTile;
uniform float uFade;
varying vec2 vIn;
varying vec3 vPos;
void main() {
  vec3 n = normalize(vPos);
  if (facing(n) < 0.0) discard;
  vec2 uv = vec2((uTile.x + vIn.x * uTile.z + 180.0) / 360.0, (uTile.y - vIn.y * uTile.w + 90.0) / 180.0);
  vec2 dx = dFdx(uv), dy = dFdy(uv);
  vec3 g = texture2D(uMap, vIn).rgb; // both count down from the north edge
  // Swaths not yet flown are pure black in the daily mosaic. Let the map show.
  float have = smoothstep(0.004, 0.022, g.r + g.g + g.b);
  vec3 c = dress(g * 0.98, n, uv, dx, dy, normalize(vPos - uEye), 1.0);
  gl_FragColor = vec4(c, uFade * have);
}
`

/** Measurements laid over the map. Their colours are data, so neither night nor clouds touch them. */
export const OVER_FRAG = /* glsl */ `
precision highp float;
${common}
uniform sampler2D uMap;
uniform float uFade;
uniform int uMode; // 0 as it is, 1 light on black, 2 classes with a black and a grey that mean nothing seen
varying vec2 vIn;
varying vec3 vPos;
void main() {
  float f = facing(normalize(vPos));
  if (f < 0.0) discard;
  vec4 g = texture2D(uMap, vIn);
  if (g.a < 0.02) discard;
  vec3 c = g.rgb / g.a;
  float a = g.a * 0.84, high = max(c.r, max(c.g, c.b)), low = min(c.r, min(c.g, c.b));
  if (uMode == 1) { a *= smoothstep(0.10, 0.62, high); c = mix(mix(vec3(1.0, 0.80, 0.50), vec3(1.0, 0.97, 0.90), high), vec3(0.72, 0.36, 0.0), uPaper); }
  if (uMode == 2) a *= high < 0.06 ? 0.0 : high - low < 0.06 ? 0.16 : c.b > 0.8 ? 0.22 : 1.0; // rivers and seas stay in the background
  gl_FragColor = vec4(c, a * uFade * smoothstep(0.0, 0.06, f));
}
`

// --------------------------------------------------------------------- lines

/** Coasts and borders: longitude and latitude straight from the file. */
export const LINE_VERT = /* glsl */ `
${common}
uniform float uFull; // degrees at the largest stored value
attribute vec2 aLL;
varying float vA;
void main() {
  vec3 p = place(aLL * uFull);
  vA = smoothstep(0.0, 0.10, facing(p));
  gl_Position = projectionMatrix * viewMatrix * vec4(p * 1.0002, 1.0);
}
`
export const LINE_FRAG = /* glsl */ `
precision highp float;
uniform vec3 uColor;
uniform float uAlpha;
varying float vA;
void main() { if (vA <= 0.0) discard; gl_FragColor = vec4(uColor, uAlpha * vA); }
`

/** Ribbons of constant screen width: tracks, circles, orbits and links. */
export const RIBBON_VERT = /* glsl */ `
${common}
attribute vec3 aNext;
attribute vec4 aInfo; // side, distance along, width px, style
attribute vec4 aTint;
varying vec4 vTint;
varying float vAlong, vStyle, vSide, vWide;
void main() {
  vec4 a = projectionMatrix * viewMatrix * vec4(position, 1.0);
  vec4 b = projectionMatrix * viewMatrix * vec4(aNext, 1.0);
  vec2 d = (b.xy / b.w - a.xy / a.w) * uRes;
  d = length(d) > 1e-4 ? normalize(d) : vec2(1.0, 0.0);
  float w = aInfo.z * uRatio;
  a.xy += vec2(-d.y, d.x) * aInfo.x * (w * 0.5 + 1.0) / uRes * 2.0 * a.w;
  vWide = w; vSide = aInfo.x * (w * 0.5 + 1.0);
  vAlong = aInfo.y; vStyle = aInfo.w; vTint = aTint;
  if (hidden(position)) vTint.a = 0.0;
  gl_Position = a;
}
`
export const RIBBON_FRAG = /* glsl */ `
precision highp float;
varying vec4 vTint;
varying float vAlong, vStyle, vSide, vWide;
void main() {
  float a = vTint.a * clamp(vWide * 0.5 + 0.5 - abs(vSide), 0.0, 1.0);
  if (vStyle > 0.5) a *= smoothstep(0.42, 0.5, abs(fract(vAlong * vStyle) - 0.5) + 0.25);
  if (a < 0.01) discard;
  gl_FragColor = vec4(vTint.rgb, a);
}
`

// ------------------------------------------------------------------- symbols

/** Event symbols. Time and filters are applied here, so scrubbing is free. */
export const MARK_VERT = /* glsl */ `
${common}
attribute vec3 aPos;
attribute vec4 aWhen;  // start and end in hours from the time origin, level, kind (plus 32 if it lasts a while)
attribute vec4 aLook;  // size px, seed, in scope, chosen
uniform float uNow, uHours, uMinLevel, uScale, uEmbers;
uniform int uKinds;
varying vec2 vUv;
varying vec4 vLook;
varying float vA, vHalf;
void main() {
  int code = int(aWhen.w + 0.5);
  int kind = code & 31;
  float level = code > 31 && aWhen.y < uNow ? 0.0 : aWhen.z; // what is over is no longer an alert
  bool on = aWhen.x <= uNow && aWhen.y >= uNow - uHours && level >= uMinLevel && ((uKinds >> kind) & 1) == 1;
  if (uEmbers > 0.5 && kind == 6 && level < 0.5) on = false; // the embers already show it
  float f = facing(aPos);
  if ((!on && aLook.w < 0.5) || f <= 0.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
  float here = max(aLook.z, aLook.w);
  vA = smoothstep(0.0, 0.14, f) * mix(0.30, 1.0, here);
  float size = aLook.x * uScale * mix(0.8, 1.0, here);
  // Just begun: the symbol lands from above over a few animation frames.
  vec4 c = projectionMatrix * viewMatrix * vec4(aPos * 1.001, 1.0);
  c.xy += position.xy * size * uRatio / uRes * 2.0 * c.w;
  vHalf = size * uRatio * 0.5;
  vUv = (vec2(mod(float(kind), 4.0), floor(float(kind) / 4.0)) + vec2(position.x + 0.5, 0.5 - position.y)) / 4.0;
  vLook = vec4(level, aLook.y, aLook.z, aLook.w);
  gl_Position = c;
}
`
export const MARK_FRAG = /* glsl */ `
precision highp float;
uniform sampler2D uAtlas;
uniform vec3 uLevels[4], uHalo;
varying vec2 vUv;
varying vec4 vLook;
varying float vA, vHalf;
void main() {
  vec4 t = texture2D(uAtlas, vUv, -0.6);
  int l = int(vLook.x + 0.5);
  vec3 c = l == 3 ? uLevels[3] : l == 2 ? uLevels[2] : l == 1 ? uLevels[1] : uLevels[0];
  float shape = t.r, halo = max(t.g - t.r, 0.0) * 0.72;
  float a = (shape * (l == 0 ? 0.74 : 1.0) + halo) * vA;
  if (a < 0.01) discard;
  gl_FragColor = vec4(mix(uHalo, c, shape / max(shape + halo, 1e-3)), a);
}
`

/** Fire detections: tiny embers whose size follows radiated power. */
export const EMBER_VERT = /* glsl */ `
${common}
attribute vec2 aLL;
attribute float aMW, aAge;
uniform float uZoom;
varying float vA, vHot;
void main() {
  vec3 p = place(aLL.yx);
  float f = facing(p);
  if (f <= 0.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
  float mw = aMW * 0.1;
  vHot = clamp(log2(1.0 + mw) / 9.0, 0.0, 1.0);
  vA = smoothstep(0.0, 0.12, f) * mix(1.0, 0.35, clamp(aAge / 24.0, 0.0, 1.0)) * mix(0.30, 0.95, vHot);
  gl_PointSize = (1.7 + vHot * 5.0) * uRatio * uZoom;
  gl_Position = projectionMatrix * viewMatrix * vec4(p, 1.0);
}
`
export const EMBER_FRAG = /* glsl */ `
precision highp float;
uniform float uPaper;
varying float vA, vHot;
void main() {
  float d = length(gl_PointCoord - 0.5) * 2.0;
  float a = smoothstep(1.0, 0.1, d) * vA;
  vec3 glow = mix(vec3(0.95, 0.34, 0.16), vec3(1.0, 0.72, 0.42), vHot * (1.0 - d)), burn = mix(vec3(0.86, 0.30, 0.06), vec3(0.72, 0.10, 0.02), vHot);
  gl_FragColor = vec4(mix(glow, burn, uPaper) * a, a * mix(0.35, 1.0, uPaper));
}
`

/** Places that are always there: airports, buoys, tide gauges, volcanoes, launch pads. */
export const SPOT_VERT = /* glsl */ `
${common}
attribute vec2 aLL;    // longitude and latitude
attribute vec4 aInk;
attribute vec2 aForm;  // shape, size px
uniform float uZoom, uAlpha;
varying vec4 vInk;
varying float vForm, vPx;
void main() {
  vec3 p = place(aLL);
  float f = facing(p);
  if (f <= 0.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
  vInk = vec4(aInk.rgb, aInk.a * uAlpha * smoothstep(0.0, 0.12, f));
  vForm = aForm.x;
  gl_PointSize = aForm.y * uRatio * uZoom + 2.0;
  vPx = 2.0 / gl_PointSize;
  gl_Position = projectionMatrix * viewMatrix * vec4(p, 1.0);
}
`
export const SPOT_FRAG = /* glsl */ `
precision highp float;
uniform vec3 uHalo;
varying vec4 vInk;
varying float vForm, vPx;
void main() {
  vec2 p = gl_PointCoord * 2.0 - 1.0;
  int form = int(vForm + 0.5);
  float d; // distance to the outline, below 0 inside
  if (form == 1) d = max(p.y - 0.62, abs(p.x) * 0.866 - (p.y + 0.86) * 0.5);        // triangle
  else if (form == 2) d = (abs(p.x) + abs(p.y) - 0.86) * 0.707;                      // diamond
  else if (form == 3) d = max(p.y - 0.80 + abs(p.x) * 0.9, abs(p.x) - (p.y + 0.92) * 0.34); // arrow up
  else d = length(p) - 0.80;                                                         // disc
  float body = 1.0 - smoothstep(-vPx, vPx * 0.5, d);
  float line = 1.0 - smoothstep(vPx * 1.1, vPx * 2.1, abs(d + vPx * 1.1));
  bool open = form == 1 || form == 2;
  // A thin ring in the colour behind keeps discs apart where they overlap.
  float edge = open ? 0.0 : (1.0 - smoothstep(vPx * 0.5, vPx * 1.6, d)) * 0.55;
  float ink = open ? max(line, body * 0.18) : body;
  float a = max(ink, edge);
  if (a * vInk.a < 0.01) discard;
  gl_FragColor = vec4(open ? vInk.rgb : mix(uHalo, vInk.rgb, body), a * vInk.a);
}
`

/** Expanding rings that mark recent strong events, lying flat on the ground. */
export const RING_VERT = /* glsl */ `
${common}
attribute vec3 aPos;
attribute vec4 aRing; // radius in Earth radii, level, seed, 1 for a steady ring
varying vec2 vP;
varying vec4 vRing;
varying float vA;
void main() {
  vec3 east = normalize(cross(vec3(0.0, 1.0, 0.0), aPos));
  vec3 north = cross(aPos, east);
  vP = position.xy * 2.0;
  vRing = aRing;
  vec3 p = aPos + (east * position.x + north * position.y) * 2.0 * aRing.x;
  vA = smoothstep(0.0, 0.12, facing(aPos));
  gl_Position = projectionMatrix * viewMatrix * vec4(p, 1.0);
}
`
export const RING_FRAG = /* glsl */ `
precision highp float;
uniform float uAnim;
uniform vec3 uLevels[4];
varying vec2 vP;
varying vec4 vRing;
varying float vA;
void main() {
  float d = length(vP);
  float w = fwidth(d) * 1.3;
  float a = 0.0;
  for (int i = 0; i < 2; i++) {
    float r = vRing.w > 0.5 ? 0.96 : fract(uAnim * 0.16 + vRing.z + float(i) * 0.5);
    a += (1.0 - smoothstep(w * 0.4, w * 1.4, abs(d - r))) * (vRing.w > 0.5 ? 0.5 : pow(1.0 - r, 1.4));
  }
  int l = int(vRing.y + 0.5);
  vec3 c = l == 3 ? uLevels[3] : l == 2 ? uLevels[2] : l == 1 ? uLevels[1] : uLevels[0];
  a *= vA * 0.85;
  if (a < 0.01) discard;
  gl_FragColor = vec4(c, a);
}
`

/** Aircraft, carried forward along their last reported course and speed. */
const along = /* glsl */ `
attribute vec4 aFix;   // latitude, longitude, track, speed m/s
/** The place this many metres further on. */
vec3 along(float dist) {
  float la = radians(aFix.x), lo = radians(aFix.y), t = radians(aFix.z), d = dist / 6371000.0;
  float sl = sin(la) * cos(d) + cos(la) * sin(d) * cos(t);
  float nl = lo + atan(sin(t) * sin(d) * cos(la), cos(d) - sin(la) * sl);
  float c = sqrt(max(0.0, 1.0 - sl * sl));
  return vec3(c * sin(nl), sl, c * cos(nl));
}
/** Which way it points on the screen, given the place it is at and one a little ahead. */
vec2 heading(vec4 a, vec4 b) {
  vec2 d = (b.xy / b.w - a.xy / a.w) * uRes;
  return length(d) > 1e-5 ? normalize(d) : vec2(0.0, 1.0);
}
`
export const PLANE_VERT = /* glsl */ `
${common}
${along}
attribute vec2 aMore;  // seconds since the report; 1 chosen, 2 sends an alarm code
uniform float uSince, uScale;
varying vec2 vP;
varying float vA, vPick;
void main() {
  float far = min(uSince + aMore.x, 1800.0) * aFix.w;
  vec3 p = along(far), q = along(far + 4000.0);
  float f = facing(p);
  if (f <= 0.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
  vec4 a = projectionMatrix * viewMatrix * vec4(p * 1.0016, 1.0);
  vec4 b = projectionMatrix * viewMatrix * vec4(q * 1.0016, 1.0);
  vec2 d = heading(a, b);
  float s = (aMore.y > 0.5 ? max(13.0, 7.6 * uScale) : 6.4 * uScale) * uRatio;
  a.xy += (d * position.y + vec2(d.y, -d.x) * position.x) * s / uRes * 2.0 * a.w;
  vP = position.xy * 2.0; vPick = aMore.y;
  vA = smoothstep(0.0, 0.14, f);
  gl_Position = a;
}
`
export const PLANE_FRAG = /* glsl */ `
precision highp float;
uniform float uDim, uForm;
uniform vec3 uPlane, uCyan, uLevels[4];
varying vec2 vP;
varying float vA, vPick;
void main() {
  float y = vP.y, x = abs(vP.x);
  // From afar an open arrowhead pointing along the track.
  float e = (1.0 - y) * 0.5 * 0.86 - x;
  float notch = x * 0.9 - (y + 0.62);
  float arrow = min(smoothstep(-0.10, 0.10, e), smoothstep(0.12, -0.10, notch));
  // From near an aircraft seen from above: body, swept wings, tail. Above 0 is inside.
  float body = min(0.125 * sqrt(clamp((1.0 - y) / 0.34, 0.0, 1.0)) - x, y + 0.94);
  float wing = min(min(0.34 - 0.70 * x - y, y + 0.06 + 0.46 * x), 0.98 - x);
  float tail = min(min(-0.54 - 0.66 * x - y, y + 0.80 + 0.40 * x), 0.38 - x);
  float w = fwidth(vP.y) * 0.75;
  float craft = smoothstep(-w, w, max(body, max(wing, tail)));
  float a = mix(arrow, craft, uForm);
  a *= vA * (vPick > 0.5 ? 1.0 : uDim);
  if (a < 0.02) discard;
  gl_FragColor = vec4(vPick > 1.5 ? uLevels[2] : vPick > 0.5 ? uCyan : uPlane, a);
}
`

/** Ships: a hull with its bow ahead, or a dot for one that lies still. */
export const SHIP_VERT = /* glsl */ `
${common}
${along}
attribute vec4 aMore;  // seconds since the report, size px, lies still, chosen
attribute vec4 aTint;
uniform float uSince, uScale;
varying vec2 vP;
varying vec4 vInk;
varying float vStill, vPick;
void main() {
  float far = aMore.z > 0.5 ? 0.0 : min(uSince + aMore.x, 1200.0) * aFix.w;
  vec3 p = along(far), q = along(far + 1500.0);
  float f = facing(p);
  if (f <= 0.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
  vec4 a = projectionMatrix * viewMatrix * vec4(p, 1.0);
  vec4 b = projectionMatrix * viewMatrix * vec4(q, 1.0);
  vec2 d = heading(a, b);
  vP = position.xy * 2.0; vStill = aMore.z; vPick = aMore.w;
  vInk = vec4(aTint.rgb, aTint.a * smoothstep(0.0, 0.12, f));
  float s = max(aMore.y * uScale, vPick > 0.5 ? 9.0 : 2.4) * uRatio;
  a.xy += (d * position.y + vec2(d.y, -d.x) * position.x) * s / uRes * 2.0 * a.w;
  gl_Position = a;
}
`
export const SHIP_FRAG = /* glsl */ `
precision highp float;
uniform vec3 uHalo, uCyan;
varying vec2 vP;
varying vec4 vInk;
varying float vStill, vPick;
void main() {
  float y = vP.y, x = abs(vP.x), d; // distance to the outline, below 0 inside
  if (vStill > 0.5) d = length(vP) - 0.44;
  else {
    float beam = 0.36 * (1.0 - pow(clamp((y - 0.02) / 0.88, 0.0, 1.0), 1.9));
    d = max(max(x - beam, y - 0.9), -0.84 - y);
  }
  float w = max(fwidth(vP.x), fwidth(vP.y));
  float body = 1.0 - smoothstep(-w * 0.7, w * 0.7, d);
  float edge = 1.0 - smoothstep(w * 0.8, w * 2.0, d);
  float a = max(body, edge * 0.6) * (vPick > 0.5 ? 1.0 : vInk.a);
  if (a < 0.02) discard;
  gl_FragColor = vec4(mix(uHalo, vPick > 0.5 ? uCyan : vInk.rgb, body), a);
}
`

/** Satellites, moved between fixes by their own velocity. */
export const SAT_VERT = /* glsl */ `
${common}
attribute vec3 aVel;
attribute float aGroup;
uniform float uSince;
varying float vA, vG;
void main() {
  vec3 p = position + aVel * uSince;
  vG = aGroup;
  vA = hidden(p) ? 0.0 : 1.0;
  gl_PointSize = (aGroup > 1.5 ? 9.0 : 5.0) * uRatio;
  gl_Position = projectionMatrix * viewMatrix * vec4(p, 1.0);
  if (vA == 0.0) gl_Position = vec4(2.0, 2.0, 2.0, 1.0);
}
`
export const SAT_FRAG = /* glsl */ `
precision highp float;
uniform vec3 uInk, uSat;
varying float vA, vG;
void main() {
  vec2 p = abs(gl_PointCoord - 0.5) * 2.0;
  float a = vG > 1.5 ? step(p.x + p.y, 1.0) * step(0.45, p.x + p.y) : step(min(p.x, p.y), 0.22);
  if (a < 0.1) discard;
  gl_FragColor = vec4(vG > 1.5 ? uInk : uSat, vG > 1.5 ? 1.0 : 0.62);
}
`

/** Wind: each trail is a column of past positions in a small ring-buffer texture. */
export const WIND_VERT = /* glsl */ `
${common}
uniform sampler2D uTrail;
uniform float uHead, uSteps, uCount;
attribute vec2 aId; // particle, steps back in time
varying float vA;
void main() {
  float row = mod(uHead - aId.y + uSteps, uSteps);
  vec4 s = texture2D(uTrail, vec2((aId.x + 0.5) / uCount, (row + 0.5) / uSteps));
  float f = facing(s.xyz);
  vA = s.w * (1.0 - aId.y / (uSteps - 1.0)) * smoothstep(0.02, 0.25, f);
  gl_Position = projectionMatrix * viewMatrix * vec4(s.xyz * 1.0008, 1.0);
}
`
export const WIND_FRAG = /* glsl */ `
precision highp float;
varying float vA;
uniform float uWindDim;
uniform vec3 uWindInk;
void main() { if (vA < 0.01) discard; gl_FragColor = vec4(uWindInk, vA * uWindDim); }
`
