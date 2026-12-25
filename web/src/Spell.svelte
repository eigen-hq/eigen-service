<script lang="ts">
  // Takes the mistakes out of what somebody typed, and nothing else. The way back is the same button.
  import { Doing, t, tell, wrong } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "./api.ts";

  let { text, request, change }: { text: string; /** Whose names stay as they are. */ request?: number; change: (text: string) => void } = $props();
  let was = $state(""), became = $state("");
  const back = $derived(!!became && text === became);
  const doing = new Doing();
  const put = () =>
    doing.do(async () => {
      const typed = text;
      try {
        const x = await api.correctText({ text: typed, request });
        if (text !== typed) return; // they went on writing
        if (!x.changed) return void tell(t("Ich finde keinen Fehler.", "I find no mistake."));
        [was, became] = [typed, x.text];
        change(x.text);
      } catch (e) {
        wrong(e);
      }
    });
</script>

{#if back}<button type="button" class="b sm" onclick={() => change(was)}><Icon name="undo" size={14} />{t("Wie vorher", "As before")}</button>
{:else if text.trim().length > 8}<button type="button" class="b sm" disabled={doing.now} aria-busy={doing.now} onclick={put}><Icon name="check" size={14} />{doing.now ? t("Ich lese", "Reading") : t("Fehler raus", "Fix mistakes")}</button>{/if}
