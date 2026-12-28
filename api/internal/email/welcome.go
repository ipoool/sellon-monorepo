package email

import (
	"html"
	"strings"
)

type WelcomeData struct {
	Name      string // empty when Google gave us no name
	WebOrigin string // canonical web origin, no path
}

// RenderWelcome builds the one email a new account gets after signing up.
//
// The intro video is a linked picture, not a <video>: Gmail and Outlook strip
// video tags. The picture is a JPEG because Outlook cannot show WebP, and it
// is served by the web app itself (web/public/home/intro-email.jpg) for the
// same reason as logoURL. The link lands on the home page's #video section,
// where the visitor presses play.
func RenderWelcome(d WelcomeData) (subject, text, htmlBody string) {
	subject = "Selamat datang di SellOn"

	greeting := "Halo!"
	if name := strings.TrimSpace(d.Name); name != "" {
		greeting = "Halo " + name + "!"
	}
	intro := "Terima kasih sudah daftar di SellOn — platform jualan WhatsApp untuk UMKM Indonesia. " +
		"Toko-mu sudah siap dibuat. Langkah berikutnya: lengkapi profil toko, " +
		"tambah produk pertama, dan share link toko-mu ke pembeli."
	videoLead := "Kenalan dulu dengan fitur-fiturnya lewat video 1 menit ini:"

	origin := strings.TrimRight(strings.TrimSpace(d.WebOrigin), "/")
	dashURL := origin + "/dashboard"
	videoURL := origin + "/#video"

	text = greeting + "\n\n" + intro +
		"\n\nMulai jualan: " + dashURL +
		"\n\n" + videoLead + "\n" + videoURL +
		"\n\nKalau ada pertanyaan, balas saja email ini — kami siap bantu.\n\n— Tim SellOn"

	dash, video := html.EscapeString(dashURL), html.EscapeString(videoURL)
	htmlBody = wrapHTML(`
<h1 style="margin:0 0 12px;font-size:18px;font-weight:600;color:#0f172a;">` + html.EscapeString(greeting) + `</h1>
<p style="margin:0 0 16px;font-size:15px;line-height:1.6;color:#334155;">` + html.EscapeString(intro) + `</p>
<p style="margin:0 0 8px;">
  <a href="` + dash + `" style="display:inline-block;background:#10b981;color:#fff;padding:12px 22px;border-radius:8px;text-decoration:none;font-weight:600;">Mulai Jualan</a>
</p>
<p style="margin:28px 0 12px;font-size:15px;line-height:1.6;color:#334155;">` + html.EscapeString(videoLead) + `</p>
<a href="` + video + `" style="display:block;text-decoration:none;color:#10b981;font-weight:600;">
  <img src="` + html.EscapeString(origin) + `/home/intro-email.jpg" alt="Tonton video perkenalan SellOn (1 menit)" width="496" style="display:block;width:100%;max-width:496px;height:auto;border:1px solid #e2e8f0;border-radius:12px;" />
</a>
<p style="margin:24px 0 0;font-size:13px;line-height:1.6;color:#475569;">
  Kalau ada pertanyaan, balas saja email ini — kami siap bantu.
</p>
<p style="margin:8px 0 0;font-size:12px;color:#64748b;">Atau buka link berikut di browser:<br>
  <a href="` + dash + `" style="color:#10b981;text-decoration:none;word-break:break-all;">` + dash + `</a>
</p>`)
	return
}
