"use client";

import Script from "next/script";

import { useConsent } from "@/components/storefront/cookie-consent";
import { TRACKER_PATTERNS } from "@/lib/sales-page";

type Props = {
  tiktokPixelId?: string;
  ga4Id?: string;
  gtmId?: string;
  /**
   * GTM loads whatever the container's owner configures, i.e. arbitrary
   * script. Only allowed when the page is served on the seller's own custom
   * domain; on sellon.id it would run in the origin every store and the
   * dashboard share. Decided server-side from the request host.
   */
  gtmAllowed?: boolean;
};

// A Halaman Jualan's own ad trackers, beside the store-wide Meta Pixel the
// storefront layout already mounts. Consent-gated like that Pixel. Each id is
// re-checked against its vendor's exact shape before it goes into a script
// body — the API validates on write; this is the second gate.
export function SalesPageTrackers({ tiktokPixelId = "", ga4Id = "", gtmId = "", gtmAllowed = false }: Props) {
  const consent = useConsent();
  if (consent !== "accepted") return null;

  const tt = TRACKER_PATTERNS.tiktok.test(tiktokPixelId) ? tiktokPixelId : "";
  const ga = TRACKER_PATTERNS.ga4.test(ga4Id) ? ga4Id : "";
  const gtm = gtmAllowed && TRACKER_PATTERNS.gtm.test(gtmId) ? gtmId : "";

  return (
    <>
      {tt && (
        <Script id="sp-tiktok-pixel" strategy="afterInteractive">
          {`
            !function (w, d, t) {
              w.TiktokAnalyticsObject=t;var ttq=w[t]=w[t]||[];ttq.methods=["page","track","identify","instances","debug","on","off","once","ready","alias","group","enableCookie","disableCookie","holdConsent","revokeConsent","grantConsent"],ttq.setAndDefer=function(t,e){t[e]=function(){t.push([e].concat(Array.prototype.slice.call(arguments,0)))}};for(var i=0;i<ttq.methods.length;i++)ttq.setAndDefer(ttq,ttq.methods[i]);ttq.instance=function(t){for(var e=ttq._i[t]||[],n=0;n<ttq.methods.length;n++)ttq.setAndDefer(e,ttq.methods[n]);return e},ttq.load=function(e,n){var r="https://analytics.tiktok.com/i18n/pixel/events.js",o=n&&n.partner;ttq._i=ttq._i||{},ttq._i[e]=[],ttq._i[e]._u=r,ttq._t=ttq._t||{},ttq._t[e]=+new Date,ttq._o=ttq._o||{},ttq._o[e]=n||{};n=document.createElement("script");n.type="text/javascript",n.async=!0,n.src=r+"?sdkid="+e+"&lib="+t;e=document.getElementsByTagName("script")[0];e.parentNode.insertBefore(n,e)};
              ttq.load(${JSON.stringify(tt)});
              ttq.page();
            }(window, document, 'ttq');
          `}
        </Script>
      )}
      {ga && (
        <>
          <Script
            id="sp-ga4-lib"
            src={`https://www.googletagmanager.com/gtag/js?id=${ga}`}
            strategy="afterInteractive"
          />
          <Script id="sp-ga4" strategy="afterInteractive">
            {`
              window.dataLayer = window.dataLayer || [];
              if (typeof window.gtag !== 'function') {
                window.gtag = function(){ window.dataLayer.push(arguments); };
                window.gtag('js', new Date());
              }
              window.gtag('config', ${JSON.stringify(ga)});
              window.__sellonSellerGa4 = ${JSON.stringify(ga)};
            `}
          </Script>
        </>
      )}
      {gtm && (
        <Script id="sp-gtm" strategy="afterInteractive">
          {`
            (function(w,d,s,l,i){w[l]=w[l]||[];w[l].push({'gtm.start':new Date().getTime(),event:'gtm.js'});var f=d.getElementsByTagName(s)[0],j=d.createElement(s),dl=l!='dataLayer'?'&l='+l:'';j.async=true;j.src='https://www.googletagmanager.com/gtm.js?id='+i+dl;f.parentNode.insertBefore(j,f);})(window,document,'script','dataLayer',${JSON.stringify(gtm)});
            window.__sellonSellerGtm = true;
          `}
        </Script>
      )}
    </>
  );
}
