// What stays on the device, and nothing else (S-53): what someone types, until it is sent or the tab
// closes, and the link to their last question, for 30 days or until they are done with it. Without a question
// there is nothing. No cookie.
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

/** What is typed and not sent yet: files are there by the key the server gave them. */
export type Draft = { text?: string; name?: string; email?: string; human?: boolean; step?: number; files?: { name: string; key: string }[]; at?: number };
export const draft = {
  get(of: string): Draft {
    const d = at<Draft>(() => sessionStorage, "ask-draft-" + of) ?? {};
    return Date.now() - (d.at ?? 0) > HOURS * 3_600_000 ? { ...d, files: [] } : d;
  },
  put(of: string, d: Draft) {
    at(() => sessionStorage, "ask-draft-" + of, d.text || d.name || d.email || d.files?.length ? { ...d, at: Date.now() } : null);
  },
};

/** The last question asked here. seen is how many answers they have read, waits that one was still to come. */
export type Last = { token: string; at: number; seen: number; waits?: boolean };
export const last = {
  get(): Last | undefined {
    const x = at<Last>(() => localStorage, "ask-last");
    if (x && Date.now() - x.at > DAYS * 86_400_000) return last.drop();
    return x?.token ? x : undefined;
  },
  put(token: string, seen = 0, waits = true) {
    const was = last.get();
    at(() => localStorage, "ask-last", { token, seen, waits, at: was?.token === token ? was.at : Date.now() });
  },
  /** Without a token whatever is there. */
  drop(token?: string): undefined {
    if (!token || at<Last>(() => localStorage, "ask-last")?.token === token) at(() => localStorage, "ask-last", null);
  },
};

/** In the corner of a website the same view is there again on its next page, until the tab closes. */
export const view = {
  get: () => at<{ token: string; before: string }>(() => sessionStorage, "ask-view"),
  put: (token: string, before = "") => void at(() => sessionStorage, "ask-view", { token, before }),
};
