import { expect, test } from "./hands.ts";

// One after the other: each is a step of the same first day.
test.describe.configure({ mode: "default" });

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
  await sheet.getByRole("textbox", { name: "Was darf ich Kunden sagen?" }).fill("Parken kann man im Hof.");
  await expect(sheet.getByRole("textbox", { name: "Wonach fragen Kunden?" })).toHaveValue("Parken");
  await sheet.getByRole("button", { name: /Anlegen|Merken/ }).click();
  await expect(page.getByRole("textbox", { name: "Das sage ich Kunden" })).toHaveValue("Parken kann man im Hof.");
});

test("F3 once customers write, it says what it needs, and is quiet when put off", async ({ page }) => {
  await page.request.post("/api/changeHouse", { data: { page: true, name: "Blumen Ida" } });
  await page.request.post("/ask/api/new", { data: { text: "Baut ihr auch Lastenräder?", email: "ida@kunde.example", sure: true } });
  await page.goto("/");
  // Mails first: that is where customers write already.
  const mails = page.locator("section", { hasText: "Eure Mails kenne ich noch nicht." });
  await mails.getByRole("button", { name: "Euer Postfach verbinden" }).click();
  await expect(mails).toContainText("Eure Mails bleiben, wo sie sind, auch in Outlook");
  await mails.getByRole("textbox", { name: "Adresse" }).fill("petra@gmx.dee");
  await mails.getByLabel("Passwort").fill("geheim");
  await mails.getByRole("button", { name: "Verbinden", exact: true }).click();
  // A slip of the finger is asked about, before a stranger's server gets the password, and before anyone reads "IMAP".
  await expect(mails.getByRole("alert")).toContainText("Meinst du petra@gmx.de?");
  await expect(mails.getByRole("button", { name: "Ja, gmx.de" })).toBeVisible();
  await expect(mails.getByText("IMAP")).toBeHidden();
  await mails.getByRole("button", { name: "Jetzt nicht" }).click();

  const next = page.locator("section", { hasText: "Nenn mir eure Website" });
  await expect(next.getByRole("textbox", { name: "Adresse der Website" })).toBeVisible();
  await next.getByRole("button", { name: "Jetzt nicht" }).click();
  await expect(next).toBeHidden();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("wartet");
  await expect(next).toBeHidden();
});
