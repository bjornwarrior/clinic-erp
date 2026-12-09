# Cara Menghubungkan Obat/Krim Racikan (`inventory.recipes`) dengan Master Catalog (`master`)

Dalam arsitektur **Glory Clinic ERP**, pemisahan peran antara skema `master` dan `inventory` untuk produk racikan bekerja dengan pola **Phantom BOM (*Made-to-Order*)**: **`master` memegang identitas jual & harga**, sedangkan **`inventory` memegang resep takaran & stok fisik bahan bakunya**.

---

## Diagram Alur Integrasi Lintas Skema

```mermaid
flowchart LR
    subgraph MASTER["Skema master (Katalog & Harga)"]
        P["<b>master.products</b><br/>Krim Malam Racik 10g<br/>(type: COMPOUND_RECIPE)"]
        CP["<b>master.catalog_prices</b><br/>Harga Jual & Floor Price<br/>per Outlet"]
        ING["<b>master.ingredients</b><br/>Cream Base, Niacinamide,<br/>Pot Krim 10g"]
        P --- CP
    end

    subgraph INV["Skema inventory (Formula & Stok Fisik)"]
        R["<b>inventory.recipes</b><br/>Header Formula (v1)<br/>FK: product_id (1:1)"]
        RI["<b>inventory.recipe_items</b><br/>Takaran + Wastage %<br/>FK: ingredient_id"]
        STK["<b>product_stocks & item_batches</b><br/>Saldo Fisik & Expiry (FEFO)"]
        R --- RI
        RI --> STK
    end

    P == "1. Dihubungkan oleh Apoteker" ==> R
    ING == "2. Dipilih sebagai bahan" ==> RI
```

---

## Langkah-Langkah Integrasi & Alur Kerja

### 1. Pendaftaran di Master Catalog (`master.products` & `master.catalog_prices`)
* **Daftarkan sebagai Produk Jadi di `master.products`:** Setiap racikan standar klinik (misalnya *"Krim Malam Racik Acne 10g"* atau *"Serum Flek Racik Level 1"*) tetap dibuat di halaman **Master Catalog → Products** dengan kategori racikan (`COMPOUND_RECIPE`) dan `requires_prescription = true`.
* **Tujuan:**
  * Produk memiliki **SKU**, **satuan jual** (`Pot` / `Tube`), serta **harga resmi + floor price** di `master.catalog_prices` per cabang.
  * Dokter dapat langsung memilihnya di **E-Resep**, kasir dapat memindainya di **POS Billing**, dan admin dapat memasukkannya ke dalam **Package / Membership** tanpa perlu membuat tabel harga baru.
* **Status Stok Produk Jadi:** Produk racikan tidak disimpan sebagai stok jadi di rak (`product_stocks` produk jadinya nol / non-stok), karena baru diracik saat ada transaksi (*made-to-order*).

### 2. Pendaftaran Bahan Baku di Master Ingredients (`master.ingredients`)
* Seluruh bahan penyusun racikan—termasuk **bahan aktif** (*Tretinoin*, *Hydroquinone*, *Niacinamide*), **basis krim** (*Cream Base*), hingga **kemasan habis pakai** (*Pot Krim 10g*, *Etiket*)—terdaftar di **Master Catalog → Ingredients**.
* Di modul **Inventory**, bahan-bahan inilah yang menerima barang dari supplier (`GRN`), memiliki nomor **Batch**, **Tanggal Kedaluwarsa (`expiry_date`)**, dan saldo stok fisik per cabang.

### 3. Penyusunan Formula di Inventory (`inventory.recipes` & `inventory.recipe_items`)
* Di antarmuka modul **Inventory → Formula Racikan (`Recipes`)**, apoteker memilih produk racikan yang sudah dibuat di `master.products` (relasi 1-ke-1 via `product_id UNIQUE`), lalu menambahkan daftar `ingredient_id` beserta takaran per 1 unit output dan persentase susut timbang (`wastage_percent`, misal `2%` untuk krim/serbuk yang menempel di mortir).
* **Sinkronisasi UI di Halaman Master Product *(Opsional tapi Praktis)*:** Pada tab detail produk di `master.products` yang bertipe `COMPOUND_RECIPE`, tampilkan kartu ringkasan *read-only* **"Komposisi Formula Aktif (dari Inventory)"** beserta tombol pintasan **"Atur Formula di Inventory"** agar apoteker maupun admin langsung mengetahui apakah produk racikan tersebut sudah memiliki resep atau belum.

### 4. Eksekusi Otomatis Saat Penjualan / E-Resep (*Recipe Explosion* di Go Service)
Saat kasir memproses *invoice* atau apoteker menyelesaikan e-resep yang memuat `product_id` tersebut:
1. **Go Service** membaca harga jual dari `master.catalog_prices` seperti produk ritel biasa.
2. **Go Service** mengecek `inventory.recipes` untuk `product_id` terkait. Karena resep ditemukan, sistem **tidak memotong stok produk jadi**, melainkan menghitung kebutuhan tiap bahan baku:
   $$\text{Kebutuhan Bahan} = \text{qty\_terjual} \times \text{recipe\_items.quantity} \times \left(1 + \frac{\text{wastage\_percent}}{100}\right)$$
3. Sistem memotong saldo batch bahan baku di `inventory.batch_stocks` dan `inventory.product_stocks` berdasarkan tanggal kedaluwarsa terdekat (**FEFO — *First-Expired, First-Out***), lalu mencatatnya ke `inventory.stock_movements` dengan tipe **`RECIPE_DEDUCT`**.

> **Catatan untuk Racikan Custom Bebas:**
> Jika dokter membuat **racikan custom bebas** di luar katalog standar—misalnya mencampur 3 bahan sesuai kondisi kulit pasien hari itu—kasir cukup menagih item jasa **"Jasa Racik & Kemasan Custom"** dari `master.products`, sementara bahan-bahan aktual yang dipakai dicatat pada lembar resep klinis/EMR untuk memotong stok bahan baku via **`BOM_DEDUCT`**.