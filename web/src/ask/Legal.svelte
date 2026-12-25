<script lang="ts">
  // What happens with what someone writes here, in words, and the company's own pages about it.
  import { t } from "./words.ts";
  import type { House } from "./net.ts";
  let { house, forget }: { house: House; /** Drops what is kept on the device. */ forget: () => void } = $props();
  let gone = $state(false);
  const web = (a?: string) => (a && /^https?:/.test(a) ? a : "");
  const years = (m: number) => (m % 12 ? t(`${m} Monaten`, `${m} months`) : m === 12 ? t("einem Jahr", "a year") : t(`${m / 12} Jahren`, `${m / 12} years`));
</script>

<footer class="small mute">
  <details>
    <summary>{t("Was mit den Angaben hier geschieht", "What happens with what you write")}</summary>
    <p>{t(`${house.company || t("Die Firma", "The company")} speichert die Frage, die Mailadresse oder Telefonnummer und was dazugehört, um zu antworten (DSGVO, Artikel 6, Absatz 1 b und f). Eine KI liest es und schreibt die Antwort, oder einen Entwurf für den Menschen, der antwortet.`, `${house.company || t("Die Firma", "The company")} keeps the question, the mail address or phone number and what goes with it, in order to answer (GDPR, article 6 (1) b and f). An AI reads it and writes the answer, or a draft for the person who answers.`)}</p>
    <p>{house.keep ? t(`Ist die Frage erledigt, löschen wir alles nach ${years(house.keep)}, auf Wunsch früher.`, `Once the question is settled, we delete everything after ${years(house.keep)}, earlier on request.`) : t("Auf Wunsch löschen wir alles.", "We delete everything on request.")}</p>
    <p>{t("Diese Seite setzt keine Cookies. Auf diesem Gerät bleibt nur, was hier geschrieben wurde, bis zum Abschicken oder Schließen, und 30 Tage lang der Link zu jeder Frage. Mailadresse und Telefonnummer bleiben nicht hier.", "This page sets no cookies. All that stays on this device is what was written here, until it is sent or closed, and for 30 days the link to each question. The mail address and the phone number do not stay here.")} {#if gone}<span role="status">{t("Die Links sind hier vergessen.", "The links are forgotten here.")}</span>{:else}<button type="button" onclick={() => (forget(), (gone = true))}>{t("Die Links hier vergessen", "Forget the links here")}</button>{/if}</p>
    <p>{t("Fragen dazu, oder soll etwas berichtigt oder gelöscht werden? Eine Nachricht genügt, hier", "Questions about it, or something to correct or delete? A message is enough, here")}{#if house.mail}{" "}{t("oder an", "or to")} <a href="mailto:{house.mail}">{house.mail}</a>{/if}. {t("Beschwerden nimmt auch die Datenschutzbehörde an.", "The data protection authority takes complaints, too.")}</p>
  </details>
  {#if web(house.privacy)}<a href={web(house.privacy)} target="_blank" rel="noreferrer">{t("Datenschutz", "Privacy")}</a>{/if}
  {#if web(house.imprint)}<a href={web(house.imprint)} target="_blank" rel="noreferrer">{t("Impressum", "Imprint")}</a>{/if}
</footer>

<style>
  footer {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 8px 20px;
    margin-top: var(--s4);
    line-height: 1.5;
  }
  details[open] {
    flex-basis: 100%;
  }
  summary {
    cursor: pointer;
    list-style: none;
    text-decoration: underline;
    text-decoration-color: var(--hl3);
    text-underline-offset: 3px;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary:hover {
    color: var(--ink);
  }
  p {
    max-width: 68ch;
    margin-top: 8px;
  }
  button {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  button:hover {
    color: var(--ink);
  }
  a,
  button {
    text-decoration: underline;
    text-decoration-color: var(--hl3);
    text-underline-offset: 3px;
  }
</style>
