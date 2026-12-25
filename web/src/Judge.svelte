<script lang="ts">
  // A person's verdict on an answer that left alone. "Not right" asks what is,
  // so the customer gets it put right and the next one a better answer.
  import { asFault, Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { tick } from "svelte";
  import { api } from "./api.ts";

  let { message, name, small = false, done }: { message: number; name: string; /** Below a message, not on its own. */ small?: boolean; done: () => unknown } = $props();
  let wrong = $state(false), say = $state(""), field = $state<HTMLTextAreaElement>();
  const doing = new Doing();
  const right = () => doing.do(async () => (await api.judgeAnswer({ message, right: true }), tell(t("Danke. Gut zu wissen.", "Thank you. Good to know."), { undo: true }), await done()), true);
  const not = (correct: boolean) =>
    doing.do(async () => {
      await api.judgeAnswer({ message, right: false, say: say.trim() || undefined, correct: correct || undefined });
      tell(
        correct
          ? t(`Danke. Ich schreibe ${first(name)}, was stimmt, und du liest es vorher. Das gilt jetzt wieder für jede Antwort zu diesem Thema.`, `Thank you. I am writing ${first(name)} what is right, and you read it first. The same goes for every answer on this topic again.`)
          : say.trim()
            ? t("Danke, das merke ich mir. Bei diesem Thema frage ich dich jetzt wieder vorher.", "Thank you, I keep that in mind. On this topic I ask you first again.")
            : t("Danke. Bei diesem Thema frage ich dich jetzt wieder vorher.", "Thank you. On this topic I ask you first again."),
        { undo: true },
      );
      wrong = false;
      await done();
    }, true);
  const ask = () => ((wrong = true), void tick().then(() => field?.focus()));
</script>

<div class="judge" class:small>
  {#if !wrong}
    <div class="acts">
      <button class="b" class:p={!small} class:sm={small} disabled={doing.now} onclick={right}><Icon name="check" size={14} />{t("Passt", "It is right")}</button>
      <button class="b" class:sm={small} disabled={doing.now} onclick={ask}>{t("Passt nicht", "Not right")}</button>
    </div>
  {:else}
    <label class="field"><span>{t("Was stimmt stattdessen?", "What is right instead?")}</span><textarea bind:this={field} bind:value={say} rows="2" placeholder={t("Ein Satz genügt mir", "One sentence is enough")} onkeydown={(e) => e.key === "Escape" && (wrong = false)}></textarea></label>
    <div class="acts">
      <button class="b p" class:sm={small} disabled={doing.now || !say.trim()} onclick={() => not(true)}>{t(`${first(name)} schreiben, was stimmt`, `Tell ${first(name)} what is right`)}</button>
      <button class="b" class:sm={small} disabled={doing.now} onclick={() => not(false)}>{say.trim() ? t("Nur merken", "Only keep it in mind") : t("Nur wieder vorher fragen", "Only ask first again")}</button>
      <button class="b" class:sm={small} onclick={() => (wrong = false)}>{t("Abbrechen", "Cancel")}</button>
    </div>
  {/if}
  {#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}
</div>

<style>
  .judge {
    display: grid;
    gap: 12px;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  textarea {
    min-height: 64px;
  }
</style>
