import { expect, type Locator, type Page, test } from "./hands.ts";

// Calls, what was promised, and what goes on while no model answers (docs/stories.md, T36 to T41).
const said = (page: Page) => page.locator(".toasts");
const row = (page: Page, gist: RegExp) => page.getByRole("complementary", { name: "Der Reihe nach" }).getByRole("button", { name: gist });
const words = (at: Page | Locator) => at.getByRole("textbox", { name: "Worum geht es?" });
const note = async (page: Page) => (await page.goto("/requests"), await page.getByRole("button", { name: /Anruf notieren/ }).click(), page.getByRole("dialog"));

test("T36 a call is noted with who calls back, then made: nobody there, and later what was agreed", async ({ page }) => {
  const sheet = await note(page);
  // From the name on with Tab: nobody is picked.
  await sheet.getByRole("combobox", { name: "Name" }).fill("Rolf");
  await expect(sheet.getByRole("option", { name: /Rolf Pabst/ })).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(sheet.getByRole("textbox", { name: "Telefon" })).toBeFocused();
  await sheet.getByRole("combobox", { name: "Name" }).fill("");
  // One sentence is the whole form, and it says what the button does.
  await words(sheet).fill("Herr Wolters, 0171 5557788. Was kostet eine Durchsicht für sein Rennrad? Tom soll nachmittags zurückrufen.");
  await expect(sheet.getByRole("combobox", { name: "Name" })).toHaveValue("Herr Wolters");
  await expect(sheet.getByRole("textbox", { name: "Telefon" })).toHaveValue("0171 5557788");
  await expect(sheet).toContainText("Danach ruft Tom Herrn Wolters heute zurück.");
  await words(sheet).press("Enter");
  await expect(sheet.getByRole("button", { name: "Notieren", exact: true })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(said(page)).toContainText("Notiert. Tom ruft heute zurück.");
  await expect(page.getByText("Anruf, notiert von Jana Lindner")).toBeVisible();
  const card = page.getByRole("article");
  await expect(card.getByRole("heading", { name: "Ruf Herrn Wolters an" })).toBeVisible();
  await expect(card.getByRole("link", { name: "0171 5557788" })).toHaveAttribute("href", "tel:01715557788");
  await expect(card).toContainText("Tom Brandt, heute, nachmittags");
  await expect(card).toContainText("69 €", { timeout: 15_000 }); // what to say, once it is written
  await expect(card).not.toContainText("Senden");
  await card.getByRole("button", { name: "Nicht erreicht" }).click();
  await expect(said(page)).toContainText(/Kommt (heute|morgen|am \p{L}+) um [\d:]+ wieder/u);
  await card.getByRole("button", { name: "Gesprochen" }).click();
  await page.keyboard.type("Alles gut, er bringt es am Dienstag vorbei.");
  await page.keyboard.press("Enter");
  await expect(said(page)).toContainText("Kommt am Dienstag wieder.");
  await expect(page.getByText("Jana Lindner hat angerufen", { exact: true })).toBeVisible();
  await expect(card).toHaveCount(0);
});

test("T36 whoever just rang a customer says so with one sentence", async ({ page }) => {
  await page.goto("/");
  await row(page, /Bremsbeläge/).click();
  const card = page.getByRole("article");
  await card.getByRole("button", { name: "Mehr" }).click();
  await page.getByRole("menuitem", { name: "Ich habe angerufen" }).click();
  await page.keyboard.type("Hat sich erledigt.");
  await page.keyboard.press("Enter");
  await expect(said(page)).toContainText("Notiert.");
  await expect(row(page, /Bremsbeläge/)).toHaveCount(0);
  await said(page).getByRole("button", { name: "Rückgängig" }).click();
  await expect(row(page, /Bremsbeläge/)).toBeVisible({ timeout: 10_000 });
});

test("T49 on the phone: what to say first, a sentence for each question, and whoever was told on the spot needs no call back", async ({ page }) => {
  const sheet = await note(page);
  await words(sheet).fill("Das Ladegerät raucht. Was kostet eine Durchsicht und habt ihr Samstag offen?");
  await expect(sheet).toContainText("Sag zuerst: nicht mehr benutzen");
  await expect(sheet).toContainText("Eine Durchsicht kostet 69 €");
  await expect(sheet).toContainText("Samstag von 10 bis 15 Uhr");
  await sheet.getByRole("textbox", { name: "Telefon" }).fill("0341 777 13");
  await sheet.getByRole("button", { name: "Notieren", exact: true }).click();
  await expect(page.getByRole("article")).toContainText("Sag zuerst: nicht mehr benutzen");
  const next = await note(page);
  await words(next).fill("Wann habt ihr am Samstag offen?");
  await next.getByRole("button", { name: "Schon beantwortet" }).click();
  await expect(said(page)).toContainText("Notiert. Damit ist es erledigt.");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("radio", { name: "Erledigt" }).click();
  await expect(page.getByRole("link", { name: /Wann habt ihr am Samstag offen/ })).toBeVisible();
  await page.goto("/"); // T52: beside what was answered, and at the top where nobody waits
  await expect(page.getByText(/Heute (ist eine Anfrage|sind \d+ Anfragen) beantwortet/)).toBeVisible();
});

test("T37 danger is on Today before the model has said anything, and what one types stays when it has", async ({ page }) => {
  await page.goto("/");
  await page.request.post("/api/createRequest", { data: { text: "Der Akku qualmt und wird heiß. Kann ich ihn zur Durchsicht bringen, und was kostet die?", name: "Uwe Kern", email: "uwe.kern@mail.example" } });
  await expect(row(page, /Akku qualmt|Durchsicht bringen/)).toContainText("Ich schreibe noch");
  await row(page, /Akku qualmt|Durchsicht bringen/).click();
  const card = page.getByRole("article");
  await expect(card).toContainText("Das klingt nach Gefahr.");
  const mine = card.getByRole("textbox", { name: /Antwort/ });
  await mine.fill("Geh bitte sofort weg vom Akku.");
  await expect(card.getByRole("button", { name: "Senden", exact: true })).toBeEnabled();
  await expect(card).toContainText("Meine Antwort liegt jetzt auch bereit.", { timeout: 20_000 });
  await expect(row(page, /Akku qualmt|Durchsicht bringen/)).toContainText("Antwort liegt bereit");
  await expect(mine).toHaveValue("Geh bitte sofort weg vom Akku.");
  await card.getByRole("button", { name: "Senden", exact: true }).click();
  await expect(said(page)).toContainText("Geht an Uwe raus.");
});

test("T38 the evening: what we promised, by day, with who does it and the number to call", async ({ page }) => {
  const day = new Date(Date.now() + 864e5).toLocaleDateString("sv", { timeZone: "Europe/Berlin" });
  await page.request.post("/api/createRequest", { data: { text: "Ist der Kindersitz schon da?", name: "Ute Brand", phone: "0341 777 10", due: day } });
  await page.goto("/");
  await page.getByRole("link", { name: /^Zugesagt: / }).click();
  await expect(page).toHaveURL(/show=due/);
  await expect(page.getByRole("heading", { name: "Das haben wir zugesagt." })).toBeVisible();
  await expect(page.getByRole("link", { name: /Ladegerät für das E3/ })).toContainText("Tom");
  await expect(page.getByRole("link", { name: /Ute Brand.*anrufen/ })).toHaveAttribute("href", "tel:034177710");
});

test("T39 what went out by itself is read over in one list, with how each answer begins", async ({ page }) => {
  await page.goto("/requests");
  await page.getByRole("radio", { name: "Erledigt" }).click();
  await page.getByRole("button", { name: "Allein beantwortet" }).click();
  await expect(page.getByRole("link", { name: /Ines Pohl.*ab 80 € Bestellwert ist der Versand kostenlos/ })).toBeVisible();
});

test("T40 one's own words: the slips go, the agent changes the rest, and the text can be had back", async ({ page }) => {
  await page.goto("/");
  await row(page, /Lastenrad/).click();
  const card = page.getByRole("article");
  await card.getByRole("button", { name: "Selbst ändern" }).click();
  const mine = card.getByRole("textbox", { name: "Antwort an den Kunden" });
  await mine.fill("Hallo Emily,\n\ndas geht vieleicht. Am Dienstag schicken wir dir den Plan.");
  await card.getByRole("button", { name: "Fehler raus" }).click();
  await expect(card).toContainText("das geht vielleicht.");
  await card.getByRole("button", { name: "Wie vorher" }).click();
  await expect(card).toContainText("das geht vieleicht.");
  await card.getByRole("button", { name: "Am Dienstag erinnern" }).click();
  await expect(card).toContainText("Ich erinnere dich am Dienstag.");
  await card.getByRole("button", { name: "Sag, was anders soll" }).click();
  await page.keyboard.type("Etwas netter, bitte.");
  await page.keyboard.press("Enter");
  await expect(said(page)).toContainText("Ich schreibe Emily");
  // Whether anything proves the Tuesday hangs on the day the test runs.
  await expect(row(page, /Lastenrad/)).toContainText(/Antwort liegt bereit|Eine Angabe bitte prüfen/, { timeout: 20_000 });
  await row(page, /Lastenrad/).click();
  await expect(card).toContainText("das geht vielleicht.");
  await card.getByRole("button", { name: "Doch den nehmen" }).click();
  await expect(card).toContainText("das geht vieleicht.");
});

test("T63 a known number under another name is somebody else, and the name they gave stands by the call", async ({ page }) => {
  let sheet = await note(page);
  await words(sheet).fill("Frau Quandt, 0171 5550063, ihr Rad eiert.");
  await sheet.getByRole("button", { name: "Notieren", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Frau Quandt", exact: true })).toBeVisible();
  // The same number and the same name: it stands there as known.
  sheet = await note(page);
  await words(sheet).fill("Mia Quandt, 0171 5550063, fragt, ob es fertig ist.");
  await expect(sheet.getByRole("group", { name: /^Name/ })).toContainText("Frau Quandt");
  await words(sheet).fill("Herr Zander, 0171 5550063, sein Licht flackert.");
  await expect(sheet.getByRole("combobox", { name: "Name" })).toHaveValue("Herr Zander");
  await sheet.getByRole("button", { name: "Notieren", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Herr Zander", exact: true })).toBeVisible();
  // An address is one person's: it says whose, and the call says who it was.
  sheet = await note(page);
  await words(sheet).fill("Herr Sturm, sabine.krueger@mail.example, sein Reifen ist platt.");
  await expect(sheet).toContainText("die Mailadresse gehört zu Sabine Krüger");
  await sheet.getByRole("button", { name: "Notieren", exact: true }).click();
  await expect(page.getByText("Herr Sturm am Telefon, notiert von Jana Lindner")).toBeVisible();
});

test("T64 the same name from another number is asked about, and is somebody new until one says yes", async ({ page }) => {
  await page.goto("/");
  const dialog = page.getByRole("dialog"), field = (name: string) => dialog.getByRole("textbox", { name });
  const say = async (words: string) => {
    await page.getByRole("button", { name: "Anruf notieren" }).click();
    await dialog.getByRole("textbox", { name: "Wer war es" }).fill(words);
  };
  const note = async () => {
    await dialog.getByRole("button", { name: "Notieren" }).click();
    await expect(dialog).toBeHidden();
    await expect(page).toHaveURL(/requests\/\d+/);
  };
  await say("Herr Ostrow, 0171 1958107, ostrow@kunde.example, fragt nach einem Helm.");
  await note();
  // The number is not his: nobody is taken, what was said stays, and one line asks.
  await page.goto("/");
  await say("Herr Ostrow, 0172 2109101, sein Licht flackert.");
  await expect(dialog.getByText("mit einer anderen Nummer: 0171 1958107")).toBeVisible();
  await expect(dialog.getByRole("combobox", { name: "Name" })).toHaveValue("Herr Ostrow");
  await expect(field("Telefon")).toHaveValue("0172 2109101");
  await expect(field("E-Mail")).toHaveValue("");
  await expect(dialog.getByText("ostrow@kunde.example")).toHaveCount(0);
  await note();
  await expect(page.getByRole("link", { name: "0172 2109101" }).first()).toBeVisible();
  await expect(page.getByText("ostrow@kunde.example")).toHaveCount(0);
  // It is him: the answer goes to his address, and he is called back where he called from.
  await page.goto("/");
  await say("Herr Ostrow, 0173 3209101, seine Klingel klemmt.");
  await expect(dialog.getByText("Es ist derselbe Mensch")).toHaveCount(0); // two are called so by now: it is neither
  await field("Telefon").fill("0171 1958107");
  await expect(field("E-Mail")).toHaveValue("ostrow@kunde.example");
  await dialog.getByRole("button", { name: "Verwerfen" }).click();
  await say("Frau Ilgner, 0171 1958108, ilgner@kunde.example, fragt nach einem Helm.");
  await note();
  await page.goto("/");
  await say("Frau Ilgner, 0172 2109108, ihr Licht flackert.");
  await dialog.getByRole("button", { name: "Es ist derselbe Mensch" }).click();
  await expect(field("Telefon")).toHaveValue("0172 2109108");
  await expect(dialog.getByText("eine Antwort an ilgner@kunde.example")).toBeVisible();
  await note();
  await expect(page.getByText("Diesmal von")).toBeVisible();
  await expect(page.getByRole("link", { name: "ilgner@kunde.example", exact: true })).toBeVisible();
});

test("T65 whom one means stays, and another address moves nobody until one says that it is them", async ({ page }) => {
  await page.goto("/");
  const dialog = page.getByRole("dialog"), field = (name: string) => dialog.getByRole("textbox", { name }), same = dialog.getByRole("button", { name: "Es ist derselbe Mensch" });
  const say = async (words: string) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Anruf notieren" }).click();
    await dialog.getByRole("textbox", { name: "Wer war es" }).fill(words);
  };
  const note = async () => {
    await dialog.getByRole("button", { name: "Notieren" }).click();
    await expect(dialog).toBeHidden();
    await expect(page).toHaveURL(/requests\/\d+/);
  };
  const known = async (text: string) => ((await (await page.request.post("/api/findCustomers", { data: { text } })).json()).customers as { email?: string }[]).map((c) => c.email ?? "").sort();
  await say("Herr Quast, 0171 1958201, quast@kunde.example, fragt nach einem Helm.");
  await note();
  // By the name alone it is him, and he stays one.
  await say("Herr Quast, seine Klingel klemmt.");
  await expect(field("E-Mail")).toHaveValue("quast@kunde.example");
  await note();
  await expect(page.getByRole("link", { name: "quast@kunde.example", exact: true })).toBeVisible();
  expect(await known("Quast")).toEqual(["quast@kunde.example"]);
  // With his address he is found, and another one put in its place is somebody else's.
  await say("Herr Quast, quast@kunde.example, sein Licht flackert.");
  await expect(dialog.getByRole("button", { name: "Jemand anderes" })).toBeVisible();
  await field("E-Mail").fill("quast@andere.example");
  await expect(dialog.getByText("mit einer anderen Mailadresse: quast@kunde.example")).toBeVisible();
  await note();
  expect(await known("Quast")).toEqual(["quast@andere.example", "quast@kunde.example"]);
  // It is him: the form says first where his answers go from now on.
  await say("Herr Rastow, 0171 1958202, rastow@kunde.example, fragt nach einem Helm.");
  await note();
  await say("Herr Rastow, rastow@neu.example, sein Licht flackert.");
  await same.click();
  await expect(dialog.getByText("gehen dann immer an rastow@neu.example, nicht mehr an rastow@kunde.example")).toBeVisible();
  await note();
  expect(await known("Rastow")).toEqual(["rastow@neu.example"]);
});

test("T41 the phone rings again: a second call beside the first, without a name, and two about one order become one", async ({ page }) => {
  let sheet = await note(page);
  await words(sheet).fill("Sucht einen Helm in Größe L");
  await page.keyboard.press("Escape");
  sheet = await note(page);
  await expect(words(sheet)).toHaveValue("");
  await words(sheet).fill("Fragt, ob wir Lastenräder leihen.");
  await sheet.getByRole("button", { name: "Notieren", exact: true }).click();
  await expect(page).toHaveURL(/requests\/\d+/);
  await expect(page.getByRole("heading", { name: "Ohne Namen" })).toBeVisible();
  sheet = await note(page);
  await sheet.getByRole("button", { name: "Weiterschreiben" }).click();
  await expect(words(sheet)).toHaveValue("Sucht einen Helm in Größe L");
  await sheet.getByRole("button", { name: "Verwerfen" }).click();
  const post = (text: string) => page.request.post("/api/createRequest", { data: { text, name: "Petra Hahn", email: "petra.hahn@mail.example" } });
  await post("Bestellung 47110: Wann kommt sie an?");
  const { id } = await (await post("Bei Bestellung 47110 stimmt die Farbe nicht.")).json();
  await page.goto(`/requests/${id}`);
  await page.getByRole("button", { name: "Zusammenlegen" }).click();
  await expect(page.getByRole("button", { name: "Zusammenlegen" })).toHaveCount(0);
  await expect(page.locator(".talk")).toContainText("Wann kommt sie an?");
});
