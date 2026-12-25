<script lang="ts">
  // What happens with what someone writes here, in words, and the company's own pages about it.
  import { t } from "@cell/app/words";
  import type { House } from "./net.ts";
  let { house }: { house: House } = $props();
  const web = (a?: string) => (a && /^https?:/.test(a) ? a : "");
  const years = (m: number) => (m % 12 ? t(`${m} Monate`, `${m} months`) : m === 12 ? t("ein Jahr", "a year") : t(`${m / 12} Jahre`, `${m / 12} years`));
</script>

<footer class="small mute">
  <details>
    <summary>{t("Was mit den Angaben hier geschieht", "What happens with what you write")}</summary>
    <p>{t(`${house.company || "Die Firma"} speichert die Frage, die Mailadresse und was dazugehört, um zu antworten (DSGVO, Artikel 6, Absatz 1 b und f). Eine KI liest es und schreibt die Antwort, oder einen Entwurf für den Menschen, der antwortet.`, `${house.company || "The company"} keeps the question, the mail address and what goes with it, in order to answer (GDPR, article 6 (1) b and f). An AI reads it and writes the answer, or a draft for the person who answers.`)}</p>
    <p>{house.keep ? t(`Gelöscht wird es ${years(house.keep)}, nachdem die Frage erledigt ist, auf Wunsch früher.`, `It is deleted ${years(house.keep)} after the question is settled, earlier on request.`) : t("Gelöscht wird es auf Wunsch.", "It is deleted on request.")} {t("Diese Seite setzt keine Cookies.", "This page sets no cookies.")}</p>
    <p>{t("Wissen, was gespeichert ist, es berichtigen oder löschen lassen: Eine Nachricht genügt, hier", "To know what is kept, to have it corrected or deleted, a message is enough, here")}{#if house.mail}{" "}{t("oder an", "or to")} <a href="mailto:{house.mail}">{house.mail}</a>{/if}. {t("Beschwerden nimmt auch die Datenschutzbehörde an.", "The data protection authority takes complaints, too.")}</p>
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
  a {
    text-decoration: underline;
    text-decoration-color: var(--hl3);
    text-underline-offset: 3px;
  }
</style>
