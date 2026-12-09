// E2E tests for the Wave 1 (U1) flows. They only use what a person sees in the browser.
// Test accounts get a unique name per run, so the tests can be repeated on the same database.
import { expect, test, type Browser, type Page } from "@playwright/test";

const adminUser = process.env.E2E_ADMIN_USER ?? "";
const adminPassword = process.env.E2E_ADMIN_PASSWORD ?? "";
const denied = "You do not have access to this.";

test.beforeAll(async ({ browser }) => {
  if (!adminUser || !adminPassword) {
    throw new Error("Set E2E_ADMIN_USER and E2E_ADMIN_PASSWORD (see playwright.config.ts).");
  }
  // The Sources page works on the admin's own Project, so the admin needs one Environment (granting twice is harmless).
  const admin = await signedInPage(browser, adminUser, adminPassword);
  await admin.goto("/admin/grants");
  await admin.locator("#g-project").fill("bcas");
  await admin.locator("#g-env").fill("uat");
  await admin.locator("#g-user").selectOption({ label: adminUser });
  await admin.getByRole("button", { name: "Grant", exact: true }).click();
  await expect(admin.getByRole("status")).toContainText("Access granted.");
  await admin.context().close();
});

async function signIn(page: Page, username: string, password: string) {
  await page.goto("/signin");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

async function signedInPage(browser: Browser, username: string, password: string) {
  const context = await browser.newContext();
  const page = await context.newPage();
  await signIn(page, username, password);
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
  return page;
}

async function addAccount(admin: Page, username: string, password: string) {
  await admin.goto("/admin/users");
  await admin.getByLabel("Username").fill(username);
  await admin.getByLabel(/^Password/).fill(password);
  await admin.getByRole("button", { name: "Add" }).click();
  await expect(admin.getByRole("row", { name: new RegExp(username) })).toContainText("Active");
}

async function changeGrant(admin: Page, username: string, action: "Grant" | "Revoke") {
  await admin.goto("/admin/grants");
  // Ids, not labels: the top bar also has a "Project" and an "Environment" selector.
  await admin.locator("#g-project").fill("bcas");
  await admin.locator("#g-env").fill("uat");
  await admin.locator("#g-user").selectOption({ label: username });
  await admin.getByRole("button", { name: action, exact: true }).click();
  await expect(admin.getByRole("status")).toContainText(action === "Grant" ? "Access granted." : "Access revoked.");
}

test("sign-in refuses a wrong password and an unknown user with the same message", async ({ page }) => {
  await signIn(page, adminUser, "not-the-password-1");
  await expect(page.getByRole("alert")).toHaveText("Username or password is incorrect.");
  await signIn(page, "nobody-" + Date.now(), "not-the-password-1");
  await expect(page.getByRole("alert")).toHaveText("Username or password is incorrect.");
  await expect(page).toHaveURL(/\/signin/);
});

test("pages that need a session send an anonymous visitor to sign-in", async ({ page }) => {
  for (const path of ["/", "/admin/users", "/admin/grants", "/admin/bindings", "/audit"]) {
    await page.goto(path);
    await expect(page).toHaveURL(/\/signin/);
  }
});

test("admin manages an account and its access end to end", async ({ browser }) => {
  const name = "e2e-" + Date.now();
  const password = "e2e-password-12345";
  const admin = await signedInPage(browser, adminUser, adminPassword);

  // Create. A second account with the same name and a short password are refused.
  await addAccount(admin, name, password);
  await admin.getByLabel("Username").fill(name);
  await admin.getByLabel(/^Password/).fill(password);
  await admin.getByRole("button", { name: "Add" }).click();
  await expect(admin.getByRole("alert")).toHaveText("That username is already taken.");
  await admin.getByLabel("Username").fill(name + "-b");
  await admin.getByLabel(/^Password/).fill("short");
  await admin.getByRole("button", { name: "Add" }).click();
  await expect(admin.getByRole("row", { name: new RegExp(name + "-b") })).toHaveCount(0);

  // A new account has no access yet.
  const user = await signedInPage(browser, name, password);
  await expect(user.getByText(/no Project access yet/i)).toBeVisible();

  // Grant: after a reload the user sees the Project. They still cannot use any admin page.
  await changeGrant(admin, name, "Grant");
  await user.reload();
  await expect(user.locator("#project")).toContainText("BCAS");
  // The menu shows no admin links to a plain account, and shows them to the admin.
  for (const link of ["Accounts", "Access", "Sources", "Audit"]) {
    await expect(user.getByRole("link", { name: link })).toHaveCount(0);
  }
  await expect(user.getByRole("link", { name: "Search" })).toBeVisible();
  for (const link of ["Accounts", "Access", "Sources", "Audit"]) {
    await expect(admin.getByRole("link", { name: link })).toBeVisible();
  }
  for (const path of ["/admin/users", "/admin/grants", "/admin/bindings", "/audit"]) {
    await user.goto(path);
    await expect(user.getByText(denied)).toBeVisible();
    await expect(user.getByRole("button", { name: "Grant", exact: true })).toHaveCount(0);
  }

  // Revoke: the next request shows no access again.
  await changeGrant(admin, name, "Revoke");
  await user.goto("/");
  await expect(user.getByText(/no Project access yet/i)).toBeVisible();

  // Disable: the open session ends and sign-in is refused. Enable restores it.
  await admin.goto("/admin/users");
  await admin.getByRole("row", { name: new RegExp(name) }).getByRole("button", { name: /Disable/ }).click();
  await expect(admin.getByRole("row", { name: new RegExp(name) })).toContainText("Disabled");
  await user.reload();
  await expect(user).toHaveURL(/\/signin/);
  await signIn(user, name, password);
  await expect(user.getByRole("alert")).toHaveText("This account is disabled.");
  await admin.getByRole("row", { name: new RegExp(name) }).getByRole("button", { name: /Enable/ }).click();
  await expect(admin.getByRole("row", { name: new RegExp(name) })).toContainText("Active");
  await signIn(user, name, password);
  await expect(user.getByRole("button", { name: "Sign out" })).toBeVisible();

  await user.context().close();
  await admin.context().close();
});

test("after sign-out the Back button shows no data", async ({ browser }) => {
  const admin = await signedInPage(browser, adminUser, adminPassword);
  await admin.goto("/admin/users");
  await expect(admin.getByRole("heading", { name: "Accounts" })).toBeVisible();
  await admin.getByRole("button", { name: "Sign out" }).click();
  await expect(admin).toHaveURL(/\/signin/);
  await admin.goBack();
  await expect(admin).toHaveURL(/\/signin/);
  await expect(admin.getByRole("heading", { name: "Accounts" })).toHaveCount(0);
  await admin.context().close();
});

test("a new Source_Binding starts disabled and cannot be enabled before approval", async ({ browser }) => {
  const admin = await signedInPage(browser, adminUser, adminPassword);
  await admin.goto("/admin/bindings");
  const endpoint = `http://e2e-${Date.now()}.example:3100`;
  await admin.locator("#b-env").fill("uat");
  await admin.locator("#b-endpoint").fill(endpoint);
  await admin.locator("#b-secret").fill("FINDER_E2E_TOKEN");
  await admin.getByRole("button", { name: "Add binding" }).click();
  const card = admin.locator("div.rounded.border", { hasText: endpoint });
  await expect(card).toContainText("Disabled");
  await expect(card).toContainText("Not approved.");
  await expect(card.getByRole("button", { name: "Enable" })).toBeDisabled();

  // A secret pasted into the name field is refused and nothing is saved.
  await admin.locator("#b-endpoint").fill(endpoint + "/x");
  await admin.locator("#b-secret").fill("Bearer abc123");
  await admin.getByRole("button", { name: "Add binding" }).click();
  await expect(admin.getByRole("alert")).toContainText("never the secret itself");
  await expect(admin.locator("div.rounded.border", { hasText: endpoint + "/x" })).toHaveCount(0);
  await admin.context().close();
});

test("the audit log shows the actions of this run without gaps", async ({ browser }) => {
  const admin = await signedInPage(browser, adminUser, adminPassword);
  await admin.goto("/audit");
  const rows = admin.locator("tbody tr");
  await expect(rows.first()).toBeVisible();
  const seqs = (await rows.locator("td:first-child").allInnerTexts()).map((t) => Number(t.trim()));
  expect(seqs.length).toBeGreaterThan(0);
  const sorted = [...seqs].sort((a, b) => a - b);
  for (let i = 1; i < sorted.length; i++) expect(sorted[i]).toBe(sorted[i - 1] + 1);
  await expect(admin.getByText("signin.failure").first()).toBeVisible();
  await admin.context().close();
});
