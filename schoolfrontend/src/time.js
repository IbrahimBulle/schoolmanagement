// Kenyan time helpers. All timestamps are shown in Africa/Nairobi (EAT, UTC+3)
// no matter what time zone the browser or server uses.
const KENYA_TIME_ZONE = "Africa/Nairobi";

const dateTimeFormatter = new Intl.DateTimeFormat("en-GB", {
  timeZone: KENYA_TIME_ZONE,
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hourCycle: "h23",
});

const dateFormatter = new Intl.DateTimeFormat("en-GB", {
  timeZone: KENYA_TIME_ZONE,
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
});

function toDate(value) {
  if (value === undefined || value === null || value === "") return null;
  const date = value instanceof Date ? value : new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

function toParts(formatter, date) {
  const parts = {};
  for (const part of formatter.formatToParts(date)) parts[part.type] = part.value;
  return parts;
}

export function formatKenyaDate(value, fallback = "—") {
  const date = toDate(value);
  if (!date) return fallback;
  const p = toParts(dateFormatter, date);
  return `${p.year}-${p.month}-${p.day}`;
}

export function formatKenyaDateTime(value, { seconds = true, fallback = "—" } = {}) {
  const date = toDate(value);
  if (!date) return fallback;
  const p = toParts(dateTimeFormatter, date);
  const time = `${p.hour}:${p.minute}${seconds ? `:${p.second}` : ""}`;
  return `${p.year}-${p.month}-${p.day} ${time}`;
}
