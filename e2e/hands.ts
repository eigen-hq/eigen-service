import { byKeys } from "@cell/ui/a11y";
import { expect, test as base, type Browser, type BrowserContext, type Locator, type Page } from "@playwright/test";
/** A day from today on, by the calendar here: 2026-12-28. */
export const day = (n = 0) => new Date(Date.now() + n * 864e5).toLocaleDateString("sv", { timeZone: "Europe/Berlin" });
/** The same as people say it: 28. Dezember. */
export const spoken = (n: number) => new Date(`${day(n)}T12:00:00Z`).toLocaleDateString("de-DE", { day: "numeric", month: "long", timeZone: "UTC" });
/** The field that a press has just opened has the keyboard: only then one types. */
export const field = (page: Page) => expect(page.locator("input:focus, textarea:focus")).toBeVisible();
export const types = async (page: Page, text: string) => (await field(page), await page.keyboard.type(text));
export { expect, type Browser, type BrowserContext, type Locator, type Page };
export const test = base.extend<{ hands: void }>({ hands: [async ({ browser }, use) => { if (process.env.KEYS) await byKeys(browser); await use(); }, { auto: true }] });
