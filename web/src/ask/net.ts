// The page's way to the app, without anyone signed in, and what it says about it.
import { Fault } from "@cell/app/api";
import { lang, t } from "@cell/app/words";

/** lang is what a text is written in: the page's language, or the company's where nobody translated it yet. */
export type Notice = { id: number; text: string; lang: string; /** It cannot wait below the question. */ today?: boolean };
export type Shown = { topic: number; title: string; text: string; lang?: string; best?: string; /** What one can take along. */ files?: { id: number; name: string; mime: string }[] };
export type House = { company: string; hello: string; open: boolean; website: string; imprint?: string; privacy?: string; keep?: number; mail?: string; phone?: string; logo?: string; pale?: boolean; often?: Shown[]; notices?: Notice[]; /** What hello is written in. */ lang?: string };
export type Turn = { mine: boolean; by?: string; ai?: boolean; text: string; at: string; files?: { id: number; name: string; mime: string }[] };
export type Asked = { number: number; state: "working" | "people" | "answered" | "done"; turns: Turn[]; mail?: string; /** Nothing went there yet. */ unsent?: boolean; phone?: string; /** We called. */ rang?: boolean; lost?: boolean; happy: number; company: string; /** By when, such as "by this afternoon". */ usually?: string; late?: boolean; byMail?: boolean; /** It goes on by mail alone. */ shut?: boolean };

/** How many answers there are, one by phone or by mail alone counted with the rest. */
export const answers = (a: Asked) => a.turns.filter((x) => !x.mine).length + (a.rang || (a.shut && a.state !== "working" && a.state !== "people") ? 1 : 0);
/** Something is still to come. */
export const waits = (a: Asked) => a.state === "working" || a.state === "people";

/** What is asked back about an address before something goes there. */
export type Doubt = { meant?: string; dead?: boolean; never?: boolean };

async function send<O>(path: string, init: RequestInit): Promise<O> {
  let res: Response;
  try {
    res = await fetch("/ask/api/" + path, { ...init, headers: { "Accept-Language": lang, ...init.headers } });
  } catch {
    throw new Fault({ error: t("Das Internet ist gerade weg.", "The internet is gone right now."), code: "away", next: t("Der Text bleibt stehen. Bitte gleich noch einmal versuchen.", "Your text stays. Please try again in a moment.") });
  }
  const out = await res.json().catch(() => ({ error: t("Das hat gerade nicht geklappt.", "That did not work just now."), next: t("Bitte gleich noch einmal versuchen.", "Please try again in a moment.") }));
  if (!res.ok) throw new Fault(out, res.status);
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

/** A web address in a text opens; everything else stays plain text: the odd parts are addresses. */
export const parts = (s: string) => s.split(/(https?:\/\/[^\s<>"]+[^\s<>".,;:!?)])/g);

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
