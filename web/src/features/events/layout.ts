import type { EventKind, EventLayout, RowLabel } from "./types";

const DEFAULT_SEATS_PER_ROW = 8;
const DEFAULT_ROW_LABELS: RowLabel = "letters";

export function resolveLayout(event: {
  kind?: EventKind | null;
  seats_per_row?: number | null;
  row_labels?: RowLabel | null;
  aisle_after?: number | null;
}): EventLayout {
  const seatsPerRow = event.seats_per_row;
  return {
    seats_per_row:
      typeof seatsPerRow === "number" && seatsPerRow >= 1
        ? seatsPerRow
        : DEFAULT_SEATS_PER_ROW,
    row_labels:
      event.row_labels === "numbers" || event.row_labels === "letters"
        ? event.row_labels
        : DEFAULT_ROW_LABELS,
    aisle_after:
      typeof event.aisle_after === "number" && event.aisle_after >= 0
        ? event.aisle_after
        : 0,
  };
}

/** Row name in letters: A..Z, then AA, AB, ... */
function rowLetters(row: number): string {
  let name = "";
  for (let r = row + 1; r > 0; r = Math.floor((r - 1) / 26)) {
    name = String.fromCharCode(65 + ((r - 1) % 26)) + name;
  }
  return name;
}

/**
 * Label of the n-th seat (1-based), row by row. Must stay in step with
 * seatLabel in api/internal/registration/seats.go.
 */
export function seatLabel(n: number, layout: EventLayout): string {
  const row = Math.floor((n - 1) / layout.seats_per_row);
  const position = ((n - 1) % layout.seats_per_row) + 1;
  return layout.row_labels === "numbers"
    ? `${row + 1}-${position}`
    : `${rowLetters(row)}${position}`;
}

/**
 * Row grouping for a seat map: how many seats each row holds up to the
 * capacity, so callers can lay the tiles out in rows with the same shape.
 */
export function rowsFor(
  confirmedCount: number,
  capacity: number,
  seatsPerRow: number,
): { taken: number; free: number; total: number }[] {
  const perRow = Math.max(1, seatsPerRow);
  const rowCount = Math.ceil(Math.max(capacity, confirmedCount) / perRow);
  const rows: { taken: number; free: number; total: number }[] = [];
  let placed = 0;
  for (let r = 0; r < rowCount; r += 1) {
    const total = Math.min(perRow, capacity - placed);
    if (total <= 0) break;
    const taken = Math.min(total, Math.max(0, confirmedCount - placed));
    placed += total;
    rows.push({ taken, free: total - taken, total });
  }
  return rows;
}