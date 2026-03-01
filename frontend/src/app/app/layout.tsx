"use client";

import { useEffect, useState, createContext, useContext } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import * as api from "@/lib/api";

interface User {
  id: number;
  username: string;
}

const UserCtx = createContext<User | null>(null);
export function useUser() {
  return useContext(UserCtx);
}

export default function AppLayout({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    api
      .getMe()
      .then(setUser)
      .catch(() => router.replace("/login"))
      .finally(() => setReady(true));
  }, [router]);

  async function handleLogout() {
    await api.logout().catch(() => {});
    router.replace("/login");
  }

  if (!ready) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <p className="text-gray-400">加载中…</p>
      </div>
    );
  }

  return (
    <UserCtx.Provider value={user}>
      <div className="min-h-screen flex flex-col">
        <header className="bg-white border-b sticky top-0 z-30">
          <div className="max-w-5xl mx-auto flex items-center justify-between px-4 h-14">
            <Link href="/app" className="font-bold text-lg text-indigo-600">
              WordCheck
            </Link>
            <div className="flex items-center gap-4 text-sm">
              {user && (
                <span className="text-gray-500">{user.username}</span>
              )}
              <button
                onClick={handleLogout}
                className="text-gray-500 hover:text-red-600 transition"
              >
                退出
              </button>
            </div>
          </div>
        </header>
        <main className="flex-1 max-w-5xl mx-auto w-full px-4 py-6">
          {children}
        </main>
      </div>
    </UserCtx.Provider>
  );
}
