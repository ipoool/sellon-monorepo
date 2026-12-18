// Storefront conversion events, sent to every ad tracker the seller has on the
// page. Named for Meta because that was the first and is still the one every
// storefront page loads; the same calls now also reach the TikTok Pixel and
// the seller's GA4 / GTM when a Halaman Jualan mounted them.
//
// Every vendor call no-ops when its script isn't loaded, so call sites stay
// simple. All money values are in IDR (Rupiah), matching the catalog feed +
// CAPI.

type FbqContent = { id: string; quantity: number; item_price?: number };

type TikTokQueue = {
  track: (event: string, params?: Record<string, unknown>, options?: Record<string, unknown>) => void;
};

declare global {
  interface Window {
    fbq?: (...args: unknown[]) => void;
    ttq?: TikTokQueue;
    gtag?: (...args: unknown[]) => void;
    dataLayer?: unknown[];
    /**
     * The seller's own GA4 measurement id, set by SalesPageTrackers. The
     * platform's GA (root layout) shares the global gtag, so seller events
     * are always addressed with send_to — otherwise they would land in
     * SellOn's analytics property.
     */
    __sellonSellerGa4?: string;
    /** True while the seller's GTM container is mounted (custom domain only). */
    __sellonSellerGtm?: boolean;
  }
}

// Cookie-consent gate. Mirrors CONSENT_KEY in components/storefront/cookie-consent
// (duplicated as a literal so this module stays free of React imports). The
// vendor scripts are only mounted after consent, but a stale global can
// survive a "Tolak" click in the same tab — so every track call re-checks.
function consentGranted(): boolean {
  try {
    return localStorage.getItem("sellon:cookie-consent") === "accepted";
  } catch {
    return false;
  }
}

function fbq(...args: unknown[]) {
  if (typeof window === "undefined" || !consentGranted()) return;
  if (typeof window.fbq === "function") {
    window.fbq(...args);
  }
}

function ttq(event: string, params: Record<string, unknown>, eventId?: string) {
  if (typeof window === "undefined" || !consentGranted()) return;
  if (window.ttq && typeof window.ttq.track === "function") {
    window.ttq.track(event, params, eventId ? { event_id: eventId } : undefined);
  }
}

function sellerGa(event: string, params: Record<string, unknown>) {
  if (typeof window === "undefined" || !consentGranted()) return;
  const id = window.__sellonSellerGa4;
  if (id && typeof window.gtag === "function") {
    window.gtag("event", event, { ...params, send_to: id });
  }
  if (window.__sellonSellerGtm && Array.isArray(window.dataLayer)) {
    // GA4 ecommerce shape, so a seller's GTM tags can use the built-in
    // variables. Clearing ecommerce first is GTM's documented pattern.
    window.dataLayer.push({ ecommerce: null });
    window.dataLayer.push({ event, ecommerce: params });
  }
}

function ttContents(contents: FbqContent[]) {
  return contents.map((c) => ({
    content_id: c.id,
    content_type: "product",
    quantity: c.quantity,
    price: c.item_price,
  }));
}

function gaItems(contents: FbqContent[]) {
  return contents.map((c) => ({
    item_id: c.id,
    quantity: c.quantity,
    price: c.item_price,
  }));
}

export function trackViewContent(productId: string, valueRupiah: number) {
  fbq("track", "ViewContent", {
    content_type: "product",
    content_ids: [productId],
    currency: "IDR",
    value: valueRupiah,
  });
  ttq("ViewContent", {
    contents: [{ content_id: productId, content_type: "product" }],
    currency: "IDR",
    value: valueRupiah,
  });
  sellerGa("view_item", {
    currency: "IDR",
    value: valueRupiah,
    items: [{ item_id: productId }],
  });
}

export function trackAddToCart(productId: string, valueRupiah: number, quantity = 1) {
  fbq("track", "AddToCart", {
    content_type: "product",
    content_ids: [productId],
    contents: [{ id: productId, quantity }],
    currency: "IDR",
    value: valueRupiah,
  });
  ttq("AddToCart", {
    contents: [{ content_id: productId, content_type: "product", quantity }],
    currency: "IDR",
    value: valueRupiah,
  });
  sellerGa("add_to_cart", {
    currency: "IDR",
    value: valueRupiah,
    items: [{ item_id: productId, quantity }],
  });
}

export function trackInitiateCheckout(contents: FbqContent[], valueRupiah: number) {
  fbq("track", "InitiateCheckout", {
    content_type: "product",
    content_ids: contents.map((c) => c.id),
    contents,
    currency: "IDR",
    value: valueRupiah,
    num_items: contents.reduce((s, c) => s + c.quantity, 0),
  });
  ttq("InitiateCheckout", { contents: ttContents(contents), currency: "IDR", value: valueRupiah });
  sellerGa("begin_checkout", { currency: "IDR", value: valueRupiah, items: gaItems(contents) });
}

// Purchase carries an explicit eventID = order_number so Meta deduplicates this
// browser event against the authoritative server-side Conversions API event.
export function trackPurchase(
  orderNumber: string,
  contents: FbqContent[],
  valueRupiah: number,
) {
  fbq(
    "track",
    "Purchase",
    {
      content_type: "product",
      content_ids: contents.map((c) => c.id),
      contents,
      currency: "IDR",
      value: valueRupiah,
    },
    { eventID: orderNumber },
  );
  ttq(
    "CompletePayment",
    { contents: ttContents(contents), currency: "IDR", value: valueRupiah },
    orderNumber,
  );
  sellerGa("purchase", {
    transaction_id: orderNumber,
    currency: "IDR",
    value: valueRupiah,
    items: gaItems(contents),
  });
}

/**
 * A buyer opened a chat with the seller (WhatsApp button on a Halaman
 * Jualan). For sellers who close by chat this IS the conversion their ads
 * optimise for.
 */
export function trackLead(label: string) {
  fbq("track", "Lead", { content_name: label });
  ttq("Contact", { content_name: label });
  sellerGa("generate_lead", { method: "whatsapp", label });
}
