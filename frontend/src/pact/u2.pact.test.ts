// Pact consumer tests for the Wave 2 (U2) endpoints (D.1): filter validation, manual search and Identifier_Mapping.
// Shapes and provider state names come from aidlc-docs/construction/wave2-contract-step0.md plus the
// frontend amendments recorded in wave2-log-group-d.md (F-1, F-2, F-4, F-5, F-7, F-10).
// Same consumer and provider as U1, so both files write the one pact finder-frontend-finder-backend.json
// (test files run one after the other: see fileParallelism in vitest.config.ts).
import { describe, it, expect } from "vitest";
import path from "node:path";
import { MatchersV3, PactV3 } from "@pact-foundation/pact";
import { createApi, type FilterSet } from "../lib/api";

const { like, eachLike, string, boolean, integer, regex } = MatchersV3;

const provider = new PactV3({
  consumer: "finder-frontend",
  provider: "finder-backend",
  dir: path.resolve(__dirname, "../../pacts"),
});

const json = { "Content-Type": "application/json" };
const csrf = { ...json, "X-CSRF-Token": "csrf-token-value" };
const api = (url: string) => createApi(url, () => "csrf-token-value");

// Provider states. Several can be combined on one interaction.
const SIGNED_IN = "alice is signed in with uat membership in bcas";
const CIF_EXISTS = "an identifier cif exists in Project bcas";
const ADMIN = "a business admin is signed in";

// Every time the API returns is WIB with the +07:00 offset (Req 8.3). The regex pins the offset.
const wib = (example: string) => regex(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?\+07:00$/, example);
const windowWib = { from: wib("2026-11-20T14:55:33+07:00"), to: wib("2026-11-20T15:05:33+07:00") };

const exact: FilterSet = {
  time: { kind: "exact", at: "2026-11-20T15:00:33+07:00" },
  identifiers: [{ type: "cif", value: "0000000001" }],
};
const searchBody = (filter_set: FilterSet, confirmed: boolean) => ({
  environment: "uat",
  mode: "manual",
  filter_set,
  confirmed,
});
const line = { ts: wib("2026-11-20T15:00:33+07:00"), source: string("loki"), line: string("sample log line") };
const searchOk = {
  search_id: string("6f5b1c0e-0000-4000-8000-0000000000d1"),
  window_wib: windowWib,
  sources: eachLike({ name: string("loki"), ok: boolean(true) }),
};
const errorBody = (code: string, details?: Record<string, unknown>) => ({
  error: { code, message: string("message for the user"), ...(details ? { details } : {}) },
});

describe("U2 contract: filters/validate", () => {
  it("validates manual filters", async () => {
    provider
      .given(SIGNED_IN)
      .given(CIF_EXISTS)
      .uponReceiving("a request to validate manual filters")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/filters/validate", headers: csrf, body: { filter_set: exact } })
      .willRespondWith({ status: 200, headers: json, body: { filter_set: like(exact), warnings: [] } });
    await provider.executeTest(async (mock) => {
      const r = await api(mock.url).validateFilters("bcas", exact);
      expect(r.warnings).toEqual([]);
    });
  });

  it("is told which format a rejected identifier value must have", async () => {
    const bad: FilterSet = { ...exact, identifiers: [{ type: "cif", value: "abc" }] };
    provider
      .given(SIGNED_IN)
      .given(CIF_EXISTS)
      .uponReceiving("a request to validate a CIF with the wrong format")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/filters/validate", headers: csrf, body: { filter_set: bad } })
      .willRespondWith({
        status: 422,
        headers: json,
        body: errorBody("invalid_filter", { field: string("identifiers[0].value"), expected: string("10 digits") }),
      });
    await provider.executeTest(async (mock) => {
      await expect(api(mock.url).validateFilters("bcas", bad)).rejects.toMatchObject({
        status: 422,
        code: "invalid_filter",
        details: { field: "identifiers[0].value" },
      });
    });
  });

  it("gets access denied to validate in a Project without a grant", async () => {
    provider
      .given("alice is signed in")
      .uponReceiving("a request to validate filters in a Project alice has no grant for")
      .withRequest({ method: "POST", path: "/api/v1/projects/other/filters/validate", headers: csrf, body: { filter_set: exact } })
      .willRespondWith({ status: 403, headers: json, body: errorBody("access_denied") });
    await provider.executeTest(async (mock) => {
      await expect(api(mock.url).validateFilters("other", exact)).rejects.toMatchObject({ status: 403, code: "access_denied" });
    });
  });
});

describe("U2 contract: searches", () => {
  it("returns the lines found, with the window in WIB", async () => {
    provider
      .given(SIGNED_IN)
      .given("the loki source returns 3 lines")
      .uponReceiving("a confirmed search that finds lines")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(exact, true) })
      .willRespondWith({
        status: 200,
        headers: json,
        body: { ...searchOk, lines: eachLike(line, 3), more_available: boolean(false), partial: boolean(false), nothing_found: boolean(false) },
      });
    await provider.executeTest(async (mock) => {
      const r = await api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: exact, confirmed: true });
      expect(r.lines.length).toBeGreaterThanOrEqual(3);
      expect(r.window_wib.from).toMatch(/\+07:00$/);
      expect(r.nothing_found).toBe(false);
    });
  });

  it("says nothing was found", async () => {
    provider
      .given(SIGNED_IN)
      .given("the loki source returns nothing")
      .uponReceiving("a confirmed search that finds nothing")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(exact, true) })
      .willRespondWith({
        status: 200,
        headers: json,
        body: { ...searchOk, lines: [], more_available: false, partial: false, nothing_found: true },
      });
    await provider.executeTest(async (mock) => {
      const r = await api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: exact, confirmed: true });
      expect(r.nothing_found).toBe(true);
      expect(r.lines).toEqual([]);
    });
  });

  it("says that more lines exist than the cap", async () => {
    provider
      .given(SIGNED_IN)
      .given("the loki source returns more than the cap")
      .uponReceiving("a confirmed search that matches more lines than the cap")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(exact, true) })
      .willRespondWith({
        status: 200,
        headers: json,
        body: { ...searchOk, lines: eachLike(line), more_available: true, partial: boolean(false), nothing_found: false },
      });
    await provider.executeTest(async (mock) => {
      const r = await api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: exact, confirmed: true });
      expect(r.more_available).toBe(true);
    });
  });

  it("names the source that failed and marks the result partial", async () => {
    provider
      .given(SIGNED_IN)
      .given("the loki source times out")
      .uponReceiving("a confirmed search where the source times out")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(exact, true) })
      .willRespondWith({
        status: 200,
        headers: json,
        body: {
          search_id: string("6f5b1c0e-0000-4000-8000-0000000000d1"),
          window_wib: windowWib,
          sources: eachLike({ name: string("loki"), ok: false, message: string("Loki did not answer in time.") }),
          lines: [],
          more_available: false,
          partial: true,
          nothing_found: false,
        },
      });
    await provider.executeTest(async (mock) => {
      const r = await api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: exact, confirmed: true });
      expect(r.partial).toBe(true);
      expect(r.nothing_found).toBe(false);
      expect(r.sources[0].ok).toBe(false);
    });
  });

  it("proposes a window for a vague time and runs no query until it is confirmed", async () => {
    const vague: FilterSet = { time: { kind: "vague", at: "2026-11-20T15:00:00+07:00" }, identifiers: [{ type: "cif", value: "0000000001" }] };
    provider
      .given(SIGNED_IN)
      .given("the search window is vague and not confirmed")
      .uponReceiving("an unconfirmed search with a vague time")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(vague, false) })
      .willRespondWith({
        status: 409,
        headers: json,
        body: errorBody("confirmation_required", { window_wib: windowWib, assumed_date: boolean(false) }),
      });
    await provider.executeTest(async (mock) => {
      await expect(
        api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: vague, confirmed: false }),
      ).rejects.toMatchObject({
        status: 409,
        code: "confirmation_required",
        details: { window_wib: { from: expect.stringMatching(/\+07:00$/) } },
      });
    });
  });

  it("runs a search with the window the user confirmed", async () => {
    const confirmed: FilterSet = {
      time: { kind: "vague", at: "2026-11-20T15:00:00+07:00", from: "2026-11-20T14:55:33+07:00", to: "2026-11-20T15:05:33+07:00" },
      identifiers: [{ type: "cif", value: "0000000001" }],
    };
    provider
      .given(SIGNED_IN)
      .given("the loki source returns 3 lines")
      .uponReceiving("a search with a confirmed window")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(confirmed, true) })
      .willRespondWith({
        status: 200,
        headers: json,
        body: { ...searchOk, lines: eachLike(line, 3), more_available: false, partial: false, nothing_found: false },
      });
    await provider.executeTest(async (mock) => {
      const r = await api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: confirmed, confirmed: true });
      expect(r.lines.length).toBeGreaterThanOrEqual(3);
    });
  });

  it("refuses a window longer than the maximum and states the limit", async () => {
    const wide: FilterSet = {
      time: { kind: "approximate", from: "2026-11-17T00:00:00+07:00", to: "2026-11-20T00:00:00+07:00" },
      identifiers: [{ type: "cif", value: "0000000001" }],
    };
    provider
      .given(SIGNED_IN)
      .given("the search window is larger than Max_Range")
      .uponReceiving("a search with a window beyond Max_Range")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(wide, true) })
      .willRespondWith({ status: 422, headers: json, body: errorBody("window_too_large", { max_hours: integer(24) }) });
    await provider.executeTest(async (mock) => {
      await expect(
        api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: wide, confirmed: true }),
      ).rejects.toMatchObject({ status: 422, code: "window_too_large", details: { max_hours: 24 } });
    });
  });

  it("asks for a time when there is an identifier but no time", async () => {
    const noTime: FilterSet = { time: { kind: "none" }, identifiers: [{ type: "cif", value: "0000000001" }] };
    provider
      .given(SIGNED_IN)
      .uponReceiving("a search with an identifier and no time")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(noTime, true) })
      .willRespondWith({ status: 422, headers: json, body: errorBody("window_required") });
    await provider.executeTest(async (mock) => {
      await expect(
        api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: noTime, confirmed: true }),
      ).rejects.toMatchObject({ status: 422, code: "window_required" });
    });
  });

  it("tells the user what is missing when there is no identifier and no time", async () => {
    const nothing: FilterSet = { time: { kind: "none" }, identifiers: [] };
    provider
      .given(SIGNED_IN)
      .uponReceiving("a search with no identifier and no time")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(nothing, true) })
      .willRespondWith({ status: 422, headers: json, body: errorBody("missing_filters") });
    await provider.executeTest(async (mock) => {
      await expect(
        api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: nothing, confirmed: true }),
      ).rejects.toMatchObject({ status: 422, code: "missing_filters" });
    });
  });

  it("is told the source is busy when two searches already run", async () => {
    provider
      .given(SIGNED_IN)
      .given("two searches are already running")
      .uponReceiving("a search while two searches already run")
      .withRequest({ method: "POST", path: "/api/v1/projects/bcas/searches", headers: csrf, body: searchBody(exact, true) })
      .willRespondWith({ status: 429, headers: json, body: errorBody("source_busy") });
    await provider.executeTest(async (mock) => {
      await expect(
        api(mock.url).search("bcas", { environment: "uat", mode: "manual", filter_set: exact, confirmed: true }),
      ).rejects.toMatchObject({ status: 429, code: "source_busy" });
    });
  });

  it("gets access denied to search an Environment without membership", async () => {
    provider
      .given("alice is signed in")
      .uponReceiving("a search in a Project alice has no grant for")
      .withRequest({ method: "POST", path: "/api/v1/projects/other/searches", headers: csrf, body: searchBody(exact, true) })
      .willRespondWith({ status: 403, headers: json, body: errorBody("access_denied") });
    await provider.executeTest(async (mock) => {
      await expect(
        api(mock.url).search("other", { environment: "uat", mode: "manual", filter_set: exact, confirmed: true }),
      ).rejects.toMatchObject({ status: 403, code: "access_denied" });
    });
  });
});

describe("U2 contract: Identifier_Mapping", () => {
  const identifierId = "7a2d9e11-0000-4000-8000-0000000000c1"; // the provider swaps in the real id
  const identifierBody = {
    id: string(identifierId),
    type: string("cif"),
    label: string("CIF"),
    loki_label: string("customer_id"),
    value_format: string("^\\d{10}$"),
  };

  it("lists the identifier types of a Project", async () => {
    provider
      .given(ADMIN)
      .given(CIF_EXISTS)
      .uponReceiving("a request for the identifier mappings of Project bcas")
      .withRequest({ method: "GET", path: "/api/v1/admin/projects/bcas/identifiers" })
      .willRespondWith({ status: 200, headers: json, body: eachLike(identifierBody) });
    await provider.executeTest(async (mock) => {
      const list = await api(mock.url).listIdentifiers("bcas");
      expect(list[0].type).toBeTruthy();
    });
  });

  it("adds an identifier type", async () => {
    const body = { type: "norek", label: "Account number", loki_label: "account_no", value_format: "^\\d{10,13}$" };
    provider
      .given(ADMIN)
      .uponReceiving("a request to add an identifier mapping")
      .withRequest({ method: "POST", path: "/api/v1/admin/projects/bcas/identifiers", headers: csrf, body })
      .willRespondWith({ status: 201, headers: json, body: { ...identifierBody, type: string("norek") } });
    await provider.executeTest(async (mock) => {
      const created = await api(mock.url).createIdentifier("bcas", body);
      expect(created.type).toBe("norek");
    });
  });

  it("refuses an identifier mapping with a pattern that is not valid", async () => {
    const body = { type: "norek", label: "Account number", loki_label: "account_no", value_format: "(" };
    provider
      .given(ADMIN)
      .uponReceiving("a request to add an identifier mapping with an invalid pattern")
      .withRequest({ method: "POST", path: "/api/v1/admin/projects/bcas/identifiers", headers: csrf, body })
      .willRespondWith({ status: 422, headers: json, body: errorBody("invalid_input", { field: string("value_format") }) });
    await provider.executeTest(async (mock) => {
      await expect(api(mock.url).createIdentifier("bcas", body)).rejects.toMatchObject({
        status: 422,
        code: "invalid_input",
        details: { field: "value_format" },
      });
    });
  });

  it("changes the label of an identifier type", async () => {
    provider
      .given(ADMIN)
      .given(CIF_EXISTS)
      .uponReceiving("a request to change an identifier mapping")
      .withRequest({
        method: "PATCH",
        path: `/api/v1/admin/projects/bcas/identifiers/${identifierId}`,
        headers: csrf,
        body: { label: "Customer number" },
      })
      .willRespondWith({ status: 200, headers: json, body: { ...identifierBody, label: string("Customer number") } });
    await provider.executeTest(async (mock) => {
      const p = await api(mock.url).patchIdentifier("bcas", identifierId, { label: "Customer number" });
      expect(p.label).toBe("Customer number");
    });
  });

  it("is refused identifier mappings without the role", async () => {
    provider
      .given("alice is signed in")
      .uponReceiving("a request for the identifier mappings without the role")
      .withRequest({ method: "GET", path: "/api/v1/admin/projects/bcas/identifiers" })
      .willRespondWith({ status: 403, headers: json, body: errorBody("access_denied") });
    await provider.executeTest(async (mock) => {
      await expect(api(mock.url).listIdentifiers("bcas")).rejects.toMatchObject({ status: 403, code: "access_denied" });
    });
  });
});
