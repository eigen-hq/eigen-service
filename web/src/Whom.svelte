<script lang="ts" module>
  import { api as calls, first } from "./api.ts";
  export type Known = Awaited<ReturnType<typeof calls.findCustomers>>["customers"][number];
</script>

<script lang="ts">
  // Who it is about: someone we know already is found by a few letters, and stands there once, not twice.
  import { data, t } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import { api } from "./api.ts";

  let { to = $bindable(), whom = $bindable(""), label, mail = false, picked, away, belongs, none }: {
    to?: Known;
    whom?: string;
    label: string;
    /** Only who can be written to. */
    mail?: boolean;
    picked?: () => void;
    /** Leaves for the request that is still open with them. */
    away: (request: number) => void;
    belongs: { ask: string; go: string };
    /** What to say when nobody fits. */
    none?: string;
  } = $props();
  const id = $props.id();
  let search = $state<HTMLInputElement>();
  const found = data(async () => (whom.trim().length > 1 && !to ? (await api.findCustomers({ text: whom.trim(), limit: 5 })).customers.filter((c) => c.email || !mail) : []), ["customer"]);
  const fits = $derived(to ? [] : (found.value ?? []));
  // The whole name of the one person who has it: that is them, not a second one of the same name. One sees it
  // and can say otherwise; then it is not asked again.
  let not = $state(""), here = $state(false), list = $state<HTMLElement>();
  const same = (a = "", b = "") => a.trim().toLowerCase() === b.trim().toLowerCase();
  const them = $derived.by(() => {
    const l = fits.filter((c) => same(c.name, whom));
    return l.length === 1 && whom.trim().includes(" ") && !same(not, whom) ? l[0] : undefined;
  });
  $effect(() => {
    if (!here && them) to = them;
  });
  const address = $derived(/^\S+@\S+\.\S+$/.test(whom.trim()) ? whom.trim().toLowerCase() : "");
  const pick = (c: Known) => ((to = c), setTimeout(() => picked?.()));
  const other = () => ((not = to!.name), (to = undefined), setTimeout(() => search?.select()));
  const about = (c: Known) => [c.name && (c.email || c.phone), c.company].filter(Boolean).join(", ");
  // Enter takes the first one that fits, unless a whole address stands there that is somebody new. Tab goes on
  // to the next field and takes nobody; the arrows lead to those who fit.
  const go = (e: KeyboardEvent) => {
    const l = [...(list?.querySelectorAll<HTMLElement>("button") ?? [])], i = l.indexOf(e.target as HTMLElement), to = e.key === "ArrowDown" ? l[i + 1] : e.key === "ArrowUp" ? (i > 0 ? l[i - 1] : search) : undefined;
    if (to) e.preventDefault(), to.focus();
  };
  const enter = (e: KeyboardEvent) => e.key.startsWith("Arrow") ? go(e) : e.key === "Enter" && fits[0] && (!address || fits.some((c) => c.email === address)) && (e.preventDefault(), pick(fits[0]));
</script>

{#if to}
  <div class="to"><Avatar name={to.name || to.email || to.phone || ""} size={36} /><span class="mid"><b class="cut">{to.name || to.email || to.phone}</b><small class="cut mute">{about(to)}</small></span><button type="button" class="b sm" onclick={other}>{t("Jemand anderes", "Someone else")}</button></div>
  {#if to.open}<p class="small t2 open">{t(`Mit ${first(to.name || to.email || "")} ist noch etwas offen: „${to.openGist}“. ${belongs.ask}`, `Something is still open with ${first(to.name || to.email || "")}: “${to.openGist}”. ${belongs.ask}`)} <a class="lk" href="/requests/{to.open}" onclick={() => (away(to!.open!))}>{belongs.go}</a></p>{/if}
{:else}
  <div>
    <!-- svelte-ignore a11y_autofocus -->
    <label class="field"><span>{label}</span><input autofocus bind:this={search} bind:value={whom} role="combobox" aria-expanded={fits.length > 0} aria-controls={fits.length ? `${id}-fits` : undefined} aria-autocomplete="list" autocomplete="off" autocapitalize="off" spellcheck="false" onkeydown={enter} onfocus={() => (here = true)} onblur={(e) => (here = !!list?.contains(e.relatedTarget as Node))} /></label>
    <div aria-live="polite" bind:this={list}>
      {#if fits.length}<ul class="rows fits" id="{id}-fits" role="listbox" aria-label={t("Kunden, die passen", "Customers who fit")}>{#each fits as c (c.id)}<li role="presentation"><button type="button" role="option" aria-selected="false" class="row" tabindex="-1" onkeydown={go} onclick={() => pick(c)}><Avatar name={c.name || c.email || c.phone || ""} size={32} /><span class="mid"><span class="cut b1">{c.name || c.email || c.phone}</span><small class="cut mute">{about(c)}</small></span></button></li>{/each}</ul>
      {:else if none && whom.trim().length > 1 && found.value && !address}<p class="small t2 none">{none}</p>{/if}
    </div>
  </div>
{/if}

<style>
  .to {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .mid {
    display: grid;
    flex: 1;
    min-width: 0;
    text-align: left;
  }
  .b1 {
    font-weight: 500;
  }
  small {
    font-size: var(--t-cap);
  }
  .open {
    margin-top: -4px;
    line-height: 1.5;
  }
  .fits {
    margin-top: 8px;
  }
  .fits .row {
    width: 100%;
  }
  .none {
    margin-top: 8px;
  }
</style>
