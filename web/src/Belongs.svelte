<script lang="ts">
  // Something is still open with them: maybe it belongs there. Or they may be somebody we know, and only a person can tell.
  import { t } from "@cell/app";
  import { first } from "./api.ts";
  import type { Known, Perhaps } from "./Whom.svelte";
  let { to, perhaps, email = "", yes, ask, go, away }: { to?: Known; perhaps?: Perhaps; /** The address they gave. */ email?: string; /** It is them. */ yes: (c: Known) => void; ask: string; go: string; /** Leaves for the request that is still open with them. */ away: (request: number) => void } = $props();
</script>

{#if to && perhaps}<p class="small t2" role="status">{(perhaps.why ?? "").replace(/^./, (c) => c.toUpperCase())}.</p>
{:else if to?.email && email.trim() && email.trim().toLowerCase() !== to.email}<p class="small t2" role="status">{t(`Antworten an ${to.name || to.email} gehen dann immer an ${email.trim()}, nicht mehr an ${to.email}.`, `Answers to ${to.name || to.email} then always go to ${email.trim()}, no longer to ${to.email}.`)}</p>{/if}
{#if to?.open}<p class="small t2">{t(`Mit ${first(to.name || to.email || "")} ist noch etwas offen: „${to.openGist}“. ${ask}`, `Something is still open with ${first(to.name || to.email || "")}: “${to.openGist}”. ${ask}`)} <a class="lk" href="/requests/{to.open}" onclick={() => away(to!.open!)}>{go}</a></p>
{:else if !to && perhaps}<p class="small t2" role="status">{perhaps.is === "perhaps" ? perhaps.why : t(`Vielleicht ist es ${perhaps.customer.name}: ${perhaps.why}.`, `It may be ${perhaps.customer.name}: ${perhaps.why}.`)} {t("Ohne dein Ja lege ich einen neuen Kontakt an.", "Unless you say so, I make a new contact.")} <button type="button" class="lk" onclick={() => yes(perhaps.customer)}>{t("Es ist derselbe Mensch", "It is the same person")}</button></p>{/if}

<style>
  p {
    line-height: 1.5;
  }
  .lk {
    padding: 0;
    font: inherit;
  }
</style>
