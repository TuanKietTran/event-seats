/** The pieces of a start time, for layouts that set them apart. */
export function dateParts(iso: string) {
  const d = new Date(iso);
  const part = (o: Intl.DateTimeFormatOptions) =>
    new Intl.DateTimeFormat(undefined, o).format(d);
  return {
    day: part({ day: "numeric" }),
    weekday: part({ weekday: "short" }),
    month: part({ month: "short" }),
    monthYear: part({ month: "long", year: "numeric" }),
    time: part({ hour: "numeric", minute: "2-digit" }),
  };
}
