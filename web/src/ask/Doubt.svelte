<script lang="ts">
  // An address nothing arrives at, or one letter away from one everybody knows: asked before, not after.
  import { onMount } from "svelte";
  import { t } from "@cell/app/words";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Doubt } from "./net.ts";
  let { doubt, email, busy, swap, keep, edit }: { doubt: Doubt; email: string; busy: boolean; swap: (to: string) => void; /** It is right as it is. */ keep: () => void; edit: () => void } = $props();
  const there = $derived(doubt.meant?.split("@")[1] ?? "");
  const place = $derived(email.split("@")[1] ?? "");
  let here: HTMLElement;
  onMount(() => here.focus({ preventScroll: true })); // the button that brought it is gone or off: from here Tab goes on to the ways out
</script>

<div class="lost" role="alert" tabindex="-1" bind:this={here}>
  <Mascot mood="think" size={44} />
  <div>
    <p class="b1">{doubt.meant ? t(`Ist ${doubt.meant} gemeint?`, `Did you mean ${doubt.meant}?`) : doubt.never ? t("Bei der Mailadresse fehlt noch etwas.", "Something is missing in the mail address.") : t("Stimmt die Mailadresse?", "Is the mail address right?")}</p>
    <p class="t2">{doubt.never ? t(`Da steht ${email}. Am Ende fehlt etwas wie .de oder .com.`, `It says ${email}. Something like .de or .com is missing at the end.`) : doubt.dead ? t(`Bei ${place} kommt keine Mail an, unsere Antwort ginge verloren.`, `No mail arrives at ${place}, our answer would be lost.`) : t(`Da steht ${email}. Nur mit der richtigen Adresse kommt die Antwort an.`, `It says ${email}. The answer only arrives with the right address.`)}</p>
    <div class="acts">
      {#if doubt.meant}<button type="button" class="b p l" disabled={busy} onclick={() => swap(doubt.meant!)}>{t(`Ja, ${there}`, `Yes, ${there}`)}</button>{/if}
      {#if !doubt.meant || doubt.never}<button type="button" class={["b l", !doubt.meant && "p"]} onclick={edit}>{t("Adresse ändern", "Change the address")}</button>{/if}
      {#if !doubt.never}<button type="button" class="b l" disabled={busy} onclick={keep}>{doubt.meant ? t("Nein, so lassen", "No, leave it") : t("Sie stimmt so", "It is right")}</button>{/if}
    </div>
  </div>
</div>
