import type { ComponentProps } from "react";

import type { CheckoutWizard } from "@/components/storefront/checkout-wizard";
import type { PublicPreorder } from "@/lib/preorder";
import type { CheckoutConfig, ModifierGroup } from "@/lib/types";

/** A product as the public storefront endpoint returns it. */
export type SPProduct = {
  id: string;
  slug: string;
  name: string;
  description?: string;
  price_cents: number;
  compare_at_price_cents?: number;
  stock: number;
  photo_urls?: string[];
  has_variants: boolean;
  product_type?: "physical" | "digital" | "course";
  track_stock?: boolean;
  preorder?: PublicPreorder;
  variants?: { id: string; name: string; price_cents: number; stock: number }[];
  modifiers?: ModifierGroup[];
  /** Pages-only PDF the seller lets buyers read before paying (digital). */
  preview_pdf_url?: string;
  preview_pages?: number;
  preview_total_pages?: number;
};

/** The store fields a page needs, from the same public endpoint. */
export type SPStore = {
  id: string;
  slug: string;
  name: string;
  logo_url?: string;
  whatsapp_number: string;
  theme_hue: number;
  is_open: boolean;
  accepting_orders?: boolean;
  accepting_orders_reason?: "" | "store_closed" | "order_limit";
  checkout_config?: CheckoutConfig;
  delivery_dates?: string[];
  tax_enabled?: boolean;
  tax_bps?: number;
  tax_inclusive?: boolean;
  tax_label?: string;
};

export type SPPayment = ComponentProps<typeof CheckoutWizard>["payment"];

/**
 * "live" is the public page: real checkout, real events. "preview" is the
 * editor: same layout, but nothing is sent anywhere and the checkout is a
 * placeholder.
 */
export type SPMode = "live" | "preview";

export type SPPageRef = { id: string; slug: string; title: string };
