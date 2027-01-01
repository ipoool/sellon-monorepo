/** Pre-order window of a product, as the public storefront returns it. */
export type PublicPreorder = {
  /** Last day orders are taken, YYYY-MM-DD (WIB, inclusive). */
  close_date: string;
  /** First day the parcel can leave, YYYY-MM-DD. */
  ship_date: string;
  closed: boolean;
};

/** "2027-03-01" → "1 Maret 2027". Calendar day, so no timezone shift. */
export function formatDay(day: string, month: "long" | "short" = "long"): string {
  return new Date(`${day}T00:00:00Z`).toLocaleDateString("id-ID", {
    day: "numeric",
    month,
    year: "numeric",
    timeZone: "UTC",
  });
}

/** How an order's ship date reads; "" when it has none. */
export function shipDateLabel(o: {
  ship_date?: string;
  ship_date_chosen?: boolean;
}): string {
  if (!o.ship_date) return "";
  return o.ship_date_chosen
    ? `Tanggal kirim ${formatDay(o.ship_date)}`
    : `Pre-order, dikirim mulai ${formatDay(o.ship_date)}`;
}

/** The latest of the lines' ship dates, "" when nothing is on pre-order. */
export function latestShipDate(
  lines: readonly { preorder_ship_date?: string }[],
): string {
  // YYYY-MM-DD sorts as text.
  return lines.reduce(
    (max, l) => ((l.preorder_ship_date ?? "") > max ? l.preorder_ship_date! : max),
    "",
  );
}
