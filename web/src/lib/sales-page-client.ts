// Browser-side helpers for a live Halaman Jualan: ad-click attribution that
// travels with the order, and the funnel counters behind the seller's stats.

const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

const CAMPAIGN_KEYS = ["utm_source", "utm_medium", "utm_campaign", "utm_content", "utm_term"] as const;
const CLICK_KEYS = ["fbclid", "ttclid", "gclid"] as const;

export type Attribution = Partial<
  Record<(typeof CAMPAIGN_KEYS)[number] | (typeof CLICK_KEYS)[number] | "fbp" | "fbc" | "landing_url", string>
>;

const attrKey = (pageId: string) => `sellon:attr:${pageId}`;

function readCookie(name: string): string {
  if (typeof document === "undefined") return "";
  const m = document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`));
  return m ? decodeURIComponent(m[1]) : "";
}

/**
 * Records the ad click that brought the visitor here. Called once on load.
 *
 * Last-click within the session: a visitor who lands from one ad, leaves, and
 * comes back from another is credited to the second. A plain reload (no
 * campaign params in the URL) keeps what was already captured, so the order
 * placed after browsing still carries the original campaign.
 */
export function captureAttribution(pageId: string) {
  if (typeof window === "undefined") return;
  const params = new URLSearchParams(window.location.search);
  const fresh: Attribution = {};
  for (const k of [...CAMPAIGN_KEYS, ...CLICK_KEYS]) {
    const v = params.get(k);
    if (v) fresh[k] = v.slice(0, 500);
  }
  try {
    const hasClick = Object.keys(fresh).length > 0;
    if (!hasClick && sessionStorage.getItem(attrKey(pageId))) return;
    fresh.landing_url = window.location.href.slice(0, 1000);
    sessionStorage.setItem(attrKey(pageId), JSON.stringify(fresh));
  } catch {
    /* storage blocked — the order simply carries no attribution */
  }
}

/**
 * What to send with the order. The _fbp/_fbc cookies are read at submit
 * time because the Meta Pixel sets them asynchronously after consent; when a
 * visitor arrived via an ad but _fbc is not set yet, it is derived from the
 * fbclid exactly as Meta documents (fb.1.<ms>.<fbclid>). The server drops
 * every identifier unless the buyer accepted tracking.
 */
export function readAttribution(pageId: string): Attribution {
  let out: Attribution = {};
  try {
    const raw = sessionStorage.getItem(attrKey(pageId));
    if (raw) out = JSON.parse(raw) as Attribution;
  } catch {
    /* ignore */
  }
  const fbp = readCookie("_fbp");
  const fbc = readCookie("_fbc") || (out.fbclid ? `fb.1.${Date.now()}.${out.fbclid}` : "");
  if (fbp) out.fbp = fbp;
  if (fbc) out.fbc = fbc;
  return out;
}

export type PageEvent = "view" | "cta_click" | "checkout_start";

/**
 * Bumps a funnel counter. "view" is sent once per browser session per page
 * so reloads and back-navigation do not inflate the count; clicks and
 * checkout starts once per session per kind for the same reason.
 */
export function sendPageEvent(storeSlug: string, pageSlug: string, type: PageEvent) {
  if (typeof window === "undefined") return;
  const onceKey = `sellon:pev:${storeSlug}:${pageSlug}:${type}`;
  try {
    if (sessionStorage.getItem(onceKey)) return;
    sessionStorage.setItem(onceKey, "1");
  } catch {
    /* storage blocked — count anyway */
  }
  void fetch(`${apiBase}/api/v1/storefront/${storeSlug}/pages/${pageSlug}/events`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ type }),
    keepalive: true,
  }).catch(() => {});
}
