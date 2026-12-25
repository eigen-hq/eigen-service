import { byKeys } from "@cell/ui/a11y";
import { expect, test as base, type Browser, type BrowserContext, type Locator, type Page } from "@playwright/test";
export { expect, type Browser, type BrowserContext, type Locator, type Page };
export const test = base.extend<{ hands: void }>({ hands: [async ({ browser }, use) => { if (process.env.KEYS) await byKeys(browser); await use(); }, { auto: true }] });
