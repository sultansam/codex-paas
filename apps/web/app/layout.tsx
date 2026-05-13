import type { Metadata } from "next";
import "./styles.css";

export const metadata: Metadata = {
  title: "Kalkulator Setoran Pempek",
  description: "Hitung penjualan, insentif, uang makan, QRIS, dan setoran pempek keliling"
};

export default function RootLayout({
  children
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="id">
      <body>{children}</body>
    </html>
  );
}
