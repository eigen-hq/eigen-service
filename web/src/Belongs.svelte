<script lang="ts">
  // Something is still open with them: maybe it belongs there.
  import { t } from "@cell/app";
  import { first } from "./api.ts";
  import type { Known } from "./Whom.svelte";
  let { to, ask, go, away }: { to?: Known; ask: string; go: string; /** Leaves for the request that is still open with them. */ away: (request: number) => void } = $props();
</script>

{#if to?.open}<p class="small t2">{t(`Mit ${first(to.name || to.email || "")} ist noch etwas offen: „${to.openGist}“. ${ask}`, `Something is still open with ${first(to.name || to.email || "")}: “${to.openGist}”. ${ask}`)} <a class="lk" href="/requests/{to.open}" onclick={() => away(to!.open!)}>{go}</a></p>{/if}

<style>
  p {
    line-height: 1.5;
  }
</style>
