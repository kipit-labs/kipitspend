import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Ellipsis, UserPlus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@kipit-labs/kipitidy/dropdown-menu";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kipit-labs/kipitidy/select";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { api, ROLES, type Group, type Member, type MemberInput, type Role } from "@/lib/api";
import { useMe } from "@/lib/auth";

import { AddPerson } from "./AddPerson";
import { FormSheet } from "./FormSheet";
import { MemberAvatar } from "./MemberAvatar";
import { refreshGroup, useGroup, useRole } from "./queries";
import { ShareLinks } from "./ShareLinks";
import { SpaceBar } from "./SpaceBar";

/** Who is in a shared space, their roles and parts, and its share links. Its owners change them, each at once; the
 * others read who is there. */
export function SpaceMembers() {
  const { t } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  const g = useGroup(useParams().space!).data;
  const { isOwner } = useRole(g?.members);
  const [adding, setAdding] = useState(false);
  const [parting, setParting] = useState<Member>();
  const done = () => {
    refreshGroup(qc);
    setAdding(false);
    setParting(undefined);
  };
  const add = useMutation({ mutationFn: (m: MemberInput) => api.addMember(g!.id, m), onSuccess: done });
  const update = useMutation({ mutationFn: ({ id, m }: { id: string; m: MemberInput }) => api.updateMember(g!.id, id, m), onSuccess: done });
  const remove = useMutation({ mutationFn: (id: string) => api.removeMember(g!.id, id), onSuccess: done });
  if (!g) return <SpaceBar page={t("space.members")} />;
  const total = g.members.reduce((n, m) => n + m.weight, 0);
  const part = (m: Member) => t("space.part", { count: m.weight, total });
  return (
    <>
      <SpaceBar
        group={g}
        page={t("space.members")}
        actions={
          isOwner && (
            <Button onClick={() => setAdding(true)}>
              <UserPlus />
              {t("space.addSomeone")}
            </Button>
          )
        }
      />
      <PageBody className="mx-auto w-full max-w-3xl space-y-8">
        <SettingsGroup title={t("space.members")} description={t("space.membersHint")}>
          <ul aria-label={t("space.members")} className="divide-y">
            {g.members.map((m) => (
              <li key={m.id} className="flex items-center gap-3 py-2.5 first:pt-0 last:pb-0">
                <MemberAvatar member={m} className="size-8" />
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{m.userId === me.id ? t("space.nameYou", { name: m.name }) : m.name}</p>
                  <p className="text-xs text-muted-foreground">{m.userId ? part(m) : t("space.guestPart", { part: part(m) })}</p>
                </div>
                {m.role &&
                  (isOwner ? (
                    <Select value={m.role} onValueChange={(role) => update.mutate({ id: m.id, m: { role: role as Role } })}>
                      <SelectTrigger size="sm" aria-label={t("groups.roleOf", { name: m.name })}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {ROLES.map((r) => (
                          <SelectItem key={r} value={r}>
                            {t(`roles.${r}`)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : (
                    <span className="text-muted-foreground">{t(`roles.${m.role}`)}</span>
                  ))}
                {isOwner && (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant="ghost" size="icon-sm" aria-label={t("space.actionsFor", { name: m.name })}>
                        <Ellipsis />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onSelect={() => setParting(m)}>{t("space.changePart")}</DropdownMenuItem>
                      {m.userId !== me.id && (
                        <DropdownMenuItem variant="destructive" onSelect={() => remove.mutate(m.id)}>
                          {t("space.remove")}
                        </DropdownMenuItem>
                      )}
                    </DropdownMenuContent>
                  </DropdownMenu>
                )}
              </li>
            ))}
          </ul>
        </SettingsGroup>
        {isOwner && <ShareLinks group={g} />}
        <FormSheet title={t("space.addSomeone")} description={t("space.addHint")} open={adding} onOpenChange={setAdding}>
          <AddForm group={g} pending={add.isPending} onAdd={add.mutate} />
        </FormSheet>
        <FormSheet title={t("space.changePart")} description={t("space.membersHint")} open={!!parting} onOpenChange={() => setParting(undefined)}>
          {parting && <PartForm member={parting} pending={update.isPending} onSave={(weight) => update.mutate({ id: parting.id, m: { weight } })} />}
        </FormSheet>
      </PageBody>
    </>
  );
}

/** Someone with an account, added as they are picked, or a guest by their name. */
function AddForm({ group: g, pending, onAdd }: { group: Group; pending: boolean; onAdd: (m: MemberInput) => void }) {
  const { t } = useTranslation();
  const [guest, setGuest] = useState("");
  return (
    <FormSheet.Form pending={pending} submit={t("groups.addGuest")} onSubmit={() => guest.trim() && onAdd({ name: guest.trim() })}>
      <AddPerson taken={g.members.map((m) => m.userId)} onAdd={(p) => onAdd({ userId: p.id })} />
      <FloatingInput label={t("groups.guestName")} required maxLength={60} autoComplete="off" value={guest} onChange={(e) => setGuest(e.target.value)} />
    </FormSheet.Form>
  );
}

function PartForm({ member: m, pending, onSave }: { member: Member; pending: boolean; onSave: (weight: number) => void }) {
  const { t } = useTranslation();
  const [weight, setWeight] = useState(String(m.weight));
  return (
    <FormSheet.Form pending={pending} onSubmit={() => onSave(Number(weight))}>
      <FloatingInput
        label={t("groups.partOf", { name: m.name })}
        type="number"
        required
        min={1}
        max={100}
        inputMode="numeric"
        autoComplete="off"
        value={weight}
        onChange={(e) => setWeight(e.target.value)}
      />
    </FormSheet.Form>
  );
}
