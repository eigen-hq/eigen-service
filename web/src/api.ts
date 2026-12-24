import { ops, t } from "@cell/app";
import type { paths } from "./ops.d.ts";

export const api = ops<paths>();
type Out<K extends keyof typeof api> = Awaited<ReturnType<(typeof api)[K]>>;
export type Today = Out<"getToday">;
export type Decision = Today["decisions"][number];
export type Request = Out<"findRequests">["requests"][number];
export type Whole = Out<"getRequest">;
export type Message = Whole["messages"][number];
export type Checked = NonNullable<Decision["check"]>;
export type Fact = Checked["facts"][number];
export type Topic = Out<"listTopics">["topics"][number];
export type Boxes = Out<"listBoxes">;

/** Everything a request's page or a decision depends on. */
export const live = ["request", "message", "proposal", "topic", "customer", "box", "lesson"];

/** How long someone waits: 26 Min., 5 Std., 2 Tage. */
export function since(iso: string, now = Date.now()): string {
  const m = Math.max(1, Math.round((now - new Date(iso).getTime()) / 60000));
  if (m < 60) return t(`${m} Min.`, `${m} min`);
  const h = Math.round(m / 60);
  if (h < 36) return t(`${h} Std.`, `${h} h`);
  const d = Math.round(h / 24);
  return t(`${d} Tage`, `${d} days`);
}
export const minutes = (m: number) => (m < 60 ? t(`${Math.max(1, m)} Minuten`, `${Math.max(1, m)} minutes`) : m < 48 * 60 ? t(`${Math.round(m / 60)} Stunden`, `${Math.round(m / 60)} hours`) : t(`${Math.round(m / 1440)} Tage`, `${Math.round(m / 1440)} days`));
/** One or many: n(3, "Mensch wartet", "Menschen warten"). */
export const many = (n: number, one: string, more: string) => (n === 1 ? one : more);
