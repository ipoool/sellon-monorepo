import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, CheckCircle2, CalendarClock, Clock, Info, MessageCircle } from "lucide-react";

import { Container } from "@/components/layout/container";
import { Badge } from "@/components/ui/badge";
import { BuyerPaymentPanel } from "@/components/storefront/buyer-payment-panel";
import { PaymentExpiryNotice } from "@/components/storefront/payment-expiry-notice";
import { MetaPurchaseTracker } from "@/components/storefront/meta-purchase-tracker";
import { SalesPageTrackers } from "@/components/sales-page/sales-page-trackers";
import { headers } from "next/headers";
import { shipDateLabel } from "@/lib/preorder";
import { formatRupiah, formatDateTimeID } from "@/lib/format";
import { waLink } from "@/lib/whatsapp";

const apiBase =
  process.env.API_INTERNAL_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  "http://localhost:8080";

type BuyerOrderItem = {
  product_id?: string;
  product_name: string;
  variant_name: string;
  unit_price_cents: number;
  quantity: number;
  subtotal_cents: number;
  // Chosen modifier options ("Topping: Boba +Rp 5.000"). The public order DTO
  // does not send these yet — guarded so it renders the moment it does.
  options?: {
    group_name?: string;
    option_name: string;
    price_delta_cents?: number;
  }[];
};

type BuyerOrder = {
  id: string;
  order_number: string;
  status: string;
  payment_status: string;
  payment_method: string;
  subtotal_cents: number;
  shipping_cents: number;
  discount_cents: number;
  tax_cents?: number;
  tax_bps?: number;
  tax_inclusive?: boolean;
  promo_code: string;
  total_cents: number;
  courier: string;
  tracking_number: string;
  customer_name: string;
  customer_whatsapp: string;
  customer_address: string;
  customer_city: string;
  payment_url: string;
  payment_proof_url?: string;
  is_preorder?: boolean;
  ship_date?: string;
  ship_date_chosen?: boolean;
  created_at: string;
  // Absolute auto-cancel deadline (created_at + ORDER_EXPIRY_HOURS); empty unless
  // the order is still expirable (unpaid, no proof, worker enabled).
  payment_expires_at?: string;
  items: BuyerOrderItem[];
};

type PublicBank = {
  bank_name: string;
  holder_name: string;
  account_no: string;
  is_primary: boolean;
  qris_url: string;
};

type Resp = {
  store: { slug: string; name: string; whatsapp_number: string };
  order: BuyerOrder;
  bank_accounts: PublicBank[];
  // Set when the order came from a Halaman Jualan with its own trackers, so
  // the purchase reaches the same TikTok / GA4 / GTM the page loaded.
  sales_page_trackers?: {
    tiktok_pixel_id: string;
    ga4_measurement_id: string;
    gtm_container_id: string;
    custom_domain: string;
  } | null;
};

async function fetchOrder(slug: string, num: string): Promise<Resp | null> {
  // Relay who is asking: this request leaves from our own server, so without
  // these every buyer would share one rate-limit bucket.
  const incoming = await headers();
  const relayed: Record<string, string> = {};
  for (const name of ["x-forwarded-for", "cf-connecting-ip"]) {
    const value = incoming.get(name);
    if (value) relayed[name] = value;
  }
  try {
    const res = await fetch(
      `${apiBase}/api/v1/storefront/${slug}/orders/${num}`,
      { cache: "no-store", headers: relayed },
    );
    if (!res.ok) return null;
    return (await res.json()) as Resp;
  } catch {
    return null;
  }
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string; orderNumber: string }>;
}): Promise<Metadata> {
  const { orderNumber } = await params;
  return {
    title: `Pesanan ${orderNumber}`,
    robots: { index: false, follow: false },
  };
}

const statusBadge: Record<string, { variant: "success" | "warning" | "default" | "brand"; label: string }> = {
  pending: { variant: "warning", label: "Menunggu Konfirmasi" },
  confirmed: { variant: "brand", label: "Dikonfirmasi Penjual" },
  processing: { variant: "brand", label: "Sedang Diproses" },
  shipped: { variant: "brand", label: "Sudah Dikirim" },
  completed: { variant: "success", label: "Selesai" },
  cancelled: { variant: "default", label: "Dibatalkan" },
};

const paymentBadge: Record<string, { variant: "success" | "warning" | "default"; label: string }> = {
  unpaid: { variant: "default", label: "Belum Bayar" },
  pending: { variant: "warning", label: "Menunggu Verifikasi" },
  paid: { variant: "success", label: "Lunas" },
  failed: { variant: "default", label: "Gagal" },
  refunded: { variant: "default", label: "Refund" },
};

export default async function BuyerOrderPage({
  params,
  searchParams,
}: {
  params: Promise<{ slug: string; orderNumber: string }>;
  searchParams: Promise<{ updated?: string }>;
}) {
  const { slug, orderNumber } = await params;
  const { updated } = await searchParams;
  const data = await fetchOrder(slug, orderNumber);
  if (!data) notFound();

  const { store, order, bank_accounts } = data;
  const pageTrackers = data.sales_page_trackers ?? null;
  // GTM only on the seller's own domain — see SalesPageTrackers.
  const host = ((await headers()).get("host") ?? "").split(":")[0].toLowerCase();
  const gtmAllowed =
    !!pageTrackers?.custom_domain && host === pageTrackers.custom_domain.toLowerCase();
  // Set by the checkout wizard when the server-computed total differed from the
  // one the buyer reviewed (a price moved under a stale cart).
  const totalChanged = updated === "1";
  const isPaid = order.payment_status === "paid";
  const isPending = order.payment_status === "pending";
  // Show payment panel for any unpaid, non-cancelled order — even when the
  // seller has no bank account or Midtrans yet. The buyer still needs a way
  // to notify the seller (via WA) or see "sudah dikonfirmasi" once paid.
  const showPayment = !isPaid && order.status !== "cancelled";
  const hasShippingAddress = Boolean(
    order.customer_address?.trim() || order.customer_city?.trim(),
  );
  // Replaces the wizard's blocked window.open: a real link the buyer taps.
  const waMessage = [
    `Halo ${store.name}, saya baru buat pesanan #${order.order_number}.`,
    `Total ${formatRupiah(order.total_cents)}.`,
    "Mohon dibantu ya, terima kasih 🙏",
  ].join(" ");
  const sellerWA = store.whatsapp_number
    ? waLink(store.whatsapp_number, waMessage)
    : "";

  return (
    <div className="min-h-svh bg-neutral-50">
      {/* Fire the Meta Pixel Purchase only once the order is PAID — mirroring
          the server CAPI chokepoint so browser + server agree and we never
          report a conversion before money is collected. Deduped by order_number. */}
      {pageTrackers && (
        <SalesPageTrackers
          tiktokPixelId={pageTrackers.tiktok_pixel_id}
          ga4Id={pageTrackers.ga4_measurement_id}
          gtmId={pageTrackers.gtm_container_id}
          gtmAllowed={gtmAllowed}
        />
      )}
      {isPaid && (
        <MetaPurchaseTracker
          orderNumber={order.order_number}
          totalCents={order.total_cents}
          items={order.items}
        />
      )}
      <header className="border-b border-neutral-200 bg-white">
        <Container>
          <div className="flex h-14 items-center gap-3">
            <Link
              href={`/${slug}`}
              className="inline-flex items-center gap-1.5 text-sm font-medium text-neutral-600 hover:text-neutral-900"
            >
              <ArrowLeft className="size-4" aria-hidden />
              {store.name}
            </Link>
          </div>
        </Container>
      </header>

      <main className="py-6 lg:py-10">
        <Container>
          <div className="mx-auto max-w-3xl">
            {/* Status banner — hidden while the merged expiry banner below is
                shown, so the buyer doesn't see two "Selesaikan pembayaran" cards. */}
            {!order.payment_expires_at && (
            <div
              className={
                isPaid
                  ? "mb-6 flex items-center gap-3 rounded-xl border border-success/30 bg-success/5 p-4 text-sm"
                  : isPending
                    ? "mb-6 flex items-center gap-3 rounded-xl border border-warning/40 bg-warning/10 p-4 text-sm"
                    : "mb-6 flex items-center gap-3 rounded-xl border border-neutral-200 bg-white p-4 text-sm"
              }
            >
              {isPaid ? (
                <CheckCircle2 className="size-5 shrink-0 text-success" aria-hidden />
              ) : (
                <Clock className="size-5 shrink-0 text-warning" aria-hidden />
              )}
              <div>
                <p className="font-medium text-neutral-900">
                  {isPaid
                    ? "Pembayaran berhasil"
                    : isPending
                      ? "Menunggu verifikasi pembayaran"
                      : "Selesaikan pembayaran"}
                </p>
                <p className="mt-0.5 text-neutral-600">
                  {isPaid
                    ? "Penjual akan segera proses pesananmu. Pantau update via WhatsApp."
                    : isPending
                      ? "Penjual sedang verifikasi bukti transfer-mu. Mohon tunggu."
                      : "Pilih salah satu metode pembayaran di bawah, lalu klik 'Aku sudah bayar' setelah selesai."}
                </p>
              </div>
            </div>
            )}

            {/* Merged payment + auto-cancel countdown banner — shown instead of
                the status banner above while the order can still expire. */}
            {order.payment_expires_at && (
              <PaymentExpiryNotice expiresAt={order.payment_expires_at} />
            )}

            {totalChanged && (
              <div className="mb-6 flex items-start gap-3 rounded-xl border border-warning/40 bg-warning/10 p-4 text-sm">
                <Info className="mt-0.5 size-5 shrink-0 text-warning" aria-hidden />
                <div>
                  <p className="font-medium text-neutral-900">
                    Total pesanan diperbarui
                  </p>
                  <p className="mt-0.5 text-neutral-600">
                    Ada harga/ongkir yang berubah sejak kamu menambahkan item ke
                    keranjang. Total resmi pesanan ini adalah yang tertera di
                    bawah — cek dulu sebelum bayar.
                  </p>
                </div>
              </div>
            )}

            {order.ship_date &&
              ["pending", "confirmed", "processing"].includes(order.status) && (
              <div className="mb-6 flex items-start gap-3 rounded-xl border border-brand-200 bg-brand-50 p-4 text-sm">
                <CalendarClock className="mt-0.5 size-5 shrink-0 text-brand-600" aria-hidden />
                <div>
                  <p className="font-medium text-neutral-900">
                    {shipDateLabel(order)}
                  </p>
                  {order.is_preorder && order.items.length > 1 && (
                    <p className="mt-0.5 text-neutral-600">
                      Semua barang di pesanan ini dikirim bersamaan.
                    </p>
                  )}
                </div>
              </div>
            )}

            {/* Order summary */}
            <div className="rounded-xl border border-neutral-200 bg-white p-6 shadow-card">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className="text-xs uppercase tracking-wider text-neutral-500">
                    Nomor Pesanan
                  </p>
                  <p className="font-mono text-base font-semibold text-neutral-900">
                    {order.order_number}
                  </p>
                  <p className="mt-1 text-xs text-neutral-500">
                    {formatDateTimeID(order.created_at)} WIB
                  </p>
                </div>
                <div className="flex flex-col items-end gap-2">
                  <Badge variant={statusBadge[order.status]?.variant ?? "default"}>
                    {statusBadge[order.status]?.label ?? order.status}
                  </Badge>
                  <Badge
                    variant={paymentBadge[order.payment_status]?.variant ?? "default"}
                  >
                    {paymentBadge[order.payment_status]?.label ?? order.payment_status}
                  </Badge>
                </div>
              </div>

              <div className="mt-5 border-t border-neutral-200 pt-5">
                <h2 className="text-sm font-semibold text-neutral-900">Ringkasan</h2>
                <ul className="mt-3 flex flex-col divide-y divide-neutral-200">
                  {order.items.map((it, i) => (
                    // Keyed by index: two lines of the SAME product with
                    // different modifiers are legitimate and collided on a
                    // name+variant key (duplicate React key, dropped row).
                    <li
                      key={`${it.product_id ?? it.product_name}-${i}`}
                      className="flex items-start justify-between gap-4 py-3 text-sm"
                    >
                      <div>
                        <p className="font-medium text-neutral-900">
                          {it.product_name}
                          {it.variant_name && ` — ${it.variant_name}`}
                        </p>
                        {it.options && it.options.length > 0 && (
                          <ul className="mt-0.5 flex flex-col gap-0.5 text-xs text-neutral-500">
                            {it.options.map((o, oi) => (
                              <li key={`${o.option_name}-${oi}`}>
                                {o.group_name ? `${o.group_name}: ` : ""}
                                {o.option_name}
                                {o.price_delta_cents
                                  ? ` (+${formatRupiah(o.price_delta_cents)})`
                                  : ""}
                              </li>
                            ))}
                          </ul>
                        )}
                        <p className="mt-0.5 text-xs text-neutral-600">
                          {it.quantity} × {formatRupiah(it.unit_price_cents)}
                        </p>
                      </div>
                      <p className="font-medium text-neutral-900">
                        {formatRupiah(it.subtotal_cents)}
                      </p>
                    </li>
                  ))}
                </ul>
                <dl className="mt-3 flex flex-col gap-1.5 text-sm">
                  <div className="flex justify-between text-neutral-600">
                    <dt>Subtotal</dt>
                    <dd>{formatRupiah(order.subtotal_cents)}</dd>
                  </div>
                  {order.discount_cents > 0 && (
                    <div className="flex justify-between text-success">
                      <dt>
                        Diskon
                        {order.promo_code ? ` (${order.promo_code})` : ""}
                      </dt>
                      <dd>−{formatRupiah(order.discount_cents)}</dd>
                    </div>
                  )}
                  <div className="flex justify-between text-neutral-600">
                    <dt>Ongkir{order.courier ? ` (${order.courier})` : ""}</dt>
                    <dd>{formatRupiah(order.shipping_cents)}</dd>
                  </div>
                  {(order.tax_cents ?? 0) > 0 && (
                    <div className="flex justify-between text-neutral-600">
                      <dt>
                        Pajak
                        {order.tax_bps ? ` (${(order.tax_bps / 100).toLocaleString("id-ID")}%)` : ""}
                        {order.tax_inclusive ? " · termasuk" : ""}
                      </dt>
                      <dd>
                        {order.tax_inclusive ? "" : "+"}
                        {formatRupiah(order.tax_cents ?? 0)}
                      </dd>
                    </div>
                  )}
                  <div className="flex justify-between border-t border-neutral-200 pt-2 font-display text-base font-semibold text-neutral-900">
                    <dt>Total</dt>
                    <dd>{formatRupiah(order.total_cents)}</dd>
                  </div>
                </dl>
              </div>

              {/* All-digital orders have no address/city (checkout skips the
                  shipping step), so "Dikirim Ke" was a shipping header over a
                  name and a phone number. Show plain contact details instead. */}
              <div className="mt-5 border-t border-neutral-200 pt-5">
                <h2 className="text-sm font-semibold text-neutral-900">
                  {hasShippingAddress ? "Dikirim Ke" : "Kontak Pembeli"}
                </h2>
                <div className="mt-2 text-sm text-neutral-700">
                  <p className="font-medium text-neutral-900">{order.customer_name}</p>
                  <p className="font-mono text-xs text-neutral-500">
                    {order.customer_whatsapp}
                  </p>
                  {hasShippingAddress && (
                    <p className="mt-1 whitespace-pre-line">
                      {order.customer_address}
                      {order.customer_city ? `, ${order.customer_city}` : ""}
                    </p>
                  )}
                </div>
              </div>

              {/* Shipment details, once there are any. The buyer used to be
                  told nothing here and had to find the resi in a WhatsApp
                  message; and for an own-courier delivery there is no resi
                  to find, so the section says who is bringing it instead
                  of showing an empty field. */}
              {order.status === "shipped" && order.courier && (
                <div className="mt-5 border-t border-neutral-200 pt-5">
                  <h2 className="text-sm font-semibold text-neutral-900">
                    Pengiriman
                  </h2>
                  <dl className="mt-2 flex flex-col gap-1 text-sm text-neutral-700">
                    <div className="flex justify-between gap-3">
                      <dt className="text-neutral-500">Kurir</dt>
                      <dd className="text-right font-medium text-neutral-900">
                        {order.courier}
                      </dd>
                    </div>
                    {order.tracking_number ? (
                      <div className="flex justify-between gap-3">
                        <dt className="text-neutral-500">No. Resi</dt>
                        <dd className="text-right font-mono text-xs text-neutral-900">
                          {order.tracking_number}
                        </dd>
                      </div>
                    ) : (
                      <p className="text-xs text-neutral-500">
                        Diantar langsung oleh kurir toko — tidak pakai nomor
                        resi.
                      </p>
                    )}
                  </dl>
                </div>
              )}

              {sellerWA && (
                <div className="mt-5 border-t border-neutral-200 pt-5">
                  <a
                    href={sellerWA}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center justify-center gap-2 rounded-lg bg-success px-4 py-2 text-sm font-semibold text-white transition-opacity hover:opacity-90"
                  >
                    <MessageCircle className="size-4" aria-hidden />
                    Kabari penjual via WhatsApp
                  </a>
                  <p className="mt-1.5 text-xs text-neutral-500">
                    Opsional — buat konfirmasi pesanan atau tanya-tanya ke penjual.
                  </p>
                </div>
              )}
            </div>

            {/* Payment panel */}
            {showPayment && (
              <div className="mt-5">
                <BuyerPaymentPanel
                  storeSlug={slug}
                  storeName={store.name}
                  storeWhatsApp={store.whatsapp_number}
                  orderNumber={order.order_number}
                  totalCents={order.total_cents}
                  paymentURL={order.payment_url}
                  bankAccounts={bank_accounts}
                  paymentMethod={order.payment_method}
                  proofAlreadySubmitted={
                    Boolean(order.payment_proof_url) ||
                    order.payment_status !== "unpaid"
                  }
                />
              </div>
            )}
          </div>
        </Container>
      </main>
    </div>
  );
}
