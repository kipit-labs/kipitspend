import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useParams } from "react-router";
import { toast } from "sonner";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import { Section } from "@kipit-labs/kipitidy/section";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { BlockButton, ConnectionsList, FriendButton, useProfile } from "@kipit-labs/social";

import { TopBar } from "@/features/layout/TopBar";
import { ApiError, pictureOf } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { friendPath, idIn } from "./link";

/** Connected to kipitid: a friend's link to paste, one's friends, requests and blocked people, and one's own link.
 * Opened by someone's link, that person first. */
export function Friends() {
  const { t } = useTranslation();
  const { person = "" } = useParams();
  if (!useFriendsOn()) return <Navigate to="/" replace />;
  return (
    <>
      <TopBar crumbs={[{ label: t("nav.friends") }]} />
      <PageBody className="max-w-3xl">
        <AddFriend key={person} link={person} />
        <ConnectionsList />
        <MyLink />
      </PageBody>
    </>
  );
}

function MyLink() {
  const { t } = useTranslation();
  const me = useMe();
  return (
    <Section title={t("friends.linkTitle")} description={t("friends.linkDescription")}>
      <CopyField value={location.origin + friendPath(me.id)} label={t("friends.copy")} onCopy={() => toast.success(t("friends.copied"))} />
    </Section>
  );
}

/** Finds a person by the link they sent. */
function AddFriend({ link }: { link: string }) {
  const { t } = useTranslation();
  const [input, setInput] = useState(link && location.origin + friendPath(link));
  return (
    <Section title={t("friends.addTitle")} description={t("friends.addDescription")}>
      <FloatingInput label={t("friends.linkLabel")} value={input} onChange={(e) => setInput(e.target.value)} spellCheck={false} autoComplete="off" />
      {input.trim() && <Found id={idIn(input)} />}
    </Section>
  );
}

function Found({ id }: { id?: string }) {
  const { t } = useTranslation();
  const own = useMe().id === id;
  const q = useProfile(own ? undefined : id);
  const note = !id
    ? t("friends.notALink")
    : own
      ? t("friends.you")
      : q.isError && (q.error instanceof ApiError && q.error.status === 404 ? t("friends.notFound") : errorMessage(q.error));
  if (note)
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {note}
      </p>
    );
  if (!q.data) return <Loading />;
  const { user, relation } = q.data;
  return (
    <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-2">
      <PersonRow person={user} src={pictureOf(user)} className="min-w-0 flex-[1_1_12rem]" />
      <div className="flex flex-wrap justify-end gap-2">
        <FriendButton person={user} relation={relation} />
        <BlockButton person={user} relation={relation} />
      </div>
    </div>
  );
}
