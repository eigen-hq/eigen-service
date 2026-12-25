<script lang="ts">
  // What a customer wrote, in the language of the people here where it came
  // in another one; the original is one press away.
  import { t } from "@cell/app";
  import { fromTongue } from "./api.ts";
  let { text, ours = "", lang = "", cut = 0 }: { text: string; ours?: string; lang?: string; /** Longer than this it folds. */ cut?: number } = $props();
  let original = $state(false), long = $state(false);
  const now = $derived((ours && !original ? ours : text).trim());
  // Without the empty lines of a letter where it is only a glance.
  const shown = $derived(cut ? now.replace(/\n\s*\n+/g, "\n") : now);
  const folds = $derived(cut > 0 && shown.length > cut * 1.1);
</script>

<p class="text">{folds && !long ? shown.slice(0, cut).trimEnd() + " …" : shown}</p>
{#if ours || folds}
  <p class="more small">
    {#if folds}<button class="lk" onclick={() => (long = !long)}>{long ? t("Weniger", "Less") : t("Alles lesen", "Read all")}</button>{/if}
    {#if ours}<span>{original ? t("So kam es an.", "As it came.") : t(`${fromTongue(lang)} übersetzt.`, `${fromTongue(lang)}, translated.`)}</span><button class="lk" onclick={() => (original = !original)}>{original ? t("Übersetzung", "Translation") : t("Original", "Original")}</button>{/if}
  </p>
{/if}

<style>
  .text {
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 10px;
    margin-top: 6px;
  }
  .more span {
    opacity: 0.75;
  }
  .more .lk {
    color: inherit;
    font-weight: 500;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
</style>
