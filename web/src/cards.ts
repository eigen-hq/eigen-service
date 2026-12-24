// How the steps look that the agent prepares in the talk.
import { cards } from "@cell/app";
import Said from "./Said.svelte";

cards({
  sendAnswer: { card: Said, yes: { de: "Senden", en: "Send" }, did: { de: "Geht raus.", en: "On its way." } },
  answerMany: { card: Said, yes: { de: "An alle senden", en: "Send to all" }, did: { de: "Alle haben Bescheid.", en: "Everyone knows." } },
  forgetCustomer: { yes: { de: "Für immer löschen", en: "Delete for good" }, did: { de: "Alles gelöscht.", en: "All deleted." } },
});
