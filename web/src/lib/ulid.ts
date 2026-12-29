const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

/** A ULID, as the server's ids: 48 bits of milliseconds then 80 random bits, in Crockford base 32. */
export function ulid(now = Date.now()): string {
  let time = "";
  for (let t = now, i = 0; i < 10; i++, t = Math.floor(t / 32)) time = alphabet[t % 32] + time;
  // 16 random bytes, 5 bits used of each: 80 bits.
  return time + Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => alphabet[b % 32]).join("");
}
