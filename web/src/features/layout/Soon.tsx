import { Hammer } from "lucide-react";
import { useTranslation } from "react-i18next";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";

// shortcut: one placeholder for the pages the next phases build (docs/design.md, Build order); each phase replaces its own.
/** A page of the shell not built yet: its title and a note. */
export function Soon({ title }: { title: string }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      <PageHeader title={t(title)} />
      <EmptyState icon={Hammer} title={t("soon.title")} description={t("soon.description")} />
    </div>
  );
}
