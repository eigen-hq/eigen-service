import { expect, type Page, test } from "./hands.ts";

// What depends on the day, and what was told to many (docs/stories.md), in a shop that asks about the holidays to come.
const said = (page: Page) => page.locator(".toasts");
const row = (page: Page, title: RegExp) => page.getByRole("complementary", { name: "Der Reihe nach" }).getByRole("button", { name: title });
const read = async (page: Page, op: string, data: object) => (await page.request.post(`/api/${op}`, { data })).json();

test("T32 when we are there on the holidays that come is asked once, before anyone gets a wrong answer", async ({ page }) => {
  const asks = () => page.getByRole("article", { name: /: (Wann seid ihr|Seid ihr) da\?/ });
  await page.goto("/");
  await row(page, /: (Wann seid ihr|Seid ihr) da\?/).click();
  await expect(asks()).toContainText("Bis dahin geht keine Antwort zu diesen Tagen allein raus.");
  // One press, also from the keyboard, and it can be taken back.
  await expect(asks().getByRole("button", { name: /^(An den Feiertagen zu, sonst wie immer|Da haben wir zu|Wie immer offen)$/ }).first()).toBeEnabled();
  await page.keyboard.press("Control+Enter");
  await expect(said(page)).toContainText(/Wer danach fragt, erfährt es ab jetzt|dann wie immer/);
  await expect(asks()).toHaveCount(0);
  await said(page).getByRole("button", { name: "Rückgängig" }).click();
  await row(page, /: (Wann seid ihr|Seid ihr) da\?/).click();
  // Or in one's own words: that is what customers read then.
  const before = (await read(page, "listNotices", {})).notices.length;
  await asks().getByRole("textbox", { name: "Was sollen Kunden stattdessen erfahren?" }).fill("An den Feiertagen sind wir nur von 10 bis 12 Uhr da.");
  await asks().getByRole("button", { name: "So sagen" }).click();
  await expect(said(page)).toContainText("Wer danach fragt, erfährt es ab jetzt.");
  expect((await read(page, "listNotices", {})).notices.length).toBe(before + 1);
});

test("T33 a price that changes on a day stands there with both, and the page says what is told when", async ({ page }) => {
  const year = new Date().getFullYear() + 1;
  await page.goto("/topics");
  await page.getByRole("link", { name: /Durchsicht/ }).first().click();
  const text = page.getByRole("textbox", { name: "Das sage ich Kunden" }), was = await text.inputValue();
  await text.fill(`Eine Durchsicht kostet 69 €, ab 1. März ${year} 75 €.`);
  await page.getByRole("button", { name: "Merken", exact: true }).click();
  await expect(said(page)).toContainText(/Bis 2[89]\. Februar.* sage ich 69 €, ab 1\. März.* 75 €\./);
  await expect(page.getByText("Den alten Preis nehme ich dann selbst aus dem Text.")).toBeVisible();
  await said(page).getByRole("button", { name: "Rückgängig" }).click();
  await expect(text).toHaveValue(was);
});

test("T34 what was wrong in one answer is put right with everyone who got it, without those one takes out", async ({ page }) => {
  for (const name of ["Uwe Kern", "Gerda Lutz", "Ina Pohl"])
    await page.request.post("/ask/api/new", { data: { text: "Was kostet der Versand nach Österreich?", name, email: `${name.split(" ")[0]!.toLowerCase()}@mail.example`, sure: true } });
  let answer = 0;
  await expect(async () => {
    const l = (await read(page, "findRequests", { text: "Versand Österreich", limit: 20 })).requests.filter((r: { name: string; state: string }) => /^(Uwe Kern|Gerda Lutz|Ina Pohl)$/.test(r.name) && r.state === "waiting");
    expect(l).toHaveLength(3);
    const uwe = l.find((r: { name: string }) => r.name === "Uwe Kern");
    const m = (await read(page, "getRequest", { request: uwe.id })).messages.findLast((m: { dir: string }) => m.dir === "out");
    expect(m.state).toBe("sent");
    answer = uwe.id;
  }).toPass({ timeout: 25_000 });
  await page.goto(`/requests/${answer}`);
  await page.getByRole("button", { name: "Passt nicht" }).last().click();
  await page.getByRole("textbox", { name: "Was stimmt stattdessen?" }).fill("Nach Österreich kostet der Versand 12,90 €.");
  await page.getByRole("button", { name: "Nur merken" }).click();
  await page.goto("/");
  await row(page, /Dasselbe habe ich noch 2 Menschen geschrieben/).click({ timeout: 15_000 });
  const card = page.getByRole("article", { name: /Dasselbe habe ich noch 2 Menschen geschrieben/ });
  await expect(card).toContainText("Hallo Gerda");
  await card.getByRole("button", { name: "Gerda Lutz" }).click();
  await expect(card).toContainText("Hallo Ina");
  await card.getByRole("button", { name: "An Ina senden" }).click();
  await expect(said(page)).toContainText("Geht an Ina raus.");
  await said(page).getByRole("button", { name: "Zurückholen" }).click();
  await expect(said(page)).toContainText("Niemand hat etwas bekommen.");
  await expect(card).toBeVisible();
});

test("T35 what a supplier says on the phone needs no answer, and whoever asks for it may hear it", async ({ page }) => {
  await page.goto("/requests");
  await page.getByRole("button", { name: "Anruf notieren" }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("textbox", { name: "Worum geht es?" }).fill("Bremsbeläge kommen eine Woche später.");
  await sheet.getByRole("combobox", { name: "Name" }).fill("Großhandel Meyer");
  await sheet.getByRole("button", { name: /Notieren|Merken|Schreib/ }).click();
  await expect(page.getByText("Beiseitegelegt: Keine Frage, sondern eine Neuigkeit")).toBeVisible({ timeout: 15_000 });
  await page.goto("/");
  await row(page, /Bremsbeläge: Soll ich das allen sagen/).click();
  const card = page.getByRole("article", { name: /Bremsbeläge: Soll ich das allen sagen/ });
  await expect(card).toContainText("Mehmet Aydın fragt gerade danach");
  await card.getByRole("button", { name: "Ja, sag es ihnen" }).click();
  await expect(said(page)).toContainText("Wer danach fragt, erfährt es ab jetzt.");
  await page.goto("/ask");
  await expect(page.getByText("Bremsbeläge kommen eine Woche später.")).toBeVisible();
});
