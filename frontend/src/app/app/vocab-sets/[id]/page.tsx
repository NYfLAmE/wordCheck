"use client";

import { useEffect, useState, useRef } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import * as api from "@/lib/api";

export default function VocabSetPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const fileRef = useRef<HTMLInputElement>(null);

  const [detail, setDetail] = useState<api.VocabSetDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState("");
  const [forceOCR, setForceOCR] = useState(false);
  const [autoOCR, setAutoOCR] = useState(false);
  const [aiRepair, setAiRepair] = useState(false);

  const vocabSetId = Number(id);

  useEffect(() => {
    api
      .getVocabSet(vocabSetId)
      .then(setDetail)
      .catch(() => {})
      .finally(() => setLoading(false));
  }, [vocabSetId]);

  async function handleUpload(file: File) {
    setUploading(true);
    setUploadError("");
    try {
      const res = await api.createImport(vocabSetId, file, {
        force_ocr: forceOCR,
        auto_ocr: forceOCR ? false : autoOCR,
        ai_repair: aiRepair,
      });
      router.push(`/app/import/${res.import_id}?vocab_set_id=${vocabSetId}`);
    } catch (err) {
      setUploadError(
        err instanceof api.ApiError ? api.errorMessage(err.code) : "上传失败"
      );
    } finally {
      setUploading(false);
    }
  }

  if (loading) {
    return <p className="text-gray-400 text-center py-12">加载中…</p>;
  }

  if (!detail) {
    return <p className="text-gray-400 text-center py-12">词库集合不存在</p>;
  }

  return (
    <div>
      <Link
        href="/app"
        className="text-sm text-indigo-600 hover:underline mb-4 inline-block"
      >
        ← 返回
      </Link>

      <h1 className="text-xl font-bold mb-1">{detail.name}</h1>
      <p className="text-sm text-gray-500 mb-6">
        共 {detail.total} 个词条，{detail.unit_stats.length} 个单元
      </p>

      {/* Actions */}
      <div className="mb-6">
        <div className="flex gap-3 flex-wrap items-center">
          <button
            onClick={() => fileRef.current?.click()}
            disabled={uploading}
            className="bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white text-sm font-medium rounded-lg px-4 py-2 transition"
          >
            {uploading ? "上传中…" : "导入 PDF"}
          </button>
          <input
            ref={fileRef}
            type="file"
            accept=".pdf"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) handleUpload(f);
              e.target.value = "";
            }}
          />

          <label className="flex items-center gap-2 text-sm text-gray-600 select-none">
            <input
              type="checkbox"
              checked={forceOCR}
              onChange={(e) => {
                const v = e.target.checked;
                setForceOCR(v);
                if (v) setAutoOCR(false);
              }}
              className="rounded border-gray-300"
            />
            强制 OCR
          </label>

          <label
            className={`flex items-center gap-2 text-sm select-none ${
              forceOCR ? "text-gray-300" : "text-gray-600"
            }`}
          >
            <input
              type="checkbox"
              checked={autoOCR}
              disabled={forceOCR}
              onChange={(e) => setAutoOCR(e.target.checked)}
              className="rounded border-gray-300"
            />
            自动回退 OCR
          </label>

          <label className="flex items-center gap-2 text-sm text-gray-600 select-none">
            <input
              type="checkbox"
              checked={aiRepair}
              onChange={(e) => setAiRepair(e.target.checked)}
              className="rounded border-gray-300"
            />
            AI 修复（低置信）
          </label>

          {detail.total > 0 && (
            <Link
              href={`/app/practice/new?vocab_set_id=${vocabSetId}`}
              className="bg-green-600 hover:bg-green-700 text-white text-sm font-medium rounded-lg px-4 py-2 transition"
            >
              开始练习
            </Link>
          )}
        </div>

        <p className="text-xs text-gray-400 mt-2">
          提示：OCR/AI 需要服务器安装与管理员配置。默认不启用，建议先试“自动回退 OCR”。
        </p>
      </div>

      {uploadError && (
        <p className="text-sm text-red-600 bg-red-50 rounded p-3 mb-4">
          {uploadError}
        </p>
      )}

      {/* Unit stats */}
      {detail.unit_stats.length > 0 ? (
        <div className="bg-white shadow-sm rounded-xl overflow-hidden">
          <table className="w-full text-sm">
            <thead>
              <tr className="bg-gray-50 text-left">
                <th className="px-4 py-3 font-medium">单元</th>
                <th className="px-4 py-3 font-medium text-right">词条数</th>
              </tr>
            </thead>
            <tbody>
              {detail.unit_stats.map((u) => (
                <tr key={u.unit} className="border-t">
                  <td className="px-4 py-3">{u.unit}</td>
                  <td className="px-4 py-3 text-right text-gray-500">
                    {u.count}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="text-center py-12 text-gray-400">
          <p className="text-3xl mb-2">📄</p>
          <p>暂无词条，请先导入 PDF</p>
        </div>
      )}
    </div>
  );
}
