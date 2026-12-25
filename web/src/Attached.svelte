<script lang="ts">
  // What came along with a message: pictures to see, papers to open.
  import { fileURL, view } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  let { files, small = false }: { files: { id: number; name: string; mime: string }[]; small?: boolean } = $props();
</script>

{#if files.length}
  <ul class:small>
    {#each files as f (f.id)}
      <li><a class={f.mime.startsWith("image/") ? "pic" : "file"} href={fileURL(f.id)} onclick={(e) => !e.metaKey && !e.ctrlKey && (e.preventDefault(), view(f, files))}>{#if f.mime.startsWith("image/")}<img src={fileURL(f.id)} alt={f.name} loading="lazy" />{:else}<Icon name="clip" size={14} /><span class="cut">{f.name}</span>{/if}</a></li>
    {/each}
  </ul>
{/if}

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 10px;
  }
  li,
  a {
    min-width: 0;
    max-width: 100%;
  }
  .pic {
    display: block;
    border-radius: 12px;
    overflow: hidden;
    box-shadow: 0 0 0 1px var(--hl);
    transition: transform var(--d2) var(--ease);
  }
  .pic:hover {
    transform: translateY(-2px);
  }
  img {
    display: block;
    max-width: min(280px, 100%);
    max-height: 200px;
  }
  .small img {
    width: 88px;
    height: 66px;
    object-fit: cover;
  }
  .file {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 34px;
    padding: 0 14px 0 12px;
    border-radius: 17px;
    background: color-mix(in oklch, currentColor 9%, transparent);
    font-size: var(--t-sm);
    font-weight: 500;
  }
</style>
