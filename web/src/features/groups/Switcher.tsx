import { ChevronsUpDown, Plus, User } from "lucide-react";
import { createElement } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";

import type { Space } from "@/lib/api";

import { kindIcon, useSpaces } from "./queries";

const icon = (s: Space) => (s.kind === "personal" ? User : kindIcon[s.kind]);

/** Which space the app is in, and the way to the others: the sidebar's header, the top of More on phones. A shared
 * space is its own page (/spaces/:id); every other page is the personal space's. onNew opens New space, kept out of
 * the More sheet, which goes as it opens. */
export function Switcher({ onNew }: { onNew: () => void }) {
  const { t } = useTranslation();
  const query = useSpaces();
  const spaces = query.data ?? [];
  const path = useLocation().pathname;
  // On phones the switcher sits in the More sheet: picking a space closes it, as a nav link does.
  const { setOpenMobile } = useSidebar();
  const name = (s: Space) =>
    s.kind === "personal" ? t("spaces.personal") : s.name;
  const href = (s: Space) => (s.kind === "personal" ? "/" : `/spaces/${s.id}`);
  const current =
    spaces.find((s) => s.kind !== "personal" && path === href(s)) ?? spaces[0];
  return (
    // Someone may have added the person to a space meanwhile: opened, it asks again.
    <DropdownMenu onOpenChange={(open) => open && void query.refetch()}>
      <DropdownMenuTrigger
        aria-label={t("spaces.switch", { name: current ? name(current) : "" })}
        className="flex w-full items-center gap-2 rounded-md p-1 text-left hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
      >
        <img src="/icon.svg" alt="" className="size-6 shrink-0 rounded-md" />
        <span className="min-w-0 flex-1 group-data-[collapsible=icon]:hidden">
          <span className="block font-heading text-sm leading-tight font-semibold">
            kipitspend
          </span>
          <span className="block truncate text-xs text-muted-foreground">
            {current && name(current)}
          </span>
        </span>
        <ChevronsUpDown
          className="size-4 shrink-0 text-muted-foreground group-data-[collapsible=icon]:hidden"
          aria-hidden
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="min-w-56">
        {spaces.map((s) => (
          <DropdownMenuItem
            key={s.id}
            asChild
            onSelect={() => setOpenMobile(false)}
          >
            <Link
              to={href(s)}
              aria-current={s.id === current?.id ? "page" : undefined}
            >
              {createElement(icon(s), { "aria-hidden": true })}
              <span className="min-w-0 flex-1 truncate">{name(s)}</span>
              {s.kind !== "personal" && (
                <span className="text-xs text-muted-foreground">
                  {t(`roles.${s.role}`)}
                </span>
              )}
            </Link>
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={() => {
            setOpenMobile(false);
            onNew();
          }}
        >
          <Plus aria-hidden />
          {t("spaces.new")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
