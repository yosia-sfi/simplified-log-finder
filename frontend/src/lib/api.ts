// Typed client for the U1 endpoints. The contract is design.md "API Contract" and
// backend/openapi/finder.yaml; the Pact tests in src/pact pin the parts this client uses.

export type EnvView = { name: string; state: string };
export type ProjectView = { code: string; name: string; environments: EnvView[] };
export type SessionInfo = {
  user: { id: string; username: string };
  projects: ProjectView[];
  csrf_token: string;
  // Which admin links to show. A convenience only: the server checks the role on every call.
  // `identifiers` (Identifier_Mapping screen) is optional until Group C adds it (Wave 2 contract, F-10);
  // it is not pinned in the pact, so an older backend simply hides the link.
  admin: { access: boolean; audit: boolean; identifiers?: boolean };
};
export type AdminUser = { id: string; username: string; disabled: boolean };
export type GrantKind = "membership" | "unmask";
export type AuditRow = {
  seq: number;
  at: string;
  actor: string;
  action: string;
  project: string;
  environment: string;
  detail: Record<string, unknown> | null;
};

// Source_Binding: non-secret fields only. secret_ref names an environment variable or secret file on the host.
export type Binding = {
  id: string;
  environment: string;
  kind: "loki" | "db";
  endpoint: string;
  auth_type: "none" | "basic" | "bearer" | "header";
  secret_ref: string;
  selectors: Record<string, unknown>;
  limits: Record<string, unknown>;
  approved_by_devops?: string;
  approved_by_lead?: string;
  approved_at?: string;
  enabled: boolean;
};
export type NewBinding = Omit<Binding, "id" | "enabled" | "approved_by_devops" | "approved_by_lead" | "approved_at">;
export type BindingPatch = Partial<
  Pick<Binding, "endpoint" | "auth_type" | "secret_ref" | "selectors" | "limits" | "approved_by_devops" | "approved_by_lead" | "enabled">
>;

// Wave 2: manual search (design.md API Contract; aidlc-docs/construction/wave2-contract-step0.md).
// All times are WIB ISO-8601 strings with the +07:00 offset (Req 8).
export type TimeKind = "exact" | "approximate" | "vague" | "none";
export type TimeFilter = {
  kind: TimeKind;
  at?: string; // the time the user typed (exact, approximate, vague)
  from?: string; // a resolved window; when from and to are present they ARE the window
  to?: string;
  expression?: string;
};
export type IdentifierFilter = { type: string; value: string };
export type FilterSet = {
  time: TimeFilter;
  identifiers: IdentifierFilter[];
  feature?: string | null; // shape pending W2-25 (dictionary entry); not pinned in the pact
  error_code?: string | null;
};
export type FilterWarning = { field: string; message: string };
export type Window = { from: string; to: string };
export type SourceStatus = { name: string; ok: boolean; message?: string | null };
export type SearchLine = { ts: string; source: string; line: string; matched_value?: string };
export type SearchRequest = {
  environment: string;
  mode: "manual";
  filter_set: FilterSet;
  confirmed: boolean;
};
export type SearchResult = {
  search_id: string;
  window_wib: Window;
  sources: SourceStatus[];
  lines: SearchLine[];
  more_available: boolean;
  partial: boolean;
  nothing_found: boolean;
};
export type IdentifierMapping = {
  id: string;
  type: string;
  label: string;
  loki_label: string;
  value_format: string;
};
export type NewIdentifierMapping = Omit<IdentifierMapping, "id">;
export type IdentifierPatch = Partial<Pick<IdentifierMapping, "label" | "loki_label" | "value_format">>;

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details?: Record<string, unknown>,
  ) {
    super(message);
  }
}

export type Api = ReturnType<typeof createApi>;

/** baseUrl is "" in the browser (same origin) and the Pact mock server URL in contract tests. */
export function createApi(baseUrl = "", getCsrf: () => string | undefined = () => undefined) {
  async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    const csrf = getCsrf();
    if (csrf && method !== "GET") headers["X-CSRF-Token"] = csrf;
    const res = await fetch(baseUrl + path, {
      method,
      headers,
      credentials: "include",
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (res.status === 204) return undefined as T;
    const text = await res.text();
    const json = text ? JSON.parse(text) : undefined;
    if (!res.ok) {
      const e = json?.error;
      throw new ApiError(res.status, e?.code ?? "error", e?.message ?? res.statusText, e?.details);
    }
    return json as T;
  }

  return {
    signIn: (username: string, password: string) =>
      call<SessionInfo>("POST", "/api/v1/session", { username, password }),
    session: () => call<SessionInfo>("GET", "/api/v1/session"),
    signOut: () => call<void>("DELETE", "/api/v1/session"),
    environments: (project: string) =>
      call<EnvView[]>("GET", `/api/v1/projects/${encodeURIComponent(project)}/environments`),
    listUsers: () => call<AdminUser[]>("GET", "/api/v1/admin/users"),
    createUser: (username: string, password: string) =>
      call<AdminUser>("POST", "/api/v1/admin/users", { username, password }),
    setDisabled: (id: string, disabled: boolean) =>
      call<void>("PATCH", `/api/v1/admin/users/${encodeURIComponent(id)}`, { disabled }),
    putGrant: (project: string, user: string, environment: string, kind: GrantKind) =>
      call<void>("PUT", `/api/v1/admin/projects/${encodeURIComponent(project)}/grants`, {
        user,
        environment,
        kind,
      }),
    deleteGrant: (project: string, user: string, environment: string, kind: GrantKind) =>
      call<void>("DELETE", `/api/v1/admin/projects/${encodeURIComponent(project)}/grants`, {
        user,
        environment,
        kind,
      }),
    audit: () => call<AuditRow[]>("GET", "/api/v1/audit"),
    listBindings: (project: string) =>
      call<Binding[]>("GET", `/api/v1/admin/projects/${encodeURIComponent(project)}/bindings`),
    createBinding: (project: string, b: NewBinding) =>
      call<Binding>("POST", `/api/v1/admin/projects/${encodeURIComponent(project)}/bindings`, b),
    patchBinding: (project: string, id: string, p: BindingPatch) =>
      call<Binding>(
        "PATCH",
        `/api/v1/admin/projects/${encodeURIComponent(project)}/bindings/${encodeURIComponent(id)}`,
        p,
      ),
    validateFilters: (project: string, filter_set: FilterSet) =>
      call<{ filter_set: FilterSet; warnings: FilterWarning[] }>(
        "POST",
        `/api/v1/projects/${encodeURIComponent(project)}/filters/validate`,
        { filter_set },
      ),
    search: (project: string, req: SearchRequest) =>
      call<SearchResult>("POST", `/api/v1/projects/${encodeURIComponent(project)}/searches`, req),
    listIdentifiers: (project: string) =>
      call<IdentifierMapping[]>("GET", `/api/v1/admin/projects/${encodeURIComponent(project)}/identifiers`),
    createIdentifier: (project: string, b: NewIdentifierMapping) =>
      call<IdentifierMapping>("POST", `/api/v1/admin/projects/${encodeURIComponent(project)}/identifiers`, b),
    patchIdentifier: (project: string, id: string, p: IdentifierPatch) =>
      call<IdentifierMapping>(
        "PATCH",
        `/api/v1/admin/projects/${encodeURIComponent(project)}/identifiers/${encodeURIComponent(id)}`,
        p,
      ),
  };
}
