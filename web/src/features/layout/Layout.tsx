import { ChartPie, FolderInput, List, Repeat, Settings, ShieldCheck, Shapes, Target, Users } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";

import { AddEntry } from "@/features/entries/AddEntry";
import { useStartup } from "@/features/recurring/useStartup";
import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { focusHeading } from "@/lib/focus";
import { useOnline } from "@/lib/online";
import { setTitle } from "@/lib/title";

/** Each nav entry with the paths that are its pages; a path matches itself and what is under it. `tab: false` entries
 * sit under More on phones. */
const groups = [
  {
    items: [
      { href: "/", icon: ChartPie, label: "nav.overview", paths: ["/"] },
      { href: "/activity", icon: List, label: "nav.activity", paths: ["/activity"] },
      { href: "/budgets", icon: Target, label: "nav.budgets", paths: ["/budgets"] },
      { href: "/groups", icon: Users, label: "nav.groups", paths: ["/groups"] },
      { href: "/recurring", icon: Repeat, label: "nav.recurring", paths: ["/recurring"], tab: false },
      { href: "/categories", icon: Shapes, label: "nav.categories", paths: ["/categories"], tab: false },
    ],
  },
  {
    items: [
      { href: "/import", icon: FolderInput, label: "nav.import", paths: ["/import"], tab: false },
      { href: "/settings", icon: Settings, label: "nav.settings", paths: ["/settings"], tab: false },
      { href: "/admin", icon: ShieldCheck, label: "nav.admin", paths: ["/admin"], tab: false },
    ],
  },
];

const under = (path: string, paths: string[]) =>
  paths.some((p) => path === p || (p !== "/" && path.startsWith(p + "/")));

/**
 * The signed-in app: an icon rail from md, a full sidebar from lg, a bottom tab bar on phones (Overview, Activity,
 * Budgets, Groups, the rest under More).
 */
export function Layout() {
  const { t } = useTranslation();
  const path = useLocation().pathname;
  const me = useMe();
  const online = useOnline();
  useStartup();
  const nav: AppShellGroup[] = groups.map((g) => ({
    items: g.items
      .filter((i) => i.href !== "/admin" || isAdmin(me))
      .map(({ paths, label, ...i }) => ({
        ...i,
        label: t(label),
        current: path === i.href,
        active: under(path, paths),
      })),
  }));
  // The page names the tab; a page swapped in takes the focus to its heading, as a page load would leave it at the
  // top, so screen readers say where they are and the keyboard starts there.
  const item = groups.flatMap((g) => g.items).find((i) => under(path, i.paths));
  useEffect(() => setTitle(item ? t(item.label) : ""), [item, t]);
  const main = useRef<HTMLDivElement>(null);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    focusHeading(main.current);
  }, [path]);
  return (
    <AppShell
      nav={nav}
      moreLabel={t("nav.more")}
      navLabel={t("nav.main")}
      skipLabel={t("nav.skip")}
      collapse="md"
      // Link, not NavLink: the shell sets aria-current itself, from `current` and `active`.
      renderLink={(item, children) => <Link to={item.href}>{children}</Link>}
      header={
        <span className="flex items-center gap-2 px-1 pt-1 font-heading text-lg font-semibold">
          <img src="/icon.svg" alt="" className="size-6 shrink-0 rounded-md" />
          <span className="group-data-[collapsible=icon]:hidden">kipitspend</span>
        </span>
      }
    >
      {/* Kept on screen so the change is read out; what the app showed stays, said to be maybe out of date. */}
      <p role="status" className="shrink-0 bg-muted text-center text-sm">
        {!online && <span className="block px-4 py-1.5">{t("errors.offlineStale")}</span>}
      </p>
      <div
        ref={main}
        className="mx-auto w-full max-w-6xl flex-1 px-4 pt-[max(1.5rem,env(safe-area-inset-top))] pb-8 lg:px-8 [&_h1]:outline-none"
      >
        <Outlet />
      </div>
      {/* The import's steps end with their own buttons, where this one would sit; a group adds to itself. */}
      {!under(path, ["/import"]) && !path.startsWith("/groups/") && <AddEntry floating />}
    </AppShell>
  );
}

/** A page's content; kept so the account and admin pages sit as the others do. */
export function Page({ children }: { children: ReactNode }) {
  return <div className="space-y-6">{children}</div>;
}
