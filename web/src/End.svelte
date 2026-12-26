<script lang="ts" module>
  /** What the line below, and the yes above it, cover of the window's lower edge. */
  export const hidden = () => (innerWidth <= 720 ? 140 : 160);
</script>

<script lang="ts">
  // The end of a letter: nobody says yes to one before this was on the screen.
  import { moves } from "@cell/app";
  let { read = $bindable(), under = 0, pad = 0 }: { /** Unknown until one has looked. */ read?: boolean; /** The room below the last line, which nobody has to see. */ pad?: number; /** How much of the window's lower edge is covered. */ under?: number } = $props();
  let tail = $state<HTMLElement>();
  $effect(() => {
    if (read || !tail) return;
    let stays: ReturnType<typeof setTimeout>;
    // What only rushes past, on the way to somewhere else, was not read.
    const o = new IntersectionObserver((l) => {
      clearTimeout(stays);
      if (l.at(-1)!.isIntersecting) stays = setTimeout(() => (read = true), 400);
      else read = false;
    }, { rootMargin: `0px 0px -${under}px` });
    o.observe(tail);
    return () => (clearTimeout(stays), o.disconnect());
  });
  /** Scrolls on by what fits on the screen, at most to the end. */
  export function on() {
    if (tail) scrollBy({ top: Math.min(tail.getBoundingClientRect().bottom - innerHeight + under + 12, innerHeight - under - 160), behavior: moves() ? "smooth" : "auto" });
  }
</script>

<i bind:this={tail} data-end style:margin-top="{-1 - pad}px" style:bottom="{pad}px"></i>

<style>
  i {
    display: block;
    height: 1px;
  }
</style>
