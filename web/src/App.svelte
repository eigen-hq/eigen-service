<script lang="ts">
  import { at, call, data, go, t, things, type Proposal } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Frame from "@cell/app/Frame.svelte";
  import type { Hit } from "@cell/app/Line.svelte";
  import Start from "@cell/app/Start.svelte";
  import { api, live } from "./api.ts";
  import Look from "./pages/Look.svelte";
  import Log from "./pages/Log.svelte";
  import Request from "./pages/Request.svelte";
  import Requests from "./pages/Requests.svelte";
  import Settings from "./pages/Settings.svelte";
  import Today from "./pages/Today.svelte";
  import Topic from "./pages/Topic.svelte";
  import Topics from "./pages/Topics.svelte";
  import "./cards.ts";

  things((ref) => {
    const [kind, id] = ref.split("/");
    return kind === "request" ? `/requests/${id}` : kind === "topic" ? `/topics/${id}` : kind === "box" || kind === "house" ? "/settings" : undefined;
  });
  // A step about a request is decided where the conversation stands.
  $effect(() => {
    const id = Number(/^\/proposals\/(\d+)$/.exec(at.path)?.[1]);
    if (id) void call<Proposal>("getProposal", { id }).then((p) => {
      const to = p.ref?.startsWith("request/") ? p.ref.slice(8) : (p.input as { request?: number }).request;
      if (at.path === `/proposals/${id}` && to) void go(`/requests/${to}`, true);
    }, () => {});
  });
  const today = data(() => api.getToday(), live);
  const part = $derived(at.path.split("/").filter(Boolean));
  const id = $derived(Number(part[1]) || 0);
  const todo = $derived((today.value?.decisions.length ?? 0) + (today.value?.more ?? 0));
  const broken = $derived(today.value?.boxes.some((b) => b.fault));

  const find = async (q: string): Promise<Hit[]> => {
    const [r, l] = await Promise.all([api.findRequests({ text: q, limit: 5 }), api.listTopics()]);
    const low = q.toLowerCase();
    return [
      ...l.topics.filter((x) => x.title.toLowerCase().includes(low)).slice(0, 2).map((x): Hit => ({ href: `/topics/${x.id}`, title: x.title, sub: t("Thema", "Topic"), icon: "book" })),
      ...r.requests.map((x): Hit => ({ href: `/requests/${x.id}`, title: x.name, sub: x.gist })),
    ];
  };
</script>

<Start>
  {#snippet children(me)}
    <Frame
      title="Service"
      {me}
      {find}
      mood={broken ? "warn" : "ok"}
      areas={[
        { href: "/", label: t("Heute", "Today"), icon: "sun", count: todo },
        { href: "/requests", label: t("Anfragen", "Requests"), icon: "chat" },
        { href: "/topics", label: t("Themen", "Topics"), icon: "book" },
      ]}
      tabs={part[0] === "settings"
        ? [
            { href: "/settings", label: t("Wie ich arbeite", "How I work") },
            { href: "/settings/log", label: t("Verlauf", "What was done") },
            { href: "/settings/look", label: t("Darstellung", "Look") },
          ]
        : []}
      ideas={[
        t("Was fragen Kunden diese Woche am meisten?", "What do customers ask most this week?"),
        t("Ab Montag kostet die Inspektion 95 Euro", "From Monday the service costs 95 euros"),
        t("Frau Berger hat angerufen, sie braucht ihr Rad bis Freitag", "Mrs Berger called, she needs her bike by Friday"),
        t("Wer wartet am längsten?", "Who has been waiting longest?"),
      ]}
    >
      {#if !part.length}<Today {me} {today} />
      {:else if part[0] === "requests" && id}{#key id}<Request {id} {me} />{/key}
      {:else if part[0] === "requests"}<Requests decisions={today.value?.decisions ?? []} />
      {:else if part[0] === "topics" && id}{#key id}<Topic {id} />{/key}
      {:else if part[0] === "topics"}<Topics />
      {:else if part[0] === "settings"}
        {#if part[1] === "log"}<Log />{:else if part[1] === "look"}<Look />{:else}<Settings {me} />{/if}
      {:else}<div class="page"><Empty mood="think" title={t("Hier ist nichts.", "There is nothing here.")} text={t("Die Adresse stimmt nicht, oder es wurde gelöscht.", "The address is wrong, or it was deleted.")}><a class="b p l" href="/">{t("Zu heute", "To today")}</a></Empty></div>{/if}
    </Frame>
  {/snippet}
</Start>

<style>
  :global(html .field select:not([multiple], [size])) {
    padding-right: 34px;
    appearance: none;
    background-image: url("/caret.svg");
    background-position: right 12px center;
    background-size: 14px;
    background-repeat: no-repeat;
    cursor: pointer;
  }
</style>
