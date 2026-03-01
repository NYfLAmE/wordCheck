"use client";

import { useEffect, useState, FormEvent } from "react";
import Link from "next/link";
import * as api from "@/lib/api";

export default function DashboardPage() {
  const [sets, setSets] = useState<api.VocabSetBrief[]>([]);
  const [loading, setLoading] = useState(true);
  const [showCreate, setShowCreate] = useState(false);
  const [newName, setNewName] = useState("");
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    api
      .listVocabSets()
      .then((r) => setSets(r.items ?? []))
      .catch(() => {})
      .finally(() => setLoading(false));
  }, []);

  async function handleCreate(e: FormEvent) {
    e.preventDefault();
    if (!newName.trim()) return;
    setCreating(true);
    setError("");
    try {
      const created = await api.createVocabSet(newName.trim());
      setSets((prev) => [
        { id: created.id, name: created.name, created_at: new Date().toISOString() },
        ...prev,
      ]);
      setNewName("");
      setShowCreate(false);
    } catch (err) {
      setError(
        err instanceof api.ApiError ? api.errorMessage(err.code) : "创建失败"
      );
    } finally {
      setCreating(false);
    }
  }

  return (
    <div>
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-xl font-bold">我的词库集合</h1>
        <button
          onClick={() => setShowCreate(true)}
          className="bg-indigo-600 hover:bg-indigo-700 text-white text-sm font-medium rounded-lg px-4 py-2 transition"
        >
          + 新建
        </button>
      </div>

      {showCreate && (
        <form
          onSubmit={handleCreate}
          className="bg-white shadow rounded-xl p-4 mb-6 flex items-end gap-3"
        >
          <div className="flex-1">
            <label className="block text-sm font-medium mb-1">集合名称</label>
            <input
              type="text"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              required
              className="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
              placeholder="例如：六级词汇"
              autoFocus
            />
            {error && <p className="text-xs text-red-600 mt-1">{error}</p>}
          </div>
          <button
            type="submit"
            disabled={creating}
            className="bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white text-sm font-medium rounded-lg px-4 py-2 transition whitespace-nowrap"
          >
            {creating ? "创建中…" : "创建"}
          </button>
          <button
            type="button"
            onClick={() => {
              setShowCreate(false);
              setError("");
            }}
            className="text-gray-400 hover:text-gray-600 text-sm py-2 transition"
          >
            取消
          </button>
        </form>
      )}

      {loading ? (
        <p className="text-gray-400 text-center py-12">加载中…</p>
      ) : sets.length === 0 ? (
        <div className="text-center py-16 text-gray-400">
          <p className="text-4xl mb-3">📚</p>
          <p>还没有词库集合</p>
          <p className="text-sm mt-1">点击上方「新建」创建一个吧</p>
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {sets.map((s) => (
            <Link
              key={s.id}
              href={`/app/vocab-sets/${s.id}`}
              className="bg-white shadow-sm hover:shadow-md rounded-xl p-5 transition group"
            >
              <h3 className="font-semibold group-hover:text-indigo-600 transition">
                {s.name}
              </h3>
              <p className="text-xs text-gray-400 mt-2">
                创建于{" "}
                {new Date(s.created_at).toLocaleDateString("zh-CN")}
              </p>
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
