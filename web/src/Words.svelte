<script lang="ts">
  // A step whose title says it all: only the words that go out stand below,
  // and until when they hold. A yes to a topic is one to what it says.
  import { day, t, type Proposal } from "@cell/app";
  import { api, type Topic } from "./api.ts";
  import Attached from "./Attached.svelte";
  import Change from "./Change.svelte";
  let { p, input, done }: { p: Proposal; input: Record<string, any>; change: (x: Record<string, any>) => void; done?: boolean } = $props();
  // What changes about how we answer, each by the name it has on the page.
  const named: Record<string, string> = { voice: t("So schreibe ich", "How I write"), about: t("Das macht ihr", "What you do"), hello: t("Begrüßung auf der Seite", "Greeting on the page"), website: t("Website", "Website"), name: t("So heißt ihr", "What you are called"), phone: t("Telefon auf der Seite", "Phone on the page"), color: t("Farbe der Seite", "Color of the page"), imprint: t("Impressum", "Imprint"), privacy: t("Datenschutzerklärung", "Privacy notice") };
  const set = $derived(Object.entries(named).filter(([k]) => typeof input[k] === "string"));
  const changes = $derived(["keep", "renew", "changeTopic"].includes(p.kind));
  const about = $derived(p.op === "trustTopic" || p.op === "showTopic" || changes ? Number(input.topic ?? 0) : 0);
  let topic = $state.raw<Topic>();
  $effect(() => {
    if (about && !done) void api.getTopic({ topic: about }).then((x) => (topic = x), () => {});
  });
</script>

{#if topic?.tell && !changes}<div class="n"><p class="small t2">{t("Das würde ich sagen:", "I would say this:")}</p><p class="w">{topic.tell}</p>{#if topic.files?.length}<Attached files={topic.files} small />{/if}</div>{/if}
{#if changes}<Change {input} {topic} />{/if}
{#each [input.text, input.say] as x, i (i)}{#if x && !p.title.includes(x)}<p class="w">{x}</p>{/if}{/each}
{#each set as [k, name] (k)}<div class="n"><p class="small t2">{name}</p><p class="w">{input[k] || t("wird leer", "becomes empty")}</p></div>{/each}
{#if Array.isArray(input.never)}<div class="n"><p class="small t2">{t("Nie allein, wenn es darum geht", "Never alone when it is about")}</p><p class="w">{input.never.join(", ") || t("wird leer", "becomes empty")}</p></div>{/if}
{#if typeof input.page === "boolean"}<p>{input.page ? t("Die Seite für Kunden geht auf.", "The page for customers opens.") : t("Die Seite für Kunden geht zu.", "The page for customers closes.")}</p>{/if}
{#if input.starts || input.ends}<p class="small t2">{input.starts ? t(`Ab ${day(input.starts)}`, `From ${day(input.starts)}`) : t("Ab sofort", "From now on")}{input.ends ? t(`, bis ${day(input.ends)}`, ` until ${day(input.ends)}`) : ""}.</p>{/if}

<style>
  .n {
    display: grid;
    gap: 2px;
  }
  .w {
    overflow-wrap: anywhere;
    white-space: pre-wrap;
    line-height: 1.5;
  }
</style>
