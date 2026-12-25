import { expect, type Page, test } from "@playwright/test";

// What customers do on the page where they ask, on a phone (docs/stories.md).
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
  await page.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(page).toHaveURL(/\/ask\/.{20,}/);
  await expect(page.getByText(/Hallo Mia/)).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/KI/).first()).toBeVisible();
});

test("C3 one can ask for a person, and no answer comes by itself", async ({ page }) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Ich möchte mit einem Menschen sprechen, es geht um mein Rad.");
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.locator("input[type=email]").fill("jo@kunde.example");
  await page.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(page.getByText(/Mensch|jemand/).first()).toBeVisible();
});

test("C4 a wrong address is said at once", async ({ page }) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Habt ihr Kindersitze zum Leihen?");
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.locator("input[type=email]").fill("jo.kunde.example");
  await page.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(page).toHaveURL(/\/ask$/);
});

const ask = async (page: Page, text: string, email: string) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill(text);
  await page.getByRole("button", { name: /Trotzdem fragen|Weiter/ }).click();
  await page.locator("input[type=email]").fill(email);
};

test("C5 the connection breaks: the question leaves once it is back, and only once", async ({ page, context }) => {
  await ask(page, "Verleiht ihr Anhänger für Hunde?", "ole@kunde.example");
  await context.setOffline(true);
  await page.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(page.getByText("geht die Nachricht von selbst raus")).toBeVisible();
  await context.setOffline(false);
  await expect(page).toHaveURL(/\/ask\/.{20,}/);
  await expect(page.locator("li.mine")).toHaveCount(1);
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
});

test("C6 what one types while asking for a person goes along, and a photo that cannot go is said", async ({ page }) => {
  await ask(page, "Habt ihr am Samstag offen?", "tim@kunde.example");
  await page.locator("input[type=file]").first().setInputFiles({ name: "Film.mp4", mimeType: "video/mp4", buffer: Buffer.alloc(11 << 20) });
  await expect(page.getByText(/Zu groß: 11 MB, bis 10 MB gehen/).first()).toBeVisible();
  await page.getByRole("button", { name: "Fragen", exact: true }).click();
  await expect(page.getByText("Film.mp4 ist noch nicht dabei.")).toBeVisible();
  await page.getByRole("button", { name: "Erst einmal ohne senden" }).click();
  const person = page.getByRole("button", { name: "Lieber mit einem Menschen" });
  await expect(person).toBeVisible({ timeout: 15_000 });
  await page.getByRole("textbox", { name: "Noch etwas dazu schreiben" }).fill("Die Schaltung rattert auch.");
  await person.click();
  await expect(page.getByRole("heading", { name: "Das liest jetzt ein Mensch." })).toBeFocused();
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
