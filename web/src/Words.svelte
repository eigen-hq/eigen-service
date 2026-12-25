<script lang="ts">
  // A step whose title says it all: only the words that go out stand below,
  // and until when they hold.
  import { day, t, type Proposal } from "@cell/app";
  let { input }: { p: Proposal; input: Record<string, any>; change: (x: Record<string, any>) => void; done?: boolean } = $props();
</script>

{#if input.text}<p class="w">{input.text}</p>{/if}
{#if input.starts || input.ends}<p class="small t2">{input.starts ? t(`Ab ${day(input.starts)}`, `From ${day(input.starts)}`) : t("Ab sofort", "From now on")}{input.ends ? t(`, bis ${day(input.ends)}`, ` until ${day(input.ends)}`) : ""}.</p>{/if}

<style>
  .w {
    white-space: pre-wrap;
    line-height: 1.5;
  }
</style>
