// WIB (UTC+07:00, no daylight saving) helpers for the search screen (Req 8).
// The browser may run in any time zone, so nothing here uses the local zone.

const WIB = "Asia/Jakarta";

/** Today's date in WIB as yyyy-mm-dd. A time typed without a date means this date (Req 9.2). */
export function todayWib(now: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: WIB, year: "numeric", month: "2-digit", day: "2-digit" }).format(now);
}

/** "2026-11-20" and "15:00:33" (or "15:00") to "2026-11-20T15:00:33+07:00". */
export function toWibIso(date: string, time: string): string {
  const t = /^\d{2}:\d{2}$/.test(time) ? time + ":00" : time;
  return `${date}T${t}+07:00`;
}

/** The date and time parts of a WIB ISO string, taken from the text so the browser zone cannot shift them. */
export function splitWibIso(iso: string): { date: string; time: string } {
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}(?::\d{2})?)/.exec(iso);
  return m ? { date: m[1], time: m[2] } : { date: "", time: "" };
}

const dayFmt = new Intl.DateTimeFormat("en-GB", { timeZone: WIB, day: "2-digit", month: "short", year: "numeric" });
const clockFmt = new Intl.DateTimeFormat("en-GB", { timeZone: WIB, hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });

/** "20 Nov 2026 15:00:33 WIB" for any ISO timestamp (UTC or any offset). */
export function formatWib(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return `${dayFmt.format(d)} ${clockFmt.format(d)} WIB`;
}

/** Time of day only, "15:00:33", for a result line. The date is in the window above the list. */
export function clockWib(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : clockFmt.format(d);
}

/** "20 Nov 2026 14:55:33 to 15:05:33 WIB", or both dates when the window crosses midnight. */
export function formatWindow(from: string, to: string): string {
  const a = new Date(from);
  const b = new Date(to);
  if (Number.isNaN(a.getTime()) || Number.isNaN(b.getTime())) return `${from} to ${to}`;
  if (dayFmt.format(a) === dayFmt.format(b)) return `${dayFmt.format(a)} ${clockFmt.format(a)} to ${clockFmt.format(b)} WIB`;
  return `${formatWib(from)} to ${formatWib(to)}`;
}

/** The window made twice as long around its middle, for "widen the window" (Req 14.2). Returns WIB ISO strings. */
export function widen(from: string, to: string): { from: string; to: string } {
  const a = new Date(from).getTime();
  const b = new Date(to).getTime();
  const half = (b - a) / 2;
  return { from: toWibFromMs(a - half), to: toWibFromMs(b + half) };
}

function toWibFromMs(ms: number): string {
  // WIB has no daylight saving, so a fixed +7 h shift is exact.
  const shifted = new Date(ms + 7 * 3600 * 1000).toISOString(); // "2026-11-20T15:00:33.000Z" read as WIB wall clock
  return shifted.replace(/\.\d{3}Z$/, "") + "+07:00";
}
