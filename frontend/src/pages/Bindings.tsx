import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Plus, Power } from "lucide-react";
import { api } from "@/lib/session";
import { loadSelection, useSession } from "@/lib/useSession";
import type { Binding } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { msg } from "./Users";

// Source_Binding screen (Req 5). Non-secret fields and the approval record only.
// A binding stays disabled until DevOps and a lead have approved it; the Environment is "not available" until then.
export function Bindings() {
  const { data: session } = useSession();
  const project = loadSelection()?.project ?? session?.projects[0]?.code ?? "";
  const qc = useQueryClient();
  const key = ["bindings", project];
  const list = useQuery({ queryKey: key, queryFn: () => api.listBindings(project), enabled: project !== "" });

  const [f, setF] = useState({ environment: "", kind: "loki", endpoint: "", auth_type: "bearer", secret_ref: "", selectors: "{}" });
  const [approver, setApprover] = useState<Record<string, { devops: string; lead: string }>>({});

  const create = useMutation({
    mutationFn: () =>
      api.createBinding(project, {
        environment: f.environment,
        kind: f.kind as "loki" | "db",
        endpoint: f.endpoint,
        auth_type: f.auth_type as Binding["auth_type"],
        secret_ref: f.secret_ref,
        selectors: JSON.parse(f.selectors || "{}"),
        limits: {},
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  });
  const patch = useMutation({
    mutationFn: (v: { id: string; p: Parameters<typeof api.patchBinding>[2] }) => api.patchBinding(project, v.id, v.p),
    onSuccess: () => {
      // Enabling or disabling a binding changes the Environment state shown in the top bar.
      qc.invalidateQueries({ queryKey: ["session"] });
      return qc.invalidateQueries({ queryKey: key });
    },
  });

  if (!project) return <p className="text-sm text-slate-600">Choose a Project first.</p>;
  if (list.isError) return <p role="alert" className="text-sm text-red-700">{msg(list.error)}</p>;

  function submit(e: FormEvent) {
    e.preventDefault();
    create.mutate();
  }
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader><CardTitle>Add a Source_Binding for {project}</CardTitle></CardHeader>
        <CardContent>
          <form onSubmit={submit} className="grid max-w-2xl gap-3 sm:grid-cols-2">
            <div className="space-y-1"><Label htmlFor="b-env">Environment</Label><Input id="b-env" value={f.environment} onChange={set("environment")} required /></div>
            <div className="space-y-1"><Label htmlFor="b-kind">Kind</Label>
              <select id="b-kind" className="h-9 w-full rounded-md border border-slate-300 bg-white px-2 text-sm" value={f.kind} onChange={set("kind")}>
                <option value="loki">Loki</option><option value="db">Database</option>
              </select></div>
            <div className="space-y-1 sm:col-span-2"><Label htmlFor="b-endpoint">Endpoint URL</Label><Input id="b-endpoint" value={f.endpoint} onChange={set("endpoint")} placeholder="https://loki.example:3100" required /></div>
            <div className="space-y-1"><Label htmlFor="b-auth">Authentication</Label>
              <select id="b-auth" className="h-9 w-full rounded-md border border-slate-300 bg-white px-2 text-sm" value={f.auth_type} onChange={set("auth_type")}>
                <option value="none">None</option><option value="basic">Basic</option><option value="bearer">Bearer token</option><option value="header">Header</option>
              </select></div>
            <div className="space-y-1"><Label htmlFor="b-secret">Secret name (not the secret)</Label><Input id="b-secret" value={f.secret_ref} onChange={set("secret_ref")} placeholder="FINDER_LOKI_UAT_TOKEN" /></div>
            <div className="space-y-1 sm:col-span-2"><Label htmlFor="b-sel">Label selectors (JSON)</Label><Input id="b-sel" value={f.selectors} onChange={set("selectors")} /></div>
            <div className="sm:col-span-2"><Button type="submit" disabled={create.isPending}><Plus size={16} /> Add binding</Button></div>
            {create.isError && <p role="alert" className="text-sm text-red-700 sm:col-span-2">{create.error instanceof SyntaxError ? "Selectors must be valid JSON." : msg(create.error)}</p>}
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>Bindings</CardTitle></CardHeader>
        <CardContent className="space-y-4">
          {list.data?.length === 0 && <p className="text-sm text-slate-600">No bindings yet.</p>}
          {list.data?.map((b) => {
            const a = approver[b.id] ?? { devops: "", lead: "" };
            return (
              <div key={b.id} className="rounded border border-slate-200 p-3 text-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <strong>{b.environment.toUpperCase()}</strong> <span>{b.kind}</span> <span className="text-slate-500">{b.endpoint}</span>
                  <span className={b.enabled ? "ml-auto text-green-700" : "ml-auto text-amber-700"}>{b.enabled ? "Enabled" : "Disabled"}</span>
                </div>
                <div className="mt-1 text-slate-600">
                  Auth: {b.auth_type}{b.secret_ref && <> (secret name {b.secret_ref})</>}.{" "}
                  {b.approved_at ? <>Approved by DevOps account {b.approved_by_devops} and lead {b.approved_by_lead}.</> : "Not approved."}
                </div>
                <div className="mt-2 flex flex-wrap items-end gap-2">
                  <div className="space-y-1"><Label htmlFor={`d-${b.id}`}>DevOps account id</Label>
                    <Input id={`d-${b.id}`} value={a.devops} onChange={(e) => setApprover({ ...approver, [b.id]: { ...a, devops: e.target.value } })} /></div>
                  <div className="space-y-1"><Label htmlFor={`l-${b.id}`}>Lead name</Label>
                    <Input id={`l-${b.id}`} value={a.lead} onChange={(e) => setApprover({ ...approver, [b.id]: { ...a, lead: e.target.value } })} /></div>
                  <Button size="sm" variant="outline" disabled={!a.devops || !a.lead}
                    onClick={() => patch.mutate({ id: b.id, p: { approved_by_devops: a.devops, approved_by_lead: a.lead } })}>
                    <CheckCircle2 size={14} /> Record approval</Button>
                  <Button size="sm" variant={b.enabled ? "destructive" : "default"} disabled={!b.enabled && !b.approved_at}
                    onClick={() => patch.mutate({ id: b.id, p: { enabled: !b.enabled } })}>
                    <Power size={14} /> {b.enabled ? "Disable" : "Enable"}</Button>
                </div>
              </div>
            );
          })}
          {patch.isError && <p role="alert" className="text-sm text-red-700">{msg(patch.error)}</p>}
        </CardContent>
      </Card>
    </div>
  );
}
