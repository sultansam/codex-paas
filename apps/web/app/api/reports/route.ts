import { NextResponse } from "next/server";
import { ensurePempekReportsTable, getPool } from "../../../lib/db";

export const dynamic = "force-dynamic";

type SavedReportPayload = {
  id?: string;
  sellerName: string;
  saleDate: string;
  createdAt?: string;
  rows: unknown[];
  expenses: unknown[];
  summary: Record<string, unknown>;
};

function mapReport(row: {
  id: string;
  seller_name: string;
  sale_date: string | Date;
  rows: unknown[];
  expenses: unknown[];
  summary: Record<string, unknown>;
  created_at: string | Date;
}) {
  const saleDate = row.sale_date instanceof Date ? row.sale_date.toISOString().slice(0, 10) : String(row.sale_date).slice(0, 10);
  const createdAt = row.created_at instanceof Date ? row.created_at.toISOString() : String(row.created_at);

  return {
    id: row.id,
    sellerName: row.seller_name,
    saleDate,
    createdAt,
    rows: row.rows,
    expenses: row.expenses,
    summary: row.summary
  };
}

function validateReport(payload: Partial<SavedReportPayload>) {
  if (!payload.sellerName?.trim()) return "Nama penjual wajib diisi.";
  if (!payload.saleDate) return "Tanggal jualan wajib diisi.";
  if (!Array.isArray(payload.rows)) return "Data stok tidak valid.";
  if (!Array.isArray(payload.expenses)) return "Data pengeluaran tidak valid.";
  if (!payload.summary || typeof payload.summary !== "object") return "Ringkasan laporan tidak valid.";
  return null;
}

export async function GET() {
  try {
    await ensurePempekReportsTable();
    const result = await getPool().query(`
      select id, seller_name, sale_date, rows, expenses, summary, created_at
      from pempek_reports
      order by sale_date desc, created_at desc
    `);

    return NextResponse.json({ reports: result.rows.map(mapReport) });
  } catch (error) {
    console.error("Failed to load pempek reports", error);
    return NextResponse.json({ error: "Gagal memuat laporan dari database." }, { status: 500 });
  }
}

export async function POST(request: Request) {
  try {
    const payload = (await request.json()) as Partial<SavedReportPayload>;
    const validationError = validateReport(payload);
    if (validationError) {
      return NextResponse.json({ error: validationError }, { status: 400 });
    }

    await ensurePempekReportsTable();
    const result = await getPool().query(
      `
        insert into pempek_reports (seller_name, sale_date, rows, expenses, summary)
        values ($1, $2, $3::jsonb, $4::jsonb, $5::jsonb)
        returning id, seller_name, sale_date, rows, expenses, summary, created_at
      `,
      [
        payload.sellerName?.trim(),
        payload.saleDate,
        JSON.stringify(payload.rows),
        JSON.stringify(payload.expenses ?? []),
        JSON.stringify(payload.summary)
      ]
    );

    return NextResponse.json({ report: mapReport(result.rows[0]) }, { status: 201 });
  } catch (error) {
    console.error("Failed to save pempek report", error);
    return NextResponse.json({ error: "Gagal menyimpan laporan ke database." }, { status: 500 });
  }
}

export async function DELETE(request: Request) {
  try {
    const url = new URL(request.url);
    const id = url.searchParams.get("id");
    const all = url.searchParams.get("all") === "true";

    await ensurePempekReportsTable();

    if (all) {
      await getPool().query("delete from pempek_reports");
      return NextResponse.json({ ok: true });
    }

    if (!id) {
      return NextResponse.json({ error: "ID laporan wajib diisi." }, { status: 400 });
    }

    await getPool().query("delete from pempek_reports where id = $1", [id]);
    return NextResponse.json({ ok: true });
  } catch (error) {
    console.error("Failed to delete pempek report", error);
    return NextResponse.json({ error: "Gagal menghapus laporan dari database." }, { status: 500 });
  }
}
