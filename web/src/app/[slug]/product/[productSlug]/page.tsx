import type { Metadata } from "next";
import Link from "next/link";
import NextImage from "next/image";
import { notFound } from "next/navigation";
import { ArrowLeft, Package, ChevronRight } from "lucide-react";

import { Container } from "@/components/layout/container";
import { Badge } from "@/components/ui/badge";
import { AddToCartPanel } from "@/components/storefront/add-to-cart-panel";
import { PdfPreviewButton } from "@/components/storefront/pdf-preview-dialog";
import { ProductDescription } from "@/components/storefront/product-description";
import { MetaViewContent } from "@/components/storefront/meta-view-content";
import { BuyerShareButton } from "@/components/storefront/buyer-share-button";
import { ProductPhotoGallery } from "@/components/storefront/product-photo-gallery";
import type { PublicPreorder } from "@/lib/preorder";
import { formatRupiah } from "@/lib/format";
import { ProductPrice } from "@/components/storefront/product-price";
import { themeStyleForHue } from "@/lib/storefront-theme";
import { pageMetadata } from "@/lib/seo";
import type { ModifierGroup } from "@/lib/types";

const apiBase =
  process.env.API_INTERNAL_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  "http://localhost:8080";

type Store = {
  slug: string;
  name: string;
  whatsapp_number: string;
  is_open: boolean;
  accepting_orders?: boolean;
  accepting_orders_reason?: "" | "store_closed" | "order_limit";
  theme_hue?: number;
};
type Product = {
  id: string;
  name: string;
  slug: string;
  description: string;
  price_cents: number;
  compare_at_price_cents?: number;
  stock: number;
  photo_urls: string[];
  has_variants: boolean;
  product_type?: "physical" | "digital" | "course";
  // track_stock=true → `stock` is a finite quantity to enforce (physical always;
  // capped non-physical → `stock` is the remaining quota). false → unlimited.
  track_stock?: boolean;
  preorder?: PublicPreorder;
  // Pages-only PDF the seller lets buyers read before paying (digital).
  preview_pdf_url?: string;
  preview_pages?: number;
  preview_total_pages?: number;
};

type StorefrontVariant = {
  id: string;
  name: string;
  price_cents: number;
  stock: number;
};

type StorefrontPayment = {
  has_midtrans: boolean;
  midtrans_methods: string[];
  has_manual_bank: boolean;
  has_qris_static: boolean;
  bank_count: number;
};

type RelatedProduct = {
  id: string;
  slug: string;
  name: string;
  price_cents: number;
  photo_urls: string[];
  is_featured: boolean;
};

async function fetchProduct(
  slug: string,
  productSlug: string,
): Promise<{
  store: Store;
  product: Product;
  variants: StorefrontVariant[];
  modifiers?: ModifierGroup[];
  payment?: StorefrontPayment;
} | null> {
  try {
    const res = await fetch(
      `${apiBase}/api/v1/storefront/${slug}/products/${productSlug}`,
      { cache: "no-store" },
    );
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

async function fetchRelated(slug: string, excludeSlug: string): Promise<RelatedProduct[]> {
  try {
    const res = await fetch(`${apiBase}/api/v1/storefront/${slug}`, { cache: "no-store" });
    if (!res.ok) return [];
    const data = await res.json() as { products?: RelatedProduct[] };
    const all = data.products ?? [];
    // Featured first, then the rest — exclude the current product.
    const others = all.filter((p) => p.slug !== excludeSlug);
    const featured = others.filter((p) => p.is_featured);
    const rest = others.filter((p) => !p.is_featured);
    return [...featured, ...rest].slice(0, 6);
  } catch {
    return [];
  }
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string; productSlug: string }>;
}): Promise<Metadata> {
  const { slug, productSlug } = await params;
  const data = await fetchProduct(slug, productSlug);
  if (!data) return { title: "Produk tidak ditemukan" };
  const desc =
    (data.product.description || "").trim().slice(0, 160) ||
    `${data.product.name} — beli di ${data.store.name} via SellOn.`;
  return pageMetadata({
    title: `${data.product.name} — ${data.store.name}`,
    description: desc,
    path: `/${slug}/product/${productSlug}`,
    image: data.product.photo_urls?.[0] || undefined,
  });
}

export default async function ProductDetailPage({
  params,
}: {
  params: Promise<{ slug: string; productSlug: string }>;
}) {
  const { slug, productSlug } = await params;
  const [data, related] = await Promise.all([
    fetchProduct(slug, productSlug),
    fetchRelated(slug, productSlug),
  ]);
  if (!data) notFound();
  const { store, product, variants = [], modifiers = [], payment } = data;
  const totalStock = product.has_variants
    ? variants.reduce((sum, v) => sum + v.stock, 0)
    : product.stock;
  // Hide the stock badge for products without a finite quantity (unlimited
  // digital), and for sellers using a sentinel "unlimited" stock (>= 9999).
  // Physical + capped-digital ("kuota") still see "Stok N" / "Stok habis".
  const tracksStock = product.track_stock ?? product.product_type === "physical";
  const hideStockBadge = !tracksStock || totalStock >= 9999;
  // Physical shows "Stok"; non-physical (digital/course) shows "Kuota" — same
  // number, the BE tracks it as stock either way.
  const stockWord = product.product_type === "physical" && !product.preorder ? "Stok" : "Kuota";
  const minPrice = product.has_variants && variants.length > 0
    ? Math.min(...variants.map((v) => v.price_cents))
    : product.price_cents;

  return (
    <div
      className="min-h-svh bg-neutral-50"
      style={themeStyleForHue(store.theme_hue)}
    >
      <MetaViewContent productId={product.id} valueRupiah={minPrice / 100} />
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

      <main className="py-6 pb-24 lg:py-10 lg:pb-10">
        <Container>
          {/* Desktop: photos + description on the left, and the buy column
              on the right, sticky — a long description no longer pushes the
              buy button off screen. Phone (DOM order): photos, buy,
              description. */}
          <div className="grid gap-6 pb-10 lg:grid-cols-12 lg:gap-8 lg:pb-16">
            {/* Photos */}
            <div className="lg:col-span-7 lg:row-start-1">
              <ProductPhotoGallery
                photoUrls={product.photo_urls}
                productName={product.name}
              />
            </div>

            {/* Detail + checkout */}
            <div className="lg:col-span-5 lg:col-start-8 lg:row-span-2 lg:row-start-1">
              <div className="lg:sticky lg:top-6">
              <div className="rounded-xl border border-neutral-200 bg-white p-6 shadow-card">
                <h1 className="font-display text-2xl font-semibold tracking-tight text-neutral-900">
                  {product.name}
                </h1>
                {/* Compared against the price actually shown (the cheapest
                    variant when there are several), so the struck number is
                    always the "before" of the number beside it. */}
                <div className="mt-3">
                  <ProductPrice
                    priceCents={minPrice}
                    compareAtCents={product.compare_at_price_cents}
                    className="text-3xl text-neutral-900"
                    prefix={
                      product.has_variants && variants.length > 1
                        ? "Mulai"
                        : undefined
                    }
                    showBadge
                  />
                </div>
                <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
                  <div className="flex flex-wrap items-center gap-2">
                    {product.preorder && (
                      <Badge variant="brand">Pre-order</Badge>
                    )}
                    {!hideStockBadge &&
                      (product.preorder?.closed ? (
                        <Badge variant="warning">PO ditutup</Badge>
                      ) : totalStock > 0 ? (
                        <Badge variant="success">{stockWord} {totalStock}</Badge>
                      ) : (
                        <Badge variant="warning">{stockWord} habis</Badge>
                      ))}
                    {product.has_variants && (
                      <Badge variant="brand">{variants.length} varian</Badge>
                    )}
                  </div>
                  <BuyerShareButton
                    productName={product.name}
                    storeName={store.name}
                    priceLabel={
                      product.has_variants && variants.length > 1
                        ? `mulai ${formatRupiah(minPrice)}`
                        : formatRupiah(minPrice)
                    }
                  />
                </div>

                {product.preview_pdf_url && (
                  <div className="mt-5">
                    <PdfPreviewButton
                      url={product.preview_pdf_url}
                      title={product.name}
                      pages={product.preview_pages ?? 1}
                      totalPages={product.preview_total_pages ?? product.preview_pages ?? 1}
                      className="w-full sm:w-auto"
                    />
                  </div>
                )}

              </div>

              <div className="mt-5">
                <AddToCartPanel
                  storeSlug={store.slug}
                  storeName={store.name}
                  storeWhatsApp={store.whatsapp_number}
                  product={{
                    id: product.id,
                    slug: product.slug,
                    name: product.name,
                    price_cents: product.price_cents,
                    stock: product.stock,
                    has_variants: product.has_variants,
                    photo_urls: product.photo_urls,
                    product_type: product.product_type,
                    track_stock: product.track_stock,
                    preorder: product.preorder,
                  }}
                  variants={variants}
                  modifiers={modifiers}
                  isOpen={store.is_open}
                  acceptingOrders={store.accepting_orders ?? store.is_open}
                  acceptingOrdersReason={store.accepting_orders_reason ?? ""}
                />
              </div>
              </div>
            </div>

            {product.description && (
              <section className="rounded-xl border border-neutral-200 bg-white p-6 shadow-card lg:col-span-7 lg:row-start-2">
                <h2 className="font-display text-lg font-semibold text-neutral-900">Deskripsi</h2>
                <ProductDescription text={product.description} className="mt-3" />
              </section>
            )}
          </div>
        </Container>

        {related.length > 0 && (
          <div className="border-t border-neutral-200 bg-white">
            <Container>
              <div className="py-8">
                <div className="mb-5 flex items-center justify-between gap-4">
                  <h2 className="font-display text-lg font-semibold text-neutral-900">
                    Produk Lainnya
                  </h2>
                  <Link
                    href={`/${slug}`}
                    className="inline-flex items-center gap-1 text-sm font-medium text-brand-600 hover:text-brand-700"
                  >
                    Lihat semua
                    <ChevronRight className="size-4" aria-hidden />
                  </Link>
                </div>
                <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
                  {related.map((p) => (
                    <Link
                      key={p.id}
                      href={`/${slug}/product/${p.slug}`}
                      className="group flex flex-col overflow-hidden rounded-xl border border-neutral-200 bg-white shadow-card transition-all hover:-translate-y-0.5 hover:border-brand-300 hover:shadow-elevated"
                    >
                      <div className="relative aspect-square overflow-hidden bg-neutral-100">
                        {p.photo_urls[0] ? (
                          <NextImage
                            src={p.photo_urls[0]}
                            alt={p.name}
                            fill
                            sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, 16vw"
                            className="object-cover transition-transform duration-200 group-hover:scale-105"
                          />
                        ) : (
                          <div className="flex size-full items-center justify-center text-neutral-400">
                            <Package className="size-8" aria-hidden />
                          </div>
                        )}
                      </div>
                      <div className="flex flex-col gap-0.5 p-3">
                        <p className="line-clamp-2 text-xs font-medium leading-snug text-neutral-800">
                          {p.name}
                        </p>
                        <p className="font-display text-sm font-semibold text-neutral-900">
                          {formatRupiah(p.price_cents)}
                        </p>
                      </div>
                    </Link>
                  ))}
                </div>
              </div>
            </Container>
          </div>
        )}
      </main>
    </div>
  );
}
