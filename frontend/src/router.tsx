import {
  Outlet,
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { Layout } from "./pages/Layout";
import { SignIn } from "./pages/SignIn";
import { Home } from "./pages/Home";
import { Users } from "./pages/Users";
import { Grants } from "./pages/Grants";
import { AuditPage } from "./pages/Audit";
import { Bindings } from "./pages/Bindings";
import { Identifiers } from "./pages/Identifiers";
import { api, setCsrf } from "./lib/session";
import { ApiError } from "./lib/api";

const rootRoute = createRootRoute({ component: () => <Outlet /> });

const signInRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/signin",
  component: SignIn,
});

// Every other route needs a session. A 401 sends the user to the sign-in page.
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "app",
  beforeLoad: async () => {
    try {
      const s = await api.session();
      setCsrf(s.csrf_token);
      return { session: s };
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) throw redirect({ to: "/signin" });
      throw e;
    }
  },
  component: Layout,
});

const homeRoute = createRoute({ getParentRoute: () => appRoute, path: "/", component: Home });
const usersRoute = createRoute({ getParentRoute: () => appRoute, path: "/admin/users", component: Users });
const grantsRoute = createRoute({ getParentRoute: () => appRoute, path: "/admin/grants", component: Grants });
const bindingsRoute = createRoute({ getParentRoute: () => appRoute, path: "/admin/bindings", component: Bindings });
const identifiersRoute = createRoute({ getParentRoute: () => appRoute, path: "/admin/identifiers", component: Identifiers });
const auditRoute = createRoute({ getParentRoute: () => appRoute, path: "/audit", component: AuditPage });

const routeTree = rootRoute.addChildren([
  signInRoute,
  appRoute.addChildren([homeRoute, usersRoute, grantsRoute, bindingsRoute, identifiersRoute, auditRoute]),
]);

export const router = createRouter({ routeTree });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
