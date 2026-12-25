<script lang="ts">
  // The end of a letter: nobody says yes to one before this was on the screen.
  import { moves } from "@cell/app";
  let { read = $bindable(), under = 0 }: { /** Unknown until one has looked. */ read?: boolean; /** How much of the window's lower edge is covered. */ under?: number } = $props();
  let tail = $state<HTMLElement>();
  $effect(() => {
    if (read || !tail) return;
    const o = new IntersectionObserver((l) => (read = l.some((e) => e.isIntersecting)), { rootMargin: `0px 0px -${under}px` });
    o.observe(tail);
    return () => o.disconnect();
  });
  /** Scrolls on by what fits on the screen, at most to the end. */
  export function on() {
    if (tail) scrollBy({ top: Math.min(tail.getBoundingClientRect().bottom - innerHeight + under + 12, innerHeight - under - 160), behavior: moves() ? "smooth" : "auto" });
  }
</script>

<i bind:this={tail}></i>

<style>
  i {
    display: block;
    height: 1px;
    margin-top: -1px;
  }
</style>
