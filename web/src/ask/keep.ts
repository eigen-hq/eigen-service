// What stays on the device, and nothing else (S-53, S-90): what someone types, until it is sent or the tab
// closes, and the links to their questions, for 30 days or until they have them forgotten. No address, no
// number. Without a question there is nothing. No cookie.
const DAYS = 30, HOURS = 20; // the server keeps a file nobody sent for a day

function at<T>(where: () => Storage, name: string, value?: T | null): T | undefined {
  try {
    const x = where();
    if (value === null) x.removeItem(name);
    else if (value !== undefined) x.setItem(name, JSON.stringify(value));
    return (JSON.parse(x.getItem(name) ?? "null") as T | null) ?? undefined;
  } catch {
    return undefined; // a browser that keeps nothing, or is told not to
  }
}

/** Who shall answer: "" is whoever can first. */
export type Way = "" | "person" | "call";
/** What is typed and not sent yet: files are there by the key the server gave them. */
export type Draft = { text?: string; name?: string; email?: string; way?: Way; step?: number; files?: { name: string; key: string }[]; at?: number };
export const draft = {
  get(of: string): Draft {
    const d = at<Draft>(() => sessionStorage, "ask-draft-" + of) ?? {};
    return Date.now() - (d.at ?? 0) > HOURS * 3_600_000 ? { ...d, files: [] } : d;
  },
  put(of: string, d: Draft) {
    at(() => sessionStorage, "ask-draft-" + of, d.text || d.name || d.email || d.files?.length ? { ...d, at: Date.now() } : null);
  },
};

/** A question asked here. seen is how many answers they have read, waits that one was still to come. */
export type Own = { token: string; at: number; seen: number; waits?: boolean };
const save = (l: Own[]) => void at(() => localStorage, "ask-own", l.length ? l : null);
export const own = {
  /** The newest first. */
  all(): Own[] {
    const l = at<Own[]>(() => localStorage, "ask-own") ?? [], young = l.filter((x) => Date.now() - x.at < DAYS * 86_400_000);
    if (young.length < l.length) save(young);
    return young;
  },
  of: (token: string) => own.all().find((x) => x.token === token),
  put(token: string, seen = 0, waits = true) {
    const l = own.all();
    save(l.some((x) => x.token === token) ? l.map((x) => (x.token === token ? { ...x, seen, waits } : x)) : [{ token, seen, waits, at: Date.now() }, ...l].slice(0, 8));
  },
  /** Without a token all of them. */
  drop: (token?: string) => save(token ? own.all().filter((x) => x.token !== token) : []),
};

/** In the corner of a website the same view is there again on its next page, until the tab closes. */
export const view = {
  get: () => at<{ token: string; before: string }>(() => sessionStorage, "ask-view"),
  put: (token: string, before = "") => void at(() => sessionStorage, "ask-view", { token, before }),
};
