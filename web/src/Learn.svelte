<script lang="ts">
  // Something the agent should know, in a sentence: what it is about names itself. Where that is there already, it goes there.
  import { Doing, go, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Topic } from "./api.ts";
  import Then from "./Then.svelte";

  let { topics, onclose }: { topics: Topic[]; onclose: () => void } = $props();
  const f = $state({ title: "" });
  const said = new Said(f, (x) => api.readForm({ form: "topic", ...x }));
  const there = $derived(topics.find((x) => x.title.toLowerCase() === f.title.trim().toLowerCase()));
  let asked = $state(false);
  const doing = new Doing();
  const keep = (form: HTMLFormElement) =>
    doing.do(async () => {
      await said.done();
      const tell_ = said.words.trim();
      if (!tell_ && !f.title.trim()) return void ((asked = true), form.querySelector("textarea")?.focus());
      if (!f.title.trim()) return void ((asked = true), form.querySelector("input")?.focus());
      // A text nobody said yes to yet is read first: it is not said along with this.
      const x = there ? await api.changeTopic({ topic: there.id, tell: [there.tell, tell_].filter(Boolean).join("\n"), released: there.released || !there.tell }) : await api.changeTopic({ title: f.title.trim(), tell: tell_, released: !!tell_ || undefined });
      onclose();
      if (there) tell(t(`Steht jetzt bei „${there.title}“.`, `It now stands under “${there.title}”.`), { undo: true });
      go(`/topics/${x.id}`);
    }, true);
</script>

<Sheet title={t("Was soll ich wissen?", "What should I know?")} {onclose}>
  <form id="topic" class="form" novalidate onsubmit={(e) => (e.preventDefault(), void keep(e.currentTarget))}>
    <Say {said} label={t("Was darf ich Kunden sagen?", "What may I tell customers?")} hint={t("Gutscheine gibt es im Laden und per Mail, ab 10 Euro. Sie gelten drei Jahre.", "Vouchers are sold in the shop and by mail, from 10 euros. They are valid for three years.")} />
    <label class="field"><span>{t("Wonach fragen Kunden?", "What do customers ask about?")}</span><input bind:value={f.title} autocomplete="off" aria-invalid={asked && !f.title.trim()} /></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <Then missing={!asked ? "" : !said.words.trim() && !f.title.trim() ? t("Ein Satz genügt.", "One sentence is enough.") : !f.title.trim() ? t("Worum geht es darin? Ein Wort genügt.", "What is it about? One word is enough.") : ""}>
      {#if there}{there.released || !there.tell ? t(`„${there.title}“ gibt es schon. Ich schreibe es dort dazu und sage es ab sofort allen, die danach fragen.`, `“${there.title}” is there already. I add it there and tell it everyone who asks about it from now on.`) : t(`„${there.title}“ gibt es schon, und dort fehlt noch dein Ja. Ich schreibe es dazu, und du liest es im Ganzen.`, `“${there.title}” is there already and still waits for your yes. I add it, and you read it as a whole.`)}
      {:else if f.title.trim() && !said.words.trim()}{t(`Dann gibt es das Thema „${f.title.trim()}“. Was gilt, sagst du mir dort.`, `Then there is a topic “${f.title.trim()}”. What holds you tell me there.`)}
      {:else}{t("Ab sofort sage ich das allen, die danach fragen. Schreib einfach auf, was stimmt, den Ton treffe ich selbst.", "From now on I tell this everyone who asks about it. Just write down what is true, I find the tone myself.")}{/if}
    </Then>
    <button class="b p l" form="topic" disabled={doing.now}>{t("Merken", "Keep it")}</button><button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>
  {/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    gap: 14px;
  }
</style>
