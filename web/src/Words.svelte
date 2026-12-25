<script lang="ts">
  // A step whose title says it all: only the words that go out stand below,
  // and until when they hold.
  import { day, t, type Proposal } from "@cell/app";
  let { input }: { p: Proposal; input: Record<string, any>; change: (x: Record<string, any>) => void; done?: boolean } = $props();
  // What changes about how we answer, each by the name it has on the page.
  const named: Record<string, string> = { voice: t("So schreibe ich", "How I write"), about: t("Das macht ihr", "What you do"), hello: t("Begrüßung auf der Seite", "Greeting on the page"), website: t("Website", "Website"), imprint: t("Impressum", "Imprint"), privacy: t("Datenschutzerklärung", "Privacy notice") };
  const set = $derived(Object.entries(named).filter(([k]) => typeof input[k] === "string"));
</script>

{#if input.text}<p class="w">{input.text}</p>{/if}
{#each set as [k, name] (k)}<div class="n"><p class="small t2">{name}</p><p class="w">{input[k] || t("wird leer", "becomes empty")}</p></div>{/each}
{#if typeof input.page === "boolean"}<p>{input.page ? t("Die Seite für Kunden geht auf.", "The page for customers opens.") : t("Die Seite für Kunden geht zu.", "The page for customers closes.")}</p>{/if}
{#if input.starts || input.ends}<p class="small t2">{input.starts ? t(`Ab ${day(input.starts)}`, `From ${day(input.starts)}`) : t("Ab sofort", "From now on")}{input.ends ? t(`, bis ${day(input.ends)}`, ` until ${day(input.ends)}`) : ""}.</p>{/if}

<style>
  .n {
    display: grid;
    gap: 2px;
  }
  .w {
    overflow-wrap: anywhere;
    white-space: pre-wrap;
    line-height: 1.5;
  }
</style>
