import { expect, type Page, test } from "@playwright/test";

// What the people of a shop do with it, one story each (docs/stories.md). The names are the example's.
const said = (page: Page) => page.locator(".toasts");
const row = (page: Page, gist: RegExp) => page.getByRole("complementary", { name: "Der Reihe nach" }).getByRole("button", { name: gist });
/** The request someone has, opened. */
const open = async (page: Page, who: string) => {
  await page.goto("/requests");
  await page.getByRole("searchbox").fill(who);
  await page.locator("ul.rows a.row", { hasText: who }).first().click();
  await expect(page).toHaveURL(/requests\/\d+/);
};

test("T1 an answer lies ready, and one press sends it; recalled, it lies there as before", async ({ page }) => {
  await page.goto("/");
  await row(page, /Bremsbeläge/).click();
  const card = page.getByRole("article", { name: "Antwort an Mehmet Aydın" });
  await expect(card).toContainText("14,90 €");
  await card.getByRole("button", { name: "Senden" }).click();
  await expect(card).toBeHidden();
  await said(page).getByRole("button", { name: "Zurückholen" }).click();
  await expect(said(page)).toContainText("Zurückgeholt");
  await row(page, /Bremsbeläge/).click();
  await expect(card).toContainText("14,90 €");
});

test("T2 said what should be different, the answer comes back rewritten", async ({ page }) => {
  await page.goto("/");
  await row(page, /Lastenrad/).click();
  await page.getByRole("button", { name: "Sag, was anders soll" }).click();
  await page.keyboard.type("Samstag geht nur um 11 Uhr.");
  await page.keyboard.press("Enter");
  await expect(said(page)).toContainText("Ich schreibe Emily");
  await expect(row(page, /Lastenrad/)).toContainText("Antwort liegt bereit", { timeout: 15_000 });
  await row(page, /Lastenrad/).click();
  await expect(page.getByRole("article", { name: "Antwort an Emily Carter" })).toContainText("11 Uhr");
});

test("T3 a question of the agent is answered in a sentence, and it writes the rest", async ({ page }) => {
  await page.goto("/");
  await row(page, /Stadtrad nach Basel/).click();
  const card = page.getByRole("article", { name: /in die Schweiz/ });
  await card.getByRole("textbox").first().fill("Ja, für 89 Euro.");
  await card.getByRole("button", { name: "Sagen" }).click();
  await expect(row(page, /Stadtrad nach Basel/)).toContainText("Antwort liegt bereit", { timeout: 15_000 });
});

test("T4 who waits for a colleague can hear at once that someone is on it", async ({ page }) => {
  await page.goto("/");
  await row(page, /Paket mit einem Helm/).click();
  const card = page.getByRole("article", { name: /Nachforschung/ });
  await expect(card.getByRole("textbox", { name: "Schon mal Bescheid geben" })).toHaveValue(/Hallo Rolf/);
  await card.getByRole("button", { name: "Schon mal senden" }).click();
  await expect(said(page)).toContainText("Rolf weiß Bescheid");
  await expect(card).toBeVisible(); // the task is still there
  await card.getByRole("link", { name: "Rolf Pabst" }).click();
  await expect(page.getByText("schon mal Bescheid gegeben")).toBeVisible();
});

test("T5 one answer reaches everyone who writes because of the same", async ({ page }) => {
  await page.goto("/");
  await row(page, /nicht mit Karte bezahlen/).click();
  await page.getByRole("button", { name: /^An alle \d+ senden/ }).click();
  await expect(row(page, /nicht mit Karte bezahlen/)).toBeHidden();
  await open(page, "Moritz Lang");
  await expect(page.getByText(/per Lastschrift oder auf Rechnung/).first()).toBeVisible();
});

test("T6 an answer nobody read is read over: not right puts it right", async ({ page }) => {
  await page.goto("/");
  const card = page.locator("section").filter({ hasText: "Liest du eine für mich gegen?" }).last();
  await card.getByRole("button", { name: "Passt nicht" }).click();
  await card.getByRole("textbox", { name: "Was stimmt stattdessen?" }).fill("Nach Österreich kostet er 9,90 Euro.");
  const name = (await card.getByRole("link").first().textContent())!;
  await card.getByRole("button", { name: /schreiben, was stimmt/ }).click();
  await expect(said(page)).toContainText("was stimmt, und zeige es dir vorher");
  await open(page, name);
  await expect(page.getByText(/Richtig ist: Nach Österreich kostet er 9,90 Euro/)).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/hat gegengelesen: passt nicht/)).toBeVisible();
});

test("T7 a topic is handed over and taken back", async ({ page }) => {
  await page.goto("/topics");
  await page.getByRole("link", { name: /Öffnungszeiten/ }).first().click();
  const alone = page.getByRole("switch", { name: "Allein antworten" });
  await expect(alone).toBeChecked();
  await alone.click();
  await expect(page.getByText("Hier frage ich dich vorher.")).toBeVisible();
  await alone.click();
  await expect(page.getByText("Das beantworte ich allein.")).toBeVisible();
});

test("T8 what came back finds its way with the right address", async ({ page }) => {
  await page.goto("/");
  await row(page, /Tourenrad E3/).click();
  const card = page.getByRole("article", { name: "Antwort an Lina Paulsen" });
  await expect(card.getByRole("textbox", { name: "Richtige Adresse" })).toHaveValue("lina.paulsen@gmail.com");
  await card.getByRole("button", { name: "Senden" }).click();
  await expect(card).toBeHidden();
});

test("T9 nothing is lost: what one did stands in the log and can be undone", async ({ page }) => {
  await open(page, "Karl Lorenz");
  await page.getByRole("button", { name: "Mehr" }).first().click();
  await page.getByRole("menuitem", { name: "Abschließen" }).click();
  await expect(page.getByText("Erledigt.")).toBeVisible();
  await said(page).getByRole("button", { name: "Rückgängig" }).click();
  await expect(page.getByText(/Ich melde mich/)).toBeVisible();
});

test("T10 a call is noted, and the answer is prepared like any other", async ({ page }) => {
  await page.goto("/requests");
  await page.getByRole("button", { name: "Anruf notieren" }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("textbox").first().fill("Was kostet eine Durchsicht für mein Rennrad?");
  await sheet.getByRole("textbox", { name: "Name" }).fill("Uwe Falk");
  await sheet.getByRole("textbox", { name: "Telefon" }).fill("0341 555 201");
  await sheet.getByRole("button", { name: /Notieren|Merken|Schreib/ }).click();
  await expect(page).toHaveURL(/requests\/\d+/);
  await expect(page.getByRole("article", { name: "Antwort an Uwe Falk" })).toContainText("69 €", { timeout: 15_000 });
  await expect(page.getByRole("link", { name: "0341 555 201" })).toBeVisible();
});
