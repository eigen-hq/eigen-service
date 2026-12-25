<script lang="ts">
  // Ask it as a customer would, and see what they would read, where each
  // fact comes from, and whether it would leave without anyone looking.
  import { asFault, Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { api, tongue, type Tried } from "./api.ts";
  import Letter from "./Letter.svelte";

  let { hint = "" }: { hint?: string } = $props();
  let text = $state(""), was = $state(""), out = $state.raw<Tried>();
  const doing = new Doing();
  const ask = () =>
    doing.do(async () => {
      out = undefined;
      was = text.trim();
      out = await api.tryQuestion({ text: was });
    }, true);
  const says = $derived(
    !out
      ? ""
      : { answers: out.alone ? t("Das ginge gleich so raus.", "This would leave as it is.") : t("Das würde ich dir vorher zeigen.", "I would show you this first."), asks: t("Hier würde ich euch fragen:", "Here I would ask you:"), hands: t("Das müsste einer von euch tun:", "One of you would have to do this:"), outside: t("Hier würde ich jemanden fragen, der es weiß:", "Here I would ask someone who knows:"), aside: t("Das hielte ich nicht für eine Anfrage:", "I would not take this for a request:") }[out.does],
  );
</script>

<section class="card">
  <h2 class="ct"><Icon name="chat" />{t("Frag mich wie ein Kunde", "Ask me as a customer")}</h2>
  <form onsubmit={(e) => (e.preventDefault(), text.trim() && void ask())}>
    <input class="in" bind:value={text} placeholder={hint || t("Was kostet bei euch der Versand?", "What do you charge for shipping?")} aria-label={t("Probefrage", "A trial question")} />
    <button class="b l" disabled={!text.trim() || doing.now} aria-label={t("Ausprobieren", "Try it")}><span class="word">{t("Ausprobieren", "Try it")}</span><Icon name="up" /></button>
  </form>
  <div aria-live="polite">
    {#if doing.now}<div class="res think"><Mascot mood="think" size={40} /><p class="t2">{t("Ich lese nach und schreibe, wie bei einer echten Anfrage. Niemand bekommt etwas davon.", "I look it up and write, as with a real request. Nobody gets any of it.")}</p></div>
    {:else if doing.fault}<div class="res"><Fault fault={asFault(doing.fault)} small /></div>
    {:else if out}
      <div class="res">
        <p class="say"><Mascot mood={out.does === "answers" ? (out.alone ? "happy" : "neutral") : "listen"} size={32} /><span><b>{says}</b>{#if out.does === "answers" && !out.alone && out.check?.holds?.length}{" "}{out.check.holds[0]!.says}{/if}</span></p>
        {#if out.does === "answers"}
          <Letter request={0} text={out.text} check={out.check} still beside={out.ours ? ours : undefined} />
          {#if out.before}<p class="small t2">{t("Vorher sollte einer von euch nachsehen: ", "One of you should look at this first: ")}{out.before}</p>{/if}
          {#if out.besides}<p class="small t2">{t("Außerdem müsste einer von euch: ", "One of you would also have to: ")}{out.besides}</p>{/if}
        {:else}<p class="q">{out.text}</p>{#if out.why}<p class="t2">{out.why}</p>{/if}{#if out.meanwhile}<p class="small t2">{t("Bis dahin könnte die Person schon hören:", "Until then they could already hear:")}</p><p class="mean">{out.meanwhile}</p>{/if}{/if}
        <p class="small t2">{#if out.topic}{t("Thema: ", "Topic: ")}<a class="lk" href="/topics/{out.topic.id}">{out.topic.title}</a>.{" "}{/if}{out.does === "answers" && out.check?.facts.some((f) => f.state !== "open") ? t("Unterstrichenes habe ich nachgeschlagen.", "What is underlined I looked up.") : ""} {out.topic ? t("Stimmt etwas nicht, ändere das Thema oder sag es mir unten.", "If something is wrong, change the topic or tell me below.") : t("Dazu weiß ich noch nichts. Sag es mir unten in einem Satz.", "I know nothing about this yet. Tell me below in a sentence.")}</p>
      </div>
    {/if}
  </div>
</section>
{#snippet ours()}<div class="ours"><p class="small mute">{t("Das steht darin", "This is what it says")}</p><p>{out?.ours}</p></div>{/snippet}

<style>
  section {
    container: try / inline-size;
  }
  form {
    display: flex;
    gap: 8px;
  }
  .in {
    flex: 1;
    min-width: 0;
    min-height: 44px;
  }
  form .b {
    height: 44px;
  }
  .res {
    display: grid;
    gap: 14px;
    margin-top: var(--s4);
  }
  .think,
  .say {
    display: flex;
    align-items: center;
    gap: 12px;
    line-height: 1.45;
  }
  .mean {
    white-space: pre-line;
    line-height: 1.55;
  }
  .q {
    font-size: var(--t-title);
    font-weight: 600;
    line-height: 1.3;
  }
  .ours {
    padding: 16px 18px;
    color: var(--t2);
    line-height: 1.6;
    white-space: pre-line;
  }
  @container try (max-width: 420px) {
    form .b {
      width: 44px;
      padding: 0;
      justify-content: center;
    }
    .word {
      display: none;
    }
  }
</style>
