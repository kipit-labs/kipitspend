import { useQuery, type QueryClient } from "@tanstack/react-query";
import { Heart, House, Plane, Users, type LucideIcon } from "lucide-react";

import { api, type GroupKind, type Member, type Role } from "@/lib/api";
import { useMe } from "@/lib/auth";

export const spacesQuery = { queryKey: ["spaces"], queryFn: api.spaces, staleTime: Infinity } as const;
/** The person's spaces, personal first. */
export const useSpaces = () => useQuery(spacesQuery);

export const useGroup = (id: string) => useQuery({ queryKey: ["groups", id], queryFn: () => api.group(id) });
/** The group's entries and summary: the month's (YYYY-MM), or all of them for "". */
export const useGroupEntries = (id: string, month: string, enabled = true) =>
  useQuery({ queryKey: ["groups", id, "entries", month], queryFn: () => api.groupEntries(id, month), placeholderData: (prev) => prev, enabled });
export const useGroupCategories = (id: string) =>
  useQuery({ queryKey: ["groups", id, "categories"], queryFn: () => api.groupCategories(id), staleTime: Infinity });
export const useGroupRules = (id: string) => useQuery({ queryKey: ["groups", id, "rules"], queryFn: () => api.rules(id) });
export const usePeople = () => useQuery({ queryKey: ["people"], queryFn: api.people });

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
