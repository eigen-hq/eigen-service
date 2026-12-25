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

// First, because it takes longest: a mail waits a moment before it leaves, and they take a moment to answer.
test("T20 what only someone outside knows gets asked by mail, and their reply becomes the answer", async ({ page }) => {
  await page.goto("/");
  await row(page, /Kettenschutz/).click();
  const card = page.getByRole("article", { name: "Soll ich bei Berg Großhandel nachfragen?" });
  await expect(card.getByLabel("Mailadresse, an die die Frage geht")).toHaveValue("teile@berg-grosshandel.example");
  await expect(card).toContainText("Henrik sieht davon nichts.");
  await card.getByLabel("Was Henrik hört").fill("Hallo Henrik,\n\nwir fragen kurz beim Lieferanten nach.");
  await card.getByRole("button", { name: "Senden", exact: true }).click();
  await expect(said(page)).toContainText("Geht an Berg Großhandel raus.");

  // Taken back within the moment it waits, both texts lie ready again as they were sent.
  await said(page).getByRole("button", { name: "Zurückholen" }).click();
  await row(page, /Kettenschutz/).click();
  await expect(card.getByLabel("Was Henrik hört")).toHaveValue(/wir fragen kurz beim Lieferanten/);
  await card.getByRole("button", { name: "Senden", exact: true }).click();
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
  await page.keyboard.type("Samstag geht nur ");
  // Somebody comes in between, one looks at something else: half a sentence is still there.
  await row(page, /Bremsbeläge/).click();
  await expect(page.getByRole("article", { name: "Antwort an Mehmet Aydın" })).toBeVisible();
  await page.getByRole("link", { name: "Themen", exact: true }).click();
  await page.getByRole("link", { name: "Heute" }).click();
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
  await expect(said(page)).toContainText("Rolf weiß Bescheid");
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
  await expect(said(page)).toContainText("was stimmt, und zeige es dir vorher");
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
  await sheet.getByRole("textbox", { name: "Worum geht es?" }).fill("Was kostet eine Durchsicht für mein Rennrad?");
  await sheet.getByRole("textbox", { name: "Name" }).fill("Uwe Falk");
  await sheet.getByRole("textbox", { name: "Telefon" }).fill("0341 555 201");
  await sheet.getByRole("button", { name: /Notieren|Merken|Schreib/ }).click();
  await expect(page).toHaveURL(/requests\/\d+/);
  await expect(page.getByRole("article", { name: "Antwort an Uwe Falk" })).toContainText("69 €", { timeout: 15_000 });
  await expect(page.getByRole("link", { name: "0341 555 201" })).toBeVisible();
  // Someone we know stands there once, with what is still open.
  await page.goto("/requests");
  await page.getByRole("button", { name: "Anruf notieren" }).click();
  await sheet.getByRole("textbox", { name: "Name" }).fill("Krüg");
  await sheet.getByRole("button", { name: /Sabine Krüger/ }).click();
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
  await page.getByRole("button", { name: "Doch noch nicht" }).click();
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
  await page.getByRole("button", { name: "Doch gleich senden" }).click();
  await page.goto("/");
  await expect(row(page, /Paul das Etikett|Kinderrad/)).toContainText("Steht noch aus");
  await row(page, /Paul das Etikett|Kinderrad/).click();
  await page.getByRole("article", { name: /Paul das Etikett/ }).getByRole("button", { name: "Ist erledigt" }).click();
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
  await expect(page.getByText("Hier frage ich dich vorher.")).toBeVisible();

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
  await sheet.getByRole("textbox", { name: "Name oder Mailadresse" }).fill("Hartmann");
  await sheet.getByRole("button", { name: /Paul Hartmann/ }).click();
  await expect(sheet.getByText(/Mit Paul ist noch etwas offen/)).toBeVisible();
  await sheet.getByRole("button", { name: "Jemand anderes" }).click();
  await sheet.getByRole("textbox", { name: "Name oder Mailadresse" }).fill("mara.klein@mail.example");
  await sheet.getByRole("textbox", { name: "Wie heißt der Mensch dort?" }).fill("Mara Klein");
  await sheet.getByRole("textbox", { name: "Was soll darin stehen?" }).fill("Dein Rad ist fertig, abholen geht heute bis 18 Uhr.");
  await sheet.getByRole("button", { name: "Schreib die Nachricht" }).click();
  await expect(page).toHaveURL(/requests\/\d+/);
  const card = page.getByRole("article", { name: /Nachricht an Mara Klein/ });
  await expect(card).toContainText("Hallo Mara", { timeout: 15_000 });
  await card.getByRole("textbox", { name: "Betreff" }).fill("Dein Rad steht bereit");
  await card.getByRole("button", { name: "Senden" }).click();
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
  await expect(ask.getByRole("button", { name: "Weiter" })).toHaveCSS("background-color", "rgb(255, 212, 0)");
  await expect(ask.getByRole("button", { name: "Weiter" })).toHaveCSS("color", "rgb(16, 16, 18)");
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
  await ask.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await ask.locator("input[type=email]").fill("rita.moll@mail.example");
  await ask.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(ask).toHaveURL(/\/ask\/.{20,}/);
  await open(page, "rita.moll");
  const card = page.getByRole("article", { name: /Antwort an rita/ });
  await expect(card).toContainText("siehst du im Anhang", { timeout: 15_000 });
  await card.getByRole("button", { name: "So findest du die Rahmennummer.pdf weglassen" }).click();
  await card.getByRole("button", { name: "Senden", exact: true }).click();
  await expect(card.getByRole("alert")).toContainText("Darin steht „im Anhang“, es hängt aber nichts an.");
  await card.locator("input[type=file]").setInputFiles({ name: "Skizze.txt", mimeType: "text/plain", buffer: Buffer.from("Unter dem Tretlager") });
  await expect(card.getByRole("alert")).toBeHidden();
  await card.getByRole("button", { name: "Senden", exact: true }).click();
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
