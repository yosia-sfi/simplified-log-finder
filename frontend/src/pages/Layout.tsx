import { useEffect, useState } from "react";
import { Link, Outlet, useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { Database, LogOut, ScrollText, Search, Shield, Tags, Users as UsersIcon } from "lucide-react";
import { api, setCsrf } from "@/lib/session";
import { loadSelection, saveSelection, useSession, type Selection } from "@/lib/useSession";
import { Button } from "@/components/ui/button";

export function Layout() {
  const { data: session } = useSession();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [sel, setSel] = useState<Selection | null>(loadSelection());

  // Keep the selection valid: only Projects and Environments the user may use are offered (Req 3.1).
  useEffect(() => {
    if (!session) return;
    const ok = session.projects.some(
      (p) => p.code === sel?.project && p.environments.some((e) => e.name === sel.environment),
    );
    if (!ok) {
      const p = session.projects[0];
      const next = p ? { project: p.code, environment: p.environments[0]?.name ?? "" } : null;
      setSel(next);
      if (next) saveSelection(next);
    }
  }, [session, sel]);

  const project = session?.projects.find((p) => p.code === sel?.project);

  async function signOut() {
    try {
      await api.signOut();
    } finally {
      setCsrf(undefined);
      qc.clear();
      await navigate({ to: "/signin" });
    }
  }

  const link = "flex items-center gap-1 rounded px-2 py-1 text-sm hover:bg-slate-100";
  return (
    <div className="min-h-screen">
      <header className="flex flex-wrap items-center gap-4 border-b border-slate-200 bg-white px-4 py-2">
        <span className="font-semibold text-brand">Simplified Log Finder</span>
        <nav className="flex gap-1" aria-label="Main">
          <Link to="/" className={link}><Search size={14} /> Search</Link>
          {session?.admin.access && (
            <>
              <Link to="/admin/users" className={link}><UsersIcon size={14} /> Accounts</Link>
              <Link to="/admin/grants" className={link}><Shield size={14} /> Access</Link>
              <Link to="/admin/bindings" className={link}><Database size={14} /> Sources</Link>
            </>
          )}
          {session?.admin.identifiers && <Link to="/admin/identifiers" className={link}><Tags size={14} /> Identifiers</Link>}
          {session?.admin.audit && <Link to="/audit" className={link}><ScrollText size={14} /> Audit</Link>}
        </nav>
        <div className="ml-auto flex items-center gap-2">
          {session && session.projects.length > 0 && (
            <>
              <label className="sr-only" htmlFor="project">Project</label>
              <select
                id="project"
                className="h-8 rounded border border-slate-300 bg-white px-2 text-sm"
                value={sel?.project ?? ""}
                onChange={(e) => {
                  const p = session.projects.find((x) => x.code === e.target.value)!;
                  const next = { project: p.code, environment: p.environments[0]?.name ?? "" };
                  setSel(next);
                  saveSelection(next);
                }}
              >
                {session.projects.map((p) => (
                  <option key={p.code} value={p.code}>{p.name}</option>
                ))}
              </select>
              <label className="sr-only" htmlFor="environment">Environment</label>
              <select
                id="environment"
                className="h-8 rounded border border-slate-300 bg-white px-2 text-sm"
                value={sel?.environment ?? ""}
                onChange={(e) => {
                  const next = { project: sel!.project, environment: e.target.value };
                  setSel(next);
                  saveSelection(next);
                }}
              >
                {project?.environments.map((e) => (
                  <option key={e.name} value={e.name}>
                    {e.name.toUpperCase()}
                    {e.state === "available" ? "" : " (not available)"}
                  </option>
                ))}
              </select>
            </>
          )}
          <span className="text-sm text-slate-600">{session?.user.username}</span>
          <Button variant="outline" size="sm" onClick={signOut}><LogOut size={14} /> Sign out</Button>
        </div>
      </header>
      <main className="mx-auto max-w-5xl p-4">
        <Outlet />
      </main>
    </div>
  );
}
