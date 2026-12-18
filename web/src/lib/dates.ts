// Calendar dates (YYYY-MM-DD) and months (YYYY-MM) in the person's time zone: the browser's.

const pad = (n: number) => String(n).padStart(2, "0");

/** The date of d in the browser's time zone. */
export const isoDate = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

export const today = () => isoDate(new Date());

export const thisMonth = () => today().slice(0, 7);

/** month moved by n months. */
export function addMonths(month: string, n: number): string {
  const [y, m] = month.split("-").map(Number);
  const d = new Date(y, m - 1 + n, 1);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}`;
}

/** A date or a month as a local Date, at noon: formatting it never slips a day. */
const local = (s: string) => {
  const [y, m, d = 1] = s.split("-").map(Number);
  return new Date(y, m - 1, d, 12);
};

export const formatDate = (date: string, language: string, options: Intl.DateTimeFormatOptions = { dateStyle: "medium" }) =>
  new Intl.DateTimeFormat(language, options).format(local(date));

export const formatMonth = (month: string, language: string, short = false) =>
  new Intl.DateTimeFormat(language, short ? { month: "short" } : { month: "long", year: "numeric" }).format(local(month));

/** The days of month from today on, today included: all of them for a month to come, none for one gone. */
export function daysLeft(month: string, todayDate = today()): number {
  const [y, m] = month.split("-").map(Number);
  const days = new Date(y, m, 0).getDate();
  const now = todayDate.slice(0, 7);
  if (month < now) return 0;
  if (month > now) return days;
  return days - Number(todayDate.slice(8)) + 1;
}

/** How a file writes its dates: year first, day first or month first, with "-", "/" or "." between. */
export type DateFormat = "ymd" | "dmy" | "mdy";
export const DATE_FORMATS: DateFormat[] = ["ymd", "dmy", "mdy"];

/** s ("02/11/2026", "2026-11-02 10:00") in format as YYYY-MM-DD, or null when it isn't a real date in it. */
export function parseDate(s: string, format: DateFormat): string | null {
  const m = /^(\d{1,4})[-/.](\d{1,2})[-/.](\d{1,4})(?:[ T].*)?$/.exec(s.trim());
  if (!m) return null;
  const [a, b, c] = [m[1], m[2], m[3]];
  const [y, mo, d] = format === "ymd" ? [a, b, c] : format === "dmy" ? [c, b, a] : [c, a, b];
  if (y.length !== 4) return null;
  const iso = `${y}-${mo.padStart(2, "0")}-${d.padStart(2, "0")}`;
  const t = new Date(`${iso}T00:00:00Z`);
  return !Number.isNaN(t.getTime()) && t.toISOString().slice(0, 10) === iso ? iso : null;
}

/** The formats every non-blank cell reads in: more than one when the file doesn't tell day-first from month-first. */
export const dateFormatsOf = (cells: string[]) =>
  DATE_FORMATS.filter((f) => cells.every((c) => c.trim() === "" || parseDate(c, f) !== null));
