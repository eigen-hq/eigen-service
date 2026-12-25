import { type APIRequestContext, expect, test } from "@playwright/test";

// A person's own assistant speaks MCP with the app. What it did is looked at on the page, where a colleague sees it.

type Card = { proposal: number; title: string; yes?: string; text?: string; holds?: string[]; hint?: string; lost?: string[]; request?: { id: number } };

const assistant = (request: APIRequestContext) => {
  const call = async (name: string, args: object = {}) => {
    const r = await request.post("/mcp", { headers: { accept: "application/json, text/event-stream" }, data: { jsonrpc: "2.0", id: 1, method: "tools/call", params: { name, arguments: args } } });
    const { result } = await r.json();
    return { failed: !!result.isError, says: JSON.parse(result.content[0].text) };
  };
  return {
    does: async (name: string, args: object = {}) => {
      const x = await call(name, args);
      expect(x.failed, JSON.stringify(x.says)).toBe(false);
      return x.says;
    },
    refused: async (name: string, args: object = {}) => {
      const x = await call(name, args);
      expect(x.failed, JSON.stringify(x.says)).toBe(true);
      return x.says;
    },
  };
};

test("A1 what waits is heard in the words of what a yes does, and a yes does exactly that", async ({ page, request }) => {
  const ai = assistant(request);
  const today = await ai.does("getToday");
  const emily: Card = today.decisions.find((d: Card) => d.title.includes("Emily Carter"));
  expect(emily.title).toContain("eine Probefahrt ist kostenlos");
  expect(emily.text).toContain("a test ride is free"); // nothing more to fetch before it is read out
  // A yes to something else is no yes to this.
  expect((await ai.refused("acceptProposal", { id: emily.proposal, title: "Emily antworten" })).next).toContain(emily.title);
  await ai.does("acceptProposal", { id: emily.proposal, title: emily.title });
  await page.goto(`/requests/${emily.request!.id}`);
  await expect(page.getByText("Beantwortet. Emily ist am Zug.")).toBeVisible();
  await expect(page.getByRole("article", { name: "Antwort an Emily Carter" })).toBeHidden();

  // The words someone gives themselves: a card says what is in them that stands nowhere, and that a promise is not noted.
  const card: Card = await ai.does("sendAnswer", { request: "Mehmet", text: "Hallo Mehmet,\n\nJana legt dir die Beläge morgen zurück." });
  expect(card.title).toContain("Jana legt dir die Beläge morgen zurück.");
  expect(card.hint).toContain("promiseDay");
  await page.goto(`/?card=c${card.proposal}`);
  await expect(page.getByRole("article", { name: "Antwort an Mehmet Aydın" })).toContainText("Jana legt dir die Beläge morgen zurück.");
});

test("A2 a new price is said in one sentence, and confirmed there and then", async ({ page, request }) => {
  const ai = assistant(request);
  const add = "Eine Durchsicht kostet ab 1. Januar 75 €, beim E-Bike 95 €.";
  const card: Card = await ai.does("changeTopic", { topic: "Werkstatt", replace: "Eine Durchsicht kostet 69 €, beim E-Bike 89 €.", add, released: true });
  expect(card.title).toContain(add);
  expect(card.lost).toEqual(["Eine Durchsicht kostet 69 €, beim E-Bike 89 €."]);
  // Whoever is at the page meanwhile sees the same, with what goes for it.
  await page.goto(`/?card=c${card.proposal}`);
  const seen = page.getByRole("article", { name: "Stimmt das so zu „Werkstatt“?" });
  await expect(seen.locator("mark")).toHaveText(add);
  await expect(seen.locator("s")).toHaveText("Eine Durchsicht kostet 69 €, beim E-Bike 89 €.");
  await ai.does("acceptProposal", { id: card.proposal, title: card.title });
  const now = await ai.does("getTopic", { topic: "Werkstatt" });
  expect(now.tell).toContain(add);
  expect([now.released, now.alone]).toEqual([true, false]);
});

test("A3 what was answered alone is heard, a wrong one put right, and the freedom taken back", async ({ page, request }) => {
  const ai = assistant(request);
  const nora = (await ai.does("getToday")).lately.find((x: { name: string }) => x.name === "Nora Feld");
  expect(nora.says).toContain("von 10 bis 15 Uhr");
  await ai.does("judgeAnswer", { message: nora.message, right: false, say: "Samstags machen wir erst um 11 auf.", correct: true });
  await page.goto(`/requests/${nora.request}`);
  await expect(page.getByRole("article", { name: "Antwort an Nora Feld" })).toContainText("11", { timeout: 15_000 });

  // With a yes it answers alone; without one it asks again.
  const card: Card = await ai.does("trustTopic", { topic: "Rückgaben" });
  expect(card.hint).toMatch(/\d+/);
  await ai.does("acceptProposal", { id: card.proposal, title: card.title });
  expect((await ai.does("getTopic", { topic: "Rückgabe" })).alone).toBe(true);
  expect((await ai.does("askFirst", { topic: "Rückgabe" })).alone).toBe(false);
});

test("A4 a name half remembered is enough, and nobody is deleted over a debt", async ({ page, request }) => {
  const ai = assistant(request);
  await ai.does("createRequest", { name: "Jörg Hartwich", email: "hartwich@mail.example", text: "Ich möchte den Sattel zurückgeben und mein Geld zurück.", channel: "phone" });
  const near = await ai.refused("lookAtForgetting", { ref: "Hartwig" });
  expect(near.detail).toContain("Jörg Hartwich");
  const { first } = await ai.does("lookAtForgetting", { ref: "Hartwich" });
  expect(first.join(" ")).toContain("den Sattel zurückgeben");
  const card: Card = await ai.does("forgetPerson", { ref: "Hartwich" });
  expect(card.hint).toContain("den Sattel zurückgeben");
  await page.goto(`/?card=c${card.proposal}`);
  await expect(page.getByRole("article", { name: /Jörg Hartwich/ })).toContainText("den Sattel zurückgeben");
});
