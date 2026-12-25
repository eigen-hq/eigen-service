<script lang="ts">
  // What the company wrote: addresses and numbers in it can be pressed. Text stays text, nothing in it becomes markup.
  import { parts } from "./net.ts";
  let { text }: { text: string } = $props();
</script>

{#each parts(text) as p, i (i)}{#if p.to}<a href={p.to} rel="noreferrer" target={p.to.startsWith("http") ? "_blank" : undefined}>{p.text}</a>{:else}{p.text}{/if}{/each}

<style>
  a {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
</style>
