<script lang="ts" module>
  import { api as calls, first } from "./api.ts";
  export type Known = Awaited<ReturnType<typeof calls.findCustomers>>["customers"][number];
  /** Somebody we know it may be, and what speaks for or against it. */
  export type Perhaps = Awaited<ReturnType<typeof calls.recognizeCustomer>> & { customer: Known };
  /** Before it is saved with somebody a person said it is: an address nobody has is theirs from now on. One of somebody
   *  else is no address of theirs: then it is that one, and the form shows it before anything is saved. */
  export async function settle(f: { to?: Known; same: boolean; email: string }) {
    const email = f.email.trim().toLowerCase();
    if (!f.to || !f.same || !email || email === f.to.email) return true;
    const whose = (await calls.recognizeCustomer({ email })).customer;
    if (!whose) f.to = { ...f.to, ...(await calls.changeAddress({ customer: f.to.id, email })) };
    else if (whose.id !== f.to.id) return (f.to = whose), (f.same = false);
    return true;
  }
</script>

<script lang="ts">
  // Who it is about: someone we know already is found by a few letters, and stands there once, not twice. Those who
  // fit lie over the form, so no field moves.
  import { data, t, type Said } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Mark from "@cell/app/Mark.svelte";
  import { untrack } from "svelte";
  import { api } from "./api.ts";

  let { to = $bindable(), same = $bindable(false), perhaps = $bindable(), whom = $bindable(""), phone = "", email = "", said, label, mail = false, address }: {
    to?: Known;
    /** A person said that it is them: no rule takes that back. */
    same?: boolean;
    perhaps?: Perhaps;
    whom?: string;
    phone?: string;
    email?: string;
    said: Said<any>;
    label: string;
    /** Only who can be written to, or whose address is still to come. */
    mail?: boolean;
    /** Somebody typed a mail address here: it has a field of its own. */
    address: (mail: string) => void;
  } = $props();
  const id = $props.id();
  let search = $state<HTMLInputElement>(), change = $state<HTMLButtonElement>();
  /** Without Herr or Frau: we know them as Uwe Wolters. */
  const asked = $derived(whom.trim().replace(/^(herrn?|frau|familie|mrs?|ms|miss)\.?\s+/i, ""));
  const found = data(async () => (asked.length > 1 && !to ? (await api.findCustomers({ text: asked, limit: 5 })).customers.filter((c) => c.email || !mail) : []), ["customer"]);
  const fits = $derived(to ? [] : (found.value ?? []));
  // One rule says who it is (S-125), here as when it is saved: by the name, the number and the address together. Whom a
  // person picked stays, and whom they took out is not asked about again.
  let not = $state(0), here = $state(false), box = $state<HTMLElement>(), list = $state<HTMLElement>();
  const asks = $derived.by(() => {
    const x = to && same ? { email: email.trim().toLowerCase() === to.email ? "" : email.trim() } : { name: whom.trim(), phone: phone.trim(), email: email.trim() };
    return here || !Object.values(x).join("") ? "" : JSON.stringify(x);
  });
  const rule = data(async () => (asks ? { asks, ...(await api.recognizeCustomer(JSON.parse(asks))) } : undefined), ["customer"]);
  $effect(() => {
    const r = rule.value, open = !!asks && r?.asks === asks;
    untrack(() => {
      const c = open && r?.customer?.id !== not ? r?.customer : undefined;
      if (open && to && same) {
        if (c && c.id !== to.id) (to = c), (same = false); // the address is somebody else's
      } else if (open) to = c && (r?.is === "them" || (r?.is === "likely" && to?.id === c.id)) ? (to?.id === c.id ? to : c) : undefined;
      if (open || !asks) perhaps = c && (!to || (r?.why && !said.why("to"))) ? { ...r!, customer: c } : undefined;
    });
  });
  // What they typed was to find them, no name of its own.
  const pick = (c: Known) => ((to = c), (same = true), c.email && address(""), (whom = ""), (here = false), setTimeout(() => change?.focus()));
  const other = () => ((not = to!.id), (whom ||= to!.name), (to = undefined), (same = false), setTimeout(() => search?.select()));
  const about = (c: Known) => [c.name && (c.email || c.phone), c.company].filter(Boolean).join(", ");
  // Enter takes the first one that fits. Tab goes on to the next field and takes nobody; the arrows lead to those who fit.
  const go = (e: KeyboardEvent) => {
    const l = [...(list?.querySelectorAll<HTMLElement>("button") ?? [])], i = l.indexOf(e.target as HTMLElement), to = e.key === "ArrowDown" ? l[i + 1] : e.key === "ArrowUp" ? (i > 0 ? l[i - 1] : search) : undefined;
    if (to) e.preventDefault(), to.focus();
    if (e.key === "Escape" && here && fits.length) e.preventDefault(), (here = false), search?.focus();
  };
  const enter = (e: KeyboardEvent) => (e.key === "Enter" && here && fits[0] ? (e.preventDefault(), pick(fits[0])) : go(e));
  const left = (e: FocusEvent) => {
    here = !!box?.contains(e.relatedTarget as Node);
    if (!here && /^\S+@\S+\.\S+$/.test(whom.trim())) address(whom.trim()), (whom = "");
  };
</script>

<div class="field who" bind:this={box}>
  {#if to}
    <span id="{id}-who">{label}<Mark {said} of="to" /></span>
    <div class="in to" role="group" aria-labelledby="{id}-who"><b class="cut" title={about(to)}>{to.name || to.email || to.phone}</b><button type="button" class="lk" bind:this={change} aria-label={t("Jemand anderes", "Someone else")} onclick={other}>{t("Ändern", "Change")}</button></div>
  {:else}
    <span class="top"><label for="{id}-name">{label}</label>{#if fits.length && !here && !perhaps}<button type="button" class="lk" onclick={() => search?.focus()}>{t("Schon bekannt?", "Known already?")}</button>{/if}</span>
    <input id="{id}-name" bind:this={search} bind:value={whom} role="combobox" aria-expanded={here && fits.length > 0} aria-controls={here && fits.length ? `${id}-fits` : undefined} aria-autocomplete="list" autocomplete="off" autocapitalize="off" spellcheck="false" onkeydown={enter} oninput={() => (here = true)} onfocus={() => (here = true)} onblur={left} />
    <div class="over" aria-live="polite" bind:this={list}>
      {#if here && fits.length}<ul class="rows fits" id="{id}-fits" role="listbox" aria-label={t("Kunden, die passen", "Customers who fit")}>{#each fits as c (c.id)}<li role="presentation"><button type="button" role="option" aria-selected="false" class="row" tabindex="-1" onkeydown={go} onblur={left} onclick={() => pick(c)}><Avatar name={c.name || c.email || c.phone || ""} size={32} /><span class="mid"><span class="cut b1">{c.name || c.email || c.phone}</span><small class="cut mute">{about(c)}</small></span></button></li>{/each}</ul>{/if}
    </div>
  {/if}
</div>

<style>
  .who {
    position: relative;
    z-index: 3;
  }
  .to {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-block: 0;
  }
  .to b {
    flex: 1;
    min-width: 0;
    font-weight: 500;
  }
  .top {
    display: flex;
    justify-content: space-between;
    gap: 8px;
  }
  .lk {
    padding: 0;
    font-size: var(--t-sm);
    font-weight: 400;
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
  .over {
    position: absolute;
    top: 100%;
    left: 0;
    width: 100%;
    min-width: min(300px, calc(100vw - 2 * var(--s5)));
  }
  .fits {
    margin-top: 6px;
    padding: 6px;
    border-radius: var(--r-md);
    background: var(--surface);
    box-shadow: var(--shadow-lg), inset 0 0 0 1px var(--edge);
  }
  .fits .row {
    width: 100%;
  }
</style>
