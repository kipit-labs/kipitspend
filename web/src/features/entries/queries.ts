import { useQuery, type QueryClient } from "@tanstack/react-query";

import { api } from "@/lib/api";

export const categoriesQuery = { queryKey: ["categories"], queryFn: api.categories } as const;

/** The person's categories, archived ones too, by kind and their order. */
export const useCategories = () => useQuery(categoriesQuery);

export const methodsQuery = { queryKey: ["payment-methods"], queryFn: api.methods } as const;

/** The person's payment methods, archived ones too, in their order. */
export const useMethods = () => useQuery(methodsQuery);

/** Categories or methods by id. */
export const byId = <T extends { id: string }>(xs: T[] = []) => new Map(xs.map((x) => [x.id, x]));

/** After a change to entries: what lists or adds them up loads again. */
export function refreshEntries(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: ["entries"] });
  void qc.invalidateQueries({ queryKey: ["overview"] });
}
