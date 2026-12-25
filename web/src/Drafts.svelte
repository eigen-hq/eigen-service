<script lang="ts">
  // Topics it wrote by itself, which count only once someone said they are right.
  import { t } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  let { many }: { many: number } = $props();
</script>

<a class="card" href="/topics?show=drafts"><Mascot mood="think" size={44} /><div><p class="t-title">{many === 1 ? t("Ein Thema wartet auf dein Ja.", "One topic waits for your yes.") : t(`${many} Themen warten auf dein Ja.`, `${many} topics wait for your yes.`)}</p><p class="t2">{t("Das habe ich gelesen und aufgeschrieben. Stimmt es noch?", "I read this and wrote it down. Does it still hold?")}</p></div><Icon name="arrow" size={18} /></a>

<style>
  .card {
    display: flex;
    align-items: center;
    gap: var(--s4);
  }
  .card > div {
    flex: 1;
    min-width: 0;
  }
  .card > :global(svg:last-child) {
    flex: none;
    color: var(--mute);
  }
  .card:hover {
    background: var(--tint2);
  }
</style>
