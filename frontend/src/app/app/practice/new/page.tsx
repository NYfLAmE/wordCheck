"use client";

import { useEffect, useState, FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import * as api from "@/lib/api";

export default function NewPracticePage() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const presetVocabSetId = searchParams.get("vocab_set_id");

  const [vocabSets, setVocabSets] = useState<api.VocabSetBrief[]>([]);
  const [selectedSetId, setSelectedSetId] = useState<number>(
    presetVocabSetId ? Number(presetVocabSetId) : 0
  );
  const [detail, setDetail] = useState<api.VocabSetDetail | null>(null);
  const [selectedUnits, setSelectedUnits] = useState<string[]>([]);
  const [count, setCount] = useState(10);
  const [direction, setDirection] = useState("en_to_zh");
  const [questionType, setQuestionType] = useState("mcq");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    api.listVocabSets().then((r) => setVocabSets(r.items ?? []));
  }, []);

  useEffect(() => {
    if (!selectedSetId) {
      setDetail(null);
      setSelectedUnits([]);
      return;
    }
    api
      .getVocabSet(selectedSetId)
      .then((d) => {
        setDetail(d);
        setSelectedUnits(d.unit_stats.map((u) => u.unit));
      })
      .catch(() => setDetail(null));
  }, [selectedSetId]);

  function toggleUnit(unit: string) {
    setSelectedUnits((prev) =>
      prev.includes(unit) ? prev.filter((u) => u !== unit) : [...prev, unit]
    );
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!selectedSetId || selectedUnits.length === 0 || count <= 0) {
      setError("请完整填写练习参数");
      return;
    }
    setSubmitting(true);
    setError("");
    try {
      const res = await api.createPracticeSession({
        vocab_set_id: selectedSetId,
        units: selectedUnits,
        count,
        direction,
        question_type: questionType,
      });
      router.push(`/app/practice/${res.session_id}`);
    } catch (err) {
      setError(
        err instanceof api.ApiError ? api.errorMessage(err.code) : "创建失败"
      );
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="max-w-lg mx-auto">
      <Link
        href="/app"
        className="text-sm text-indigo-600 hover:underline mb-4 inline-block"
      >
        ← 返回
      </Link>

      <h1 className="text-xl font-bold mb-6">新建练习</h1>

      <form
        onSubmit={handleSubmit}
        className="bg-white shadow-sm rounded-xl p-6 space-y-5"
      >
        {error && (
          <p className="text-sm text-red-600 bg-red-50 rounded p-2">{error}</p>
        )}

        {/* Vocab set select */}
        <div>
          <label className="block text-sm font-medium mb-1">词库集合</label>
          <select
            value={selectedSetId}
            onChange={(e) => setSelectedSetId(Number(e.target.value))}
            className="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
          >
            <option value={0}>请选择</option>
            {vocabSets.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </div>

        {/* Unit multi-select */}
        {detail && detail.unit_stats.length > 0 && (
          <div>
            <label className="block text-sm font-medium mb-2">
              选择单元
              <span className="text-gray-400 font-normal ml-2">
                (已选 {selectedUnits.length} 个)
              </span>
            </label>
            <div className="flex flex-wrap gap-2">
              {detail.unit_stats.map((u) => (
                <button
                  key={u.unit}
                  type="button"
                  onClick={() => toggleUnit(u.unit)}
                  className={`text-sm px-3 py-1.5 rounded-lg border transition ${
                    selectedUnits.includes(u.unit)
                      ? "bg-indigo-600 text-white border-indigo-600"
                      : "bg-white text-gray-700 hover:border-indigo-300"
                  }`}
                >
                  {u.unit}
                  <span className="text-xs opacity-70 ml-1">({u.count})</span>
                </button>
              ))}
            </div>
          </div>
        )}

        {/* Count */}
        <div>
          <label className="block text-sm font-medium mb-1">题数</label>
          <input
            type="number"
            value={count}
            onChange={(e) => setCount(Math.max(1, Math.min(200, Number(e.target.value))))}
            min={1}
            max={200}
            className="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
          />
        </div>

        {/* Direction */}
        <div>
          <label className="block text-sm font-medium mb-2">方向</label>
          <div className="flex gap-3">
            {[
              { value: "en_to_zh", label: "英 → 中" },
              { value: "zh_to_en", label: "中 → 英" },
            ].map((opt) => (
              <label
                key={opt.value}
                className={`flex-1 text-center text-sm px-3 py-2 rounded-lg border cursor-pointer transition ${
                  direction === opt.value
                    ? "bg-indigo-600 text-white border-indigo-600"
                    : "bg-white text-gray-700 hover:border-indigo-300"
                }`}
              >
                <input
                  type="radio"
                  name="direction"
                  value={opt.value}
                  checked={direction === opt.value}
                  onChange={(e) => setDirection(e.target.value)}
                  className="sr-only"
                />
                {opt.label}
              </label>
            ))}
          </div>
        </div>

        {/* Question type */}
        <div>
          <label className="block text-sm font-medium mb-2">题型</label>
          <div className="flex gap-3">
            {[
              { value: "mcq", label: "选择题" },
              { value: "input", label: "输入题" },
            ].map((opt) => (
              <label
                key={opt.value}
                className={`flex-1 text-center text-sm px-3 py-2 rounded-lg border cursor-pointer transition ${
                  questionType === opt.value
                    ? "bg-indigo-600 text-white border-indigo-600"
                    : "bg-white text-gray-700 hover:border-indigo-300"
                }`}
              >
                <input
                  type="radio"
                  name="question_type"
                  value={opt.value}
                  checked={questionType === opt.value}
                  onChange={(e) => setQuestionType(e.target.value)}
                  className="sr-only"
                />
                {opt.label}
              </label>
            ))}
          </div>
        </div>

        <button
          type="submit"
          disabled={submitting}
          className="w-full bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white font-medium rounded-lg py-2.5 text-sm transition"
        >
          {submitting ? "创建中…" : "开始练习"}
        </button>
      </form>
    </div>
  );
}
