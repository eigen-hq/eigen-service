<script lang="ts">
  // The example can be looked at as each of its people: what is Tom's stands on Tom's page only.
  import { data, Doing, Fault as Broken, t, team, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";

  let { me, onclose }: { me: Me; onclose: () => void } = $props();
  const people = data(team);
  const doing = new Doing();
  const be = (sub: string) =>
    doing.do(async () => {
      const r = await fetch(`/auth/as/${encodeURIComponent(sub)}`, { method: "POST" });
      if (!r.ok) throw new Broken({ code: "away", error: t("Das ging gerade nicht.", "That did not work just now."), detail: "", next: t("Versuch es gleich noch einmal.", "Try again in a moment.") });
      location.href = "/";
    }, true);
</script>

<Sheet title={t("Als wen siehst du dich um?", "Whose eyes do you look with?")} {onclose}>
  <p class="t2">{t("Im Beispiel kannst du jeder aus dem Laden sein. Was bei jemandem liegt, sieht nur diese Person auf Heute.", "In the example you can be anyone from the shop. What lies with somebody only they see on Today.")}</p>
  <ul class="rows">
    {#each people.value ?? [] as p (p.sub)}
      <li><button class="row" aria-current={p.sub === me.person.sub} disabled={doing.now} onclick={() => (p.sub === me.person.sub ? onclose() : be(p.sub))}><Avatar name={p.name} size={36} /><span class="mid"><span class="cut b1">{p.name}</span><small class="mute">{p.sub === me.person.sub ? t("Das bist du gerade", "This is you right now") : p.admin ? t("Leitet den Laden", "Runs the shop") : t("Arbeitet mit", "Works there")}</small></span></button></li>
    {/each}
  </ul>
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  {#snippet foot()}<a class="b l" href="/settings" onclick={onclose}>{t("Einstellungen", "Settings")}</a>{/snippet}
</Sheet>

<style>
  .rows {
    margin-top: var(--s3);
  }
  small {
    display: block;
    font-size: var(--t-sm);
  }
</style>
