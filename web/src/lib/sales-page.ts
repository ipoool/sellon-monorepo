// Halaman Jualan — a one-page sales site a seller assembles from sections and
// points their ads at (/{store}/p/{page}, or /p/{page} on a custom domain).
//
// This file is the single owner of the content schema. The API stores
// `content` as raw JSON and only bounds its size and refuses unsafe URLs, so
// everything here must tolerate missing, stale or hand-edited data:
// `normalizeSalesPageContent` is the one gate both the editor and the public
// renderer read through. Unknown section types are dropped, every string is
// clamped, every URL is re-checked.
//
// Trackers (TikTok, GA4, GTM) are NOT part of content: they are columns the
// API validates against each vendor's exact id shape, because they end up in
// <script> tags. GTM runs arbitrary seller-chosen code, so the renderer only
// mounts it on the seller's own custom domain — on sellon.id it would share
// an origin with every other store and with the dashboard.

export type SalesPageStatus = "draft" | "published";

export type ButtonAction = "order" | "whatsapp" | "url";

export type PageButton = {
  label: string;
  action: ButtonAction;
  /** action "url" */
  url?: string;
  /** action "whatsapp": the message prefilled in the chat */
  wa_message?: string;
};

export type SectionBg = "default" | "soft" | "tinted" | "dark";

type Base = { id: string; bg?: SectionBg };

export type FeatureIcon =
  | "check"
  | "star"
  | "heart"
  | "shield"
  | "truck"
  | "clock"
  | "gift"
  | "leaf"
  | "sparkles"
  | "badge"
  | "smile"
  | "zap";

export const FEATURE_ICONS: FeatureIcon[] = [
  "check",
  "star",
  "heart",
  "shield",
  "truck",
  "clock",
  "gift",
  "leaf",
  "sparkles",
  "badge",
  "smile",
  "zap",
];

export type HeroSection = Base & {
  type: "hero";
  eyebrow: string;
  headline: string;
  subheadline: string;
  image_url: string;
  layout: "stacked" | "split";
  cta: PageButton;
  secondary_cta: PageButton | null;
};

export type TextSection = Base & {
  type: "text";
  title: string;
  /** Markdown, rendered without raw HTML. */
  body: string;
  align: "left" | "center";
};

export type ImageSection = Base & {
  type: "image";
  image_url: string;
  caption: string;
  link_url: string;
  width: "contained" | "full";
};

export type VideoSection = Base & {
  type: "video";
  title: string;
  /** YouTube watch/short/embed URL. */
  url: string;
};

export type FeaturesSection = Base & {
  type: "features";
  title: string;
  subtitle: string;
  columns: 1 | 2 | 3;
  items: { icon: FeatureIcon; title: string; text: string }[];
};

export type StepsSection = Base & {
  type: "steps";
  title: string;
  items: { title: string; text: string }[];
};

export type TestimonialsSection = Base & {
  type: "testimonials";
  title: string;
  items: {
    name: string;
    role: string;
    text: string;
    photo_url: string;
    rating: number;
  }[];
};

export type GallerySection = Base & {
  type: "gallery";
  title: string;
  columns: 2 | 3;
  images: { image_url: string; caption: string }[];
};

export type FaqSection = Base & {
  type: "faq";
  title: string;
  items: { q: string; a: string }[];
};

export type CountdownSection = Base & {
  type: "countdown";
  title: string;
  /** ISO timestamp. */
  ends_at: string;
  expired_text: string;
};

export type ProductSection = Base & {
  type: "product";
  product_id: string;
  /** Override for the product name; "" shows the name. */
  headline: string;
  show_description: boolean;
  cta: PageButton;
};

export type OfferSection = Base & {
  type: "offer";
  product_id: string;
  badge: string;
  headline: string;
  bullets: string[];
  cta: PageButton;
};

export type OrderFormSection = Base & {
  type: "order_form";
  title: string;
  subtitle: string;
  /** The products a buyer may pick here, in display order. */
  product_ids: string[];
  note: string;
};

export type CtaSection = Base & {
  type: "cta";
  title: string;
  text: string;
  button: PageButton;
};

export type SpacerSection = Base & {
  type: "spacer";
  size: "sm" | "md" | "lg";
  line: boolean;
};

export type SalesSection =
  | HeroSection
  | TextSection
  | ImageSection
  | VideoSection
  | FeaturesSection
  | StepsSection
  | TestimonialsSection
  | GallerySection
  | FaqSection
  | CountdownSection
  | ProductSection
  | OfferSection
  | OrderFormSection
  | CtaSection
  | SpacerSection;

export type SalesSectionType = SalesSection["type"];

export type PageBackground = "white" | "soft" | "tinted" | "dark";

export type SalesPageSettings = {
  background: PageBackground;
  /** null = follow the store's theme hue. */
  hue: number | null;
  width: "narrow" | "wide";
  show_store_header: boolean;
  sticky_cta: { enabled: boolean; button: PageButton };
  floating_whatsapp: { enabled: boolean; message: string };
  footer_text: string;
};

export type SalesPageContent = {
  settings: SalesPageSettings;
  sections: SalesSection[];
};

/** The editor's working copy of a page — content plus the editable columns. */
export type SalesPageDraft = {
  title: string;
  slug: string;
  seo_title: string;
  seo_description: string;
  og_image_url: string;
  tiktok_pixel_id: string;
  ga4_measurement_id: string;
  gtm_container_id: string;
  content: SalesPageContent;
};

export type SalesPageRecord = Omit<SalesPageDraft, "content"> & {
  id: string;
  status: SalesPageStatus;
  created_at: string;
  updated_at: string;
  published_at: string | null;
  content?: unknown;
};

export type SalesPageListRow = SalesPageRecord & {
  /** Beyond what the current plan covers (oldest pages count first): not served publicly. */
  over_quota?: boolean;
  views_30d: number;
  orders: number;
  paid_orders: number;
  revenue_cents: number;
};

export type SalesPageStoreInfo = {
  slug: string;
  custom_domain: string;
  meta_pixel_id: string;
  meta_enabled: boolean;
};

export const MAX_SECTIONS = 30;
export const MAX_ITEMS = 20;
export const ORDER_ANCHOR = "pesan";

// ── Section catalogue (editor palette + labels) ──────────────────────────

export const SECTION_META: Record<
  SalesSectionType,
  { label: string; hint: string }
> = {
  hero: { label: "Pembuka (Hero)", hint: "Judul besar, gambar, dan tombol utama" },
  text: { label: "Teks", hint: "Paragraf bebas, bisa tebal/miring/daftar" },
  image: { label: "Gambar", hint: "Satu gambar dengan keterangan" },
  video: { label: "Video YouTube", hint: "Demo produk atau testimoni video" },
  features: { label: "Keunggulan", hint: "Daftar manfaat dengan ikon" },
  steps: { label: "Langkah", hint: "Cara pakai / cara pesan bernomor" },
  testimonials: { label: "Testimoni", hint: "Ulasan pembeli dengan rating" },
  gallery: { label: "Galeri", hint: "Beberapa foto dalam grid" },
  faq: { label: "Tanya Jawab", hint: "Pertanyaan yang sering muncul" },
  countdown: { label: "Hitung Mundur", hint: "Batas waktu promo" },
  product: { label: "Detail Produk", hint: "Semua foto produk, harga, deskripsi, preview" },
  offer: { label: "Penawaran", hint: "Kartu harga produk dengan poin-poin" },
  order_form: { label: "Form Pesan", hint: "Pembeli checkout langsung di halaman" },
  cta: { label: "Ajakan (CTA)", hint: "Kotak ajakan dengan satu tombol" },
  spacer: { label: "Jarak", hint: "Ruang kosong atau garis pemisah" },
};

export const SECTION_ORDER: SalesSectionType[] = [
  "hero",
  "product",
  "text",
  "image",
  "video",
  "features",
  "steps",
  "testimonials",
  "gallery",
  "faq",
  "countdown",
  "offer",
  "order_form",
  "cta",
  "spacer",
];

// ── Helpers ──────────────────────────────────────────────────────────────

export function newSectionId(): string {
  // Unique within one page only — React keys and drag ids.
  return `s_${Math.random().toString(36).slice(2, 10)}`;
}

/**
 * The link forms a public page may render: an absolute http(s) URL, an
 * in-page anchor, or a same-site path. Mirrors safePageURL in the API —
 * anything else (javascript:, data:, protocol-relative) becomes "".
 */
export function safeUrl(v: unknown): string {
  if (typeof v !== "string") return "";
  const s = v.trim();
  if (!s || s.length > 1000) return "";
  if (/[\u0000-\u001f\u007f]/.test(s)) return "";
  const lower = s.toLowerCase();
  if (lower.startsWith("https://") || lower.startsWith("http://")) return s;
  if (s.startsWith("#")) return s;
  if (s.startsWith("/") && !s.startsWith("//")) return s;
  return "";
}

/** Extracts a YouTube video id from the URL shapes sellers paste. */
export function youtubeId(url: string): string | null {
  const s = url.trim();
  const patterns = [
    /youtube\.com\/watch\?(?:.*&)?v=([A-Za-z0-9_-]{11})/,
    /youtu\.be\/([A-Za-z0-9_-]{11})/,
    /youtube\.com\/(?:embed|shorts|live)\/([A-Za-z0-9_-]{11})/,
  ];
  for (const re of patterns) {
    const m = s.match(re);
    if (m) return m[1];
  }
  return null;
}

// Tracker id shapes — the same patterns the API enforces on write. Checked
// again before anything is put in a <script>, for rows that predate a rule.
export const TRACKER_PATTERNS = {
  tiktok: /^[A-Z0-9]{15,30}$/,
  ga4: /^G-[A-Z0-9]{4,15}$/,
  gtm: /^GTM-[A-Z0-9]{4,12}$/,
} as const;

export function slugifyTitle(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60)
    .replace(/-+$/g, "");
}

export const SLUG_PATTERN = /^[a-z0-9](?:[a-z0-9-]{0,58}[a-z0-9])?$/;

/** The page's public address, preferring the seller's own domain. */
export function salesPageUrl(
  store: Pick<SalesPageStoreInfo, "slug" | "custom_domain">,
  pageSlug: string,
  siteUrl: string,
): string {
  if (store.custom_domain) return `https://${store.custom_domain}/p/${pageSlug}`;
  return `${siteUrl.replace(/\/$/, "")}/${store.slug}/p/${pageSlug}`;
}

// ── Defaults ─────────────────────────────────────────────────────────────

export function defaultButton(action: ButtonAction = "order", label = "Pesan Sekarang"): PageButton {
  return { label, action, url: "", wa_message: "" };
}

export function defaultSettings(): SalesPageSettings {
  return {
    background: "white",
    hue: null,
    width: "narrow",
    show_store_header: true,
    sticky_cta: { enabled: true, button: defaultButton("order", "Pesan Sekarang") },
    floating_whatsapp: { enabled: false, message: "" },
    footer_text: "",
  };
}

export function blankSection(type: SalesSectionType, productId = ""): SalesSection {
  const id = newSectionId();
  switch (type) {
    case "hero":
      return {
        id,
        type,
        eyebrow: "",
        headline: "Judul utama yang menjawab masalah pembeli",
        subheadline: "Satu-dua kalimat yang menjelaskan kenapa produk ini layak dibeli sekarang.",
        image_url: "",
        layout: "split",
        cta: defaultButton("order", "Pesan Sekarang"),
        secondary_cta: null,
      };
    case "text":
      return { id, type, title: "", body: "Tulis ceritamu di sini.", align: "left" };
    case "image":
      return { id, type, image_url: "", caption: "", link_url: "", width: "contained" };
    case "video":
      return { id, type, title: "", url: "" };
    case "features":
      return {
        id,
        type,
        title: "Kenapa pilih produk ini?",
        subtitle: "",
        columns: 2,
        items: [
          { icon: "check", title: "Manfaat pertama", text: "Jelaskan singkat." },
          { icon: "check", title: "Manfaat kedua", text: "Jelaskan singkat." },
          { icon: "check", title: "Manfaat ketiga", text: "Jelaskan singkat." },
          { icon: "check", title: "Manfaat keempat", text: "Jelaskan singkat." },
        ],
      };
    case "steps":
      return {
        id,
        type,
        title: "Cara pesan",
        items: [
          { title: "Pilih paket", text: "Tentukan varian dan jumlah di form pesan." },
          { title: "Isi data", text: "Nama, nomor WhatsApp, dan alamat pengiriman." },
          { title: "Bayar & tunggu", text: "Pesanan langsung kami proses setelah pembayaran." },
        ],
      };
    case "testimonials":
      return {
        id,
        type,
        title: "Kata mereka yang sudah beli",
        items: [
          { name: "Nama pembeli", role: "Kota", text: "Tulis ulasan asli dari pembelimu.", photo_url: "", rating: 5 },
        ],
      };
    case "gallery":
      return { id, type, title: "", columns: 3, images: [] };
    case "faq":
      return {
        id,
        type,
        title: "Pertanyaan yang sering ditanyakan",
        items: [
          { q: "Berapa lama pengiriman?", a: "Pesanan dikirim 1×24 jam setelah pembayaran." },
          { q: "Bisa bayar di tempat?", a: "Tulis jawabannya di sini." },
        ],
      };
    case "countdown": {
      const end = new Date(Date.now() + 3 * 24 * 60 * 60 * 1000);
      end.setMinutes(0, 0, 0);
      return { id, type, title: "Promo berakhir dalam", ends_at: end.toISOString(), expired_text: "Promo sudah berakhir" };
    }
    case "product":
      return {
        id,
        type,
        product_id: productId,
        headline: "",
        show_description: true,
        cta: defaultButton("order", "Pesan Sekarang"),
      };
    case "offer":
      return {
        id,
        type,
        product_id: productId,
        badge: "Paling laris",
        headline: "",
        bullets: ["Poin keunggulan pertama", "Poin keunggulan kedua", "Gratis konsultasi via WhatsApp"],
        cta: defaultButton("order", "Ambil Penawaran Ini"),
      };
    case "order_form":
      return {
        id,
        type,
        title: "Pesan sekarang",
        subtitle: "Isi form di bawah, pesananmu langsung kami proses.",
        product_ids: productId ? [productId] : [],
        note: "",
      };
    case "cta":
      return {
        id,
        type,
        title: "Masih ragu? Tanya dulu saja",
        text: "Admin kami siap membantu memilihkan paket yang pas.",
        button: defaultButton("whatsapp", "Chat WhatsApp"),
      };
    case "spacer":
      return { id, type, size: "md", line: false };
  }
}

// ── Templates ────────────────────────────────────────────────────────────

export type TemplateKey = "physical" | "digital" | "flash" | "whatsapp" | "blank";

export const TEMPLATES: { key: TemplateKey; name: string; description: string }[] = [
  { key: "physical", name: "Produk Fisik", description: "Hero, keunggulan, galeri, testimoni, penawaran, form pesan, FAQ." },
  { key: "digital", name: "Kelas / Produk Digital", description: "Video, materi yang dipelajari, langkah, testimoni, form pesan." },
  { key: "flash", name: "Promo Terbatas", description: "Hitung mundur di atas, penawaran, form pesan, testimoni." },
  { key: "whatsapp", name: "Closing via WhatsApp", description: "Semua tombol mengarah ke chat WhatsApp toko." },
  { key: "blank", name: "Kosong", description: "Mulai dari satu section pembuka." },
];

export function templateContent(key: TemplateKey, productId = ""): SalesPageContent {
  const settings = defaultSettings();
  const s = (t: SalesSectionType) => blankSection(t, productId);
  const withBg = <T extends SalesSection>(sec: T, bg: SectionBg): T => ({ ...sec, bg });

  switch (key) {
    case "physical":
      return {
        settings,
        sections: [
          s("hero"),
          s("product"),
          withBg(s("features"), "soft"),
          withBg(s("testimonials"), "soft"),
          s("offer"),
          withBg(s("order_form"), "tinted"),
          s("faq"),
          withBg(s("cta"), "soft"),
        ],
      };
    case "digital": {
      const hero = s("hero") as HeroSection;
      hero.layout = "stacked";
      hero.eyebrow = "Kelas online";
      const features = s("features") as FeaturesSection;
      features.title = "Yang akan kamu pelajari";
      features.columns = 1;
      const steps = s("steps") as StepsSection;
      steps.title = "Cara mulai belajar";
      steps.items = [
        { title: "Daftar & bayar", text: "Isi form pesan di halaman ini." },
        { title: "Cek email", text: "Link akses dikirim otomatis setelah pembayaran." },
        { title: "Mulai belajar", text: "Akses materi kapan saja dari HP atau laptop." },
      ];
      return {
        settings,
        sections: [
          hero,
          s("product"),
          s("video"),
          withBg(features, "soft"),
          steps,
          withBg(s("testimonials"), "soft"),
          s("offer"),
          withBg(s("order_form"), "tinted"),
          s("faq"),
        ],
      };
    }
    case "flash": {
      settings.background = "soft";
      const hero = s("hero") as HeroSection;
      hero.eyebrow = "Promo terbatas";
      return {
        settings,
        sections: [withBg(s("countdown"), "dark"), hero, s("offer"), withBg(s("order_form"), "tinted"), s("testimonials"), s("faq")],
      };
    }
    case "whatsapp": {
      settings.sticky_cta = { enabled: true, button: defaultButton("whatsapp", "Chat WhatsApp") };
      settings.floating_whatsapp = { enabled: true, message: "" };
      const hero = s("hero") as HeroSection;
      hero.cta = defaultButton("whatsapp", "Tanya via WhatsApp");
      const offer = s("offer") as OfferSection;
      offer.cta = defaultButton("whatsapp", "Pesan via WhatsApp");
      return {
        settings,
        sections: [hero, withBg(s("features"), "soft"), s("testimonials"), offer, withBg(s("cta"), "tinted")],
      };
    }
    case "blank":
      settings.sticky_cta.enabled = false;
      return { settings, sections: [s("hero")] };
  }
}

// ── Normalisation (the one gate for stored content) ──────────────────────

function str(v: unknown, max = 500): string {
  return typeof v === "string" ? v.slice(0, max) : "";
}

function num(v: unknown, fallback: number, min: number, max: number): number {
  const n = typeof v === "number" && Number.isFinite(v) ? Math.round(v) : fallback;
  return Math.min(max, Math.max(min, n));
}

function oneOf<T extends string>(v: unknown, allowed: readonly T[], fallback: T): T {
  return allowed.includes(v as T) ? (v as T) : fallback;
}

function obj(v: unknown): Record<string, unknown> {
  return v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {};
}

function arr(v: unknown): unknown[] {
  return Array.isArray(v) ? v.slice(0, MAX_ITEMS) : [];
}

const BGS: SectionBg[] = ["default", "soft", "tinted", "dark"];
const ACTIONS: ButtonAction[] = ["order", "whatsapp", "url"];

function button(v: unknown, fallbackLabel = "Pesan Sekarang"): PageButton {
  const o = obj(v);
  return {
    label: str(o.label, 60) || fallbackLabel,
    action: oneOf(o.action, ACTIONS, "order"),
    url: safeUrl(o.url),
    wa_message: str(o.wa_message, 500),
  };
}

function normalizeSection(raw: unknown): SalesSection | null {
  const o = obj(raw);
  const id = str(o.id, 32) || newSectionId();
  const bg = oneOf(o.bg, BGS, "default");
  const base = { id, bg };
  switch (o.type) {
    case "hero":
      return {
        ...base,
        type: "hero",
        eyebrow: str(o.eyebrow, 80),
        headline: str(o.headline, 200),
        subheadline: str(o.subheadline, 600),
        image_url: safeUrl(o.image_url),
        layout: oneOf(o.layout, ["stacked", "split"] as const, "split"),
        cta: button(o.cta),
        secondary_cta: o.secondary_cta ? button(o.secondary_cta, "Lihat Detail") : null,
      };
    case "text":
      return {
        ...base,
        type: "text",
        title: str(o.title, 200),
        body: str(o.body, 10000),
        align: oneOf(o.align, ["left", "center"] as const, "left"),
      };
    case "image":
      return {
        ...base,
        type: "image",
        image_url: safeUrl(o.image_url),
        caption: str(o.caption, 300),
        link_url: safeUrl(o.link_url),
        width: oneOf(o.width, ["contained", "full"] as const, "contained"),
      };
    case "video":
      return { ...base, type: "video", title: str(o.title, 200), url: safeUrl(o.url) };
    case "features": {
      const cols = num(o.columns, 2, 1, 3);
      return {
        ...base,
        type: "features",
        title: str(o.title, 200),
        subtitle: str(o.subtitle, 400),
        columns: cols === 1 ? 1 : cols === 3 ? 3 : 2,
        items: arr(o.items).map((it) => {
          const x = obj(it);
          return {
            icon: oneOf(x.icon, FEATURE_ICONS, "check"),
            title: str(x.title, 120),
            text: str(x.text, 400),
          };
        }),
      };
    }
    case "steps":
      return {
        ...base,
        type: "steps",
        title: str(o.title, 200),
        items: arr(o.items).map((it) => {
          const x = obj(it);
          return { title: str(x.title, 120), text: str(x.text, 400) };
        }),
      };
    case "testimonials":
      return {
        ...base,
        type: "testimonials",
        title: str(o.title, 200),
        items: arr(o.items).map((it) => {
          const x = obj(it);
          return {
            name: str(x.name, 80),
            role: str(x.role, 80),
            text: str(x.text, 800),
            photo_url: safeUrl(x.photo_url),
            rating: num(x.rating, 5, 0, 5),
          };
        }),
      };
    case "gallery": {
      const cols = num(o.columns, 3, 2, 3);
      return {
        ...base,
        type: "gallery",
        title: str(o.title, 200),
        columns: cols === 2 ? 2 : 3,
        images: arr(o.images)
          .map((it) => {
            const x = obj(it);
            return { image_url: safeUrl(x.image_url), caption: str(x.caption, 200) };
          }),
      };
    }
    case "faq":
      return {
        ...base,
        type: "faq",
        title: str(o.title, 200),
        items: arr(o.items).map((it) => {
          const x = obj(it);
          return { q: str(x.q, 300), a: str(x.a, 2000) };
        }),
      };
    case "countdown": {
      const ends = str(o.ends_at, 40);
      return {
        ...base,
        type: "countdown",
        title: str(o.title, 200),
        ends_at: Number.isNaN(Date.parse(ends)) ? "" : ends,
        expired_text: str(o.expired_text, 200),
      };
    }
    case "product":
      return {
        ...base,
        type: "product",
        product_id: str(o.product_id, 64),
        headline: str(o.headline, 200),
        show_description: o.show_description !== false,
        cta: button(o.cta),
      };
    case "offer":
      return {
        ...base,
        type: "offer",
        product_id: str(o.product_id, 64),
        badge: str(o.badge, 40),
        headline: str(o.headline, 200),
        bullets: arr(o.bullets).map((b) => str(b, 200)),
        cta: button(o.cta),
      };
    case "order_form":
      return {
        ...base,
        type: "order_form",
        title: str(o.title, 200),
        subtitle: str(o.subtitle, 400),
        product_ids: arr(o.product_ids)
          .map((p) => str(p, 64))
          .filter(Boolean),
        note: str(o.note, 400),
      };
    case "cta":
      return {
        ...base,
        type: "cta",
        title: str(o.title, 200),
        text: str(o.text, 600),
        button: button(o.button, "Chat WhatsApp"),
      };
    case "spacer":
      return {
        ...base,
        type: "spacer",
        size: oneOf(o.size, ["sm", "md", "lg"] as const, "md"),
        line: o.line === true,
      };
    default:
      return null;
  }
}

export function normalizeSalesPageContent(raw: unknown): SalesPageContent {
  const r = obj(raw);
  const s = obj(r.settings);
  const sticky = obj(s.sticky_cta);
  const wa = obj(s.floating_whatsapp);
  const hue = typeof s.hue === "number" && Number.isFinite(s.hue) ? num(s.hue, 145, 0, 360) : null;

  const settings: SalesPageSettings = {
    background: oneOf(s.background, ["white", "soft", "tinted", "dark"] as const, "white"),
    hue,
    width: oneOf(s.width, ["narrow", "wide"] as const, "narrow"),
    show_store_header: s.show_store_header !== false,
    sticky_cta: { enabled: sticky.enabled === true, button: button(sticky.button) },
    floating_whatsapp: { enabled: wa.enabled === true, message: str(wa.message, 500) },
    footer_text: str(s.footer_text, 300),
  };

  const seen = new Set<string>();
  const sections: SalesSection[] = [];
  if (Array.isArray(r.sections)) {
    for (const item of r.sections.slice(0, MAX_SECTIONS)) {
      const sec = normalizeSection(item);
      if (!sec) continue;
      // Duplicate ids would break drag-and-drop and React keys.
      if (seen.has(sec.id)) sec.id = newSectionId();
      seen.add(sec.id);
      sections.push(sec);
    }
  }
  return { settings, sections };
}

/** Every product a page references, for the order form and offer cards. */
export function referencedProductIds(content: SalesPageContent): string[] {
  const ids = new Set<string>();
  for (const s of content.sections) {
    if ((s.type === "offer" || s.type === "product") && s.product_id) ids.add(s.product_id);
    if (s.type === "order_form") s.product_ids.forEach((p) => ids.add(p));
  }
  return [...ids];
}

export function hasOrderForm(content: SalesPageContent): boolean {
  return content.sections.some((s) => s.type === "order_form" && s.product_ids.length > 0);
}

export function draftFromRecord(rec: SalesPageRecord): SalesPageDraft {
  return {
    title: rec.title,
    slug: rec.slug,
    seo_title: rec.seo_title,
    seo_description: rec.seo_description,
    og_image_url: rec.og_image_url,
    tiktok_pixel_id: rec.tiktok_pixel_id,
    ga4_measurement_id: rec.ga4_measurement_id,
    gtm_container_id: rec.gtm_container_id,
    content: normalizeSalesPageContent(rec.content),
  };
}
