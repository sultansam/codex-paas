import type { Metadata } from "next";
import "./styles.css";

export const metadata: Metadata = {
  title: "PaaS Indonesia",
  description: "Developer cloud platform for Indonesian teams"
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
