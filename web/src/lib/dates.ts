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
