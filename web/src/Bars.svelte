<script lang="ts">
  // Two weeks as light: what the agent answered alone shines, what we did
  // stands in ink. Pressing or resting on a day says its numbers.
  import { shortDay, t } from "@cell/app";
  let { days }: { days: { day: string; alone: number; byUs: number }[] } = $props();
  const top = $derived(Math.max(1, ...days.map((d) => d.alone + d.byUs)));
  let on = $state(-1);
  const d = $derived(days[on]);
  const words = (x: (typeof days)[number]) => t(`${shortDay(x.day)}: ${x.alone} allein, ${x.byUs} mit euch`, `${shortDay(x.day)}: ${x.alone} alone, ${x.byUs} with you`);
  function at(e: PointerEvent & { currentTarget: HTMLElement }) {
    const r = e.currentTarget.getBoundingClientRect();
    on = Math.min(days.length - 1, Math.max(0, Math.floor(((e.clientX - r.left) / r.width) * days.length)));
  }
  function keys(e: KeyboardEvent) {
    const last = days.length - 1, now = on < 0 ? last : on;
    const to = { ArrowLeft: now - 1, ArrowDown: now - 1, ArrowRight: now + 1, ArrowUp: now + 1, Home: 0, End: last }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    on = Math.min(last, Math.max(0, to));
  }
</script>

<!-- One thing to reach: a finger is wider than a day, and Tab need not stop fourteen times. -->
<div
  class="bars"
  role="slider"
  tabindex="0"
  aria-label={t("Antworten in den letzten 14 Tagen", "Answers in the last 14 days")}
  aria-valuemin={1}
  aria-valuemax={days.length}
  aria-valuenow={(on < 0 ? days.length - 1 : on) + 1}
  aria-valuetext={words(days[on < 0 ? days.length - 1 : on]!)}
  onpointermove={at}
  onpointerdown={at}
  onpointerleave={() => (on = -1)}
  onfocus={(e) => e.currentTarget.matches(":focus-visible") && (on = days.length - 1)}
  onblur={() => (on = -1)}
  onkeydown={keys}
>
  {#each days as x, i (x.day)}
    <span class="day" class:dim={on >= 0 && on !== i} style:--i={i}>
      <span class="col">{#if x.byUs}<i class="us" style:height="{(x.byUs / top) * 100}%"></i>{/if}{#if x.alone}<i class="me" style:height="{(x.alone / top) * 100}%"></i>{/if}{#if !x.byUs && !x.alone}<i class="no"></i>{/if}</span>
    </span>
  {/each}
</div>
<p class="key small t2">
  {#if d}<b>{shortDay(d.day)}</b><span><i class="me"></i>{t(`${d.alone} allein`, `${d.alone} alone`)}</span><span><i class="us"></i>{t(`${d.byUs} mit euch`, `${d.byUs} with you`)}</span>
  {:else}<span><i class="me"></i>{t("Allein beantwortet", "Answered alone")}</span><span><i class="us"></i>{t("Mit euch", "With you")}</span>{/if}
</p>

<style>
  .bars {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(0, 1fr);
    gap: 4px;
    height: 132px;
    border-radius: 6px;
    touch-action: pan-y;
  }
  .day {
    height: 100%;
    transition: opacity var(--d1) var(--ease);
  }
  .dim {
    opacity: 0.4;
  }
  .col {
    display: flex;
    flex-direction: column-reverse;
    gap: 2px;
    height: 100%;
    transform-origin: bottom;
  }
  .col i {
    display: block;
    width: min(100%, 26px);
    min-height: 3px;
    margin: 0 auto;
    border-radius: 5px;
  }
  .me {
    background: var(--vizg, var(--grad));
  }
  .us {
    background: color-mix(in oklch, var(--ink) 82%, transparent);
  }
  .no {
    height: 3px;
    background: var(--field);
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    min-height: 20px;
    margin-top: 12px;
  }
  .key b {
    color: var(--ink);
  }
  .key span {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .key i {
    width: 10px;
    height: 10px;
    border-radius: 3px;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .col {
      animation: up 0.7s var(--ease) backwards;
      animation-delay: calc(var(--i) * 25ms);
    }
  }
  @keyframes up {
    from {
      transform: scaleY(0);
    }
  }
</style>
