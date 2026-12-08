import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api } from "@/lib/session";
import type { GrantKind } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { msg } from "./Users";

// Grants one Environment to one account, or revokes it. Changes apply on the account's next request (Req 3.6).
export function Grants() {
  const users = useQuery({ queryKey: ["admin-users"], queryFn: api.listUsers });
  const [project, setProject] = useState("");
  const [environment, setEnvironment] = useState("");
  const [user, setUser] = useState("");
  const [kind, setKind] = useState<GrantKind>("membership");
  const [done, setDone] = useState<string | null>(null);

  const change = useMutation({
    mutationFn: (op: "grant" | "revoke") =>
      op === "grant"
        ? api.putGrant(project, user, environment, kind)
        : api.deleteGrant(project, user, environment, kind),
    onSuccess: (_d, op) => setDone(op === "grant" ? "Access granted." : "Access revoked."),
    onMutate: () => setDone(null),
  });

  // Non-admins get 403 from the account list; show the denial instead of the form (TC-27).
  if (users.isError) return <p role="alert" className="text-sm text-red-700">{msg(users.error)}</p>;

  function grant(e: FormEvent) {
    e.preventDefault();
    change.mutate("grant");
  }

  return (
    <Card>
      <CardHeader><CardTitle>Grant or revoke access</CardTitle></CardHeader>
      <CardContent>
        <form onSubmit={grant} className="grid max-w-xl gap-3">
          <div className="space-y-1">
            <Label htmlFor="g-project">Project code</Label>
            <Input id="g-project" value={project} onChange={(e) => setProject(e.target.value)} required />
          </div>
          <div className="space-y-1">
            <Label htmlFor="g-env">Environment</Label>
            <Input id="g-env" value={environment} onChange={(e) => setEnvironment(e.target.value)} required />
          </div>
          <div className="space-y-1">
            <Label htmlFor="g-user">Account</Label>
            <select id="g-user" className="h-9 w-full rounded-md border border-slate-300 bg-white px-2 text-sm"
              value={user} onChange={(e) => setUser(e.target.value)} required>
              <option value="" disabled>Choose an account</option>
              {users.data?.map((u) => <option key={u.id} value={u.id}>{u.username}</option>)}
            </select>
          </div>
          <div className="space-y-1">
            <Label htmlFor="g-kind">Right</Label>
            <select id="g-kind" className="h-9 w-full rounded-md border border-slate-300 bg-white px-2 text-sm"
              value={kind} onChange={(e) => setKind(e.target.value as GrantKind)}>
              <option value="membership">Search this Environment</option>
              <option value="unmask">Unmask right</option>
            </select>
          </div>
          <div className="flex gap-2">
            <Button type="submit" disabled={change.isPending}>Grant</Button>
            <Button type="button" variant="outline" disabled={change.isPending || !user}
              onClick={() => change.mutate("revoke")}>Revoke</Button>
          </div>
          {change.isError && <p role="alert" className="text-sm text-red-700">{msg(change.error)}</p>}
          {done && <p role="status" className="text-sm text-green-700">{done}</p>}
        </form>
      </CardContent>
    </Card>
  );
}
