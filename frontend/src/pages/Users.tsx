import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { UserCheck, UserPlus, UserX } from "lucide-react";
import { api } from "@/lib/session";
import { ApiError } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

export function msg(e: unknown) {
  return e instanceof ApiError ? e.message : "Something went wrong.";
}

export function Users() {
  const qc = useQueryClient();
  const users = useQuery({ queryKey: ["admin-users"], queryFn: api.listUsers });
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");

  const create = useMutation({
    mutationFn: () => api.createUser(username, password),
    onSuccess: () => {
      setUsername("");
      setPassword("");
      return qc.invalidateQueries({ queryKey: ["admin-users"] });
    },
  });
  const toggle = useMutation({
    mutationFn: (v: { id: string; disabled: boolean }) => api.setDisabled(v.id, v.disabled),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["admin-users"] }),
  });

  if (users.isError) return <p role="alert" className="text-sm text-red-700">{msg(users.error)}</p>;

  function submit(e: FormEvent) {
    e.preventDefault();
    create.mutate();
  }

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader><CardTitle>Add an account</CardTitle></CardHeader>
        <CardContent>
          <form onSubmit={submit} className="flex flex-wrap items-end gap-3">
            <div className="space-y-1">
              <Label htmlFor="new-username">Username</Label>
              <Input id="new-username" value={username} onChange={(e) => setUsername(e.target.value)} required />
            </div>
            <div className="space-y-1">
              <Label htmlFor="new-password">Password (12 characters or more)</Label>
              <Input id="new-password" type="password" autoComplete="new-password" minLength={12} value={password} onChange={(e) => setPassword(e.target.value)} required />
            </div>
            <Button type="submit" disabled={create.isPending}><UserPlus size={16} /> Add</Button>
          </form>
          {create.isError && <p role="alert" className="mt-2 text-sm text-red-700">{msg(create.error)}</p>}
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>Accounts</CardTitle></CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <thead><tr className="text-left text-slate-500"><th className="pb-2">Username</th><th>Status</th><th /></tr></thead>
            <tbody>
              {users.data?.map((u) => (
                <tr key={u.id} className="border-t border-slate-100">
                  <td className="py-2">{u.username}</td>
                  <td>{u.disabled ? "Disabled" : "Active"}</td>
                  <td className="text-right">
                    <Button size="sm" variant={u.disabled ? "outline" : "destructive"}
                      onClick={() => toggle.mutate({ id: u.id, disabled: !u.disabled })}>
                      {u.disabled ? <><UserCheck size={14} /> Enable</> : <><UserX size={14} /> Disable</>}
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {toggle.isError && <p role="alert" className="mt-2 text-sm text-red-700">{msg(toggle.error)}</p>}
        </CardContent>
      </Card>
    </div>
  );
}
