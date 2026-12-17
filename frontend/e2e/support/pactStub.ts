// Serves the backend's answers from the pact the frontend's own contract tests wrote, so the browser
// tests use exactly the responses the contract pins (RQ-05 E2E "against a Pact-mocked backend").
// Run `npm run test:pact` first: it writes pacts/finder-frontend-finder-backend.json.
import fs from "node:fs";
import path from "node:path";
import type { Page, Route } from "@playwright/test";

type Interaction = { description: string; response: { status: number; body?: unknown } };

const file = path.join(process.cwd(), "pacts", "finder-frontend-finder-backend.json");
let cache: Interaction[] | undefined;

function interactions(): Interaction[] {
  if (!cache) {
    if (!fs.existsSync(file)) throw new Error(`Missing ${file}. Run "npm run test:pact" first.`);
    cache = (JSON.parse(fs.readFileSync(file, "utf8")) as { interactions: Interaction[] }).interactions;
  }
  return cache;
}

/** The response body of the interaction with this description, as the contract example. */
export function exampleBody<T = Record<string, unknown>>(description: string): T {
  const i = interactions().find((x) => x.description === description);
  if (!i) throw new Error(`No interaction "${description}" in the pact.`);
  return i.response.body as T;
}

/** Answers a route with the pact interaction of this description. `edit` can change the body (for example the role flags). */
export async function reply(route: Route, description: string, edit?: (body: any) => any) {
  const i = interactions().find((x) => x.description === description);
  if (!i) throw new Error(`No interaction "${description}" in the pact.`);
  const body = edit ? edit(structuredClone(i.response.body)) : i.response.body;
  await route.fulfill({
    status: i.response.status,
    contentType: "application/json",
    body: body === undefined ? "" : JSON.stringify(body),
  });
}

/** Signs the browser in (current-session answer) and refuses every other /api call that a test did not set up. */
export async function signedInBackend(page: Page, editSession?: (body: any) => any) {
  await page.route("**/api/**", (route) => route.abort("failed"));
  await page.route("**/api/v1/session", (route) => reply(route, "a request for the current session", editSession));
  await page.route("**/api/v1/projects/bcas/filters/validate", (route) => reply(route, "a request to validate manual filters"));
}
