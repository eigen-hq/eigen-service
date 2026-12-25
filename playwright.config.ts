import { defineConfig, devices } from "@playwright/test";

// The built program with its example shop, one each for the team, its customers and how it looks, and an empty
// one for the first day. PORT0 moves all four.
const port = Number(process.env.PORT0 ?? 8190);
export default defineConfig({
  testDir: "e2e",
  // Each story has a customer of its own, so they can run side by side against one shop.
  fullyParallel: true,
  workers: 3,
  reporter: "list",
  timeout: 40_000,
  // CHROMIUM names a browser that is there already, instead of Playwright's own.
  use: { launchOptions: { executablePath: process.env.CHROMIUM || undefined }, baseURL: `http://localhost:${port}`, locale: "de-DE", timezoneId: "Europe/Berlin", viewport: { width: 1440, height: 900 }, contextOptions: { reducedMotion: "reduce" } },
  projects: [
    { name: "team", testMatch: "team.spec.ts" },
    { name: "customers", testMatch: "customers.spec.ts", use: { ...devices["Pixel 7"], locale: "de-DE", baseURL: `http://localhost:${port + 1}` } },
    { name: "first", testMatch: "first.spec.ts", use: { baseURL: `http://localhost:${port + 2}` } },
    { name: "kunde", testMatch: "kunde.spec.ts", use: { ...devices["Pixel 7"], locale: "de-DE", baseURL: `http://localhost:${port + 6}` } },
    { name: "look", testMatch: "look.spec.ts", use: { baseURL: `http://localhost:${port + 3}` } },
  ],
  webServer: [[0, ""], [1, ""], [2, "-empty"], [3, ""], [6, ""]].map(([i, flag]) => ({ command: `go run . demo ${flag} -port ${port + Number(i)}`, url: `http://localhost:${port + Number(i)}/ask`, reuseExistingServer: false, timeout: 120_000 })),
});
