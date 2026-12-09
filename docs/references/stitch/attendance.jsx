<!DOCTYPE html><html lang="id"><head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Master Data Attendance &amp; Audit Logs — Glory Clinic ERP</title>
  <script src="https://cdn.tailwindcss.com?plugins=forms,container-queries"></script>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&amp;display=swap" rel="stylesheet">
  <style>
    :root {
      color-scheme: light;
      --bg-app: #F0F9FF;
      --bg-app-alt: #F8FAFC;
      --bg-surface: #FFFFFF;
      --bg-muted: #F1F5F9;
      --bg-subtle: #F1F5F9;
      --border-subtle: #E0F2FE;
      --border-card: #E2E8F0;
      --text-primary: #0F172A;
      --text-secondary: #475569;
      --primary: #0284C7;
      --primary-hover: #0369A1;
      --primary-soft-bg: #E0F2FE;
      --primary-soft-text: #0369A1;
    }
    .dark {
      color-scheme: dark;
      --bg-app: #060B19;
      --bg-app-alt: #060B19;
      --bg-surface: #0B132B;
      --bg-muted: #0F172A;
      --bg-subtle: #0F172A;
      --border-subtle: #1D3557;
      --border-card: #1E293B;
      --text-primary: #F1F5F9;
      --text-secondary: #94A3B8;
      --primary: #0EA5E9;
      --primary-hover: #0284C7;
      --primary-soft-bg: rgba(14, 165, 233, 0.15);
      --primary-soft-text: #38BDF8;
    }
    body { font-family: 'Inter', system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; -webkit-font-smoothing: antialiased; }
    .shadow-xs { box-shadow: 0 1px 2px 0 rgb(0 0 0 / 0.05); }
  </style>
  <script>
    tailwind.config = { darkMode: 'class' };
    function toggleTheme() {
      const isDark = document.documentElement.classList.toggle('dark');
      try { localStorage.setItem('erp_theme', isDark ? 'dark' : 'light'); } catch (e) {}
    }
    function switchMasterTab(tabId) {
      ['shifts', 'patterns', 'geofence', 'holidays', 'leave-types', 'audit'].forEach((id) => {
        document.getElementById('panel-' + id).classList.toggle('hidden', id !== tabId);
        document.getElementById('tab-' + id).className = id === tabId
          ? 'inline-flex items-center gap-1.5 rounded-xl bg-[var(--primary)] px-3.5 py-2 text-xs font-semibold text-white shadow-sm'
          : 'inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]';
      });
    }
  </script>
</head>
<body class="bg-[var(--bg-app)] text-[var(--text-primary)]">
  <div class="flex min-h-[1024px] bg-[var(--bg-app)] text-[var(--text-primary)]" data-stitch-vh="min-h-[1024px]===min-h-screen">
    <!-- Sidebar Desktop -->
    <aside class="sticky top-0 hidden min-h-[1024px] w-64 shrink-0 flex-col border-r border-[var(--border-subtle)] bg-[var(--bg-surface)] lg:flex" data-stitch-vh="min-h-[1024px]===min-h-screen">
      <div class="flex h-16 items-center gap-3 border-b border-[var(--border-subtle)] px-4">
        <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--primary)] text-white shadow-sm">
          <svg class="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path></svg>
        </div>
        <div class="min-w-0">
          <p class="truncate text-sm font-bold text-[var(--text-primary)]">Glory Clinic ERP</p>
          <p class="truncate text-[11px] text-[var(--text-secondary)]">Enterprise Shield IAM</p>
        </div>
      </div>
      <nav class="min-h-0 flex-1 space-y-4 overflow-y-auto px-3 py-4">
        <div>
          <div class="mb-1 px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">HR &amp; Attendance</div>
          <div class="space-y-1">
            <a href="#" class="flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"><span>Clock-In / Out</span></a>
            <a href="#" class="flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"><span>Summary Daily</span></a>
            <a href="#" class="flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"><span>Attendance Logs</span></a>
            <a href="#" class="flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"><span>Jadwal &amp; Roster</span></a>
            <a href="#" class="flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"><span>Cuti &amp; Koreksi</span></a>
            <a href="#" class="flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"><span>Summary Monthly</span></a>
            <a href="#" class="flex items-center gap-3 rounded-xl bg-[var(--primary-soft-bg)] px-3 py-2 text-sm font-medium text-[var(--primary-soft-text)]"><span>Master &amp; Audit</span></a>
          </div>
        </div>
      </nav>
      <div class="border-t border-[var(--border-subtle)] p-3">
        <div class="rounded-xl bg-[var(--bg-muted)] px-3 py-2.5">
          <p class="truncate text-xs font-semibold text-[var(--text-primary)]">dr. Amanda Putri</p>
          <p class="truncate text-[11px] text-[var(--text-secondary)]">@amanda.putri • Scope: GLOBAL</p>
        </div>
      </div>
    </aside>

    <!-- Main Column -->
    <div class="flex min-w-0 flex-1 flex-col">
      <header class="sticky top-0 z-30 flex h-16 items-center justify-between gap-4 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 px-4 backdrop-blur-sm sm:px-6">
        <select aria-label="Pilih Cabang" class="max-w-[230px] rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none">
          <option value="global">Semua Cabang / Kantor Pusat (Global)</option>
          <option value="1">[JKT-01] Klinik Jakarta Selatan</option>
        </select>
        <div class="flex items-center gap-2.5">
          <button type="button" onclick="toggleTheme()" class="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-1.5 text-xs font-semibold text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]">Tema</button>
          <div class="flex items-center gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-2.5 py-1">
            <span class="flex h-6 w-6 items-center justify-center rounded-full bg-[var(--primary-soft-bg)] text-[11px] font-bold text-[var(--primary-soft-text)]">AP</span>
            <span class="hidden text-xs font-semibold text-[var(--text-primary)] sm:inline">dr. Amanda Putri</span>
          </div>
        </div>
      </header>

      <main class="mx-auto w-full max-w-7xl flex-1 space-y-5 p-4 sm:p-6">
        <!-- PageHeader -->
        <div>
          <p class="mb-1 text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">HR &amp; Attendance</p>
          <h1 class="text-2xl font-bold tracking-tight text-[var(--text-primary)]">Master Attendance &amp; Audit Logs</h1>
          <p class="mt-1 max-w-3xl text-sm text-[var(--text-secondary)]">Konfigurasi Master Shift, Pola Rotasi, Geofencing GPS Cabang, Kalender Libur, Jenis Cuti, serta inspeksi Audit Trail komprehensif.</p>
        </div>

        <!-- TabBar (6 tabs, Audit Log selalu terakhir per DESIGN.md §6.8) -->
        <div class="overflow-x-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1.5 shadow-xs">
          <div class="flex min-w-max items-center gap-1">
            <button id="tab-shifts" type="button" onclick="switchMasterTab(&#39;shifts&#39;)" class="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]">Master Shift</button>
            <button id="tab-patterns" type="button" onclick="switchMasterTab(&#39;patterns&#39;)" class="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]">Pola Shift</button>
            <button id="tab-geofence" type="button" onclick="switchMasterTab(&#39;geofence&#39;)" class="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]">Geofencing Outlet</button>
            <button id="tab-holidays" type="button" onclick="switchMasterTab(&#39;holidays&#39;)" class="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]">Kalender Libur</button>
            <button id="tab-leave-types" type="button" onclick="switchMasterTab(&#39;leave-types&#39;)" class="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]">Jenis Cuti &amp; Izin</button>
            <button id="tab-audit" type="button" onclick="switchMasterTab(&#39;audit&#39;)" class="inline-flex items-center gap-1.5 rounded-xl bg-[var(--primary)] px-3.5 py-2 text-xs font-semibold text-white shadow-sm">Audit Log</button>
          </div>
        </div>

        <!-- Tab 1: Master Shift (Inline CRUD) -->
        <div id="panel-shifts" class="hidden space-y-5">
          <section class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
            <div class="border-b border-[var(--border-card)] px-5 py-4">
              <h2 class="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Master Shift Klinik</h2>
              <p class="mt-1 text-xs text-[var(--text-secondary)]">Atur jam masuk, jam pulang, toleransi keterlambatan, dan status lintas hari.</p>
            </div>
            <div class="p-5 space-y-5">
              <div class="grid grid-cols-12 gap-3 items-end">
                <div class="col-span-6 md:col-span-2">
                  <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Kode <span class="text-rose-500">*</span></label>
                  <input type="text" placeholder="SHF-PAGI" class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
                </div>
                <div class="col-span-6 md:col-span-4">
                  <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Nama Shift <span class="text-rose-500">*</span></label>
                  <input type="text" placeholder="Shift Pagi Klinik" class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
                </div>
                <div class="col-span-6 md:col-span-2">
                  <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Jam Masuk</label>
                  <input type="time" value="08:00" class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
                </div>
                <div class="col-span-6 md:col-span-2">
                  <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Jam Pulang</label>
                  <input type="time" value="16:00" class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
                </div>
                <div class="col-span-12 md:col-span-2">
                  <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Toleransi (mnt)</label>
                  <input type="number" value="5" class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
                </div>
                <div class="col-span-12 flex gap-2">
                  <button type="button" class="rounded-xl bg-[var(--primary)] px-4 py-2 text-xs font-semibold text-white hover:bg-[var(--primary-hover)]">Simpan Shift</button>
                </div>
              </div>
              <div class="divide-y divide-[var(--border-card)] rounded-xl border border-[var(--border-card)]">
                <div class="flex items-center justify-between px-4 py-3 text-sm">
                  <div>
                    <p class="font-semibold">Shift Pagi Klinik <span class="font-mono text-[11px] text-[var(--text-secondary)]">(SHF-PAGI)</span></p>
                    <p class="text-xs text-[var(--text-secondary)]">08:00 - 16:00 WIB • Toleransi 5 menit</p>
                  </div>
                  <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Aktif</span>
                </div>
                <div class="flex items-center justify-between px-4 py-3 text-sm">
                  <div>
                    <p class="font-semibold">Shift Siang Klinik <span class="font-mono text-[11px] text-[var(--text-secondary)]">(SHF-SIANG)</span></p>
                    <p class="text-xs text-[var(--text-secondary)]">12:00 - 20:00 WIB • Toleransi 5 menit</p>
                  </div>
                  <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Aktif</span>
                </div>
              </div>
            </div>
          </section>
        </div>

        <!-- Tab 2: Pola Shift -->
        <div id="panel-patterns" class="hidden">
          <section class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs space-y-3">
            <h2 class="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Master Pola Rotasi Shift</h2>
            <div class="grid gap-3 md:grid-cols-3">
              <div class="rounded-xl border border-[var(--border-card)] p-4"><p class="font-semibold">Pola 5-2 Reguler</p><p class="mt-1 text-xs text-[var(--text-secondary)]">5 hari kerja, 2 hari libur berurutan.</p></div>
              <div class="rounded-xl border border-[var(--border-card)] p-4"><p class="font-semibold">Pola 6-1 Operasional</p><p class="mt-1 text-xs text-[var(--text-secondary)]">6 hari kerja, 1 hari libur mingguan.</p></div>
              <div class="rounded-xl border border-[var(--border-card)] p-4"><p class="font-semibold">Rotasi 2 Shift Klinik</p><p class="mt-1 text-xs text-[var(--text-secondary)]">Pergantian mingguan Shift Pagi &amp; Siang.</p></div>
            </div>
          </section>
        </div>

        <!-- Tab 3: Geofencing Outlet -->
        <div id="panel-geofence" class="hidden">
          <section class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs space-y-4">
            <h2 class="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Titik Koordinat GPS &amp; Radius Geofencing Cabang</h2>
            <div class="divide-y divide-[var(--border-card)] rounded-xl border border-[var(--border-card)]">
              <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
                <div>
                  <p class="font-semibold">[JKT-01] Klinik Jakarta Selatan</p>
                  <p class="font-mono text-xs text-[var(--text-secondary)]">Lat: -6.261493 • Lng: 106.810600 • Radius: 100 meter</p>
                </div>
                <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Geofencing Aktif</span>
              </div>
              <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
                <div>
                  <p class="font-semibold">[BDG-01] Klinik Bandung Dago</p>
                  <p class="font-mono text-xs text-[var(--text-secondary)]">Lat: -6.889120 • Lng: 107.613480 • Radius: 120 meter</p>
                </div>
                <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Geofencing Aktif</span>
              </div>
            </div>
          </section>
        </div>

        <!-- Tab 4: Kalender Libur -->
        <div id="panel-holidays" class="hidden">
          <section class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs space-y-3">
            <h2 class="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Kalender Hari Libur Nasional &amp; Cuti Bersama (2026)</h2>
            <div class="rounded-xl border border-[var(--border-card)] px-4 py-3 text-sm flex items-center justify-between">
              <div><p class="font-semibold">Hari Raya Natal</p><p class="text-xs text-[var(--text-secondary)]">25 Des 2026 • Libur Nasional</p></div>
              <span class="inline-flex rounded-full bg-rose-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-rose-600 dark:text-rose-400">Libur Nasional</span>
            </div>
          </section>
        </div>

        <!-- Tab 5: Jenis Cuti & Izin -->
        <div id="panel-leave-types" class="hidden">
          <section class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs space-y-3">
            <h2 class="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Master Jenis Cuti &amp; Izin</h2>
            <div class="rounded-xl border border-[var(--border-card)] px-4 py-3 text-sm flex items-center justify-between">
              <div><p class="font-semibold">Cuti Tahunan</p><p class="text-xs text-[var(--text-secondary)]">Maks 12 hari/tahun • Dibayar Penuh • Tanpa Lampiran Wajib</p></div>
              <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Aktif</span>
            </div>
          </section>
        </div>

        <!-- Tab 6: Audit Log Komprehensif (Default aktif untuk menonjolkan PRD §3.9) -->
        <div id="panel-audit" class="space-y-5">
          <!-- Filter Ketat Audit Logs (PRD §3.9) -->
          <section class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
            <div class="grid grid-cols-12 gap-3 items-end">
              <div class="col-span-12 md:col-span-4 xl:col-span-3">
                <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Kategori Aktivitas</label>
                <select class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
                  <option value>Semua Aktivitas</option>
                  <option value="SHIFT">Perubahan Jadwal &amp; Shift</option>
                  <option value="DAILY">Absensi Harian</option>
                  <option value="LEAVE">Cuti / Izin / Sakit</option>
                  <option value="CORRECTION">Koreksi Absensi</option>
                  <option value="MONTHLY">Rekap Bulanan Payroll</option>
                </select>
              </div>
              <div class="col-span-12 md:col-span-4 xl:col-span-3">
                <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Jenis Tindakan</label>
                <select class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
                  <option value>Semua Tindakan</option>
                  <option value="CREATED">Jadwal / Data Dibuat</option>
                  <option value="SHIFT_CHANGED">Shift / Data Diubah</option>
                  <option value="APPROVED">Disetujui (Approved)</option>
                  <option value="REJECTED">Ditolak (Rejected)</option>
                  <option value="LOCKED">Dikunci / Dibuka</option>
                </select>
              </div>
              <div class="col-span-12 md:col-span-4 xl:col-span-3">
                <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Karyawan Terdampak</label>
                <input type="text" placeholder="Cari nama / NIP..." class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
              </div>
              <div class="col-span-12 md:col-span-4 xl:col-span-3">
                <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Pelaku / Approver</label>
                <input type="text" placeholder="Nama atasan / HR..." class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
              </div>
              <div class="col-span-6 md:col-span-4 xl:col-span-3">
                <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Dari Tanggal</label>
                <input type="date" value="2026-12-01" class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
              </div>
              <div class="col-span-6 md:col-span-4 xl:col-span-3">
                <label class="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Sampai Tanggal</label>
                <input type="date" value="2026-12-08" class="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm">
              </div>
              <div class="col-span-12 xl:col-span-6 flex flex-wrap gap-2">
                <button type="button" class="rounded-xl bg-[var(--primary)] px-3.5 py-2 text-xs font-semibold text-white hover:bg-[var(--primary-hover)]">Terapkan Filter</button>
                <button type="button" class="rounded-xl border border-[var(--border-card)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] hover:border-[var(--primary)]">Reset Filter</button>
              </div>
            </div>
          </section>

          <!-- Timeline Audit Manusiawi (DESIGN.md §7.5 B) -->
          <section class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
            <h2 class="mb-4 text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Jejak Audit Operasional Attendance</h2>
            <ol class="relative space-y-4 border-l border-[var(--border-card)] pl-5">
              <!-- Entri 1: Inline Edit Shift di Summary Daily -->
              <li class="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                <span class="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]"></span>
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="inline-flex rounded-full bg-sky-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-sky-600 dark:text-sky-400">Shift Diubah</span>
                    <span class="text-sm font-semibold text-[var(--text-primary)]">Sinta Maharani</span>
                    <span class="inline-flex rounded-full bg-[var(--primary-soft-bg)] px-2.5 py-0.5 text-[11px] font-semibold text-[var(--primary-soft-text)]">[JKT-01] Klinik Jakarta Selatan</span>
                  </div>
                  <span class="text-[11px] text-[var(--text-secondary)]">08 Des 2026, 14:25 WIB • 2 menit lalu</span>
                </div>
                <div class="mt-3 space-y-2 text-xs">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="font-medium text-[var(--text-secondary)]">Shift Harian:</span>
                    <span class="rounded-md bg-rose-500/10 px-2 py-0.5 font-mono text-[11px] text-rose-600 line-through dark:text-rose-400">Shift Pagi (08:00 - 16:00)</span>
                    <span class="text-[var(--text-secondary)]">→</span>
                    <span class="rounded-md bg-emerald-500/10 px-2 py-0.5 font-mono text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Shift Siang (12:00 - 20:00)</span>
                  </div>
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="font-medium text-[var(--text-secondary)]">Status &amp; Terlambat:</span>
                    <span class="rounded-md bg-rose-500/10 px-2 py-0.5 font-mono text-[11px] text-rose-600 line-through dark:text-rose-400">Terlambat (232 mnt)</span>
                    <span class="text-[var(--text-secondary)]">→</span>
                    <span class="rounded-md bg-emerald-500/10 px-2 py-0.5 font-mono text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Hadir (0 mnt)</span>
                  </div>
                </div>
                <div class="mt-3 rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                  <span class="font-semibold text-[var(--text-primary)]">Alasan:</span> Pertukaran jadwal mendadak terapis jaga siang. (Diubah oleh dr. Amanda Putri — Outlet Manager)
                </div>
              </li>

              <!-- Entri 2: Approval Cuti dengan Timestamp Persis -->
              <li class="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                <span class="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]"></span>
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Disetujui</span>
                    <span class="text-sm font-semibold text-[var(--text-primary)]">Nadia Kusuma — Sakit dengan Surat Dokter</span>
                  </div>
                  <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Disetujui pada: 08 Des 2026, 14:22 WIB oleh dr. Amanda Putri (Outlet Manager)</span>
                </div>
                <div class="mt-3 rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                  <span class="font-semibold text-[var(--text-primary)]">Alasan:</span> Surat keterangan dokter terverifikasi, kuota cuti sakit diterapkan 08 Des s/d 09 Des 2026.
                </div>
              </li>

              <!-- Entri 3: Generate Roster Periode -->
              <li class="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                <span class="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]"></span>
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">Jadwal Dibuat</span>
                    <span class="text-sm font-semibold text-[var(--text-primary)]">Generate Roster Periode Desember 2026 (48 Karyawan)</span>
                  </div>
                  <span class="text-[11px] text-[var(--text-secondary)]">01 Des 2026, 09:05 WIB • oleh Rina Wijaya (HR Manager)</span>
                </div>
              </li>
            </ol>
          </section>
        </div>
      </main>
    </div>
  </div>


</body></html>