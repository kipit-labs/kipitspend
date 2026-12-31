import { Plus, User } from "lucide-react";
import { createElement } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
import { SidebarSwitcher } from "@kipit-labs/kipitidy/sidebar-switcher";

import type { Space } from "@/lib/api";

import { kindIcon, sharedIn, useSpaces } from "./queries";

const icon = (s: Space) => (s.kind === "personal" ? User : kindIcon[s.kind]);

/** Which space the app is in, and the way to the others: under the brand in the sidebar, at the top of More on phones.
 * A shared space's pages are under /spaces/:id, opening on its ledger; the others are the personal space's. onNew opens
 * New space, kept out of the More sheet, which goes as it opens. */
export function Switcher({ onNew }: { onNew: () => void }) {
  const { t } = useTranslation();
  const query = useSpaces();
  const spaces = query.data ?? [];
  // On phones the switcher sits in the More sheet: picking a space closes it, as a nav link does.
  const { setOpenMobile } = useSidebar();
  const id = sharedIn(useLocation().pathname);
  const current = id ? spaces.find((s) => s.id === id) : spaces[0];
  const name = (s: Space) => (s.kind === "personal" ? t("spaces.personal") : s.name);
  const href = (s: Space) => (s.kind === "personal" ? "/" : `/spaces/${s.id}`);
  return (
    <SidebarSwitcher
      icon={current ? icon(current) : User}
      name={current ? name(current) : ""}
      label={t("spaces.switch", { name: current ? name(current) : "" })}
      // Someone may have added the person to a space meanwhile: opened, it asks again.
      onOpenChange={(open) => open && void query.refetch()}
    >
      {spaces.filter((s) => !s.waiting || s === current).map((s) => (
        <DropdownMenuItem key={s.id} asChild onSelect={() => setOpenMobile(false)}>
          <Link to={href(s)} aria-current={s.id === current?.id ? "page" : undefined}>
            {createElement(icon(s), { "aria-hidden": true })}
            <span className="min-w-0 flex-1 truncate">{name(s)}</span>
            {s.kind !== "personal" && <span className="text-xs text-muted-foreground">{t(`roles.${s.role}`)}</span>}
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
    </SidebarSwitcher>
  );
}
