<script lang="ts">
  // What holds for a while. What is about today stands in one line above the question and opens on a press;
  // the rest waits below it.
  import { t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import { parts, type Notice } from "./net.ts";
  let { list, line = false }: { list: Notice[]; line?: boolean } = $props();
  let open = $state(false), long = $state(false);
  /** Only what does not fit has something to open. */
  const fits = (n: HTMLElement) => {
    const o = new ResizeObserver(() => !open && (long = n.scrollWidth > n.clientWidth + 1));
    o.observe(n);
    return () => o.disconnect();
  };
</script>

{#snippet says(n: Notice)}{#each parts(n.text) as p, k (k)}{#if k % 2}<a href={p} rel="noreferrer" target="_blank">{p}</a>{:else}{p}{/if}{/each}{/snippet}
{#if line}
  <div class="line small" class:open>
    <Icon name="info" size={16} />
    <p {@attach fits}>{#each list as n (n.id)}<span lang={n.lang}>{@render says(n)}</span>{" "}{/each}</p>
    {#if long}<button type="button" aria-expanded={open} aria-label={open ? t("Weniger", "Less") : t("Ganz lesen", "Read all of it")} onclick={() => (open = !open)}><Icon name="caret" size={14} /></button>{/if}
  </div>
{:else}
  <section class="notes" aria-label={t("Gut zu wissen", "Good to know")}>
    <h2>{t("Gut zu wissen", "Good to know")}</h2>
    {#each list as n (n.id)}<p lang={n.lang}>{@render says(n)}</p>{/each}
  </section>
{/if}

<style>
  .line {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    min-width: 0;
    padding: 8px 12px;
    border-radius: 14px;
    background: var(--field);
    font-weight: 500;
    line-height: 20px;
  }
  .line > :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .line p {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .line.open p {
    white-space: normal;
    overflow-wrap: anywhere;
  }
  button {
    display: grid;
    flex: none;
    place-items: center;
    width: 32px;
    height: 32px;
    margin: -6px -8px -6px 0;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--t2);
  }
  button :global(svg) {
    transition: transform var(--d2) var(--ease);
  }
  .open button :global(svg) {
    transform: rotate(180deg);
  }
  .notes {
    display: grid;
    gap: 8px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  h2 {
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  a {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  @media (prefers-reduced-motion: reduce) {
    button :global(svg) {
      transition: none;
    }
  }
</style>
