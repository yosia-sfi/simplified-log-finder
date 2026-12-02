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

export function loadSelection(): Selection | null {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? "null");
  } catch {
    return null;
  }
}

export function saveSelection(s: Selection) {
  localStorage.setItem(KEY, JSON.stringify(s));
}
