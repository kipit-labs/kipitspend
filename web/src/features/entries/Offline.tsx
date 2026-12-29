import { QueryClientProvider, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";

import { GroupEntrySheet } from "@/features/groups/GroupEntrySheet";
import { useGroup, useSpaces } from "@/features/groups/queries";
import { setSpace, type Space } from "@/lib/api";
import { openKept } from "@/lib/kept";

import { EntrySheet } from "./EntrySheet";
import { Waiting } from "./Waiting";

type Props = {
  /** Why the app isn't there: no connection, or the server doesn't answer. */
  message: string;
  retry: () => void;
  /** Whether the form is open: the app waits for it to close. */
  adding: boolean;
  onAdding: (open: boolean) => void;
};

/** The app opened with no connection: no figures, only adding entries from what lib/kept.ts kept, and those waiting. */
export function Offline(props: Props) {
  const qc = useQueryClient();
  const [kept] = useState(() => openKept(qc));
  return (
    <QueryClientProvider client={kept}>
      <Screen {...props} />
    </QueryClientProvider>
  );
}

function Screen({ message, retry, adding, onAdding }: Props) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  // The personal one, and the shared ones the person writes in and has opened here.
  const spaces = (useSpaces().data ?? []).filter(
    (s) => s.kind === "personal" || (s.role !== "viewer" && qc.getQueryData(["groups", s.id]) && qc.getQueryData(["groups", s.id, "categories"])),
  );
  const [picked, setPicked] = useState(() => localStorage.getItem("space"));
  const space = spaces.find((s) => s.id === picked) ?? spaces[0];
  if (!space) return null;
  setSpace(space.id); // before the form asks for its categories
  const name = (s: Space) => (s.kind === "personal" ? t("spaces.personal") : s.name);
  return (
    <main className="mx-auto flex min-h-svh max-w-xl flex-col justify-center gap-4 p-4">
      <div className="space-y-1 text-center">
        <p role="status">{message}</p>
        <p className="text-sm text-muted-foreground">{t("waiting.offlineHint")}</p>
      </div>
      {spaces.length > 1 && (
        <FloatingSelect
          label={t("waiting.space")}
          value={space.id}
          onValueChange={setPicked}
          options={spaces.map((s) => ({ value: s.id, label: name(s) }))}
        />
      )}
      <div className="flex justify-center gap-2">
        <Add key={space.id} space={space} open={adding} onOpenChange={onAdding} />
        <Button variant="outline" onClick={retry}>
          {t("common.retry")}
        </Button>
      </div>
      <Waiting space={space.id} />
    </main>
  );
}

function Add({ space, open, onOpenChange }: { space: Space; open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  const group = useGroup(space.id, space.kind !== "personal").data;
  const trigger = (
    <Button>
      <Plus />
      {t("entry.add")}
    </Button>
  );
  if (space.kind === "personal") return <EntrySheet trigger={trigger} open={open} onOpenChange={onOpenChange} />;
  return group && <GroupEntrySheet group={group} trigger={trigger} open={open} onOpenChange={onOpenChange} />;
}
