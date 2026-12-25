<script lang="ts">
  // The company's logo as its customers see it: in a square like an app's icon, or as wide as it is. A
  // wide one says the name itself, so the name beside it goes.
  import Avatar from "@cell/app/Avatar.svelte";
  let { name, src = "", pale = false, size = 36 }: { name: string; src?: string; pale?: boolean; size?: number } = $props();
  let wide = $state(false), gone = $state("");
</script>

{#if src && gone !== src}
  <img {src} alt={wide ? name : ""} class:wide class:pale style:height="{size}px" style:--s="{size}px" onload={(e) => { const i = e.currentTarget as HTMLImageElement; wide = i.naturalWidth > 1.6 * i.naturalHeight; }} onerror={() => (gone = src)} />
{:else}<Avatar name={name || "?"} company {size} />{/if}
{#if !wide || !src || gone === src}<b class="cut">{name}</b>{/if}

<style>
  img {
    flex: none;
    width: var(--s);
    border-radius: calc(var(--s) * 0.26);
    background: #fff;
    object-fit: contain;
  }
  img.wide {
    width: auto;
    max-width: min(220px, 60vw);
    padding: 4px 8px;
    border-radius: 8px;
  }
  .pale {
    background: #1d1e21;
  }
  b {
    min-width: 0;
    font-weight: 600;
  }
</style>
