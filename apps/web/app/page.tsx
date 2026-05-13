"use client";

import { useEffect, useMemo, useState } from "react";
import {
  BarChart3,
  Bike,
  CalendarDays,
  Calculator,
  CircleDollarSign,
  ClipboardList,
  CreditCard,
  History,
  MinusCircle,
  Plus,
  Printer,
  ReceiptText,
  RefreshCcw,
  Save,
  Search,
  Trash2,
  UserRound,
  WalletCards
} from "lucide-react";

type Product = {
  id: string;
  name: string;
  group: "Pempek kecil" | "Pempek besar";
  price: number;
  incentive: number;
};

type StockInput = {
  taken: string;
  returned: string;
};

type Expense = {
  id: string;
  note: string;
  amount: string;
};

type ProductReport = Product & {
  taken: number;
  returned: number;
  sold: number;
  sales: number;
  sellerIncentive: number;
};

type SavedExpense = {
  note: string;
  amount: number;
};

type ReportSummary = {
  totalSold: number;
  totalSales: number;
  totalIncentive: number;
  meal: number;
  qrisAmount: number;
  expenseTotal: number;
  grossCash: number;
  sellerTakeHome: number;
  totalCashDeductions: number;
  cashToCollect: number;
};

type SavedReport = {
  id: string;
  sellerName: string;
  saleDate: string;
  createdAt: string;
  rows: ProductReport[];
  expenses: SavedExpense[];
  summary: ReportSummary;
};

type ActiveView = "calculator" | "history" | "recap";
type RecapMode = "weekly" | "monthly";

const products: Product[] = [
  { id: "lenjer-kecil", name: "Lenjer kecil", group: "Pempek kecil", price: 2500, incentive: 250 },
  { id: "telor-kecil", name: "Telor kecil", group: "Pempek kecil", price: 2500, incentive: 250 },
  { id: "adaan", name: "Adaan", group: "Pempek kecil", price: 2500, incentive: 250 },
  { id: "kulit", name: "Kulit", group: "Pempek kecil", price: 2500, incentive: 250 },
  { id: "tahu", name: "Tahu", group: "Pempek kecil", price: 2500, incentive: 250 },
  { id: "keriting", name: "Keriting", group: "Pempek kecil", price: 2500, incentive: 250 },
  { id: "kapal-selam", name: "Kapal selam besar", group: "Pempek besar", price: 12500, incentive: 1000 },
  { id: "lenjer-besar", name: "Lenjer besar", group: "Pempek besar", price: 14000, incentive: 1000 }
];

const defaultStock = products.reduce<Record<string, StockInput>>((items, product) => {
  items[product.id] = { taken: "", returned: "" };
  return items;
}, {});

const defaultMealAllowance = "15000";
const reportsStorageKey = "pempek-setoran-reports-v1";

function toNumber(value: string) {
  const parsed = Number(value.replace(/[^\d]/g, ""));
  return Number.isFinite(parsed) ? parsed : 0;
}

function formatCurrency(value: number) {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0
  }).format(value);
}

function formatNumber(value: number) {
  return new Intl.NumberFormat("id-ID").format(value);
}

function parseStoredReports(value: string | null): SavedReport[] {
  if (!value) return [];

  try {
    const parsed = JSON.parse(value);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function addDays(date: Date, days: number) {
  const next = new Date(date);
  next.setDate(next.getDate() + days);
  return next;
}

function toDateKey(date: Date) {
  return date.toISOString().slice(0, 10);
}

function getWeekRange(anchorDate: string) {
  const date = new Date(`${anchorDate}T00:00:00`);
  const day = date.getDay() || 7;
  const start = addDays(date, 1 - day);
  const end = addDays(start, 6);

  return {
    start: toDateKey(start),
    end: toDateKey(end),
    label: `${toDateKey(start)} sampai ${toDateKey(end)}`
  };
}

function getMonthRange(anchorDate: string) {
  const date = new Date(`${anchorDate}T00:00:00`);
  const start = new Date(date.getFullYear(), date.getMonth(), 1);
  const end = new Date(date.getFullYear(), date.getMonth() + 1, 0);

  return {
    start: toDateKey(start),
    end: toDateKey(end),
    label: start.toLocaleDateString("id-ID", { month: "long", year: "numeric" })
  };
}

export default function PempekCalculatorPage() {
  const [sellerName, setSellerName] = useState("");
  const [saleDate, setSaleDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [stock, setStock] = useState(defaultStock);
  const [qris, setQris] = useState("");
  const [mealAllowance, setMealAllowance] = useState(defaultMealAllowance);
  const [expenses, setExpenses] = useState<Expense[]>([{ id: "expense-1", note: "", amount: "" }]);
  const [reports, setReports] = useState<SavedReport[]>([]);
  const [activeView, setActiveView] = useState<ActiveView>("calculator");
  const [historyQuery, setHistoryQuery] = useState("");
  const [recapMode, setRecapMode] = useState<RecapMode>("weekly");
  const [recapDate, setRecapDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [recapSeller, setRecapSeller] = useState("all");
  const [saveStatus, setSaveStatus] = useState("");

  useEffect(() => {
    let cancelled = false;

    async function loadReports() {
      const localReports = parseStoredReports(window.localStorage.getItem(reportsStorageKey));
      setReports(localReports);

      try {
        const response = await fetch("/api/reports", { cache: "no-store" });
        if (!response.ok) throw new Error("Failed to load reports");

        const data = (await response.json()) as { reports: SavedReport[] };
        if (!cancelled) {
          setReports(data.reports);
        }
      } catch {
        if (!cancelled) {
          setSaveStatus("Database belum terhubung, sementara memakai data browser ini.");
        }
      }
    }

    loadReports();

    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    window.localStorage.setItem(reportsStorageKey, JSON.stringify(reports));
  }, [reports]);

  const rows = useMemo(() => {
    return products.map((product) => {
      const taken = toNumber(stock[product.id]?.taken ?? "");
      const returned = toNumber(stock[product.id]?.returned ?? "");
      const sold = Math.max(taken - returned, 0);
      return {
        ...product,
        taken,
        returned,
        sold,
        sales: sold * product.price,
        sellerIncentive: sold * product.incentive
      };
    });
  }, [stock]);

  const summary = useMemo(() => {
    const totalSold = rows.reduce((sum, row) => sum + row.sold, 0);
    const totalSales = rows.reduce((sum, row) => sum + row.sales, 0);
    const totalIncentive = rows.reduce((sum, row) => sum + row.sellerIncentive, 0);
    const meal = toNumber(mealAllowance);
    const qrisAmount = toNumber(qris);
    const expenseTotal = expenses.reduce((sum, expense) => sum + toNumber(expense.amount), 0);
    const grossCash = totalSales - qrisAmount;
    const sellerTakeHome = totalIncentive + meal;
    const totalCashDeductions = sellerTakeHome + expenseTotal;
    const cashToCollect = grossCash - totalCashDeductions;

    return {
      totalSold,
      totalSales,
      totalIncentive,
      meal,
      qrisAmount,
      expenseTotal,
      grossCash,
      sellerTakeHome,
      totalCashDeductions,
      cashToCollect
    };
  }, [expenses, mealAllowance, qris, rows]);

  const sortedReports = useMemo(() => {
    return [...reports].sort((first, second) => {
      if (first.saleDate === second.saleDate) return second.createdAt.localeCompare(first.createdAt);
      return second.saleDate.localeCompare(first.saleDate);
    });
  }, [reports]);

  const sellerOptions = useMemo(() => {
    const names = new Set(reports.map((report) => report.sellerName).filter(Boolean));
    return Array.from(names).sort((first, second) => first.localeCompare(second));
  }, [reports]);

  const filteredReports = useMemo(() => {
    const query = historyQuery.trim().toLowerCase();
    if (!query) return sortedReports;

    return sortedReports.filter((report) => {
      return (
        report.sellerName.toLowerCase().includes(query) ||
        report.saleDate.includes(query) ||
        report.summary.cashToCollect.toString().includes(query)
      );
    });
  }, [historyQuery, sortedReports]);

  const recapRange = useMemo(() => {
    return recapMode === "weekly" ? getWeekRange(recapDate) : getMonthRange(recapDate);
  }, [recapDate, recapMode]);

  const recapReports = useMemo(() => {
    return sortedReports.filter((report) => {
      const inRange = report.saleDate >= recapRange.start && report.saleDate <= recapRange.end;
      const sellerMatch = recapSeller === "all" || report.sellerName === recapSeller;
      return inRange && sellerMatch;
    });
  }, [recapRange.end, recapRange.start, recapSeller, sortedReports]);

  const recap = useMemo(() => {
    const totals = recapReports.reduce(
      (current, report) => ({
        totalReports: current.totalReports + 1,
        totalSold: current.totalSold + report.summary.totalSold,
        totalSales: current.totalSales + report.summary.totalSales,
        qrisAmount: current.qrisAmount + report.summary.qrisAmount,
        grossCash: current.grossCash + report.summary.grossCash,
        totalIncentive: current.totalIncentive + report.summary.totalIncentive,
        meal: current.meal + report.summary.meal,
        expenseTotal: current.expenseTotal + report.summary.expenseTotal,
        sellerTakeHome: current.sellerTakeHome + report.summary.sellerTakeHome,
        cashToCollect: current.cashToCollect + report.summary.cashToCollect
      }),
      {
        totalReports: 0,
        totalSold: 0,
        totalSales: 0,
        qrisAmount: 0,
        grossCash: 0,
        totalIncentive: 0,
        meal: 0,
        expenseTotal: 0,
        sellerTakeHome: 0,
        cashToCollect: 0
      }
    );

    const sellerMap = new Map<string, typeof totals>();
    recapReports.forEach((report) => {
      const current = sellerMap.get(report.sellerName) ?? {
        totalReports: 0,
        totalSold: 0,
        totalSales: 0,
        qrisAmount: 0,
        grossCash: 0,
        totalIncentive: 0,
        meal: 0,
        expenseTotal: 0,
        sellerTakeHome: 0,
        cashToCollect: 0
      };

      sellerMap.set(report.sellerName, {
        totalReports: current.totalReports + 1,
        totalSold: current.totalSold + report.summary.totalSold,
        totalSales: current.totalSales + report.summary.totalSales,
        qrisAmount: current.qrisAmount + report.summary.qrisAmount,
        grossCash: current.grossCash + report.summary.grossCash,
        totalIncentive: current.totalIncentive + report.summary.totalIncentive,
        meal: current.meal + report.summary.meal,
        expenseTotal: current.expenseTotal + report.summary.expenseTotal,
        sellerTakeHome: current.sellerTakeHome + report.summary.sellerTakeHome,
        cashToCollect: current.cashToCollect + report.summary.cashToCollect
      });
    });

    return {
      totals,
      sellers: Array.from(sellerMap.entries()).sort((first, second) => second[1].totalSales - first[1].totalSales)
    };
  }, [recapReports]);

  function updateStock(productId: string, field: keyof StockInput, value: string) {
    setStock((current) => ({
      ...current,
      [productId]: {
        ...current[productId],
        [field]: value
      }
    }));
  }

  function updateExpense(id: string, field: keyof Omit<Expense, "id">, value: string) {
    setExpenses((current) =>
      current.map((expense) => (expense.id === id ? { ...expense, [field]: value } : expense))
    );
  }

  function addExpense() {
    setExpenses((current) => [...current, { id: `expense-${Date.now()}`, note: "", amount: "" }]);
  }

  function removeExpense(id: string) {
    setExpenses((current) =>
      current.length === 1
        ? [{ id: "expense-1", note: "", amount: "" }]
        : current.filter((expense) => expense.id !== id)
    );
  }

  function resetForm() {
    setSellerName("");
    setSaleDate(new Date().toISOString().slice(0, 10));
    setStock(defaultStock);
    setQris("");
    setMealAllowance(defaultMealAllowance);
    setExpenses([{ id: "expense-1", note: "", amount: "" }]);
    setSaveStatus("");
  }

  async function saveReport() {
    const cleanSellerName = sellerName.trim();

    if (!cleanSellerName) {
      setSaveStatus("Isi nama penjual dulu sebelum menyimpan.");
      return;
    }

    if (summary.totalSold <= 0) {
      setSaveStatus("Isi stok yang laku dulu sebelum menyimpan.");
      return;
    }

    const savedReport: SavedReport = {
      id: `report-${Date.now()}`,
      sellerName: cleanSellerName,
      saleDate,
      createdAt: new Date().toISOString(),
      rows,
      expenses: expenses
        .map((expense) => ({ note: expense.note.trim(), amount: toNumber(expense.amount) }))
        .filter((expense) => expense.note || expense.amount > 0),
      summary
    };

    try {
      const response = await fetch("/api/reports", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(savedReport)
      });
      const data = (await response.json()) as { report?: SavedReport; error?: string };

      if (!response.ok || !data.report) {
        throw new Error(data.error ?? "Gagal menyimpan laporan.");
      }

      setReports((current) => [data.report as SavedReport, ...current]);
      setSaveStatus(`Laporan ${cleanSellerName} tanggal ${saleDate} tersimpan ke database.`);
      setActiveView("history");
    } catch {
      setReports((current) => [savedReport, ...current]);
      setSaveStatus(`Database gagal dihubungi. Laporan ${cleanSellerName} tersimpan sementara di browser.`);
      setActiveView("history");
    }
  }

  function loadReport(report: SavedReport) {
    setSellerName(report.sellerName);
    setSaleDate(report.saleDate);
    setQris(String(report.summary.qrisAmount || ""));
    setMealAllowance(String(report.summary.meal || defaultMealAllowance));
    setStock(
      products.reduce<Record<string, StockInput>>((items, product) => {
        const row = report.rows.find((item) => item.id === product.id);
        items[product.id] = {
          taken: row?.taken ? String(row.taken) : "",
          returned: row?.returned ? String(row.returned) : ""
        };
        return items;
      }, {})
    );
    setExpenses(
      report.expenses.length > 0
        ? report.expenses.map((expense, index) => ({
            id: `expense-${report.id}-${index}`,
            note: expense.note,
            amount: expense.amount ? String(expense.amount) : ""
          }))
        : [{ id: "expense-1", note: "", amount: "" }]
    );
    setSaveStatus(`Laporan ${report.sellerName} dimuat ke kalkulator.`);
    setActiveView("calculator");
  }

  async function deleteReport(reportId: string) {
    const currentReports = reports;
    setReports((current) => current.filter((report) => report.id !== reportId));

    try {
      const response = await fetch(`/api/reports?id=${encodeURIComponent(reportId)}`, { method: "DELETE" });
      if (!response.ok) throw new Error("Failed to delete report");
      setSaveStatus("Laporan berhasil dihapus.");
    } catch {
      setReports(currentReports);
      setSaveStatus("Gagal menghapus dari database. Data dikembalikan.");
    }
  }

  async function clearAllReports() {
    const confirmed = window.confirm("Hapus semua riwayat laporan yang tersimpan di browser ini?");
    if (!confirmed) return;

    const currentReports = reports;
    setReports([]);

    try {
      const response = await fetch("/api/reports?all=true", { method: "DELETE" });
      if (!response.ok) throw new Error("Failed to delete all reports");
      setSaveStatus("Semua laporan berhasil dihapus.");
    } catch {
      setReports(currentReports);
      setSaveStatus("Gagal menghapus semua laporan dari database. Data dikembalikan.");
    }
  }

  return (
    <main className="appShell">
      <section className="topBar" aria-label="Ringkasan aplikasi">
        <div className="brand">
          <span className="brandIcon">
            <Bike size={24} />
          </span>
          <div>
            <h1>Kalkulator Setoran Pempek Keliling</h1>
            <p>Hitung penjualan, insentif, uang makan, QRIS, dan uang cash yang perlu disetor.</p>
          </div>
        </div>
        <div className="topActions">
          <button className="primaryButton" type="button" onClick={saveReport}>
            <Save size={18} />
            Simpan laporan
          </button>
          <button className="iconButton" type="button" onClick={() => window.print()} aria-label="Cetak laporan">
            <Printer size={18} />
          </button>
          <button className="iconButton" type="button" onClick={resetForm} aria-label="Reset hitungan">
            <RefreshCcw size={18} />
          </button>
        </div>
      </section>

      <nav className="viewTabs" aria-label="Menu laporan">
        <button className={activeView === "calculator" ? "active" : ""} type="button" onClick={() => setActiveView("calculator")}>
          <Calculator size={17} />
          Kalkulator
        </button>
        <button className={activeView === "history" ? "active" : ""} type="button" onClick={() => setActiveView("history")}>
          <History size={17} />
          Riwayat
        </button>
        <button className={activeView === "recap" ? "active" : ""} type="button" onClick={() => setActiveView("recap")}>
          <BarChart3 size={17} />
          Rekap
        </button>
      </nav>

      {saveStatus ? <p className="statusNote">{saveStatus}</p> : null}

      {activeView === "calculator" ? (
        <>
          <section className="summaryGrid" aria-label="Hasil utama">
            <article className="heroResult">
              <span>Yang diminta dari penjual</span>
              <strong className={summary.cashToCollect < 0 ? "negativeText" : ""}>
                {formatCurrency(summary.cashToCollect)}
              </strong>
              <p>
                Rumus: total penjualan - QRIS - insentif - uang makan - pengeluaran tengah jalan.
              </p>
            </article>
            <MetricCard icon={ReceiptText} label="Total penjualan" value={formatCurrency(summary.totalSales)} />
            <MetricCard icon={CreditCard} label="QRIS masuk" value={formatCurrency(summary.qrisAmount)} />
            <MetricCard icon={WalletCards} label="Cash sebelum potongan" value={formatCurrency(summary.grossCash)} />
            <MetricCard icon={CircleDollarSign} label="Diterima penjual" value={formatCurrency(summary.sellerTakeHome)} />
          </section>

          <section className="workGrid">
            <div className="leftStack">
              <section className="panel">
            <div className="panelHeader">
              <div>
                <h2>Data Harian</h2>
                <p>Isi nama, tanggal, dan nominal QRIS yang masuk.</p>
              </div>
              <Calculator size={20} />
            </div>
            <div className="formGrid">
              <label>
                Nama penjual
                <input value={sellerName} onChange={(event) => setSellerName(event.target.value)} placeholder="Contoh: Andi" />
              </label>
              <label>
                Tanggal jualan
                <input type="date" value={saleDate} onChange={(event) => setSaleDate(event.target.value)} />
              </label>
              <label>
                Uang QRIS
                <input
                  inputMode="numeric"
                  value={qris}
                  onChange={(event) => setQris(event.target.value)}
                  placeholder="0"
                />
              </label>
              <label>
                Uang makan
                <input
                  inputMode="numeric"
                  value={mealAllowance}
                  onChange={(event) => setMealAllowance(event.target.value)}
                  placeholder="15000"
                />
              </label>
            </div>
          </section>

          <section className="panel">
            <div className="panelHeader">
              <div>
                <h2>Pengeluaran Opsional</h2>
                <p>Untuk belanja timun, plastik, bensin, atau kebutuhan kecil saat jualan.</p>
              </div>
              <button className="smallButton" type="button" onClick={addExpense}>
                <Plus size={16} />
                Tambah
              </button>
            </div>
            <div className="expenseList">
              {expenses.map((expense) => (
                <div className="expenseRow" key={expense.id}>
                  <input
                    value={expense.note}
                    onChange={(event) => updateExpense(expense.id, "note", event.target.value)}
                    placeholder="Contoh: beli timun"
                  />
                  <input
                    inputMode="numeric"
                    value={expense.amount}
                    onChange={(event) => updateExpense(expense.id, "amount", event.target.value)}
                    placeholder="0"
                  />
                  <button type="button" onClick={() => removeExpense(expense.id)} aria-label="Hapus pengeluaran">
                    <MinusCircle size={18} />
                  </button>
                </div>
              ))}
            </div>
          </section>
            </div>

            <section className="panel stockPanel">
          <div className="panelHeader">
            <div>
              <h2>Stok Pempek</h2>
              <p>Masukkan jumlah yang dibawa dan sisa yang dikembalikan.</p>
            </div>
            <ClipboardList size={20} />
          </div>
          <div className="stockTable" role="table" aria-label="Tabel stok pempek">
            <div className="stockHead" role="row">
              <span>Jenis</span>
              <span>Ambil</span>
              <span>Sisa</span>
              <span>Laku</span>
              <span>Penjualan</span>
              <span>Insentif</span>
            </div>
            {rows.map((row) => (
              <div className="stockRow" role="row" key={row.id}>
                <div>
                  <strong>{row.name}</strong>
                  <small>
                    {row.group} · jual {formatCurrency(row.price)} · komisi {formatCurrency(row.incentive)}/pcs
                  </small>
                </div>
                <label className="tableField">
                  <span>Ambil</span>
                  <input
                    inputMode="numeric"
                    value={stock[row.id].taken}
                    onChange={(event) => updateStock(row.id, "taken", event.target.value)}
                    aria-label={`Jumlah ambil ${row.name}`}
                  />
                </label>
                <label className="tableField">
                  <span>Sisa</span>
                  <input
                    inputMode="numeric"
                    value={stock[row.id].returned}
                    onChange={(event) => updateStock(row.id, "returned", event.target.value)}
                    aria-label={`Jumlah sisa ${row.name}`}
                  />
                </label>
                <span className="tableResult">
                  <small>Laku</small>
                  <strong className="soldPill">{formatNumber(row.sold)}</strong>
                </span>
                <span className="tableResult">
                  <small>Penjualan</small>
                  <strong>{formatCurrency(row.sales)}</strong>
                </span>
                <span className="tableResult">
                  <small>Insentif</small>
                  <strong>{formatCurrency(row.sellerIncentive)}</strong>
                </span>
              </div>
            ))}
          </div>
            </section>
          </section>

          <section className="detailGrid">
            <article className="panel">
          <div className="panelHeader">
            <div>
              <h2>Rincian Potongan Cash</h2>
              <p>Ini yang menjelaskan uang cash berkurang untuk apa saja.</p>
            </div>
          </div>
          <div className="breakdown">
            <BreakdownLine label="Total penjualan semua pempek" value={summary.totalSales} />
            <BreakdownLine label="Dikurangi uang QRIS" value={-summary.qrisAmount} />
            <BreakdownLine label="Cash perkiraan sebelum potongan" value={summary.grossCash} strong />
            <BreakdownLine label="Dikurangi insentif penjual" value={-summary.totalIncentive} />
            <BreakdownLine label="Dikurangi uang makan" value={-summary.meal} />
            <BreakdownLine label="Dikurangi pengeluaran tengah jalan" value={-summary.expenseTotal} />
            <BreakdownLine label="Cash yang harus disetor" value={summary.cashToCollect} final />
          </div>
            </article>

            <article className="panel">
          <div className="panelHeader">
            <div>
              <h2>Bagian Penjual</h2>
              <p>Nominal yang sudah boleh diambil dari uang cash hari itu.</p>
            </div>
          </div>
          <div className="sellerCard">
            <div>
              <span>Nama</span>
              <strong>{sellerName || "Belum diisi"}</strong>
            </div>
            <div>
              <span>Tanggal</span>
              <strong>{saleDate}</strong>
            </div>
            <div>
              <span>Total pcs laku</span>
              <strong>{formatNumber(summary.totalSold)} pcs</strong>
            </div>
            <div>
              <span>Insentif per pcs</span>
              <strong>{formatCurrency(summary.totalIncentive)}</strong>
            </div>
            <div>
              <span>Uang makan</span>
              <strong>{formatCurrency(summary.meal)}</strong>
            </div>
            <div className="sellerTotal">
              <span>Total diterima penjual</span>
              <strong>{formatCurrency(summary.sellerTakeHome)}</strong>
            </div>
          </div>
            </article>
          </section>
        </>
      ) : null}

      {activeView === "history" ? (
        <HistoryView
          reports={filteredReports}
          query={historyQuery}
          totalReports={reports.length}
          onQueryChange={setHistoryQuery}
          onLoadReport={loadReport}
          onDeleteReport={deleteReport}
          onClearAll={clearAllReports}
        />
      ) : null}

      {activeView === "recap" ? (
        <RecapView
          mode={recapMode}
          date={recapDate}
          seller={recapSeller}
          sellerOptions={sellerOptions}
          rangeLabel={recapRange.label}
          reports={recapReports}
          recap={recap}
          onModeChange={setRecapMode}
          onDateChange={setRecapDate}
          onSellerChange={setRecapSeller}
        />
      ) : null}
    </main>
  );
}

function MetricCard({
  icon: Icon,
  label,
  value
}: {
  icon: typeof Bike;
  label: string;
  value: string;
}) {
  return (
    <article className="metricCard">
      <Icon size={20} />
      <span>{label}</span>
      <strong>{value}</strong>
    </article>
  );
}

function HistoryView({
  reports,
  query,
  totalReports,
  onQueryChange,
  onLoadReport,
  onDeleteReport,
  onClearAll
}: {
  reports: SavedReport[];
  query: string;
  totalReports: number;
  onQueryChange: (value: string) => void;
  onLoadReport: (report: SavedReport) => void;
  onDeleteReport: (reportId: string) => void;
  onClearAll: () => void;
}) {
  return (
    <section className="panel historyPanel">
      <div className="panelHeader historyHeader">
        <div>
          <h2>Riwayat Laporan Harian</h2>
          <p>Daftar setoran yang sudah disimpan dari browser ini.</p>
        </div>
        <button className="dangerButton" type="button" onClick={onClearAll} disabled={totalReports === 0}>
          <Trash2 size={16} />
          Hapus semua
        </button>
      </div>

      <div className="searchBox">
        <Search size={18} />
        <input
          value={query}
          onChange={(event) => onQueryChange(event.target.value)}
          placeholder="Cari nama penjual, tanggal, atau nominal"
        />
      </div>

      <div className="reportList">
        {reports.length === 0 ? (
          <div className="emptyState">
            <History size={28} />
            <strong>Belum ada laporan</strong>
            <p>Simpan laporan dari tab Kalkulator, nanti semua setoran harian muncul di sini.</p>
          </div>
        ) : null}

        {reports.map((report) => (
          <article className="reportCard" key={report.id}>
            <div className="reportTitle">
              <div>
                <strong>{report.sellerName}</strong>
                <span>{report.saleDate}</span>
              </div>
              <strong>{formatCurrency(report.summary.cashToCollect)}</strong>
            </div>
            <div className="reportStats">
              <span>{formatNumber(report.summary.totalSold)} pcs laku</span>
              <span>Omzet {formatCurrency(report.summary.totalSales)}</span>
              <span>QRIS {formatCurrency(report.summary.qrisAmount)}</span>
              <span>Penjual {formatCurrency(report.summary.sellerTakeHome)}</span>
            </div>
            <div className="reportActions">
              <button className="smallButton" type="button" onClick={() => onLoadReport(report)}>
                <ReceiptText size={16} />
                Muat ke kalkulator
              </button>
              <button className="dangerIconButton" type="button" onClick={() => onDeleteReport(report.id)} aria-label="Hapus laporan">
                <Trash2 size={16} />
              </button>
            </div>
          </article>
        ))}
      </div>
    </section>
  );
}

function RecapView({
  mode,
  date,
  seller,
  sellerOptions,
  rangeLabel,
  reports,
  recap,
  onModeChange,
  onDateChange,
  onSellerChange
}: {
  mode: RecapMode;
  date: string;
  seller: string;
  sellerOptions: string[];
  rangeLabel: string;
  reports: SavedReport[];
  recap: {
    totals: {
      totalReports: number;
      totalSold: number;
      totalSales: number;
      qrisAmount: number;
      grossCash: number;
      totalIncentive: number;
      meal: number;
      expenseTotal: number;
      sellerTakeHome: number;
      cashToCollect: number;
    };
    sellers: Array<
      [
        string,
        {
          totalReports: number;
          totalSold: number;
          totalSales: number;
          qrisAmount: number;
          grossCash: number;
          totalIncentive: number;
          meal: number;
          expenseTotal: number;
          sellerTakeHome: number;
          cashToCollect: number;
        }
      ]
    >;
  };
  onModeChange: (value: RecapMode) => void;
  onDateChange: (value: string) => void;
  onSellerChange: (value: string) => void;
}) {
  return (
    <section className="recapStack">
      <section className="panel">
        <div className="panelHeader">
          <div>
            <h2>Rekap Mingguan / Bulanan</h2>
            <p>Pilih periode dan penjual untuk melihat total omzet, insentif, QRIS, dan setoran.</p>
          </div>
          <BarChart3 size={20} />
        </div>
        <div className="recapControls">
          <div className="segmentedControl">
            <button className={mode === "weekly" ? "active" : ""} type="button" onClick={() => onModeChange("weekly")}>
              Mingguan
            </button>
            <button className={mode === "monthly" ? "active" : ""} type="button" onClick={() => onModeChange("monthly")}>
              Bulanan
            </button>
          </div>
          <label>
            Tanggal patokan
            <input type="date" value={date} onChange={(event) => onDateChange(event.target.value)} />
          </label>
          <label>
            Penjual
            <select value={seller} onChange={(event) => onSellerChange(event.target.value)}>
              <option value="all">Semua penjual</option>
              {sellerOptions.map((sellerName) => (
                <option value={sellerName} key={sellerName}>
                  {sellerName}
                </option>
              ))}
            </select>
          </label>
        </div>
        <p className="periodNote">
          Periode: <strong>{rangeLabel}</strong> · {reports.length} laporan
        </p>
      </section>

      <section className="summaryGrid recapSummary" aria-label="Ringkasan rekap">
        <article className="heroResult">
          <span>Total setoran periode</span>
          <strong>{formatCurrency(recap.totals.cashToCollect)}</strong>
          <p>Total cash yang seharusnya diterima setelah semua potongan.</p>
        </article>
        <MetricCard icon={ReceiptText} label="Total omzet" value={formatCurrency(recap.totals.totalSales)} />
        <MetricCard icon={CreditCard} label="Total QRIS" value={formatCurrency(recap.totals.qrisAmount)} />
        <MetricCard icon={UserRound} label="Total untuk penjual" value={formatCurrency(recap.totals.sellerTakeHome)} />
        <MetricCard icon={CalendarDays} label="Hari laporan" value={`${formatNumber(recap.totals.totalReports)} laporan`} />
      </section>

      <section className="detailGrid">
        <article className="panel">
          <div className="panelHeader">
            <div>
              <h2>Rincian Rekap</h2>
              <p>Total seluruh laporan dalam periode yang dipilih.</p>
            </div>
          </div>
          <div className="breakdown">
            <BreakdownTextLine label="Total pcs laku" value={`${formatNumber(recap.totals.totalSold)} pcs`} />
            <BreakdownLine label="Total omzet" value={recap.totals.totalSales} />
            <BreakdownLine label="Total QRIS" value={-recap.totals.qrisAmount} />
            <BreakdownLine label="Cash sebelum potongan" value={recap.totals.grossCash} strong />
            <BreakdownLine label="Total insentif" value={-recap.totals.totalIncentive} />
            <BreakdownLine label="Total uang makan" value={-recap.totals.meal} />
            <BreakdownLine label="Total pengeluaran" value={-recap.totals.expenseTotal} />
            <BreakdownLine label="Total setoran cash" value={recap.totals.cashToCollect} final />
          </div>
        </article>

        <article className="panel">
          <div className="panelHeader">
            <div>
              <h2>Per Penjual</h2>
              <p>Urut dari omzet terbesar di periode ini.</p>
            </div>
          </div>
          <div className="sellerRank">
            {recap.sellers.length === 0 ? (
              <div className="emptyState compact">
                <BarChart3 size={24} />
                <strong>Belum ada data</strong>
                <p>Simpan laporan yang masuk periode ini dulu.</p>
              </div>
            ) : null}
            {recap.sellers.map(([sellerName, totals]) => (
              <div className="sellerRankRow" key={sellerName}>
                <div>
                  <strong>{sellerName}</strong>
                  <span>
                    {formatNumber(totals.totalSold)} pcs · {totals.totalReports} laporan
                  </span>
                </div>
                <div>
                  <strong>{formatCurrency(totals.cashToCollect)}</strong>
                  <span>omzet {formatCurrency(totals.totalSales)}</span>
                </div>
              </div>
            ))}
          </div>
        </article>
      </section>
    </section>
  );
}

function BreakdownLine({
  label,
  value,
  strong = false,
  final = false
}: {
  label: string;
  value: number;
  strong?: boolean;
  final?: boolean;
}) {
  return (
    <div className={`breakdownLine ${strong ? "strong" : ""} ${final ? "final" : ""}`}>
      <span>{label}</span>
      <strong className={value < 0 ? "negativeText" : ""}>{formatCurrency(value)}</strong>
    </div>
  );
}

function BreakdownTextLine({
  label,
  value
}: {
  label: string;
  value: string;
}) {
  return (
    <div className="breakdownLine">
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}
