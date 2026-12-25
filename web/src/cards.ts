// How the steps look that the agent prepares in the talk.
import { cards } from "@cell/app";
import Outside from "./Outside.svelte";
import Said from "./Said.svelte";
import Words from "./Words.svelte";

type Look = Parameters<typeof cards>[0][string];
export const looks: Record<string, Look> = {
  sendAnswer: { card: Said, yes: { de: "Senden", en: "Send" }, did: { de: "Geht raus.", en: "On its way." }, later: true },
  answerMany: { card: Said, yes: { de: "An alle senden", en: "Send to all" }, did: { de: "Geht an alle raus.", en: "On its way to all of them." } },
  askOutside: { card: Outside, yes: { de: "Frage senden", en: "Send the question" }, did: { de: "Geht raus. Was sie antworten, steht dann in der Anfrage.", en: "On its way. What they answer will stand in the request." } },
  changeHouse: { card: Words, yes: { de: "Ja, so machen", en: "Yes, do that" }, did: { de: "Gemerkt.", en: "Kept in mind." } },
  changeAddress: { card: Words, yes: { de: "Ja, dorthin", en: "Yes, there" }, did: { de: "Gut, Antworten gehen jetzt dorthin.", en: "Good, answers go there now." } },
  readWebsite: { card: Words, yes: { de: "Ja, lies sie", en: "Yes, read it" }, did: { de: "Ich lese sie. Was ich finde, steht gleich unter Themen.", en: "I am reading it. What I find will stand under Topics." } },
  changeNotice: { card: Words, yes: { de: "So sagen", en: "Tell them" }, did: { de: "Kunden erfahren es ab jetzt.", en: "Customers hear it from now on." } },
  sayHolidays: { card: Words, yes: { de: "Stimmt so", en: "That is right" }, did: { de: "Gut. Wer danach fragt, erfährt es ab jetzt.", en: "Good. Whoever asks hears it from now on." } },
  showTopic: { card: Words, yes: { de: "Auf die Seite stellen", en: "Put it on the page" }, did: { de: "Steht auf eurer Seite.", en: "It is on your page." } },
  trustTopic: { card: Words, yes: { de: "Ja, mach das allein", en: "Yes, do it by yourself" }, did: { de: "Gut, das beantworte ich ab jetzt allein.", en: "Good, I answer that by myself from now on." } },
  tellWhoWaits: { card: Words, yes: { de: "Ja, sag Bescheid", en: "Yes, tell them" }, did: { de: "Gut. Wer länger wartet, hört es von mir.", en: "Good. Whoever waits longer hears it from me." } },
  keep: { card: Words, yes: { de: "Ja, merk dir das", en: "Yes, keep it" }, did: { de: "Gemerkt.", en: "Kept in mind." } },
  renew: { card: Words, yes: { de: "Ja, ändern", en: "Yes, change it" }, did: { de: "Geändert. Gilt ab der nächsten Antwort.", en: "Changed. It counts from the next answer on." } },
  changeTopic: { card: Words, yes: { de: "Ja, das stimmt", en: "Yes, that is right" }, did: { de: "Gut, das gilt ab jetzt.", en: "Good, that counts from now on." } },
  growing: { yes: { de: "Ist gemacht", en: "It is done" }, did: { de: "Gut. In zwei Wochen sage ich dir, ob weniger fragen.", en: "Good. In two weeks I'll tell you whether fewer people ask." } },
  forgetAfter: { card: Words, yes: { de: "Ja, so aufbewahren", en: "Yes, keep it like that" }, did: { de: "Gut, danach richte ich mich.", en: "Good, I go by that." } },
};
cards(looks);
