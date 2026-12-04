# POS System

A modern Point of Sale system built with **Go + Fiber** (backend) and **SvelteKit + Tailwind CSS** (frontend).

## Stack

- **Backend:** Go, Fiber, PostgreSQL, JWT
- **Frontend:** SvelteKit 5 (runes), Tailwind CSS v4, Lucide icons

## Setup

### 1. PostgreSQL

Create a database:
```sql
CREATE DATABASE pos_db;
```

### 2. Backend

```sh
cd backend
cp .env.example .env
# Edit .env with your database credentials and JWT secret

go run ./cmd/main.go
```

The API runs on `http://localhost:8080`.

To create the platform super administrator locally, set `SUPER_ADMIN_NAME`, `SUPER_ADMIN_EMAIL`, and a strong `SUPER_ADMIN_PASSWORD` (at least 12 characters) in the backend environment, then run:

```sh
go run ./cmd/create-super-admin
```

Remove the password from the environment after creation. In the hosted Docker container, use the same three environment variables and run `./create-super-admin` from `/app`; that provisioning binary is included in the image. Super admins sign in at `/login` and are sent to `/super-admin`, where they can change their password. Register shop accounts at `/register`. For local development only, `go run ./cmd/seed` creates a shop administrator with the development credentials shown by that command.

### 3. Frontend

```sh
# from the project root
npm install
npm run dev
```

The app runs on `http://localhost:5173`.

## Deploy to Render

This repository includes a `Dockerfile` and `render.yaml` for a Render web service connected to a Neon PostgreSQL database.

1. Push the repository to GitHub.
2. In Neon, create a PostgreSQL project and copy its pooled connection string from **Connect**. Use the generated value as-is; its hostname includes `-pooler` and it includes `sslmode=require`. Keep the connection string private.
3. In Render, choose **New → Blueprint** and select this repository.
4. Apply the blueprint. When prompted for `DATABASE_URL`, paste the Neon pooled connection string. Render generates `JWT_SECRET`; do not commit either value to the repository.
5. Register the first shop owner at `/register`. Provision a platform super admin through the hosted service environment and shell by setting the three `SUPER_ADMIN_*` variables and running `./create-super-admin` from `/app`.

If the Render service already exists, add or update `DATABASE_URL` in the service's **Environment** settings because Blueprint sync does not prompt again for a newly added secret.

The service listens on Render's `PORT` and serves both the Svelte frontend and `/api` from the same URL. Render's free web service plan may have availability or sleeping limits depending on your account.

Product uploads are stored on the service filesystem and can be lost during redeploys or restarts. Use a persistent Render Disk or external object storage before relying on uploaded product images in production.

## Features

- **Sales** — barcode scanner, hold/resume, discounts, tax, multiple payment methods (F2 focus search, F4 checkout, F5 hold)
- **Products** — categories, barcode, SKU, stock tracking, reorder alerts
- **Inventory** — stock adjustments with audit trail
- **Customers & Suppliers** — full CRUD with search
- **Purchases** — receive stock from suppliers
- **Reports** — daily/monthly sales, top products, inventory value
- **Users** — shop-level role-based access (admin / manager / cashier)
- **Platform administration** — monitor shop activity, suspend or restore shop and individual user access, and review the status audit history. Suspended shops and their data are retained.
- **Settings** — category management

## Project Structure

```
pos/
├── backend/
│   ├── cmd/
│   │   ├── main.go        # entry point
│   │   ├── seed/main.go   # create a development shop admin
│   │   └── create-super-admin/main.go # provision a platform admin
│   └── internal/
│       ├── database/      # connection + schema migrations
│       ├── models/        # domain types + input structs
│       ├── repositories/  # SQL queries
│       ├── services/      # business logic
│       ├── handlers/      # HTTP handlers
│       ├── middleware/     # JWT auth
│       ├── routes/        # route registration
│       └── utils/         # response helpers
└── src/
    ├── lib/
    │   ├── components/    # Sidebar, Modal, Pagination, Notification
    │   ├── services/      # API client per domain
    │   ├── stores/        # auth, cart, notification (Svelte 5 runes)
    │   └── types/         # TypeScript interfaces
    └── routes/
        ├── login/
        └── (app)/         # protected layout with sidebar
            ├── dashboard/
            ├── sales/
            ├── products/
            ├── inventory/
            ├── customers/
            ├── suppliers/
            ├── purchases/
            ├── reports/
            ├── users/
            └── settings/
```
