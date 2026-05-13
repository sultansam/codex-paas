import { NextResponse } from "next/server";
import { ensurePempekReportsTable, getPool } from "../../../lib/db";

export const dynamic = "force-dynamic";

export async function GET() {
  try {
    await ensurePempekReportsTable();
    await getPool().query("select 1");
    return NextResponse.json({ ok: true });
  } catch (error) {
    console.error("Health check failed", error);
    return NextResponse.json({ ok: false }, { status: 500 });
  }
}
