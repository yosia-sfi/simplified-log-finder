// Pact consumer tests for the U1 endpoints (B.1). They write pacts/finder-frontend-finder-backend.json,
// which the backend verifies (provider verification) and CI publishes to PactFlow.
import { describe, it, expect } from "vitest";
import path from "node:path";
import { MatchersV3, PactV3 } from "@pact-foundation/pact";
import { ApiError, createApi } from "../lib/api";

const { like, eachLike, string, boolean, integer } = MatchersV3;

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
  admin: { access: boolean(false), audit: boolean(false) },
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

  // Screens added after the first contract: accounts list, disable, revoke, audit, Source_Binding.
  const csrf = { ...json, "X-CSRF-Token": "csrf-token-value" };
  const aliceId = "2f1c8a52-0000-4000-8000-000000000001";
  const bindingId = "6f5b1c0e-0000-4000-8000-0000000000b1"; // the provider swaps in the real id
  const bindingBody = {
    id: string(bindingId),
    environment: string("uat"),
    kind: string("loki"),
    endpoint: string("http://loki.example:3100"),
    auth_type: string("bearer"),
    secret_ref: string("FINDER_LOKI_UAT_TOKEN"),
    enabled: boolean(false),
  };

  it("lists accounts as an access admin", async () => {
    provider
      .given("an access admin is signed in")
      .uponReceiving("a request for the list of accounts")
      .withRequest({ method: "GET", path: "/api/v1/admin/users" })
      .willRespondWith({
        status: 200,
        headers: json,
        body: eachLike({ id: string(aliceId), username: string("alice"), disabled: boolean(false) }),
      });
    await provider.executeTest(async (mock) => {
      const us = await createApi(mock.url).listUsers();
      expect(us[0].username).toBeTruthy();
    });
  });

  it("disables an account", async () => {
    provider
      .given("an access admin is signed in")
      .uponReceiving("a request to disable an account")
      .withRequest({ method: "PATCH", path: `/api/v1/admin/users/${aliceId}`, headers: csrf, body: { disabled: true } })
      .willRespondWith({ status: 204 });
    await provider.executeTest(async (mock) => {
      await createApi(mock.url, () => "csrf-token-value").setDisabled(aliceId, true);
    });
  });

  it("revokes membership", async () => {
    provider
      .given("an access admin is signed in")
      .uponReceiving("a request to revoke membership")
      .withRequest({
        method: "DELETE",
        path: "/api/v1/admin/projects/bcas/grants",
        headers: csrf,
        body: { user: aliceId, environment: "uat", kind: "membership" },
      })
      .willRespondWith({ status: 204 });
    await provider.executeTest(async (mock) => {
      await createApi(mock.url, () => "csrf-token-value").deleteGrant("bcas", aliceId, "uat", "membership");
    });
  });

  it("reads the audit log as a PM", async () => {
    provider
      .given("a PM is signed in")
      .uponReceiving("a request for the audit log")
      .withRequest({ method: "GET", path: "/api/v1/audit" })
      .willRespondWith({
        status: 200,
        headers: json,
        body: eachLike({
          seq: integer(1),
          at: string("2026-12-08T08:00:00Z"),
          actor: string("2f1c8a52-0000-4000-8000-000000000001"),
          action: string("signin.success"),
          project: string(""),
          environment: string(""),
        }),
      });
    await provider.executeTest(async (mock) => {
      const rows = await createApi(mock.url).audit();
      expect(rows[0].seq).toBeGreaterThan(0);
    });
  });

  it("is refused the audit log without the role", async () => {
    provider
      .given("alice is signed in")
      .uponReceiving("a request for the audit log without the role")
      .withRequest({ method: "GET", path: "/api/v1/audit" })
      .willRespondWith({ status: 403, headers: json, body: { error: { code: "access_denied", message: string("You do not have access to this.") } } });
    await provider.executeTest(async (mock) => {
      await expect(createApi(mock.url).audit()).rejects.toMatchObject({ status: 403, code: "access_denied" });
    });
  });

  it("lists Source_Bindings", async () => {
    provider
      .given("an access admin is signed in")
      .given("a Source_Binding exists in Project bcas")
      .uponReceiving("a request for the Source_Bindings of Project bcas")
      .withRequest({ method: "GET", path: "/api/v1/admin/projects/bcas/bindings" })
      .willRespondWith({ status: 200, headers: json, body: eachLike(bindingBody) });
    await provider.executeTest(async (mock) => {
      const bs = await createApi(mock.url).listBindings("bcas");
      expect(bs[0].kind).toBe("loki");
    });
  });

  it("creates a Source_Binding that starts disabled", async () => {
    provider
      .given("an access admin is signed in")
      .uponReceiving("a request to create a Source_Binding")
      .withRequest({
        method: "POST",
        path: "/api/v1/admin/projects/bcas/bindings",
        headers: csrf,
        body: {
          environment: "uat",
          kind: "loki",
          endpoint: "http://loki.example:3100",
          auth_type: "bearer",
          secret_ref: "FINDER_LOKI_UAT_TOKEN",
          selectors: {},
          limits: {},
        },
      })
      .willRespondWith({ status: 201, headers: json, body: bindingBody });
    await provider.executeTest(async (mock) => {
      const b = await createApi(mock.url, () => "csrf-token-value").createBinding("bcas", {
        environment: "uat",
        kind: "loki",
        endpoint: "http://loki.example:3100",
        auth_type: "bearer",
        secret_ref: "FINDER_LOKI_UAT_TOKEN",
        selectors: {},
        limits: {},
      });
      expect(b.enabled).toBe(false);
    });
  });

  it("records an approval on a Source_Binding", async () => {
    provider
      .given("an access admin is signed in")
      .given("a Source_Binding exists in Project bcas")
      .uponReceiving("a request to record an approval")
      .withRequest({
        method: "PATCH",
        path: `/api/v1/admin/projects/bcas/bindings/${bindingId}`,
        headers: csrf,
        body: { approved_by_devops: aliceId, approved_by_lead: "Test Lead" },
      })
      .willRespondWith({ status: 200, headers: json, body: { ...bindingBody, approved_by_lead: string("Test Lead") } });
    await provider.executeTest(async (mock) => {
      const b = await createApi(mock.url, () => "csrf-token-value").patchBinding("bcas", bindingId, {
        approved_by_devops: aliceId,
        approved_by_lead: "Test Lead",
      });
      expect(b.approved_by_lead).toBeTruthy();
    });
  });

  it("cannot enable a Source_Binding that is not approved", async () => {
    provider
      .given("an access admin is signed in")
      .given("a Source_Binding exists in Project bcas")
      .uponReceiving("a request to enable an unapproved Source_Binding")
      .withRequest({
        method: "PATCH",
        path: `/api/v1/admin/projects/bcas/bindings/${bindingId}`,
        headers: csrf,
        body: { enabled: true },
      })
      .willRespondWith({ status: 422, headers: json, body: { error: { code: "approval_required", message: string("approval required") } } });
    await provider.executeTest(async (mock) => {
      await expect(
        createApi(mock.url, () => "csrf-token-value").patchBinding("bcas", bindingId, { enabled: true }),
      ).rejects.toMatchObject({ status: 422, code: "approval_required" });
    });
  });
});
