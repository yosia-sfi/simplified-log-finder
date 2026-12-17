// E2E for the RQ-05 path (manual search, Wave 2) against a backend mocked from the pact.
// RQ-05: "log perubahan ganti rek sumber di jam 16:04:44 cif <CIF>". The tests only use what a person sees.
// The browser runs in New York time (playwright.mocked.config.ts): all times on screen must be WIB.
import { expect, test, type Page, type Route } from "@playwright/test";
import { reply, signedInBackend } from "./support/pactStub";

const CIF = "0000000001";
type Body = { environment: string; confirmed: boolean; filter_set: { time: Record<string, string>; identifiers: { type: string; value: string }[] } };

/** Answers every search call with the given pact interactions in order and records what the page sent. */
async function mockSearches(page: Page, ...descriptions: string[]) {
  const sent: Body[] = [];
  await page.route("**/api/v1/projects/bcas/searches", (route: Route) => {
    sent.push(route.request().postDataJSON());
    return reply(route, descriptions[Math.min(sent.length, descriptions.length) - 1]);
  });
  return sent;
}

async function openSearch(page: Page) {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Search logs" })).toBeVisible();
}

async function enterCif(page: Page, value = CIF) {
  await page.locator("#i-type").fill("cif");
  await page.locator("#i-value").fill(value);
  await page.getByRole("button", { name: "Add identifier" }).click();
}

const search = (page: Page) => page.getByRole("button", { name: "Search", exact: true }).click();

test("RQ-05: an exact time and a CIF give lines, with the window shown in WIB", async ({ page }) => {
  await signedInBackend(page);
  const sent = await mockSearches(page, "a confirmed search that finds lines");
  await openSearch(page);

  await page.locator("#t-time").fill("16:04:44");
  await enterCif(page);
  await page.locator("#f-feature").fill("ganti rek sumber");

  // The filters appear as chips that carry the date and "WIB" (Req 6.3, 8.3, 9.2).
  const chips = page.getByRole("list", { name: "Filters" });
  await expect(chips).toContainText("Environment: UAT");
  await expect(chips).toContainText(/Time: \d{2} \w{3} \d{4} 16:04:44 WIB \(exact\)/);
  await expect(chips).toContainText(`CIF: ${CIF}`);
  await expect(chips).toContainText("Feature: ganti rek sumber");

  await search(page);
  const results = page.getByRole("region", { name: "Results" });
  await expect(results.getByTestId("summary")).toContainText("3 lines");
  await expect(results.getByTestId("summary")).toContainText("20 Nov 2026 14:55:33 to 15:05:33 WIB");
  await expect(results.getByTestId("summary")).toContainText("UAT");
  await expect(results.getByTestId("summary")).toContainText("Sources searched: loki");
  await expect(results.getByRole("listitem")).toHaveCount(3);
  await expect(results.getByText("Nothing found")).toHaveCount(0);

  // The page sent WIB times with the +07:00 offset, for the selected Environment, with the CIF as a value.
  expect(sent).toHaveLength(1);
  expect(sent[0].environment).toBe("uat");
  expect(sent[0].confirmed).toBe(true);
  expect(sent[0].filter_set.time.kind).toBe("exact");
  expect(sent[0].filter_set.time.at).toMatch(/^\d{4}-\d{2}-\d{2}T16:04:44\+07:00$/);
  expect(sent[0].filter_set.identifiers).toEqual([{ type: "cif", value: CIF }]);

  // The chips stay with the results so the search can be adjusted and run again (Req 6.6).
  await expect(chips).toContainText(`CIF: ${CIF}`);
});

test("several values of one identifier type can be added, edited and removed as chips", async ({ page }) => {
  await signedInBackend(page);
  const sent = await mockSearches(page, "a confirmed search that finds lines");
  await openSearch(page);

  await page.locator("#t-time").fill("15:11");
  await enterCif(page, "0000000001");
  await enterCif(page, "0000000002");
  await enterCif(page, "0000000003");
  const chips = page.getByRole("list", { name: "Filters" });
  await expect(chips.getByRole("listitem")).toHaveCount(5); // Environment, time, three CIFs

  await page.getByRole("button", { name: "Remove CIF: 0000000002" }).click();
  await page.getByRole("button", { name: "Edit CIF: 0000000003" }).click();
  await expect(page.locator("#i-value")).toHaveValue("0000000003");
  await page.locator("#i-value").fill("0000000004");
  await page.getByRole("button", { name: "Add identifier" }).click();

  await search(page);
  await expect(page.getByRole("region", { name: "Results" })).toBeVisible();
  expect(sent[0].filter_set.identifiers.map((i) => i.value)).toEqual(["0000000001", "0000000004"]);
});

test("a vague time runs no query until the user confirms the window (Req 9)", async ({ page }) => {
  await signedInBackend(page);
  const sent = await mockSearches(page, "an unconfirmed search with a vague time", "a search with a confirmed window");
  await openSearch(page);

  await page.locator("#t-kind").selectOption("vague");
  await page.locator("#t-time").fill("15:00");
  await enterCif(page);
  await search(page);

  const confirm = page.getByRole("region", { name: "Confirm the time window" });
  await expect(confirm).toContainText("Nothing was searched yet");
  await expect(confirm).toContainText("20 Nov 2026 14:55:33 to 15:05:33 WIB");
  await expect(page.getByRole("region", { name: "Results" })).toHaveCount(0);
  expect(sent).toHaveLength(1);
  expect(sent[0].confirmed).toBe(false);

  // The user can edit the proposed window before confirming.
  await page.locator("#c-from-time").fill("14:50:00");
  await confirm.getByRole("button", { name: "Confirm and search" }).click();
  await expect(page.getByRole("region", { name: "Results" }).getByTestId("summary")).toContainText("3 lines");
  expect(sent).toHaveLength(2);
  expect(sent[1].confirmed).toBe(true);
  expect(sent[1].filter_set.time.from).toBe("2026-11-20T14:50:00+07:00");
  expect(sent[1].filter_set.time.to).toBe("2026-11-20T15:05:33+07:00");
  await expect(confirm).toHaveCount(0);
});

test("cancelling the confirmation runs nothing", async ({ page }) => {
  await signedInBackend(page);
  const sent = await mockSearches(page, "an unconfirmed search with a vague time");
  await openSearch(page);
  await page.locator("#t-kind").selectOption("vague");
  await page.locator("#t-time").fill("15:00");
  await enterCif(page);
  await search(page);
  await page.getByRole("region", { name: "Confirm the time window" }).getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("region", { name: "Confirm the time window" })).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(sent).toHaveLength(1);
});

test("nothing found is stated as such and the window can be widened (Req 14)", async ({ page }) => {
  await signedInBackend(page);
  const sent = await mockSearches(page, "a confirmed search that finds nothing", "a confirmed search that finds lines");
  await openSearch(page);
  await page.locator("#t-time").fill("09:58:00");
  await enterCif(page);
  await search(page);

  const results = page.getByRole("region", { name: "Results" });
  await expect(results).toContainText("Nothing found.");
  await expect(results).toContainText("14:55:33 to 15:05:33 WIB");
  await expect(results.getByRole("listitem")).toHaveCount(0);
  await expect(results).not.toContainText("Partial result");

  await results.getByRole("button", { name: "Widen the window" }).click();
  await expect(results.getByTestId("summary")).toContainText("3 lines");
  // The window grew to twice its length around the middle, and it shows in the filters as a range.
  expect(sent[1].filter_set.time.from).toBe("2026-11-20T14:50:33+07:00");
  expect(sent[1].filter_set.time.to).toBe("2026-11-20T15:10:33+07:00");
  await expect(page.getByRole("list", { name: "Filters" })).toContainText("14:50:33 to 15:10:33 WIB");
});

test("a failed source is named and is not reported as nothing found", async ({ page }) => {
  await signedInBackend(page);
  await mockSearches(page, "a confirmed search where the source times out");
  await openSearch(page);
  await page.locator("#t-time").fill("16:04:44");
  await enterCif(page);
  await search(page);
  const results = page.getByRole("region", { name: "Results" });
  await expect(results).toContainText("Partial result.");
  await expect(results).toContainText("loki failed: Loki did not answer in time.");
  await expect(results).not.toContainText("Nothing found");
});

test("more lines than the cap are announced", async ({ page }) => {
  await signedInBackend(page);
  await mockSearches(page, "a confirmed search that matches more lines than the cap");
  await openSearch(page);
  await page.locator("#t-time").fill("16:04:44");
  await enterCif(page);
  await search(page);
  await expect(page.getByRole("region", { name: "Results" })).toContainText("More lines match than are shown");
});

test("refused searches say what to change", async ({ page }) => {
  await signedInBackend(page);
  await mockSearches(page, "a search with a window beyond Max_Range", "a search with an identifier and no time", "a search with no identifier and no time", "a search while two searches already run");
  await openSearch(page);

  await page.locator("#t-time").fill("16:04:44");
  await enterCif(page);
  await search(page);
  await expect(page.getByRole("alert")).toContainText("longer than the maximum of 24 hours");

  await search(page);
  await expect(page.getByRole("alert")).toContainText("Add a time");

  await search(page);
  await expect(page.getByRole("alert")).toContainText("Add an identifier");

  await search(page);
  await expect(page.getByRole("alert")).toContainText("busy");
  await expect(page.getByRole("region", { name: "Results" })).toHaveCount(0);
});

test("a rejected value is refused before any search and names the expected format (Req 6.5)", async ({ page }) => {
  await signedInBackend(page);
  await page.route("**/api/v1/projects/bcas/filters/validate", (route) => reply(route, "a request to validate a CIF with the wrong format"));
  const sent = await mockSearches(page, "a confirmed search that finds lines");
  await openSearch(page);
  await page.locator("#t-time").fill("16:04:44");
  await enterCif(page, "abc");
  await search(page);
  await expect(page.getByRole("alert")).toContainText("Expected format: 10 digits");
  expect(sent).toHaveLength(0);
});

test("the Identifier_Mapping screen is for the business-configuration role only", async ({ page }) => {
  await signedInBackend(page);
  await page.route("**/api/v1/admin/projects/bcas/identifiers", (route) => reply(route, "a request for the identifier mappings of Project bcas"));
  await openSearch(page);
  // A plain account has no link (the session carries no identifier permission).
  await expect(page.getByRole("link", { name: "Identifiers" })).toHaveCount(0);

  // The role holder sees the link and the table, and can save a change.
  const admin = await page.context().newPage();
  await signedInBackend(admin, (s) => ({ ...s, admin: { ...s.admin, identifiers: true } }));
  await admin.route("**/api/v1/admin/projects/bcas/identifiers", (route) => reply(route, "a request for the identifier mappings of Project bcas"));
  let patched: unknown;
  await admin.route("**/api/v1/admin/projects/bcas/identifiers/*", (route) => {
    patched = route.request().postDataJSON();
    return reply(route, "a request to change an identifier mapping");
  });
  await admin.goto("/");
  await admin.getByRole("link", { name: "Identifiers" }).click();
  await expect(admin.getByRole("heading", { name: "Identifier types" })).toBeVisible();
  await expect(admin.getByRole("cell", { name: "cif", exact: true })).toBeVisible();
  await expect(admin.getByRole("button", { name: "Save" })).toBeDisabled();
  await admin.getByLabel("Label of cif", { exact: true }).fill("Customer number");
  await admin.getByRole("button", { name: "Save" }).click();
  await expect.poll(() => patched).toEqual({ label: "Customer number" });
});
