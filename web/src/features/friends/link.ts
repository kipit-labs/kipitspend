/** The page of a person to befriend, which is also the link they share. */
export const friendPath = (person: string) => `/friends/${person}`;

/** The account id, a ULID, in a pasted link or on its own. */
export const idIn = (text: string) => text.match(/[0-9A-HJKMNP-TV-Z]{26}/i)?.[0].toUpperCase();
