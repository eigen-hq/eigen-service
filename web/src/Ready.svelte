<script lang="ts">
  // Words that are ready to stand somewhere else, such as on the website.
  import { t } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";

  let { words }: { words: string } = $props();
  let copied = $state(false), box = $state<HTMLElement>();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(words);
      ((copied = true), setTimeout(() => (copied = false), 1600));
    } catch {
      getSelection()?.selectAllChildren(box!); // not allowed here: it is marked, and one key copies it
    }
  };
</script>

<div class="ready">
  <p class="small t2">{t("Das kann so auf eure Website", "This can go on your website as it is")}</p>
  <p class="words" bind:this={box}>{words}</p>
  <button class="b sm" onclick={copy}><Icon name={copied ? "check" : "copy"} size={14} /><span aria-live="polite">{copied ? t("Kopiert", "Copied") : t("Kopieren", "Copy")}</span></button>
</div>

<style>
  .ready {
    display: grid;
    justify-items: start;
    gap: 6px;
    margin-top: 14px;
    font-weight: 400;
  }
  .ready button {
    margin-top: 6px;
  }
  .words {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
