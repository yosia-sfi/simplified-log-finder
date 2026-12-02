import { createApi } from "./api";

// The CSRF token comes from POST/GET /api/v1/session and is attached to every state-changing call.
let csrf: string | undefined;
export const setCsrf = (t: string | undefined) => {
  csrf = t;
};

export const api = createApi("", () => csrf);
