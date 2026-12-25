<script lang="ts">
  // How the page looks to customers, by day and by night, and the two things one may want otherwise: the
  // logo and the color. Both come from the company's website by themselves.
  import { asFault, Doing, t, tell, upload } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "./api.ts";
  import Logo from "./Logo.svelte";
  import { wear } from "./wear.ts";

  type House = Awaited<ReturnType<typeof api.getHouse>>;
  let { house: h, name, again }: { house: House; name: string; again: () => unknown } = $props();
  const doing = new Doing();
  let picker = $state<HTMLInputElement>(), trying = $state("");
  const color = $derived(trying || h.brand.color || "");
  const tones = $derived([false, true].map((dark) => ({ dark, style: Object.entries(wear(color, dark).vars).map(([k, v]) => `${k}:${v}`).join(";") })));
  const save = (x: { color?: string; logo?: number }) =>
    doing.do(async () => {
      await api.changeHouse(x);
      tell(t("So sehen es Kunden jetzt.", "This is what customers see now."), { undo: true });
      await again();
      trying = "";
    }, true);
  const put = (f: File | undefined) => f && doing.do(async () => void (await api.changeHouse({ logo: (await upload(f)).id }), tell(t("Das ist jetzt euer Logo dort.", "This is your logo there now."), { undo: true }), await again()), true);
  const from = $derived(
    h.brand.from === "own" ? t("Das Logo habt ihr hier eingesetzt.", "You put in the logo here.") : h.brand.from === "site" ? (h.color ? t("Das Logo ist von eurer Website, die Farbe habt ihr gewählt.", "The logo is from your website, you chose the color.") : t("Logo und Farbe habe ich von eurer Website.", "I took the logo and the color from your website.")) : h.website && !h.brand.seen ? t("Auf eurer Website habe ich noch nicht nach dem Logo gesehen. Hast du es zur Hand, setz es gleich ein.", "I have not looked for the logo on your website yet. If you have it at hand, put it in right away.") : h.website ? t("Auf eurer Website fand ich kein Logo, das groß genug ist. Setz gern eures ein.", "On your website I found no logo that is large enough. You are welcome to put yours in.") : t("Nenn mir oben eure Website, dann sehe ich dort nach Logo und Farbe. Oder setz beides hier ein.", "Tell me your website above, and I look there for the logo and the color. Or put both in here."),
  );
</script>

<div class="face">
  <div class="looks">
    {#each tones as x (x.dark)}
      <div class="mini" style={x.style} style:color-scheme={x.dark ? "dark" : "light"} role="img" aria-label={x.dark ? t("Die Seite am Abend, dunkel", "The page in the evening, dark") : t("Die Seite am Tag, hell", "The page by day, light")}>
        <div class="top"><Logo {name} src={h.brand.logo} pale={h.brand.pale} size={24} /></div>
        <p class="say">{h.hello || t("Wie können wir helfen?", "How can we help?")}</p>
        <div class="box"><span class="b p">{t("Weiter", "Next")}</span></div>
      </div>
    {/each}
  </div>
  <div class="with">
    <p class="small t2">{from} {t("Den Knopf auf eurer Website färbe ich genauso.", "I color the button on your website the same way.")}</p>
    <div class="acts">
      <label class="b pick"><input type="color" value={color || "#101012"} oninput={(e) => (trying = e.currentTarget.value)} onchange={(e) => save({ color: e.currentTarget.value })} /><span>{t("Farbe", "Color")}</span></label>
      <button class="b" disabled={doing.now} onclick={() => picker?.click()}><Icon name="clip" size={14} />{h.brand.logo ? t("Anderes Logo", "Another logo") : t("Logo einsetzen", "Put in a logo")}</button>
      <input type="file" hidden accept="image/png,image/jpeg,image/webp,image/svg+xml,image/gif" bind:this={picker} onchange={(e) => (put(e.currentTarget.files?.[0]), (e.currentTarget.value = ""))} />
      {#if h.color && h.brand.logo}<button class="b q" disabled={doing.now} onclick={() => save({ color: "" })}>{t("Farbe wie im Logo", "Color as in the logo")}</button>{/if}
      {#if h.logo && h.website}<button class="b q" disabled={doing.now} onclick={() => save({ logo: 0 })}>{t("Logo der Website", "The website's logo")}</button>{/if}
      {#if h.brand.color}<button class="b q" disabled={doing.now} onclick={() => save({ color: "none" })}>{t("Lieber schwarz und weiß", "Rather black and white")}</button>{/if}
    </div>
  </div>
</div>
{#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}

<style>
  .face {
    display: grid;
    grid-template-columns: minmax(0, 480px) minmax(0, 1fr);
    align-items: center;
    gap: 16px 24px;
  }
  .looks {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .mini {
    display: grid;
    gap: 10px;
    padding: 14px;
    border-radius: var(--r-md);
    background: radial-gradient(120% 90% at 0 0, color-mix(in oklch, var(--a1) 26%, transparent), transparent 70%), radial-gradient(90% 80% at 100% 0, color-mix(in oklch, var(--a3) 20%, transparent), transparent 70%), var(--bg-page);
    box-shadow: 0 0 0 1px var(--hl);
    color: var(--ink);
  }
  .top {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    font-size: var(--t-cap);
  }
  .say {
    font-size: 1.0625rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.15;
    overflow-wrap: anywhere;
  }
  .box {
    display: flex;
    justify-content: flex-end;
    padding: 8px;
    border-radius: 10px;
    background: color-mix(in oklch, var(--ink) 7%, transparent);
  }
  .box .b {
    height: 26px;
    padding: 0 12px;
    font-size: var(--t-cap);
  }
  .with {
    display: grid;
    gap: 12px;
  }
  .with .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 12px;
  }
  .pick {
    cursor: pointer;
  }
  .pick input {
    width: 18px;
    height: 18px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    cursor: pointer;
  }
  .pick input::-webkit-color-swatch-wrapper {
    padding: 0;
  }
  .pick input::-webkit-color-swatch {
    border: 1px solid var(--hl3);
    border-radius: 50%;
  }
  .pick:focus-within {
    outline: 2px solid var(--ink);
    outline-offset: 2px;
  }
  @media (max-width: 900px) {
    .face {
      grid-template-columns: minmax(0, 480px);
    }
  }
</style>
