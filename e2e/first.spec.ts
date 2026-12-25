import { expect, test } from "@playwright/test";

// The first day: nothing is connected, and the page says the one thing to do.
test("F1 the first day asks where customers write", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Ich kümmere mich um eure Kunden.");
  await expect(page.getByRole("heading", { name: "Wohin schreiben euch Kunden?" })).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Adresse der Website" })).toBeVisible();
});

test("F2 a fact told on the first day is a topic it answers from", async ({ page }) => {
  await page.goto("/topics");
  await page.getByRole("button", { name: /Neues Thema|Thema anlegen|Neu/ }).first().click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("textbox").first().fill("Parken");
  await sheet.getByRole("textbox").last().fill("Parken kann man im Hof.");
  await sheet.getByRole("button", { name: /Anlegen|Merken/ }).click();
  await expect(page.getByRole("textbox", { name: "Das sage ich Kunden" })).toHaveValue("Parken kann man im Hof.");
});
