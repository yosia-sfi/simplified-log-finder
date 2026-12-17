import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Plus } from "lucide-react";
import { api } from "@/lib/session";
import { useSelection, useSession } from "@/lib/useSession";
import { ApiError, type IdentifierMapping } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { msg } from "./Users";

// Identifier_Mapping screen (Req 12): which identifier types a Project has, the pattern a value must match,
// and the log label each one is searched in. For the business-configuration role.
const blank = { type: "", label: "", loki_label: "", value_format: "" };
type Row = Pick<IdentifierMapping, "label" | "loki_label" | "value_format">;

/** Only the fields the admin changed are sent (the PATCH takes any subset). */
function changedFields(m: IdentifierMapping, e: Row): Partial<Row> {
  const out: Partial<Row> = {};
  if (e.label !== m.label) out.label = e.label;
  if (e.loki_label !== m.loki_label) out.loki_label = e.loki_label;
  if (e.value_format !== m.value_format) out.value_format = e.value_format;
  return out;
}

export function Identifiers() {
  const { data: session } = useSession();
  const sel = useSelection();
  const project = sel?.project ?? session?.projects[0]?.code ?? "";
  const qc = useQueryClient();
  const key = ["identifiers", project];
  const list = useQuery({ queryKey: key, queryFn: () => api.listIdentifiers(project), enabled: project !== "" });
  const [f, setF] = useState(blank);
  const [edits, setEdits] = useState<Record<string, Row>>({});

  const create = useMutation({
    mutationFn: () => api.createIdentifier(project, f),
    onSuccess: () => {
      setF(blank);
      return qc.invalidateQueries({ queryKey: key });
    },
  });
  const patch = useMutation({
    mutationFn: (v: { id: string; p: Partial<Row> }) => api.patchIdentifier(project, v.id, v.p),
    onSuccess: (_d, v) => {
      setEdits((cur) => {
        const next = { ...cur };
        delete next[v.id];
        return next;
      });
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
  const fieldError = (e: unknown) => (e instanceof ApiError && typeof e.details?.field === "string" ? ` (field: ${e.details.field})` : "");

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader><CardTitle>Add an identifier type for {project}</CardTitle></CardHeader>
        <CardContent>
          <form onSubmit={submit} className="grid max-w-2xl gap-3 sm:grid-cols-2">
            <div className="space-y-1"><Label htmlFor="m-type">Type (short name, for example cif)</Label>
              <Input id="m-type" value={f.type} onChange={set("type")} required /></div>
            <div className="space-y-1"><Label htmlFor="m-label">Label shown to users</Label>
              <Input id="m-label" value={f.label} onChange={set("label")} required /></div>
            <div className="space-y-1"><Label htmlFor="m-loki">Log label to search</Label>
              <Input id="m-loki" value={f.loki_label} onChange={set("loki_label")} required /></div>
            <div className="space-y-1"><Label htmlFor="m-format">Allowed value pattern</Label>
              <Input id="m-format" value={f.value_format} onChange={set("value_format")} placeholder="^\d{10}$" required /></div>
            <div className="sm:col-span-2"><Button type="submit" disabled={create.isPending}><Plus size={16} /> Add identifier type</Button></div>
            {create.isError && <p role="alert" className="text-sm text-red-700 sm:col-span-2">{msg(create.error)}{fieldError(create.error)}</p>}
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>Identifier types</CardTitle></CardHeader>
        <CardContent>
          {list.data?.length === 0 && <p className="text-sm text-slate-600">No identifier types yet.</p>}
          <table className="w-full text-sm">
            <thead><tr className="text-left text-slate-500"><th className="pb-2">Type</th><th>Label</th><th>Log label</th><th>Pattern</th><th /></tr></thead>
            <tbody>
              {list.data?.map((m) => {
                const e = edits[m.id] ?? { label: m.label, loki_label: m.loki_label, value_format: m.value_format };
                const changed = edits[m.id] !== undefined;
                const edit = (k: keyof Row) => (ev: { target: { value: string } }) => setEdits({ ...edits, [m.id]: { ...e, [k]: ev.target.value } });
                return (
                  <tr key={m.id} className="border-t border-slate-100">
                    <td className="py-2 pr-2 font-medium">{m.type}</td>
                    <td className="pr-2"><Input aria-label={`Label of ${m.type}`} value={e.label} onChange={edit("label")} /></td>
                    <td className="pr-2"><Input aria-label={`Log label of ${m.type}`} value={e.loki_label} onChange={edit("loki_label")} /></td>
                    <td className="pr-2"><Input aria-label={`Pattern of ${m.type}`} value={e.value_format} onChange={edit("value_format")} /></td>
                    <td className="text-right">
                      <Button size="sm" variant="outline" disabled={!changed || patch.isPending} onClick={() => patch.mutate({ id: m.id, p: changedFields(m, e) })}>
                        <Check size={14} /> Save
                      </Button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          {patch.isError && <p role="alert" className="mt-2 text-sm text-red-700">{msg(patch.error)}{fieldError(patch.error)}</p>}
        </CardContent>
      </Card>
    </div>
  );
}
