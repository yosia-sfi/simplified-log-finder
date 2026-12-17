import { useSession } from "@/lib/useSession";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Search } from "./Search";

// The home page is the search screen. A user with no Project access sees how to get it instead.
export function Home() {
  const { data: session } = useSession();
  if (session && session.projects.length > 0) return <Search />;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Your access</CardTitle>
      </CardHeader>
      <CardContent>
        {session && (
          <p className="text-sm text-slate-600">
            You have no Project access yet. Ask your Project admin to grant you an Environment.
          </p>
        )}
      </CardContent>
    </Card>
  );
}
