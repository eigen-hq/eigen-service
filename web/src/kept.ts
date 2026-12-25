// What someone typed and has not sent yet. A customer walks in, one looks something up, the page loads anew:
// it is still there when they come back. It stays in this tab, goes with it, and with what it was for. Whoever
// signs in here next does not get it.
import { here } from "@cell/app";
import { SvelteMap } from "svelte/reactivity";

const kept = new SvelteMap<string, unknown>(), mine = (key: string) => `unsent/${here.me?.person.sub ?? ""}/${key}`;
try {
  for (const k of Object.keys(sessionStorage)) if (k.startsWith("unsent/")) kept.set(k, JSON.parse(sessionStorage.getItem(k)!));
} catch {
  // A browser that keeps nothing: then it lasts as long as the page.
}
const store = (f: () => void) => {
  try {
    f();
  } catch {}
};
export const unsent = {
  get: <T>(key: string) => kept.get(mine(key)) as T | undefined,
  put: (key: string, x: unknown) => (kept.set(mine(key), x), store(() => sessionStorage.setItem(mine(key), JSON.stringify(x)))),
  drop: (key: string) => (kept.delete(mine(key)), store(() => sessionStorage.removeItem(mine(key)))),
  /** Everything one began of a kind, the newest last. */
  all: <T>(kind: string) => [...kept].flatMap(([k, x]) => (k.startsWith(mine(`${kind}/`)) ? [[k.slice(mine("").length), x as T] as const] : [])),
  /** What was typed about a request, on whichever of its cards. */
  about: (request: number) => {
    const at = mine("");
    for (const [k, x] of kept) if (k.startsWith(at) && (x as { request?: number }).request === request) return k.slice(at.length);
  },
};
