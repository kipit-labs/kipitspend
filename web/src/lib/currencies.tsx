import { Banknote } from "lucide-react";

import { CURRENCIES, currencySymbol } from "./money";

/** The currencies as select options: the symbol in a badge, the code, the name in the language. */
export function currencyOptions(language: string) {
  const names = new Intl.DisplayNames([language], { type: "currency" });
  return CURRENCIES.map((c) => {
    const symbol = currencySymbol(c, language);
    return {
      value: c,
      label: (
        <span className="flex min-w-0 items-center gap-2">
          <span aria-hidden className="flex size-6 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-semibold">
            {symbol ?? <Banknote className="size-3.5" />}
          </span>
          <span className="shrink-0 font-medium">{c}</span>
          <span className="truncate text-muted-foreground first-letter:uppercase">{names.of(c)}</span>
        </span>
      ),
    };
  });
}
