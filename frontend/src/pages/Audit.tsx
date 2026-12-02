import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/session";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { msg } from "./Users";

// Read-only Audit_Log for the PM and System Architect roles (Req 26.3).
export function AuditPage() {
  const q = useQuery({ queryKey: ["audit"], queryFn: api.audit });
  if (q.isError) return <p role="alert" className="text-sm text-red-700">{msg(q.error)}</p>;
  return (
    <Card>
      <CardHeader><CardTitle>Audit log</CardTitle></CardHeader>
      <CardContent className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead><tr className="text-left text-slate-500"><th>#</th><th>Time</th><th>Action</th><th>Project</th><th>Environment</th></tr></thead>
          <tbody>
            {q.data?.map((r) => (
              <tr key={r.seq} className="border-t border-slate-100">
                <td className="py-1">{r.seq}</td>
                <td>{new Date(r.at).toLocaleString()}</td>
                <td>{r.action}</td>
                <td>{r.project}</td>
                <td>{r.environment}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </CardContent>
    </Card>
  );
}
