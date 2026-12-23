import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";

import type { Person } from "@/lib/api";
import { authQuery } from "@/lib/auth";

import { MemberAvatar } from "./MemberAvatar";
import { usePeople } from "./queries";

/** Picks someone to add to a space, but those in taken. Connected to kipitid they are the person's friends: with none
 * to pick, or none here yet, it says so. Elsewhere they are everyone, and it is hidden with nobody left. */
export function AddPerson({ taken, onAdd }: { taken: (string | undefined)[]; onAdd: (p: Person) => void }) {
  const { t } = useTranslation();
  const friends = !!useQuery(authQuery).data?.account;
  const { data } = usePeople();
  const hint = (text: string) => (
    <p role="status" className="text-sm text-muted-foreground">
      {text}
    </p>
  );
  if (!data) return null;
  if (data === "loading") return hint(t("groups.friendsLoading"));
  const left = data.filter((p) => !taken.includes(p.id));
  if (left.length === 0) return friends ? hint(t("groups.noFriends")) : null;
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
