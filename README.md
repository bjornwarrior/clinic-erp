# Project ERP Klinik Kecantikan

Aplikasi ERP multi-cabang dengan backend Go (Echo + PostgreSQL) dan frontend React + TypeScript + Tailwind CSS.

## Dokumentasi

- **[Panduan implementasi generator & modul master data](docs/master/GENERATOR_AND_IMPLEMENTATION.md)** — mulai dari sini untuk memahami alur kode, generator fullstack, RBAC, dan integrasi UI.
- [Dokumentasi master data](docs/master/README.md)
- [Arsitektur & RBAC IAM](docs/iam/ARCHITECTURE_AND_RBAC.md)
- [Kontrak API IAM](docs/iam/API_CONTRACT.md)
- [Panduan permission developer](docs/iam/PERMISSION_DEVELOPER_GUIDE.md)
- [ERD master](docs/erd/MASTER_SCHEMAS.sql)
- [ERD IAM](docs/erd/IAM_SCHEMAS.sql)

## Menjalankan cepat dengan Docker

Siapkan `.env` (contoh tersedia di `.env.example`), lalu:

```bash
docker compose up --build -d
```

- Frontend: http://localhost:5173
- Backend health: http://localhost:8080/api/v1/health
- PostgreSQL: `localhost:5432`

## Development lokal

Backend:

```bash
cd backend
go mod tidy
go run ./cmd/api
```

Frontend:

```bash
cd frontend
npm install
npm run dev
```

## Pemeriksaan sebelum selesai

```bash
cd backend && go mod tidy && go vet ./... && go build ./...
cd frontend && npm run lint && npm run build
```

## Modul master hasil generate

- `companies`
- `outlets`
- `rooms`
- `devices`

Generator ada di `backend/gen/main.go` dan dijalankan dari folder `backend`:

```bash
go run ./gen -schema=master -table=<nama_tabel> -force
```

Detail lengkap ada di [panduan implementasi](docs/master/GENERATOR_AND_IMPLEMENTATION.md).
