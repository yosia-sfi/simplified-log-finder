import { useMemo, useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, setCsrf } from "./session";

export function useSession() {
  return useQuery({
    queryKey: ["session"],
    queryFn: async () => {
      const s = await api.session();
      setCsrf(s.csrf_token);
      return s;
    },
  });
}

const KEY = "finder.selection";
export type Selection = { project: string; environment: string };

const CHANGED = "finder:selection";

function parseSelection(raw: string | null): Selection | null {
  try {
    return JSON.parse(raw ?? "null");
  } catch {
    return null;
  }
}

export function loadSelection(): Selection | null {
  return parseSelection(localStorage.getItem(KEY));
}

export function saveSelection(s: Selection) {
  localStorage.setItem(KEY, JSON.stringify(s));
  // Tell screens that show the selection (the search page) so they never search the wrong Environment.
  window.dispatchEvent(new Event(CHANGED));
}

/** The Project and Environment chosen in the top bar. Re-renders when the top bar changes it. */
export function useSelection(): Selection | null {
  const raw = useSyncExternalStore(
    (notify) => {
      window.addEventListener(CHANGED, notify);
      return () => window.removeEventListener(CHANGED, notify);
    },
    () => localStorage.getItem(KEY),
  );
  return useMemo(() => parseSelection(raw), [raw]);
}
