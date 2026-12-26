import { day, first as word, lang, onDay, ops, t, time } from "@cell/app";
import type { IconName } from "@cell/ui/icons";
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
export type OldPrices = Out<"oldPrices">;
export type Boxes = Out<"listBoxes">;
export type Notice = Out<"listNotices">["notices"][number];
export type Tried = Out<"tryQuestion">;
export type Source = Out<"listSources">["sources"][number];

/** Everything a request's page or a decision depends on. */
export const live = ["request", "message", "proposal", "topic", "customer", "box", "lesson"];

/** What we call them in a sentence: Lena, but Herr Wolters. */
export const first = (name: string) => (/^(herrn?|frau|familie|firma|mrs?|ms|dr|prof)\b/i.test(name.trim()) ? name.trim() : word(name));

/** The same where something is done to them: "ruf Herrn Wolters an". */
export const them = (name: string) => first(name).replace(/^Herr\b/, "Herrn");

/** A language as people call it, and where a text comes from: "Englisch", "Aus dem Englischen". */
export const tongue = (code: string) => new Intl.DisplayNames([lang], { type: "language" }).of(code) ?? code;
export const fromTongue = (code: string) => (tongue(code).endsWith("isch") ? t(`Aus dem ${tongue(code)}en`, "") : t(`Aus ${tongue(code)}`, "")) || `From ${tongue(code)}`;

/** What came of reading something, in a few words. */
export const cameOf = (x: Source) =>
  x.state === "reading"
    ? t("ich lese noch", "still reading")
    : x.state === "failed"
      ? t("nicht zu Ende gelesen", "not read to the end")
      : [x.fresh.length && t(many(x.fresh.length, "ein Thema", `${x.fresh.length} Themen`), many(x.fresh.length, "one topic", `${x.fresh.length} topics`)), x.asks.length && t(many(x.asks.length, "eine Änderung", `${x.asks.length} Änderungen`), many(x.asks.length, "one change", `${x.asks.length} changes`))].filter(Boolean).join(t(" und ", " and ")) || t("nichts Neues", "nothing new");

const waited = (iso: string, now: number) => Math.max(1, Math.round((now - new Date(iso).getTime()) / 60000));
/** How long someone waits: 26 Min., 5 Std., 2 Tage. */
export function since(iso: string, now = Date.now()): string {
  const m = waited(iso, now), h = Math.round(m / 60), d = Math.round(h / 24);
  return m < 60 ? t(`${m} Min.`, `${m} min`) : h < 36 ? t(`${h} Std.`, `${h} h`) : t(`${d} Tage`, `${d} days`);
}
/** The same in a sentence, after "seit" and "nach": einer Minute, 5 Stunden, 2 Tagen. */
export function span(m: number): string {
  const h = Math.round(m / 60), d = Math.round(h / 24);
  if (m < 60) return m <= 1 ? t("einer Minute", "a minute") : t(`${m} Minuten`, `${m} minutes`);
  return h === 1 ? t("einer Stunde", "an hour") : h < 36 ? t(`${h} Stunden`, `${h} hours`) : t(`${d} Tagen`, `${d} days`);
}
export const spanOf = (iso: string, now = Date.now()) => span(waited(iso, now));
/** When something put off is back: "Kommt morgen um 7 wieder". */
export const backAt = (iso: string) => {
  const at = time(iso).replace(/^0?(\d+):00$/, "$1");
  return t(`Kommt ${onDay(iso)} um ${at} wieder`, `Comes back ${onDay(iso)} at ${at}`);
};
/** One or many: n(3, "Mensch wartet", "Menschen warten"). */
export const many = (n: number, one: string, more: string) => (n === 1 ? one : more);

/** Prices that change on a day to come: what I say until then, and from then on. */
export const turning = (x?: { turns?: { from: string; old?: string; new: string }[] }) => {
  const l = x?.turns ?? [];
  if (l.length > 2) return t(`${l.length} Preise ändern sich ${onDay(l[0]!.from)} oder später. Bis dahin sage ich die alten.`, `${l.length} prices change ${onDay(l[0]!.from)} or later. Until then I tell the old ones.`);
  const last = (from: string) => day(new Date(+new Date(from) - 864e5).toISOString().slice(0, 10));
  return l.map((c) => (c.old ? t(`Bis ${last(c.from)} sage ich ${c.old}, ab ${day(c.from)} ${c.new}.`, `Until ${last(c.from)} I say ${c.old}, from ${day(c.from)} on ${c.new}.`) : t(`${c.new} sage ich erst ab ${day(c.from)}.`, `I say ${c.new} only from ${day(c.from)} on.`))).join(" ");
};
/** The sentence of a topic someone looked for, and whether customers may hear it. */
export const said = (x: Out<"findTopics">["topics"][number]) => (x.internal ? t("Nur für euch: ", "Only for you: ") : "") + (x.says || t("Dazu ist noch nichts aufgeschrieben.", "Nothing is written down on it yet."));

/** What names a decision, also in an address: /?card=c12. */
export const keyOf = (d: Decision) => (d.card.id ? `c${d.card.id}` : `r${d.request?.id}`);

/** What happened. The title of a card says what a yes to it does; where one asks for something else first, that stands
    here: the news, or which topic it is about, for its words stand below. */
export const news = (d: Decision) => {
  const { kind, op, title, why } = d.card;
  const topic = d.topic?.title ?? (d.card.input as { title?: string }).title;
  if ((kind === "sudden" || kind === "growing") && op) return (why ?? "").split("\n\n")[0]!;
  if (kind === "changeTopic" && topic) return t(`Stimmt das so zu „${topic}“?`, `Is this right for “${topic}”?`);
  if (kind === "renew" && topic) return t(`Soll ich „${topic}“ ändern?`, `Shall I change “${topic}”?`);
  if (kind === "changeNotice") return title.split(": ")[0]!; // its words stand below
  if (kind === "keep") return t("Soll ich mir das merken?", "Shall I keep this in mind?");
  return title;
};

/** What a decision is about, on its row. */
export const called = (d: Decision) => (d.request && d.card.kind !== "forgetPerson" ? d.request.gist || d.request.subject || t("Neue Anfrage", "New request") : d.card.kind === "keep" && d.topic ? t(`Zu „${d.topic.title}“ etwas merken?`, `Keep something on “${d.topic.title}”?`) : news(d));

/** What became of a decision while it lay open here, and somebody else took it. */
export type Passed = { says: string; /** What a colleague wrote to the customer. */ text?: string; /** It is not settled: the agent has its answer ready now, on this card. */ card?: string };

/** What stands nowhere in a prepared answer: whoever sends it says that it is right. */
export const unproved = (d: Decision) => (d.card.kind === "sendAnswer" ? [...(d.check?.facts ?? []).filter((f) => f.state === "open").map((f) => f.text), ...(d.check?.doubts ?? [])] : []);

/** What a decision asks of the person, in a few words. */
export const needs = (d: Decision): string =>
  ({
    sendAnswer: d.request?.call ? t("Bitte anrufen", "Please call") : d.check?.missing ? (d.check.missing.writing ? t("Ich schreibe sie um", "I am changing it") : t("Deine Änderung fehlt noch", "Your change is still missing")) : unproved(d).length ? t(many(unproved(d).length, "Eine Angabe bitte prüfen", `${unproved(d).length} Angaben bitte prüfen`), many(unproved(d).length, "Please check one fact", `Please check ${unproved(d).length} facts`)) : d.check?.back ? t("Antwort kam nicht an", "Answer did not arrive") : d.check?.first ? t("Nachricht liegt bereit", "Message is ready") : t("Antwort liegt bereit", "Answer is ready"),
    question: t("Ich brauche eine Auskunft", "I need to know something"),
    handover: d.request?.call ? t("Bitte anrufen", "Please call") : t("Das kannst nur du", "Only you can do this"),
    askOutside: t("Darf ich nachfragen?", "May I ask them?"),
    bare: d.request?.call ? t("Bitte anrufen", "Please call") : d.request?.state === "working" ? t("Ich schreibe noch", "I am still writing") : d.tells ? t("Noch nicht geschrieben", "Not written yet") : t("Noch ohne Antwort", "No answer yet"),
    sudden: t("Plötzlich viele", "Suddenly many"),
    others: t("Eine Richtigstellung", "A correction"),
    news: t("Dürfen Kunden das wissen?", "May customers know this?"),
    growing: t("Kommt immer öfter", "Comes more and more"),
    trustTopic: t("Darf ich das allein?", "May I do this alone?"),
    often: t("Wird oft gefragt", "Asked often"),
    keep: t("Soll ich mir das merken?", "Shall I keep this?"),
    renew: t("Stimmt das jetzt so?", "Is that right now?"),
    changeTopic: t("Sagst du Ja, gilt es", "With your yes it counts"),
    along: t("Soll das immer mit?", "Shall this always go along?"),
    holidays: t("Bald fragen Kunden danach", "Customers will ask soon"),
    soon: t("Soll ich Bescheid geben?", "Shall I tell them?"),
    forgetPerson: t("Darf ich alles löschen?", "Shall I delete it all?"),
    todo: t("Steht noch aus", "Still to be done"),
    report: t("Das habe ich gefunden", "This is what I found"),
  })[d.card.kind] ?? t("Ein Vorschlag", "A suggestion");

export const signs: Record<string, IconName> = { sudden: "warn", growing: "spark", often: "team", trustTopic: "check", keep: "book", renew: "book", changeTopic: "book", along: "clip", soon: "clock", holidays: "calendar", others: "team", news: "phone", forgetPerson: "x", todo: "todo", askOutside: "mail", report: "clock" };

/** What people found who read over what left alone. */
export const over = (read: number, wrong: number) =>
  t(
    read === 1 ? `Eine meiner eigenen Antworten habt ihr gegengelesen, ${wrong ? "sie passte nicht" : "sie passte"}.` : `${read} meiner eigenen Antworten habt ihr gegengelesen, ${!wrong ? "alle passten" : wrong === 1 ? "eine passte nicht" : `${wrong} passten nicht`}.`,
    read === 1 ? `You read one of my own answers over, it was ${wrong ? "not right" : "right"}.` : `You read ${read} of my own answers over, ${!wrong ? "all were right" : wrong === 1 ? "one was not right" : `${wrong} were not right`}.`,
  );
