import { CalendarClock } from "lucide-react";

import { formatDay, latestShipDate, type PublicPreorder } from "@/lib/preorder";
import { cn } from "@/lib/utils";

/** One-line pre-order tag for product cards. Renders nothing otherwise. */
export function PreorderTag({
  preorder,
  className,
}: {
  preorder?: PublicPreorder;
  className?: string;
}) {
  if (!preorder) return null;
  return (
    <span
      className={cn(
        "mt-1 inline-block w-fit rounded-md px-1.5 py-0.5 text-[11px] font-medium leading-snug",
        preorder.closed
          ? "bg-neutral-100 text-neutral-600"
          : "bg-brand-50 text-brand-700",
        className,
      )}
    >
      {preorder.closed
        ? "Pre-order ditutup"
        : `Pre-order, kirim ${formatDay(preorder.ship_date, "short")}`}
    </span>
  );
}

/** Full terms of a pre-order, for the product page and order forms. */
export function PreorderInfo({
  preorder,
  className,
}: {
  preorder?: PublicPreorder;
  className?: string;
}) {
  if (!preorder) return null;
  return (
    <div
      className={cn(
        "flex items-start gap-2.5 rounded-lg border p-3 text-sm",
        preorder.closed
          ? "border-neutral-200 bg-neutral-50 text-neutral-700"
          : "border-brand-200 bg-brand-50 text-neutral-800",
        className,
      )}
    >
      <CalendarClock
        className={cn(
          "mt-0.5 size-4 shrink-0",
          preorder.closed ? "text-neutral-500" : "text-brand-600",
        )}
        aria-hidden
      />
      {preorder.closed ? (
        <p>
          <strong>Pre-order sudah ditutup.</strong> Pesanan terakhir diterima{" "}
          {formatDay(preorder.close_date)}.
        </p>
      ) : (
        <p>
          <strong>Pre-order, dikirim mulai {formatDay(preorder.ship_date)}.</strong>{" "}
          Pesan paling lambat {formatDay(preorder.close_date)}.
        </p>
      )}
    </div>
  );
}

/**
 * Cart and checkout notice: when the parcel leaves. A cart mixing pre-order
 * and ready items ships as one parcel, so the buyer is told the ready items
 * wait too.
 */
export function PreorderCartNotice({
  items,
}: {
  items: readonly { preorder_ship_date?: string; product_type: string }[];
}) {
  const shipDate = latestShipDate(items);
  if (!shipDate) return null;
  const waits = items.some(
    (it) =>
      it.product_type === "physical" && it.preorder_ship_date !== shipDate,
  );
  return (
    <div
      role="status"
      className="flex items-start gap-3 rounded-lg border border-brand-200 bg-brand-50 p-4 text-sm text-neutral-800"
    >
      <CalendarClock className="mt-0.5 size-5 shrink-0 text-brand-600" aria-hidden />
      <div>
        <p className="font-semibold">
          Pesanan pre-order, dikirim mulai {formatDay(shipDate)}
        </p>
        {waits && (
          <p className="mt-0.5 text-neutral-700">
            Semua barang di pesanan ini dikirim bersamaan di tanggal itu,
            ongkirnya cukup sekali. Kalau ada barang yang kamu butuh lebih
            cepat, pesan terpisah.
          </p>
        )}
      </div>
    </div>
  );
}
