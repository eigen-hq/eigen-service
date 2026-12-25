<script lang="ts">
  // What a company tells its customers mostly stands in some file already.
  // Handed over here, it becomes topics.
  import { ago, data, Doing, t, tell, upload, view } from "@cell/app";
  import Drop from "@cell/app/Drop.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, cameOf } from "./api.ts";
  let { list = false, done }: { /** With what was read before. */ list?: boolean; done?: () => unknown } = $props();
  const read = data(() => (list ? api.listSources() : Promise.resolve({ sources: [], topics: 0 })), ["source"]);
  const files = $derived(read.value?.sources.filter((x) => !x.url) ?? []);
  const doing = new Doing();
  const give = async ({ file }: { file?: File }) => {
    if (!file) return;
    const up = await upload(file);
    await api.readDocument({ file: up.id });
    await done?.();
  };
  let gone = $state(0);
  const forget = (id: number) => doing.do(async () => (await api.forgetSource({ source: id }), (gone = 0), tell(t("Gelöscht. Die Themen bleiben.", "Deleted. The topics stay.")), await read.again()), true);
</script>

<Drop
  title={t("Gib mir, was ihr schon habt", "Give me what you already have")}
  says={t("Preisliste, Versandbedingungen, eine Seite mit Fragen und Antworten: als PDF, Word, Excel, Text oder Foto. Ich mache Themen daraus, und du bestätigst sie.", "A price list, shipping terms, a page of questions and answers: as PDF, Word, Excel, text or a photo. I make topics of it, and you confirm them.")}
  accept=".pdf,.docx,.pptx,.xlsx,.xls,.ods,.csv,.txt,.md,.png,.jpg,.jpeg,.webp"
  busy={t("Ich sehe es mir an", "I am looking at it")}
  rows=""
  read={give}
/>
{#if files.length}
  <div class="old">
    <h3 class="b1">{t("Das habe ich gelesen", "What I have read")}</h3>
    <ul class="rows">
      {#each files as x (x.id)}
        <li class="row">
          <Icon name="clip" size={16} />
          <span class="mid">{#if x.file}<button class="lk cut" onclick={() => view({ id: x.file!, name: x.name, mime: x.mime })}>{x.name}</button>{:else}<span class="cut b1">{x.name}</span>{/if}<small class="mute">{ago(x.at)}, {cameOf(x)}</small></span>
          {#if gone === x.id}<button class="b sm" disabled={doing.now} onclick={() => forget(x.id)}>{t("Wirklich löschen", "Really delete")}</button><button class="b sm" onclick={() => (gone = 0)}>{t("Behalten", "Keep")}</button>
          {:else}<button class="b sm" aria-label={t(`„${x.name}“ löschen`, `Delete “${x.name}”`)} onclick={() => (gone = x.id)}>{t("Löschen", "Delete")}</button>{/if}
        </li>
      {/each}
    </ul>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
{/if}

<style>
  .old {
    margin-top: var(--s4);
  }
  .row {
    gap: 12px;
  }
  .mid {
    display: grid;
    flex: 1;
    min-width: 0;
    justify-items: start;
  }
  .mid .cut {
    max-width: 100%;
  }
</style>
