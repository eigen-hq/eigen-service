// Every page as people meet it: at a desk and on a phone, in both tones, by
// keyboard, with a screen reader, with larger letters (WCAG 2.2 AA).
import { audit } from "@cell/ui/a11y";
import { expect, type Page, test } from "@playwright/test";

const find = async (page: Page, text: string) => (await (await page.request.post("/api/findRequests", { data: { text } })).json()).requests[0];
const pages: Record<string, string | ((page: Page) => Promise<string>)> = {
  Today: "/",
  Requests: "/requests",
  "a request with its answer": async (page) => `/requests/${(await find(page, "Paul Hartmann")).id}`,
  "a request in another language": async (page) => `/requests/${(await find(page, "Emily Carter")).id}`,
  Topics: "/topics",
  "a topic": "/topics/1",
  Settings: "/settings",
  "what was done": "/settings/log",
  look: "/settings/look",
  "a step from elsewhere": "/proposals/9",
  "the customers' page": "/ask",
};

for (const phone of [false, true])
  test.describe(phone ? "phone" : "desk", () => {
    test.use(phone ? { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true } : {});
    for (const [name, at] of Object.entries(pages))
      test(`${name} holds together`, async ({ page }) => {
        const wrong: string[] = [];
        page.on("pageerror", (e) => wrong.push(e.message));
        page.on("response", (r) => r.status() >= 400 && wrong.push(`${r.status()} ${r.url()}`));
        const path = typeof at === "string" ? at : await at(page);
        expect([...(await audit(page, { name, path }, { phone, lang: "de" })), ...wrong]).toEqual([]);
      });
  });

test("handing over a file holds together", async ({ page }) => {
  expect(await audit(page, { name: "From a file", path: "/topics" }, { scope: "[role=dialog]", lang: "de", open: (p: Page) => p.getByRole("button", { name: "Aus einer Datei" }).click() })).toEqual([]);
});

test("writing to someone who did not ask holds together", async ({ page }) => {
  const open = async (p: Page) => {
    await p.getByRole("button", { name: "Nachricht schreiben" }).click();
    await p.getByRole("textbox", { name: "Name oder Mailadresse" }).fill("ha");
    await p.getByRole("button", { name: /Paul Hartmann/ }).waitFor();
  };
  expect(await audit(page, { name: "Write first", path: "/requests" }, { scope: "[role=dialog]", lang: "de", open })).toEqual([]);
});

test("what the keys do holds together, and so does a topic that asks for a yes", async ({ page }) => {
  expect(await audit(page, { name: "Keys", path: "/requests" }, { scope: "[role=dialog]", lang: "de", open: (p: Page) => p.keyboard.press("?") })).toEqual([]);
  expect(await audit(page, { name: "May I", path: "/topics/3" }, { lang: "de" })).toEqual([]);
});

test("what opens over a page holds together", async ({ page }) => {
  expect(await audit(page, { name: "New topic", path: "/topics" }, { scope: "[role=dialog]", lang: "de", open: (p: Page) => p.getByRole("button", { name: "Neues Thema" }).click() })).toEqual([]);
});
