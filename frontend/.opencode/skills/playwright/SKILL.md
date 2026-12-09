---
name: playwright
description: Run end-to-end browser verification using Playwright in headless Chromium to test UI rendering, debounced AJAX network requests, filters, file uploads, and form submissions.
---

# Playwright E2E Browser Verification Skill

Gunakan skill ini setiap kali perlu memverifikasi perilaku UI dan jaringan API di browser nyata.

## Aturan Eksekusi
1. Jalankan pengujian menggunakan Playwright (`npx playwright test` atau skrip Node/TS Playwright headless Chromium) dari direktori `frontend/`.
2. Pastikan backend Go dan frontend dev/preview server sudah berjalan sebelum menjalankan skrip Playwright (atau gunakan `webServer` di konfigurasi Playwright).
3. Verifikasi tidak hanya elemen DOM yang tampil, tetapi juga **request & response jaringan (`page.waitForRequest` / `page.waitForResponse`)** untuk memastikan parameter query (`search`, filter status) dan `multipart/form-data` terkirim dengan benar serta mengembalikan status `200`/`201`.
4. Untuk pengujian upload file (`input[type="file"]`), gunakan `locator.setInputFiles(...)` dengan file gambar valid (PNG/JPEG) sementara, lalu verifikasi tag `<img>` berhasil dimuat (`naturalWidth > 0`).
5. Hapus/bersihkan data dummy hasil E2E test atau isolasi dengan prefix khusus (mis. `E2E-TEST-`) setelah pengujian selesai agar database development tetap rapi.
