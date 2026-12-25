<script lang="ts">
  // Someone should hear something they did not ask about. A sentence is
  // enough: the agent writes the mail, and shows it before it leaves.
  import { Doing, go, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "./api.ts";
  import Whom, { type Known } from "./Whom.svelte";

  let { onclose }: { onclose: () => void } = $props();
  let whom = $state(""), name = $state(""), say = $state("");
  let to = $state.raw<Known>();
  let field = $state<HTMLTextAreaElement>();
  const address = $derived(/^\S+@\S+\.\S+$/.test(whom.trim()) ? whom.trim() : "");
  const ready = $derived(!!say.trim() && (!!to || !!address));
  const doing = new Doing();
  const write = () =>
    doing.do(async () => {
      const r = await api.writeFirst({ ...(to ? { customer: to.id } : { email: address, name: name.trim() }), say: say.trim() });
      onclose();
      tell(t("Ich schreibe die Nachricht. Raus geht sie erst mit deinem Ja.", "I am writing the message. It leaves only with your yes."));
      go(`/requests/${r.id}`);
    }, true);
</script>

<Sheet title={t("Wem soll ich schreiben?", "Whom shall I write to?")} {onclose}>
  <form id="begin" class="form" onsubmit={(e) => (e.preventDefault(), ready && void write())}>
    <Whom bind:to bind:whom mail label={t("Name oder Mailadresse", "Name or mail address")} picked={() => field?.focus()} away={onclose}
      belongs={{ ask: t("Gehört es dazu?", "Does it belong to that?"), go: t("Dann dort schreiben", "Then write there") }}
      none={t("Den Namen kenne ich noch nicht. Mit einer Mailadresse geht es trotzdem.", "I do not know that name yet. With a mail address it works all the same.")} />
    {#if !to && address}<label class="field"><span>{t("Wie heißt der Mensch dort?", "What is their name?")}</span><input bind:value={name} autocomplete="off" placeholder={t("Für die Anrede, wenn du es weißt", "For the greeting, if you know it")} /></label>{/if}
    <label class="field"><span>{t("Was soll darin stehen?", "What should it say?")}</span><textarea bind:this={field} bind:value={say} onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && ready && (e.preventDefault(), void write())} placeholder={t("Das Rad ist fertig, abholen geht heute bis 18 Uhr. Die Bremsen haben wir auch gemacht, zusammen 89 Euro.", "The bike is ready, to be picked up today until 6 pm. We did the brakes too, 89 euros in all.")}></textarea></label>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form="begin" disabled={!ready || doing.now}>{t("Schreib die Nachricht", "Write the message")}</button><button class="b l" onclick={onclose}>{t("Abbrechen", "Cancel")}</button>{/snippet}
</Sheet>

<style>
  .form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }
</style>
