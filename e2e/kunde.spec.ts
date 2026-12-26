import { expect, type Page, test } from "./hands.ts";

// What customers do once their question is sent, on a phone (docs/stories.md, C14 to C18).
test.beforeEach(({ context }, info) => context.setExtraHTTPHeaders({ "X-Forwarded-For": `10.6.${info.workerIndex}.${info.line % 250}` }));

type Asked = { state: string; turns: object[] } & Record<string, unknown>;
/** What the page would say in a moment nobody can bring about here: a model that hangs, a colleague on the phone. */
const as = (page: Page, now: (a: Asked) => object) =>
  page.route("**/ask/api/at/*", async (route) => {
    if (route.request().method() !== "GET") return route.continue();
    const response = await route.fetch(), a = (await response.json()) as Asked;
    return route.fulfill({ response, json: { ...a, ...now(a) } });
  });
const staff = async (page: Page, op: string, data: object) => expect((await page.request.post("/api/" + op, { data })).ok()).toBeTruthy();
const number = async (page: Page) => Number(/Anfrage (\d+)/.exec(await page.locator("p.foot").innerText())![1]);
const send = (page: Page) => page.getByRole("button", { name: /^(Abschicken|Trotzdem fragen)$/ }).click();
const ask = async (page: Page, text: string, to: string, way?: string) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill(text);
  if (way) await page.getByRole("button", { name: way }).click();
  await page.locator("input[type=email], input[type=tel]").first().fill(to);
  await send(page);
  await expect(page).toHaveURL(/\/ask\/.{20,}/);
};

test("C14 after sending, a person or a call is one press away, and it stays with the person", async ({ page }) => {
  test.setTimeout(70_000); // an answer of a person leaves after half a minute
  await as(page, (a) => (a.turns.length === 1 && a.state === "answered" ? { state: "working" } : {}));
  await ask(page, "Wie viel Luft gehört in die Reifen von meinem alten Hollandrad?", "wolter@kunde.example");
  await page.getByRole("button", { name: "Lieber ein Mensch" }).click();
  await expect(page.getByRole("heading", { name: "Das beantwortet ein Mensch." })).toBeFocused();
  await expect(page.getByRole("link", { name: /030 23125 014/ })).toHaveAttribute("href", "tel:03023125014");
  // He would rather talk: the address becomes a number, and may become an address again.
  await page.getByRole("button", { name: "Lieber ein Anruf" }).click();
  await page.getByRole("textbox", { name: "Telefonnummer" }).fill("0341 555 0123");
  await page.getByRole("button", { name: "Bitte anrufen" }).click();
  await expect(page.getByRole("heading", { name: "Ein Mensch ruft an." })).toBeVisible();
  await expect(page.getByRole("main").getByText(/^Wir rufen unter 0341\s555\s0123 an/)).toBeVisible();
  await page.getByRole("button", { name: "Nummer ändern" }).click();
  await page.getByRole("button", { name: "Zurück" }).click();
  await page.getByRole("button", { name: "Nummer ändern" }).click();
  await page.getByRole("textbox", { name: "Mailadresse oder Telefonnummer" }).fill("wolter@kunde.example");
  await page.getByRole("button", { name: "Ändern", exact: true }).click();
  await expect(page.getByRole("main").getByText(/^Die Antwort erscheint hier und geht an wolter@kunde.example/)).toBeVisible();
  // A person answers. What one adds then is nothing the machine looks up, and nothing it answers.
  await staff(page, "sendAnswer", { request: await number(page), text: "Hallo Herr Wolter,\n\n4 bar sind richtig." });
  await expect(async () => {
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange"))); // whoever comes back to the page sees it at once
    await expect(page.getByRole("heading", { name: "Jana hat geschrieben." })).toBeAttached({ timeout: 1000 });
  }).toPass({ timeout: 40_000 });
  await page.getByRole("textbox", { name: "Noch etwas dazu schreiben" }).fill("Habt ihr am Samstag offen?");
  await page.getByRole("button", { name: "Senden" }).click();
  await expect(page.getByRole("heading", { name: /ist dran|Mensch/ })).toBeVisible();
  await page.waitForTimeout(4000); // so long the machine takes for that question elsewhere
  await expect(page.getByRole("heading", { name: /ist dran|Mensch/ })).toBeVisible();
  await expect(page.locator("li.said")).toHaveCount(4);
});

test("C15 when it takes long, that is said, and nobody smiles at an accident", async ({ page }) => {
  let late = false;
  await as(page, (a) => ({ state: "working", late, turns: a.turns.slice(0, 1) }));
  await ask(page, "Welcher Schlauch passt in einen Reifen mit 28 Zoll?", "lea@kunde.example");
  await expect(page.getByRole("main").getByText(/meist unter einer Minute/)).toBeVisible();
  late = true;
  await expect(page.getByRole("heading", { name: "Das dauert heute länger." })).toBeVisible({ timeout: 10_000 });
  await expect(page.locator("main").getByText(/unter einer Minute/)).toHaveCount(0);
  await expect(page.getByRole("main").getByText(/Die Antwort geht an lea@kunde.example, die Seite kann also zu/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Lieber ein Mensch" })).toBeVisible();
  await page.unrouteAll();
  await ask(page, "Während der Fahrt hat sich der Lenker verdreht. Das ist lebensgefährlich!", "0151 23456912", "Lieber ein Anruf");
  await expect(page.getByText(/^Das tut uns leid. Was nicht sicher ist, bitte erst einmal nicht weiter benutzen. Bei Feuer, Rauch oder Verletzten/).first()).toBeVisible();
  await expect(page.getByRole("link", { name: "112" })).toHaveAttribute("href", "tel:112");
  await expect(page.locator(".think svg")).toHaveCount(0);
});

test("C16 a call is on the page when there was one", async ({ page }) => {
  let call: object | undefined, again: string | undefined;
  const at = new Date().toISOString();
  await as(page, (a) => (call ? { state: "answered", turns: [...a.turns, call] } : { missed: at, again }));
  // C20: a number that cannot be one is asked about first.
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Wann ist mein Rad fertig?");
  await page.getByRole("button", { name: "Lieber ein Anruf" }).click();
  await page.locator("input[type=tel]").fill("0171 2233");
  await send(page);
  await expect(page.getByText("Da fehlen wohl Ziffern: 0171 2233.").first()).toBeVisible();
  await page.locator("input[type=tel]").fill("0341 555 0177");
  await send(page);
  await expect(page).toHaveURL(/\/ask\/.{20,}/);
  await expect(page.getByRole("main").getByText(/^Wir haben es heute um \d\d:\d\d versucht und probieren es noch einmal/)).toBeVisible();
  await expect(page.getByText(/telefoniert/)).toHaveCount(0);
  again = new Date(Math.ceil(Date.now() / 36e5 + 1) * 36e5).toISOString();
  await page.reload();
  await expect(page.getByRole("main").getByText(/probieren es (morgen )?ab etwa \d+ Uhr noch einmal/)).toBeVisible();
  call = { mine: false, by: "Jana", call: true, at, text: "Es ist Freitag fertig. Den Stand zeigt www.radwerk.example/stand, Fragen gern an hallo@radwerk.example oder 030 23125 014. Es kostet 89 €." };
  await page.reload();
  await expect(page.getByRole("heading", { name: "Wir haben telefoniert." })).toBeVisible();
  await expect(page.getByText(/^Jana am Telefon, heute/).first()).toBeVisible();
  await expect(page.getByRole("button", { name: /geholfen/ })).toHaveCount(0);
  // What the company wrote can be pressed.
  for (const [name, href] of [["www.radwerk.example/stand", "https://www.radwerk.example/stand"], ["hallo@radwerk.example", "mailto:hallo@radwerk.example"], ["030 23125 014", "tel:03023125014"]] as const)
    await expect(page.locator("li.said").last().getByRole("link", { name })).toHaveAttribute("href", href);
});

test("C17 every question asked here leads back, and the next one knows where its answer goes", async ({ page }) => {
  await ask(page, "Habt ihr am Samstag offen, und wo kann ich parken?", "james@kunde.example");
  await expect(page.getByRole("heading", { name: "Hier ist die Antwort." })).toBeVisible({ timeout: 15_000 });
  await page.getByRole("button", { name: "Das hat geholfen" }).click();
  await expect(page.getByRole("heading", { name: "Schön, dass es geholfen hat." })).toBeVisible();
  // Settled, and still there. The address is not asked for again, and the device keeps none.
  await page.goto("/ask");
  await expect(page.getByRole("button", { name: /Zur letzten Frage/ })).toContainText("wo kann ich parken");
  await page.getByRole("textbox").first().fill("Ich möchte mit einem Menschen sprechen: Baut ihr mir ein Lastenrad um?");
  await expect(page.getByText("Die Antwort kommt an j…@kunde.example.").first()).toBeVisible();
  expect(await page.evaluate(() => JSON.stringify(localStorage))).not.toContain("kunde.example");
  await page.getByRole("button", { name: /Abschicken|Trotzdem fragen/ }).click();
  await expect(page.locator("li.mine")).toContainText("Lastenrad");
  // Both stand in a short list.
  await page.goto("/ask");
  await page.getByRole("button", { name: "Eine weitere Frage" }).click();
  await expect(page.locator(".prior button", { hasText: "wo kann ich parken" })).toContainText("Beantwortet");
  await page.locator(".prior button", { hasText: "Lastenrad" }).click();
  await expect(page.locator("li.mine")).toContainText("Lastenrad");
});

test("C22 question and address go into one field, and nothing more is asked", async ({ page }) => {
  await page.goto("/ask");
  const field = page.getByRole("textbox", { name: "Die Frage" }), mail = page.locator("input[type=email]");
  await expect(field).toHaveAttribute("placeholder", /^Worum geht es, und an welche Mailadresse geht die Antwort\?/);
  // Two addresses: they see which one it is.
  await field.fill("Ich hatte an alt@kunde.example geschrieben. Wo bleibt mein Rad? hanna@kunde.example");
  await expect(mail).toHaveValue("hanna@kunde.example");
  await field.fill("hanna@kunde.example");
  await send(page);
  await expect(page.getByRole("alert")).toHaveText("Worum geht es? Ein Satz genügt.");
  await field.fill("Wo bleibt mein Rad aus Auftrag 4711? Hanna Wirth, hanna@kunde.example");
  await expect(page.getByText("Die Antwort kommt an hanna@kunde.example.")).toBeVisible();
  await expect(mail).toHaveCount(0);
  // It can be another one all the same.
  await page.getByRole("button", { name: "Ändern" }).click();
  await expect(mail).toBeFocused();
  await expect(mail).toHaveValue("hanna@kunde.example");
  await page.reload();
  await expect(mail).toHaveCount(0);
  await send(page);
  await expect(page).toHaveURL(/\/ask\/.{20,}/);
  // Whoever gets the link reads the question, not the address.
  await expect(page.locator("li.mine").first()).toContainText("Hanna Wirth, h…@kunde.example");
});

test("C18 a long letter has arrived at a glance, and large letters push nothing off the screen", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addInitScript(() => addEventListener("DOMContentLoaded", () => (document.documentElement.style.fontSize = "24px")));
  const fits = async () => expect(await page.locator("main :is(a, button, input, textarea)").evaluateAll((l) => l.filter((x) => x.getBoundingClientRect().right > innerWidth).map((x) => x.textContent))).toEqual([]);
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Sehr geehrte Damen und Herren,\n\n" + "ich wende mich heute an Sie, weil mir der Sattel zu hoch steht und ich ihn nicht verstellen kann. ".repeat(12) + "\n\nMit freundlichen Grüßen\nErnst Wolter");
  await page.getByRole("button", { name: "Lieber ein Mensch" }).click();
  await send(page); // the address is missing: that stands under its field, not under the name
  const mail = page.getByLabel("E-Mail oder Telefonnummer");
  await expect(mail).toHaveAccessibleDescription(/fehlt noch/);
  await fits();
  await mail.fill("ernst@kunde.example");
  await send(page);
  await expect(page.getByRole("heading", { name: "Danke, der Brief ist da." })).toBeVisible();
  await expect(page.getByText(/^Ein Mensch liest ihn/)).toBeInViewport();
  await page.getByRole("button", { name: "Adresse ändern" }).click();
  await fits();
  await page.getByRole("button", { name: "Ganz lesen" }).click();
  await expect(page.getByText(/Ernst Wolter$/).first()).toBeVisible();
});

test("C19 whoever wants their data gone is told to answer our mail, and C21 that nobody is there today", async ({ page }) => {
  let now: object = {};
  await as(page, (a) => ({ state: "answered", reply: true, mail: "m…@schule.example", turns: [...a.turns.slice(0, 1), { mine: false, by: "Jana", mailed: true, text: "", at: new Date().toISOString() }], ...now }));
  await ask(page, "Löscht bitte alle meine Daten.", "mia@schule.example", "Lieber ein Mensch");
  await expect(page.getByRole("heading", { name: "Bitte einmal auf unsere Mail antworten." })).toBeVisible();
  await expect(page.getByRole("main").getByText(/Unsere Mail ging an .*@schule.example. Bitte einmal kurz darauf antworten/)).toBeVisible();
  await expect(page.getByText("Das steht in unserer Mail.").first()).toBeVisible();
  now = { state: "people", reply: false, closed: true, opens: new Date(Date.now() + 3 * 864e5).toISOString().slice(0, 10), usually: undefined, late: false };
  await page.reload();
  await expect(page.getByRole("main").getByText(/Heute ist zu, ab \p{L}+ ist wieder jemand da./u)).toBeVisible();
});

test("C13 whoever reads Polish asks in Polish, and what we say about it is in Polish, too", async ({ browser }, info) => {
  const context = await browser.newContext({ ...info.project.use, locale: "pl-PL", extraHTTPHeaders: { "X-Forwarded-For": "10.6.88.1" } }), page = await context.newPage();
  await page.goto("/ask");
  await expect(page.locator("html")).toHaveAttribute("lang", "pl");
  await page.getByRole("textbox", { name: "Pytanie" }).fill("Czy naprawiacie też rowery elektryczne innych marek?");
  await page.getByRole("button", { name: "Wolę telefon" }).click();
  await page.getByRole("textbox", { name: "Numer telefonu" }).fill("0171 22");
  await page.getByRole("button", { name: "Wyślij" }).click();
  await expect(page.getByRole("alert")).toContainText("Chyba brakuje cyfr: 0171 22.");
  await page.getByRole("textbox", { name: "Numer telefonu" }).fill("0171 2233446");
  await page.getByRole("button", { name: "Wyślij" }).click();
  await expect(page.getByRole("heading", { name: "Zadzwoni człowiek." })).toBeVisible();
  await expect(page.getByRole("main").getByText(/^Zadzwonimy pod 0171\s2233446, zwykle (najpóźniej|w ciągu godziny)/)).toBeVisible();
  const words = (await page.getByRole("main").innerText()).toLowerCase();
  expect(words, words).not.toMatch(/\b(the|answer|call|send|die|antwort|anrufen)\b/);
  await context.close();
});
