// A page in the color of the company: its buttons, what stands on them, the light behind the headline. The
// theme of @cell/ui does the rest, so whatever color it is, words stay readable in both tones.
import { contrast, derive, type L3 } from "@cell/ui/derive";
import { clean } from "@cell/ui/knobs";

/** #rrggbb as lightness, colorfulness and hue (OKLCH). */
function lch(hex: string): L3 {
  const n = parseInt(hex.slice(1), 16);
  const [r, g, b] = [n >> 16, (n >> 8) & 255, n & 255].map((x) => ((x /= 255) <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4)) as L3;
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b), m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b), s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s, B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, Math.hypot(A, B), ((Math.atan2(B, A) * 180) / Math.PI + 360) % 360];
}

const white: L3 = [1, 0, 0], ink: L3 = [0.17, 0, 0];

export function wear(color: string | undefined, dark: boolean) {
  const is = /^#[0-9a-f]{6}$/.test(color ?? "") ? lch(color!) : undefined;
  const look = derive(clean(is && is[1] > 0.02 ? { aH: is[2], aC: is[1], aL: is[0], gSrc: "acc" } : null), dark);
  if (!is) return look;
  // A button has to stand out from the page: navy on black, or cream on white, moves as far as it takes.
  const page: L3 = dark ? [0.16, 0, 0] : white, needs = dark ? 3 : 1.4, by = dark ? 0.01 : -0.01;
  let [L, C, H] = is;
  while (L > 0 && L < 1 && contrast([L, C, H], page) < needs) L += by;
  look.vars["--primary"] = L === is[0] ? color! : `oklch(${L.toFixed(3)} ${C.toFixed(3)} ${H.toFixed(1)})`;
  look.vars["--on-primary"] = contrast([L, C, H], white) >= 4.5 ? "#fff" : contrast([L, C, H], ink) >= 4.5 ? "#101012" : "#000";
  return look;
}
