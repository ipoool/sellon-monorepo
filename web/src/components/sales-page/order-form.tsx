"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Check, Minus, Plus, ShieldCheck } from "lucide-react";

import { CartProvider, useCart, type CartItem } from "@/components/storefront/cart-context";
import { CheckoutWizard } from "@/components/storefront/checkout-wizard";
import { PdfPreviewButton } from "@/components/storefront/pdf-preview-dialog";
import { PreorderInfo, PreorderTag } from "@/components/storefront/preorder-note";
import { formatRupiah } from "@/lib/format";
import { trackAddToCart } from "@/lib/meta-pixel";
import { readAttribution, sendPageEvent } from "@/lib/sales-page-client";
import type { OrderFormSection } from "@/lib/sales-page";
import { cn } from "@/lib/utils";
import type { ModifierGroup, SelectedOption } from "@/lib/types";

import type { SPMode, SPPageRef, SPPayment, SPProduct, SPStore } from "./types";

type Props = {
  section: OrderFormSection;
  products: SPProduct[];
  store: SPStore;
  payment: SPPayment | null;
  page: SPPageRef;
  mode: SPMode;
  dark: boolean;
};

function isTracked(p: SPProduct): boolean {
  return p.track_stock ?? p.product_type === "physical";
}

function availableStock(p: SPProduct, variantId: string): number {
  if (!isTracked(p)) return Number.MAX_SAFE_INTEGER;
  if (p.has_variants) return p.variants?.find((v) => v.id === variantId)?.stock ?? 0;
  return p.stock;
}

function soldOut(p: SPProduct): boolean {
  if (!isTracked(p)) return false;
  if (p.has_variants) return (p.variants ?? []).every((v) => v.stock <= 0);
  return p.stock <= 0;
}

function initialOptions(groups: ModifierGroup[]): Record<string, string[]> {
  const init: Record<string, string[]> = {};
  for (const g of groups) {
    if (!g.id) continue;
    init[g.id] = g.selection === "single" && g.is_required && g.options[0]?.id ? [g.options[0].id] : [];
  }
  return init;
}

/**
 * The inline order form: the buyer picks an offer (product, variant, qty,
 * add-ons) and checks out without leaving the page. Runs on its own scoped
 * cart (see CartProvider `scope`) that always holds exactly the current pick.
 */
export function SalesPageOrderForm(props: Props) {
  return (
    <CartProvider storeSlug={props.store.slug} scope={`page:${props.page.id}`}>
      <OrderFormInner {...props} />
    </CartProvider>
  );
}

function OrderFormInner({ section, products, store, payment, page, mode, dark }: Props) {
  const offers = useMemo(
    () => section.product_ids.map((id) => products.find((p) => p.id === id)).filter((p): p is SPProduct => !!p),
    [section.product_ids, products],
  );
  const firstAvailable = offers.find((p) => !soldOut(p)) ?? offers[0];
  const [productId, setProductId] = useState(firstAvailable?.id ?? "");
  const product = offers.find((p) => p.id === productId) ?? firstAvailable;
  const [variantId, setVariantId] = useState("");
  const [qty, setQty] = useState(1);
  const [opts, setOpts] = useState<Record<string, string[]>>(() => initialOptions(product?.modifiers ?? []));

  const { items, addItem, clear, isHydrated } = useCart();

  const modifiers = useMemo(() => product?.modifiers ?? [], [product]);
  const variants = product?.variants ?? [];
  const variant = product?.has_variants ? variants.find((v) => v.id === variantId) ?? null : null;
  const optionDelta = modifiers.reduce((sum, g) => {
    const ids = opts[g.id ?? ""] ?? [];
    return sum + g.options.filter((o) => o.id && ids.includes(o.id)).reduce((s, o) => s + o.price_delta_cents, 0);
  }, 0);
  const unit = (variant ? variant.price_cents : product?.price_cents ?? 0) + optionDelta;
  const stock = product ? availableStock(product, variantId) : 0;
  const requiredUnmet = modifiers.some((g) => g.is_required && (opts[g.id ?? ""]?.length ?? 0) === 0);
  const ready = !!product && !soldOut(product) && (!product.has_variants || !!variant) && !requiredUnmet && stock > 0;
  // Once the checkout has appeared it stays mounted, so switching to another
  // offer (which resets the variant for a moment) does not wipe the name and
  // address the buyer already typed. With the cart empty it renders nothing.
  const [everReady, setEverReady] = useState(false);
  if (ready && !everReady) setEverReady(true);

  function pickProduct(id: string) {
    const p = offers.find((x) => x.id === id);
    setProductId(id);
    setVariantId("");
    setQty(1);
    setOpts(initialOptions(p?.modifiers ?? []));
  }

  function toggleOption(g: ModifierGroup, optionId: string) {
    const gid = g.id ?? "";
    setOpts((cur) => {
      const now = cur[gid] ?? [];
      if (g.selection === "single") {
        return { ...cur, [gid]: now[0] === optionId && !g.is_required ? [] : [optionId] };
      }
      return { ...cur, [gid]: now.includes(optionId) ? now.filter((x) => x !== optionId) : [...now, optionId] };
    });
  }

  // Keep the scoped cart equal to the current pick. The checkout reads the
  // cart, so this is how the pick reaches the order.
  const selectedOptions: SelectedOption[] = useMemo(
    () =>
      modifiers.flatMap((g) =>
        g.options
          .filter((o) => o.id && (opts[g.id ?? ""] ?? []).includes(o.id))
          .map((o) => ({
            option_id: o.id as string,
            group_name: g.name,
            option_name: o.name,
            price_delta_cents: o.price_delta_cents,
          })),
      ),
    [modifiers, opts],
  );
  const pickKey = `${product?.id}:${variant?.id ?? ""}:${qty}:${selectedOptions.map((o) => o.option_id).join(",")}`;

  useEffect(() => {
    if (mode !== "live" || !isHydrated) return;
    if (!ready || !product) {
      if (items.length > 0) clear();
      return;
    }
    const line: CartItem = {
      product_id: product.id,
      product_slug: product.slug,
      product_name: product.name,
      variant_id: variant?.id,
      variant_name: variant?.name,
      unit_price_cents: unit,
      qty: Math.min(qty, stock),
      photo_url: product.photo_urls?.[0],
      product_type: product.product_type ?? "physical",
      available_stock: stock,
      preorder_ship_date: product.preorder?.ship_date,
      selected_options: selectedOptions.length ? selectedOptions : undefined,
    };
    const cur = items[0];
    const same =
      items.length === 1 &&
      cur.product_id === line.product_id &&
      (cur.variant_id ?? "") === (line.variant_id ?? "") &&
      cur.qty === line.qty &&
      cur.unit_price_cents === line.unit_price_cents &&
      (cur.selected_options ?? []).map((o) => o.option_id).join(",") ===
        (line.selected_options ?? []).map((o) => o.option_id).join(",");
    if (same) return;
    clear();
    addItem(line);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pickKey, ready, mode, isHydrated]);

  // One AddToCart per distinct product picked, so a buyer flipping between
  // offers does not send a burst of events.
  const trackedPicks = useRef(new Set<string>());
  useEffect(() => {
    if (mode !== "live" || !ready || !product || trackedPicks.current.has(product.id)) return;
    trackedPicks.current.add(product.id);
    trackAddToCart(product.id, unit / 100, qty);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, product?.id, mode]);

  const muted = dark ? "text-neutral-300" : "text-neutral-600";
  const heading = dark ? "text-white" : "text-neutral-900";

  if (offers.length === 0) {
    return mode === "preview" ? (
      <p className={cn("rounded-xl border border-dashed p-6 text-center text-sm", dark ? "border-neutral-700 text-neutral-400" : "border-neutral-300 text-neutral-500")}>
        Pilih produk untuk form pesan di panel kiri.
      </p>
    ) : null;
  }

  return (
    <div className="flex flex-col gap-5">
      {(section.title || section.subtitle) && (
        <div className="text-center">
          {section.title && <h2 className={cn("font-display text-2xl font-bold @2xl:text-3xl", heading)}>{section.title}</h2>}
          {section.subtitle && <p className={cn("mx-auto mt-2 max-w-xl text-sm @2xl:text-base", muted)}>{section.subtitle}</p>}
        </div>
      )}

      <div className="rounded-2xl border border-neutral-200 bg-white p-4 text-neutral-900 shadow-card @2xl:p-6">
        {offers.length > 1 && (
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-2 text-sm font-semibold">Pilih paket</legend>
            {offers.map((p) => {
              const active = p.id === product?.id;
              const out = soldOut(p);
              return (
                <label
                  key={p.id}
                  className={cn(
                    "flex cursor-pointer items-center gap-3 rounded-xl border p-3 transition-colors",
                    active ? "border-brand-600 bg-brand-50 ring-1 ring-brand-600" : "border-neutral-200 hover:border-neutral-300",
                    out && "cursor-not-allowed opacity-50",
                  )}
                >
                  <input
                    type="radio"
                    name={`offer-${section.id}`}
                    className="sr-only"
                    checked={active}
                    disabled={out}
                    onChange={() => pickProduct(p.id)}
                  />
                  <span
                    aria-hidden
                    className={cn(
                      "flex size-5 shrink-0 items-center justify-center rounded-full border",
                      active ? "border-brand-600 bg-brand-600 text-white" : "border-neutral-300",
                    )}
                  >
                    {active && <Check className="size-3" />}
                  </span>
                  {p.photo_urls?.[0] && (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={p.photo_urls[0]} alt="" className="size-12 shrink-0 rounded-lg object-cover" />
                  )}
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-semibold">{p.name}</span>
                    {p.preorder ? (
                      <PreorderTag preorder={p.preorder} />
                    ) : (
                      out && <span className="text-xs text-neutral-500">Stok habis</span>
                    )}
                  </span>
                  <span className="text-right">
                    {!!p.compare_at_price_cents && p.compare_at_price_cents > p.price_cents && (
                      <span className="block text-xs text-neutral-400 line-through">{formatRupiah(p.compare_at_price_cents)}</span>
                    )}
                    <span className="block text-sm font-bold text-brand-700">{formatRupiah(p.price_cents)}</span>
                  </span>
                </label>
              );
            })}
          </fieldset>
        )}

        {offers.length === 1 && product && (
          <div className="flex items-center gap-3">
            {product.photo_urls?.[0] && (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={product.photo_urls[0]} alt="" className="size-16 shrink-0 rounded-lg object-cover" />
            )}
            <div className="min-w-0 flex-1">
              <p className="font-semibold">{product.name}</p>
              <p className="text-sm">
                {!!product.compare_at_price_cents && product.compare_at_price_cents > product.price_cents && (
                  <span className="mr-2 text-neutral-400 line-through">{formatRupiah(product.compare_at_price_cents)}</span>
                )}
                <span className="font-bold text-brand-700">{formatRupiah(product.price_cents)}</span>
              </p>
            </div>
          </div>
        )}

        <PreorderInfo preorder={product?.preorder} className="mt-3" />

        {product?.preview_pdf_url && (
          <div className="mt-3">
            <PdfPreviewButton
              url={product.preview_pdf_url}
              title={product.name}
              pages={product.preview_pages ?? 1}
              totalPages={product.preview_total_pages ?? product.preview_pages ?? 1}
              variant="link"
              label={`Lihat preview ${product.name} (${product.preview_pages ?? 1} halaman)`}
            />
          </div>
        )}

        {product?.has_variants && variants.length > 0 && (
          <div className="mt-4">
            <p className="mb-2 text-sm font-semibold">Pilih varian</p>
            <div className="flex flex-wrap gap-2">
              {variants.map((v) => {
                const out = isTracked(product) && v.stock <= 0;
                const active = v.id === variantId;
                return (
                  <button
                    key={v.id}
                    type="button"
                    disabled={out}
                    onClick={() => {
                      setVariantId(v.id);
                      setQty(1);
                    }}
                    className={cn(
                      "rounded-lg border px-3 py-2 text-sm transition-colors",
                      active ? "border-brand-600 bg-brand-50 font-semibold text-brand-800" : "border-neutral-200 hover:border-neutral-300",
                      out && "cursor-not-allowed opacity-40 line-through",
                    )}
                  >
                    {v.name}
                    <span className="ml-1.5 text-xs text-neutral-500">{formatRupiah(v.price_cents)}</span>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        {modifiers.map((g) => (
          <div key={g.id ?? g.name} className="mt-4">
            <p className="mb-2 text-sm font-semibold">
              {g.name}
              {g.is_required && <span className="ml-1 text-xs font-normal text-neutral-500">(wajib)</span>}
            </p>
            <div className="flex flex-wrap gap-2">
              {g.options.map((o) => {
                const active = !!o.id && (opts[g.id ?? ""] ?? []).includes(o.id);
                return (
                  <button
                    key={o.id ?? o.name}
                    type="button"
                    onClick={() => o.id && toggleOption(g, o.id)}
                    className={cn(
                      "rounded-lg border px-3 py-2 text-sm transition-colors",
                      active ? "border-brand-600 bg-brand-50 font-semibold text-brand-800" : "border-neutral-200 hover:border-neutral-300",
                    )}
                  >
                    {o.name}
                    {o.price_delta_cents > 0 && (
                      <span className="ml-1.5 text-xs text-neutral-500">+{formatRupiah(o.price_delta_cents)}</span>
                    )}
                  </button>
                );
              })}
            </div>
          </div>
        ))}

        {product && !soldOut(product) && (
          <div className="mt-4 flex items-center justify-between gap-3 border-t border-neutral-100 pt-4">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold">Jumlah</span>
              <div className="flex items-center rounded-lg border border-neutral-200">
                <button
                  type="button"
                  aria-label="Kurangi"
                  className="p-2 text-neutral-600 disabled:opacity-40"
                  disabled={qty <= 1}
                  onClick={() => setQty((q) => Math.max(1, q - 1))}
                >
                  <Minus className="size-4" />
                </button>
                <span className="w-8 text-center text-sm font-semibold tabular-nums">{qty}</span>
                <button
                  type="button"
                  aria-label="Tambah"
                  className="p-2 text-neutral-600 disabled:opacity-40"
                  disabled={qty >= Math.min(stock, 99)}
                  onClick={() => setQty((q) => Math.min(Math.min(stock, 99), q + 1))}
                >
                  <Plus className="size-4" />
                </button>
              </div>
            </div>
            <div className="text-right">
              <p className="text-xs text-neutral-500">Subtotal</p>
              <p className="text-lg font-bold tabular-nums">{formatRupiah(unit * qty)}</p>
            </div>
          </div>
        )}
        {product && soldOut(product) && (
          <p className="mt-4 rounded-lg bg-neutral-100 p-3 text-center text-sm text-neutral-600">Stok sedang habis.</p>
        )}
      </div>

      {mode === "preview" ? (
        <div className="rounded-2xl border border-dashed border-neutral-300 bg-white/70 p-6 text-center text-sm text-neutral-500">
          Langkah checkout (identitas → pengiriman → pembayaran) tampil di sini untuk pembeli.
        </div>
      ) : (ready || everReady) && payment ? (
        <div className="text-left text-neutral-900">
          {!ready && (
            <p className={cn("mb-3 text-center text-sm", muted)}>
              {product?.has_variants && !variant ? "Pilih varian dulu untuk lanjut pesan." : "Lengkapi pilihan di atas untuk lanjut pesan."}
            </p>
          )}
          <CheckoutWizard
            storeSlug={store.slug}
            storeName={store.name}
            storeWhatsApp={store.whatsapp_number}
            storeOpen={store.is_open}
            acceptingOrders={store.accepting_orders ?? store.is_open}
            acceptingOrdersReason={store.accepting_orders_reason ?? ""}
            payment={payment}
            checkoutConfig={store.checkout_config}
            deliveryDates={store.delivery_dates}
            taxEnabled={store.tax_enabled ?? false}
            taxBps={store.tax_bps ?? 0}
            taxInclusive={store.tax_inclusive ?? false}
            taxLabel={store.tax_label || "Pajak"}
            embedded={{
              salesPageId: page.id,
              getAttribution: () => readAttribution(page.id) as Record<string, string>,
              onCheckoutStart: () => sendPageEvent(store.slug, page.slug, "checkout_start"),
            }}
          />
        </div>
      ) : product && !soldOut(product) ? (
        <p className={cn("text-center text-sm", muted)}>
          {product.has_variants && !variant ? "Pilih varian dulu untuk lanjut pesan." : "Lengkapi pilihan di atas untuk lanjut pesan."}
        </p>
      ) : null}

      {section.note && (
        <p className={cn("flex items-center justify-center gap-1.5 text-center text-xs", muted)}>
          <ShieldCheck className="size-3.5 shrink-0" aria-hidden />
          {section.note}
        </p>
      )}
    </div>
  );
}
