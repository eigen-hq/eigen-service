import { deflateSync } from "node:zlib";
import { expect, type Page, test } from "./hands.ts";

// What customers do on the page where they ask, on a phone (docs/stories.md). Each has an address of their own.
test.beforeEach(({ context }, info) => context.setExtraHTTPHeaders({ "X-Forwarded-For": `10.0.${info.workerIndex}.${info.line % 250}` }));

test("C1 the answer stands there before one has asked", async ({ page }) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Was kostet der Versand nach Österreich?");
  await expect(page.getByText("9,90 €").first()).toBeVisible();
  // A drawing says it better than words: it stands beside the answer.
  await page.getByRole("textbox").first().fill("Wo finde ich die Rahmennummer?");
  const paper = page.getByRole("link", { name: /So findest du die Rahmennummer/ });
  await expect(paper).toBeVisible();
  const got = await page.request.get((await paper.getAttribute("href"))!);
  expect(got.headers()["content-type"]).toBe("application/pdf");
});

test("C2 a question is answered while one waits, and says that an AI wrote it", async ({ page }) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Habt ihr am Samstag offen, und wo kann ich parken?");
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.locator("input[type=email]").fill("mia@kunde.example");
  await page.locator("input[autocomplete=name]").fill("Mia Berg");
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page).toHaveURL(/\/ask\/.{20,}/);
  await expect(page.getByText(/Hallo Mia/).first()).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/KI/).first()).toBeVisible();
  await expect(page).toHaveTitle("Hier ist die Antwort – Radwerk Lindner");
  // It did not help: they say what is missing, and a person reads it.
  await page.getByRole("button", { name: "Das hat nicht geholfen" }).click();
  await page.getByRole("textbox", { name: "Was fehlt noch?" }).fill("Ich meinte den Samstag nach Neujahr.");
  await page.getByRole("button", { name: "An einen Menschen" }).click();
  await expect(page.getByRole("heading", { name: "Das beantwortet ein Mensch." })).toBeFocused();
  await expect(page.locator("li.mine").last()).toContainText("Ich meinte den Samstag nach Neujahr.");
  // From then on a person sees each answer on it first. The other tests need it as it was.
  const again = await page.request.post("/api/trustTopic", { data: { topic: "Öffnungszeiten" } });
  expect(await again.json()).toMatchObject({ title: "Öffnungszeiten", alone: true });
});

test("C3 one can ask for a person, and no answer comes by itself", async ({ page }) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Ich möchte mit einem Menschen sprechen, es geht um mein Rad.");
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.locator("input[type=email]").fill("jo@kunde.example");
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByText(/Mensch|jemand/).first()).toBeVisible();
});

test("C4 a wrong address is said at once", async ({ page }) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Habt ihr Kindersitze zum Leihen?");
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.locator("input[type=email]").fill("jo.kunde.example");
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Da fehlt noch etwas.");
  await expect(page).toHaveURL(/\/ask$/);
  await page.locator("input[type=email]").fill("jo@gmail");
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Ist jo@gmail.com gemeint?");
  await page.getByRole("button", { name: "Ja, gmail.com" }).click();
  await expect(page).toHaveURL(/\/ask\/.{20,}/);
  // Noticed only now: as long as nothing left, it is put right in the same place.
  await page.getByRole("button", { name: "Adresse ändern" }).click();
  await page.getByRole("textbox", { name: "Mailadresse oder Telefonnummer" }).fill("jo@kunde.example");
  await page.getByRole("button", { name: "Ändern", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Danke, die Antwort geht an" })).toContainText("@kunde.example");
});

/** A grey picture, as a phone's camera would hand it over. */
const photo = (name: string) => {
  const crc = (b: Buffer) => ~b.reduce((c, x) => { c ^= x; for (let i = 0; i < 8; i++) c = (c >>> 1) ^ (c & 1 ? 0xedb88320 : 0); return c; }, ~0) >>> 0;
  const part = (kind: string, data: Buffer) => { const b = Buffer.concat([Buffer.from(kind), data]), n = Buffer.alloc(4), c = Buffer.alloc(4); n.writeUInt32BE(data.length); c.writeUInt32BE(crc(b)); return Buffer.concat([n, b, c]); };
  const head = Buffer.from([0, 0, 0, 64, 0, 0, 0, 64, 8, 0, 0, 0, 0]);
  return { name, mimeType: "image/png", buffer: Buffer.concat([Buffer.from("\x89PNG\r\n\x1a\n", "latin1"), part("IHDR", head), part("IDAT", deflateSync(Buffer.alloc(65 * 64, 120))), part("IEND", Buffer.alloc(0))]) };
};
/** What somebody of the shop does meanwhile. */
const staff = async (page: Page, op: string, data: object) => expect((await page.request.post("/api/" + op, { data })).ok()).toBeTruthy();
const number = async (page: Page) => Number(/Anfrage (\d+)/.exec(await page.locator("p.foot").innerText())![1]);

const ask = async (page: Page, text: string, email: string) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill(text);
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.locator("input[type=email]").fill(email);
};

test("C5 the connection breaks: the question leaves once it is back, and only once", async ({ page, context }) => {
  await ask(page, "Verleiht ihr Anhänger für Hunde?", "ole@kunde.example");
  await context.setOffline(true);
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByText("geht die Nachricht von selbst raus").first()).toBeVisible();
  await page.locator("input[type=file]").first().setInputFiles(photo("Hund.png")); // put there only now, it goes along
  await expect(page.getByText("Wartet auf das Internet.", { exact: true }).first()).toBeVisible();
  await context.setOffline(false);
  await expect(page).toHaveURL(/\/ask\/.{20,}/, { timeout: 3000 });
  await expect(page.locator("li.mine")).toHaveCount(1);
  await expect(page.getByAltText("Hund.png")).toBeVisible();
  // The answer to what they add gets lost on its way: it came in all the same, and stands there once.
  let cut = true;
  await page.route("**/ask/api/at/*", async (route) => {
    if (cut && route.request().method() === "POST") {
      cut = false;
      await route.fetch();
      return route.abort();
    }
    return route.continue();
  });
  const field = page.getByRole("textbox", { name: "Noch etwas dazu schreiben" });
  await field.fill("Er wiegt 30 Kilo.");
  await page.getByRole("button", { name: "Senden" }).click();
  await expect(field).toHaveValue("");
  await expect(page.getByText("Er wiegt 30 Kilo.")).toHaveCount(1);
  // Going on is no different: words and photo wait for each other.
  await context.setOffline(true);
  await page.locator("input[type=file]").first().setInputFiles(photo("Leine.png"));
  await field.fill("Mit dieser Leine.");
  await page.getByRole("button", { name: "Senden" }).click();
  await expect(page.getByText("Leine.png ist noch nicht dabei.").first()).toBeVisible();
  await context.setOffline(false);
  await expect(page.locator("li.mine", { hasText: "Mit dieser Leine." }).getByAltText("Leine.png")).toBeVisible();
});

test("C6 what one types while asking for a person goes along, and a photo that cannot go is said", async ({ page }) => {
  await ask(page, "Wo kann ich bei euch parken?", "tim@kunde.example"); // a day may be a holiday, and then it asks a person
  await page.locator("input[type=file]").first().setInputFiles({ name: "Film.mp4", mimeType: "video/mp4", buffer: Buffer.alloc(11 << 20) });
  await expect(page.getByText(/Zu groß: 11 MB, bis 10 MB gehen/).first()).toBeVisible();
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByText("Film.mp4 ist noch nicht dabei.").first()).toBeVisible();
  await page.getByRole("button", { name: "Erst einmal ohne senden" }).click();
  const person = page.getByRole("button", { name: "Lieber ein Mensch" });
  await expect(person).toBeVisible({ timeout: 15_000 });
  await page.getByRole("textbox", { name: "Noch etwas dazu schreiben" }).fill("Die Schaltung rattert auch.");
  await person.click();
  await expect(page.getByRole("heading", { name: "Das beantwortet ein Mensch." })).toBeFocused();
  await expect(page.locator("li.mine").last()).toContainText("Die Schaltung rattert auch.");

  // Something else to ask: the way back leads to the question before, not out of the page.
  await page.getByRole("button", { name: "Etwas anderes fragen" }).click();
  await expect(page.getByRole("heading", { name: /helfen/ })).toBeVisible();
  await page.goBack();
  await expect(page.locator("li.mine").last()).toContainText("Die Schaltung rattert auch.");
});

test("C7 in the corner of the website, the phone's back button closes it and stays on the website", async ({ page, baseURL }) => {
  await page.route("**/laden/*", (route) => route.fulfill({ contentType: "text/html; charset=utf-8", body: `<html lang="de"><meta name="viewport" content="width=device-width"><title>Laden</title><body><h1>Räder</h1><script src="${baseURL}/ask.js"></script></body></html>` }));
  await page.goto("/laden/raeder");
  const button = page.getByRole("button", { name: "Fragen?" });
  for (const close of [() => page.goBack(), () => page.frameLocator("iframe").getByRole("button", { name: "Schließen" }).click()]) {
    await button.click();
    await expect(page.frameLocator("iframe").getByRole("heading").first()).toBeVisible();
    await expect(button).toBeHidden();
    await close();
    await expect(button).toBeVisible();
    await expect(page).toHaveURL(/\/laden\/raeder$/);
  }
});

test("C9 a person who writes is no machine, and what they wrote stands where one looks", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await ask(page, "Ich möchte mit einem Menschen sprechen: Mein Rad steht seit Dienstag bei euch, und ich brauche es am Montag für den Weg zur Arbeit.", "ole.w@kunde.example");
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Das beantwortet ein Mensch." })).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/Meist kommt sie (bis|in der)/).first()).toBeVisible();
  // What they add does not take it away from the person again.
  await page.getByRole("textbox", { name: "Noch etwas dazu schreiben" }).fill("Es ist das blaue.");
  await page.getByRole("button", { name: "Senden" }).click();
  await expect(page.locator("li.mine")).toHaveCount(2);
  const said: string[] = [];
  await page.exposeFunction("says", (x: string) => said.push(x));
  await page.evaluate(() => new MutationObserver(() => (window as unknown as { says: (x: string) => void }).says(document.title)).observe(document.querySelector("title")!, { childList: true }));
  await staff(page, "sendAnswer", { request: await number(page), text: "Hallo Ole,\n\n" + "dein Rad ist fertig, die Kette läuft wieder ruhig. ".repeat(14) + "\n\nViele Grüße\nJana" });
  await expect(page.getByRole("heading", { name: "Jana hat geschrieben." })).toBeAttached({ timeout: 35_000 });
  expect(said).toEqual(["Jana hat geschrieben – Radwerk Lindner"]);
  await expect(page.getByRole("button", { name: /geholfen/ })).toHaveCount(0);
  const top = (p: Page) => p.locator("ol > li").last().evaluate((x) => x.getBoundingClientRect().top);
  await expect.poll(() => top(page)).toBeLessThan(100);
  expect(await top(page)).toBeGreaterThanOrEqual(0);
  // The next day, by the link in the mail.
  await page.reload();
  await expect.poll(() => top(page)).toBeLessThan(100);
  expect(await top(page)).toBeGreaterThanOrEqual(0);
});

test("C10 a person from the start, by phone if they like", async ({ page }) => {
  await page.goto("/ask");
  await expect(page.getByRole("link", { name: "030 23125 014" })).toHaveAttribute("href", "tel:03023125014");
  await page.getByRole("button", { name: "Weiter" }).click(); // nothing there yet: that is said, not greyed out
  await expect(page.getByRole("alert")).toContainText("Worum geht es? Ein Satz genügt.");
  await page.getByRole("textbox").first().fill("Mein Rad quietscht beim Bremsen.");
  await page.getByRole("button", { name: "Lieber ein Mensch" }).click();
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.getByLabel("E-Mail oder Telefonnummer").fill("0341 555 123");
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Ein Mensch ruft an." })).toBeVisible();
  await expect(page.getByRole("main").getByText(/^Wir rufen unter 0341\s555\s123 an/)).toBeVisible(); // as they typed it, so they see whether it is right
  await page.reload();
  await expect(page.getByRole("main").getByText(/^Wir rufen unter …\s123 an/)).toBeVisible();
});

test("C11 what one typed is still there, and so is the last question", async ({ page }) => {
  await ask(page, "Repariert ihr auch Kinderwagen?", "ida@kunde.example");
  await page.locator("input[type=file]").first().setInputFiles(photo("Wagen.png"));
  await expect(page.getByText("Wagen.png ist dabei.")).toBeAttached();
  await page.reload();
  await expect(page.locator("input[type=email]")).toHaveValue("ida@kunde.example");
  await expect(page.getByText("Wagen.png").first()).toBeVisible();
  // The phone's back button leads to the question, not out of the page.
  await page.goBack();
  await expect(page.locator("input[type=email]")).toHaveCount(0);
  await expect(page.getByRole("textbox").first()).toHaveValue("Repariert ihr auch Kinderwagen?");
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(page.getByAltText("Wagen.png")).toBeVisible();
  // Days later, on the same phone.
  await page.goto("/ask");
  await expect(page.getByRole("textbox").first()).toHaveValue("");
  await page.getByRole("button", { name: /Zur letzten Frage/ }).click();
  await expect(page.locator("li.mine")).toContainText("Repariert ihr auch Kinderwagen?");
  // Or not, if they do not want that kept.
  await page.getByText("Was mit den Angaben hier geschieht").click();
  await page.getByRole("button", { name: "Die Links hier vergessen" }).click();
  await page.goto("/ask");
  await expect(page.getByRole("heading", { name: /helfen/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /Zur letzten Frage/ })).toHaveCount(0);
  expect(await page.context().cookies()).toEqual([]);
});

test("C12 the button on the website says when the answer is there", async ({ page, baseURL }) => {
  await page.route("**/laden/*", (route) => route.fulfill({ contentType: "text/html; charset=utf-8", body: `<html lang="de"><meta name="viewport" content="width=device-width"><title>Laden</title><body><h1>Räder</h1><script src="${baseURL}/ask.js"></script></body></html>` }));
  await page.goto("/laden/raeder");
  await page.getByRole("button", { name: "Fragen?" }).click();
  const corner = page.frameLocator("iframe");
  await corner.getByRole("textbox").first().fill("Ich möchte mit einem Menschen sprechen, es geht um mein Rad.");
  await corner.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await corner.locator("input[type=email]").fill("eva@kunde.example");
  await page.goBack(); // one step back in there, and the corner stays
  await expect(corner.locator("input[type=email]")).toHaveCount(0);
  await corner.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await corner.getByRole("button", { name: "Abschicken", exact: true }).click();
  await expect(corner.locator("li.mine")).toBeVisible();
  const request = Number(/Anfrage (\d+)/.exec(await corner.locator("p.foot").innerText())![1]);
  await page.goBack();
  await expect(page.getByRole("button", { name: "Fragen?" })).toBeVisible();
  await staff(page, "sendAnswer", { request, text: "Hallo Eva,\n\ndein Rad ist fertig." });
  await expect.poll(async () => JSON.stringify(await (await page.request.post("/api/getRequest", { data: { request } })).json()), { timeout: 30_000 }).not.toContain('"leaving"');
  await page.goto("/laden/helme");
  await page.getByRole("button", { name: "Antwort da" }).click();
  await expect(corner.getByRole("heading", { name: "Jana hat geschrieben." })).toBeVisible();
  await corner.getByRole("button", { name: "Schließen" }).click();
  await expect(page.getByRole("button", { name: "Fragen?" })).toBeVisible();
  // Read, the website is as quiet as before.
  await page.goto("/laden/raeder");
  await expect(page.getByRole("button", { name: "Fragen?" })).toBeVisible();
  await expect(page.locator("iframe")).toHaveCount(0);
});

test.describe("in English", () => {
  test.use({ locale: "en-US" });
  test("C13 the page speaks their language, also where the shop wrote it in its own", async ({ page }) => {
    await page.setViewportSize({ width: 195, height: 420 }); // a phone at twice the size
    await page.goto("/ask");
    await page.getByRole("button", { name: "Shipping" }).click();
    await expect(page.locator("p[lang=en]", { hasText: "Shipping costs" })).toBeVisible();
    await expect(page.getByText(/we are taking stock/).first()).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(195);
    expect(await page.locator("main *").evaluateAll((l) => l.filter((x) => x.getBoundingClientRect().right > 196).length)).toBe(0);
  });
});
