import { useSession } from "@/lib/useSession";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

// The search screen arrives in Wave 2 (U2). Until then the home page shows what the user may access.
export function Home() {
  const { data: session } = useSession();
  return (
    <Card>
      <CardHeader>
        <CardTitle>Your access</CardTitle>
      </CardHeader>
      <CardContent>
        {session && session.projects.length === 0 ? (
          <p className="text-sm text-slate-600">
            You have no Project access yet. Ask your Project admin to grant you an Environment.
          </p>
        ) : (
          <ul className="space-y-1 text-sm">
            {session?.projects.map((p) => (
              <li key={p.code}>
                <strong>{p.name}</strong>: {p.environments.map((e) => e.name.toUpperCase()).join(", ")}
              </li>
            ))}
          </ul>
        )}
        <p className="mt-4 text-sm text-slate-500">Search arrives with the next release (Wave 2).</p>
      </CardContent>
    </Card>
  );
}
