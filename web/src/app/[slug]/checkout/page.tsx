import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft } from "lucide-react";

import { Container } from "@/components/layout/container";
import { CheckoutWizard } from "@/components/storefront/checkout-wizard";
import { themeStyleForHue } from "@/lib/storefront-theme";
import type { CheckoutConfig } from "@/lib/types";

const apiBase =
  process.env.API_INTERNAL_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  "http://localhost:8080";

type StoreSummary = {
  id: string;
  slug: string;
  name: string;
  whatsapp_number: string;
  is_open: boolean;
  accepting_orders?: boolean;
  accepting_orders_reason?: "" | "store_closed" | "order_limit";
  theme_hue: number;
  checkout_config?: CheckoutConfig;
  delivery_dates?: string[];
  tax_enabled?: boolean;
  tax_bps?: number;
  tax_inclusive?: boolean;
  tax_label?: string;
};

type StorefrontPayment = {
  has_midtrans: boolean;
  midtrans_methods: string[];
  has_manual_bank: boolean;
  has_qris_static: boolean;
  bank_count: number;
};

async function fetchStorefront(slug: string): Promise<{
  store: StoreSummary;
  payment: StorefrontPayment;
} | null> {
  try {
    const res = await fetch(`${apiBase}/api/v1/storefront/${slug}`, {
      cache: "no-store",
    });
    if (!res.ok) return null;
    const data = (await res.json()) as {
      store: StoreSummary;
      payment: StorefrontPayment;
    };
    return data;
  } catch {
    return null;
  }
}

type Params = Promise<{ slug: string }>;

export async function generateMetadata({
  params,
}: {
  params: Params;
}): Promise<Metadata> {
  const { slug } = await params;
  const data = await fetchStorefront(slug);
  return {
    title: data ? `Checkout — ${data.store.name}` : "Checkout",
    robots: { index: false, follow: false },
  };
}

export default async function CheckoutPage({ params }: { params: Params }) {
  const { slug } = await params;
  const data = await fetchStorefront(slug);
  if (!data) notFound();

  const { store, payment } = data;

  return (
    <div
      className="min-h-svh bg-neutral-50"
      style={themeStyleForHue(store.theme_hue)}
    >
      <header className="border-b border-neutral-200 bg-white">
        <Container>
          <div className="flex h-14 items-center justify-between gap-3">
            <Link
              href={`/${store.slug}/cart`}
              className="inline-flex items-center gap-1.5 text-sm font-medium text-neutral-600 hover:text-neutral-900"
            >
              <ArrowLeft className="size-3.5" aria-hidden />
              Keranjang
            </Link>
          </div>
        </Container>
      </header>

      <main className="py-8 lg:py-12">
        <Container>
          <div className="mx-auto max-w-3xl">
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
            />
          </div>
        </Container>
      </main>
    </div>
  );
}
