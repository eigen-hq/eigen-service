<script lang="ts">
  import { at, call, data, go, lazy, pages, t, things, type Proposal } from "@cell/app";
  import Frame from "@cell/app/Frame.svelte";
  import type { Hit } from "@cell/app/Line.svelte";
  import Pages from "@cell/app/Pages.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Start from "@cell/app/Start.svelte";
  import { api, live } from "./api.ts";
  import { noted } from "./back.ts";
  import { keys, left, press } from "./keys.svelte.ts";
  import Keys from "./Keys.svelte";
  import Today from "./pages/Today.svelte";
  import "./cards.ts";

  pages({
    "/": Today,
    "/requests": lazy(() => import("./pages/Requests.svelte")),
    "/requests/:id": lazy(() => import("./pages/Request.svelte")),
    "/topics": lazy(() => import("./pages/Topics.svelte")),
    "/topics/:id": lazy(() => import("./pages/Topic.svelte")),
    "/settings/log": lazy(() => import("./pages/Log.svelte")),
    "/settings/look": lazy(() => import("./pages/Look.svelte")),
    "/settings*": lazy(() => import("./pages/Settings.svelte")),
  });
  things((ref) => {
    const [kind, id] = ref.split("/");
    return kind === "request" ? `/requests/${id}` : kind === "topic" ? `/topics/${id}` : kind === "topics" ? "/topics" : kind === "box" || kind === "house" ? "/settings" : undefined;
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
  const todo = $derived((today.value?.decisions.length ?? 0) + (today.value?.more ?? 0));
  const broken = $derived(today.value?.boxes.some((b) => b.fault));

  $effect(noted);

  const find = async (q: string): Promise<Hit[]> => {
    const [r, l] = await Promise.all([api.findRequests({ text: q, limit: 5 }), api.listTopics()]);
    const low = q.toLowerCase();
    return [
      ...l.topics.filter((x) => x.title.toLowerCase().includes(low)).slice(0, 2).map((x): Hit => ({ href: `/topics/${x.id}`, title: x.title, sub: t("Thema", "Topic"), icon: "book" })),
      ...r.requests.map((x): Hit => ({ href: `/requests/${x.id}`, title: x.name, sub: x.gist })),
    ];
  };
</script>

<svelte:window onkeydown={press} onclickcapture={left} />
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
      tabs={at.path.startsWith("/settings")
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
      <Pages {me} {today} decisions={today.value?.decisions ?? []} />
    </Frame>
    {#if keys.shown}<Sheet title={t("Was die Tasten tun", "What the keys do")} onclose={() => (keys.shown = false)}><Keys /></Sheet>{/if}
  {/snippet}
</Start>

<style>
  /* The keyboard goes on from the page when what had it is gone: there is nothing on it to press. */
  :global(.page[tabindex="-1"]:focus-visible) {
    outline: 0;
  }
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
