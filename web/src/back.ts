// The last step one took here and its way back: the line of news offers it for a moment, Ctrl+Z for as long
// as the page is open.
import { go, news, t, tell, undo, wrong } from "@cell/app";
import { hold } from "../../kit/web/src/say.svelte.ts"; // the kit keeps it to itself
import type { Decision } from "./api.ts";

let way: { line: number; back: () => unknown } | undefined, seen = 0;

/** Says what left, with a way back of its own: a mail is recalled, not undone. */
export function recallable(text: string, back: () => Promise<unknown>, leaves = "", label = t("Zurückholen", "Recall")) {
  const run = () => void ((way = undefined), back().catch(wrong)), s = leaves ? Math.round((Date.parse(leaves) - Date.now()) / 1000) : 0;
  const line = tell(s > 5 && s < 90 ? t(`${text} Noch ${s} Sekunden.`, `${text} ${s} seconds left.`) : text, { button: { label, press: run } });
  if (s > 5 && s < 90) hold(line, s * 1000 - 1500); // the line is there for as long as it can come back
  way = { line, back: run };
}
/** Hears every line of news: what it can undo is the last step from then on, and what it cannot leaves none. */
export function noted() {
  const l = news.lines.at(-1);
  if (!l || l.id <= seen) return;
  seen = l.id;
  if (l.act) way = { line: l.id, back: () => undo(l.act!) };
  else if (!l.button && !l.fault) way = undefined;
}
/** Says what somebody else did: one's own last step can still be taken back. */
export const heard = (text: string) => void (seen = tell(text));
export function takeBack() {
  const w = way;
  way = undefined;
  if (!w) return void tell(t("Hier ist nichts zurückzunehmen. Was früher war, steht im Verlauf.", "There is nothing to take back here. What came before stands in the log."), { button: { label: t("Zum Verlauf", "To the log"), press: () => void go("/settings/log") } });
  news.lines = news.lines.filter((l) => l.id !== w.line);
  w.back();
}

// What one takes back, one wants to see again.
let wants: { fits: (d: Decision) => boolean; until: number } | undefined;
export const want = (fits: (d: Decision) => boolean) => void (wants = { fits, until: Date.now() + 8000 });
export const wanted = (l: Decision[]) => {
  const d = wants && Date.now() < wants.until ? l.find(wants.fits) : undefined;
  if (d) wants = undefined;
  return d;
};
