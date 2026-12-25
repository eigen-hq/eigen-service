<script lang="ts">
  // The answer somebody gets before their data goes: in our own tone, from the address they wrote to (S-96).
  import { data, first, t } from "@cell/app";
  import { api } from "./api.ts";

  let { customer }: { customer: number } = $props();
  const words = data(() => api.partingWords({ customer }));
  const v = $derived(words.value), name = $derived(first(v?.name ?? ""));
  let turned = $state<boolean>(), own = $state<string>();
  const on = $derived(turned ?? !!v?.asked), text = $derived(own ?? v?.text ?? "");
  const id = $props.id();

  /** Sends it, then deletes; when that does not work, the answer comes back: it would say what is not so. */
  export async function before(erase: () => Promise<unknown>) {
    const sent = on && v?.request && text.trim() ? await api.sendAnswer({ request: v.request, text }) : undefined;
    try {
      return await erase();
    } catch (e) {
      if (sent) await api.recallAnswer({ message: sent.message }).catch(() => {}); // it has left already
      throw e;
    }
  }
</script>

{#if v?.text}
  <section>
    <div class="line"><h3 {id}>{t(`${name} vorher antworten`, `Answer ${name} first`)}</h3><button type="button" class="sw" role="switch" aria-checked={on} aria-labelledby={id} onclick={() => (turned = !on)}></button></div>
    <p class="t2 small">{v.asked ? t(`${name} hat darum gebeten und muss binnen eines Monats davon hören.`, `${name} asked for it and has to hear of it within a month.`) : t(`${name} hat nicht darum gebeten. Schreib nur, wenn du es sagen willst.`, `${name} did not ask for it. Write only if you want to say it.`)}</p>
    {#if on}
      <textarea class="in" aria-label={t("Die Antwort", "The answer")} rows="4" value={text} oninput={(e) => (own = e.currentTarget.value)}></textarea>
      <p class="mute small">{t(`Geht an ${v.to}, bevor ich lösche.`, `Goes to ${v.to} before I delete.`)}</p>
    {/if}
  </section>
{/if}

<style>
  section {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
    margin-top: var(--s5);
  }
  .line {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  h3 {
    font-size: var(--t-body);
    font-weight: 600;
  }
  textarea {
    field-sizing: content;
    line-height: 1.5;
  }
</style>
