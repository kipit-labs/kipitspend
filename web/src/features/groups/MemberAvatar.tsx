import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";

import { pictureOf } from "@/lib/api";

/** A member's picture, beside their name, which says who it is. A guest has the generated avatar, and so has everyone on
 * a share link, which has no account ids. */
export function MemberAvatar({ member: m, className = "size-6" }: { member: { id: string; userId?: string; picture?: string; avatarId?: string }; className?: string }) {
  const person = { id: m.userId ?? m.id, picture: m.picture, avatarId: m.avatarId }; // no name: it would be the picture's title too
  return <PersonAvatar aria-hidden person={person} src={pictureOf(person)} className={className} />;
}
