// Pact consumer tests for the U1 endpoints (B.1). They write pacts/finder-frontend-finder-backend.json,
// which the backend verifies (provider verification) and CI publishes to PactFlow.
import { describe, it, expect } from "vitest";
import path from "node:path";
import { MatchersV3, PactV3 } from "@pact-foundation/pact";
import { ApiError, createApi } from "../lib/api";

const { like, eachLike, string, boolean } = MatchersV3;

const provider = new PactV3({
  consumer: "finder-frontend",
  provider: "finder-backend",
  dir: path.resolve(__dirname, "../../pacts"),
});

const json = { "Content-Type": "application/json" };
const sessionBody = {
  user: { id: string("2f1c8a52-0000-4000-8000-000000000001"), username: string("alice") },
  projects: eachLike({
    code: string("bcas"),
    name: string("BCAS"),
    environments: eachLike({ name: string("uat"), state: string("available") }),
  }),
  csrf_token: string("csrf-token-value"),
};

describe("U1 contract", () => {
  it("signs in with valid credentials", async () => {
    provider
      .given("account alice exists with Environment uat granted in Project bcas")
      .uponReceiving("a sign-in with correct credentials")
      .withRequest({ method: "POST", path: "/api/v1/session", headers: json, body: { username: "alice", password: "correct-password-1" } })
      .willRespondWith({ status: 200, headers: json, body: sessionBody });
    await provider.executeTest(async (mock) => {
      const s = await createApi(mock.url).signIn("alice", "correct-password-1");
      expect(s.csrf_token).toBeTruthy();
      expect(s.projects[0].environments.length).toBeGreaterThan(0);
    });
  });

  it("gets a generic 401 for wrong credentials", async () => {
    provider
      .given("account alice exists with Environment uat granted in Project bcas")
      .uponReceiving("a sign-in with a wrong password")
      .withRequest({ method: "POST", path: "/api/v1/session", headers: json, body: { username: "alice", password: "wrong-password-xx" } })
      .willRespondWith({
        status: 401,
        headers: json,
        body: { error: { code: "invalid_credentials", message: like("Username or password is incorrect.") } },
      });
    await provider.executeTest(async (mock) => {
      await expect(createApi(mock.url).signIn("alice", "wrong-password-xx")).rejects.toMatchObject({
        status: 401,
        code: "invalid_credentials",
      });
    });
  });

  it("reads the current session", async () => {
    provider
      .given("alice is signed in")
      .uponReceiving("a request for the current session")
      .withRequest({ method: "GET", path: "/api/v1/session" })
      .willRespondWith({ status: 200, headers: json, body: sessionBody });
    await provider.executeTest(async (mock) => {
      const s = await createApi(mock.url).session();
      expect(s.user.username).toBeTruthy();
    });
  });

  it("is told 401 without a session", async () => {
    provider
      .given("nobody is signed in")
      .uponReceiving("a request for the current session without a cookie")
      .withRequest({ method: "GET", path: "/api/v1/session" })
      .willRespondWith({ status: 401, headers: json, body: { error: { code: "unauthenticated", message: string("Sign in to continue.") } } });
    await provider.executeTest(async (mock) => {
      await expect(createApi(mock.url).session()).rejects.toBeInstanceOf(ApiError);
    });
  });

  it("lists granted Environments", async () => {
    provider
      .given("alice is signed in")
      .uponReceiving("a request for the Environments of Project bcas")
      .withRequest({ method: "GET", path: "/api/v1/projects/bcas/environments" })
      .willRespondWith({ status: 200, headers: json, body: eachLike({ name: string("uat"), state: string("available") }) });
    await provider.executeTest(async (mock) => {
      const envs = await createApi(mock.url).environments("bcas");
      expect(envs[0].name).toBeTruthy();
    });
  });

  it("gets access denied with no content for a Project without a grant", async () => {
    provider
      .given("alice is signed in")
      .uponReceiving("a request for the Environments of a Project alice has no grant for")
      .withRequest({ method: "GET", path: "/api/v1/projects/other/environments" })
      .willRespondWith({ status: 403, headers: json, body: { error: { code: "access_denied", message: string("You do not have access to this.") } } });
    await provider.executeTest(async (mock) => {
      await expect(createApi(mock.url).environments("other")).rejects.toMatchObject({ status: 403, code: "access_denied" });
    });
  });

  it("creates an account as an access admin", async () => {
    provider
      .given("an access admin is signed in")
      .uponReceiving("a request to create account carol")
      .withRequest({
        method: "POST",
        path: "/api/v1/admin/users",
        headers: { ...json, "X-CSRF-Token": "csrf-token-value" },
        body: { username: "carol", password: "long-enough-pw-1" },
      })
      .willRespondWith({
        status: 201,
        headers: json,
        body: { id: string("2f1c8a52-0000-4000-8000-000000000002"), username: string("carol"), disabled: boolean(false) },
      });
    await provider.executeTest(async (mock) => {
      const u = await createApi(mock.url, () => "csrf-token-value").createUser("carol", "long-enough-pw-1");
      expect(u.username).toBe("carol");
    });
  });

  it("grants membership as an access admin", async () => {
    provider
      .given("an access admin is signed in")
      .uponReceiving("a request to grant membership")
      .withRequest({
        method: "PUT",
        path: "/api/v1/admin/projects/bcas/grants",
        headers: { ...json, "X-CSRF-Token": "csrf-token-value" },
        body: { user: "2f1c8a52-0000-4000-8000-000000000001", environment: "uat", kind: "membership" },
      })
      .willRespondWith({ status: 204 });
    await provider.executeTest(async (mock) => {
      await createApi(mock.url, () => "csrf-token-value").putGrant("bcas", "2f1c8a52-0000-4000-8000-000000000001", "uat", "membership");
    });
  });
});
