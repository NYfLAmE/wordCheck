import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "WordCheck - 英语单词抽查练习",
  description: "导入词库，随机抽查，高效复习英语单词",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="zh-CN">
      <body className="antialiased bg-gray-50 text-gray-900 min-h-screen">
        {children}
      </body>
    </html>
  );
}
