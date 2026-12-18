import { useQuery, type QueryClient } from "@tanstack/react-query";

import { api, type Category } from "@/lib/api";

export const categoriesQuery = { queryKey: ["categories"], queryFn: api.categories } as const;

/** The person's categories, archived ones too, by kind and their order. */
export const useCategories = () => useQuery(categoriesQuery);

/** The categories by id. */
export const byId = (cs: Category[] = []) => new Map(cs.map((c) => [c.id, c]));

/** After a change to entries: what lists or adds them up loads again. */
export function refreshEntries(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: ["entries"] });
  void qc.invalidateQueries({ queryKey: ["overview"] });
}
