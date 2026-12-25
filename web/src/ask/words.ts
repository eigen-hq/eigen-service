// The page's words in nine languages (S-103). German and English stand side by side where they are said, as everywhere.
// Each of the others has a table of its own, by the English words, and only who reads it loads it. A sentence that is
// missing there does not build: t takes only what the first table has, and every other one has the same.
import * as two from "@cell/app/words";
import type first from "./tongues/fr.ts";

type Fill<S extends string> = S extends `${infer A}{}${infer B}` ? `${A}${string}${Fill<B>}` : S;
export type Tongue = Record<keyof typeof first, string>;

const more: Record<string, () => Promise<{ default: Tongue }>> = {
  es: () => import("./tongues/es.ts"),
  fr: () => import("./tongues/fr.ts"),
  it: () => import("./tongues/it.ts"),
  nl: () => import("./tongues/nl.ts"),
  pl: () => import("./tongues/pl.ts"),
  pt: () => import("./tongues/pt.ts"),
  tr: () => import("./tongues/tr.ts"),
};

/** What the page is read in. */
export let lang: string = two.lang;
/** What the server is asked in: it knows two, and by when an answer comes in all. */
export let asks: string = lang;
let table: Record<string, string> | undefined, shapes: [RegExp, string][] = [], locale = "";

/** A link says it, or whoever uses the app chose one of its two; else the first language of this browser that we know. */
function wanted(): string {
  const said = new URLSearchParams(location.search).get("lang")?.slice(0, 2) ?? "";
  if (said) return more[said] ? said : "";
  try {
    if (localStorage.getItem("app.lang") ?? localStorage.getItem("app.home")) return "";
  } catch {
    // Nothing stored: the browser's language.
  }
  const l = (navigator.languages ?? [navigator.language]).find((x) => /^(de|en)\b/i.test(x) || more[x.slice(0, 2).toLowerCase()]) ?? "";
  return more[l.slice(0, 2).toLowerCase()] ? l : "";
}

/** Before the page is drawn. Where the table does not come, it is English. */
export async function learn() {
  const l = wanted();
  if (!l) return;
  try {
    table = (await more[l.slice(0, 2).toLowerCase()]!()).default;
  } catch {
    return;
  }
  // The longest first: "{} from {}" would take what another one says better.
  shapes = Object.entries(table).filter(([en]) => en.includes("{}")).sort((a, b) => b[0].length - a[0].length)
    .map(([en, to]) => [new RegExp("^" + en.split("{}").map((x) => x.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("([\\s\\S]*?)") + "$"), to]);
  locale = l;
  lang = l.slice(0, 2).toLowerCase();
  asks = lang + ", en";
  document.documentElement.lang = lang;
}

/** Our English words in the language the page is read in. What is not ours stays as it is. */
export function told(en: string): string {
  if (!table || !en) return en;
  if (table[en]) return table[en];
  for (const [re, to] of shapes) {
    const m = re.exec(en);
    let n = 0;
    if (m) return to.replace(/\{(\d?)\}/g, (_, i: string) => m[i ? +i : ++n] ?? "").replace(/(?<!\.)\.\.(?!\.)/g, ".");
  }
  return en;
}
export const t = (de: string, en: Fill<keyof Tongue>): string => (table ? told(en) : two.t(de, en));

const fmt = (o: Intl.DateTimeFormatOptions, iso: string) => new Intl.DateTimeFormat(locale, o).format(new Date(iso.length === 10 ? iso + "T12:00:00" : iso));
export const daysTo = two.daysTo;
export const time = (iso: string) => (table ? fmt({ hour: "2-digit", minute: "2-digit" }, iso) : two.time(iso));
export const num = (n: number) => (table ? new Intl.NumberFormat(locale).format(n) : two.num(n));
/** An hour one says as about: 8 rather than 08:00. */
export const about = (iso: string) => (table ? time(iso) : time(iso).replace(/^0|:00$/g, ""));
/** A day as people say it: today, tomorrow, Friday, 3 March. */
export function day(iso: string): string {
  if (!table || !iso) return two.day(iso);
  const n = daysTo(iso);
  if (Math.abs(n) < 2) return new Intl.RelativeTimeFormat(locale, { numeric: "auto" }).format(n, "day");
  return n > 1 && n < 7 ? fmt({ weekday: "long" }, iso) : fmt({ day: "numeric", month: "long", ...(iso.slice(0, 4) === String(new Date().getFullYear()) ? {} : { year: "numeric" }) }, iso);
}
/** The same inside a sentence. */
export const onDay = (iso: string) => (!table ? two.onDay(iso) : Math.abs(daysTo(iso)) < 2 ? day(iso) : told(`on ${day(iso)}`));
