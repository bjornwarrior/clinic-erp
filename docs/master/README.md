# Dokumentasi Master Data

Mulai dari panduan implementasi utama:

- **[GENERATOR_AND_IMPLEMENTATION.md](./GENERATOR_AND_IMPLEMENTATION.md)** — arsitektur, cara kerja generator, anatomi modul, RBAC, integrasi frontend, troubleshooting, dan cara menambah modul baru.

Dokumentasi per tabel (di-generate otomatis oleh `backend/gen`):

- [Companies](./companies.md)
- [Outlets](./outlets.md)
- [Rooms](./rooms.md)
- [Devices](./devices.md)

Dokumentasi IAM/RBAC terkait:

- [Arsitektur & RBAC IAM](../iam/ARCHITECTURE_AND_RBAC.md)
- [Kontrak API IAM](../iam/API_CONTRACT.md)
- [Panduan Permission Developer](../iam/PERMISSION_DEVELOPER_GUIDE.md)

## Generate ulang satu modul

```bash
cd backend
go run ./gen -schema=master -table=<nama_tabel> -force
```

> File `docs/master/<table>.md` dan kode di `backend/internal/modules/master/<module>/` serta `frontend/src/modules/master/<module>/` akan ditimpa saat generator dijalankan dengan `-force`. Panduan `GENERATOR_AND_IMPLEMENTATION.md` ini ditulis manual dan tidak ikut ditimpa.
