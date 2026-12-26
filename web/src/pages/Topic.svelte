<script lang="ts">
  // One topic: may it answer alone, what it tells, what it learned, and
  // what would make the question go away.
  import { ago, data, day, Doing, first, go, num, onDay, sinceDay, t, talk, tell, undo, view } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { untrack } from "svelte";
  import { api, live, over, turning } from "../api.ts";
  import { MediaQuery } from "svelte/reactivity";
  import { unsent } from "../kept.ts";
  import Spell from "../Spell.svelte";
  import Still from "../Still.svelte";
  import Along from "../Along.svelte";
  import Try from "../Try.svelte";

  let { id }: { id: number } = $props();
  const topic = data(() => api.getTopic({ topic: id }), ["topic", "lesson", "message"]);
  const lately = data(() => api.findRequests({ topic: id, limit: 8 }), live);
  const all = data(() => api.listTopics(), ["topic"]);
  const x = $derived(topic.value);
  $effect(() => {
    talk.ref = `topic/${id}`;
    return () => (talk.ref = "");
  });
  // What one is writing stays, whatever else changes meanwhile.
  let says = $state(""), how = $state(""), title = $state(""), was = "";
  $effect(() => {
    const now = x && JSON.stringify([x.tell, x.how, x.title]);
    if (!now || now === was) return;
    // Half a sentence from before is there again, unless the topic has changed since.
    const half = unsent.get<{ was: string; says: string; how: string }>(`topic/${id}`), same = half?.was === now;
    untrack(() => ((was = now), (says = same ? half!.says : x!.tell), (how = same ? half!.how : (x!.how ?? "")), (title = x!.title)));
  });
  const dirty = $derived(!!x && (says !== x.tell || how !== (x.how ?? "")));
  $effect(() => {
    if (dirty) unsent.put(`topic/${id}`, { was, says, how });
    else if (x) unsent.drop(`topic/${id}`);
  });
  // On a phone what one looks up while a customer waits stands first; who answers comes after it.
  const phone = new MediaQuery("max-width: 720px");
  const asks = $derived(!!x?.released && !!x.tell && !x.alone && x.inARow >= x.needed);
  const doing = new Doing();
  let field = $state<HTMLTextAreaElement>();
  let still = $state<Still>();
  let also = $state<number[]>([]); // where the old price goes along with it
  const keep = $derived(dirty && says !== x?.tell && also.length ? (also.length === 1 ? t("An beiden Stellen merken", "Keep it in both places") : t(`An allen ${num(also.length + 1)} Stellen merken`, `Keep it in all ${num(also.length + 1)} places`)) : t("Merken", "Keep it"));
  const save = () =>
    doing.do(async () => {
      if (await still?.unseen()) return;
      const now = await api.changeTopic({ topic: id, tell: says, how, released: !!says.trim() || undefined, also: says !== x?.tell ? also : [] });
      tell(turning(now) ? `${t("Gemerkt.", "Kept in mind.")} ${turning(now)}` : t("Gemerkt. Gilt ab der nächsten Antwort.", "Kept in mind. It counts from the next answer on."), { undo: true });
      await topic.again();
    }, true);
  const confirm = () => doing.do(async () => (await api.changeTopic({ topic: id, released: true }), await topic.again()), true);
  const trust = (alone: boolean) =>
    doing.do(async () => {
      await (alone ? api.trustTopic : api.askFirst)({ topic: id });
      await topic.again();
    }, true);
  // On the page where customers ask, they find the answer before they write.
  const house = data(() => api.getHouse(), ["house"]);
  const show = (on: boolean) => doing.do(async () => (await (on ? api.showTopic : api.hideTopic)({ topic: id }), tell(on ? t("Steht jetzt auf eurer Seite.", "It is on your page now.") : t("Steht nicht mehr auf eurer Seite.", "It is off your page."), { undo: true }), await topic.again()), true);
  const rename = () => title.trim() && title !== x?.title && doing.do(async () => (await api.changeTopic({ topic: id, title: title.trim() }), await topic.again()));
  let merging = $state(false), into = $state(0);
  const goal = $derived(all.value?.topics.find((o) => o.id === into));
  const merge = () => doing.do(async () => (await api.mergeTopics({ from: id, into }), tell(t("Zusammengelegt.", "Merged."), { undo: true }), go(`/topics/${into}`, true)), true);
  const remove = () => doing.do(async () => (await api.removeTopic({ topic: id }), tell(t("Thema entfernt.", "Topic removed."), { undo: true }), go("/topics", true)));
  const ended = () => doing.do(async () => (await api.endCause({ topic: id }), tell(t("Gut. In zwei Wochen sage ich dir, ob weniger fragen.", "Good. In two weeks I'll tell you whether fewer people ask."), { undo: true }), await topic.again()), true);
  const ahead = (at: string) => new Date(+new Date(at) + 14 * 864e5).toISOString();
  const top = $derived(Math.max(1, ...(x?.weeks ?? [])));
  const from = $derived(!x ? "" : ({ mail: t("Aus euren alten Antworten gelesen", "Read in your old answers"), website: t("Von eurer Website gelesen", "Read on your website"), document: t("Aus einem Dokument gelesen", "Read in a document"), answer: t("Aus einer Antwort gelernt", "Learned from an answer"), person: t("Von euch geschrieben", "Written by you") } as Record<string, string>)[x.origin ?? ""] ?? "");
</script>

<div class="page">
  {#if topic.fault && !x}<section class="card"><Fault fault={topic.fault}><a class="b p" href="/topics">{t("Zu allen Themen", "To all topics")}</a></Fault></section>
  {:else if !x}<div class="wait" style:height="420px"></div>
  {:else}
    <header class="head">
      <h1 class="vh">{x.title}</h1>
      <div class="line"><input class="headline long name" bind:value={title} aria-label={t("Name des Themas", "The topic's name")} onblur={rename} onkeydown={(e) => e.key === "Enter" && e.currentTarget.blur()} /><Menu label={t("Mehr", "More")} items={[{ label: t("Mit einem anderen zusammenlegen", "Merge with another"), press: () => (merging = true) }, "-", { label: t("Thema entfernen", "Remove the topic"), bad: true, press: remove }]}><Icon name="dots" size={16} /></Menu></div>
      <p class="lead">{x.covers}</p>
    </header>

    {#snippet alone()}
    {#if asks}
      <section class="card ready call"><Mascot mood="happy" size={52} /><div class="grow"><h2 class="t-title">{t("Darf ich das allein?", "May I do this alone?")}</h2><p class="t2">{t(`Die letzten ${num(x.inARow)} Antworten gingen unverändert raus. Unfälle, Beschwerden, Geld zurück, Kündigungen, Rechtliches und was ich nicht belegen kann, kommen trotzdem zu dir.`, `The last ${num(x.inARow)} answers went out unchanged. Accidents, complaints, money back, cancellations, legal matters and what I cannot trace still come to you.`)}</p></div><button class="b p l" disabled={doing.now} onclick={() => trust(true)}><Icon name="check" size={14} />{t("Ja, mach das allein", "Yes, do it by yourself")}</button><button class="b l" disabled={doing.now} onclick={() => trust(false)}>{t("Zeig mir weiter jede", "Keep showing me each")}</button></section>
    {:else}
      <section class="card call" class:ready={x.alone}>
        <Mascot mood={x.alone ? "happy" : "listen"} size={52} />
        <div class="grow">
          <h2 class="t-title">{x.alone ? t("Das beantworte ich allein.", "I answer this by myself.") : t("Hier zeige ich dir jede Antwort vorher.", "Here I show you each answer first.")}</h2>
          <p class="t2">{x.alone ? t(`${sinceDay(x.aloneAt!).replace(/^s/, "S")}. Unfälle, Beschwerden, Geld zurück, Kündigungen, Rechtliches und was ich nicht belegen kann, kommen trotzdem zu dir.`, `Since ${day(x.aloneAt!)}. Accidents, complaints, money back, cancellations, legal matters and what I cannot trace still come to you.`) : x.inARow ? t(`Gehen noch ${num(x.needed - x.inARow)} Antworten unverändert raus, frage ich dich, ob ich das Thema übernehmen darf.`, `Once ${num(x.needed - x.inARow)} more answers leave unchanged, I ask you whether I may take the topic on.`) : t(`Gehen ${num(x.needed)} Antworten hintereinander unverändert raus, frage ich dich, ob ich das Thema übernehmen darf.`, `Once ${num(x.needed)} answers in a row leave unchanged, I ask you whether I may take the topic on.`)}</p>
        </div>
        <button class="sw" role="switch" aria-checked={x.alone} aria-label={t("Allein antworten", "Answer alone")} disabled={doing.now} onclick={() => trust(!x.alone)}></button>
      </section>
    {/if}
    {/snippet}
    {#if !x.tell}
      <section class="card ready call"><Mascot mood="listen" size={52} /><div class="grow"><h2 class="t-title">{t("Hier fehlt noch, was gilt.", "What holds is missing here.")}</h2><p class="t2">{t("Danach wird gefragt, und ich weiß noch nichts dazu. Schreib unten in einem Satz, was ich Kunden sagen darf.", "People ask about it, and I know nothing yet. Write below in one sentence what I may tell customers.")}</p></div>{#if says.trim()}<button class="b p l" disabled={doing.now} onclick={save}><Icon name="check" size={14} />{t("Merken", "Keep it")}</button>{:else}<button class="b p l" onclick={() => field?.focus()}><Icon name="write" size={14} />{t("Aufschreiben", "Write it down")}</button>{/if}</section>
    {:else if !x.released}
      <section class="card ready call"><Mascot mood="think" size={52} /><div class="grow"><h2 class="t-title">{t("Stimmt das noch?", "Is this still right?")}</h2><p class="t2">{from}. {t("Lies kurz, was unten steht. Erst nach deinem Ja nutze ich es ohne Rückfrage.", "Have a quick look at what stands below. I use it without asking only after your yes.")}</p></div><button class="b p l" disabled={doing.now} onclick={dirty ? save : confirm}><Icon name="check" size={14} />{dirty ? t("So stimmt es", "Now it is right") : t("Ja, stimmt", "Yes, it is right")}</button></section>
    {:else if !phone.current}{@render alone()}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}

    <div class="grid2">
      <div class="stack">
        <section class="card">
          <label class="field"><span>{t("Das sage ich Kunden", "This is what I tell customers")}</span><textarea class="big" bind:this={field} bind:value={says} placeholder={t("Was stimmt: Preise, Tage, Regeln, Links", "What is true: prices, days, rules, links")}></textarea></label>
          {#snippet turns()}<p class="small t2 turns"><Icon name="calendar" size={14} /><span>{turning(x)} {x.turns?.some((c) => c.old) && t("Den alten Preis nehme ich dann selbst aus dem Text.", "I then take the old price out of the text myself.") || ""}</span></p>{/snippet}
          <label class="field gap"><span>{t("So machen wir es (sehen Kunden nie)", "How we do it (customers never see this)")}</span><textarea bind:value={how} placeholder={t("Bei Stammkunden sind wir großzügig, ab 200 Euro entscheidet Tom", "We are generous with regulars, above 200 euros Tom decides")}></textarea></label>
          {#if dirty}<div class="acts save"><button class="b p l" disabled={doing.now} onclick={save}>{keep}</button><button class="b l" onclick={() => ((says = x.tell), (how = x.how ?? ""))}>{t("Verwerfen", "Discard")}</button>{#if says !== x.tell}<Spell text={says} change={(t) => (says = t)} />{/if}</div>
          {:else}<p class="small mute save">{from}{#if x.releasedBy}{from ? ", " : ""}{t(`bestätigt von ${first(x.releasedBy)}`, `confirmed by ${first(x.releasedBy)}`)}{/if}. {t("Du kannst es mir auch einfach unten sagen.", "You can also just tell me below.")}</p>{/if}
          <!-- Below the button: what comes while one types moves nothing one is about to press. -->
          {#if says !== x.tell}<Still bind:this={still} topic={id} tell={says} bind:also />{:else if turning(x)}{@render turns()}{/if}
          <Along topic={id} files={x.files ?? []} shown={!!house.value?.page && x.released && x.shown} done={topic.again} />
          {#if house.value?.page && x.released && x.tell}<div class="page-too"><div><p class="b1">{t("Auf eurer Seite für Kunden", "On your page for customers")}</p><p class="small t2">{x.shown ? t("Wer dort danach sucht, findet es sofort und muss nicht erst schreiben.", "Whoever looks for it there finds it at once and need not write.") : t("Stell es dorthin, dann finden Kunden es, bevor sie schreiben.", "Put it there, and customers find it before they write.")}</p></div><button class="sw" role="switch" aria-checked={x.shown} aria-label={t("Auf der Seite für Kunden zeigen", "Show it on the page for customers")} disabled={doing.now || dirty} onclick={() => show(!x.shown)}></button></div>{/if}
        </section>
        {#if x.released && phone.current}{@render alone()}{/if}
        <Try hint={t(`Etwas zu „${x.title}“ fragen`, `Ask something about “${x.title}”`)} />
        {#if x.lessons.length}
          <section class="card">
            <h2 class="ct"><Icon name="book" />{t("Dazugelernt", "Learned")}</h2>
            <ul class="learn">{#each x.lessons as l (l.id)}<li><div><p>{l.what}</p><small class="mute">{l.byName ? t(`Von ${first(l.byName)}, `, `From ${first(l.byName)}, `) : ""}{ago(l.at)}{#if l.request}, <a class="lk" href="/requests/{l.request}">{t("bei dieser Anfrage", "in this request")}</a>{/if}{#if l.file}, <button class="lk" onclick={() => view({ id: l.file!, name: t("Dokument", "Document"), mime: l.mime })}>{t("Dokument ansehen", "see the document")}</button>{/if}</small></div>{#if l.act}<button class="b sm" onclick={() => undo(l.act!).then(topic.again)}>{t("Vergessen", "Forget")}</button>{/if}</li>{/each}</ul>
          </section>
        {/if}
      </div>
      <div class="stack">
        <section class="card">
          <h2 class="ct"><Icon name="chat" />{t("So oft wird gefragt", "How often they ask")}<span class="end">{t("90 Tage", "90 days")}</span></h2>
          <p class="t-num">{num(x.asked)}</p>
          <p class="t2 small under">{t("Anfragen in 90 Tagen.", "requests in 90 days.")} {x.byAgent ? t(`${num(x.byAgent)} Antworten gab ich allein, ${num(x.byUs)} gingen über euch.`, `I gave ${num(x.byAgent)} answers alone, ${num(x.byUs)} went through you.`) : x.byUs ? t(`${num(x.byUs)} Antworten gingen über euch.`, `${num(x.byUs)} answers went through you.`) : ""}{x.changed ? " " + t(`${num(x.changed)} davon habt ihr vorher geändert.`, `You changed ${num(x.changed)} of them first.`) : ""}</p>
          {#if x.read}<p class="t2 small under">{over(x.read, x.wrong)}</p>{/if}
          <div class="weeks" role="img" aria-label={t(`Anfragen je Woche: ${x.weeks.join(", ")}`, `Requests per week: ${x.weeks.join(", ")}`)}>{#each x.weeks as n, i (i)}<span title={String(n)}><i class:no={!n} style:height="{Math.max(3, (n / top) * 100)}%"></i></span>{/each}</div>
          <p class="small mute each">{t("Je Woche, die letzten zwölf", "Per week, the last twelve")}</p>
          {#if x.cause}
            <div class="cause">
              <Icon name="spark" size={16} />
              <div>
                <p>{x.cause}</p>
                {#if x.endedAt}<p class="small t2 looks"><Icon name="check" size={14} />{t(`${sinceDay(x.endedAt).replace(/^s/, "S")} erledigt. Ich sehe ${onDay(ahead(x.endedAt))} nach, ob weniger fragen.`, `Done ${onDay(x.endedAt)}. I look again ${onDay(ahead(x.endedAt))} whether fewer people ask.`)}</p>
                {:else}<button class="b sm" disabled={doing.now} onclick={ended}><Icon name="check" size={14} />{t("Ist behoben", "It is fixed")}</button>{/if}
              </div>
            </div>
          {/if}
        </section>
        {#if lately.value?.requests.length}
          <section class="card">
            <h2 class="ct"><Icon name="team" />{t("Zuletzt gefragt", "Asked lately")}</h2>
            <ul class="rows">{#each lately.value.requests as r (r.id)}<li><a class="row" href="/requests/{r.id}"><Avatar name={r.name} size={32} /><span class="mid"><span class="cut b1">{r.gist}</span><small class="mute">{r.name}, {ago(r.at)}</small></span></a></li>{/each}</ul>
          </section>
        {/if}
      </div>
    </div>
  {/if}
</div>

{#if merging && x}
  <Sheet title={t(`„${x.title}“ zusammenlegen`, `Merge “${x.title}”`)} onclose={() => (merging = false)}>
    <label class="field"><span>{t("Wohin gehört es?", "Where does it belong?")}</span><select bind:value={into}><option value={0} disabled>{t("Thema wählen", "Choose a topic")}</option>{#each (all.value?.topics ?? []).filter((o) => o.id !== id) as o (o.id)}<option value={o.id}>{o.title}</option>{/each}</select></label>
    <p class="small t2 goes">{#if goal}{t(`Die Anfragen ziehen zu „${goal.title}“ um, und „${x.title}“ gibt es dann nicht mehr. Kunden sage ich weiter, was dort steht: `, `The requests move to “${goal.title}”, and “${x.title}” is gone then. I go on telling customers what it says there: `)}{goal.tell || t("noch nichts.", "nothing yet.")}{:else}{t("Dann sage ich dir hier, was bleibt und was wegfällt.", "Then I tell you here what stays and what goes.")}{/if}</p>
    {#if goal && x.tell}<p class="small t2">{t("Das hier fällt weg, übernimm vorher, was fehlt: ", "This goes, take over first what is missing: ")}{x.tell}</p>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {#snippet foot()}<button class="b p l" disabled={!into || doing.now} onclick={merge}>{t("Zusammenlegen", "Merge")}</button><button class="b l" onclick={() => (merging = false)}>{t("Abbrechen", "Cancel")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .line {
    display: flex;
    min-width: 0;
    align-items: center;
    gap: 12px;
  }
  .name {
    flex: 0 1 auto;
    min-width: 4ch;
    max-width: 100%;
    margin: 0 auto 0 0;
    field-sizing: content;
    padding: 2px 0;
    border: 0;
    border-radius: 0;
    background: none;
    box-shadow: 0 1px 0 var(--edge);
    color: inherit;
    text-overflow: ellipsis;
  }
  .name:hover {
    background: var(--field);
  }
  .call {
    display: flex;
    align-items: center;
    gap: 18px;
  }
  .call .t2 {
    max-width: 68ch;
    margin-top: 4px;
    line-height: 1.45;
  }
  .grow {
    flex: 1;
    min-width: 0;
  }
  .big {
    min-height: 168px;
  }
  .gap {
    margin-top: 18px;
  }
  .turns {
    display: flex;
    gap: 8px;
    margin-top: 10px;
    line-height: 1.45;
  }
  .turns :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .goes {
    margin: 14px 0 8px;
  }
  /* As high with words in it as with the buttons that take their place. */
  .save {
    display: flex;
    align-items: center;
    min-height: var(--h-l);
    margin-top: 14px;
  }
  .page-too {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 16px;
    margin-top: 16px;
    line-height: 1.45;
  }
  /* A line of its own, so nobody takes it for the edge of the switch below it. */
  .page-too::before {
    content: "";
    flex: 1 0 100%;
    height: 1px;
    background: var(--hl);
  }
  .page-too > div {
    flex: 1 1 50%;
  }
  .page-too .sw {
    flex: none;
  }
  .learn {
    display: grid;
    gap: 14px;
  }
  .learn li {
    display: flex;
    align-items: flex-start;
    gap: 12px;
  }
  .learn li > div {
    flex: 1;
    min-width: 0;
  }
  .under {
    margin: 4px 0 var(--s4);
  }
  .weeks {
    display: grid;
    grid-template-columns: repeat(12, minmax(0, 1fr));
    gap: 4px;
    height: 96px;
  }
  .each {
    margin-top: 6px;
  }
  .weeks span {
    display: flex;
    align-items: flex-end;
  }
  .weeks i {
    display: block;
    width: 100%;
    border-radius: 5px;
    background: var(--vizg, var(--grad));
  }
  .weeks .no {
    background: var(--field);
  }
  .cause {
    display: flex;
    gap: 10px;
    margin-top: var(--s4);
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.45;
  }
  .cause > :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .cause > div {
    display: grid;
    justify-items: start;
    gap: 10px;
  }
  .looks {
    display: flex;
    gap: 8px;
  }
  .looks :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .b1 {
    display: block;
    font-weight: 500;
  }
  small {
    display: block;
    font-size: var(--t-cap);
  }
  @media (max-width: 720px) {
    .name.headline {
      font-size: 1.5rem !important; /* the fields of a phone are 16px, a headline is none */
    }
    .call {
      flex-wrap: wrap;
      gap: 12px;
    }
    .call .grow {
      flex-basis: calc(100% - 70px);
    }
    .call > .sw {
      margin-left: auto;
    }
  }
</style>
