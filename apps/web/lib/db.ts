import { Pool } from "pg";

type GlobalWithPool = typeof globalThis & {
  pempekPostgresPool?: Pool;
};

function getConnectionString() {
  const databaseUrl = process.env.DATABASE_URL;
  if (!databaseUrl) {
    throw new Error("DATABASE_URL is not configured");
  }
  return databaseUrl;
}

export function getPool() {
  const globalForPool = globalThis as GlobalWithPool;

  if (!globalForPool.pempekPostgresPool) {
    globalForPool.pempekPostgresPool = new Pool({
      connectionString: getConnectionString(),
      max: Number(process.env.DATABASE_POOL_MAX ?? 5),
      ssl: process.env.DATABASE_SSL === "true" ? { rejectUnauthorized: false } : undefined
    });
  }

  return globalForPool.pempekPostgresPool;
}

export async function ensurePempekReportsTable() {
  await getPool().query(`
    create extension if not exists pgcrypto;

    create table if not exists pempek_reports (
      id uuid primary key default gen_random_uuid(),
      seller_name text not null,
      sale_date date not null,
      rows jsonb not null,
      expenses jsonb not null default '[]'::jsonb,
      summary jsonb not null,
      created_at timestamptz not null default now(),
      updated_at timestamptz not null default now()
    );

    create index if not exists pempek_reports_sale_date_idx
      on pempek_reports (sale_date desc);

    create index if not exists pempek_reports_seller_sale_date_idx
      on pempek_reports (seller_name, sale_date desc);
  `);
}
