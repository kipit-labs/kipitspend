import type { Found } from "./extract";

/** What a page says, and its number. */
export type Said<T> = { value: T; page: number };
/** What the pages of a receipt say together: one value of a kind when those that have one agree, several when they don't. */
export type Together = { totals: Said<number>[]; dates: Said<string>[] };

/** pages are what was read on each, in order, undefined for one not read. */
export function together(pages: (Found | undefined)[]): Together {
  const said = <T>(of: (f: Found) => T | null) =>
    pages.reduce<Said<T>[]>((all, f, i) => {
      const value = f ? of(f) : null;
      return value === null || all.some((s) => s.value === value) ? all : [...all, { value, page: i + 1 }];
    }, []);
  return { totals: said((f) => f.total), dates: said((f) => f.date) };
}
