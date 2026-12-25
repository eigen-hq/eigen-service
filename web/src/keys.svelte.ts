// What the keyboard does wherever one is on a page. Single letters work only while nobody types, and can be
// switched off: whoever speaks to the computer would press them by talking (WCAG 2.1.4).
import { tick } from "svelte";
import { takeBack } from "./back.ts";

const stored = "service.keys";
let on = $state(localStorage.getItem(stored) !== "off"), shown = $state(false);
export const keys = {
  get on() {
    return on;
  },
  set on(x: boolean) {
    on = x;
    localStorage.setItem(stored, x ? "on" : "off");
  },
  /** The sheet that says what each does. */
  get shown() {
    return shown;
  },
  set shown(x: boolean) {
    shown = x;
  },
};

export const mac = /Mac|iPhone|iPad/.test(navigator.platform);
export const typing = (x: EventTarget | null) => x instanceof HTMLElement && (x.isContentEditable || x.matches("textarea, select, input:not([type=checkbox], [type=radio], [type=button], [type=file])"));
/** Something lies over the page and has the keyboard. */
export const covered = () => !!document.querySelector('[aria-modal="true"], [role="menu"]');

let last = ""; // the row one went on from
/** To the next row of the page's list (data-walk): a list of cards shows it, any other puts the keyboard there. */
function walk(by: 1 | -1) {
  const list = document.querySelector<HTMLElement>("main [data-walk]"), rows = [...(list?.querySelectorAll<HTMLElement>("[data-row]") ?? [])];
  if (!list || !rows.length) return false;
  const inside = list.contains(document.activeElement), cards = list.dataset.walk === "cards";
  const from = rows.findIndex((r) => (cards ? r.ariaCurrent === "true" : inside ? r === document.activeElement : r.getAttribute("href") === last));
  const to = rows[from < 0 ? 0 : from + by];
  if (!to) return true;
  if (cards) to.click();
  if (!cards || inside) to.focus({ preventScroll: true });
  else void tick().then(() => document.querySelector<HTMLElement>("main article")?.focus({ preventScroll: true }));
  if (!cards || inside) to.scrollIntoView({ block: "nearest" });
  return true;
}
/** Remembers the row one leaves by, so J goes on from there on the way back. */
export const left = (e: Event) => (last = (e.target as Element).closest?.("[data-row]")?.getAttribute("href") ?? last);

export function press(e: KeyboardEvent) {
  if (e.defaultPrevented || e.altKey || typing(e.target) || covered()) return;
  const k = e.key.length === 1 ? e.key.toLowerCase() : e.key, at = e.target as Element;
  if (e.metaKey || e.ctrlKey) {
    if (k === "z" && !e.shiftKey && !e.repeat) (e.preventDefault(), takeBack());
    return;
  }
  const by = k === "j" ? 1 : k === "k" ? -1 : at.closest?.("[data-walk]") ? { ArrowDown: 1 as const, ArrowUp: -1 as const }[k] : undefined;
  if (by && (on || k.length > 1)) walk(by) && e.preventDefault();
  else if (k === "?" && on) (e.preventDefault(), (shown = true));
}
