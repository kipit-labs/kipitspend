import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { useFocusBack } from "@/lib/focusBack";

/** A small form of a space's Members and Settings pages, in a dialog; its fields start anew each time it opens. */
export function FormSheet({ title, description, open, onOpenChange, children }: { title: string; description?: string; open: boolean; onOpenChange: (o: boolean) => void; children: ReactNode }) {
  const focusBack = useFocusBack(open);
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent onCloseAutoFocus={focusBack} {...(!description && { "aria-describedby": undefined })}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{title}</ResponsiveSheetTitle>
          {description && <ResponsiveSheetDescription>{description}</ResponsiveSheetDescription>}
        </ResponsiveSheetHeader>
        {open && children}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

FormSheet.Form = function Form({ pending, submit, onSubmit, children }: { pending: boolean; submit?: string; onSubmit: () => void; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      <div className="space-y-4 px-4 pb-4">{children}</div>
      <ResponsiveSheetFooter>
        <Button type="submit" loading={pending}>
          {submit ?? t("entry.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
};
