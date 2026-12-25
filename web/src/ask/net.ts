// The page's way to the app, without anyone signed in, and what it says about it.
import { Fault } from "@cell/app/api";
import { asks, day, t, told } from "./words.ts";

/** lang is what a text is written in: the page's language, or the company's where nobody translated it yet. */
export type Notice = { id: number; text: string; lang: string; /** It cannot wait below the question. */ today?: boolean };
export type Shown = { topic: number; title: string; text: string; lang?: string; best?: string; /** What one can take along. */ files?: { id: number; name: string; mime: string }[] };
export type House = { company: string; hello: string; open: boolean; website: string; imprint?: string; privacy?: string; keep?: number; mail?: string; phone?: string; logo?: string; pale?: boolean; /** The language of the company's own files. */ speaks?: string; often?: Shown[]; notices?: Notice[]; /** What hello is written in. */ lang?: string; /** Nobody is there today, and the day somebody is again. */ closed?: boolean; opens?: string; /** By when a person who is asked now mostly answers. */ usually?: string };
export type Turn = { mine: boolean; by?: string; ai?: boolean; /** Said on the phone. */ call?: boolean; /** It stands in our mail and not here. */ mailed?: boolean; text: string; at: string; files?: { id: number; name: string; mime: string }[] };
export type Asked = { number: number; state: "working" | "people" | "answered" | "done"; turns: Turn[]; mail?: string; /** Nothing went there yet. */ unsent?: boolean; phone?: string; /** When we rang, and nobody picked up. */ missed?: string; /** When we try once more, about. */ again?: string; /** Who took it. */ who?: string; /** Nobody smiles at that. */ grave?: "unsafe" | "sorry"; /** The number for an emergency. */ sos?: string; /** Our mail asks them to answer it once. */ reply?: boolean; lost?: boolean; happy: number; company: string; /** By when, such as "by this afternoon". */ usually?: string; late?: boolean; closed?: boolean; opens?: string; byMail?: boolean; /** It goes on by mail alone. */ shut?: boolean };

/** How many answers there are, one by mail alone counted with the rest. */
export const answers = (a: Asked) => a.turns.filter((x) => !x.mine).length + (a.shut && !waits(a) ? 1 : 0);
/** Something is still to come. */
export const waits = (a: Asked) => a.state === "working" || a.state === "people";

/** Nobody is there today: that, and from when on somebody is, unless by when is said beside it. */
export const closed = (x: { closed?: boolean; opens?: string; usually?: string }) => (!x.closed ? "" : x.opens && !x.usually ? t(`Heute ist zu, ab ${day(x.opens)} ist wieder jemand da.`, `We are closed today, somebody is here again from ${day(x.opens)} on.`) : t("Heute ist zu.", "We are closed today."));
/** What stands before the number they can call. */
export const ring = (x: { closed?: boolean; opens?: string }) => (!x.closed ? t("Selbst anrufen", "Call us") : x.opens ? t(`Selbst anrufen, ab ${day(x.opens)}`, `Call us, from ${day(x.opens)} on`) : t("Selbst anrufen, heute ist zu", "Call us, closed today"));

type Said = { error: string; code?: string; detail?: string; next?: string; raw?: string };
/** What the server says did not work, in the language of the page. */
export const fromServer = (f: Said, status: number) => new Fault({ ...f, error: told(f.error), detail: told(f.detail ?? ""), next: told(f.next ?? "") }, status);
/** Whatever else goes wrong is ours, and nothing they can do about. */
export const asFault = (e: unknown): Fault => (e instanceof Fault ? e : new Fault({ error: t("Das hat gerade nicht geklappt.", "That did not work just now."), code: "page", next: t("Bitte gleich noch einmal versuchen.", "Please try again in a moment.") }));

/** What is asked back about an address before something goes there. */
export type Doubt = { meant?: string; dead?: boolean; never?: boolean };

async function send<O>(path: string, init: RequestInit): Promise<O> {
  let res: Response;
  try {
    res = await fetch("/ask/api/" + path, { ...init, headers: { "Accept-Language": asks, ...init.headers } });
  } catch {
    throw new Fault({ error: t("Das Internet ist gerade weg.", "The internet is gone right now."), code: "away", next: t("Der Text bleibt stehen. Bitte gleich noch einmal versuchen.", "Your text stays. Please try again in a moment.") });
  }
  const out = await res.json().catch(() => ({ error: t("Das hat gerade nicht geklappt.", "That did not work just now."), next: t("Bitte gleich noch einmal versuchen.", "Please try again in a moment.") }));
  if (!res.ok) throw fromServer(out, res.status);
  return out as O;
}
export const get = <O>(path: string, body?: object): Promise<O> => send<O>(path, body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {});

// Sent once more because no answer came back, it has the same key: the server knows then that it is the
// same. what tells one from another; a photo added since does not make it another.
let last = { what: "", key: "" };
export function once<T extends object>(body: T, what = JSON.stringify(body)): T & { key: string } {
  if (what !== last.what) last = { what, key: [...crypto.getRandomValues(new Uint8Array(16))].map((x) => x.toString(16).padStart(2, "0")).join("") };
  return { ...body, key: last.key };
}
/** It arrived: the same words once more are meant as such. */
export const arrived = () => void (last = { what: "", key: "" });

/** What someone sent goes off by itself once the way is there again: so they are told that, and not to press once more. */
export const patient = (e: unknown): never => {
  if (e instanceof Fault && e.code === "away") throw new Fault({ error: t("Das Internet ist gerade weg.", "The internet is gone right now."), code: "away", next: t("Sobald es wieder da ist, geht die Nachricht von selbst raus. Die Seite muss nur so lange offen bleiben.", "As soon as it is back, your message leaves by itself. This page only has to stay open until then.") });
  // Many ask from the same place, such as a phone network: no fault of theirs, and over in a minute.
  if (e instanceof Fault && e.code === "slow-down") throw new Fault({ error: t("Gerade ist hier viel los.", "It is busy here right now."), code: "away", next: t("In spätestens einer Minute geht die Nachricht von selbst raus. Die Seite muss nur so lange offen bleiben.", "Your message leaves by itself within a minute. This page only has to stay open until then.") });
  throw e;
};

/** What they typed as the way to them, by question: whether it is right shows only in full. It lives in this open
 * page and nowhere else; after a reload a part of it stands there. */
export const typed: Record<string, string> = {};

const LINK = /https?:\/\/[^\s<>"]+|(?:www\.|(?:[a-z0-9-]+\.)+[a-z]{2,12}\/)[^\s<>"]*|[\w.+-]+@[\w-]+(?:\.[\w-]+)+|(?:\+\d|0\d\d)[\d ()/-]{3,}\d/gi;
/** What can be pressed in a text: a web address, a mail address, a phone number. Everything else stays plain text, and
 * a price keeps its currency in the same line. */
export function parts(s: string): { text: string; to?: string }[] {
  const out: { text: string; to?: string }[] = [], firm = (x: string) => ({ text: x.replace(/(\d) (?=€|%|EUR\b|Uhr\b|k?g\b|[kcm]?m\b)/g, "$1\u00a0") });
  let from = 0;
  for (const m of s.matchAll(LINK)) {
    const x = m[0].replace(m[0].includes("(") ? /[.,;:!?»“"'…]+$/ : /[.,;:!?»“"'…)]+$/, ""), before = s.slice(Math.max(0, m.index - 2), m.index), n = x.replace(/\D/g, "").length;
    if (/[\p{L}\d@./-]$/u.test(before)) continue; // in the middle of something longer
    const to = /^https?:/i.test(x) ? x : /^[+0][\d ()/-]+$/.test(x) ? (n > 6 && n < 16 && !/\d $/.test(before) ? "tel:" + x.replace(/[^\d+]/g, "") : "") : /^[^/]+@/.test(x) ? "mailto:" + x : "https://" + x;
    if (!to) continue;
    out.push(firm(s.slice(from, m.index)), { text: x, to });
    from = m.index + x.length;
  }
  return [...out, firm(s.slice(from))];
}

/** What waits for the connection is tried the moment it is back, and every few seconds while it says it is
 * there; never in the middle of a sentence someone is still writing. */
export function whenBack(go: (/** It just came back. */ sure: boolean) => void) {
  let typed = 0;
  const writes = (e: Event) => (e.target as HTMLInputElement).type !== "file" && (typed = Date.now()), quiet = () => Date.now() - typed > 2500;
  const now = () => quiet() && go(true), i = setInterval(() => navigator.onLine && quiet() && go(false), 4000);
  addEventListener("online", now);
  addEventListener("input", writes);
  return () => (clearInterval(i), removeEventListener("online", now), removeEventListener("input", writes));
}

/** The page sits in a corner of the company's website (ask.js). */
export const inside = new URLSearchParams(location.search).has("in") && parent !== window;
/** What the corner has to know. It never hears what was asked, nor the link to it: any website can show this page. */
export const say = (x: { ask: "close" } | { ask: "deep"; on: boolean } | { ask: "state"; waits: boolean; news: boolean }) => inside && parent.postMessage(x, "*");
export const shut = () => say({ ask: "close" });
