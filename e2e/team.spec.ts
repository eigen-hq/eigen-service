import { day, expect, field, type Locator, type Page, test } from "./hands.ts";

// What the people of a shop do with it, one story each (docs/stories.md). The names are the example's.
const said = (page: Page) => page.locator(".toasts");
const row = (page: Page, gist: RegExp) => page.getByRole("complementary", { name: "Der Reihe nach" }).getByRole("button", { name: gist });
/** The yes, once the letter was read to its end. */
const send = async (card: Locator, yes: string | RegExp = "Senden") => {
  const go = card.getByRole("button", { name: yes, exact: typeof yes === "string" }), on = card.getByRole("button", { name: "Weiterlesen" });
  await expect(go.or(on)).toBeEnabled();
  while (await on.isVisible()) await on.click({ timeout: 1000 }).catch(() => {}); // it turns into the yes by itself
  await go.click();
};
/** The request someone has, opened. */
const open = async (page: Page, who: string) => {
  await page.goto("/requests");
  await page.getByRole("searchbox").fill(who);
  await page.locator("ul.rows a.row", { hasText: who }).first().click();
  await expect(page).toHaveURL(/requests\/\d+/);
};

// First, because it takes longest: a mail waits a moment before it leaves, and they take a moment to answer.
test("T20 what only someone outside knows gets asked by mail, and their reply becomes the answer", async ({ page }) => {
  await page.goto("/");
  await row(page, /Kettenschutz/).click();
  const card = page.getByRole("article", { name: "Soll ich bei Berg Großhandel nachfragen?" });
  await expect(card.getByLabel("Mailadresse, an die die Frage geht")).toHaveValue("teile@berg-grosshandel.example");
  await expect(card).toContainText("Henrik sieht davon nichts.");
  await card.getByLabel("Was Henrik hört").fill("Hallo Henrik,\n\nwir fragen kurz beim Lieferanten nach.");
  await send(card);
  await expect(said(page)).toContainText("Geht an Berg Großhandel raus.");

  // Taken back within the moment it waits, both texts lie ready again as they were sent.
  await said(page).getByRole("button", { name: "Zurückholen" }).click();
  await row(page, /Kettenschutz/).click();
  await expect(card.getByLabel("Was Henrik hört")).toHaveValue(/wir fragen kurz beim Lieferanten/);
  await send(card);
  await expect(said(page)).toContainText("Geht an Berg Großhandel raus.");

  await open(page, "Henrik Thoma");
  await expect(page.getByText("Wartet auf Antwort von Berg Großhandel.")).toBeVisible();
  await expect(page.locator("li.ours", { hasText: "wir fragen kurz beim Lieferanten nach" })).toBeVisible();
  // Their reply comes in, only we see it, and the answer is written with it.
  await expect(page.locator("li.theirs", { hasText: "Empfohlener Verkaufspreis 24,90 €" })).toContainText("seht nur ihr", { timeout: 35_000 });
  await expect(page.getByRole("article", { name: "Antwort an Henrik Thoma" })).toContainText("24,90 €", { timeout: 10_000 });
});

test("T1 an answer lies ready, and one press sends it; recalled, it lies there as before", async ({ page }) => {
  await page.goto("/");
  await row(page, /Bremsbeläge/).click();
  const card = page.getByRole("article", { name: "Antwort an Mehmet Aydın" });
  await expect(card).toContainText("14,90 €");
  await send(card, "Stimmt so, senden"); // the 6 in it stands nowhere
  await expect(card).toBeHidden();
  await said(page).getByRole("button", { name: "Zurückholen" }).click();
  await expect(said(page)).toContainText("Zurückgeholt");
  await expect(card).toContainText("14,90 €");
});

test("T2 said what should be different, the answer comes back rewritten", async ({ page }) => {
  await page.goto("/");
  await row(page, /Lastenrad/).click();
  await page.getByRole("button", { name: "Sag, was anders soll" }).click();
  await expect(page.getByRole("textbox", { name: "Was soll anders sein?" })).toBeFocused();
  await page.keyboard.type("Samstag geht nur ");
  // Somebody comes in between, one looks at something else: half a sentence is still there.
  await row(page, /Bremsbeläge/).click();
  await expect(page.getByRole("article", { name: "Antwort an Mehmet Aydın" })).toBeVisible();
  await page.getByRole("link", { name: "Themen", exact: true }).click();
  await page.getByRole("navigation").getByRole("link", { name: /^Heute/ }).click();
  await row(page, /Lastenrad/).click();
  const half = page.getByRole("textbox", { name: "Was soll anders sein?" });
  await expect(half).toHaveValue("Samstag geht nur ");
  await half.fill("Samstag geht nur um 11 Uhr.");
  await half.press("Enter");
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
  await expect(said(page)).toContainText("Geht an Rolf raus. Die Antwort kommt danach.");
  await expect(card).toBeVisible(); // the task is still there
  await card.getByRole("link", { name: "Rolf Pabst" }).click();
  await expect(page.getByText("schon mal Bescheid gegeben")).toBeVisible();
});

test("T5 one answer reaches everyone who writes because of the same", async ({ page }) => {
  await page.goto("/");
  await row(page, /nicht mit Karte bezahlen/).click();
  const all = page.getByRole("button", { name: /^An alle \d+ senden/ });
  await all.click();
  await expect(row(page, /nicht mit Karte bezahlen/)).toBeHidden();
  // Too soon: one press brings all of them back, as one thing to decide.
  await said(page).getByRole("button", { name: "Zurückholen" }).click();
  await expect(said(page)).toContainText("Alle zurückgeholt");
  await expect(row(page, /nicht mit Karte bezahlen/)).toHaveCount(1); // the seven, together again
  await row(page, /nicht mit Karte bezahlen/).click();
  await all.click();
  await expect(row(page, /nicht mit Karte bezahlen/)).toBeHidden();
  await open(page, "Moritz Lang");
  await expect(page.getByText(/per Lastschrift oder auf Rechnung/).first()).toBeVisible();
});

test("T6 an answer nobody read is read over: not right puts it right", async ({ page }) => {
  await page.goto("/");
  const card = page.locator("section").filter({ hasText: "Liest du eine für mich gegen?" }).last();
  await card.getByRole("button", { name: "Passt nicht" }).click();
  await card.getByRole("textbox", { name: "Was stimmt stattdessen?" }).fill("Nach Österreich kostet er 9,90 Euro.");
  const at = (await card.getByRole("link").first().getAttribute("href"))!; // some of them have asked more than once
  await card.getByRole("button", { name: /schreiben, was stimmt/ }).click();
  await expect(said(page)).toContainText("was stimmt, und du liest es vorher. Das gilt jetzt wieder für jede Antwort zu diesem Thema.");
  await page.goto(at);
  await expect(page.getByText(/Richtig ist: Nach Österreich kostet er 9,90 Euro/)).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/hat gegengelesen: passt nicht/)).toBeVisible();
});

test("T7 a topic is handed over and taken back", async ({ page }) => {
  await page.goto("/topics");
  await page.getByRole("link", { name: /Öffnungszeiten/ }).first().click();
  const alone = page.getByRole("switch", { name: "Allein antworten" });
  await expect(alone).toBeChecked();
  await alone.click();
  await expect(page.getByText("Hier zeige ich dir jede Antwort vorher.")).toBeVisible();
  await alone.click();
  await expect(page.getByText("Das beantworte ich allein.")).toBeVisible();
});

test("T8 what came back finds its way with the right address", async ({ page }) => {
  await page.goto("/");
  await row(page, /Tourenrad E3/).click();
  const card = page.getByRole("article", { name: "Antwort an Lina Paulsen" });
  await expect(card.getByRole("textbox", { name: "Richtige Adresse" })).toHaveValue("lina.paulsen@gmail.com");
  await send(card);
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
  await sheet.getByRole("textbox", { name: "Worum geht es?" }).fill("Was kostet eine Durchsicht für mein Rennrad?");
  await sheet.getByRole("combobox", { name: "Name" }).fill("Uwe Falk");
  await sheet.getByRole("textbox", { name: "Telefon" }).fill("0341 555 201");
  await sheet.getByRole("button", { name: /Notieren|Merken|Schreib/ }).click();
  await expect(page).toHaveURL(/requests\/\d+/);
  await expect(page.getByRole("article", { name: "Anruf bei Uwe Falk" })).toContainText("69 €", { timeout: 15_000 });
  await expect(page.getByRole("article").getByRole("link", { name: "0341 555 201" })).toBeVisible();
  // Someone we know stands there once, with what is still open.
  await page.goto("/requests");
  await page.getByRole("button", { name: "Anruf notieren" }).click();
  await sheet.getByRole("combobox", { name: "Name" }).fill("Krüg");
  await sheet.getByRole("option", { name: /Sabine Krüger/ }).click();
  await expect(sheet.getByText(/Mit Sabine ist noch etwas offen/)).toBeVisible();
  await sheet.getByRole("link", { name: "Dann sag es mir dort" }).click();
  await expect(page.getByRole("heading", { name: "Sabine Krüger" })).toBeVisible();
});

test("T11 and T16 an answer is agreed for the morning and taken back after all; what it promises stays on the list until it is done", async ({ page }) => {
  await open(page, "Paul Hartmann");
  await expect(page.getByRole("article")).toContainText("Außerdem zu tun: Paul das Etikett");
  await page.getByRole("article").getByRole("button", { name: "Mehr" }).click();
  await page.getByRole("menuitem", { name: "Morgen um 8 senden" }).click();
  await expect(page.getByText("Geht morgen um 08:00 raus")).toBeVisible();
  await page.goto("/");
  await expect(page.getByRole("listitem").filter({ hasText: "An Paul Hartmann" })).toContainText("morgen, 08:00");
  await open(page, "Paul Hartmann");
  await page.getByRole("button", { name: "Anhalten" }).click();
  await expect(page.getByRole("button", { name: "Senden" })).toBeVisible();

  // What says "today" is not agreed for tomorrow by accident.
  await page.getByRole("button", { name: "Selbst ändern" }).click();
  await page.getByRole("textbox", { name: "Antwort an den Kunden" }).fill("Hallo Paul,\n\ndas Geld geht heute raus.");
  await page.getByRole("article").getByRole("button", { name: "Mehr" }).click();
  await page.getByRole("menuitem", { name: "Morgen um 8 senden" }).click();
  await expect(page.getByText(/Darin steht „heute“\. Morgen ist das ein anderer Tag/)).toBeVisible();
  await page.getByRole("button", { name: "Trotzdem morgen um 8" }).click();
  await expect(page.getByText("Geht morgen um 08:00 raus")).toBeVisible();

  // Sent after all. It promised a label: that waits for someone until it is done.
  await page.getByRole("button", { name: "Jetzt gleich senden" }).click();
  await page.goto("/");
  await expect(row(page, /Paul das Etikett|Kinderrad/)).toContainText("Steht noch aus", { timeout: 15_000 });
  await row(page, /Paul das Etikett|Kinderrad/).click();
  // T51: it goes to a colleague or to a day like any other card, by keyboard too.
  const task = page.getByRole("article", { name: /Paul das Etikett/ });
  await task.getByRole("button", { name: "Mehr", exact: true }).click();
  await expect(page.getByRole("menuitem", { name: "An Tom geben" })).toBeVisible();
  await page.getByRole("menuitem", { name: "An einem anderen Tag wieder" }).click();
  await expect(task.getByLabel("Kommt wieder am")).toBeFocused();
  await task.getByLabel("Kommt wieder am").fill(day(9));
  await task.getByLabel("Kommt wieder am").press("Enter");
  await expect(said(page)).toContainText(/Kommt am .+ um 7 wieder/);
  await expect(row(page, /Paul das Etikett|Kinderrad/)).toBeHidden();
  await said(page).getByRole("button", { name: "Rückgängig" }).click();
  await row(page, /Paul das Etikett|Kinderrad/).click();
  await task.getByRole("button", { name: "Ist erledigt" }).click();
  await expect(row(page, /Paul das Etikett|Kinderrad/)).toBeHidden();
});

test("T13 a price list handed over becomes topics, and what was confirmed changes only with a yes", async ({ page }) => {
  await page.goto("/topics");
  const give = async (name: string, text: string) => {
    await page.getByRole("button", { name: "Aus einer Datei" }).click();
    await page.getByRole("dialog").locator("input[type=file]").setInputFiles({ name, mimeType: "text/plain", buffer: Buffer.from(text) });
    await expect(page.getByRole("dialog")).toBeHidden();
  };
  await give("Winterlager.txt", "Von November bis März lagern wir Räder ein. Das kostet 15 € im Monat.");
  await page.getByRole("link", { name: "Neues ansehen" }).click(); // one thing only: it leads right there
  await expect(page.getByRole("textbox", { name: "Das sage ich Kunden" })).toHaveValue(/15 € im Monat/);
  await page.getByRole("button", { name: "Ja, stimmt" }).click();
  await expect(page.getByText("Hier zeige ich dir jede Antwort vorher.")).toBeVisible();

  await page.goto("/topics");
  await give("Rückgabe.txt", "Das Etikett für die Rücksendung kostet 4,90 €.");
  await page.getByRole("link", { name: "Änderung ansehen" }).click();
  const card = page.getByRole("article", { name: "Soll ich „Rückgabe“ ändern?" });
  await expect(card.locator("mark")).toHaveText("Das Etikett für die Rücksendung kostet 4,90 €.");
  await expect(card.locator("s")).toHaveText("Das Etikett für die Rücksendung schicken wir per Mail, sie ist kostenlos.");
  await card.getByRole("button", { name: "Ja, ändern" }).click();
  await expect(said(page)).toContainText("Geändert.");
});

test("T14 a customer who did not ask hears something: one sentence is enough", async ({ page }) => {
  await page.goto("/requests");
  await page.getByRole("button", { name: "Nachricht schreiben" }).click();
  const sheet = page.getByRole("dialog");
  // Someone we know, with something still open: it says so.
  const say = sheet.getByRole("textbox", { name: "Wem soll ich was schreiben?" }), name = sheet.getByRole("combobox", { name: "Name" });
  await say.fill("Sag Paul Hartmann, sein Rad ist fertig.");
  await expect(sheet.getByText(/Mit Paul ist noch etwas offen/)).toBeVisible();
  await expect(sheet.getByRole("textbox", { name: "Mailadresse" })).toHaveValue(/paul\.hartmann@/);
  await sheet.getByRole("button", { name: "Jemand anderes" }).click();
  await name.fill("Hart");
  await sheet.getByRole("option", { name: /Paul Hartmann/ }).click();
  await sheet.getByRole("button", { name: "Jemand anderes" }).click();
  // By hand it goes, too: what is missing is said, and an address typed into the name finds its field.
  await name.fill("");
  await say.fill("Dein Rad ist fertig, abholen geht heute bis 18 Uhr.");
  await sheet.getByRole("button", { name: "Schreib die Nachricht" }).click();
  await expect(sheet.getByRole("alert")).toContainText("Eine Mailadresse fehlt noch.");
  await name.fill("mara.klein@mail.example");
  await page.keyboard.press("Tab");
  await expect(sheet.getByRole("textbox", { name: "Mailadresse" })).toHaveValue("mara.klein@mail.example");
  await name.fill("Mara Klein");
  await sheet.getByRole("button", { name: "Schreib die Nachricht" }).click();
  await expect(page).toHaveURL(/requests\/\d+/);
  const card = page.getByRole("article", { name: /Nachricht an Mara Klein/ });
  await expect(card).toContainText("Hallo Mara", { timeout: 15_000 });
  await card.getByRole("textbox", { name: "Betreff" }).fill("Dein Rad steht bereit");
  await send(card);
  await expect(said(page)).toContainText("Geht an Mara raus.");
  await expect(page.getByRole("heading", { name: "Dein Rad steht bereit" })).toBeVisible();
  await expect(page.getByText("Verschickt. Schreibt Mara zurück, steht es hier.")).toBeVisible();
});

test("T12 what waits elsewhere leads to the conversation", async ({ page }) => {
  await page.goto("/to/proposal/1");
  await expect(page).toHaveURL(/requests\/\d+/);
  await expect(page.getByRole("heading", { name: "Sabine Krüger" })).toBeVisible();
});

test("T15 the customers' page wears the company's logo and color, and any other one likes", async ({ page, context }) => {
  await page.goto("/settings");
  const face = page.locator(".face");
  await expect(face.getByText("Logo und Farbe habe ich von eurer Website.")).toBeVisible();
  const ask = await context.newPage();
  await ask.goto("/ask");
  await expect(ask.locator("html")).toHaveAttribute("data-color", "#0f6b4f");
  // Yellow: what stands on the button turns dark by itself, and the button on their website wears it too.
  await face.getByLabel("Farbe", { exact: true }).fill("#ffd400");
  await expect(said(page)).toContainText("So sehen es Kunden jetzt.");
  await ask.reload();
  await expect(ask.getByRole("button", { name: "Abschicken" })).toHaveCSS("background-color", "rgb(255, 212, 0)");
  await expect(ask.getByRole("button", { name: "Abschicken" })).toHaveCSS("color", "rgb(16, 16, 18)");
  expect(await (await page.request.get("/ask.js")).text()).toContain('"#ffd400"');
  await face.locator("input[type=file]").setInputFiles({ name: "logo.svg", mimeType: "image/svg+xml", buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" fill="#7a1fa2"/></svg>') });
  await expect(face.getByText("Das Logo habt ihr hier eingesetzt.")).toBeVisible();
  await face.getByRole("button", { name: "Farbe wie im Logo" }).click();
  await expect(face.getByRole("button", { name: "Farbe wie im Logo" })).toBeHidden();
  await ask.reload();
  await expect(ask.locator("html")).toHaveAttribute("data-color", "#7a1fa2");
  await face.getByRole("button", { name: "Logo der Website" }).click();
  await expect(face.getByText("Logo und Farbe habe ich von eurer Website.")).toBeVisible();
});

test("T17 what we always send along goes along by itself, and a forgotten attachment is noticed", async ({ page, context }) => {
  // A customer asks where to find something a drawing shows best.
  const ask = await context.newPage();
  await ask.goto("/ask");
  await ask.getByRole("textbox").first().fill("Hallo, wo finde ich die Rahmennummer an meinem Rad?");
  await ask.locator("input[type=email]").fill("rita.moll@mail.example");
  await ask.getByRole("button", { name: /^(Abschicken|Trotzdem fragen)$/ }).click();
  await expect(ask).toHaveURL(/\/ask\/.{20,}/);
  await open(page, "rita.moll");
  const card = page.getByRole("article", { name: /Antwort an rita/ });
  await expect(card).toContainText("siehst du im Anhang", { timeout: 15_000 });
  await card.getByRole("button", { name: "So findest du die Rahmennummer.pdf weglassen" }).click();
  await send(card);
  await expect(card.getByRole("alert")).toContainText("Darin steht „im Anhang“, es hängt aber nichts an.");
  await card.locator("input[type=file]").setInputFiles({ name: "Skizze.txt", mimeType: "text/plain", buffer: Buffer.from("Unter dem Tretlager") });
  await expect(card.getByRole("alert")).toBeHidden();
  await send(card);
  await expect(said(page)).toContainText("Geht an rita");
  // Something else that goes along from now on is given to the topic.
  await page.goto("/topics");
  await page.getByRole("link", { name: /Rückgabe/ }).first().click();
  const choose = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Datei geben" }).click();
  await (await choose).setFiles({ name: "Rücksendung.txt", mimeType: "text/plain", buffer: Buffer.from("Was geht zurück?") });
  await expect(page.getByRole("button", { name: "Rücksendung.txt", exact: true })).toBeVisible();
});

test("T18 more and more ask the same: the words that end it lie ready, and it looks whether they did", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/");
  await row(page, /Immer mehr fragen/).click();
  const card = page.getByRole("article", { name: /Immer mehr fragen nach „Ersatzteile“/ });
  await card.getByRole("button", { name: "Kopieren" }).click();
  await expect(card.getByRole("button", { name: "Kopiert" })).toBeVisible();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain("Schick uns deine Rahmennummer");
  await card.getByRole("button", { name: "Ist gemacht" }).click();
  await expect(said(page)).toContainText("In zwei Wochen sage ich dir, ob weniger fragen.");
  await page.goto("/topics");
  await page.getByRole("link", { name: /Ersatzteile/ }).first().click();
  await expect(page.getByText(/Seit heute erledigt/)).toBeVisible();
});

test("T19 and C8 who asked twice gets one answer by mail, and the two can be parted again", async ({ page, request }) => {
  await page.goto("/");
  await row(page, /noch einmal, wo sein Geschenk/).click();
  const card = page.getByRole("article", { name: "Antwort an Rolf Pabst" });
  await expect(card).toContainText("Rolf hat dazu wohl schon etwas offen: Sein Paket mit einem Helm");
  await card.getByRole("button", { name: "Zusammenlegen" }).click();
  await expect(said(page)).toContainText("Ich schreibe eine Antwort auf beides.");
  await expect(row(page, /noch einmal, wo sein Geschenk/)).toBeHidden();
  await said(page).getByRole("button", { name: "Doch trennen" }).click();
  await expect(said(page)).toContainText("Jede bekommt ihre eigene Antwort.");

  // By hand, from the request itself, and what the customer sees of it.
  const ask = async (text: string) => (await (await request.post("/ask/api/new", { data: { text, email: "tom.k@mail.example", sure: true } })).json()).token as string;
  const one = await ask("Passt der Korb KL-2 auf mein Rad?");
  await ask("Und passt der Korb auch hinten?");
  await open(page, "tom.k@mail.example");
  await page.getByRole("button", { name: "Mehr" }).first().click();
  await page.getByRole("menuitem", { name: "Mit einer anderen zusammenlegen" }).click();
  await page.getByRole("dialog").getByRole("button", { name: /Korb/ }).click();
  await expect(page.locator("li.theirs", { hasText: "Passt der Korb KL-2 auf mein Rad?" })).toBeVisible();
  await expect(page.locator("li.theirs", { hasText: "Und passt der Korb auch hinten?" })).toBeVisible();
  await page.goto("/ask/" + one);
  await expect(page.getByRole("heading", { name: "Die Antwort kommt per Mail." })).toBeVisible();
  await expect(page.getByText("Und passt der Korb auch hinten?")).toBeHidden();
  await expect(page.getByRole("button", { name: "Senden" })).toBeHidden();
});

test("T20 whoever knows whom to ask names the address, and the question gets written", async ({ page, request }) => {
  await request.post("/ask/api/new", { data: { text: "Restauriert ihr eine Rikscha von 1950?", email: "ida.v@mail.example", sure: true } });
  await page.goto("/");
  await row(page, /Rikscha/).click({ timeout: 15_000 });
  const card = page.getByRole("article", { name: /Rikscha/ });
  await card.getByRole("button", { name: "Mehr" }).click();
  await page.getByRole("menuitem", { name: "Jemanden per Mail fragen" }).click();
  await expect(card.getByRole("button", { name: "Frage schreiben" })).toBeDisabled();
  await card.getByLabel("Wer könnte es wissen?").fill("werkstatt@rikscha.example");
  await card.getByLabel(/Was wollen wir wissen/).fill("Macht ihr auch Rahmen aus Stahl?");
  await card.getByRole("button", { name: "Frage schreiben" }).click();
  await expect(said(page)).toContainText("Ich schreibe die Frage, du liest sie vorher.");
  await row(page, /Rikscha/).click();
  const ask = page.getByRole("article", { name: /nachfragen\?$/ });
  await expect(ask.getByLabel("Mailadresse, an die die Frage geht")).toHaveValue("werkstatt@rikscha.example", { timeout: 10_000 });
  await expect(ask.getByLabel("Die Frage", { exact: true })).toHaveValue(/Rahmen aus Stahl/);
});

test("T21 a standing order is said once, and what it finds lies on Today", async ({ page }) => {
  await page.goto("/settings");
  await page.locator("#routines").getByRole("button", { name: /Wer wartet noch/ }).click();
  await page.getByRole("button", { name: "Auftrag geben" }).click();
  await expect(page.locator("#routines")).toContainText("Freitag um 15:00", { timeout: 15_000 });
  const { routines } = await (await page.request.post("/api/listRoutines", { data: {} })).json();
  await page.request.post("/api/runRoutine", { data: { id: routines[0].id } });
  await page.goto("/");
  await row(page, /Das habe ich gefunden/).click({ timeout: 15_000 });
  const card = page.getByRole("main").getByRole("article").first();
  await expect(card).toContainText("Jeden Freitag um 15:00");
  await card.getByRole("button", { name: "Gelesen" }).click();
  await expect(row(page, /Das habe ich gefunden/)).toBeHidden();
});

/** Somebody asks, and what we do about it lies ready; answers with the request's number. */
const asks = async (page: Page, name: string, text: string) => {
  const api = async (op: string, data: object) => (await page.request.post(`/api/${op}`, { data })).json();
  const { id } = await api("createRequest", { name, text, email: `${name.toLowerCase().replace(" ", ".")}@mail.example` });
  await expect.poll(async () => (await api("getRequest", { request: id })).request.state, { timeout: 20_000 }).toBe("you");
  return id as number;
};
const letter = (page: Page) => page.getByRole("textbox", { name: "Antwort an den Kunden" });

test("T22 the open card stays: whoever comes in goes on top, a reload keeps the words, and what a colleague did is said", async ({ page, browser, baseURL }) => {
  const id = await asks(page, "Ute Brand", "Was kostet eine Durchsicht für mein Tandem?");
  await page.goto("/");
  await row(page, /mein Tandem/).click();
  const card = page.getByRole("article", { name: "Antwort an Ute Brand" });
  await card.getByRole("button", { name: "Selbst ändern" }).click();
  await field(page);
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.type(" Bis bald im Laden");
  // Somebody new: on top of the list and marked, while one goes on typing.
  await asks(page, "Nele Sommer", "Was kostet eine Durchsicht für mein Einrad?");
  await expect(row(page, /mein Einrad/)).toContainText("Neu", { timeout: 15_000 });
  const list = page.getByRole("complementary", { name: "Der Reihe nach" }).getByRole("listitem"); // others come in at the same time
  await expect.poll(async () => (await list.allTextContents()).map((x) => /mein (Einrad|Tandem)/.exec(x)?.[1]).filter(Boolean)).toEqual(["Einrad", "Tandem"]);
  await page.keyboard.type(".");
  await expect(letter(page)).toHaveValue(/Bis bald im Laden\.$/);
  await expect(row(page, /mein Tandem/)).toContainText("Entwurf");
  await page.reload();
  await expect(letter(page)).toHaveValue(/Bis bald im Laden\.$/);

  // Tom answers it meanwhile: the words stay, his can be read, and nothing leaves twice by a quick hand.
  const tom = await browser.newContext({ baseURL, extraHTTPHeaders: { cookie: "as=tom" } });
  await tom.request.post("/api/sendAnswer", { data: { request: id, text: "Hallo Ute,\n\n69 Euro, gern morgen." } });
  await expect(card.getByRole("status")).toContainText("Tom hat Ute gerade geantwortet.", { timeout: 15_000 });
  await expect(letter(page)).toHaveValue(/Bis bald im Laden\.$/);
  await expect(card.getByRole("button", { name: "Trotzdem senden" })).toBeEnabled();
  await letter(page).press("ControlOrMeta+Enter");
  await expect(card.getByRole("status")).toContainText("69 Euro, gern morgen.");
  await card.getByRole("button", { name: "Meins verwerfen und weiter" }).click();
  await expect(row(page, /mein Tandem/)).toBeHidden();

  // With nothing typed one line says it, and the next one lies there. What one sent oneself just before still comes back.
  await asks(page, "Udo Brink", "Was kostet eine Durchsicht für mein Hochrad?");
  await row(page, /mein Hochrad/).click({ timeout: 15_000 });
  await page.getByRole("article", { name: "Antwort an Udo Brink" }).getByRole("button", { name: /^(Senden|Weiterlesen)$/ }).click();
  await expect(said(page)).toContainText("Geht an Udo raus.");
  await row(page, /mein Einrad/).click();
  await expect(page.getByRole("article", { name: "Antwort an Nele Sommer" })).toBeVisible();
  const nele = (await (await page.request.post("/api/findRequests", { data: { text: "Nele Sommer" } })).json()).requests[0].id;
  await tom.request.post("/api/sendAnswer", { data: { request: nele, text: "Hallo Nele,\n\n69 Euro." } });
  await expect(said(page)).toContainText("Tom hat Nele gerade geantwortet.", { timeout: 15_000 });
  await expect(page.getByRole("article", { name: "Antwort an Nele Sommer" })).toBeHidden();
  await page.keyboard.press("ControlOrMeta+z");
  await expect(said(page)).toContainText("Zurückgeholt.");
  await tom.close();
});

test("T23 the keyboard is enough: on, back, open, send from anywhere, never two at once, and the last step back", async ({ page }) => {
  const id = await asks(page, "Olaf Kern", "Was kostet eine Durchsicht für mein Liegerad?");
  await asks(page, "Pia Voss", "Was kostet eine Durchsicht für mein Lastendreirad?");
  await page.goto("/");
  const on = page.locator('[aria-current="true"][data-row]'), first = await on.textContent();
  await page.keyboard.press("j");
  await expect(on).not.toHaveText(first!);
  await page.keyboard.press("k");
  await expect(on).toHaveText(first!);
  await page.keyboard.press("?");
  await expect(page.getByRole("dialog")).toContainText("Nächste");
  // Whoever speaks to the computer switches the letters off.
  await page.getByRole("dialog").getByRole("switch").click();
  await page.keyboard.press("Escape");
  await page.keyboard.press("j");
  await expect(on).toHaveText(first!);
  await page.getByRole("button", { name: "Was die Tasten tun" }).click();
  await page.getByRole("dialog").getByRole("switch").click();
  await page.keyboard.press("Escape");

  await row(page, /mein Liegerad/).click();
  const olaf = page.getByRole("article", { name: "Antwort an Olaf Kern" });
  await expect(olaf.getByRole("button", { name: /^(Senden|Weiterlesen)$/ })).toBeEnabled();
  // The hand is quicker than the eye: the second press and the third do nothing to whom they do not know.
  await expect(async () => {
    await page.keyboard.press("ControlOrMeta+Enter");
    await expect(said(page)).toContainText("Geht an Olaf raus.", { timeout: 400 });
  }).toPass();
  await page.keyboard.press("ControlOrMeta+Enter");
  await page.keyboard.press("ControlOrMeta+Enter");
  await expect(olaf).toBeHidden();
  await page.waitForTimeout(300);
  await expect(said(page).getByText(/^Geht an/)).toHaveCount(1);
  await page.keyboard.press("ControlOrMeta+z");
  await expect(said(page)).toContainText("Zurückgeholt.");
  await expect(olaf).toBeVisible(); // it lies open again

  // The same keys on the list of all requests.
  await page.goto("/requests");
  await expect(page.locator("a[data-row]").first()).toBeVisible();
  await page.keyboard.press("j");
  await page.keyboard.press("ArrowDown");
  const second = await page.locator("a[data-row]").nth(1).getAttribute("href");
  await expect(page.locator("a[data-row]").nth(1)).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(second!);
  // Whoever wants to write writes at once.
  await page.goto(`/requests/${id}`);
  await page.getByRole("article").getByRole("button", { name: "Selbst ändern" }).click();
  await expect(letter(page)).toBeFocused();
});

test("T24 a call half written down is still there after Escape and a reload", async ({ page }) => {
  await page.goto("/requests");
  const call = page.getByRole("button", { name: /Anruf notieren/ }), sheet = page.getByRole("dialog");
  await call.click();
  await sheet.getByRole("textbox", { name: "Worum geht es?" }).fill("Will wissen, ob das Rennrad in 56 noch da ist");
  await page.keyboard.press("Escape");
  await expect(sheet).toBeHidden();
  await page.reload();
  await expect(call).toContainText("Entwurf");
  await call.click();
  await sheet.getByRole("button", { name: "Weiterschreiben" }).click();
  await expect(sheet.getByRole("textbox", { name: "Worum geht es?" })).toHaveValue(/Rennrad in 56/);
  // Who is known by the whole name is taken, visibly, and what is open with them is offered.
  await sheet.getByRole("combobox", { name: "Name" }).fill("sabine krüger");
  await sheet.getByRole("textbox", { name: "Telefon" }).or(sheet.getByRole("button", { name: "Jemand anderes" })).first().focus();
  await expect(sheet.getByRole("button", { name: "Jemand anderes" })).toBeVisible();
  await expect(sheet.getByText(/Mit Sabine ist noch etwas offen/)).toBeVisible();
  await sheet.getByRole("button", { name: "Verwerfen" }).click();
  await expect(call).not.toContainText("Entwurf");
});

test("T25 what one looked for is still there on the way back, and the next who waits is offered", async ({ page }) => {
  await asks(page, "Rosa Lenz", "Was kostet eine Durchsicht für mein Hollandrad?");
  await page.goto("/requests");
  await page.getByRole("radio", { name: "Erledigt" }).click();
  await expect(page).toHaveURL(/show=done/);
  await expect(page.locator("a[data-row]").first()).toContainText(/Erledigt|Hat geholfen/);
  await page.locator("a[data-row]").nth(12).focus();
  const y = await page.evaluate(() => scrollY);
  expect(y).toBeGreaterThan(100);
  await page.locator("a[data-row]").nth(12).click();
  await expect(page).toHaveURL(/requests\/\d+/);
  await page.goBack();
  await expect(page.getByRole("radio", { name: "Erledigt" })).toBeChecked();
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(y);

  await page.getByRole("searchbox").fill("Rosa Lenz");
  await expect(page).toHaveURL(/q=Rosa/);
  await page.locator("a[data-row]").first().click();
  await expect(page).toHaveURL(/requests\/\d+/);
  await page.goBack();
  await expect(page.getByRole("searchbox")).toHaveValue("Rosa Lenz");
  await page.locator("a[data-row]").first().click();
  await send(page.getByRole("article", { name: "Antwort an Rosa Lenz" }));
  await page.getByRole("link", { name: /^Als Nächstes/ }).click();
  await expect(page.getByRole("article").first()).toBeVisible();

  // A phone shows people first, and what each of them needs.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/requests");
  await expect(page.locator("a[data-row]").nth(2)).toBeInViewport();
  await expect(page.locator("a[data-row]").first()).toContainText(/liegt bereit|kannst nur du|brauche|bitte prüfen|Darf ich|Liegt bei|Braucht dich/i);
  await expect(page.locator(".dots")).toBeHidden(); // the picture takes no room from them
});

test("T26 what is put off says when it comes back, and T27 a colleague gets a word with it", async ({ page, browser, baseURL }) => {
  const id = await asks(page, "Vera Blum", "Was kostet eine Durchsicht für mein Faltrad?");
  await page.goto("/");
  await row(page, /mein Faltrad/).click();
  const card = page.getByRole("article", { name: "Antwort an Vera Blum" });
  const more = async (what: string | RegExp) => (await card.getByRole("button", { name: "Mehr" }).click(), await page.getByRole("menuitem", { name: what }).click());
  const back = /Kommt (morgen|am [\p{L}\d. ]+) um 7 wieder/u; // the next day somebody is here
  await more(/^(Morgen|Am .+) wieder$/);
  await expect(said(page)).toContainText(back);
  await page.goto(`/requests?q=Vera`);
  await expect(page.locator("a[data-row]", { hasText: "Vera Blum" })).toContainText(back);
  await page.goto(`/requests/${id}`);
  await expect(page.locator("header.head")).toContainText(back);
  await expect(card).toContainText("69 €"); // the draft is there all the same
  // Whoever is faster than the network keeps what they have opened meanwhile.
  await page.route("**/api/postponeProposal", async (x) => (await new Promise((go) => setTimeout(go, 800)), await x.continue()));
  await more("Jetzt schon vornehmen");
  await more("An Tom geben");
  await expect(page.locator("header.head")).not.toContainText(back);
  await card.getByRole("textbox", { name: "Ein Satz an Tom" }).fill("Schau bitte, ob wir Faltradreifen da haben");
  await card.getByRole("button", { name: "An Tom geben" }).click();
  await expect(said(page)).toContainText("Liegt jetzt bei Tom.");
  await expect(page.locator("li.note", { hasText: "Faltradreifen" })).toContainText("seht nur ihr");
  const tom = await browser.newContext({ baseURL, locale: "de-DE" });
  await tom.addCookies([{ name: "as", value: "tom", url: baseURL! }]);
  const his = await tom.newPage();
  await his.goto("/");
  await row(his, /mein Faltrad/).click();
  await expect(his.getByRole("article", { name: "Antwort an Vera Blum" })).toContainText("Jana: Schau bitte, ob wir Faltradreifen da haben");
  await tom.close();
});

test("T28 what stands nowhere leaves only on the word of whoever sends it, and no letter before it was read", async ({ page }) => {
  await asks(page, "Wim Otten", "Was kostet eine Durchsicht für mein Gravelbike?");
  await page.setViewportSize({ width: 1280, height: 620 });
  await page.goto("/");
  await row(page, /mein Gravelbike/).click();
  const card = page.getByRole("article", { name: "Antwort an Wim Otten" });
  await card.getByRole("button", { name: "Selbst ändern" }).click();
  await letter(page).fill("Hallo Wim,\n\ndas kostet 180 €.");
  await send(card, "180 € stimmt, senden");
  await expect(said(page)).toContainText("Geht an Wim raus.");
  await row(page, /Vorderbremse/).click();
  const long = page.getByRole("article", { name: /Antwort an Sabine/ });
  await long.getByRole("button", { name: "Weiterlesen" }).click();
  await expect(long.getByRole("button", { name: "Halten wir, senden" })).toBeVisible();
  await expect(long.getByText(/^Viele Grüße/)).toBeInViewport();
});

test("T30 a tone is taken with one tap and taken back with one, and what one is typing beside it stays", async ({ page }) => {
  await page.goto("/settings");
  const own = page.getByRole("textbox", { name: "In euren Worten" }), was = await own.inputValue();
  await page.getByRole("textbox", { name: "Was macht ihr?" }).fill("Fahrradladen in Leipzig, seit 1998, jetzt auch mit Verleih");
  await page.getByRole("button", { name: "Per Sie, freundlich und knapp" }).click();
  await expect(said(page)).toContainText("Gut, so schreibe ich ab jetzt.");
  await expect(page.getByRole("textbox", { name: "Was macht ihr?" })).toHaveValue(/jetzt auch mit Verleih/);
  await said(page).getByRole("button", { name: "Rückgängig" }).last().click(); // the other one is for what was typed
  await expect(own).toHaveValue(was);
});

test("T31 whoever wants their data deleted hears it, and the deletion lies ready beside the answer", async ({ page, request }) => {
  const id = await asks(page, "Ria Sandt", "Bitte löscht alle meine Daten.");
  await page.goto(`/requests/${id}`);
  const answer = page.getByRole("article", { name: "Antwort an Ria Sandt" });
  await expect(answer).toContainText("Ist die Antwort raus, lege ich dir das Löschen hin.");
  await send(answer);
  await expect(said(page)).toContainText("Geht an Ria raus.");
  await page.goto("/");
  await row(page, /alles über Ria Sandt löschen/).click();
  const card = page.getByRole("article", { name: "Jetzt alles über Ria Sandt löschen?" });
  await expect(card).toContainText("Für immer gelöscht wird");
  await card.getByRole("button", { name: "Für immer löschen" }).click();
  await expect(said(page)).toContainText("Alles gelöscht.");
  await page.goto("/requests?q=Ria");
  await expect(page.getByText("Ria Sandt")).toHaveCount(0);

  // Somebody typed an address on the page: they confirm it first, and nothing is offered before.
  await request.post("/ask/api/new", { data: { text: "Welche Daten habt ihr über mich gespeichert?", name: "Udo Lenz", email: "udo@mail.example", sure: true } });
  await open(page, "Udo Lenz");
  const ask = page.getByRole("article", { name: "Antwort an Udo Lenz" });
  await expect(ask).toContainText("Ob wirklich Udo fragt, weiß noch niemand", { timeout: 20_000 }); // the agent writes it first
  await expect(ask).toContainText("Antworte bitte einmal kurz auf diese Mail");
  await expect(ask.getByRole("button", { name: /zusammenstellen/ })).toHaveCount(0);
});
