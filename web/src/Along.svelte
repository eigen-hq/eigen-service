<script lang="ts">
  // What goes along with the answers on a topic: the return form, the manual.
  // Given once, the agent sends it to whoever needs it.
  import { Doing, t, tell, upload, view, type Seen } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "./api.ts";

  let { topic, files, shown = false, done }: { topic: number; files: Seen[]; /** The page for customers hands them out, too. */ shown?: boolean; done: () => unknown } = $props();
  const doing = new Doing();
  let picker = $state<HTMLInputElement>(), over = $state(false);
  const keep = (ids: number[], did: string) => doing.do(async () => (await api.changeTopic({ topic, files: ids }), tell(did, { undo: true }), await done()), true);
  const give = (l: Iterable<File> | null | undefined) => {
    const all = [...(l ?? [])];
    if (all.length)
      void doing.do(async () => {
        const ids = files.map((f) => f.id);
        for (const f of all) ids.push((await upload(f)).id);
        await api.changeTopic({ topic, files: ids });
        tell(all.length === 1 ? t(`„${all[0]!.name}“ geht ab jetzt mit, wo es hilft.`, `“${all[0]!.name}” goes along from now on where it helps.`) : t(`${all.length} Dateien gehen ab jetzt mit, wo sie helfen.`, `${all.length} files go along from now on where they help.`), { undo: true });
        await done();
      }, true);
  };
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="a" class:over ondragover={(e) => (e.preventDefault(), e.stopPropagation(), (over = true))} ondragleave={() => (over = false)} ondrop={(e) => (e.preventDefault(), e.stopPropagation(), (over = false), give(e.dataTransfer?.files))}>
  <div class="top">
    <div>
      <p class="b1" id="along">{t("Das geht mit", "This goes along")}</p>
      <p class="small t2">{files.length ? (shown ? t("Ich hänge es an, wo es hilft. Auf eurer Seite für Kunden steht es auch.", "I attach it where it helps. It stands on your page for customers, too.") : t("Ich hänge es an, wo es hilft.", "I attach it where it helps.")) : t("Ein Formular, eine Anleitung, eine Größentabelle: einmal hier, und ich schicke es jedem mit, der es braucht.", "A form, a manual, a size chart: once here, and I send it along to everyone who needs it.")}</p>
    </div>
    <button type="button" class="b sm" disabled={doing.now} onclick={() => picker?.click()}><Icon name="clip" size={14} />{t("Datei geben", "Give a file")}</button>
    <input type="file" multiple hidden bind:this={picker} accept="image/*,.pdf,.docx,.xlsx,.odt,.ods,.txt,.csv,video/*" onchange={(e) => (give(e.currentTarget.files), (e.currentTarget.value = ""))} />
  </div>
  {#if files.length}
    <ul aria-labelledby="along">
      {#each files as f (f.id)}
        <li><button type="button" class="name" onclick={() => view(f, files)}><Icon name="clip" size={14} /><span class="cut">{f.name}</span></button><button type="button" class="x" disabled={doing.now} aria-label={t(`„${f.name}“ nicht mehr mitschicken`, `No longer send “${f.name}” along`)} onclick={() => keep(files.filter((o) => o.id !== f.id).map((o) => o.id), t("Geht nicht mehr mit.", "It no longer goes along."))}><Icon name="x" size={12} /></button></li>
      {/each}
    </ul>
  {/if}
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
</div>

<style>
  .a {
    display: grid;
    gap: 12px;
    margin-top: 16px;
    line-height: 1.45;
  }
  /* A line of its own, so nobody takes it for the edge of what stands below it. */
  .a::before {
    content: "";
    height: 1px;
    background: var(--hl);
  }
  .over {
    outline: 2px dashed var(--mute);
    outline-offset: 8px;
    border-radius: var(--r-md);
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 16px;
  }
  .top > div {
    flex: 1 1 55%;
  }
  .b1 {
    font-weight: 500;
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  li {
    display: flex;
    align-items: center;
    min-width: 0;
    max-width: 100%;
    border-radius: 18px;
    background: var(--tint2);
  }
  li button {
    border: 0;
    background: none;
    color: inherit;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    min-height: 36px;
    padding: 0 4px 0 14px;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .name:hover .cut {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .x {
    display: grid;
    flex: none;
    place-items: center;
    width: 36px;
    height: 36px;
    padding: 0;
    border-radius: 50%;
  }
</style>
