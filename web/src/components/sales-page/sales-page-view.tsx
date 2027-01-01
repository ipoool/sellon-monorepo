"use client";

import { useEffect, useMemo, useRef, useState, type MouseEvent, type ReactNode } from "react";
import {
  BadgeCheck,
  Check,
  ChevronDown,
  Clock,
  Gift,
  Heart,
  Leaf,
  MessageCircle,
  ShieldCheck,
  Smile,
  Sparkles,
  Star,
  Truck,
  Zap,
  type LucideIcon,
} from "lucide-react";

import { Markdown } from "@/components/ui/markdown";
import { PreorderInfo } from "@/components/storefront/preorder-note";
import { formatRupiah } from "@/lib/format";
import { trackLead, trackViewContent } from "@/lib/meta-pixel";
import {
  ORDER_ANCHOR,
  hasOrderForm,
  referencedProductIds,
  safeUrl,
  youtubeId,
  type FeatureIcon,
  type PageButton,
  type SalesPageContent,
  type SalesSection,
  type SectionBg,
} from "@/lib/sales-page";
import { captureAttribution, sendPageEvent } from "@/lib/sales-page-client";
import { themeStyleForHue } from "@/lib/storefront-theme";
import { cn } from "@/lib/utils";
import { waLink } from "@/lib/whatsapp";

import { PdfPreviewButton } from "@/components/storefront/pdf-preview-dialog";

import { SalesPageOrderForm } from "./order-form";
import { ProductPhotos } from "./product-photos";
import type { SPMode, SPPageRef, SPPayment, SPProduct, SPStore } from "./types";

const ICONS: Record<FeatureIcon, LucideIcon> = {
  check: Check,
  star: Star,
  heart: Heart,
  shield: ShieldCheck,
  truck: Truck,
  clock: Clock,
  gift: Gift,
  leaf: Leaf,
  sparkles: Sparkles,
  badge: BadgeCheck,
  smile: Smile,
  zap: Zap,
};

type Props = {
  content: SalesPageContent;
  page: SPPageRef;
  store: SPStore;
  products: SPProduct[];
  payment: SPPayment | null;
  mode: SPMode;
  /** Editor only: highlight and select a section by clicking it. */
  selectedId?: string | null;
  onSelect?: (id: string) => void;
};

type Ctx = {
  store: SPStore;
  page: SPPageRef;
  products: SPProduct[];
  mode: SPMode;
  orderTarget: string;
  firstOrderFormId: string | null;
  wide: boolean;
};

// ── Buttons ──────────────────────────────────────────────────────────────

function useButtonHref(ctx: Ctx) {
  return (b: PageButton): string => {
    switch (b.action) {
      case "order":
        return ctx.orderTarget;
      case "whatsapp":
        return ctx.store.whatsapp_number
          ? waLink(ctx.store.whatsapp_number, b.wa_message || `Halo ${ctx.store.name}, saya mau tanya soal ${ctx.page.title}.`)
          : "";
      case "url":
        return safeUrl(b.url);
    }
  };
}

function PageButtonLink({
  button,
  ctx,
  variant = "primary",
  className,
}: {
  button: PageButton;
  ctx: Ctx;
  variant?: "primary" | "secondary" | "inverse";
  className?: string;
}) {
  const href = useButtonHref(ctx)(button);
  if (!href || !button.label) return null;
  const external = button.action !== "order" && /^https?:\/\//i.test(href);
  const isWA = button.action === "whatsapp";

  function onClick(e: MouseEvent<HTMLAnchorElement>) {
    if (ctx.mode === "preview") {
      e.preventDefault();
      return;
    }
    if (button.action === "order") return;
    sendPageEvent(ctx.store.slug, ctx.page.slug, "cta_click");
    if (isWA) trackLead(ctx.page.title);
  }

  return (
    <a
      href={href}
      onClick={onClick}
      target={external ? "_blank" : undefined}
      rel={external ? "noopener noreferrer" : undefined}
      className={cn(
        "inline-flex min-h-12 items-center justify-center gap-2 rounded-xl px-6 py-3 text-center text-base font-semibold transition-all active:scale-[0.98]",
        variant === "primary" &&
          (isWA
            ? "bg-success text-white shadow-card hover:opacity-90"
            : "bg-brand-600 text-white shadow-card hover:bg-brand-700"),
        variant === "secondary" && "border border-current/20 bg-transparent hover:bg-black/5",
        variant === "inverse" && "bg-white text-brand-800 shadow-card hover:bg-brand-50",
        className,
      )}
    >
      {isWA && <MessageCircle className="size-5 shrink-0" aria-hidden />}
      {button.label}
    </a>
  );
}

// ── Section shell ────────────────────────────────────────────────────────

function sectionTone(bg: SectionBg | undefined, pageDark: boolean): "light" | "dark" {
  if (bg === "dark") return "dark";
  if (bg === "soft" || bg === "tinted") return "light";
  return pageDark ? "dark" : "light";
}

const BG_CLASS: Record<SectionBg, string> = {
  default: "",
  soft: "bg-neutral-50",
  tinted: "bg-brand-50",
  dark: "bg-neutral-900",
};

function Container({ ctx, children, className }: { ctx: Ctx; children: ReactNode; className?: string }) {
  return (
    <div className={cn("mx-auto w-full px-4 @2xl:px-6", ctx.wide ? "max-w-5xl" : "max-w-2xl", className)}>{children}</div>
  );
}

function Heading({ children, dark, className }: { children: ReactNode; dark: boolean; className?: string }) {
  return (
    <h2
      className={cn(
        "font-display text-2xl font-bold tracking-tight text-balance @2xl:text-3xl",
        dark ? "text-white" : "text-neutral-900",
        className,
      )}
    >
      {children}
    </h2>
  );
}

// ── Sections ─────────────────────────────────────────────────────────────

function Hero({ s, ctx, dark }: { s: Extract<SalesSection, { type: "hero" }>; ctx: Ctx; dark: boolean }) {
  const img = safeUrl(s.image_url);
  const split = s.layout === "split" && !!img;
  const muted = dark ? "text-neutral-300" : "text-neutral-600";
  return (
    <Container ctx={ctx}>
      <div
        className={cn(
          "grid items-center gap-8",
          split && "@3xl:grid-cols-2 @3xl:gap-10",
          !split && "text-center",
        )}
      >
        <div className={cn("flex flex-col gap-4", !split && "items-center")}>
          {s.eyebrow && (
            <span
              className={cn(
                "w-fit rounded-full px-3 py-1 text-xs font-semibold uppercase tracking-wider",
                dark ? "bg-white/10 text-brand-200" : "bg-brand-100 text-brand-800",
              )}
            >
              {s.eyebrow}
            </span>
          )}
          {s.headline && (
            <h1
              className={cn(
                "font-display text-3xl font-extrabold leading-[1.1] tracking-tight text-balance",
                "@2xl:text-4xl @5xl:text-5xl",
                dark ? "text-white" : "text-neutral-900",
              )}
            >
              {s.headline}
            </h1>
          )}
          {s.subheadline && <p className={cn("max-w-prose text-base text-pretty @2xl:text-lg", muted)}>{s.subheadline}</p>}
          <div className={cn("mt-2 flex flex-col gap-3 @2xl:flex-row", !split && "@2xl:justify-center")}>
            <PageButtonLink button={s.cta} ctx={ctx} />
            {s.secondary_cta && <PageButtonLink button={s.secondary_cta} ctx={ctx} variant="secondary" />}
          </div>
        </div>
        {img && (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={img}
            alt=""
            className={cn("w-full rounded-2xl object-cover shadow-elevated", !split && "mx-auto max-w-xl")}
          />
        )}
      </div>
    </Container>
  );
}

function TextBlock({ s, ctx, dark }: { s: Extract<SalesSection, { type: "text" }>; ctx: Ctx; dark: boolean }) {
  return (
    <Container ctx={ctx} className={s.align === "center" ? "text-center" : ""}>
      {s.title && <Heading dark={dark} className="mb-4">{s.title}</Heading>}
      {s.body && (
        <Markdown
          className={cn(
            "text-base @2xl:text-lg",
            dark &&
              "[&_blockquote]:text-neutral-300 [&_h1]:text-white [&_h2]:text-white [&_h3]:text-white [&_li]:text-neutral-300 [&_ol]:text-neutral-300 [&_p]:text-neutral-300 [&_strong]:text-white [&_ul]:text-neutral-300",
            s.align === "center" && "[&_ol]:inline-block [&_ol]:text-left [&_ul]:inline-block [&_ul]:text-left",
          )}
        >
          {s.body}
        </Markdown>
      )}
    </Container>
  );
}

function ImageBlock({ s, ctx, dark }: { s: Extract<SalesSection, { type: "image" }>; ctx: Ctx; dark: boolean }) {
  const img = safeUrl(s.image_url);
  if (!img) return ctx.mode === "preview" ? <Placeholder ctx={ctx} text="Unggah gambar di panel kiri" /> : null;
  const link = safeUrl(s.link_url);
  // eslint-disable-next-line @next/next/no-img-element
  const picture = <img src={img} alt={s.caption} className={cn("w-full object-cover", s.width === "contained" && "rounded-2xl")} />;
  const body = (
    <figure>
      {link ? (
        <a href={link} target="_blank" rel="noopener noreferrer" onClick={(e) => ctx.mode === "preview" && e.preventDefault()}>
          {picture}
        </a>
      ) : (
        picture
      )}
      {s.caption && (
        <figcaption className={cn("mt-2 px-4 text-center text-sm", dark ? "text-neutral-400" : "text-neutral-500")}>{s.caption}</figcaption>
      )}
    </figure>
  );
  return s.width === "full" ? body : <Container ctx={ctx}>{body}</Container>;
}

function VideoBlock({ s, ctx, dark }: { s: Extract<SalesSection, { type: "video" }>; ctx: Ctx; dark: boolean }) {
  const id = youtubeId(s.url);
  return (
    <Container ctx={ctx}>
      {s.title && <Heading dark={dark} className="mb-5 text-center">{s.title}</Heading>}
      {id ? (
        <div className="aspect-video overflow-hidden rounded-2xl bg-black shadow-elevated">
          <iframe
            src={`https://www.youtube-nocookie.com/embed/${id}?rel=0`}
            title={s.title || "Video"}
            className="size-full"
            loading="lazy"
            allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
            allowFullScreen
          />
        </div>
      ) : ctx.mode === "preview" ? (
        <Placeholder ctx={ctx} text="Tempel link YouTube di panel kiri" bare />
      ) : null}
    </Container>
  );
}

function Features({ s, ctx, dark }: { s: Extract<SalesSection, { type: "features" }>; ctx: Ctx; dark: boolean }) {
  const cols = s.columns === 3 ? "@2xl:grid-cols-2 @5xl:grid-cols-3" : s.columns === 2 ? "@2xl:grid-cols-2" : "";
  return (
    <Container ctx={ctx}>
      {(s.title || s.subtitle) && (
        <div className="mb-8 text-center">
          {s.title && <Heading dark={dark}>{s.title}</Heading>}
          {s.subtitle && <p className={cn("mx-auto mt-2 max-w-xl", dark ? "text-neutral-300" : "text-neutral-600")}>{s.subtitle}</p>}
        </div>
      )}
      <ul className={cn("grid gap-4", cols)}>
        {s.items.map((it, i) => {
          const Icon = ICONS[it.icon] ?? Check;
          return (
            <li
              key={i}
              className={cn(
                "flex gap-3 rounded-2xl p-4",
                dark ? "bg-white/5" : "bg-white shadow-soft ring-1 ring-neutral-200/70",
              )}
            >
              <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-brand-100 text-brand-700">
                <Icon className="size-5" aria-hidden />
              </span>
              <div className="min-w-0">
                {it.title && <p className={cn("font-semibold", dark ? "text-white" : "text-neutral-900")}>{it.title}</p>}
                {it.text && <p className={cn("mt-0.5 text-sm", dark ? "text-neutral-300" : "text-neutral-600")}>{it.text}</p>}
              </div>
            </li>
          );
        })}
      </ul>
    </Container>
  );
}

function Steps({ s, ctx, dark }: { s: Extract<SalesSection, { type: "steps" }>; ctx: Ctx; dark: boolean }) {
  return (
    <Container ctx={ctx}>
      {s.title && <Heading dark={dark} className="mb-8 text-center">{s.title}</Heading>}
      <ol className="flex flex-col gap-5">
        {s.items.map((it, i) => (
          <li key={i} className="flex gap-4">
            <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-brand-600 font-display text-sm font-bold text-white">
              {i + 1}
            </span>
            <div className="pt-1">
              {it.title && <p className={cn("font-semibold", dark ? "text-white" : "text-neutral-900")}>{it.title}</p>}
              {it.text && <p className={cn("mt-0.5 text-sm", dark ? "text-neutral-300" : "text-neutral-600")}>{it.text}</p>}
            </div>
          </li>
        ))}
      </ol>
    </Container>
  );
}

function Stars({ n }: { n: number }) {
  return (
    <span className="flex gap-0.5" aria-label={`${n} dari 5 bintang`}>
      {[1, 2, 3, 4, 5].map((i) => (
        <Star key={i} className={cn("size-4", i <= n ? "fill-warning text-warning" : "text-neutral-300")} aria-hidden />
      ))}
    </span>
  );
}

function Testimonials({ s, ctx, dark }: { s: Extract<SalesSection, { type: "testimonials" }>; ctx: Ctx; dark: boolean }) {
  const cols = ctx.wide ? "@2xl:grid-cols-2 @5xl:grid-cols-3" : "@2xl:grid-cols-2";
  return (
    <Container ctx={ctx}>
      {s.title && <Heading dark={dark} className="mb-8 text-center">{s.title}</Heading>}
      <ul className={cn("grid gap-4", cols)}>
        {s.items.map((it, i) => {
          const photo = safeUrl(it.photo_url);
          return (
            <li key={i} className="flex flex-col gap-3 rounded-2xl bg-white p-5 text-neutral-900 shadow-card ring-1 ring-neutral-200/70">
              {it.rating > 0 && <Stars n={it.rating} />}
              <p className="text-sm leading-relaxed text-neutral-700">“{it.text}”</p>
              <div className="mt-auto flex items-center gap-3 pt-1">
                {photo ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img src={photo} alt="" className="size-10 rounded-full object-cover" />
                ) : (
                  <span className="flex size-10 items-center justify-center rounded-full bg-brand-100 text-sm font-bold text-brand-800">
                    {(it.name || "?").slice(0, 1).toUpperCase()}
                  </span>
                )}
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold">{it.name}</p>
                  {it.role && <p className="truncate text-xs text-neutral-500">{it.role}</p>}
                </div>
              </div>
            </li>
          );
        })}
      </ul>
    </Container>
  );
}

function Gallery({ s, ctx, dark }: { s: Extract<SalesSection, { type: "gallery" }>; ctx: Ctx; dark: boolean }) {
  const images = s.images.filter((im) => safeUrl(im.image_url));
  if (images.length === 0) {
    return ctx.mode === "preview" ? <Placeholder ctx={ctx} text="Tambahkan foto galeri di panel kiri" /> : null;
  }
  return (
    <Container ctx={ctx}>
      {s.title && <Heading dark={dark} className="mb-6 text-center">{s.title}</Heading>}
      <ul className={cn("grid grid-cols-2 gap-3", s.columns === 3 && "@2xl:grid-cols-3")}>
        {images.map((im, i) => (
          <li key={i}>
            <figure>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={safeUrl(im.image_url)} alt={im.caption} className="aspect-square w-full rounded-xl object-cover" />
              {im.caption && (
                <figcaption className={cn("mt-1.5 text-xs", dark ? "text-neutral-400" : "text-neutral-500")}>{im.caption}</figcaption>
              )}
            </figure>
          </li>
        ))}
      </ul>
    </Container>
  );
}

function Faq({ s, ctx, dark }: { s: Extract<SalesSection, { type: "faq" }>; ctx: Ctx; dark: boolean }) {
  return (
    <Container ctx={ctx}>
      {s.title && <Heading dark={dark} className="mb-6 text-center">{s.title}</Heading>}
      <div className="flex flex-col gap-2">
        {s.items.map((it, i) => (
          <details
            key={i}
            className={cn(
              "group rounded-xl px-4 py-3",
              dark ? "bg-white/5" : "bg-white shadow-soft ring-1 ring-neutral-200/70",
            )}
          >
            <summary
              className={cn(
                "flex cursor-pointer list-none items-center justify-between gap-3 font-semibold [&::-webkit-details-marker]:hidden",
                dark ? "text-white" : "text-neutral-900",
              )}
            >
              {it.q}
              <ChevronDown className="size-4 shrink-0 transition-transform group-open:rotate-180" aria-hidden />
            </summary>
            <p className={cn("mt-2 whitespace-pre-line text-sm leading-relaxed", dark ? "text-neutral-300" : "text-neutral-600")}>
              {it.a}
            </p>
          </details>
        ))}
      </div>
    </Container>
  );
}

function useNow(intervalMs: number): number | null {
  // null until mounted: the server's clock and the visitor's differ, and a
  // countdown rendered on both would never hydrate cleanly.
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    const tick = () => setNow(Date.now());
    tick();
    const t = window.setInterval(tick, intervalMs);
    return () => window.clearInterval(t);
  }, [intervalMs]);
  return now;
}

function Countdown({ s, ctx, dark }: { s: Extract<SalesSection, { type: "countdown" }>; ctx: Ctx; dark: boolean }) {
  const now = useNow(1000);
  const end = Date.parse(s.ends_at);
  if (Number.isNaN(end)) return null;
  const left = now === null ? null : Math.max(0, end - now);
  const expired = left === 0;
  const parts =
    left === null
      ? null
      : [
          { v: Math.floor(left / 86400000), l: "Hari" },
          { v: Math.floor((left / 3600000) % 24), l: "Jam" },
          { v: Math.floor((left / 60000) % 60), l: "Menit" },
          { v: Math.floor((left / 1000) % 60), l: "Detik" },
        ];
  return (
    <Container ctx={ctx} className="text-center">
      {expired ? (
        <p className={cn("font-display text-xl font-bold", dark ? "text-white" : "text-neutral-900")}>
          {s.expired_text || "Promo sudah berakhir"}
        </p>
      ) : (
        <>
          {s.title && (
            <p className={cn("mb-3 text-sm font-semibold uppercase tracking-wider", dark ? "text-brand-200" : "text-brand-700")}>{s.title}</p>
          )}
          <div className="flex justify-center gap-2 @2xl:gap-3" role="timer" aria-live="off">
            {(parts ?? [{ v: 0, l: "Hari" }, { v: 0, l: "Jam" }, { v: 0, l: "Menit" }, { v: 0, l: "Detik" }]).map((p) => (
              <div
                key={p.l}
                className={cn(
                  "flex w-16 flex-col items-center rounded-xl py-2 @2xl:w-20",
                  dark ? "bg-white/10 text-white" : "bg-white text-neutral-900 shadow-card",
                )}
              >
                <span className="font-display text-2xl font-extrabold tabular-nums @2xl:text-3xl">
                  {parts ? String(p.v).padStart(2, "0") : "--"}
                </span>
                <span className={cn("text-[11px] uppercase", dark ? "text-neutral-300" : "text-neutral-500")}>{p.l}</span>
              </div>
            ))}
          </div>
        </>
      )}
    </Container>
  );
}

function Offer({ s, ctx, dark }: { s: Extract<SalesSection, { type: "offer" }>; ctx: Ctx; dark: boolean }) {
  const p = ctx.products.find((x) => x.id === s.product_id);
  if (!p) return ctx.mode === "preview" ? <Placeholder ctx={ctx} text="Pilih produk untuk kartu penawaran" /> : null;
  const compare = p.compare_at_price_cents ?? 0;
  const off = compare > p.price_cents ? Math.round(((compare - p.price_cents) / compare) * 100) : 0;
  const photo = safeUrl(p.photo_urls?.[0]);
  return (
    <Container ctx={ctx}>
      <div
        className={cn(
          "relative mx-auto max-w-md overflow-hidden rounded-3xl bg-white text-neutral-900 shadow-popout ring-2 ring-brand-500",
          dark && "ring-brand-400",
        )}
      >
        {s.badge && photo && (
          <span className="absolute right-4 top-4 z-10 rounded-full bg-brand-600 px-3 py-1 text-xs font-bold text-white shadow">
            {s.badge}
          </span>
        )}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        {photo && <img src={photo} alt="" className="aspect-[4/3] w-full object-cover" />}
        <div className="flex flex-col gap-4 p-6">
          {s.badge && !photo && (
            <span className="w-fit rounded-full bg-brand-600 px-3 py-1 text-xs font-bold text-white">{s.badge}</span>
          )}
          <h3 className="font-display text-xl font-bold">{s.headline || p.name}</h3>
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            {off > 0 && <span className="text-base text-neutral-400 line-through">{formatRupiah(compare)}</span>}
            <span className="font-display text-3xl font-extrabold text-brand-700">{formatRupiah(p.price_cents)}</span>
            {off > 0 && (
              <span className="rounded-md bg-danger/10 px-2 py-0.5 text-xs font-bold text-danger">Hemat {off}%</span>
            )}
          </div>
          <PreorderInfo preorder={p.preorder} />
          {s.bullets.filter(Boolean).length > 0 && (
            <ul className="flex flex-col gap-2">
              {s.bullets.filter(Boolean).map((b, i) => (
                <li key={i} className="flex gap-2 text-sm text-neutral-700">
                  <Check className="mt-0.5 size-4 shrink-0 text-brand-600" aria-hidden />
                  {b}
                </li>
              ))}
            </ul>
          )}
          <PageButtonLink button={s.cta} ctx={ctx} className="w-full" />
          {p.preview_pdf_url && (
            <PdfPreviewButton
              url={p.preview_pdf_url}
              title={p.name}
              pages={p.preview_pages ?? 1}
              totalPages={p.preview_total_pages ?? p.preview_pages ?? 1}
              className="w-full"
            />
          )}
        </div>
      </div>
    </Container>
  );
}

function ProductDetail({ s, ctx, dark }: { s: Extract<SalesSection, { type: "product" }>; ctx: Ctx; dark: boolean }) {
  const p = ctx.products.find((x) => x.id === s.product_id);
  if (!p) return ctx.mode === "preview" ? <Placeholder ctx={ctx} text="Pilih produk untuk section Detail Produk" /> : null;
  const compare = p.compare_at_price_cents ?? 0;
  const off = compare > p.price_cents ? Math.round(((compare - p.price_cents) / compare) * 100) : 0;
  const hasPhotos = (p.photo_urls ?? []).some((u) => safeUrl(u));
  return (
    <Container ctx={ctx}>
      <div className={cn("grid gap-6", hasPhotos && ctx.wide && "@3xl:grid-cols-2 @3xl:items-start @3xl:gap-10")}>
        {hasPhotos && <ProductPhotos photos={p.photo_urls ?? []} name={p.name} />}
        <div className="flex flex-col gap-4">
          <h2 className={cn("font-display text-2xl font-bold tracking-tight text-balance @2xl:text-3xl", dark ? "text-white" : "text-neutral-900")}>
            {s.headline || p.name}
          </h2>
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            {off > 0 && <span className={cn("text-base line-through", dark ? "text-neutral-400" : "text-neutral-400")}>{formatRupiah(compare)}</span>}
            <span className={cn("font-display text-3xl font-extrabold", dark ? "text-brand-300" : "text-brand-700")}>
              {formatRupiah(p.price_cents)}
            </span>
            {off > 0 && <span className="rounded-md bg-danger/10 px-2 py-0.5 text-xs font-bold text-danger">Hemat {off}%</span>}
          </div>
          <PreorderInfo preorder={p.preorder} />
          {s.show_description && p.description && (
            <p className={cn("whitespace-pre-line text-sm leading-relaxed @2xl:text-base", dark ? "text-neutral-300" : "text-neutral-700")}>
              {p.description}
            </p>
          )}
          <div className="flex flex-col gap-2 @2xl:flex-row">
            <PageButtonLink button={s.cta} ctx={ctx} />
            {p.preview_pdf_url && (
              <PdfPreviewButton
                url={p.preview_pdf_url}
                title={p.name}
                pages={p.preview_pages ?? 1}
                totalPages={p.preview_total_pages ?? p.preview_pages ?? 1}
                className="min-h-12"
              />
            )}
          </div>
        </div>
      </div>
    </Container>
  );
}

function CtaBlock({ s, ctx }: { s: Extract<SalesSection, { type: "cta" }>; ctx: Ctx }) {
  return (
    <Container ctx={ctx}>
      <div className="rounded-3xl bg-gradient-to-br from-brand-600 to-brand-800 px-6 py-10 text-center text-white shadow-elevated @2xl:px-10">
        {s.title && <h2 className="font-display text-2xl font-bold text-balance @2xl:text-3xl">{s.title}</h2>}
        {s.text && <p className="mx-auto mt-3 max-w-xl text-brand-50/90">{s.text}</p>}
        <div className="mt-6 flex justify-center">
          <PageButtonLink button={s.button} ctx={ctx} variant={s.button.action === "whatsapp" ? "primary" : "inverse"} />
        </div>
      </div>
    </Container>
  );
}

function Placeholder({ ctx, text, bare }: { ctx: Ctx; text: string; bare?: boolean }) {
  const box = (
    <div className="rounded-2xl border border-dashed border-neutral-300 bg-neutral-50/70 p-8 text-center text-sm text-neutral-500">{text}</div>
  );
  return bare ? box : <Container ctx={ctx}>{box}</Container>;
}

// ── Page ─────────────────────────────────────────────────────────────────

function isEmptySection(s: SalesSection, products: SPProduct[]): boolean {
  switch (s.type) {
    case "image":
      return !safeUrl(s.image_url);
    case "video":
      return !youtubeId(s.url) && !s.title;
    case "gallery":
      return !s.images.some((im) => safeUrl(im.image_url));
    case "offer":
    case "product":
      return !products.some((p) => p.id === s.product_id);
    case "order_form":
      return !s.product_ids.some((id) => products.some((p) => p.id === id));
    case "countdown":
      return Number.isNaN(Date.parse(s.ends_at));
    case "features":
    case "steps":
    case "testimonials":
    case "faq":
      return s.items.length === 0 && !s.title;
    default:
      return false;
  }
}

const PAD: Record<SalesSection["type"], string> = {
  hero: "py-10 @2xl:py-16",
  spacer: "",
  countdown: "py-6",
  product: "py-10",
  image: "py-6",
  text: "py-10",
  video: "py-10",
  features: "py-12",
  steps: "py-12",
  testimonials: "py-12",
  gallery: "py-10",
  faq: "py-12",
  offer: "py-12",
  order_form: "py-12",
  cta: "py-10",
};

export function SalesPageView({
  content,
  page,
  store,
  products,
  payment,
  mode,
  selectedId,
  onSelect,
}: Props) {
  const { settings, sections } = content;
  const pageDark = settings.background === "dark";
  const firstOrderForm = sections.find((s) => s.type === "order_form" && s.product_ids.length > 0) ?? null;
  const offerProduct = sections.find((s) => s.type === "offer" && s.product_id);
  const offerSlug =
    offerProduct && offerProduct.type === "offer"
      ? products.find((p) => p.id === offerProduct.product_id)?.slug
      : undefined;

  const ctx: Ctx = {
    store,
    page,
    products,
    mode,
    // "Pesan" scrolls to the form when the page has one; otherwise it opens
    // the offered product, or the store itself as a last resort.
    orderTarget: hasOrderForm(content)
      ? `#${ORDER_ANCHOR}`
      : offerSlug
        ? `/${store.slug}/product/${offerSlug}`
        : `/${store.slug}`,
    firstOrderFormId: firstOrderForm?.id ?? null,
    wide: settings.width === "wide",
  };

  // Live page: record the ad click, count the view, and report ViewContent
  // for the page's main product so ad sets can optimise on it.
  const mainProductId = useMemo(() => referencedProductIds(content)[0] ?? "", [content]);
  const mainProduct = products.find((p) => p.id === mainProductId);
  useEffect(() => {
    if (mode !== "live") return;
    captureAttribution(page.id);
    sendPageEvent(store.slug, page.slug, "view");
    if (mainProduct) trackViewContent(mainProduct.id, mainProduct.price_cents / 100);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode, page.id]);

  // The sticky bar hides while the order form itself is on screen — a
  // "Pesan Sekarang" bar floating over the form it points to is noise.
  const formRef = useRef<HTMLElement | null>(null);
  const [formVisible, setFormVisible] = useState(false);
  useEffect(() => {
    const el = formRef.current;
    if (!el || typeof IntersectionObserver === "undefined") return;
    const io = new IntersectionObserver(([e]) => setFormVisible(e.isIntersecting), { threshold: 0.05 });
    io.observe(el);
    return () => io.disconnect();
  }, [firstOrderForm?.id]);

  const stickyHref = useButtonHref(ctx)(settings.sticky_cta.button);
  const showSticky = settings.sticky_cta.enabled && !!stickyHref && !formVisible;
  const waFloat =
    settings.floating_whatsapp.enabled && store.whatsapp_number
      ? waLink(store.whatsapp_number, settings.floating_whatsapp.message || `Halo ${store.name}, saya mau tanya soal ${page.title}.`)
      : "";

  const logo = safeUrl(store.logo_url);

  return (
    <div
      className={cn(
        // A container, not the viewport, drives every breakpoint below
        // (@2xl ≈ sm, @3xl ≈ md, @5xl ≈ lg): the editor renders this inside
        // a phone-width frame on a desktop screen.
        "@container flex min-h-full flex-col scroll-smooth",
        settings.background === "white" && "bg-white",
        settings.background === "soft" && "bg-neutral-50",
        settings.background === "tinted" && "bg-brand-50",
        pageDark && "bg-neutral-950",
        showSticky && "pb-24",
      )}
      style={themeStyleForHue(settings.hue ?? store.theme_hue)}
    >
      {settings.show_store_header && (
        <header className={cn("border-b", pageDark ? "border-white/10" : "border-neutral-200/80 bg-white/80")}>
          <div className={cn("mx-auto flex h-14 items-center justify-center px-4", ctx.wide ? "max-w-5xl" : "max-w-2xl")}>
            <a
              href={`/${store.slug}`}
              onClick={(e) => mode === "preview" && e.preventDefault()}
              className={cn("flex items-center gap-2 font-display font-bold", pageDark ? "text-white" : "text-neutral-900")}
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              {logo && <img src={logo} alt="" className="size-8 rounded-lg object-cover" />}
              {store.name}
            </a>
          </div>
        </header>
      )}

      <main className="flex-1">
        {sections.length === 0 && mode === "preview" && (
          <div className="p-10 text-center text-sm text-neutral-500">Tambahkan section dari panel kiri.</div>
        )}
        {sections.map((s) => {
          // On the live page a section with nothing to show renders nothing —
          // not an empty band of padding. The editor keeps its placeholder.
          if (mode === "live" && isEmptySection(s, products)) return null;
          const tone = sectionTone(s.bg, pageDark);
          const dark = tone === "dark";
          const isOrderAnchor = s.id === ctx.firstOrderFormId;
          let body: ReactNode;
          switch (s.type) {
            case "hero":
              body = <Hero s={s} ctx={ctx} dark={dark} />;
              break;
            case "text":
              body = <TextBlock s={s} ctx={ctx} dark={dark} />;
              break;
            case "image":
              body = <ImageBlock s={s} ctx={ctx} dark={dark} />;
              break;
            case "video":
              body = <VideoBlock s={s} ctx={ctx} dark={dark} />;
              break;
            case "features":
              body = <Features s={s} ctx={ctx} dark={dark} />;
              break;
            case "steps":
              body = <Steps s={s} ctx={ctx} dark={dark} />;
              break;
            case "testimonials":
              body = <Testimonials s={s} ctx={ctx} dark={dark} />;
              break;
            case "gallery":
              body = <Gallery s={s} ctx={ctx} dark={dark} />;
              break;
            case "faq":
              body = <Faq s={s} ctx={ctx} dark={dark} />;
              break;
            case "countdown":
              body = <Countdown s={s} ctx={ctx} dark={dark} />;
              break;
            case "offer":
              body = <Offer s={s} ctx={ctx} dark={dark} />;
              break;
            case "product":
              body = <ProductDetail s={s} ctx={ctx} dark={dark} />;
              break;
            case "order_form":
              // One checkout per page: a second form would mean two carts
              // and duplicate field ids. Later ones become a jump button.
              body =
                isOrderAnchor || (mode === "preview" && !ctx.firstOrderFormId) ? (
                  <Container ctx={ctx}>
                    <SalesPageOrderForm
                      section={s}
                      products={products}
                      store={store}
                      payment={payment}
                      page={page}
                      mode={mode}
                      dark={dark}
                    />
                  </Container>
                ) : (
                  <Container ctx={ctx} className="text-center">
                    <PageButtonLink button={{ label: s.title || "Pesan Sekarang", action: "order" }} ctx={ctx} />
                  </Container>
                );
              break;
            case "cta":
              body = <CtaBlock s={s} ctx={ctx} />;
              break;
            case "spacer":
              body = (
                <Container ctx={ctx}>
                  <div className={cn(s.size === "sm" ? "h-6" : s.size === "lg" ? "h-20" : "h-12", "flex items-center")}>
                    {s.line && <hr className={cn("w-full", dark ? "border-white/15" : "border-neutral-200")} />}
                  </div>
                </Container>
              );
              break;
          }
          const selectable = mode === "preview" && !!onSelect;
          return (
            <section
              key={s.id}
              id={isOrderAnchor ? ORDER_ANCHOR : undefined}
              ref={isOrderAnchor ? (el) => { formRef.current = el; } : undefined}
              data-section-id={s.id}
              onClickCapture={selectable ? () => onSelect?.(s.id) : undefined}
              className={cn(
                "relative scroll-mt-4",
                PAD[s.type],
                BG_CLASS[s.bg ?? "default"],
                selectable && "cursor-pointer outline-offset-[-2px] hover:outline hover:outline-2 hover:outline-brand-300",
                selectable && selectedId === s.id && "outline outline-2 outline-brand-600 hover:outline-brand-600",
              )}
            >
              {body}
            </section>
          );
        })}
      </main>

      <footer className={cn("px-4 py-8 text-center text-xs", pageDark ? "text-neutral-500" : "text-neutral-400")}>
        {settings.footer_text && <p className="mb-1 whitespace-pre-line">{settings.footer_text}</p>}
        <p>
          © {new Date().getFullYear()} {store.name}
        </p>
      </footer>

      {waFloat && (
        <a
          href={waFloat}
          target="_blank"
          rel="noopener noreferrer"
          aria-label="Chat WhatsApp"
          onClick={(e) => {
            if (mode === "preview") {
              e.preventDefault();
              return;
            }
            sendPageEvent(store.slug, page.slug, "cta_click");
            trackLead(page.title);
          }}
          className={cn(
            "z-40 flex size-14 items-center justify-center rounded-full bg-success text-white shadow-popout transition-transform hover:scale-105",
            mode === "preview" ? "absolute right-4" : "fixed right-4",
            showSticky ? "bottom-24" : "bottom-5",
          )}
        >
          <MessageCircle className="size-7" aria-hidden />
        </a>
      )}

      {showSticky && (
        <div
          className={cn(
            "inset-x-0 bottom-0 z-30 border-t border-neutral-200 bg-white/95 p-3 backdrop-blur",
            mode === "preview" ? "sticky" : "fixed",
          )}
          style={{ paddingBottom: "max(0.75rem, env(safe-area-inset-bottom))" }}
        >
          <div className={cn("mx-auto flex", ctx.wide ? "max-w-5xl" : "max-w-2xl")}>
            <PageButtonLink button={settings.sticky_cta.button} ctx={ctx} className="w-full" />
          </div>
        </div>
      )}
    </div>
  );
}
