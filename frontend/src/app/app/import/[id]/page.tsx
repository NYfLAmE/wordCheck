"use client";

import { useEffect, useRef, useState } from "react";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import * as api from "@/lib/api";

interface Row {
  id: number;
  unit: string;
  en: string;
  zh: string;
  confidence?: number;
}

export default function ImportReviewPage() {
  const { id } = useParams<{ id: string }>();
  const searchParams = useSearchParams();
  const router = useRouter();
  const importId = Number(id);
  const vocabSetId = searchParams.get("vocab_set_id");

  const [rows, setRows] = useState<Row[]>([]);
  const [loading, setLoading] = useState(true);
  const [status, setStatus] = useState<string>("");
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState("");
  const [batchUnit, setBatchUnit] = useState("");
  const pollTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    let stopped = false;
    let didStartPolling = false;

    const stopPolling = () => {
      if (pollTimerRef.current) {
        clearInterval(pollTimerRef.current);
        pollTimerRef.current = null;
      }
    };

    async function fetchAndApply() {
      try {
        const r = await api.listImportCandidates(importId);
        if (stopped) return;
        const st = r.status || "";
        setStatus(st);
        setRows(
          (r.items ?? []).map((c) => ({
            id: c.id,
            unit: c.unit,
            en: c.en,
            zh: c.zh,
            confidence: c.confidence,
          }))
        );
        return st;
      } catch {
        return null;
      } finally {
        if (!stopped) setLoading(false);
      }
    }

    (async () => {
      const st = await fetchAndApply();
      if (stopped) return;
      if (st !== "processing") {
        stopPolling();
        return;
      }
      // Only start polling when backend explicitly says we're processing.
      didStartPolling = true;
      pollTimerRef.current = setInterval(async () => {
        const st2 = await fetchAndApply();
        if (stopped) return;
        if (st2 && st2 !== "processing") {
          stopPolling();
        }
      }, 2000);
    })();

    return () => {
      stopped = true;
      if (didStartPolling) stopPolling();
    };
  }, [importId]);

  function updateRow(idx: number, field: keyof Row, value: string) {
    setRows((prev) => prev.map((r, i) => (i === idx ? { ...r, [field]: value } : r)));
  }

  function deleteRow(idx: number) {
    setRows((prev) => prev.filter((_, i) => i !== idx));
  }

  function applyBatchUnit() {
    if (!batchUnit.trim()) return;
    setRows((prev) => prev.map((r) => ({ ...r, unit: batchUnit.trim() })));
  }

  async function handleConfirm() {
    const validItems = rows.filter(
      (r) => r.unit.trim() && r.en.trim() && r.zh.trim()
    );
    if (validItems.length === 0) {
      setError("没有有效的词条可导入");
      return;
    }
    setConfirming(true);
    setError("");
    try {
      const res = await api.confirmImport(
        importId,
        validItems.map((r) => ({ unit: r.unit, en: r.en, zh: r.zh }))
      );
      alert(`成功导入 ${res.inserted} 个词条！`);
      if (vocabSetId) {
        router.push(`/app/vocab-sets/${vocabSetId}`);
      } else {
        router.push("/app");
      }
    } catch (err) {
      setError(
        err instanceof api.ApiError ? api.errorMessage(err.code) : "确认失败"
      );
    } finally {
      setConfirming(false);
    }
  }

  if (loading) {
    return <p className="text-gray-400 text-center py-12">加载中…</p>;
  }

  return (
    <div>
      <Link
        href={vocabSetId ? `/app/vocab-sets/${vocabSetId}` : "/app"}
        className="text-sm text-indigo-600 hover:underline mb-4 inline-block"
      >
        ← 返回
      </Link>

      <h1 className="text-xl font-bold mb-1">审核候选词条</h1>
      <p className="text-sm text-gray-500 mb-4">
        共 {rows.length} 条候选词条，请审核编辑后确认导入
        {status === "processing" && (
          <span className="ml-2 text-indigo-600">（解析中…）</span>
        )}
        {status === "failed" && (
          <span className="ml-2 text-red-600">（解析失败）</span>
        )}
      </p>

      {/* Batch unit */}
      <div className="flex items-end gap-2 mb-4">
        <div>
          <label className="block text-xs text-gray-500 mb-1">
            批量设置单元
          </label>
          <input
            value={batchUnit}
            onChange={(e) => setBatchUnit(e.target.value)}
            className="border rounded-lg px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500 w-40"
            placeholder="例如 Unit1"
          />
        </div>
        <button
          onClick={applyBatchUnit}
          className="text-sm bg-gray-100 hover:bg-gray-200 rounded-lg px-3 py-1.5 transition"
        >
          应用
        </button>
      </div>

      {error && (
        <p className="text-sm text-red-600 bg-red-50 rounded p-3 mb-4">
          {error}
        </p>
      )}

      {rows.length === 0 ? (
        <p className="text-gray-400 text-center py-12">
          {status === "processing" ? "解析中，请稍候…" : "没有解析到候选词条"}
        </p>
      ) : (
        <>
          <div className="bg-white shadow-sm rounded-xl overflow-x-auto mb-4">
            <table className="w-full text-sm">
              <thead>
                <tr className="bg-gray-50 text-left">
                  <th className="px-3 py-2.5 font-medium w-8">#</th>
                  <th className="px-3 py-2.5 font-medium w-28">单元</th>
                  <th className="px-3 py-2.5 font-medium">英文</th>
                  <th className="px-3 py-2.5 font-medium">中文释义</th>
                  <th className="px-3 py-2.5 font-medium w-16 text-center">
                    操作
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r, i) => (
                  <tr key={r.id} className="border-t">
                    <td className="px-3 py-2 text-gray-400 whitespace-nowrap">
                      {i + 1}
                      {typeof r.confidence === "number" && (
                        <span
                          className={`ml-2 text-[11px] ${
                            r.confidence < 0.85 ? "text-red-500" : "text-gray-400"
                          }`}
                          title="解析置信度（越低越可能需要人工修正/OCR/AI）"
                        >
                          {(r.confidence * 100).toFixed(0)}%
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-2">
                      <input
                        value={r.unit}
                        onChange={(e) => updateRow(i, "unit", e.target.value)}
                        className="w-full border rounded px-2 py-1 text-sm focus:outline-none focus:ring-1 focus:ring-indigo-400"
                      />
                    </td>
                    <td className="px-3 py-2">
                      <input
                        value={r.en}
                        onChange={(e) => updateRow(i, "en", e.target.value)}
                        className="w-full border rounded px-2 py-1 text-sm focus:outline-none focus:ring-1 focus:ring-indigo-400"
                      />
                    </td>
                    <td className="px-3 py-2">
                      <input
                        value={r.zh}
                        onChange={(e) => updateRow(i, "zh", e.target.value)}
                        className="w-full border rounded px-2 py-1 text-sm focus:outline-none focus:ring-1 focus:ring-indigo-400"
                      />
                    </td>
                    <td className="px-3 py-2 text-center">
                      <button
                        onClick={() => deleteRow(i)}
                        className="text-red-400 hover:text-red-600 text-xs transition"
                      >
                        删除
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className="flex gap-3">
            <button
              onClick={handleConfirm}
              disabled={confirming}
              className="bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white text-sm font-medium rounded-lg px-6 py-2 transition"
            >
              {confirming ? "导入中…" : `确认导入 (${rows.length} 条)`}
            </button>
          </div>
        </>
      )}
    </div>
  );
}
