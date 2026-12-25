<script lang="ts">
  // What an answer carries, below its text.
  import { t, view } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Checked } from "./api.ts";
  type File = { id: number; name: string; mime?: string };

  let { check, files, drop }: { check?: Checked; /** What goes along; else what the check found. */ files?: File[]; drop?: (i: number) => void } = $props();
  const along = $derived(files ?? check?.files ?? []);
</script>

{#if along.length}
  <ul>
    {#each along as f, i (f.id)}<li><Icon name="clip" size={14} />{#if f.mime}<button type="button" class="lk cut" onclick={() => view({ ...f, mime: f.mime! })}>{f.name}</button>{:else}<span class="cut">{f.name}</span>{/if}{#if drop}<button type="button" aria-label={t(`${f.name} weglassen`, `Leave out ${f.name}`)} onclick={() => drop(i)}><Icon name="x" size={12} /></button>{/if}</li>{/each}
  </ul>
{/if}

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    padding: 0 18px 14px;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    max-width: 100%;
    min-height: 32px;
    padding: 4px 14px 4px 12px;
    border-radius: 16px;
    background: var(--tint2);
    overflow-wrap: anywhere;
  }
  li:has(> button:not(.lk)) {
    padding-right: 6px;
  }
  .lk {
    color: var(--ink);
    text-decoration: underline;
    text-decoration-color: var(--mute);
    text-underline-offset: 3px;
  }
  li > :global(svg) {
    flex: none;
  }
  li > button:not(.lk) {
    display: grid;
    flex: none;
    place-items: center;
    width: 24px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: inherit;
  }
  @media (max-width: 720px) {
    ul {
      padding: 0 14px 12px;
    }
  }
</style>
