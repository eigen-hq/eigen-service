// The page's way to the app, without anyone signed in, and what it says about it.
import { Fault } from "@cell/app/api";
import { lang, t } from "@cell/app/words";

export type Notice = { id: number; text: string; ends?: string };
export type Shown = { topic: number; title: string; text: string; best?: string };
export type House = { company: string; hello: string; open: boolean; website: string; imprint?: string; privacy?: string; keep?: number; mail?: string; often?: Shown[]; notices?: Notice[] };
export type Turn = { mine: boolean; by?: string; ai?: boolean; text: string; at: string; files?: { id: number; name: string; mime: string }[] };
export type Asked = { number: number; state: "working" | "people" | "answered" | "done"; turns: Turn[]; mail?: string; lost?: boolean; happy: number; company: string; usually?: number; byMail?: boolean };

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

/** How long it usually takes, as one says it: rounded, never to the minute. */
export function about(m: number): string {
  if (m < 50) return t(`etwa ${Math.max(10, Math.ceil(m / 10) * 10)} Minuten`, `about ${Math.max(10, Math.ceil(m / 10) * 10)} minutes`);
  if (m < 90) return t("etwa eine Stunde", "about an hour");
  const h = Math.round(m / 60);
  if (h < 22) return t(`etwa ${h} Stunden`, `about ${h} hours`);
  const d = Math.max(1, Math.round(m / 1440));
  return d === 1 ? t("etwa einen Tag", "about a day") : t(`etwa ${d} Tage`, `about ${d} days`);
}

/** A web address in a text opens; everything else stays plain text: the odd parts are addresses. */
export const parts = (s: string) => s.split(/(https?:\/\/[^\s<>"]+[^\s<>".,;:!?)])/g);

/** The page sits in a corner of the company's website (ask.js). */
export const inside = new URLSearchParams(location.search).has("in") && parent !== window;
export const shut = () => parent.postMessage({ ask: "close" }, "*");

// In that corner the conversation is there again on the website's next page, until the tab closes.
// Nothing else is kept, and on the page itself nothing at all: the address says which one it is.
export function kept(token?: string): string {
  if (!inside) return "";
  try {
    if (token !== undefined) sessionStorage.setItem("ask", token);
    return sessionStorage.getItem("ask") ?? "";
  } catch {
    return token ?? "";
  }
}
