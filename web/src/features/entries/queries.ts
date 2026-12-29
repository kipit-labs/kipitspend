import { queryOptions, useQueries, useQuery, type QueryClient } from "@tanstack/react-query";

import { api } from "@/lib/api";
import { today } from "@/lib/dates";

export const categoriesQuery = { queryKey: ["categories"], queryFn: api.categories } as const;

/** The person's categories, archived ones too, by kind and their order. */
export const useCategories = () => useQuery(categoriesQuery);

export const categoryRulesQuery = (space = "") =>
  queryOptions({ queryKey: ["category-rules", space], queryFn: () => api.categoryRules(space), enabled: !!space });

/** A space's category rules, in the order they are tried. */
export const useCategoryRules = (space?: string) => useQuery(categoryRulesQuery(space));

export const methodsQuery = { queryKey: ["payment-methods"], queryFn: api.methods } as const;

/** The person's payment methods, archived ones too, in their order. */
export const useMethods = () => useQuery(methodsQuery);

/** The rate to suggest on date from one currency to another, null for none. */
export const rateQuery = (from: string, to: string, date: string) =>
  queryOptions({ queryKey: ["day-rate", from, to, date], queryFn: () => api.rate(from, to, date) });

/** Today's rate to home of each of currencies, those without one left out. */
export function useTodayRates(currencies: string[], home: string): Map<string, string> {
  const list = [...new Set(currencies)];
  const found = useQueries({ queries: list.map((c) => rateQuery(c, home, today())) });
  return new Map(list.flatMap((c, i) => (found[i].data ? [[c, found[i].data.rate] as const] : [])));
}

/** Categories or methods by id. */
export const byId = <T extends { id: string }>(xs: T[] = []) => new Map(xs.map((x) => [x.id, x]));

/** After a change to entries: what lists or adds them up loads again. */
export function refreshEntries(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: ["entries"] });
  void qc.invalidateQueries({ queryKey: ["overview"] });
}
