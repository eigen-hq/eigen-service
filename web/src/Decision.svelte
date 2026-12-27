<script lang="ts">
  // One thing a person decides: who asks what, what the agent prepared, and a
  // yes. What is not right is said in words, and it comes back better.
  import { ahead, asFault, call, data, day, Doing, Fault as Broken, go, here, lastAct, local, onDay, sinceDay, t, talk, tell, upload, when } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Forgetting from "@cell/app/Forgetting.svelte";
  import Menu, { type Item } from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { untrack } from "svelte";
  import { api, backAt, first, keyOf, news, spanOf, tongue, turning, type Checked, type Decision, type Message, type Passed, type Request } from "./api.ts";
  import Attached from "./Attached.svelte";
  import { recallable, want } from "./back.ts";
  import Change from "./Change.svelte";
  import { looks } from "./cards.ts";
  import End, { hidden } from "./End.svelte";
  import Goes from "./Goes.svelte";
  import To from "./To.svelte";
  import { join } from "./join.ts";
  import { unsent } from "./kept.ts";
  import { rang } from "./ring.ts";
  import { covered, mac, typing } from "./keys.svelte.ts";
  import Letter from "./Letter.svelte";
  import Outside from "./Outside.svelte";
  import Parting from "./Parting.svelte";
  import Ready from "./Ready.svelte";
  import Quote from "./Quote.svelte";
  import Ring from "./Ring.svelte";
  import Spell from "./Spell.svelte";

  let { d, people = [], next, bare = false, write = false, passed, gone }: { d: Decision; people?: { sub: string; name: string }[]; /** The next day somebody is here: 2026-01-31. */ next?: string; /** On the request's own page: who and what stand there already. */ bare?: boolean; /** One came to write: the keyboard goes into the letter. */ write?: boolean; /** Somebody else took it, while one was typing here. */ passed?: Passed; gone?: (answered: boolean) => void } = $props();
  const card = $derived(d.card), r = $derived(d.request), kind = $derived(card.kind);
  const input = $derived(card.input as Record<string, any>);
  // Half an answer stays when one looks at something else in between.
  type Unsent = { request?: number; text: string; say: string; telling: boolean; own: boolean; to: string; subject: string; along: { id: number; name: string; mime?: string }[]; only: boolean; ask: Record<string, any> };
  const at = untrack(() => keyOf(d)), was = unsent.get<Unsent>(at);
  let text = $state(untrack(() => was?.text ?? String((d.card.input as Record<string, any>).text ?? "")));
  // What one was saying where the answer lies now, or had typed for a call, goes on here.
  const note = untrack(() => (d.request && d.card.state !== "timed" && !d.card.ref?.startsWith("todo/") ? (unsent.get<{ text: string }>(`note/${d.request.id}`)?.text ?? "") : ""));
  let say = $state(was?.say || note), telling = $state(was?.telling || (!!note && !["question", "handover"].includes(untrack(() => d.card.kind)))), field = $state<HTMLInputElement | HTMLTextAreaElement>();
  const doing = new Doing();
  let unsure = $state(false), vouched = $state<string[]>([]), vows = $state<string[]>([]), read = $state<boolean>(), sheet = $state<ReturnType<typeof Letter>>(), foot = $state<ReturnType<typeof End>>(), box = $state<HTMLElement>();
  // A mail to someone outside, as it stands after what was changed in it.
  let ask = $state<Record<string, any>>(untrack(() => was?.ask ?? {}));
  const question = $derived(kind === "askOutside" ? { ...input, ...ask } : undefined);
  let own = $state(was?.own ?? false); // answering by hand where the agent had only a question
  // Whoever left only a number is called, and so is whoever we said we would call, unless one would rather write.
  let ringing = $state(false), mailing = $state(false);
  const rings = $derived(!!r && !passed && ["sendAnswer", "bare", "handover"].includes(kind) && !!r.call && (!r.email || (!mailing && !own)));
  const letter = $derived(kind === "sendAnswer" || (kind === "bare" && !rings) || own);
  const working = $derived(kind === "bare" && r?.state === "working");
  // Whoever sends one and presses once more does not send the next one unread: what just came takes no yes for a moment.
  let early = $state(true), soon: ReturnType<typeof setTimeout>;
  const wait = () => ((early = true), clearTimeout(soon), (soon = setTimeout(() => (early = false), 900)));
  $effect(() => (void read, untrack(wait), () => clearTimeout(soon))); // nor does "Read on", the moment it turns into the yes
  // What one says to a question stands in the card itself: there the bar would only cover it.
  const under = hidden();
  const bar = $derived(!unsure && (letter || (kind !== "question" && kind !== "handover" && !rings)));
  // What was said of this answer is not in it: nobody sends it by the same press as one that is right. Whoever changed the
  // text by hand has put it right.
  const lacks = $derived(kind === "sendAnswer" && !passed && text === String(input.text ?? "") ? d.check?.missing : undefined);
  const holds = $derived((d.check?.holds ?? []).filter((h) => h.code !== "older"));
  // The last answer came back: this one needs an address that works.
  const back = $derived(kind === "sendAnswer" && !["here", "box"].includes(d.check?.back?.why ?? "") ? d.check?.back : undefined);
  let to = $state(untrack(() => was?.to ?? (d.check?.back?.meant || (d.check?.back?.why === "gone" ? "" : (d.request?.email ?? "")))));
  // We write first here: no question stands above it, and it needs a subject.
  const begins = $derived(!!d.check?.first || !!d.tells);
  let subject = $state(untrack(() => was?.subject ?? String((d.card.input as Record<string, any>).subject ?? d.request?.subject ?? "")));
  const nowhere = $derived(!!back && (!/^\S+@\S+\.\S+$/.test(to.trim()) || (back.why === "gone" && to.trim().toLowerCase() === back.to)));
  // What to look at first, and what has to be done beside the answer, stands there itself.
  const why = $derived(holds.find((h) => !["besides", "before", "twice", "call", "vows"].includes(h.code) && !(h.code === "owned" && r?.owner === here.me?.person.sub))); // whoever has it knows
  /** It asks each time on this topic, and nothing else holds the answer: nothing one has to know before reading it. */
  const usual = $derived(why?.code === "not-alone");
  const grave = $derived(["danger", "law", "privacy", "staff", "press", "cancel", "complaint"].includes(why?.code ?? ""));
  // What goes along: files, and copies to whom the customer copied in.
  let along = $state<{ id: number; name: string; mime?: string }[]>(untrack(() => was?.along ?? [...(d.check?.files ?? [])]));
  let picker = $state<HTMLInputElement>(), over = $state(false), only = $state(untrack(() => was?.only ?? !!(d.card.input as Record<string, any>).private));
  const putting = new Doing();
  const attach = (files: Iterable<File> | null | undefined) => {
    const l = [...(files ?? [])];
    if (l.length) void putting.do(async () => { for (const f of l) along.push(await upload(f)); }, true);
  };
  let live = $state.raw<Checked>();
  // Where it goes: with an answer that came back, the field above says so.
  const goes = $derived.by(() => {
    const c = live ?? d.check;
    return c && back ? { ...c, to: undefined } : c;
  });
  // It says that something is attached, and nothing is: the slip everyone knows.
  // It says that something is attached, and nothing is: that is said before it leaves, and how it would leave then.
  let forgot = $state<{ word: string; anyway: () => void }>();
  const missing = async (anyway: () => void, at?: string) => {
    const x = letter && !along.length ? await api.checkAnswer({ request: r!.id, text, topics: input.topics ?? [], leaves: at }) : undefined;
    forgot = x?.speaks ? { word: x.speaks, anyway } : undefined;
    return x;
  };
  // The answer says that we do something by a day, and nothing would bring it back then: one press, and it does.
  let remind = $state.raw<{ day: string; text: string }>();
  const names = $derived(letter && !rings && !input.promise && !remind ? (live ?? d.check)?.promises : undefined);
  // The people here read another language than the customer.
  const foreign = $derived(!!r?.lang && (!!d.ours || !!input.ours) ? r.lang : "");
  const translate = () => said(t(`Antworte genau das, in der Sprache, in der angefragt wurde: ${text}`, `Answer exactly this, in the language of the request: ${text}`));
  // Someone asks what we know about them: it is one press away, with the answer.
  const theirs = $derived(!letter ? "" : d.check?.rights && d.check.typed ? "who" : (d.check?.rights ?? ""));
  let theirData = $state(0); // the file with all we hold
  const collected = $derived(along.some((f) => f.id === theirData));
  const collect = () => putting.do(async () => (along.push((await api.exportPerson({ ref: `customer/${r!.customer}` })).file), (theirData = along.at(-1)!.id)), true);
  // What still has to be decided before all about somebody goes.
  let forgets = $state<{ keep?: string[]; tell?: boolean }>({}), parting = $state<ReturnType<typeof Parting>>();

  // The next card takes this one's place as soon as it is settled: what is still said about it is read before.
  const changed = () => {
    const files = along.map((f) => f.id), same = JSON.stringify(files) === JSON.stringify(input.files ?? []);
    const x = { ...(text !== input.text && { text }), ...(begins && subject.trim() !== (input.subject ?? "") && { subject: subject.trim() }), ...(back && to.trim() !== r!.email && { to: to.trim() }), ...(!same && { files }), ...(only && { private: true }), ...(remind && { promise: remind.text, promiseDay: remind.day }) };
    return Object.keys(x).length ? x : undefined;
  };
  const send = (sure = false) =>
    doing.do(async () => {
      if (putting.now) return; // a file is still on its way up
      if (!sure && (await missing(() => void send(true)), forgot)) return;
      const { id, name } = r!;
      if (kind === "sendAnswer" && card.id && !passed) await call("acceptProposal", { id: card.id, changes: changed() });
      else await api.sendAnswer({ request: id, text, subject: begins ? subject.trim() : undefined, files: along.map((f) => f.id), private: only || undefined, promise: remind?.text, promiseDay: remind?.day });
      leave(true);
      const m = (await api.getRequest({ request: id })).messages.findLast((x: Message) => x.dir === "out");
      if (m?.state === "leaving") recallable(t(`Geht an ${first(name)} raus.`, `On its way to ${first(name)}.`), () => recall(m.id, id), m.sendAt);
    }, true);
  const recall = async (message: number, request: number) => (want((x) => x.request?.id === request), await api.recallAnswer({ message }), tell(t("Zurückgeholt.", "Recalled.")));
  // A new price went into it while it lies here: whoever has typed nothing of their own sees it with that.
  let stood = untrack(() => String(input.text ?? ""));
  $effect(() => {
    const now = String(input.text ?? "");
    untrack(() => {
      if (text === stood) text = now;
      stood = now;
    });
  });
  let settled = false;
  $effect(() => {
    const now: Unsent = { request: r?.id, text, say, telling, own, to, subject, along: $state.snapshot(along), only, ask: $state.snapshot(ask) };
    if (settled) return;
    if (text !== String(input.text ?? "") || Object.keys(ask).length || say.trim() || (begins && subject !== String(input.subject ?? r?.subject ?? "")) || along.length !== (d.check?.files?.length ?? 0)) untrack(() => unsent.put(at, now));
    else untrack(() => unsent.drop(at));
  });
  // The customer wrote once more, and the card one had begun on made way for another: the words are still here.
  const half = $derived.by(() => {
    const k = r && !passed ? unsent.about(r.id) : undefined, x = k && k !== at ? unsent.get<Unsent>(k) : undefined, words = x && (x.say.trim() || x.text.trim());
    return x && words && x.text !== text ? { k: k!, x, words } : undefined;
  });
  const goOn = ({ k, x }: NonNullable<typeof half>) => {
    if (x.say.trim()) (say = x.say), letter && (telling = true);
    else (text = x.text), (own = own || !letter);
    unsent.drop(k);
  };
  /** Sends the question to someone outside, and the word to the customer beside it. */
  const sendAsk = () =>
    doing.do(async () => {
      await call("acceptProposal", { id: card.id, changes: Object.keys(ask).length ? $state.snapshot(ask) : undefined });
      const whom = question!.name || question!.to, id = r!.id;
      leave();
      const m = (await api.getRequest({ request: id })).messages.findLast((x: Message) => x.dir === "asked"), did = t(`Geht an ${whom} raus.`, `On its way to ${whom}.`);
      m?.state === "leaving" ? recallable(did, () => recall(m.id, id), m.sendAt) : tell(did);
    }, true);
  // Someone outside may know it: say whom, and the question gets written.
  let seeing = $state(false);
  let asking = $state(false), whom = $state(""), what = $state("");
  const before = data(() => (asking ? api.listAsked({}) : Promise.resolve(undefined)), []);
  const has = $derived(/^\S+@\S+\.\S+$/.test(whom.trim()));
  const askThem = () => said(t(`Frag bitte per Mail bei ${whom.trim()} nach${what.trim() ? `: ${what.trim()}` : "."}`, `Please ask ${whom.trim()} by mail${what.trim() ? `: ${what.trim()}` : "."}`), t("Gut. Ich schreibe die Frage, du liest sie vorher.", "Good. I write the question, and you read it first."));
  /** Asked after a step: is nothing else open than when it began? */
  const asItWas = () => {
    const [to, day] = [giving, moving];
    return () => giving === to && moving === day;
  };
  /** It is settled here. What was typed goes with it, unless one comes back to it later. What was opened meanwhile stays. */
  const leave = (answered = false, keep = false, shut = true) => {
    settled = !keep;
    if (shut) [giving, hint, moving, onto] = [undefined, "", false, ""];
    if (!keep) unsent.drop(at);
    if (answered) for (let k; r && (k = unsent.about(r.id)); ) unsent.drop(k);
    gone?.(answered);
  };
  // The same mistake, told to others: whoever is taken out does not get it.
  let spared = $state<number[]>([]);
  const those = $derived((d.same ?? []).filter((x) => !spared.includes(x.id)));
  const spare = (id: number) => (spared = spared.includes(id) ? spared.filter((x) => x !== id) : [...spared, id]);
  /** How it begins for the first who gets it. */
  const hello = $derived.by(() => {
    const a = d.same?.[0]?.name ?? "", b = those[0]?.name ?? a;
    return a === b ? d.hello : d.hello?.includes(a) ? d.hello.replace(a, b) : d.hello?.replace(first(a), first(b));
  });
  /** Sends one message to all of them. Like any other it can come back until it leaves. */
  const sendAll = () =>
    doing.do(async () => {
      const { id, ref } = card, all = those.length; // by the time it is recalled, another card lies here
      const changes = { ...(text !== input.text && { text }), ...(spared.length && { requests: those.map((x) => x.id) }) };
      const one = all === 1 ? first(those[0]!.name) : "";
      const { result: went } = await call<{ result?: { sent: number; left?: string[] | null } }>("acceptProposal", { id, changes: Object.keys(changes).length ? changes : undefined });
      const left = went?.left?.join(" "); // who could not get it, and why
      leave(true);
      recallable(left ? t(`Geht an ${went!.sent} raus. ${left}`, `On its way to ${went!.sent}. ${left}`) : one ? t(`Geht an ${one} raus.`, `On its way to ${one}.`) : all ? t(`Geht an alle ${all} raus.`, `On its way to all ${all}.`) : t("Geht an alle raus.", "On its way to all of them."), async () => {
        want((x) => x.card.kind === kind && x.card.ref === ref);
        const x = await api.recallMany({ card: id });
        tell(x.gone ? t(`${x.recalled} zurückgeholt, ${x.gone} waren schon draußen.`, `${x.recalled} recalled, ${x.gone} had left already.`) : t("Alle zurückgeholt. Niemand hat etwas bekommen.", "Recalled them all. Nobody got anything."));
      });
    }, true);
  /** Runs a step, says what came of it, and makes room for the next card. */
  const settle = (step: () => Promise<unknown>, did: string | (() => Promise<string>), o: { undo?: boolean; answered?: boolean; keep?: boolean } = {}, quiet = false) =>
    doing.do(async () => {
      const same = asItWas();
      await step();
      const act = lastAct() || undefined;
      tell(typeof did === "string" ? did : await did(), o.undo ? { act } : {});
      leave(o.answered, o.keep, same());
    }, quiet);
  const said = (words: string, did = rings ? t("Gut. Ich schreibe auf, was du sagen kannst.", "Good. I write down what you can say.") : t(`Gut. Ich schreibe ${first(r!.name)}.`, `Good. I am writing to ${first(r!.name)}.`), draft?: string) =>
    settle(() => ((kind === "question" || kind === "handover") && !passed ? call("acceptProposal", { id: card.id, changes: { text: words, draft } }) : api.tellAgent({ request: r!.id, text: words, draft })), did, {}, true);
  // What one typed oneself goes along as it is, for it to be changed, and can be had back.
  const change = () => said(say.trim(), undefined, letter && text.trim() && text !== input.text ? text : undefined);
  const yes = (did: string | (() => Promise<string>)) => settle(() => call("acceptProposal", { id: card.id }), did, { undo: true }, true);
  /** When we are there on public holidays: as laid ready, as always, or in one's own words. */
  const holidays = (changes: { usual?: boolean; say?: string }) => settle(() => call("acceptProposal", { id: card.id, changes }), changes.usual ? t("Gut, dann wie immer.", "Good, as always then.") : t("Gut. Wer danach fragt, erfährt es ab jetzt.", "Good. Whoever asks hears it from now on."), { undo: true }, true);
  /** What a supplier told us on the phone: whoever asks for it hears it. */
  const tellAll = (changes?: { text: string }) => settle(() => call("acceptProposal", { id: card.id, changes }), t("Gut. Wer danach fragt, erfährt es ab jetzt.", "Good. Whoever asks hears it from now on."), { undo: true }, true);
  /** It answers alone from now on. What takes that back is no undo of what left since: it asks first again. */
  const alone = () =>
    doing.do(async () => {
      const { id, title } = d.topic!;
      await call("acceptProposal", { id: card.id });
      recallable(t(`Gut. „${title}“ beantworte ich ab jetzt allein.`, `Good. From now on I answer “${title}” by myself.`), async () => (await api.askFirst({ topic: id }), tell(t("Gut, ich zeige dir wieder jede.", "All right, I show you each one again."))), t("Rückgängig", "Undo"));
      leave();
    }, true);
  const no = (did: string) => settle(() => call("declineProposal", { id: card.id }), did, { undo: true });
  /** Tells the customer at once what the card offers; the question or the task stays. */
  let word = $state(untrack(() => String((d.card.input as Record<string, any>).meanwhile ?? ""))), told = $state(false);
  const wording = new Doing();
  const tellNow = () =>
    wording.do(async () => {
      const { id, name } = r!;
      await api.sendWord({ request: id, text: word, ours: word === input.meanwhile ? input.meanwhileOurs : undefined });
      told = true;
      const m = (await api.getRequest({ request: id })).messages.findLast((x: Message) => x.dir === "between" && x.state === "leaving");
      if (m) recallable(t(`Geht an ${first(name)} raus. Die Antwort kommt danach.`, `On its way to ${first(name)}. The answer comes after it.`), async () => (await api.recallAnswer({ message: m.id }), (told = false), tell(t("Zurückgeholt.", "Recalled."))), m.sendAt);
    }, true);
  let moving = $state(false), onto = $state("");
  const later = (on: string) => {
    const x = new Date(`${on}T07:00`);
    return settle(() => call("postponeProposal", { id: card.id, until: x.toISOString().replace(/\.\d+Z/, "Z") }), `${backAt(x.toISOString())}.`, { undo: true, keep: true });
  };
  const close = (aside: boolean, did = aside ? t("Beiseitegelegt.", "Set aside.") : t("Abgeschlossen, ohne Antwort.", "Closed without an answer.")) => settle(() => api.closeRequest({ request: r!.id, aside }), did, { undo: true, answered: true });
  // It goes to a colleague, with a word if one likes: that stands on their card, and only there.
  let giving = $state<{ sub: string; name: string }>(), hint = $state("");
  const give = (p: { sub: string; name: string }) => settle(() => api.changeRequest({ request: r!.id, owner: p.sub, word: hint.trim() || undefined }), t(`Liegt jetzt bei ${first(p.name)}.`, `${first(p.name)} has it now.`), { undo: true, keep: true }, true);
  // A yes for later: it leaves by itself then. Until that time it can come back.
  // "Today" is another day by then: that is said first, and not found out by the customer.
  let shifts = $state("");
  const sendAt = (at: string, sure = false) => doing.do(async () => {
    if (putting.now) return;
    if (!sure) {
      const x = await missing(() => void sendAt(at, true), at);
      if (forgot) return;
      const off = (x ?? (await api.checkAnswer({ request: r!.id, text, topics: input.topics ?? [], leaves: at }))).facts.find((f) => f.off === "stale");
      if ((shifts = off?.text ?? "")) return;
    }
    await call("acceptProposal", { id: card.id, at, changes: changed() });
    tell(t(`Abgemacht: ${when(at)}.`, `Agreed: ${when(at)}.`), { undo: true });
    leave();
  }, true);
  const sooner = () => doing.do(async () => (await call("acceptProposal", { id: card.id }), leave()), true);
  const notYet = () => {
    const same = asItWas();
    return doing.do(async () => (await call("postponeProposal", { id: card.id, until: new Date().toISOString() }), leave(false, false, same())), true);
  };
  const went = $derived.by(() => {
    try {
      return card.state === "failed" && card.result ? new Broken(JSON.parse(card.result)) : undefined;
    } catch {
      return undefined;
    }
  });
  // What the CRM or the ERP knows: looked up as the person who asks, who then says what of it the customer may hear.
  const look = () => {
    talk.fresh();
    talk.about = { ref: `request/${r!.id}`, label: r!.name };
    void talk.say(t(`Sieh in den anderen Apps nach, was wir zu der Anfrage von ${r!.name} wissen: wer das ist, was bestellt, bezahlt oder offen ist. Sag mir, was davon zur Antwort gehört.`, `Look in the other apps for what we know about the request from ${r!.name}: who they are, what was ordered, paid or is open. Tell me what of it belongs in the answer.`));
  };
  const [cause, end] = $derived((card.why ?? "").split("\n\n").slice(card.op ? 1 : 0)); // where a yes does something, the news stands first
  // What is owed to somebody stands in what the deletion does, and where an assistant laid it also at the head of its reason.
  const because = $derived((card.ref ?? "").startsWith("todo/") ? card.why : (card.why ?? "").split("\n\n")[1]);
  const name = $derived(kind !== "sendAnswer" || !r ? news(d) : rings ? t(`Anruf bei ${r.name}`, `Call to ${r.name}`) : begins ? t(`Nachricht an ${r.name}`, `Message to ${r.name}`) : t(`Antwort an ${r.name}`, `Answer to ${r.name}`));
  const mine = () => (r?.email || !r?.call ? ((own = true), (write = true)) : (ringing = true));
  // Whom to call: "Herrn Wolters", or only a number.
  const callee = $derived(!r ? "" : r.name === r.phone ? t("diese Nummer", "this number") : [t("Ohne Namen", "No name"), r.email].includes(r.name) ? "" : t(r.name.replace(/^Herr\b/, "Herrn"), r.name));
  /** The number somebody found: it stands with the customer from now on, and here at once. */
  const dial = (r: Request, phone: string) => doing.do(async () => (await api.changeCustomer({ customer: r.customer, phone }), tell(t("Gemerkt.", "Kept in mind."), { undo: true })));
  const missed = () => doing.do(async () => {
    const says = await rang(r!, false);
    leave();
    says();
  }, true);
  const take = () => doing.do(async () => (await api.changeRequest({ request: r!.id, owner: here.me!.person.sub }), tell(t("Gut, das liegt jetzt bei dir.", "Good, you have it now."), { undo: true })), true);
  // A long question is read at a glance by its first sentence. The rest stands below it.
  const [question1, more] = $derived.by(() => {
    const l = card.title.length > 80 ? card.title.split(/(?<=[^.\d\s]{3}[.!?])(?<!(?:^|[^\p{L}])(?:bzw|ggf|evtl|inkl|exkl|zzgl|usw|etc|vgl|sog|max|min|incl|approx|Str|Mrs)\.)\s+(?=[\p{Lu}„“"])/u) : [card.title], i = Math.max(0, l.findIndex((x) => x.endsWith("?")));
    return [l[i]!, l.filter((_, j) => j !== i).join(" ")];
  });
  /** Put off to the next day somebody is here, or to a day one picks. */
  const off = $derived.by<Item[]>(() => {
    const on = next ?? local(ahead(1, 12)).slice(0, 10), when = onDay(on);
    return [{ label: t(`${when.replace(/^./, (c) => c.toUpperCase())} wieder`, `Again ${when}`), press: () => later(on) }, { label: t("An einem anderen Tag wieder", "Again on another day"), press: () => (moving = true) }];
  });
  const hands = $derived<Item[]>(r ? people.filter((p) => p.sub !== r.owner).slice(0, 6).map((p) => ({ label: t(`An ${first(p.name)} geben`, `Give it to ${first(p.name)}`), press: () => (giving = p) })) : []);
  const ways = $derived<Item[]>(passed ? [] : kind === "todo" ? [...off, ...hands] : [
    ...(r && (kind === "question" || kind === "handover") && !own ? [{ label: t("Jemanden per Mail fragen", "Ask someone by mail"), press: () => (asking = true) } as Item] : []),
    ...(kind === "askOutside" && !own ? [{ label: t("Selbst antworten", "Answer it myself"), press: mine } as Item] : []),
    ...(r && !rings && kind !== "forgetPerson" ? [{ label: t("Ich habe angerufen", "I called them"), press: () => (ringing = true) } as Item] : []),
    ...(rings && r?.email ? [{ label: t("Lieber schreiben", "Rather write"), press: () => (mailing = true) } as Item] : []),
    ...(r && here.me?.tools && letter ? [{ label: t("In den anderen Apps nachsehen", "Look in the other apps"), press: look }] : []),
    ...(kind === "sendAnswer" && r?.email && !nowhere && !lacks && text.trim() ? [{ label: t("Morgen um 8 senden", "Send tomorrow at 8"), press: () => sendAt(ahead(1, 8)) } as Item] : []),
    ...(back && r ? [{ label: t("Am Telefon geklärt", "Settled on the phone"), press: () => close(false, t("Gut, abgeschlossen.", "Good, closed.")) } as Item] : []),
    ...(card.state === "later" ? [{ label: t("Jetzt schon vornehmen", "Take it up now"), press: notYet } as Item] : card.id ? off : []),
    ...(kind === "holidays" ? (["-", { label: t("Nicht danach fragen", "Do not ask about it"), press: () => no(t("Gut. Antworten zu diesen Tagen zeige ich dir weiter.", "All right. I go on showing you the answers about these days.")) }] as Item[]) : []),
    ...(kind === "growing" ? (["-", { label: t("Das lassen wir so", "We leave it as it is"), press: () => no(t("Gut, es bleibt, wie es ist.", "All right, it stays as it is.")) }] as Item[]) : []),
    ...hands,
    ...(r && begins ? (["-", { label: t("Doch nicht schreiben", "Do not write after all"), press: () => close(false, t("Gut, ich schreibe nichts.", "All right, I write nothing.")) }] as Item[]) : r ? (["-", { label: t("Braucht keine Antwort", "Needs no answer"), press: () => close(false) }, { label: t("Ist keine Anfrage", "Is no request"), press: () => close(true) }] as Item[]) : []),
  ]);
  const tellMe = () => ((telling = true), setTimeout(() => field?.focus()));
  const anew = () => settle(() => api.tellAgent({ request: r!.id, text: "" }), t("Gut, ich versuche es noch einmal.", "Good, I try once more."), {}, true);
  /** The one yes of this card. */
  type Step = { label: string; icon: IconName; press: () => unknown; off?: boolean };
  // What stands nowhere leaves on the word of whoever sends it: so the button says that.
  const vouch = $derived(!vouched.length ? (vows.length ? t("Halten wir", "We keep it") : "") : vows.length ? t("Stimmt alles", "All of it is right") : vouched.length > 1 ? t("Stimmt alles", "All of it is right") : /^.{3,18}$/.test(vouched[0]!) ? t(`${vouched[0]} stimmt`, `${vouched[0]} is right`) : t("Stimmt so", "It is right"));
  const main = $derived.by((): Step | undefined => {
    if (rings) return { label: t("Gesprochen", "We spoke"), icon: "check", press: () => (ringing = true) };
    if (lacks) return lacks.writing ? undefined : { label: t("Noch einmal versuchen", "Try once more"), icon: "ai", press: anew };
    if ((letter ? text.trim() : kind === "sudden" || kind === "others" || question) && read === false) return { label: t("Weiterlesen", "Read on"), icon: "caret", press: () => (wait(), (sheet ?? foot)?.on()) };
    if (letter && r) return { label: vouch ? t(`${vouch}, senden`, `${vouch}, send`) : passed && !passed.card ? t("Trotzdem senden", "Send all the same") : t("Senden", "Send"), icon: "up", press: () => send(), off: putting.now || !text.trim() || nowhere || (!r.email && !!r.call) };
    if (passed) return;
    const look = looks[card.op ?? ""], n = d.same?.length ?? 0;
    switch (kind) {
      case "question":
      case "handover":
        return;
      case "askOutside":
        return { label: t("Senden", "Send"), icon: "up", press: sendAsk, off: !question!.text?.trim() || !/^\S+@\S+\.\S+$/.test(question!.to ?? "") };
      case "sudden":
        if (n < 2) return { label: t("Gut zu wissen", "Good to know"), icon: "check", press: () => no(t("Gut. Wer noch wartet, steht einzeln hier.", "Good. Whoever still waits stands here one by one.")) };
        return { label: t(`${vouch ? `${vouch}, an` : "An"} alle ${n} senden`, `${vouch ? `${vouch}, send` : "Send"} to all ${n}`), icon: "up", press: sendAll, off: !text.trim() };
      case "others":
        return { label: those.length === 1 ? t(`An ${first(those[0]!.name)} senden`, `Send to ${first(those[0]!.name)}`) : t(`${vouch ? `${vouch}, an` : "An"} alle ${those.length} senden`, `${vouch ? `${vouch}, send` : "Send"} to all ${those.length}`), icon: "up", press: sendAll, off: !text.trim() || !those.length };
      case "todo":
        return { label: t("Ist erledigt", "It is done"), icon: "check", press: () => yes(t("Gut, das ist erledigt.", "Good, that is done.")) };
      case "growing":
        return { label: t("Ist gemacht", "It is done"), icon: "check", press: () => yes(t("Gut. In zwei Wochen sage ich dir, ob weniger fragen.", "Good. In two weeks I'll tell you whether fewer people ask.")) };
      case "trustTopic":
        return { label: t("Ja, mach das allein", "Yes, do it by yourself"), icon: "check", press: alone };
      case "often":
        return { label: t("Auf die Seite stellen", "Put it on the page"), icon: "check", press: () => yes(t("Steht auf eurer Seite.", "It is on your page.")) };
      case "renew":
        return { label: t("Ja, ändern", "Yes, change it"), icon: "check", press: () => yes(async () => ((x) => (x ? `${t("Geändert.", "Changed.")} ${x}` : t("Geändert. Gilt ab der nächsten Antwort.", "Changed. It counts from the next answer on.")))(d.topic && turning(await api.getTopic({ topic: d.topic.id })))) };
      case "along":
        return { label: t("Ja, schick es mit", "Yes, send it along"), icon: "check", press: () => yes(t("Gut, ich schicke es mit, wo es hilft.", "Good, I send it along where it helps.")) };
      case "holidays":
        return d.holiday?.shut ? { label: d.holiday.one ? t("Da haben wir zu", "We are closed then") : t("An den Feiertagen zu, sonst wie immer", "Closed on the holidays, else as always"), icon: "check", press: () => holidays({}) } : { label: t("Wie immer offen", "Open as always"), icon: "check", press: () => holidays({ usual: true }) };
      case "news":
        return { label: t("Ja, sag es ihnen", "Yes, tell them"), icon: "check", press: () => tellAll() };
      case "keep":
        return { label: t("Ja, merk dir das", "Yes, keep it"), icon: "check", press: () => yes(t("Gemerkt.", "Kept in mind.")) };
    }
    if (kind === "forgetPerson") return { label: t("Für immer löschen", "Delete for good"), icon: "x", press: async () => (await settle(() => parting!.before(() => call("acceptProposal", { id: card.id, changes: $state.snapshot(forgets) })), t("Alles gelöscht.", "All deleted."), {}, true), bare && !doing.fault && go("/requests")) };
    return { label: look?.yes ? t(look.yes.de, look.yes.en) : t("Ja, machen", "Yes, do it"), icon: "check", press: () => yes(look?.did ? t(look.did.de, look.did.en) : t("Erledigt.", "Done.")) };
  });
  const both = mac ? "⌘ ↵" : t("Strg + Enter", "Ctrl + Enter");
  const done = () => said(say.trim() || t("Ist erledigt.", "It is done."));
  // From anywhere on the page, except where somebody types something else.
  const keys = (e: KeyboardEvent) => {
    if (e.key !== "Enter" || !(e.metaKey || e.ctrlKey) || e.defaultPrevented || !box) return;
    const el = e.target as Element, inside = box.contains(el);
    if (typing(el) ? !inside || !!el.closest("form, .mean") : !inside && (covered() || !!el.closest("article") || (bare && !letter))) return;
    if (telling || asking || giving || moving || ringing || card.state === "timed") return;
    e.preventDefault();
    if (early || doing.now || e.repeat) return;
    if (passed && !seeing && passed.text) (seeing = true), wait(); // the hand was faster than the news: first what they already have
    else if (main) main.off || main.press();
    else if (kind === "handover") void done();
    else if (kind === "question") say.trim() ? void said(say.trim()) : box.querySelector<HTMLElement>("form .in")?.focus();
  };
  // Whoever chose to write finds the keyboard in the letter.
  $effect(() => {
    if (sheet && write && !note) untrack(() => sheet!.focus());
  });
  untrack(() => note && unsent.drop(`note/${d.request!.id}`));
  $effect(() => {
    if (note && write) untrack(() => (field ?? box?.querySelector<HTMLInputElement>("form .in"))?.focus());
  });
</script>

<svelte:window onkeydown={keys} />
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<article class="d" class:over bind:this={box} tabindex="-1" aria-label={name} ondragover={(e) => letter && (e.preventDefault(), (over = true))} ondragleave={() => (over = false)} ondrop={(e) => letter && (e.preventDefault(), (over = false), attach(e.dataTransfer?.files))}>
  {#if r && !bare}
    <header>
      <Avatar name={r.name} size={44} />
      <div class="mid">
        <h2><a href="/requests/{r.id}">{r.name}</a></h2>
        <p class="t2 small">
          {#if r.waitsSince}<span class:late={Date.now() - +new Date(r.waitsSince) > 4 * 36e5}>{t(`wartet seit ${spanOf(r.waitsSince)}`, `waiting for ${spanOf(r.waitsSince)}`)}</span>{/if}{#if r.topicTitle}<a class="lk2" href="/topics/{r.topic}">{r.topicTitle}</a>{/if}{#if r.urgent > 0 && r.urgentWhy}<span class="urgent">{r.urgentWhy}</span>{/if}
        </p>
      </div>
    </header>
    {#if d.tells}<div class="tells"><p class="small t2">{t(`Das soll ${first(r.name)} erfahren:`, `What ${first(r.name)} should hear:`)}</p><p>{d.tells}</p></div>
    {:else}<blockquote>{#if d.noted}<p class="small mute">{t(`Anruf, notiert von ${d.noted}:`, `A call, noted by ${d.noted}:`)}</p>{/if}<Quote text={d.asked ?? ""} ours={d.ours} lang={r.lang} cut={300} /><Attached files={d.files ?? []} small /></blockquote>{/if}
  {/if}
  {#if d.lies}<p class="offer"><span>{t(`Liegt ${sinceDay(d.lies)} bei ${first(r?.ownerName || people.find((p) => p.sub === card.for)?.name || "jemand anderem")}.`, `${first(r?.ownerName || people.find((p) => p.sub === card.for)?.name || "Someone else")} has had this ${sinceDay(d.lies)}.`)}</span>{#if r && kind !== "todo"}<button class="b sm" disabled={doing.now} onclick={take}>{t("Übernehmen", "Take it over")}</button>{/if}</p>{/if}
  {#if d.handed}<p class="why word"><Avatar name={d.handed.by} size={24} /><span><b>{first(d.handed.by)}:</b> {d.handed.text}</span></p>{/if}
  {#if half}<p class="offer"><span>{t("Dein Entwurf von vorhin:", "Your draft from before:")} <q>{half.words.replace(/\s+/g, " ").slice(0, 80)}{half.words.length > 80 ? "…" : ""}</q></span><button class="b sm" onclick={() => goOn(half!)}>{t("Weiterschreiben", "Go on writing")}</button><button class="b sm" onclick={() => unsent.drop(half!.k)}>{t("Verwerfen", "Drop it")}</button></p>{/if}
  {#if r?.maybe}<p class="offer"><span>{t(`${first(r.name)} hat dazu wohl schon etwas offen: `, `${first(r.name)} seems to have this open already: `)}<a class="lk" href="/requests/{r.maybe}">{r.maybeGist}</a></span><button class="b sm" disabled={doing.now} onclick={() => doing.do(async () => (await join(r.id, r.maybe!), leave()))}>{t("Zusammenlegen", "Join them")}</button></p>{/if}

  {#if d.began && d.began !== text && !half && !rings && !passed}<p class="offer"><span>{t("Dein eigener Text:", "Your own text:")} <q>{d.began.replace(/\s+/g, " ").slice(0, 80)}{d.began.length > 80 ? "…" : ""}</q></span><button class="b sm" onclick={() => ((text = d.began!), (own = own || !letter))}>{t("Doch den nehmen", "Take that one after all")}</button></p>{/if}

  {#snippet meanwhile()}{#if word && r?.email && !told}
    <div class="mean">
      <p class="small t2">{t(`Das könnte ${first(r.name)} jetzt schon hören:`, `${first(r.name)} could hear this right now:`)}</p>
      <textarea bind:value={word} rows="1" aria-label={t("Schon mal Bescheid geben", "Send word in the meantime")}></textarea>
      {#if input.meanwhileOurs}<p class="small t2">{input.meanwhileOurs}</p>{/if}
      {#if d.off?.length && word === input.meanwhile}<p class="why small"><Icon name="info" size={16} /><span>{d.off.map((o) => o.says).join(" ")}</span></p>{/if}
      <div><button class="b sm" disabled={wording.now || !word.trim()} onclick={tellNow}><Icon name="up" size={14} />{t("Schon mal senden", "Send this now")}</button><span class="small t2">{t(`An ${r.email}. Die Antwort kommt danach.`, `To ${r.email}. The answer comes after it.`)}</span></div>
      {#if wording.fault}<Fault fault={asFault(wording.fault)} small />{/if}
    </div>
  {/if}{/snippet}
  {#snippet number(r: Request)}
    {#if r.phone}<a class="tel" href="tel:{r.phone.replace(/[^\d+]/g, "")}"><Icon name="phone" size={16} />{r.phone}</a>
    {:else}<label class="field num"><span>{t("Eine Nummer steht hier noch nicht", "There is no number here yet")}</span><input type="tel" autocomplete="off" placeholder={t("0341 123456", "0341 123456")} onchange={(e) => e.currentTarget.value.trim() && dial(r, e.currentTarget.value.trim())} onkeydown={(e) => e.key === "Enter" && e.currentTarget.blur()} /></label>{/if}
    {#if r.ownerName || r.dueAt}<p class="t2 when">{[r.ownerName, onDay(r.dueAt ?? ""), r.dueWhy?.replace(/^(Zurückrufen|Call back)(, )?/, "")].filter(Boolean).join(", ")}</p>{/if}
  {/snippet}
  {#snippet ours()}<div class="ours" class:old={text !== input.text}><p class="small">{text === input.text ? t("Das steht darin", "This is what it says") : t("Das stand darin, bevor du es geändert hast", "What it said before you changed it")}</p><p>{input.ours}</p></div>{/snippet}
  {#if card.state === "timed" && r}
    <div class="ask timed">
      <div class="tells"><p>{text}</p></div>
      {#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}
      <div class="acts"><button class="b l" disabled={doing.now} onclick={sooner}><Icon name="up" size={14} />{t("Jetzt gleich senden", "Send it now")}</button><button class="b q l" disabled={doing.now} onclick={notYet}>{t("Anhalten", "Stop it")}</button></div>
    </div>
  {:else}
  {#if went}<Fault fault={went} small />{/if}
  {#if rings && r}
    <div class="ask ring">
      <h3>{callee ? t(`Ruf ${callee} an`, `Call ${callee}`) : t("Ruf zurück", "Call back")}</h3>
      {@render number(r)}
      {#if r.sayFirst}<p class="why grave"><Icon name="warn" size={16} /><span>{r.sayFirst}</span></p>{/if}
      {#if kind === "handover"}<p>{card.title}</p>{#if card.why}<p class="t2">{card.why}</p>{/if}
      {:else if working}<p class="t2">{t("Was du sagen kannst, schreibe ich gerade dazu. Du musst nicht darauf warten.", "I am writing down what you can say. You need not wait for it.")}</p>{/if}
    </div>
  {/if}
  {#if letter && r}
    {#if rings}<p class="small t2 lay">{t("Das kannst du sagen:", "This is what you can say:")}</p>{/if}
    {#if lacks}<p class="why"><Icon name="ai" size={16} /><span>{#if lacks.writing}{t("Ich schreibe sie gerade um. Das ist noch nicht drin:", "I am changing it right now. This is not in it yet:")}{:else}{t("Das habe ich noch nicht geschafft. Es fehlt darin:", "I have not managed this yet. It is missing in it:")}{/if} <q>{lacks.said}</q></span></p>{/if}
    {#if back && bare}
      <!-- It stands below the message that came back. -->
    {:else if why && kind === "sendAnswer" && !usual}
      <p class="why" class:grave><Icon name={grave ? "warn" : "info"} size={16} /><span>{why.code === "owned" && r.ownerName ? t(`${first(r.ownerName)} kümmert sich darum.`, `${first(r.ownerName)} is on it.`) : why.says}{#if grave}{" "}{t("Lies sie bitte genau.", "Please read it closely.")}{/if}{#if why.code === "back" && d.check?.back?.why === "box"}{" "}<a class="lk" href="/settings">{t("Zu den Postfächern", "To the mailboxes")}</a>{/if}</span></p>
    {:else if kind === "bare" && r.kinds?.includes("danger")}
      <p class="why grave"><Icon name="warn" size={16} /><span>{t("Das klingt nach Gefahr.", "This sounds like danger.")} {#if r.phone}<a class="lk" href="tel:{r.phone.replace(/[^\d+]/g, "")}">{t(`Ruf am besten gleich an: ${r.phone}`, `Best call right away: ${r.phone}`)}</a>{:else}{t("Schreib am besten gleich selbst, ein Satz genügt.", "Best write yourself right away, one sentence is enough.")}{/if}</span></p>
    {:else if working}
      <p class="why"><Icon name="ai" size={16} /><span>{t("Ich schreibe noch. Du musst nicht warten: Schreib selbst, oder sag mir, was ich wissen soll.", "I am still writing. You need not wait: write it yourself, or tell me what I should know.")}</span></p>
    {:else if kind === "bare"}
      <p class="why"><Icon name="info" size={16} /><span>{begins ? t("Ich habe die Nachricht noch nicht geschrieben.", "I have not written the message yet.") : t("Dazu habe ich noch keine Antwort geschrieben.", "I have not written an answer to this yet.")}</span></p>
    {/if}
    {#if theirs === "who"}<p class="offer"><span>{t(`Ob wirklich ${first(r.name)} fragt, weiß noch niemand: Die Adresse wurde nur eingetippt. Erst wenn von dort eine Mail kommt, geht es um die Daten.`, `Nobody knows yet whether it is really ${first(r.name)}: the address was only typed in. Once a mail comes from there, it is about the data.`)}</span></p>
    {:else}
      {#if (theirs === "copy" || theirs === "both") && !collected}<p class="offer"><span>{t(`${first(r.name)} hat ein Recht darauf, zu erfahren, was wir gespeichert haben.`, `${first(r.name)} has a right to know what we hold.`)}</span><button class="b sm" disabled={putting.now} onclick={collect}><Icon name="clip" size={14} />{t("Alles zusammenstellen und anhängen", "Collect it all and attach it")}</button></p>{/if}
      {#if theirs === "erase" || theirs === "both"}<p class="offer"><span>{t(`Ist die Antwort raus, lege ich dir das Löschen hin. Ein Klick, dann ist alles über ${first(r.name)} weg.`, `Once the answer has left, I lay the deletion before you. One press, and all about ${first(r.name)} is gone.`)}</span></p>{/if}
    {/if}
    {#if input.before}<p class="why besides"><Icon name="eye" size={16} /><span><b>{t("Sieh vorher nach:", "Look at this first:")}</b> {input.before}</span></p>{/if}
    {#if input.besides}<p class="why besides"><Icon name="todo" size={16} /><span><b>{t("Außerdem zu tun:", "Also to do:")}</b> {input.besides}</span></p>{/if}
    {#if back}
      <label class="field to"><span>{back.why === "gone" ? t("Richtige Adresse", "The right address") : t("Noch einmal an", "Once more to")}</span><input type="email" autocomplete="off" bind:value={to} placeholder={t("name@beispiel.de", "name@example.com")} /></label>
    {/if}
    {#if begins}<label class="field"><span>{t("Betreff", "Subject")}</span><input autocomplete="off" bind:value={subject} placeholder={t("Worum geht es?", "What is it about?")} /></label>{/if}
    <Letter bind:this={sheet} bind:vouched bind:vows bind:read {under} begun={text !== String(input.text ?? "")} request={r.id} {text} topics={input.topics ?? []} more={{ to: input.to, files: input.files, private: input.private, written: input.written, draft: input.draft, vows: input.vows, doubts: input.doubts }} check={d.check} change={(x) => (text = x)} bind:unsure seen={(c) => (live = c)} ending={!!r.email} beside={input.ours ? ours : undefined}>
      {#snippet head()}<To check={goes} name={r.name} {only} flip={() => (only = !only)} />{/snippet}
      <Goes check={goes} files={along} drop={(i) => along.splice(i, 1)} />
      {#snippet tools()}{#if text !== input.text}<Spell {text} request={r.id} change={(x) => (text = x)} />{/if}{#if !rings}<button type="button" class="b sm" disabled={putting.now} onclick={() => picker?.click()}><Icon name="clip" size={14} />{t("Anhängen", "Attach")}</button><input type="file" multiple hidden bind:this={picker} onchange={(e) => (attach(e.currentTarget.files), (e.currentTarget.value = ""))} />{/if}{/snippet}
    </Letter>
    {#if usual && kind === "sendAnswer" && !(back && bare)}<p class="small t2 lay">{why!.says}</p>{/if}
    {#if putting.fault}<Fault fault={asFault(putting.fault)} small />{/if}
    {#if input.promise}<p class="small t2 promise"><Icon name="calendar" size={14} />{t(`Darin versprichst du etwas bis ${day(input.promiseDay)}: ${input.promise}. Ich erinnere dich.`, `It promises something by ${day(input.promiseDay)}: ${input.promise}. I will remind you.`)}</p>{/if}
  {:else if rings}
    {@render meanwhile()}
  {:else if kind === "question"}
    <div class="ask">
      <h3>{question1}</h3>
      {#if more}<p>{more}</p>{/if}
      {#if card.why}<p class="t2">{card.why}</p>{/if}
      {#if r?.call}{@render number(r)}{/if}
      {#if !ringing}<form onsubmit={(e) => (e.preventDefault(), say.trim() && void said(say.trim()))}>
        <input class="in" bind:value={say} placeholder={t("Ein Satz genügt mir", "One sentence is enough")} aria-label={card.title} />
        <button class="b p l" disabled={!say.trim() || doing.now}>{t("Sagen", "Tell")}</button>
      </form>{/if}
      {@render meanwhile()}
    </div>
  {:else if kind === "handover"}
    <div class="ask">
      <p class="small t2">{t("Das kann nur einer von euch:", "Only one of you can do this:")}</p>
      <h3>{question1}</h3>
      {#if more}<p>{more}</p>{/if}
      {#if card.why}<p class="t2">{card.why}</p>{/if}
      {#if !ringing}<form onsubmit={(e) => (e.preventDefault(), void done())}>
        <input class="in" bind:value={say} placeholder={t("Ein Satz dazu (freiwillig)", "A word about it (optional)")} aria-label={t("Was soll ich dazu schreiben?", "What should I write about it?")} />
        <button class="b p l" class:early disabled={early || doing.now}>{t("Ist erledigt", "It is done")}</button>
      </form>{/if}
      {@render meanwhile()}
    </div>
  {:else if question}
    <div class="ask">
      <h3>{card.title}</h3>
      {#if card.why}<p class="t2">{card.why}</p>{/if}
    </div>
    <div class="whole"><Outside input={question} customer={r?.name} change={(x) => Object.assign(ask, x)} /><End bind:this={foot} bind:read {under} pad={question.meanwhile ? 16 : 52} /></div>
  {:else if kind === "todo"}
    <div class="ask">
      <p class="small t2">{t("Das steht noch aus:", "This is still to be done:")}</p>
      <h3>{card.title}</h3>
      {#if card.why}<p class="t2">{card.why}</p>{/if}
    </div>
  {:else if kind === "sudden" || kind === "growing"}
    <div class="ask">
      <h2>{name}</h2>
      {#if cause}<p class="lead">{cause}</p>{/if}
      {#if end}<div class="end"><Icon name="arrow" size={16} /><div><p>{end}</p>{#if input.words}<Ready words={input.words} />{/if}</div></div>{/if}
      {#if kind === "sudden" && d.same?.length}
        <div class="faces">{#each d.same.slice(0, 8) as p (p.id)}<a href="/requests/{p.id}" title={p.name}><Avatar name={p.name} size={32} /></a>{/each}<span class="t2 small">{t(`${d.same.length} warten auf eine Antwort`, `${d.same.length} are waiting for an answer`)}</span></div>
        <Letter bind:this={sheet} bind:unsure bind:vouched bind:read {under} begun={text !== String(input.text ?? "")} request={d.same[0]!.id} {text} topics={d.topic ? [d.topic.id] : []} greeting={d.hello} change={(x) => (text = x)}>
          {#snippet head()}<p class="all"><Icon name="team" size={14} /><span>{t(`So liest es ${first(d.same![0]!.name)}. Die anderen ${d.same!.length - 1} bekommen dasselbe mit ihrem Namen.`, `This is how ${first(d.same![0]!.name)} reads it. The other ${d.same!.length - 1} get the same with their name.`)}</span></p>{/snippet}
        </Letter>
      {/if}
    </div>
  {:else if kind === "others"}
    <div class="ask">
      <h2>{card.title}</h2>
      {#if card.why}<p class="lead">{card.why}</p>{/if}
      <div class="folk" role="group" aria-label={t("Wer es bekommt", "Who gets it")}>{#each d.same ?? [] as p (p.id)}<button type="button" class="b sm" class:spared={spared.includes(p.id)} aria-pressed={!spared.includes(p.id)} title={p.gist} onclick={() => spare(p.id)}><Avatar name={p.name} size={20} />{p.name}<Icon name={spared.includes(p.id) ? "plus" : "x"} size={12} /></button>{/each}</div>
      {#if those.length}<Letter bind:this={sheet} bind:unsure bind:vouched bind:read {under} begun={text !== String(input.text ?? "")} request={those[0]!.id} {text} topics={d.topic ? [d.topic.id] : []} check={d.check} greeting={hello} change={(x) => (text = x)}>
        {#snippet head()}{#if those.length > 1}<p class="all"><Icon name="team" size={14} /><span>{t(`So liest es ${first(those[0]!.name)}. Alle anderen bekommen dasselbe mit ihrem Namen.`, `This is how ${first(those[0]!.name)} reads it. Everyone else gets the same with their name.`)}</span></p>{/if}{/snippet}
      </Letter>{/if}
    </div>
  {:else if kind === "trustTopic"}
    <div class="ask">
      <h2>{card.title}</h2>
      <p class="lead">{card.why}</p>
      {#if d.topic}
        <div class="tells"><p class="small t2">{t("Das würde ich sagen:", "I would say this:")}</p><p>{d.topic.tell}</p>{#if d.topic.files?.length}<Attached files={d.topic.files} small />{/if}</div>
        <p class="small t2">{t("Unfälle, Beschwerden, Geld zurück, Kündigungen, Rechtliches und alles, was ich nicht belegen kann, kommen weiter zu dir. Ändern kannst du es jederzeit.", "Accidents, complaints, money back, cancellations, legal matters and anything I cannot trace still come to you. You can change this at any time.")}</p>
      {/if}
    </div>
  {:else if kind === "often"}
    <div class="ask">
      <h2>{card.title}</h2>
      {#if card.why}<p class="lead">{card.why}</p>{/if}
      {#if d.topic}
        <div class="tells"><p class="small t2">{t("Das lesen Kunden dort:", "This is what customers read there:")}</p><p>{d.topic.tell}</p>{#if d.topic.files?.length}<Attached files={d.topic.files} small />{/if}</div>
        <a class="lk small" href="/topics/{d.topic.id}">{d.topic.released ? t(`Zum Thema „${d.topic.title}“`, `To the topic “${d.topic.title}”`) : t("Stimmt etwas nicht? Im Thema ändern", "Something not right? Change it in the topic")}</a>
      {/if}
    </div>
  {:else if kind === "along"}
    <div class="ask">
      <h2>{card.title}</h2>
      <p class="lead">{card.why}</p>
      <Attached files={d.files ?? []} />
    </div>
  {:else if kind === "keep" || kind === "renew" || kind === "changeTopic"}
    <div class="ask">
      <h2>{name}</h2>
      {#if card.why}<p class="lead">{card.why}</p>{/if}
      <div class="tells"><Change {input} topic={d.topic} /></div>
      {#if d.topic}<a class="lk small" href="/topics/{d.topic.id}">{t(`Zum Thema „${d.topic.title}“`, `To the topic “${d.topic.title}”`)}</a>{/if}
    </div>
  {:else if kind === "holidays" || kind === "news"}
    {@const says = kind === "news" ? input.text : d.holiday?.shut}
    <div class="ask">
      <h2>{card.title}</h2>
      {#if card.why}<p class="lead">{card.why}</p>{/if}
      {#if says}<div class="tells"><p class="small t2">{t("Kunden erfahren dann:", "Customers then hear:")}</p><p>{says}</p></div>{/if}
      <form onsubmit={(e) => (e.preventDefault(), say.trim() && void (kind === "news" ? tellAll({ text: say.trim() }) : holidays({ say: say.trim() })))}>
        <input class="in" bind:value={say} autocomplete="off" placeholder={t("Anders? Ein Satz genügt mir.", "Different? One sentence is enough.")} aria-label={t("Was sollen Kunden stattdessen erfahren?", "What should customers hear instead?")} />
        <button class="b l" disabled={!say.trim() || doing.now}>{t("So sagen", "Tell them this")}</button>
      </form>
      {#if kind === "news"}<a class="lk small" href="/requests/{card.ref?.split("/")[1]}">{t("Zum Anruf", "To the call")}</a>{/if}
    </div>
  {:else if kind === "forgetPerson"}
    <div class="ask">
      <h2>{card.title}</h2>
      {#if because}<p class="lead">{because}</p>{/if}
    </div>
    <div class="told"><Forgetting ref={input.ref} input={forgets} change={(x) => (forgets = { ...forgets, ...x })} /><Parting customer={Number(String(input.ref).split("/")[1])} bind:this={parting} /></div>
    {#if card.without}<p class="small t2">{t("Wenn nicht: ", "If not: ")}{card.without}</p>{/if}
  {:else}
    <div class="ask">
      <h2>{name}</h2>
      {#if card.why}<p class="lead">{card.why}</p>{/if}
      {#each [input.text, input.say] as x, i (i)}{#if x && !card.title.includes(x)}<div class="tells"><p>{x}</p></div>{/if}{/each}
      {#if card.without}<p class="small t2">{t("Wenn nicht: ", "If not: ")}{card.without}</p>{/if}
    </div>
  {/if}

  {#if passed}
    <div class="passed" role="status">
      <p><b>{passed.says}</b> {t("Was du geschrieben hast, ist noch da.", "What you wrote is still here.")}</p>
      <div class="acts">{#if passed.text}<button class="b sm" aria-expanded={seeing} onclick={() => (seeing = !seeing)}>{seeing ? t("Zuklappen", "Close") : passed.card ? t("Ansehen", "See it") : t("Antwort ansehen", "See the answer")}</button>{/if}<button class="b sm" onclick={() => leave()}>{passed.card ? t("Deine nehmen", "Take yours") : t("Meins verwerfen und weiter", "Drop mine and go on")}</button></div>
      {#if seeing}<blockquote>{passed.text}</blockquote>{/if}
    </div>
  {/if}
  {#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}
  {#if forgot && !along.length && text.includes(forgot.word)}<p class="offer" role="alert"><span>{t(`Darin steht „${forgot.word}“, es hängt aber nichts an.`, `It says “${forgot.word}”, but nothing is attached.`)}</span><button class="b sm" disabled={putting.now} onclick={() => picker?.click()}><Icon name="clip" size={14} />{t("Datei anhängen", "Attach a file")}</button><button class="b sm" disabled={doing.now} onclick={forgot.anyway}>{t("Ohne Anhang senden", "Send without a file")}</button></p>{/if}
  {#if shifts && text.includes(shifts)}<p class="offer" role="status"><span>{t(`Darin steht „${shifts}“. Morgen ist das ein anderer Tag. Ändere es im Text, oder sag mir, was dort stehen soll.`, `It says “${shifts}”. Tomorrow that is another day. Change it in the text, or tell me what it should say.`)}</span><button class="b sm" disabled={doing.now} onclick={() => sendAt(ahead(1, 8), true)}>{t("Trotzdem morgen um 8", "Tomorrow at 8 all the same")}</button></p>{/if}

  {#if asking}
    <form class="them" onsubmit={(e) => (e.preventDefault(), has && void askThem())}>
      <label class="field"><span>{t("Wer könnte es wissen?", "Who may know it?")}</span><input type="email" autocomplete="off" list="them-{card.id}" bind:value={whom} placeholder={t("Mailadresse, zum Beispiel teile@lieferant.de", "Mail address, such as parts@supplier.com")} {@attach (n: HTMLInputElement) => n.focus()} /></label>
      <datalist id="them-{card.id}">{#each before.value?.people ?? [] as p (p.address)}<option value={p.address}>{p.name}</option>{/each}</datalist>
      <label class="field"><span>{t("Was wollen wir wissen? (freiwillig)", "What do we want to know? (optional)")}</span><input autocomplete="off" bind:value={what} placeholder={t("Sonst lese ich es aus der Anfrage", "Else I take it from the request")} /></label>
      <div class="acts"><button class="b p l" disabled={!has || doing.now}>{t("Frage schreiben", "Write the question")}</button><button type="button" class="b q l" onclick={() => (asking = false)}>{t("Doch nicht", "Never mind")}</button></div>
    </form>
  {:else if giving}
    <form class="tell" onsubmit={(e) => (e.preventDefault(), void give(giving!))}>
      <input class="in" bind:value={hint} autocomplete="off" placeholder={t(`Ein Satz an ${first(giving.name)} (freiwillig): Schau bitte, ob L noch da ist.`, `A word to ${first(giving.name)} (optional): Please look whether L is still there.`)} aria-label={t(`Ein Satz an ${first(giving.name)}`, `A word to ${first(giving.name)}`)} onkeydown={(e) => e.key === "Escape" && ((giving = undefined), e.stopPropagation())} {@attach (n: HTMLInputElement) => n.focus()} />
      <button class="b p l" disabled={doing.now}>{t(`An ${first(giving.name)} geben`, `Give it to ${first(giving.name)}`)}</button>
      <button type="button" class="b q l" onclick={() => (giving = undefined)}>{t("Doch nicht", "Never mind")}</button>
    </form>
  {:else if moving}
    <form class="tell" onsubmit={(e) => (e.preventDefault(), onto && void later(onto))}>
      <input class="in" type="date" min={local(ahead(1, 12)).slice(0, 10)} bind:value={onto} aria-label={t("Kommt wieder am", "Comes back on")} onkeydown={(e) => e.key === "Escape" && ((moving = false), e.stopPropagation())} {@attach (n: HTMLInputElement) => n.focus()} />
      <button class="b p l" disabled={!onto || doing.now}>{t("Dann wieder", "Again then")}</button>
      <button type="button" class="b q l" onclick={() => (moving = false)}>{t("Doch nicht", "Never mind")}</button>
    </form>
  {:else if ringing && r}
    <Ring {r} missed={!rings} done={(reached) => leave(reached)} cancel={() => (ringing = false)} />
  {:else if telling}
    <form class="tell" onsubmit={(e) => (e.preventDefault(), say.trim() && void change())}>
      <input class="in" bind:this={field} bind:value={say} placeholder={kind === "bare" ? t("Was soll ich wissen? Zum Beispiel: Größe L kommt am Montag.", "What should I know? Such as: Size L comes on Monday.") : t("Was soll anders sein? Zum Beispiel: Biete ihr einen Rückruf an.", "What should be different? Such as: Offer her a call back.")} aria-label={kind === "bare" ? t("Was soll ich wissen?", "What should I know?") : t("Was soll anders sein?", "What should be different?")} onkeydown={(e) => e.key === "Escape" && ((telling = false), e.stopPropagation())} />
      <button class="b p l" disabled={!say.trim() || doing.now}>{kind === "bare" ? t("Sagen", "Tell") : t("Neu schreiben", "Write anew")}</button>
      <button type="button" class="b q l" onclick={() => (telling = false)}>{t("Doch nicht", "Never mind")}</button>
    </form>
  {:else}
    {#if bar}<div class="veil" aria-hidden="true"><i></i></div>{/if}
    <div class={["acts", bar && "bar"]}>
      {#if main}<button class="b p l" class:early disabled={early || doing.now || main.off} onclick={main.press} title={both} aria-keyshortcuts="Control+Enter Meta+Enter"><Icon name={main.icon} size={14} />{main.label}</button>{/if}
      {#if passed}
        <!-- Said above: send it all the same, or drop it. -->
      {:else if rings || letter || question}
        {#if rings}<button class="b l" disabled={doing.now} onclick={missed}>{t("Nicht erreicht", "No answer")}</button>{/if}
        {#if lacks && !rings}<button class="b l" disabled={early || doing.now || nowhere} onclick={() => send()}>{t("Trotzdem senden", "Send all the same")}</button>{/if}
        <button class="b l" disabled={doing.now} onclick={tellMe}><Icon name="ai" size={14} />{kind === "bare" && !text.trim() ? t("Sag mir etwas dazu", "Tell me about it") : t("Sag, was anders soll", "Say what to change")}</button>
      {:else if kind === "question" || kind === "handover"}
        {#if r && here.me?.tools}<button class="b l" disabled={talk.busy} onclick={look}><Icon name="search" size={14} />{t("Sieh in den anderen Apps nach", "Look in the other apps")}</button>{/if}
        <button class="b l" onclick={mine}><Icon name={r?.email || !r?.call ? "write" : "phone"} size={14} />{r?.email || !r?.call ? t("Selbst antworten", "Answer it myself") : t("Ich habe angerufen", "I called them")}</button>
      {:else if kind === "sudden" && (d.same?.length ?? 0) < 2}
        {#if d.topic}<a class="b l" href="/topics/{d.topic.id}">{t("Wer fragt danach?", "Who is asking?")}</a>{/if}
      {:else if kind === "sudden"}
        <button class="b l" disabled={doing.now} onclick={() => no(t("Gut, dann beantworte ich sie einzeln.", "All right, I answer them one by one."))}>{t("Lieber einzeln", "Rather one by one")}</button>
      {:else if kind === "holidays"}
        {#if d.holiday?.shut}<button class="b l" disabled={doing.now} onclick={() => holidays({ usual: true })}>{t("Wie immer offen", "Open as always")}</button>{/if}
      {:else if kind === "growing"}
        {#if d.topic}<a class="b l" href="/topics/{d.topic.id}">{t("Wer fragt danach?", "Who is asking?")}</a>{/if}
      {:else}
        {@const [label, did] = { todo: [t("Nicht mehr nötig", "No longer needed"), t("Gut, dann nicht.", "All right, then not.")], trustTopic: [t("Zeig mir weiter jede", "Keep showing me each"), t("Gut, ich zeige dir weiter jede.", "All right, I go on showing you each one.")], news: [t("Nein, nur für uns", "No, only for us"), t("Gut, das bleibt unter uns.", "All right, that stays between us.")], others: [t("Nein, so lassen", "No, leave it"), t("Gut, ich schreibe niemandem.", "All right, I write to nobody.")], renew: [t("Nein, so lassen", "No, leave it"), t("Gut, es bleibt, wie es ist.", "All right, it stays as it is.")], along: [t("Lieber von Hand", "Rather by hand"), t("Gut, ihr hängt es weiter selbst an.", "All right, you go on attaching it yourselves.")], forgetPerson: [t("Doch nicht löschen", "Do not delete after all"), t("Gut, es bleibt gespeichert.", "All right, it stays.")], keep: [t("Nur dieses Mal", "Only this time"), t("Gut, das galt nur dieses Mal.", "All right, it was only for this time.")] }[kind] ?? [t("Lieber nicht", "Rather not"), t("Gut, dann nicht.", "All right, then not.")]}
        <button class="b l" disabled={doing.now} onclick={() => no(did!)}>{label}</button>
      {/if}
      {#if ways.length}<Menu label={t("Mehr", "More")} class="b l round" items={ways}><Icon name="dots" size={16} /></Menu>{/if}
    </div>
  {/if}
  {#if letter && r}
    <!-- What comes while one types stands below the yes: that keeps its place under the hand. -->
    {#if foreign && kind !== "sendAnswer" && text.trim()}<p class="offer"><span>{t(`Angefragt wurde auf ${tongue(foreign)}.`, `The request is in ${tongue(foreign)}.`)}</span><button class="b sm" disabled={doing.now} onclick={translate}><Icon name="ai" size={14} />{t("Von mir übersetzen lassen", "Have me translate it")}</button></p>{/if}
    {#if !input.promise && remind}<p class="offer"><span>{t(`Ich erinnere dich ${onDay(remind.day)}.`, `I will remind you ${onDay(remind.day)}.`)}</span><button class="b sm" onclick={() => (remind = undefined)}>{t("Doch nicht", "Never mind")}</button></p>
    {:else if !input.promise && names}<p class="offer"><span>{t("Darin versprichst du etwas.", "It promises something.")}</span><button class="b sm" onclick={() => (remind = names)}><Icon name="calendar" size={14} />{t(`${onDay(names.day).replace(/^./, (c) => c.toUpperCase())} erinnern`, `Remind me ${onDay(names.day)}`)}</button></p>{/if}
  {/if}
  {/if}
</article>

<style>
  .d {
    outline: 0;
  }
  .whole {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  .told :global(section:has(.letter)) {
    display: none; /* our answer has said it already */
  }
  .whole > :global(i) {
    position: absolute;
  }
  .over {
    outline: 2px dashed var(--mute);
    outline-offset: 10px;
    border-radius: var(--r-md);
  }
  .ours {
    padding: 16px 18px;
    border-top: 1px solid var(--hl);
    color: var(--t2);
    line-height: 1.6;
    white-space: pre-line;
  }
  .ours .small {
    margin-bottom: 4px;
    color: var(--mute);
    line-height: 1.75;
  }
  .old {
    opacity: 0.55;
  }
  @container (min-width: 620px) {
    .ours {
      border-top: 0;
      border-left: 1px solid var(--hl);
    }
  }
  .offer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .d {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  header {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  header .mid {
    min-width: 0;
  }
  h2 {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.25;
    text-wrap: balance;
  }
  h3 {
    max-width: 34ch;
    font-size: 1.375rem;
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.25;
    text-wrap: balance;
  }
  header p {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 21px;
    margin-top: 2px;
    overflow: clip;
  }
  /* What begins a line has its stroke outside, where nobody sees it. */
  header p > * {
    position: relative;
  }
  header p > *::before {
    content: "";
    position: absolute;
    top: 50%;
    left: -11px;
    width: 1px;
    height: 10px;
    background: var(--hl3);
    transform: translateY(-50%);
  }
  .tel {
    display: inline-flex;
    align-items: center;
    justify-self: start;
    gap: 10px;
    min-height: 44px;
    color: var(--ink);
    font-size: var(--t-title);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    text-decoration: none;
  }
  .when::first-letter {
    text-transform: uppercase;
  }
  .tel:hover {
    text-decoration: underline;
    text-underline-offset: 4px;
  }
  .lay {
    margin-bottom: -8px;
  }
  .lk2:hover {
    color: var(--ink);
  }
  .late {
    color: var(--ink);
    font-weight: 500;
  }
  /* It keeps its look while it takes no press yet. */
  .early:disabled {
    opacity: 1;
  }
  /* It comes while one types: so it stands where one looks then, above the yes, wherever the page is. */
  .passed {
    position: sticky;
    z-index: 3;
    bottom: 96px;
    display: grid;
    gap: 10px;
    padding: 14px 18px;
    border-radius: var(--r-md);
    background: linear-gradient(var(--field), var(--field)), var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    line-height: 1.5;
  }
  .passed blockquote {
    max-height: 38vh;
    overflow-y: auto;
    white-space: pre-line;
  }
  .word {
    align-items: center;
    color: var(--ink);
  }
  q {
    quotes: none;
    color: var(--ink);
  }
  .all {
    display: flex;
    gap: 8px;
    padding: 10px 18px;
    border-bottom: 1px solid var(--hl);
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .all :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .urgent {
    color: var(--warn-ink);
    font-weight: 500;
  }
  blockquote {
    max-width: 72ch;
    margin: 0;
    padding-left: 16px;
    border-left: 2px solid var(--hl3);
    color: var(--t2);
    line-height: 1.55;
  }
  .why {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    color: var(--t2);
    line-height: 1.45;
  }
  .why :global(svg) {
    margin-top: 2px;
  }
  .grave,
  .besides {
    color: var(--ink);
    font-weight: 500;
  }
  .grave :global(svg) {
    color: var(--warn);
  }
  .to {
    max-width: 420px;
  }
  .promise {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .ask {
    display: grid;
    gap: 10px;
  }
  .ask .lead {
    line-height: 1.5;
  }
  .ask form,
  .tell {
    display: flex;
    gap: 8px;
    margin-top: 6px;
  }
  .them {
    display: grid;
    gap: 14px;
    max-width: 520px;
  }
  .in {
    min-height: 44px;
  }
  .ask form .b,
  .tell .b {
    height: 44px;
  }
  .mean {
    display: grid;
    gap: 8px;
    margin-top: 6px;
    padding: 14px 18px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .mean textarea {
    min-height: 0;
    padding: 0;
    border: 0;
    background: none;
    line-height: 1.55;
    resize: none;
    field-sizing: content;
  }
  .mean div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
  }
  .end {
    display: flex;
    gap: 10px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-weight: 500;
    line-height: 1.45;
  }
  .end > :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .faces {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: 6px;
  }
  .faces a {
    border-radius: 50%;
    transition: transform var(--d2) var(--ease);
  }
  .faces a:hover {
    transform: translateY(-3px);
  }
  .faces span {
    margin-left: 8px;
  }
  .folk {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .spared {
    opacity: 0.6;
    text-decoration: line-through;
  }
  .acts :global(.b.l.round) {
    width: var(--h-l);
  }
  /* The yes stays in reach while one reads: above the line, as long as the card is in sight. Not on a
     phone, where it would cover what is to be read, and not where a fact in the answer stands nowhere:
     then one meets that first. */
  .veil {
    display: none;
  }
  @media (min-width: 721px) {
    .bar {
      position: sticky;
      z-index: 2;
      bottom: 92px;
    }
    .passed {
      bottom: 150px;
    }
    /* What runs on below fades out before it, down to the lower edge of the window (as in the kit's Proposal). */
    .veil {
      position: absolute;
      z-index: 1;
      inset: 0 -4px;
      display: flex;
      align-items: flex-end;
      overflow: clip;
      pointer-events: none;
    }
    .veil i {
      position: sticky;
      bottom: 0;
      flex: 1;
      height: 156px;
      margin-bottom: -92px;
      background: linear-gradient(var(--shade, var(--surface)), var(--shade, var(--surface))), var(--bg-page);
      mask: linear-gradient(transparent, #000 20px);
    }
  }
  .tells {
    display: grid;
    gap: 6px;
    padding: 14px 18px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.55;
    white-space: pre-line;
  }
  @media (max-width: 720px) {
    .ours {
      padding: 14px;
    }
    .acts {
      gap: 6px;
    }
    .acts :global(.b.l) {
      padding: 0 13px;
      font-size: var(--t-sm);
    }
    .acts :global(.b.l.round) {
      padding: 0;
    }
    /* What it says can be long: a row of its own, and under the thumb. */
    .acts > .p {
      flex: 1 0 100%;
      justify-content: center;
    }
    .ask form,
    .tell {
      flex-wrap: wrap;
    }
    .ask form .in,
    .tell .in {
      flex-basis: 100%;
    }
  }
</style>
