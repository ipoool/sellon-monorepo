export type DayOfWeek = "mon" | "tue" | "wed" | "thu" | "fri" | "sat" | "sun";
type DayHours = { open: string; close: string; closed?: boolean };
export type OpenHours = Partial<Record<DayOfWeek, DayHours>>;

export type KioskLayoutConfig = {
  banner_enabled: boolean;
  banner_slides: { image_url: string }[];
  slide_duration_ms?: number; // autoplay interval; default 3000
  cta_label?: string; // "Order Now" button label; default "Order Now"
};

export type LayoutConfig = {
  kiosk?: KioskLayoutConfig;
  // "Landing" template: sections, background, announcement. Shape owned by
  // lib/landing-config.ts; stored raw, always read through normalizeLandingConfig.
  landing?: import("./landing-config").LandingConfig;
};

export type Store = {
  id: string;
  slug: string;
  name: string;
  description: string;
  logo_url: string;
  banner_url: string;
  tagline: string;
  category: string;
  city: string;
  whatsapp_number: string;
  notification_whatsapp_number?: string;
  instagram: string;
  tiktok: string;
  /** "@handle"; absent on responses from before the field existed. */
  threads?: string;
  x?: string;
  open_hours: OpenHours;
  is_open: boolean;
  shipping_origin_city?: string;
  shipping_origin_city_id?: string;
  shipping_origin_city_name?: string;
  enabled_couriers?: string[];
  free_shipping_threshold_cents?: number;
  theme_hue?: number;
  product_layout?:
    | "grid"
    | "list"
    | "showcase"
    | "compact"
    | "magazine"
    | "feed"
    | "kiosk"
    | "katalog"
    | "poster";
  show_hours_public?: boolean;
  show_social_public?: boolean;
  footer_text?: string;
  segment_vip_threshold?: number;
  segment_loyal_threshold?: number;
  segment_baru_name?: string;
  segment_reguler_name?: string;
  segment_loyal_name?: string;
  segment_vip_name?: string;
  custom_domain?: string | null;
  domain_status?: "none" | "pending" | "active" | "failed";
  domain_verified_at?: string | null;
  layout_config?: LayoutConfig;
  checkout_config?: CheckoutConfig;
  delivery_schedule?: Partial<DeliverySchedule>;
  // Tax / PPN. tax_bps = basis points (1100 = 11%). tax_inclusive: false =
  // added on top (customer-borne); true = already included in the price.
  tax_enabled?: boolean;
  tax_bps?: number;
  tax_inclusive?: boolean;
  tax_label?: string;
  // Enables offline-mode capability for the POS (catalog cached + orders
  // queued on the cashier device until reconnect).
  offline_enabled?: boolean;
  // Menu visibility capabilities chosen during profiling — control which
  // sidebar groups SHOW (plan tier still gates ACCESS, independently).
  cap_pos?: boolean;
  cap_reseller?: boolean;
  cap_digital?: boolean;
  cap_materials?: boolean;
  seller_types?: string; // comma-joined profiling answers
  // null/undefined = profiling not done → forced dialog on next dashboard access.
  profiling_completed_at?: string | null;
};

export type BankAccount = {
  id: string;
  bank_name: string;
  holder_name: string;
  account_no: string;
  is_primary: boolean;
  qris_url: string;
};

export type Category = {
  id: string;
  name: string;
  sort_order: number;
  product_count: number;
};

export type Variant = {
  id: string;
  name: string;
  sku: string;
  price_cents: number;
  stock: number;
  sort_order: number;
};

export type Product = {
  id: string;
  category_id: string;
  name: string;
  slug: string;
  description: string;
  price_cents: number;
  // "Harga coret" shown struck through on the storefront. 0 = no discount.
  // Display only — never used to price an order.
  compare_at_price_cents: number;
  stock: number;
  low_stock_threshold: number;
  weight_g: number;
  length_cm: number;
  width_cm: number;
  height_cm: number;
  status: "active" | "inactive" | "sold_out";
  photo_urls: string[];
  has_variants: boolean;
  is_featured: boolean;
  product_type: "physical" | "digital" | "course";
  digital_delivery_url: string;
  digital_file_url: string;
  digital_instructions: string;
  /** PDF preview of the uploaded deliverable (digital only). */
  pdf_preview_enabled?: boolean;
  pdf_preview_pages?: number;
  /** The generated pages-only object; "" until one exists. */
  pdf_preview_url?: string;
  pdf_preview_total_pages?: number;
  gtin: string;
  takeaway_enabled: boolean;
  takeaway_charge_cents: number;
  takeaway_material_id: string;
  takeaway_material_name: string;
  // Course access validity ("masa aktif"): lifetime (value 0) or N week/month/year.
  access_validity_value?: number;
  access_validity_unit?: "lifetime" | "week" | "month" | "year";
  // Non-physical sales cap ("kuota"): null/undefined = unlimited; otherwise the
  // remaining sellable quantity (decrements per order, sold out at 0).
  digital_stock_limit?: number | null;
  /** Pre-order (physical only). Dates are WIB days, YYYY-MM-DD; "" when off. */
  preorder_enabled?: boolean;
  preorder_close_date?: string;
  preorder_ship_date?: string;
  variants?: Variant[];
  // Aggregates surfaced by the list endpoint when has_variants=true so the
  // dashboard "Stok" column reflects per-variant edits. Zero otherwise.
  variants_count?: number;
  variants_stock?: number;
  discounts?: ProductDiscount[];
  base_recipe?: ProductRecipeItem[];
  modifiers?: ModifierGroup[];
  course_videos?: CourseVideo[];
  created_at: string;
};

export type CourseVideo = {
  id?: string;
  title: string;
  youtube_url: string;
  youtube_id?: string;
  description_md: string;
  sort_order?: number;
};

export type ProductRecipeItem = {
  material_id: string;
  material_name: string;
  base_unit: string;
  quantity: number;
};

export type ModifierOption = {
  id?: string;
  name: string;
  price_delta_cents: number;
  recipe?: ProductRecipeItem[];
};

export type ModifierGroup = {
  id?: string;
  name: string;
  selection: "single" | "multi";
  is_required: boolean;
  options: ModifierOption[];
};

// SelectedOption is a chosen modifier carried on a cart line / order.
export type SelectedOption = {
  option_id: string;
  group_name: string;
  option_name: string;
  price_delta_cents: number;
};

export type LoyaltyTransaction = {
  id: string;
  order_id: string | null;
  type: "earn" | "redeem" | "adjust" | "expire";
  points: number; // signed: + earn, − redeem
  balance_after: number;
  reason: string;
  created_at: string;
};

export type Supplier = {
  id: string;
  name: string;
  phone: string;
  note: string;
};

export type PurchaseOrder = {
  id: string;
  supplier_id: string;
  supplier_name: string;
  status: "draft" | "ordered" | "received" | "cancelled";
  note: string;
  total_cents: number;
  item_count: number;
  ordered_at: string | null;
  received_at: string | null;
  created_at: string;
};

export type POItem = {
  id?: string;
  material_id: string;
  material_name?: string;
  base_unit?: string;
  quantity: number;
  unit_cost_cents: number;
};

export type KitchenOrder = {
  order_id: string;
  order_number: string;
  queue_number: number | null;
  kitchen_status: "queued" | "preparing" | "ready" | "served";
  serving_type: string;
  table_label: string;
  customer_name: string;
  created_at: string;
  items: { name: string; quantity: number; options?: string[] }[];
};

// Seller-configurable checkout fields.
export type CheckoutFieldType =
  | "text"
  | "textarea"
  | "select"
  | "number"
  | "date"
  | "checkbox";

export type CheckoutField = {
  key: string;
  label: string;
  type: CheckoutFieldType;
  step: "identity" | "shipping";
  required: boolean;
  placeholder: string;
  options: string[];
};

/** Seller's shipping calendar. Days are YYYY-MM-DD (WIB), weekdays 0 = Sunday. */
export type DeliverySchedule = {
  enabled: boolean;
  prep_days: number;
  closed_weekdays: number[];
  closed: { from: string; to: string }[];
};

export type CheckoutConfig = {
  email_mode: "optional" | "required" | "hidden";
  fields: CheckoutField[];
};

// Platform-managed promo/info banner shown as a slider on the seller dashboard.
export type PlatformBanner = {
  id: string;
  image_url: string;
  title: string;
  link_url: string;
  is_active: boolean;
  sort_order: number;
  created_at: string;
};

// Where a seller-owned banner is rendered.
export type SellerBannerPlacement = "storefront" | "table_order" | "customer_queue";

// Seller-owned promo banner, scoped per store + placement. Managed at
// /settings/banners; surfaced publicly via the storefront banners endpoint.
export type SellerBanner = {
  id: string;
  placement: SellerBannerPlacement;
  image_url: string;
  title: string;
  link_url: string;
  is_active: boolean;
  sort_order: number;
  created_at: string;
};

// Trimmed public shape returned by GET /storefront/{slug}/banners.
export type PublicBanner = {
  id: string;
  image_url: string;
  link_url: string;
  title: string;
};

// Active banners grouped by placement (public storefront consumption).
export type StorefrontBanners = {
  storefront: PublicBanner[];
  table_order: PublicBanner[];
  customer_queue: PublicBanner[];
};

export type RestaurantTable = {
  id: string;
  label: string;
  area: string;
  qr_token: string;
};

export type DineInSettings = {
  enabled: boolean;
  payment_mode: "cashier" | "online";
  kds_enabled: boolean;
  // Custom QR card layout/appearance (table QR print/display).
  qr_layout: "classic" | "tent" | "poster";
  qr_fg_color: string; // card text color
  qr_bg_color: string; // card background color
  qr_headline: string;
  qr_caption: string;
};

export type AnalyticsDayPoint = {
  date: string;
  in_cents: number;
  out_cents: number;
  revenue_cents: number;
};

export type AnalyticsPaySlice = { method: string; amount_cents: number };

export type AnalyticsOverview = {
  revenue_cents: number;
  orders: number;
  aov_cents: number;
  cogs_cents: number;
  gross_profit_cents: number;
  margin_pct: number;
  cash_in_cents: number;
  cash_out_cents: number;
  net_cash_cents: number;
  series: AnalyticsDayPoint[];
  payments: AnalyticsPaySlice[];
};

export type CashEntry = {
  id: string;
  direction: "in" | "out";
  category: string;
  amount_cents: number;
  occurred_on: string;
  note: string;
};

// Sales-summary data from /api/v1/reports/overview (date-ranged). Powers the
// free-visible part of the merged Laporan & Analytics page.
export type ReportTopProduct = {
  product_id: string;
  product_name: string;
  qty_sold: number;
  revenue_cents: number;
};

export type ReportTopCustomer = {
  customer_id: string;
  name: string;
  whatsapp_number: string;
  orders: number;
  total_spent_cents: number;
};

export type ReportOverview = {
  has_store: boolean;
  headline: {
    orders_total: number;
    orders_cancelled: number;
    revenue_cents: number;
    paid_orders: number;
    aov_cents: number;
  };
  top_products: ReportTopProduct[];
  top_customers: ReportTopCustomer[];
  status_breakdown: Record<string, number>;
  payment_breakdown: Record<string, number>;
};

export type StockTake = {
  id: string;
  status: "draft" | "posted";
  note: string;
  item_count?: number;
  posted_at: string | null;
  created_at: string;
};

export type StockTakeItem = {
  id: string;
  material_id: string;
  material_name: string;
  base_unit: string;
  system_qty: number;
  counted_qty: number;
};

export type MembershipTier = {
  id?: string;
  name: string;
  min_spent_cents: number;
  point_multiplier: number;
  discount_percent: number;
  is_active: boolean;
};

export type ProductDiscount = {
  id?: string;
  min_quantity: number;
  discount_type: "percent" | "fixed";
  discount_value: number; // percent (0-100) or cents
  starts_at: string | null;
  ends_at: string | null;
  is_active: boolean;
};

export type Material = {
  id: string;
  name: string;
  kind: "ingredient" | "packaging";
  base_unit: string; // "gram" | "ml" | "pcs" | custom
  cost_cents: number; // modal per 1 base_unit
  stock: number; // may be negative (soft tracking)
  low_stock_threshold: number;
  low_stock: boolean;
  is_active: boolean;
  created_at: string;
};

export type MaterialMovement = {
  id: string;
  movement_type: "restock" | "consume" | "adjust";
  quantity: number; // signed: + restock, - consume
  unit_cost_cents: number;
  order_id: string | null;
  order_number?: string; // resolved for consume rows
  note: string;
  created_at: string;
};

// One WIB day of in/out aggregates for the per-material movement chart.
export type MaterialMovementPoint = {
  date: string; // YYYY-MM-DD
  in_qty: number;
  out_qty: number;
  in_cost_cents: number;
  out_cost_cents: number;
};

export type OrderStatus =
  | "pending"
  | "confirmed"
  | "processing"
  | "shipped"
  | "completed"
  | "cancelled";

export type PaymentStatus =
  | "unpaid"
  | "pending"
  | "paid"
  | "failed"
  | "refunded";

export type Order = {
  id: string;
  order_number: string;
  status: OrderStatus;
  payment_status: PaymentStatus;
  payment_method: string;
  subtotal_cents: number;
  shipping_cents: number;
  total_cents: number;
  courier: string;
  customer_name: string;
  customer_whatsapp: string;
  customer_city: string;
  // Set when an offline-synced order overdrew stock — surfaced for review.
  needs_review?: boolean;
  review_reason?: string;
  is_preorder?: boolean;
  /** First day the parcel leaves, YYYY-MM-DD; "" when not scheduled. */
  ship_date?: string;
  /** The buyer picked ship_date, so it is the exact day. */
  ship_date_chosen?: boolean;
  created_at: string;
};

type OrderItem = {
  id: string;
  product_name: string;
  variant_name: string;
  unit_price_cents: number;
  quantity: number;
  subtotal_cents: number;
  serving_type?: "dine_in" | "takeaway" | "";
  modifiers?: {
    group_name: string;
    option_name: string;
    price_delta_cents: number;
  }[];
};

// One tender line on a POS order (split / EDC / QRIS). EDC fields are present
// only for card methods.
export type OrderPaymentLine = {
  method: string;
  amount_cents: number;
  card_brand?: string;
  card_last4?: string;
  reference_number?: string;
  approval_code?: string;
};

export type OrderDetail = {
  id: string;
  order_number: string;
  status: OrderStatus;
  payment_status: PaymentStatus;
  payment_method: string;
  source?: "storefront" | "pos" | "whatsapp" | string;
  subtotal_cents: number;
  shipping_cents: number;
  discount_cents: number;
  tax_cents?: number;
  tax_bps?: number;
  tax_inclusive?: boolean;
  promo_code: string;
  total_cents: number;
  loyalty_points_redeemed?: number;
  loyalty_discount_cents?: number;
  // POS-only receipt fields (empty/undefined for non-POS orders).
  cashier_name?: string;
  change_amount_cents?: number;
  payments?: OrderPaymentLine[];
  courier: string;
  courier_service: string;
  tracking_number: string;
  customer_name: string;
  customer_whatsapp: string;
  customer_email?: string;
  customer_address: string;
  customer_city: string;
  notes: string;
  seller_notes: string;
  is_preorder?: boolean;
  ship_date?: string;
  /** The buyer picked ship_date, so it is the exact day. */
  ship_date_chosen?: boolean;
  payment_url: string;
  paid_at: string | null;
  shipped_at: string | null;
  completed_at: string | null;
  cancelled_at: string | null;
  cancellation_reason: string;
  refund_amount_cents: number;
  refund_reason: string;
  refunded_at: string | null;
  payment_proof_url?: string;
  payment_proof_note?: string;
  payment_proof_at?: string | null;
  created_at: string;
  updated_at: string;
  items: OrderItem[];
  custom_fields?: { key: string; label: string; value: string }[];
  /** The Halaman Jualan the order was placed from. */
  sales_page?: { id: string; slug: string; title: string };
  /** Ad campaign the buyer arrived with (utm_* and landing_url). */
  attribution?: Record<string, string>;
};

export type PaymentGatewayStatus = {
  is_configured: boolean;
  has_server_key: boolean;
};

export type AdminSubscriptionInvoice = {
  id: string;
  store_id: string;
  store_name: string;
  store_slug: string;
  owner_name: string;
  owner_email: string;
  owner_picture: string;
  plan: string; // "pro" | "bisnis" | "free"
  months: number;
  amount_cents: number;
  status: "pending" | "paid" | "failed";
  provider: string; // "manual_transfer" | "midtrans" | ""
  provider_order_id: string;
  notes: string;
  // Transfer receipt for a manual upgrade — what the admin verifies against.
  payment_proof_url: string;
  payment_proof_at: string | null;
  paid_at: string | null;
  period_start: string | null;
  period_end: string | null;
  created_at: string;
};

export type Customer = {
  id: string;
  name: string;
  whatsapp_number: string;
  email: string;
  city: string;
  province: string;
  address?: string;
  postal_code?: string;
  notes?: string;
  is_blacklisted?: boolean;
  total_orders: number;
  total_spent_cents: number;
  last_order_at: string | null;
  loyalty_points?: number;
  member_code?: string;
  created_at?: string;
};

// Digital download audit: one row per download link (token), with usage +
// share signal (distinct_ips > 1 suggests the link was shared).
export type DigitalDownloadLink = {
  token_id: string;
  order_id: string;
  order_number: string;
  product_name: string;
  variant_name: string;
  product_type?: "digital" | "course" | string;
  customer_id: string;
  customer_name: string;
  download_count: number;
  distinct_ips: number;
  last_download_at: string;
  revoked: boolean;
  revoked_at: string;
  created_at: string;
};

// One access event in a link's history.
export type DownloadAccessLog = {
  ip_address: string;
  user_agent: string;
  blocked: boolean; // attempt on a revoked/expired link
  downloaded_at: string;
};

export type CustomerOrderSummary = {
  id: string;
  order_number: string;
  status: OrderStatus;
  payment_status: PaymentStatus;
  total_cents: number;
  created_at: string;
};

type StaffRole = "owner" | "admin" | "staff";

export type StaffMember = {
  user_id: string;
  email: string;
  name: string;
  picture_url: string;
  role: StaffRole;
  joined_at: string;
  is_current: boolean;
};

export type StaffInvite = {
  id: string;
  email: string;
  role: "admin" | "staff";
  created_at: string;
};

export type StaffData = {
  members: StaffMember[];
  invites: StaffInvite[];
  staff_limit: number;
  members_used: number;
};

export type PromoType = "percent" | "fixed" | "free_shipping";

export type Promo = {
  id: string;
  code: string;
  type: PromoType;
  value: number;
  min_purchase_cents: number;
  max_usage: number;
  used_count: number;
  starts_at: string | null;
  expires_at: string | null;
  is_active: boolean;
  created_at: string;
};

export type QuotaUsage = { used: number; limit: number };

export type Subscription = {
  plan: "free" | "pro" | "bisnis";
  status: "active" | "cancelled" | "expired";
  current_period_start: string | null;
  current_period_end: string | null;
  cancelled_at: string | null;
  days_remaining: number;
  pro_price_cents: number;
  bisnis_price_cents: number;
  quotas?: Record<string, QuotaUsage>;
  /** Gated features this store unlocks, from its plan AND its add-ons. */
  features?: GatedFeature[];
  /** Add-on codes the store currently holds. */
  addons?: AddonCode[];
  /**
   * The sellable packages. Served with the subscription so a locked screen
   * can name the package that unlocks it — the feature-to-package mapping
   * is owned by the API, deliberately not copied into the frontend where
   * it would drift.
   */
  addon_catalog?: AddonCatalogEntry[];
};

/** Features that cost money. Mirrors domain/feature in the API. */
export type GatedFeature =
  | "pos"
  | "custom_shipping"
  | "delivery_date"
  | "ai_analytics"
  | "printer"
  | "checkout_fields"
  | "table_qr"
  | "membership"
  | "loyalty"
  | "meta_integration";

export type AddonCode = "kasir" | "ai" | "membership";

export type AddonCatalogEntry = {
  code: AddonCode;
  name: string;
  monthly_price_cents: number;
  features: GatedFeature[];
};

/** One package as the seller sees it, with their own ownership state. */
export type Addon = AddonCatalogEntry & {
  description: string;
  yearly_price_cents: number;
  /** The store holds it right now. */
  active: boolean;
  /** Working, but not yet on any invoice. */
  in_free_tail: boolean;
  /** When the free period ends; null once billed or never granted. */
  free_until: string | null;
};

/**
 * Where a seller sends their subscription payment. Manual bank transfer is
 * the only way to pay, so these are served by the API rather than hard-coded
 * in the bundle — correcting an account number must not need a deploy.
 */
export type BillingSettings = {
  bank_name: string;
  account_number: string;
  account_name: string;
  /** Digits only, country code included (628…). Used to build a wa.me link. */
  support_whatsapp: string;
  note: string;
};

/**
 * One seller-defined ongkir option.
 *
 * `areas` holds normalised city names (lower case, no "kota"/"kabupaten"
 * prefix) — the API normalises on write, so what is stored is exactly what
 * the matcher compares against.
 *
 * Three shapes, and the difference matters:
 *  - areas non-empty  → serves exactly those cities
 *  - areas empty      → available everywhere (how pickup is written)
 *  - is_fallback      → serves every city no other rate claims
 */
export type ShippingRate = {
  id: string;
  name: string;
  price_cents: number;
  eta: string;
  areas: string[];
  is_fallback: boolean;
  is_active: boolean;
  sort_order: number;
};

/** An add-on as the platform admin sees it: price, plus who holds it. */
export type AdminAddon = {
  code: AddonCode;
  name: string;
  description: string;
  monthly_price_cents: number;
  yearly_price_cents: number;
  is_active: boolean;
  sort_order: number;
  /** Read-only: composition is owned by the API, not editable here. */
  features: GatedFeature[];
  /** How many stores hold it right now. */
  active_stores: number;
};

/** One charge on an invoice: the plan, or an add-on. */
export type InvoiceLine = {
  id: string;
  kind: "plan" | "addon";
  code: string;
  description: string;
  months: number;
  unit_price_cents: number;
  amount_cents: number;
};

export type SubscriptionInvoice = {
  id: string;
  amount_cents: number;
  status: "pending" | "paid" | "failed";
  provider: string; // "manual_transfer" | "midtrans" | ""
  period_start: string | null;
  period_end: string | null;
  paid_at: string | null;
  notes: string;
  // Transfer receipt the seller attached ("" when none). Lets the upgrade
  // dialog say the proof is already in rather than ask for it again.
  payment_proof_url: string;
  created_at: string;
};

export type DashboardStats = {
  has_store: boolean;
  orders_today_count: number;
  revenue_month_cents: number;
  products_active: number;
  products_low_stock: number;
  customers_total: number;
};

export type GatewayInfo = {
  provider: string;
  is_configured: boolean;
  has_server_key: boolean;
  server_key_masked: string;
  client_key: string;
  enabled_methods: string[];
  last_verify_status?: string;
  webhook_url: string;
};

export type AuditEntry = {
  id: string;
  actor_user_id: string;
  actor_email: string;
  actor_name: string;
  impersonator_user_id?: string;
  impersonator_email?: string;
  impersonator_name?: string;
  action: string;
  entity_type: string;
  entity_id: string;
  summary: string;
  metadata: Record<string, unknown>;
  created_at: string;
};

export type AdminUser = {
  id: string;
  email: string;
  name: string;
  picture_url: string;
  role: "user" | "admin";
  banned_at?: string;
  created_at: string;
  store_id?: string | null;
  plan: string;
  sub_status: string;
  period_end?: string | null;
};

export type AdminStoreSummary = {
  id: string;
  slug: string;
  name: string;
  owner_user_id: string;
  owner_email: string;
  owner_name: string;
  is_open: boolean;
  plan: string;
  sub_status: string;
  period_end: string | null;
  products_count: number;
  orders_count: number;
  revenue_cents: number;
  created_at: string;
};

export type PublicPlan = {
  tier: "free" | "pro" | "bisnis";
  name: string;
  monthly_price_cents: number;
  yearly_price_cents: number;
  currency: string;
  sort_order: number;
  // Enforcement caps. -1 means unlimited.
  product_limit: number;
  staff_limit: number;
  order_monthly_limit: number;
  promo_limit: number;
  /** Halaman Jualan per store. 0 = none, -1 = unlimited. */
  sales_page_limit: number;
  // Marketing copy editable by admin without redeploy.
  description: string;
  features: string[];
  cta_label: string;
  period_monthly_label: string;
  period_yearly_label: string;
  highlighted: boolean;
  updated_at: string;
};

export type PlatformAuditEntry = {
  id: string;
  actor_user_id: string;
  actor_email: string;
  actor_name: string;
  impersonator_user_id?: string;
  action: string;
  target_user_id: string;
  target_store_id: string;
  summary: string;
  metadata: Record<string, unknown>;
  created_at: string;
};

// ─── Reseller / Dropship types ────────────────────────────────────────────────

export type ResellerProgram = {
  id: string;
  supplier_store_id: string;
  supplier_store_name: string;
  name: string;
  description: string;
  invite_code: string;
  is_active: boolean;
  member_count: number;
  product_count: number;
  created_at: string;
  updated_at: string;
};

export type ResellerMembership = {
  id: string;
  program_id: string;
  reseller_store_id: string;
  is_active: boolean;
  joined_at: string;
  program_name: string;
  supplier_store_id: string;
  supplier_store_name: string;
  product_count: number;
};

export type ProgramProduct = {
  id: string;
  program_id: string;
  product_id: string;
  reseller_price_cents: number;
  is_active: boolean;
  product_name: string;
  product_slug: string;
  photo_urls: string[];
  stock: number;
  product_status: string;
  created_at: string;
  updated_at: string;
};

export type ResellerCatalogEntry = {
  id: string;
  membership_id: string;
  program_product_id: string;
  reseller_price_cents: number;
  modal_cents: number;
  is_active: boolean;
  product_id: string;
  product_name: string;
  product_slug: string;
  photo_urls: string[];
  stock: number;
  supplier_store_id: string;
  supplier_store_name: string;
  created_at: string;
  updated_at: string;
};

export type DropshipOrderItem = {
  order_item_id: string;
  order_id: string;
  order_number: string;
  order_created_at: string;
  product_name: string;
  variant_name: string;
  quantity: number;
  unit_price_cents: number;
  reseller_cost_cents: number;
  subtotal_cents: number;
  customer_name: string;
  customer_wa: string;
  customer_address: string;
  customer_city: string;
  tracking_number: string;
  shipped_at: string | null;
  reseller_store_name: string;
};

// ─── POS Kasir types ─────────────────────────────────────────────────────────

export type POSPaymentMethod =
  | "cash"
  | "qris"
  | "manual_transfer"
  | "midtrans"
  | "edc_debit"
  | "edc_kredit";

export type POSSession = {
  id: string;
  store_id: string;
  opened_by: string;
  opened_by_name: string;
  closed_by: string | null;
  closed_by_name: string;
  opening_cash_cents: number;
  closing_cash_cents: number | null;
  expected_cash_cents: number | null;
  notes: string;
  status: "open" | "closed";
  opened_at: string;
  closed_at: string | null;
};

export type POSSessionSummary = {
  session: POSSession;
  total_sales: number;
  total_cash: number;
  total_qris: number;
  total_transfer: number;
  total_midtrans: number;
  total_cash_in: number;
  total_cash_out: number;
  order_count: number;
  expected_cash: number;
};

export type POSCashMovement = {
  id: string;
  type: "in" | "out";
  amount_cents: number;
  reason: string;
  created_at: string;
};

export type POSHeldOrder = {
  id: string;
  label: string;
  cart_snapshot: unknown; // POSCartItem[] serialized
  created_at: string;
};

export type POSCartItem = {
  product_id: string;
  variant_id?: string | null;
  product_name: string;
  variant_name?: string;
  product_type: "physical" | "digital" | "course";
  unit_cents: number;
  quantity: number;
  photo_url?: string;
  stock?: number;
  // Active tier discounts at the time the product was added (frontend only).
  // POS recalculates line discount on every qty change based on min_quantity.
  discounts?: ProductDiscount[];
  // Chosen modifier options (frontend). unit_cents already includes their
  // price deltas. Sent as selected_option_ids when the order is created.
  selected_options?: SelectedOption[];
  // Serving choice for products with take-away enabled. When "takeaway", the
  // cart shows a separate packaging line (charge below) and the backend
  // recomputes + persists it. unit_cents stays the plain product price.
  serving_type?: "dine_in" | "takeaway";
  takeaway_charge_cents?: number;
  takeaway_label?: string;
};

export type POSPayment = {
  method: POSPaymentMethod;
  amount_cents: number;
  // EDC fields — only used when method is edc_debit/edc_kredit
  card_brand?: string;
  card_last4?: string;
  reference_number?: string;
  approval_code?: string;
};

export type POSOrderResult = {
  order_id: string;
  order_number: string;
  subtotal_cents: number;
  discount_cents: number;
  tax_cents?: number;
  total_cents: number;
  payment_method: string;
  change_amount_cents: number;
  created_at: string;
};

export type POSSessionOrder = {
  order_id: string;
  order_number: string;
  status: "completed" | "cancelled" | string;
  payment_method: string;
  subtotal_cents: number;
  discount_cents: number;
  total_cents: number;
  change_amount_cents: number;
  customer_name: string;
  customer_wa: string;
  notes: string;
  created_at: string;
  item_count: number;
  payments: POSPayment[];
  refunded_at: string | null;
  refund_reason: string;
  // Populated only by the cross-shift history list (GET /pos/orders).
  session_id?: string | null;
  cashier_name?: string;
};

export type POSCashier = {
  user_id: string;
  name: string;
  email: string;
};

export type POSReportDailyPoint = {
  date: string;
  order_count: number;
  total_cents: number;
};

export type POSReportProduct = {
  product_id: string;
  product_name: string;
  quantity: number;
  total_cents: number;
};

export type POSReportCashier = {
  cashier_id: string;
  cashier_name: string;
  order_count: number;
  total_cents: number;
};

export type POSReport = {
  order_count: number;
  total_gross: number;
  total_refunded: number;
  avg_transaction: number;
  total_cash: number;
  total_qris: number;
  total_transfer: number;
  total_midtrans: number;
  total_edc_debit: number;
  total_edc_kredit: number;
  daily_series: POSReportDailyPoint[];
  top_products: POSReportProduct[];
  by_cashier: POSReportCashier[];
};


// === PhotoBoost (platform-owned photo booths) ===

export type PhotoBoothFrame = {
  id: string;
  name: string;
  image_url: string;
  kind: string; // "frame" | "sticker"
};

/// The config a booth actually runs on: its own overrides already resolved
/// against the platform defaults, server-side.
export type PhotoBoothConfig = {
  price_cents: number;
  shots_count: number;
  print_copies: number;
  session_timeout_seconds: number;
  qris_expiry_minutes: number;
  frames: PhotoBoothFrame[];
};

export type PhotoBoothDeviceToken = {
  id: string;
  prefix: string;
  label: string;
  created_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
};

export type PhotoBoothBooth = {
  id: string;
  code: string;
  name: string;
  location: string;
  status: "active" | "paused" | "retired";
  notes: string;
  // null means "inherit the platform default" — NOT zero. The UI shows these
  // as muted placeholders so an admin can see what is set here and what is
  // simply following the global value.
  price_cents: number | null;
  shots_count: number | null;
  print_copies: number | null;
  session_timeout_seconds: number | null;
  qris_expiry_minutes: number | null;
  frames: PhotoBoothFrame[] | null;
  app_version: string;
  printer_ok: boolean;
  paper_low: boolean;
  last_seen_at: string | null;
  created_at: string;
  effective?: PhotoBoothConfig;
  tokens?: PhotoBoothDeviceToken[];
  // Present only while an invitation is outstanding. Carried on the list so a
  // console reload still shows the code the operator is holding.
  pairing?: PhotoBoothPairingCode;
};

/// A short-lived invitation for one tablet to become one booth. The device
/// token itself never passes through a person — the tablet trades this code
/// for it directly.
export type PhotoBoothPairingCode = {
  code: string;
  expires_at: string;
};

export type PhotoBoothFleetStats = {
  active_booths: number;
  offline_booths: number;
  sessions_today: number;
  gross_today_cents: number;
};

export type PhotoBoothSession = {
  id: string;
  session_number: string;
  booth_id: string;
  booth_code: string;
  booth_name: string;
  amount_cents: number;
  shots_planned: number;
  shots_taken: number;
  print_copies: number;
  frame_id: string;
  status:
    | "created"
    | "awaiting_payment"
    | "paid"
    | "capturing"
    | "printing"
    | "completed"
    | "expired"
    | "failed"
    | "refunded";
  payment_status: "pending" | "paid" | "failed" | "expired" | "refunded";
  payment_method: string;
  provider_transaction_id: string;
  needs_review: boolean;
  review_reason: string;
  failure_reason: string;
  result_url: string;
  app_version: string;
  created_at: string;
  charged_at: string | null;
  paid_at: string | null;
  captured_at: string | null;
  printed_at: string | null;
  completed_at: string | null;
  expired_at: string | null;
  qr_expires_at: string | null;
};

export type PhotoBoothSessionSummary = {
  gross_cents: number;
  paid_count: number;
  completed_count: number;
  failed_count: number;
  review_count: number;
};

// === Partner referral programme ===

/** A promoting party: an event, a community, anyone who sends SellOn users. */
export type Partner = {
  id: string;
  code: string;
  name: string;
  contact_name: string;
  contact_email: string;
  contact_phone: string;
  /** Basis points — 2000 is 20%. No float ever touches money. */
  commission_bps: number;
  status: "active" | "paused" | "ended";
  notes: string;
  created_at: string;
  updated_at: string;
  // Present on the list endpoint only.
  referrals?: number;
  converted?: number;
  owed_cents?: number;
  paid_cents?: number;
  gross_cents?: number;
};

export type PartnerTotals = {
  partners: number;
  referrals: number;
  converted: number;
  owed_cents: number;
  paid_cents: number;
};

/** One signup attributed to a partner, and whether it ever paid. */
export type PartnerReferral = {
  user_id: string;
  name: string;
  email: string;
  signup_method: "google" | "email" | "admin";
  created_at: string;
  store_name: string;
  subscribed: boolean;
  plan: string;
  commission_cents: number;
  paid_at: string | null;
};

export type PartnerCommission = {
  id: string;
  referred_user_email: string;
  store_name: string;
  invoice_id: string;
  plan: string;
  months: number;
  base_amount_cents: number;
  commission_bps: number;
  commission_cents: number;
  status: "earned" | "paid" | "void";
  void_reason: string;
  payout_ref: string;
  paid_out_at: string | null;
  created_at: string;
};

export type PartnerPayout = {
  id: string;
  amount_cents: number;
  commission_count: number;
  method: string;
  reference: string;
  notes: string;
  paid_at: string;
};
