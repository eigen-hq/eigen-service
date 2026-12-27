import { expect, field, spoken, test, type Locator, type Page } from "./hands.ts";

const said = (page: Page) => page.locator(".toasts");

// What whoever is responsible looks at. Each has a customer of its own.

test("T42 what an answer promises is asked before it leaves", async ({ page }) => {
  await page.goto("/");
  const card = page.locator("article").first();
  await expect(card).toContainText("Sabine Krüger");
  await expect(card).toContainText("Zugesagt wird: wir holen es ab, wir sehen uns die Bremse sofort an und du bekommst so lange ein Leihrad. Haltet ihr das?");
  await expect(card.locator(".vow", { hasText: "Leihrad" })).toBeVisible();
  await expect(card).not.toContainText("ich weiß von jeder");
  await expect(card.getByRole("button", { name: "Halten wir, senden" })).toBeEnabled();
});

test("T54 a new price is kept wherever the old one stands, and comes back in one step", async ({ page }) => {
  const post = async (op: string, data: object) => (await page.request.post(`/api/${op}`, { data })).json();
  const a = await post("changeTopic", { title: "Gravur", tell: "Eine Gravur auf dem Rahmen kostet 33 €.", released: true });
  const b = await post("changeTopic", { title: "Geschenke", tell: "Zum Geschenk machen wir eine Gravur für 33,00 Euro.", released: true });
  await post("changeTopic", { title: "Trinkflaschen", tell: "Eine Trinkflasche aus Stahl kostet 33 €.", released: true });
  await page.goto(`/topics/${a.id}`);
  const tell = page.getByRole("textbox", { name: "Das sage ich Kunden" });
  await tell.fill("Eine Gravur auf dem Rahmen kostet 36 €.");
  await expect(page.getByRole("checkbox", { name: /Geschenke/ })).toBeChecked();
  await expect(page.getByRole("checkbox", { name: /Trinkflaschen/ })).not.toBeChecked();
  await page.getByRole("button", { name: "An beiden Stellen merken" }).click();
  const tells = async (id: number) => (await post("getTopic", { topic: id })).tell as string;
  await expect.poll(() => tells(b.id)).toContain("36");
  await said(page).getByRole("button", { name: "Rückgängig" }).click();
  await expect.poll(() => tells(b.id)).toContain("33,00 Euro");
  await expect.poll(() => tells(a.id)).toContain("33 €");
});

test("T54 an answer waits with the old price: the new one goes in right there, for everyone", async ({ page }) => {
  const post = async (op: string, data: object) => (await page.request.post(`/api/${op}`, { data })).json();
  const a = await post("changeTopic", { title: "Einbau", tell: "Ein Paar Bremsbeläge für 14,90 € bauen wir gleich ein.", released: true });
  const card = (await post("getToday", {})).decisions.find((d: any) => d.card.input.text?.includes("14,90 €")).card.id as number;
  const other = async () => (await post("getTopic", { topic: a.id })).tell as string;
  await page.goto(`/?card=c${card}`);
  const sheet = page.locator("article").first(), old = sheet.getByRole("button", { name: "14,90 €" });
  await old.click();
  await sheet.getByRole("textbox", { name: "Neuer Preis" }).fill("16,90");
  await expect(sheet.getByRole("checkbox", { name: /Einbau/ })).toBeChecked();
  await sheet.getByRole("button", { name: "An beiden Stellen merken" }).click();
  await expect(sheet.getByRole("button", { name: "16,90 €" })).toBeVisible();
  await expect(sheet.getByRole("textbox", { name: "Neuer Preis" })).toHaveCount(0);
  expect(await other()).toContain("16,90 €");
  await said(page).getByRole("button", { name: "Rückgängig" }).click();
  await expect(old).toBeVisible();
  expect(await other()).toContain("14,90 €");
  // Written over in the letter, it asks whether that holds for everyone.
  await sheet.getByRole("button", { name: "Selbst ändern" }).click();
  const text = sheet.getByRole("textbox", { name: "Antwort an den Kunden" });
  await text.fill((await text.inputValue()).replace("14,90 €", "15,90 €"));
  await expect(sheet).toContainText("Kostet das jetzt für alle 15,90 € statt 14,90 €?");
  await sheet.getByRole("button", { name: "An beiden Stellen merken" }).click();
  await expect.poll(other).toContain("15,90 €");
  await expect(sheet).not.toContainText("Kostet das jetzt für alle");
  await expect(text).toHaveValue(/15,90 €/);
});

test("T57 what one comes for beside what waits is one press away", async ({ page }) => {
  await page.goto("/");
  const row = page.getByRole("navigation", { name: "Was möchtest du tun?" }), sheet = page.getByRole("dialog");
  for (const [press, field] of [["Anruf notieren", "Worum geht es?"], ["Nachricht schreiben", /./]] as const) {
    await row.getByRole("button", { name: press }).click();
    await expect(sheet.getByRole("textbox", { name: field }).first()).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(sheet).toHaveCount(0);
  }
  await row.getByRole("button", { name: "Urlaub oder Verzögerung" }).click();
  await sheet.getByRole("textbox", { name: "So lesen es Kunden" }).fill("Am Montag haben wir wegen Umbau zu.");
  await sheet.getByRole("button", { name: "So sagen" }).click();
  await expect(said(page)).toContainText("Gut, das sage ich allen, die es angeht.");
  await said(page).getByRole("button", { name: "Doch nicht" }).click();
  await expect(said(page)).toContainText("Gilt nicht mehr.");
  await expect.poll(async () => (await (await page.request.post("/api/listNotices", { data: {} })).json()).notices.some((n: any) => n.text.includes("Umbau"))).toBe(false);
});

test("T43 what it never does alone stands in one place, and takes our own words", async ({ page }) => {
  await page.goto("/settings#never");
  const never = page.locator("#never");
  await expect(never).toBeInViewport();
  await expect(never.getByRole("listitem").filter({ hasText: "Jemand beschwert sich." })).toBeVisible();
  const word = never.getByRole("textbox");
  await word.fill("Tandem");
  await word.press("Enter");
  await expect(said(page)).toContainText("Geht es um „Tandem“, siehst du es immer zuerst.");
  await expect(word).toHaveValue("");
  // Opening hours it answers alone; with that word in the question it does not.
  const ask = async (name: string, text: string) => {
    const { id } = await (await page.request.post("/api/createRequest", { data: { name, email: `${name.toLowerCase().replace(" ", ".")}@mail.example`, text } })).json();
    await expect.poll(async () => (await (await page.request.post("/api/getRequest", { data: { request: id } })).json()).request.state, { timeout: 15_000 }).not.toBe("working");
    return id as number;
  };
  const id = await ask("Udo Tamm", "Habt ihr samstags offen? Ich komme mit dem Tandem.");
  await page.goto(`/requests/${id}`);
  await expect(page.locator("article").first()).toContainText("Darin geht es um „Tandem“. Das wollt ihr immer selbst sehen.");
  await page.goto("/settings#never");
  await never.getByRole("button", { name: "„Tandem“ wegnehmen" }).click();
  await expect(never.getByText("Tandem")).toHaveCount(0);
});

test("T44 whoever wants to be deleted hears it first, and only what is true", async ({ page }) => {
  const { id } = await (await page.request.post("/api/createRequest", { data: { name: "Rosa Keil", email: "rosa.keil@mail.example", text: "Meine Bestellung 48290 ist da, danke. Bitte löscht jetzt alle meine Daten." } })).json();
  await page.goto(`/requests/${id}`);
  await page.getByRole("button", { name: "Mehr", exact: true }).first().click();
  await page.getByText("Alles über Rosa löschen").click();
  const sheet = page.getByRole("dialog");
  await expect(sheet).toContainText("Rechnungen zu Käufen");
  await expect(sheet.getByRole("switch", { name: "Rosa vorher antworten" })).toBeChecked();
  const letter = sheet.getByRole("textbox", { name: "Die Antwort" });
  await expect(letter).toHaveValue(/Hallo Rosa,[^]*du hast uns gebeten[^]*Rechnungen zu deinen Käufen heben wir weiter auf/);
  await expect(letter).not.toHaveValue(/Mehr hatten wir/);
  await expect(sheet).toContainText("Geht an rosa.keil@mail.example, bevor ich lösche.");
  await sheet.getByRole("button", { name: "Für immer löschen" }).click();
  await expect(said(page)).toContainText("Gelöscht, für immer.", { timeout: 15_000 });
  await expect(page).toHaveURL(/\/requests$/);
  expect((await (await page.request.post("/api/findRequests", { data: { text: "rosa.keil@mail.example" } })).json()).requests).toHaveLength(0);
});

test("T29 topics: first what wants a yes, and how many it takes until it asks", async ({ page }) => {
  await page.goto("/topics");
  const group = (name: string) => page.locator("section", { has: page.getByRole("heading", { name }) });
  await expect(group("Hier zeige ich dir jede Antwort vorher").getByRole("link", { name: /Bezahlen im Shop/ })).toContainText(/noch \d+, dann frage ich dich/);
  await group("Darf ich das allein?").getByRole("link", { name: /Werkstatt/ }).click();
  await expect(page.getByRole("heading", { name: "Darf ich das allein?" })).toBeVisible();
  // Not yet: that is heard, and it does not ask right back.
  await page.getByRole("button", { name: "Zeig mir weiter jede" }).click();
  await expect(page.getByText("Hier zeige ich dir jede Antwort vorher.")).toBeVisible();
  await expect(page.getByText(/Gehen (noch )?\d+ Antworten .*unverändert raus, frage ich dich/)).toBeVisible();
});

test("T46 what we tell people is found by any word of it, and the example has more than one pair of eyes", async ({ page }) => {
  await page.goto("/requests");
  await page.getByRole("button", { name: "Anruf notieren" }).click();
  const call = page.getByRole("dialog");
  await call.getByRole("textbox", { name: "Worum geht es?" }).fill("Fragt, was eine Durchsicht kostet");
  await expect(call.getByRole("status")).toContainText("Werkstatt Eine Durchsicht kostet 69 €");
  await call.getByRole("button", { name: "Verwerfen" }).click();
  // Tom sees his own: what lies with Jana is not among it.
  await page.goto("/");
  await page.getByRole("link", { name: "Einstellungen, Jana Lindner" }).click();
  await page.getByRole("dialog").getByRole("button", { name: /Tom Brandt/ }).click();
  await expect(page.getByText(/^(Gute Nacht|Guten Morgen|Hallo|Guten Abend), Tom$/)).toBeVisible();
  // Whom somebody was unhappy with is one press away from the number.
  await page.goto("/requests?show=upset");
  await expect(page.getByRole("link", { name: /Fahrradschloss erst nach neun Tagen/ })).toBeVisible();
});

test("T45 the first day asks who the mail is with, says that it hears nobody, and opens the page with our name", async ({ browser, baseURL }) => {
  const at = new URL(baseURL!);
  at.port = String(Number(at.port) + 1); // the empty one beside it
  const page = await (await browser.newContext({ baseURL: at.origin, locale: "de-DE" })).newPage();
  await page.goto("/settings");
  await page.getByRole("button", { name: "Euer Postfach verbinden" }).click();
  await page.getByRole("textbox", { name: "Adresse", exact: true }).fill("info@blumen-ida-nirgends.example");
  await page.getByLabel("Passwort").fill("geheim");
  await page.getByRole("button", { name: "Verbinden", exact: true }).click();
  const who = page.getByRole("group", { name: "Bei wem habt ihr eure Mail?" });
  await expect(who).toContainText("Von selbst finde ich es nicht.", { timeout: 30_000 });
  await expect(page.getByText("IMAP", { exact: false })).toHaveCount(0);
  await who.getByRole("button", { name: "ALL-INKL" }).click();
  await expect(page.getByRole("textbox", { name: "Euer Login dort, zum Beispiel w0123456" })).toBeVisible();
  await who.getByRole("button", { name: "Microsoft 365" }).click();
  await expect(page.getByText("Mit Adresse und Passwort komme ich dort nicht hinein")).toBeVisible();

  // Nobody can reach it yet, and it says so, also when somebody noted a call.
  const { id } = await (await page.request.post("/api/createRequest", { data: { name: "Elke Moser", phone: "0341 5551234", channel: "phone", text: "Fragt nach Rosen" } })).json();
  await page.request.post("/api/closeRequest", { data: { request: id } });
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Noch höre ich niemanden.");

  // A website that does not open is no website read.
  await page.goto("/settings");
  const site = page.getByRole("textbox", { name: /^Website/ });
  await site.fill("blumen-ida.example");
  await site.press("Enter");
  await expect(page.getByRole("alert")).toContainText("blumen-ida.example öffnet sich hier nicht.");
  expect(JSON.stringify(await (await page.request.post("/api/listLog", { data: {} })).json())).not.toContain("Website");

  await page.getByRole("switch", { name: "Seite für Kunden" }).click();
  await expect(page.getByText("Impressum und Datenschutzerklärung fehlen noch.")).toBeVisible();
  const open = page.getByRole("button", { name: "Vorerst ohne öffnen" });
  await expect(open).toBeDisabled();
  await page.getByRole("textbox", { name: /Wie heißt ihr/ }).fill("Blumen Ida");
  await open.click();
  await expect(page.getByRole("switch", { name: "Seite für Kunden" })).toBeChecked();
  await expect(page.getByText("Impressum und Datenschutzerklärung fehlen noch auf der Seite.")).toBeVisible();
  await page.goto("/ask");
  await expect(page.locator("body")).toContainText("Blumen Ida");
  await expect(page.locator("body")).not.toContainText("radwerk");
});

test("T58 what I say yes to is on the screen when I get to it, on a small laptop, too", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  const today = await (await page.request.post("/api/getToday", { data: {} })).json();
  const waits = today.decisions.filter((d: any) => d.card.kind === "sendAnswer" && !d.check?.missing && d.card.input.text.length < 350);
  expect(waits.length).toBeGreaterThan(1);
  const read = async () => {
    const card = page.locator(".deck article");
    await expect(card.getByRole("button", { name: /senden$/i }).first()).toBeEnabled();
    await expect(card.getByRole("button", { name: "Weiterlesen" })).toHaveCount(0);
    // Its last line stands above the yes, and nothing lies on it.
    const [end, yes] = await card.evaluate((x) => [x.querySelector(".paper")!.getBoundingClientRect().bottom - 16, x.querySelector(".acts .b.p")!.getBoundingClientRect().top]);
    expect(end).toBeLessThanOrEqual(yes!);
  };
  for (const d of waits.slice(0, 4)) {
    await page.goto(`/?card=c${d.card.id}`);
    await read();
  }
  // And on from one to the next; the first one is open already.
  await page.goto("/");
  const list = page.getByRole("complementary", { name: "Der Reihe nach" });
  for (const d of [...waits.slice(1, 3), waits[0]]) {
    await list.getByRole("button", { name: d.request.gist }).click();
    await read();
  }
});

test("T59 one sentence fills a form, nothing moves while I type, and what is known of a customer is changed where it stands", async ({ page }) => {
  /** Where the name of every field and every button of a form stands. Only of this one: others change the settings meanwhile. */
  const places = (field: Locator) => field.evaluate((f) => [...f.closest("[role=dialog], section, main")!.querySelectorAll<HTMLElement>(".field > :first-child, .foot button")].map((e) => `${e.textContent!.trim().replace(/(Schon bekannt\?|\s*angenommen.*|Verwerfen|Abbrechen)$/, "")} ${Math.round(e.getBoundingClientRect().top + scrollY)}`));
  const typed = async (name: string | RegExp, text: string) => {
    const field = page.getByRole("textbox", { name }).first();
    const empty = !(await field.inputValue()), before = await places(field);
    await field.fill("Kurz.");
    const was = await places(field);
    expect(was.length).toBeGreaterThan(0);
    if (empty) expect(was).toEqual(before); // the first letter moves nothing either
    await field.fill(text);
    await page.waitForTimeout(1500);
    expect(await places(field)).toEqual(was);
  };
  await page.goto("/settings");
  await expect(page.getByRole("textbox", { name: "Was macht ihr?" })).toHaveValue(/Radwerk/);
  await typed("In euren Worten", "Wir sagen du.");
  await typed("Was macht ihr?", "Ein Fahrradladen in Leipzig.");
  await page.keyboard.press("Tab");
  await expect(said(page)).toContainText("Gemerkt.");
  await page.reload();
  await expect(page.getByRole("textbox", { name: "In euren Worten" })).toHaveValue("Wir sagen du.");
  const post = async (op: string, data: object) => (await page.request.post(`/api/${op}`, { data })).json();
  const a = await post("changeTopic", { title: "Klingel", tell: "Eine Klingel kostet 12 €.", released: true });
  await page.goto(`/topics/${a.id}`);
  await typed("Das sage ich Kunden", "Das ist vieleicht so.");
  // A sentence fills the form, and every field and button stays where it was.
  await page.goto("/");
  const sheet = page.getByRole("dialog"), ring = page.getByRole("button", { name: "Anruf notieren" });
  await ring.click();
  await sheet.getByRole("textbox", { name: /worum geht es/i }).fill("Rolf, sein Licht flackert.");
  await page.keyboard.press("Escape"); // a call half noted waits above the next one, and stays there
  await ring.click();
  await expect(sheet).toContainText("Rolf, sein Licht flackert.");
  await typed(/worum geht es/i, "Sabine Krüger, ihre Bremse quietscht, was kostet eine Durchsicht? Tom soll morgen zurückrufen, es eilt.");
  await expect(sheet).toContainText("Mit Sabine ist noch etwas offen");
  await expect(sheet.getByRole("group", { name: /^Name/ })).toContainText("Sabine Krüger");
  await expect(sheet.getByRole("combobox", { name: "Wer kümmert sich?" })).toHaveValue(/tom/);
  await expect(sheet.getByRole("checkbox", { name: "Eilt" })).toBeChecked();
  await expect(sheet).toContainText("Danach ruft Tom Sabine morgen zurück.");
  await sheet.getByRole("combobox", { name: "Wer kümmert sich?" }).selectOption({ label: "Ich" });
  await sheet.getByRole("textbox", { name: /worum geht es/i }).fill("Sabine Krüger, ihre Bremse quietscht sehr. Tom soll heute zurückrufen.");
  await expect(sheet).toContainText("Danach rufst du Sabine heute zurück."); // what one set by hand stays
  await sheet.getByRole("button", { name: "Verwerfen", exact: true }).click();
  await page.getByRole("button", { name: "Urlaub oder Verzögerung" }).click();
  await typed("So lesen es Kunden", `Vom ${spoken(28)} bis ${spoken(37)} haben wir zu.`);
  await expect(sheet).toContainText(`Es gilt vom ${spoken(28)} bis ${spoken(37)}.`);
  await page.keyboard.press("Escape");
  await page.goto("/topics");
  await page.getByRole("button", { name: "Neues Thema" }).first().click();
  await typed("Was darf ich Kunden sagen?", "Eine Klingel mit Gravur kostet 20 €.");
  await expect(sheet).toContainText("„Klingel“ gibt es schon.");
  await sheet.getByRole("button", { name: "Merken" }).click();
  await expect(page.getByRole("textbox", { name: "Das sage ich Kunden" })).toHaveValue("Eine Klingel kostet 12 €.\nEine Klingel mit Gravur kostet 20 €.");
  const { id } = await post("createRequest", { text: "Habt ihr Klingeln?", name: "Karla Brnd", email: "karla@mail.example" });
  await page.goto(`/requests/${id}`);
  await page.getByRole("button", { name: "Name ändern" }).click();
  await field(page);
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("Karla Brand");
  await page.keyboard.press("Enter");
  await expect(said(page)).toContainText("Gemerkt.");
  await expect(page.getByRole("heading", { name: "Karla Brand" })).toBeVisible();
});
