import { Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";

import type { Group } from "@/lib/api";

import { GroupEntrySheet } from "./GroupEntrySheet";

/** A shared space's Add button, as AddEntry: in the header from md, floating above the tab bar on phones (`floating`). */
export function AddGroupEntry({ group, floating = false }: { group: Group; floating?: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const button = floating ? (
    <Button
      size="icon"
      aria-label={t("groupEntry.add", { group: group.name })}
      className="fixed right-4 bottom-[calc(var(--tab-bar-height)+1rem)] z-30 size-14 rounded-full shadow-lg md:hidden"
    >
      <Plus className="size-6" />
    </Button>
  ) : (
    <Button className="max-md:hidden">
      <Plus />
      {t("groupEntry.addShort")}
    </Button>
  );
  return <GroupEntrySheet group={group} trigger={button} open={open} onOpenChange={setOpen} />;
}
