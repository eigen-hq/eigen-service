<script lang="ts">
  // Answers there are already: open one, and say when it was enough.
  import { t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { parts, type Shown } from "./net.ts";

  let { list, first = false, enough, lang }: { list: Shown[]; /** What the company wrote it in. */ lang?: string; /** The first one stands open. */ first?: boolean; enough: (x: Shown) => void } = $props();
  let open = $state(untrack(() => (first ? (list[0]?.topic ?? 0) : 0)));
  // Someone goes on typing: another answer fits best now, and it opens unless they opened one themselves.
  let own = false;
  $effect(() => {
    const top = list[0]?.topic ?? 0;
    if (first && !untrack(() => own && list.some((x) => x.topic === open))) open = top;
  });
  /** The sentence that fits stands out from the rest. */
  const cut = (x: Shown): [string, boolean][] => {
    const i = x.best ? x.text.indexOf(x.best) : -1;
    return i < 0 ? [[x.text, true]] : [[x.text.slice(0, i), false], [x.best!, true], [x.text.slice(i + x.best!.length), false]];
  };
</script>

<ul>
  {#each list as x (x.topic)}
    <li class:open={open === x.topic}>
      <h3><button type="button" aria-expanded={open === x.topic} onclick={() => ((own = true), (open = open === x.topic ? 0 : x.topic))}><span {lang}>{x.title}</span><Icon name="caret" size={14} /></button></h3>
      {#if open === x.topic}
        <div class="text">
          <p {lang}>{#each cut(x) as [s, on], n (n)}<span class:on>{#each parts(s) as p, k (k)}{#if k % 2}<a href={p} rel="noreferrer" target="_blank">{p}</a>{:else}{p}{/if}{/each}</span>{/each}</p>
          {#if x.files?.length}<ul class="files">{#each x.files as f (f.id)}<li><a href="/ask/api/topic/{x.topic}/file/{f.id}" target="_blank" rel="noreferrer"><Icon name="clip" size={14} /><span>{f.name}</span></a></li>{/each}</ul>{/if}
          <button type="button" class="b" onclick={() => enough(x)}><Icon name="check" size={14} />{t("Damit ist alles klar", "That answers it")}</button>
        </div>
      {/if}
    </li>
  {/each}
</ul>

<style>
  ul {
    display: grid;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    max-width: 100%;
  }
  .files li {
    min-width: 0;
    max-width: 100%;
    border: 0;
  }
  .files a {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 36px;
    padding: 6px 14px 6px 12px;
    border-radius: 18px;
    background: var(--tint2);
    font-size: var(--t-sm);
    font-weight: 500;
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  .files :global(svg) {
    flex: none;
  }
  h3 {
    font: inherit;
  }
  h3 button {
    border: 0;
    background: none;
    color: inherit;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    width: 100%;
    min-height: 48px;
    padding: 10px 2px;
    font-weight: 600;
    line-height: 1.35;
    text-align: left;
  }
  h3 button :global(svg) {
    flex: none;
    color: var(--mute);
    transition: transform var(--d2) var(--ease);
  }
  .open h3 button :global(svg) {
    transform: rotate(180deg);
  }
  .text {
    display: grid;
    justify-items: start;
    gap: 12px;
    padding: 0 2px 16px;
  }
  .text p {
    max-width: 62ch;
    color: var(--t2);
    line-height: 1.55;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .text .on {
    color: var(--ink);
  }
  .text p a {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
</style>
