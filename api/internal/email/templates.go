package email

import (
	"fmt"
	"html"
	"strings"
	"time"
)

// idMonthsFull maps month number (1-12) to full Indonesian month name.
var idMonthsFull = [13]string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

// formatIndoDate renders a timestamp as "28 Juni 2026" in WIB (Asia/Jakarta).
func formatIndoDate(t time.Time) string {
	wib, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		wib = time.FixedZone("WIB", 7*60*60)
	}
	lt := t.In(wib)
	return fmt.Sprintf("%d %s %d", lt.Day(), idMonthsFull[int(lt.Month())], lt.Year())
}

// FormatIndoDate is formatIndoDate for callers building email payloads.
func FormatIndoDate(t time.Time) string { return formatIndoDate(t) }

// RenderRupiah formats a cents value into "Rp 1.234.567" with thousand
// separators. Exported so callers building email payloads can reuse
// the same formatting that templates use internally.
func RenderRupiah(cents int64) string {
	r := cents / 100
	s := fmt.Sprintf("%d", r)
	// Insert dots from the right.
	n := len(s)
	if n <= 3 {
		return "Rp " + s
	}
	var out strings.Builder
	out.Grow(n + n/3)
	first := n % 3
	if first == 0 {
		first = 3
	}
	out.WriteString(s[:first])
	for i := first; i < n; i += 3 {
		out.WriteByte('.')
		out.WriteString(s[i : i+3])
	}
	return "Rp " + out.String()
}

// === Templates ===

type NewOrderData struct {
	StoreName         string
	OrderNumber       string
	CustomerName      string
	CustomerWA        string
	TotalCents        int64
	ItemSummary       string // pre-formatted, one line per item
	PaymentMethod     string
	OrderDashboardURL string
}

func RenderNewOrder(d NewOrderData) (subject, text, htmlBody string) {
	subject = fmt.Sprintf("[%s] Pesanan baru #%s — %s",
		d.StoreName, d.OrderNumber, RenderRupiah(d.TotalCents))

	text = fmt.Sprintf(`Halo!

Ada pesanan baru masuk di toko %s.

Nomor pesanan : #%s
Pelanggan     : %s
WhatsApp      : %s
Metode bayar  : %s
Total         : %s

Detail produk:
%s

Buka dasbor untuk konfirmasi:
%s

— SellOn
`,
		d.StoreName, d.OrderNumber, d.CustomerName, d.CustomerWA,
		d.PaymentMethod, RenderRupiah(d.TotalCents),
		d.ItemSummary, d.OrderDashboardURL)

	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Pesanan baru masuk 🎉</h2>
<p style="margin:0 0 24px;color:#475569;">Toko <strong>%s</strong> dapat order baru. Berikut detailnya:</p>
<table role="presentation" cellpadding="0" cellspacing="0" style="width:100%%;border-collapse:collapse;background:#f8fafc;border-radius:8px;padding:16px;">
  <tr><td style="padding:6px 12px;color:#64748b;">No. pesanan</td><td style="padding:6px 12px;font-weight:600;color:#0f172a;">#%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Pelanggan</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">WhatsApp</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Metode bayar</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Total</td><td style="padding:6px 12px;font-weight:700;color:#0f172a;">%s</td></tr>
</table>
<h3 style="margin:24px 0 8px;font-size:14px;text-transform:uppercase;letter-spacing:0.05em;color:#64748b;">Produk</h3>
<pre style="margin:0;white-space:pre-wrap;font-family:inherit;color:#1e293b;background:#f8fafc;padding:12px;border-radius:6px;">%s</pre>
<p style="margin:32px 0 0;text-align:center;">
  <a href="%s" style="display:inline-block;background:#10b981;color:#fff;padding:12px 22px;border-radius:8px;text-decoration:none;font-weight:600;">Buka dasbor</a>
</p>`,
		html.EscapeString(d.StoreName),
		html.EscapeString(d.OrderNumber),
		html.EscapeString(d.CustomerName),
		html.EscapeString(d.CustomerWA),
		html.EscapeString(d.PaymentMethod),
		html.EscapeString(RenderRupiah(d.TotalCents)),
		html.EscapeString(d.ItemSummary),
		html.EscapeString(d.OrderDashboardURL),
	))
	return
}

type PaymentReceivedData struct {
	StoreName         string
	OrderNumber       string
	CustomerName      string
	TotalCents        int64
	PaymentMethod     string
	OrderDashboardURL string
}

func RenderPaymentReceived(d PaymentReceivedData) (subject, text, htmlBody string) {
	subject = fmt.Sprintf("[%s] Pembayaran #%s diterima ✓",
		d.StoreName, d.OrderNumber)

	text = fmt.Sprintf(`Pembayaran masuk!

Toko       : %s
Pesanan    : #%s
Pelanggan  : %s
Metode     : %s
Jumlah     : %s

Dana sudah masuk ke akun PJP Anda. Pesanan siap diproses.

Buka dasbor:
%s

— SellOn
`,
		d.StoreName, d.OrderNumber, d.CustomerName,
		d.PaymentMethod, RenderRupiah(d.TotalCents), d.OrderDashboardURL)

	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Pembayaran diterima ✓</h2>
<p style="margin:0 0 24px;color:#475569;">Pesanan <strong>#%s</strong> di toko <strong>%s</strong> sudah dibayar — siap diproses.</p>
<table role="presentation" cellpadding="0" cellspacing="0" style="width:100%%;border-collapse:collapse;background:#f0fdf4;border-radius:8px;padding:16px;">
  <tr><td style="padding:6px 12px;color:#166534;">Pelanggan</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#166534;">Metode bayar</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#166534;">Jumlah</td><td style="padding:6px 12px;font-weight:700;color:#0f172a;">%s</td></tr>
</table>
<p style="margin:24px 0 0;color:#475569;font-size:14px;">Dana sudah masuk ke akun PJP Anda sesuai jadwal settlement Midtrans.</p>
<p style="margin:32px 0 0;text-align:center;">
  <a href="%s" style="display:inline-block;background:#10b981;color:#fff;padding:12px 22px;border-radius:8px;text-decoration:none;font-weight:600;">Buka dasbor</a>
</p>`,
		html.EscapeString(d.OrderNumber),
		html.EscapeString(d.StoreName),
		html.EscapeString(d.CustomerName),
		html.EscapeString(d.PaymentMethod),
		html.EscapeString(RenderRupiah(d.TotalCents)),
		html.EscapeString(d.OrderDashboardURL),
	))
	return
}

// OrderCreatedData drives the buyer-facing confirmation email sent right after
// checkout, with a CTA to the public order page where they pay + track status.
type OrderCreatedData struct {
	StoreName     string
	OrderNumber   string
	CustomerName  string
	TotalCents    int64
	ItemSummary   string // pre-formatted, one line per item
	PaymentMethod string
	OrderURL      string // public /{slug}/order/{number} page
}

func RenderOrderCreated(d OrderCreatedData) (subject, text, htmlBody string) {
	subject = fmt.Sprintf("[%s] Pesanan #%s diterima — selesaikan pembayaran",
		d.StoreName, d.OrderNumber)

	text = fmt.Sprintf(`Halo %s,

Terima kasih! Pesananmu di %s sudah kami terima.

Nomor pesanan : #%s
Metode bayar  : %s
Total         : %s

Detail produk:
%s

Lanjutkan pembayaran & lacak status pesanan di sini:
%s

— %s
`,
		d.CustomerName, d.StoreName, d.OrderNumber, d.PaymentMethod,
		RenderRupiah(d.TotalCents), d.ItemSummary, d.OrderURL, d.StoreName)

	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Pesanan diterima 🎉</h2>
<p style="margin:0 0 24px;color:#475569;">Halo <strong>%s</strong>, terima kasih sudah memesan di <strong>%s</strong>. Selesaikan pembayaran lewat tombol di bawah.</p>
<table role="presentation" cellpadding="0" cellspacing="0" style="width:100%%;border-collapse:collapse;background:#f8fafc;border-radius:8px;padding:16px;">
  <tr><td style="padding:6px 12px;color:#64748b;">No. pesanan</td><td style="padding:6px 12px;font-weight:600;color:#0f172a;">#%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Metode bayar</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Total</td><td style="padding:6px 12px;font-weight:700;color:#0f172a;">%s</td></tr>
</table>
<h3 style="margin:24px 0 8px;font-size:14px;text-transform:uppercase;letter-spacing:0.05em;color:#64748b;">Produk</h3>
<pre style="margin:0;white-space:pre-wrap;font-family:inherit;color:#1e293b;background:#f8fafc;padding:12px;border-radius:6px;">%s</pre>
<p style="margin:32px 0 0;text-align:center;">
  <a href="%s" style="display:inline-block;background:#10b981;color:#fff;padding:12px 22px;border-radius:8px;text-decoration:none;font-weight:600;">Lihat &amp; Bayar Pesanan</a>
</p>
<p style="margin:16px 0 0;text-align:center;color:#94a3b8;font-size:13px;">Di halaman itu kamu bisa lihat instruksi pembayaran, upload bukti transfer, dan lacak status pesanan.</p>`,
		html.EscapeString(d.CustomerName),
		html.EscapeString(d.StoreName),
		html.EscapeString(d.OrderNumber),
		html.EscapeString(d.PaymentMethod),
		html.EscapeString(RenderRupiah(d.TotalCents)),
		html.EscapeString(d.ItemSummary),
		html.EscapeString(d.OrderURL),
	))
	return
}

// === Digital delivery ===

type DownloadLink struct {
	Name string
	URL  string
}

type DigitalDeliveryData struct {
	StoreName    string
	OrderNumber  string
	CustomerName string
	Links        []DownloadLink
}

func RenderDigitalDelivery(d DigitalDeliveryData) (subject, text, htmlBody string) {
	subject = fmt.Sprintf("[%s] Pesanan #%s siap diakses ✓",
		d.StoreName, d.OrderNumber)

	var textLinks strings.Builder
	for _, l := range d.Links {
		textLinks.WriteString("• ")
		textLinks.WriteString(l.Name)
		textLinks.WriteString("\n  ")
		textLinks.WriteString(l.URL)
		textLinks.WriteString("\n\n")
	}

	text = fmt.Sprintf(`Halo %s,

Pesanan kamu di %s sudah dibayar. Berikut link akses produk-mu:

%s

Link bersifat pribadi — jangan dibagikan. Tetap bisa diakses kapan saja
selama tab/tab terbuka.

Selamat menikmati!

— %s
`, d.CustomerName, d.StoreName, textLinks.String(), d.StoreName)

	var htmlLinks strings.Builder
	for _, l := range d.Links {
		htmlLinks.WriteString(fmt.Sprintf(`
<div style="margin:0 0 16px;padding:14px;border:1px solid #e2e8f0;border-radius:8px;background:#f8fafc;">
  <p style="margin:0 0 8px;font-weight:600;color:#0f172a;">%s</p>
  <a href="%s" style="display:inline-block;background:#10b981;color:#fff;padding:10px 16px;border-radius:6px;text-decoration:none;font-weight:600;font-size:14px;">Buka halaman download →</a>
</div>`,
			html.EscapeString(l.Name),
			html.EscapeString(l.URL),
		))
	}

	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Pesanan-mu siap diakses ✓</h2>
<p style="margin:0 0 24px;color:#475569;">Halo <strong>%s</strong>, pesanan <strong>#%s</strong> di toko <strong>%s</strong> sudah lunas. Klik link di bawah untuk mengakses produk:</p>
%s
<p style="margin:24px 0 0;color:#475569;font-size:13px;">Link bersifat pribadi — jangan dibagikan. Kalau ada masalah, balas saja email ini.</p>`,
		html.EscapeString(d.CustomerName),
		html.EscapeString(d.OrderNumber),
		html.EscapeString(d.StoreName),
		htmlLinks.String(),
	))
	return
}

type CourseAccessData struct {
	StoreName    string
	OrderNumber  string
	CustomerName string
	Links        []DownloadLink
}

// RenderCourseAccess emails the buyer their course-viewer link(s). Unlike the
// digital-delivery email, the link leads to an OTP-gated viewer (the buyer
// confirms the order email + a one-time code before watching).
func RenderCourseAccess(d CourseAccessData) (subject, text, htmlBody string) {
	subject = fmt.Sprintf("[%s] Akses kelas pesanan #%s ✓", d.StoreName, d.OrderNumber)

	var textLinks strings.Builder
	for _, l := range d.Links {
		textLinks.WriteString("• ")
		textLinks.WriteString(l.Name)
		textLinks.WriteString("\n  ")
		textLinks.WriteString(l.URL)
		textLinks.WriteString("\n\n")
	}
	text = fmt.Sprintf(`Halo %s,

Terima kasih sudah membeli kelas di %s. Buka link berikut untuk mulai belajar:

%s

Saat membuka, kamu akan diminta memasukkan email pesanan + kode OTP yang
dikirim ke email ini — supaya hanya kamu yang bisa akses.

Selamat belajar!

— %s
`, d.CustomerName, d.StoreName, textLinks.String(), d.StoreName)

	var htmlLinks strings.Builder
	for _, l := range d.Links {
		htmlLinks.WriteString(fmt.Sprintf(`
<div style="margin:0 0 16px;padding:14px;border:1px solid #e2e8f0;border-radius:8px;background:#f8fafc;">
  <p style="margin:0 0 8px;font-weight:600;color:#0f172a;">%s</p>
  <a href="%s" style="display:inline-block;background:#10b981;color:#fff;padding:10px 16px;border-radius:6px;text-decoration:none;font-weight:600;font-size:14px;">Buka kelas →</a>
</div>`,
			html.EscapeString(l.Name),
			html.EscapeString(l.URL),
		))
	}

	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Kelasmu siap diakses ✓</h2>
<p style="margin:0 0 24px;color:#475569;">Halo <strong>%s</strong>, pesanan <strong>#%s</strong> di toko <strong>%s</strong> sudah lunas. Klik untuk mulai belajar:</p>
%s
<p style="margin:24px 0 0;color:#475569;font-size:13px;">Saat membuka, masukkan email pesanan + kode OTP yang kami kirim ke email ini. Link bersifat pribadi — jangan dibagikan.</p>`,
		html.EscapeString(d.CustomerName),
		html.EscapeString(d.OrderNumber),
		html.EscapeString(d.StoreName),
		htmlLinks.String(),
	))
	return
}

// RenderBuyerOTP emails the buyer a one-time code to unlock a course viewer.
func RenderBuyerOTP(storeName, code string, expiryMinutes int) (subject, text, htmlBody string) {
	subject = fmt.Sprintf("[%s] Kode akses: %s", storeName, code)
	text = fmt.Sprintf(`Kode akses pesananmu di %s:

%s

Berlaku %d menit. Jangan bagikan kode ini ke siapa pun.
Kalau kamu tidak meminta kode ini, abaikan email ini.
`, storeName, code, expiryMinutes)
	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Kode akses</h2>
<p style="margin:0 0 16px;color:#475569;">Masukkan kode ini untuk membuka akses pesananmu di <strong>%s</strong>:</p>
<p style="margin:0 0 16px;font-size:32px;font-weight:700;letter-spacing:6px;color:#0f172a;text-align:center;">%s</p>
<p style="margin:0;color:#475569;font-size:13px;">Berlaku %d menit. Jangan bagikan kode ini. Kalau kamu tidak memintanya, abaikan email ini.</p>`,
		html.EscapeString(storeName),
		html.EscapeString(code),
		expiryMinutes,
	))
	return
}

// RenderEmailVerification is the seller-registration counterpart of
// RenderBuyerOTP — same shape (subject + big code + expiry note), different
// copy since this gates the seller's own account, not a buyer download link.
func RenderEmailVerification(name, code string, expiryMinutes int) (subject, text, htmlBody string) {
	greeting := "Halo!"
	if strings.TrimSpace(name) != "" {
		greeting = "Halo " + name + "!"
	}
	subject = fmt.Sprintf("Kode verifikasi SellOn: %s", code)
	text = fmt.Sprintf(`%s

Kode verifikasi email untuk akun SellOn-mu:

%s

Berlaku %d menit. Jangan bagikan kode ini ke siapa pun.
Kalau kamu tidak mendaftar di SellOn, abaikan email ini.
`, greeting, code, expiryMinutes)
	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">%s</h2>
<p style="margin:0 0 16px;color:#475569;">Masukkan kode ini untuk verifikasi email akun SellOn-mu:</p>
<p style="margin:0 0 16px;font-size:32px;font-weight:700;letter-spacing:6px;color:#0f172a;text-align:center;">%s</p>
<p style="margin:0;color:#475569;font-size:13px;">Berlaku %d menit. Jangan bagikan kode ini. Kalau kamu tidak mendaftar di SellOn, abaikan email ini.</p>`,
		html.EscapeString(greeting),
		html.EscapeString(code),
		expiryMinutes,
	))
	return
}

// wrapHTML wraps a body fragment in a minimal email-safe shell — wide
// WrapHTML adalah versi exported dari wrapHTML — bisa dipanggil dari
// package lain (mis. handler) untuk re-use chrome SellOn yang sama.
func WrapHTML(body string) string { return wrapHTML(body) }

// table backgrounds, no JS, inline styles only. Tested-in-the-wild
// across Gmail, Outlook web, and Apple Mail.
// logoURL is where the email shell loads the SellOn wordmark from. It is set
// once at startup by SetLogoBase; the default keeps production correct even
// if that call is ever dropped.
//
// It points at the WEB app's own /public asset rather than object storage on
// purpose. The previous value was a hardcoded Supabase URL, and when that
// project went away the host stopped resolving (NXDOMAIN) — so every
// transactional email we sent rendered with a broken image at the top, with
// nothing in our logs to say so. The web app ships this file with the deploy,
// so the logo cannot outlive the thing serving it.
var logoURL = "https://sellon.id/sellon-logo.png"

// SetLogoBase points the email shell at a given web origin. Called once from
// server construction, before any mail can be sent.
func SetLogoBase(webOrigin string) {
	if o := strings.TrimRight(strings.TrimSpace(webOrigin), "/"); o != "" {
		logoURL = o + "/sellon-logo.png"
	}
}

func wrapHTML(body string) string {
	return `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:0;background:#f1f5f9;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#0f172a;">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f1f5f9;padding:32px 12px;">
    <tr><td align="center">
      <table role="presentation" cellpadding="0" cellspacing="0" style="background:#ffffff;border-radius:12px;max-width:560px;width:100%;padding:32px;box-shadow:0 1px 3px rgba(0,0,0,0.05);">
        <tr><td style="padding-bottom:16px;border-bottom:1px solid #e2e8f0;">
          <img src="` + logoURL + `" alt="SellOn" height="28" style="display:block;height:28px;width:auto;border:0;" />
        </td></tr>
        <tr><td style="padding-top:24px;padding-bottom:28px;">
          ` + body + `
        </td></tr>
        <tr><td style="padding-top:24px;padding-bottom:4px;border-top:1px solid #e2e8f0;color:#94a3b8;font-size:12px;line-height:1.5;">
          Email ini dikirim otomatis oleh SellOn. Kalau ada pertanyaan, balas saja email ini.
        </td></tr>
      </table>
    </td></tr>
  </table>
</body></html>`
}

// === Staff invitation ===

type StaffInviteData struct {
	StoreName    string
	InviterName  string
	InviteeEmail string
	Role         string // "Staf" or "Admin"
	LoginURL     string
	ExpiryDays   int
}

func RenderStaffInvite(d StaffInviteData) (subject, text, htmlBody string) {
	subject = fmt.Sprintf("[%s] Kamu diundang bergabung sebagai %s Toko",
		d.StoreName, d.Role)

	accessDesc := "mengelola seluruh operasional toko"
	if d.Role == "Staf" {
		accessDesc = "mengelola pesanan dan produk toko"
	}

	text = fmt.Sprintf(`Halo!

%s mengundangmu untuk bergabung sebagai %s di toko "%s".

Sebagai %s, kamu bisa %s.

Cara bergabung:
1. Klik link di bawah (atau buka %s)
2. Daftar/masuk pakai email %s (kalau belum punya akun, daftar dulu dengan email ini)
3. Kamu akan langsung masuk sebagai %s toko ini

%s

Undangan ini berlaku selama %d hari sejak dikirim.
Jika sudah kadaluarsa, minta pemilik toko untuk mengundang ulang.

— Tim SellOn
`,
		d.InviterName, d.Role, d.StoreName,
		d.Role, accessDesc,
		d.LoginURL, d.InviteeEmail, d.Role,
		d.LoginURL,
		d.ExpiryDays,
	)

	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Kamu diundang! 🎉</h2>
<p style="margin:0 0 20px;color:#475569;">
  <strong>%s</strong> mengundangmu untuk bergabung sebagai <strong>%s</strong>
  di toko <strong>%s</strong>.
</p>

<table role="presentation" cellpadding="0" cellspacing="0" style="width:100%%;border-collapse:collapse;background:#f8fafc;border-radius:8px;padding:16px;margin:0 0 24px;">
  <tr><td style="padding:6px 12px;color:#64748b;">Toko</td><td style="padding:6px 12px;font-weight:600;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Role</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Akses</td><td style="padding:6px 12px;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#64748b;">Email login</td><td style="padding:6px 12px;font-family:monospace;color:#0f172a;">%s</td></tr>
</table>

<h3 style="margin:0 0 12px;font-size:15px;color:#0f172a;">Cara bergabung:</h3>
<ol style="margin:0 0 24px;padding-left:20px;color:#334155;line-height:1.8;">
  <li>Klik tombol <strong>"Gabung ke Toko"</strong> di bawah</li>
  <li>Daftar/masuk pakai email <strong>%s</strong> (kalau belum punya akun, daftar dulu dengan email ini)</li>
  <li>Kamu akan langsung masuk sebagai <strong>%s</strong> toko ini</li>
</ol>

<p style="margin:0 0 28px;text-align:center;">
  <a href="%s" style="display:inline-block;background:#10b981;color:#fff;padding:12px 24px;border-radius:8px;text-decoration:none;font-weight:600;font-size:15px;">Gabung ke Toko →</a>
</p>

<p style="margin:0;font-size:12px;color:#94a3b8;text-align:center;">
  Undangan ini berlaku <strong>%d hari</strong> sejak dikirim. Jika sudah kadaluarsa,
  minta pemilik toko untuk mengundang ulang.
</p>`,
		html.EscapeString(d.InviterName),
		html.EscapeString(d.Role),
		html.EscapeString(d.StoreName),
		html.EscapeString(d.StoreName),
		html.EscapeString(d.Role),
		html.EscapeString(accessDesc),
		html.EscapeString(d.InviteeEmail),
		html.EscapeString(d.InviteeEmail),
		html.EscapeString(d.Role),
		html.EscapeString(d.LoginURL),
		d.ExpiryDays,
	))
	return
}

// === Admin tier upgrade (gift from SellOn) ===

type AdminTierUpgradeData struct {
	UserName     string
	Plan         string    // "pro" | "bisnis"
	ExpiresAt    time.Time // when the granted plan expires
	Features     []string  // plan.Features — what they can now use
	DashboardURL string    // CTA target (e.g. .../settings/subscription)
}

// upgradeTips returns short, practical usage hints tailored to the tier.
// These are guidance (how to make the most of the plan), distinct from
// plan.Features which is the marketing bullet list.
func upgradeTips(plan string) []string {
	common := []string{
		"Buka Mode Kasir POS untuk catat penjualan offline — stok auto-sinkron dengan katalog online.",
	}
	switch strings.ToLower(plan) {
	case "bisnis":
		return append([]string{
			"Atur warna tema toko sesuai brand kamu di Pengaturan → Storefront.",
			"Tambah anggota tim tanpa batas untuk bagi tugas operasional.",
			"Manfaatkan Analisa AI untuk dapat saran stok & baca tren penjualan.",
		}, common...)
	default: // pro
		return append([]string{
			"Aktifkan template pesan WhatsApp biar balas pesanan makin cepat.",
			"Hubungkan kurir untuk hitung ongkir otomatis di checkout.",
			"Cek menu Laporan untuk lihat produk terlaris & export CSV.",
		}, common...)
	}
}

func RenderAdminTierUpgrade(d AdminTierUpgradeData) (subject, text, htmlBody string) {
	planLabel := planDisplayName(d.Plan)
	firstName := firstWordExpiry(d.UserName)
	expiresStr := formatIndoDate(d.ExpiresAt)
	tips := upgradeTips(d.Plan)

	subject = fmt.Sprintf("Selamat! Akun kamu di-upgrade ke paket %s 🎉", planLabel)

	// --- Plain text ---
	var featLines strings.Builder
	for _, f := range d.Features {
		featLines.WriteString("  • ")
		featLines.WriteString(f)
		featLines.WriteString("\n")
	}
	var tipLines strings.Builder
	for _, t := range tips {
		tipLines.WriteString("  → ")
		tipLines.WriteString(t)
		tipLines.WriteString("\n")
	}

	text = fmt.Sprintf(`Halo %s,

Kabar gembira! Tim SellOn baru saja meng-upgrade akunmu ke paket %s. Nikmati semua fitur premium-nya, gratis dari kami. 🎉

Detail paket kamu:
  Paket        : %s
  Status       : Aktif
  Berlaku s/d  : %s

Fitur yang sekarang bisa kamu pakai:
%s
Tips biar makin maksimal:
%s
Buka dasbor dan langsung eksplor:
%s

Selamat berkembang bareng SellOn!

— Tim SellOn
`,
		firstName, planLabel,
		planLabel, expiresStr,
		featLines.String(),
		tipLines.String(),
		d.DashboardURL,
	)

	// --- HTML ---
	var featHTML strings.Builder
	for _, f := range d.Features {
		featHTML.WriteString(fmt.Sprintf(
			`<li style="margin:0 0 8px;padding-left:4px;color:#1e293b;">%s</li>`,
			html.EscapeString(f),
		))
	}
	var tipsHTML strings.Builder
	for _, t := range tips {
		tipsHTML.WriteString(fmt.Sprintf(
			`<li style="margin:0 0 8px;padding-left:4px;color:#334155;">%s</li>`,
			html.EscapeString(t),
		))
	}

	htmlBody = WrapHTML(fmt.Sprintf(`
<p style="margin:0 0 4px;font-size:13px;color:#64748b;text-transform:uppercase;letter-spacing:0.06em;font-weight:600;">Hadiah dari SellOn</p>
<h2 style="margin:0 0 8px;font-size:22px;line-height:1.3;color:#0f172a;">Selamat, %s! 🎉</h2>
<p style="margin:0 0 24px;color:#475569;line-height:1.7;">Tim SellOn baru saja meng-upgrade akunmu ke paket <strong>%s</strong>. Semua fitur premium-nya sekarang aktif — gratis dari kami. Yuk manfaatkan sebaik mungkin!</p>

<table role="presentation" cellpadding="0" cellspacing="0" style="width:100%%;border-collapse:collapse;background:#f0fdf4;border-radius:8px;padding:16px;margin:0 0 28px;">
  <tr><td style="padding:6px 12px;color:#166534;">Paket</td><td style="padding:6px 12px;font-weight:700;color:#0f172a;">%s</td></tr>
  <tr><td style="padding:6px 12px;color:#166534;">Status</td><td style="padding:6px 12px;color:#0f172a;">Aktif</td></tr>
  <tr><td style="padding:6px 12px;color:#166534;">Berlaku sampai</td><td style="padding:6px 12px;font-weight:600;color:#0f172a;">%s</td></tr>
</table>

<h3 style="margin:0 0 12px;font-size:15px;color:#0f172a;">Fitur yang sekarang bisa kamu pakai</h3>
<ul style="margin:0 0 28px;padding-left:20px;line-height:1.6;">%s</ul>

<h3 style="margin:0 0 12px;font-size:15px;color:#0f172a;">Tips biar makin maksimal 🚀</h3>
<ul style="margin:0 0 28px;padding-left:20px;line-height:1.6;">%s</ul>

<p style="margin:0 0 8px;text-align:center;">
  <a href="%s" style="display:inline-block;background:#10b981;color:#fff;padding:14px 28px;border-radius:8px;text-decoration:none;font-weight:700;font-size:15px;">Buka Dasbor &amp; Eksplor →</a>
</p>
<p style="margin:0;color:#94a3b8;font-size:12px;text-align:center;">Paket %s aktif sampai %s. Nikmati setiap fiturnya!</p>`,
		html.EscapeString(firstName),
		html.EscapeString(planLabel),
		html.EscapeString(planLabel),
		html.EscapeString(expiresStr),
		featHTML.String(),
		tipsHTML.String(),
		html.EscapeString(d.DashboardURL),
		html.EscapeString(planLabel),
		html.EscapeString(expiresStr),
	))
	return
}

// RenderPasswordReset is the "lupa password" code email. Same shape as the
// verification code email, different intent + a warning for the case where
// the recipient did not ask for it.
func RenderPasswordReset(name, code string, expiryMinutes int) (subject, text, htmlBody string) {
	greeting := "Halo!"
	if strings.TrimSpace(name) != "" {
		greeting = "Halo " + name + "!"
	}
	subject = fmt.Sprintf("Kode reset password SellOn: %s", code)
	text = fmt.Sprintf(`%s

Kode untuk mengatur ulang password akun SellOn-mu:

%s

Berlaku %d menit. Jangan bagikan kode ini ke siapa pun.
Kalau kamu tidak meminta reset password, abaikan email ini — password kamu tidak berubah.
`, greeting, code, expiryMinutes)
	htmlBody = wrapHTML(fmt.Sprintf(`
<h2 style="margin:0 0 8px;font-size:20px;color:#0f172a;">%s</h2>
<p style="margin:0 0 16px;color:#475569;">Masukkan kode ini untuk mengatur ulang password akun SellOn-mu:</p>
<p style="margin:0 0 16px;font-size:32px;font-weight:700;letter-spacing:6px;color:#0f172a;text-align:center;">%s</p>
<p style="margin:0;color:#475569;font-size:13px;">Berlaku %d menit. Jangan bagikan kode ini. Kalau kamu tidak meminta reset password, abaikan email ini — password kamu tidak berubah.</p>`,
		html.EscapeString(greeting),
		html.EscapeString(code),
		expiryMinutes,
	))
	return
}
