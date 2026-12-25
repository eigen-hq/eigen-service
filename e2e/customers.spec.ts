import { expect, test } from "@playwright/test";

// What customers do on the page where they ask, on a phone (docs/stories.md).
test("C1 the answer stands there before one has asked", async ({ page }) => {
  await page.goto("/ask");
  await page.getByRole("textbox").first().fill("Was kostet der Versand nach Österreich?");
  await expect(page.getByText("9,90 €").first()).toBeVisible();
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
