# Brief: ilustrasi section landing (Seedream, vektor, 1:1)

**Tanggal:** 08-12-2026
**Tujuan:** set ilustrasi baru untuk panel fitur di landing sellon.id (`FeatureExplorer` +
`MobileApp`), menggantikan ilustrasi Gemini di `web/public/home/`.
**Generator:** BytePlus Seedream 5.0 Flash (`dola-seedream-5-0-flash-260915`, ±$0,03/gambar),
2048×2048. Seedream 5.5 belum diaktifkan di akun BytePlus.
**Output mentah:** `marketing/nanobanana/landing-<fitur>-08-12-2026.png`

## Arah visual (dari `sellon_brand_style_guide.md`)

- Flat minimal vektor — **bukan isometrik, bukan komik**, tanpa outline tebal
- Emerald dominan: `#10b981`, `#059669`, `#d1fae5`; netral slate `#334155`, `#f1f5f9`, putih
- Maksimal 3 warna selain netral; tanpa gradien, tekstur, atau render 3D
- **Tanpa teks, angka, logo** — copy halaman yang menjelaskan; layar/struk pakai blok & garis
- Latar putih polos supaya bisa di-cut-out ke transparan seperti set lama
- Objek di tengah, ruang kosong lega, satu bayangan datar lembut di bawah objek

## Daftar gambar

| Key (`HOME_FEATURES`) | Konsep |
|---|---|
| `toko-online` | HP menampilkan katalog toko + kartu produk melayang + tas belanja |
| `kasir-pos` | Tablet kasir di stand, printer struk, standee QR, laci uang |
| `pesan-di-meja` | Meja kafe dengan standee QR, HP pembeli memesan, piring/gelas |
| `program-reseller` | Satu toko pusat terhubung ke 3 toko kecil, paket berpindah |
| `kelas-online` | Laptop memutar video pelajaran, daftar modul, ikon gembok terbuka |
| `stok-bahan-baku` | Rak bahan (karung, toples, botol) + clipboard checklist |
| `mobile-app` | Tangan memegang HP dengan dashboard ringkas + notifikasi pesanan |

## Hasil (08-12-2026)

- Dipakai untuk 6 panel `FeatureExplorer`; `mobile-app` tetap gambar Gemini lama.
- Final: `landing-<fitur>-08-12-2026.png`. `-v1` = versi ditolak (tangan terpotong / terlalu
  ramai), `-key` = versi latar magenta untuk chroma key.
- Cut-out: latar putih Seedream (252–254) sama dengan putih di dalam objek, jadi flood fill
  memakan struk/gembok/gelas. Solusi: edit Seedream "ganti latar jadi #FF00FF" → chroma key
  magenta + hapus spill → crop → palet 64 warna → `web/public/home/<fitur>.png`.
- Total biaya ±$0,45 (15 panggilan Seedream 5.0 Flash).

## Catatan

- Uji 1 (`landing-kasir-pos-08-12-2026.png`) isometrik + outline, ada ubin 4 kotak mirip logo
  Windows → tidak sesuai panduan. Uji 2 mengikuti panduan di atas.
- Set lama non-square; kalau diganti 1:1, ukuran di `web/src/components/home/feature-art.tsx`
  (`ART`) dan tata letak panel perlu dicek ulang.
