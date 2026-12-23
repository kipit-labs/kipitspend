import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { ResponsiveSheetClose } from "@kipit-labs/kipitidy/responsive-sheet";

import type { Person } from "@/lib/api";
import { useFriendsOn } from "@/lib/auth";

import { MemberAvatar } from "./MemberAvatar";
import { usePeople } from "./queries";

/** In a sheet, picks someone to add to a space, but those in taken. Connected to kipitid they are the person's friends:
 * with none to pick, it leads to the Friends page. Elsewhere they are everyone, and it is hidden with nobody left. */
export function AddPerson({ taken, onAdd }: { taken: (string | undefined)[]; onAdd: (p: Person) => void }) {
  const { t } = useTranslation();
  const friends = useFriendsOn();
  const { data } = usePeople();
  const hint = (text: ReactNode) => (
    <p role="status" className="text-sm text-muted-foreground">
      {text}
    </p>
  );
  if (!data) return null;
  if (data === "loading") return hint(t("groups.friendsLoading"));
  const left = data.filter((p) => !taken.includes(p.id));
  if (left.length === 0)
    return friends
      ? hint(
          <>
            {t("groups.noFriends")}{" "}
            <ResponsiveSheetClose asChild>
              <Link to="/friends" className="font-medium text-primary underline underline-offset-4">
                {t("groups.findFriends")}
              </Link>
            </ResponsiveSheetClose>
          </>,
        )
      : null;
  return (
    <FloatingSelect
      label={t(friends ? "groups.addFriend" : "groups.addPerson")}
      value=""
      onValueChange={(id) => onAdd(left.find((p) => p.id === id)!)}
      options={left.map((p) => ({
        value: p.id,
        label: (
          <span className="flex min-w-0 items-center gap-2">
            <MemberAvatar member={p} />
            <span className="min-w-0 break-words">{p.name}</span>
          </span>
        ),
      }))}
    />
  );
}
