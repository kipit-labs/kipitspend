import type { Category, CategoryRule } from "@/lib/api";

/** A note as compared, as the server's: lowercased, its spaces collapsed. */
const noteKey = (note: string) => note.toLowerCase().split(/\s+/).filter(Boolean).join(" ");

/** The first of rules, in the space's order, whose text is in note and whose category is one of categories. */
export function ruleFor(rules: CategoryRule[], categories: Category[], note: string): CategoryRule | undefined {
  const key = noteKey(note);
  return rules.find((r) => key.includes(noteKey(r.note)) && categories.some((c) => c.id === r.categoryId && !c.archived));
}
