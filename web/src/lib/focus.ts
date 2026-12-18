import { useEffect } from "react";

/** Focuses the page's heading shown in root (its h1, else the first h2: a card above it, as Install, isn't the page),
 * else root. */
export function focusHeading(root: HTMLElement | null) {
  const shown = (sel: string) => [...(root?.querySelectorAll<HTMLElement>(sel) ?? [])].find((h) => h.getClientRects().length > 0);
  const heading = shown("h1") ?? shown("h2") ?? root;
  heading?.setAttribute("tabindex", "-1");
  heading?.focus({ preventScroll: true });
}

/**
 * Once ready, moves the focus from main to the page's heading: the layout left it on main for a page still loading
 * when the route changed. Focus the person moved elsewhere meanwhile stays.
 */
export function useHeadingFocus(ready: boolean) {
  useEffect(() => {
    const at = document.activeElement;
    if (ready && at instanceof HTMLElement && at.tagName === "MAIN") focusHeading(at);
  }, [ready]);
}
