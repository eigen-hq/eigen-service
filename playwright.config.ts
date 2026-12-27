import { defineConfig, devices } from "@playwright/test";

// The built program with its example shop, one each for the team, its customers, how it looks and somebody's own
// assistant, an empty one for the first day, and one that asks about the holidays to come. All others
// keep to one world the whole year (HOLIDAYS=usual). PORT0 moves them all.
const port = Number(process.env.PORT0 ?? 8190);
const shops: [port: number, projects: string[], flag?: string, env?: Record<string, string>][] = [
  [0, ["team"]], [1, ["customers"]], [2, ["first"], "-empty"], [3, ["look"]], [4, ["zeit"], "", { HOLIDAYS: "ask" }], [5, ["anruf"]], [6, ["kunde"]], [7, ["assist"]], [8, ["leitung"]], [9, ["leitung"], "-empty"],
];
// Only the shops of the projects asked for are opened (--project team).
const picked = process.argv.flatMap((a, i, l) => (a === "--project" ? [l[i + 1]!] : a.startsWith("--project=") ? [a.slice(10)] : []));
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
    { name: "zeit", testMatch: "zeit.spec.ts", use: { baseURL: `http://localhost:${port + 4}` } },
    { name: "anruf", testMatch: "anruf.spec.ts", use: { baseURL: `http://localhost:${port + 5}` } },
    { name: "assist", testMatch: "assist.spec.ts", use: { baseURL: `http://localhost:${port + 7}` } },
    { name: "leitung", testMatch: "leitung.spec.ts", use: { baseURL: `http://localhost:${port + 8}` } },
  ],
  // `npm run e2e` builds the program first, and its PDF reader as the image does: the first paper would wait five seconds for it.
  webServer: shops.filter(([, of]) => !picked.length || of.some((p) => picked.includes(p))).map(([i, , flag = "", env = { HOLIDAYS: "usual" }]) => ({ command: `./eigen-service demo ${flag} -port ${port + i}`, url: `http://localhost:${port + i}/ask`, env, reuseExistingServer: false, timeout: 120_000 })),
});
