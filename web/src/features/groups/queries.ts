import { useQuery, type QueryClient } from "@tanstack/react-query";
import { Heart, House, Plane, Users, type LucideIcon } from "lucide-react";

import { api, type GroupKind, type Member } from "@/lib/api";

export const groupsQuery = { queryKey: ["groups"], queryFn: api.groups } as const;
export const useGroups = () => useQuery(groupsQuery);

export const useGroup = (id: string) => useQuery({ queryKey: ["groups", id], queryFn: () => api.group(id) });
/** The group's entries and summary: the month's (YYYY-MM), or all of them for "". */
export const useGroupEntries = (id: string, month: string, enabled = true) =>
  useQuery({ queryKey: ["groups", id, "entries", month], queryFn: () => api.groupEntries(id, month), placeholderData: (prev) => prev, enabled });
export const useGroupCategories = (id: string) =>
  useQuery({ queryKey: ["groups", id, "categories"], queryFn: () => api.groupCategories(id), staleTime: Infinity });
export const useGroupRules = (id: string) => useQuery({ queryKey: ["groups", id, "rules"], queryFn: () => api.rules(id) });
export const usePeople = () => useQuery({ queryKey: ["people"], queryFn: api.people });

/** After a change to a group's entries: the group, the list's totals, and the person's own entries they write. */
export function refreshGroup(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: ["groups"] });
  void qc.invalidateQueries({ queryKey: ["entries"] });
  void qc.invalidateQueries({ queryKey: ["overview"] });
}

export const KINDS: GroupKind[] = ["couple", "flat", "trip", "other"];

export const kindIcon: Record<GroupKind, LucideIcon> = { couple: Heart, flat: House, trip: Plane, other: Users };

/** Members by id. */
export const membersById = (ms: Member[] = []) => new Map(ms.map((m) => [m.id, m]));
