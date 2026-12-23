import { useQuery, type QueryClient } from "@tanstack/react-query";
import { useLocation } from "react-router";
import { Heart, House, Plane, Users, type LucideIcon } from "lucide-react";

import { api, ApiError, type GroupKind, type Member, type Role } from "@/lib/api";
import { useMe } from "@/lib/auth";

export const spacesQuery = { queryKey: ["spaces"], queryFn: api.spaces, staleTime: Infinity } as const;
/** The person's spaces, personal first. */
export const useSpaces = () => useQuery(spacesQuery);

/** The shared space's id in a path, /spaces/:id/…; none for the personal space's pages. */
export const sharedIn = (path: string) => path.match(/^\/spaces\/([^/]+)/)?.[1];

/** The space the page is in: the URL's shared one, else the personal one. base is its pages' path prefix; what the
 * person may do there, canWrite. */
export function useCurrentSpace() {
  const spaces = useSpaces().data ?? [];
  const id = sharedIn(useLocation().pathname);
  const space = id ? spaces.find((s) => s.id === id) : spaces[0];
  return { space, shared: !!id, base: id ? `/spaces/${id}` : "", canWrite: space?.role === "owner" || space?.role === "editor" };
}

export const useGroup = (id: string, enabled = true) => useQuery({ queryKey: ["groups", id], queryFn: () => api.group(id), enabled });
/** The group's entries and summary: the month's (YYYY-MM), or all of them for "". */
export const useGroupEntries = (id: string, month: string, enabled = true) =>
  useQuery({ queryKey: ["groups", id, "entries", month], queryFn: () => api.groupEntries(id, month), placeholderData: (prev) => prev, enabled });
export const useGroupCategories = (id: string) =>
  useQuery({ queryKey: ["groups", id, "categories"], queryFn: () => api.groupCategories(id), staleTime: Infinity });
export const useGroupRules = (id: string) => useQuery({ queryKey: ["groups", id, "rules"], queryFn: () => api.rules(id) });
/** Who the person can add to a space; "loading" until kipitid's friendships are all on the server, asked again meanwhile. */
export const usePeople = () =>
  useQuery({
    queryKey: ["people"],
    queryFn: () =>
      api.people().catch((err: unknown) => {
        if (err instanceof ApiError && err.code === "friends_loading") return "loading" as const;
        throw err;
      }),
    refetchInterval: (q) => (q.state.data === "loading" ? 5000 : false),
  });

/** After a change to a group: the group, and the spaces the switcher lists. */
export function refreshGroup(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: ["groups"] });
  void qc.invalidateQueries({ queryKey: ["spaces"] });
}

/** What the person may do in the group: write its entries (an editor or owner), run it (an owner). */
export function useRole(members: Member[] = []) {
  const me = useMe().id;
  const role: Role | undefined = members.find((m) => m.userId === me)?.role;
  return { role, canWrite: role === "owner" || role === "editor", isOwner: role === "owner" };
}

export const KINDS: GroupKind[] = ["couple", "flat", "trip", "other"];

export const kindIcon: Record<GroupKind, LucideIcon> = { couple: Heart, flat: House, trip: Plane, other: Users };

/** Members by id. */
export const membersById = (ms: Member[] = []) => new Map(ms.map((m) => [m.id, m]));
