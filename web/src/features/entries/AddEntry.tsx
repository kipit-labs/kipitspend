import { Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";

import { EntrySheet } from "./EntrySheet";

/** The Add button: in a page's header from md, floating above the tab bar on phones (`floating`). */
export function AddEntry({ floating = false }: { floating?: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const button = floating ? (
    <Button
      size="icon"
      aria-label={t("entry.add")}
      className="fixed right-4 bottom-[calc(var(--tab-bar-height)+1rem)] z-30 size-14 rounded-full shadow-lg md:hidden"
    >
      <Plus className="size-6" />
    </Button>
  ) : (
    <Button className="max-md:hidden">
      <Plus />
      {t("entry.add")}
    </Button>
  );
  return <EntrySheet trigger={button} open={open} onOpenChange={setOpen} />;
}
