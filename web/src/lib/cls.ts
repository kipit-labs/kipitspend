/** The class names that are set, joined. */
export const cls = (...names: (string | false | null | undefined)[]) => names.filter(Boolean).join(" ");
