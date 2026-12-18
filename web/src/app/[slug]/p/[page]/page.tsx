import type { Metadata } from "next";
import { headers } from "next/headers";
import { notFound } from "next/navigation";

import { SalesPageTrackers } from "@/components/sales-page/sales-page-trackers";
import { SalesPageView } from "@/components/sales-page/sales-page-view";
import type { SPPayment, SPProduct, SPStore } from "@/components/sales-page/types";
import { CookieConsent } from "@/components/storefront/cookie-consent";
import {
  TRACKER_PATTERNS,
  normalizeSalesPageContent,
  referencedProductIds,
  safeUrl,
} from "@/lib/sales-page";

const apiBase =
  process.env.API_INTERNAL_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  "http://localhost:8080";
const siteUrl = process.env.NEXT_PUBLIC_SITE_URL ?? "https://sellon.id";

type PublicPage = {
  id: string;
  slug: string;
  title: string;
  content: unknown;
  seo_title: string;
  seo_description: string;
  og_image_url: string;
  tiktok_pixel_id: string;
  ga4_measurement_id: string;
  gtm_container_id: string;
};

type Params = Promise<{ slug: string; page: string }>;

async function fetchPage(slug: string, page: string): Promise<{ page: PublicPage; custom_domain: string } | null> {
  try {
    const res = await fetch(
      `${apiBase}/api/v1/storefront/${encodeURIComponent(slug)}/pages/${encodeURIComponent(page)}`,
      { cache: "no-store" },
    );
    if (!res.ok) return null;
    return (await res.json()) as { page: PublicPage; custom_domain: string };
  } catch {
    return null;
  }
}

// Same URL + options as the storefront layout's fetch, so Next memoises the
// two into one request.
async function fetchStorefront(slug: string): Promise<{
  store: SPStore & { meta_pixel_id?: string };
  payment: SPPayment;
  products: SPProduct[];
} | null> {
  try {
    const res = await fetch(`${apiBase}/api/v1/storefront/${slug}`, { cache: "no-store" });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

function canonicalUrl(storeSlug: string, pageSlug: string, customDomain: string): string {
  if (customDomain) return `https://${customDomain}/p/${pageSlug}`;
  return `${siteUrl.replace(/\/$/, "")}/${storeSlug}/p/${pageSlug}`;
}

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { slug, page } = await params;
  const [data, sf] = await Promise.all([fetchPage(slug, page), fetchStorefront(slug)]);
  if (!data) return { title: "Halaman tidak ditemukan", robots: { index: false } };

  const p = data.page;
  const content = normalizeSalesPageContent(p.content);
  const hero = content.sections.find((s) => s.type === "hero");
  const firstProduct = sf?.products.find((x) => x.id === referencedProductIds(content)[0]);
  const image =
    safeUrl(p.og_image_url) ||
    (hero && hero.type === "hero" ? safeUrl(hero.image_url) : "") ||
    safeUrl(firstProduct?.photo_urls?.[0]);
  const title = p.seo_title || p.title;
  const description =
    p.seo_description || (hero && hero.type === "hero" ? hero.subheadline : "") || sf?.store.name || "";
  const url = canonicalUrl(slug, p.slug, data.custom_domain);

  return {
    // absolute: a seller's ad landing page carries the seller's title, not
    // the platform's "… | SellOn" template.
    title: { absolute: sf?.store.name ? `${title} — ${sf.store.name}` : title },
    description: description.slice(0, 300),
    alternates: { canonical: url },
    openGraph: {
      title,
      description: description.slice(0, 300),
      url,
      type: "website",
      siteName: sf?.store.name,
      images: image ? [{ url: image }] : undefined,
    },
    twitter: { card: image ? "summary_large_image" : "summary", title, images: image ? [image] : undefined },
  };
}

export default async function SalesPagePublic({ params }: { params: Params }) {
  const { slug, page } = await params;
  const [data, sf] = await Promise.all([fetchPage(slug, page), fetchStorefront(slug)]);
  if (!data || !sf) notFound();

  const p = data.page;
  const content = normalizeSalesPageContent(p.content);
  const wanted = new Set(referencedProductIds(content));
  const products = sf.products.filter((x) => wanted.has(x.id));

  // GTM runs whatever its container holds, so it only loads on the seller's
  // own domain — never on the sellon.id origin shared by every store and the
  // dashboard. The host is the request's, as seen behind the edge.
  const host = ((await headers()).get("host") ?? "").split(":")[0].toLowerCase();
  const gtmAllowed = !!data.custom_domain && host === data.custom_domain.toLowerCase();

  const trackerNames = [
    sf.store.meta_pixel_id ? "Meta Pixel" : "",
    TRACKER_PATTERNS.tiktok.test(p.tiktok_pixel_id) ? "TikTok Pixel" : "",
    TRACKER_PATTERNS.ga4.test(p.ga4_measurement_id) ? "Google Analytics" : "",
    gtmAllowed && TRACKER_PATTERNS.gtm.test(p.gtm_container_id) ? "Google Tag Manager" : "",
  ].filter(Boolean);

  return (
    <>
      <SalesPageView
        content={content}
        page={{ id: p.id, slug: p.slug, title: p.title }}
        store={sf.store}
        products={products}
        payment={sf.payment}
        mode="live"
      />
      <SalesPageTrackers
        tiktokPixelId={p.tiktok_pixel_id}
        ga4Id={p.ga4_measurement_id}
        gtmId={p.gtm_container_id}
        gtmAllowed={gtmAllowed}
      />
      <CookieConsent trackerNames={trackerNames} />
    </>
  );
}
