// How the steps look that the agent prepares in the talk.
import { cards } from "@cell/app";
import Said from "./Said.svelte";
import Words from "./Words.svelte";

type Look = Parameters<typeof cards>[0][string];
export const looks: Record<string, Look> = {
  sendAnswer: { card: Said, yes: { de: "Senden", en: "Send" }, did: { de: "Geht raus.", en: "On its way." } },
  answerMany: { card: Said, yes: { de: "An alle senden", en: "Send to all" }, did: { de: "Alle haben Bescheid.", en: "Everyone knows." } },
  changeHouse: { card: Words, yes: { de: "Ja, so machen", en: "Yes, do that" }, did: { de: "Gemerkt.", en: "Kept in mind." } },
  changeAddress: { card: Words, yes: { de: "Ja, dorthin", en: "Yes, there" }, did: { de: "Gut, Antworten gehen jetzt dorthin.", en: "Good, answers go there now." } },
  readWebsite: { card: Words, yes: { de: "Ja, lies sie", en: "Yes, read it" }, did: { de: "Ich lese sie. Was ich finde, steht gleich unter Themen.", en: "I am reading it. What I find will stand under Topics." } },
  changeNotice: { card: Words, yes: { de: "So sagen", en: "Tell them" }, did: { de: "Kunden erfahren es ab jetzt.", en: "Customers hear it from now on." } },
  showTopic: { card: Words, yes: { de: "Auf die Seite stellen", en: "Put it on the page" }, did: { de: "Steht auf eurer Seite.", en: "It is on your page." } },
  trustTopic: { card: Words, yes: { de: "Ja, mach das allein", en: "Yes, do it by yourself" }, did: { de: "Gut, das beantworte ich ab jetzt allein.", en: "Good, I answer that by myself from now on." } },
  tellWhoWaits: { card: Words, yes: { de: "Ja, sag Bescheid", en: "Yes, tell them" }, did: { de: "Gut. Wer länger wartet, hört es von mir.", en: "Good. Whoever waits longer hears it from me." } },
  forgetCustomer: { card: Words, yes: { de: "Für immer löschen", en: "Delete for good" }, did: { de: "Alles gelöscht.", en: "All deleted." } },
  forgetAfter: { card: Words, yes: { de: "Ja, so aufbewahren", en: "Yes, keep it like that" }, did: { de: "Gut, danach richte ich mich.", en: "Good, I go by that." } },
};
cards(looks);
