"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import * as api from "@/lib/api";

export default function PracticeResultPage() {
  const { id } = useParams<{ id: string }>();
  const sessionId = Number(id);

  const [result, setResult] = useState<{
    total: number;
    correct: number;
    accuracy: number;
    wrongs: api.WrongItem[];
  } | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    api
      .getPracticeResult(sessionId)
      .then(setResult)
      .catch(() => {})
      .finally(() => setLoading(false));
  }, [sessionId]);

  if (loading) {
    return <p className="text-gray-400 text-center py-12">加载中…</p>;
  }

  if (!result) {
    return <p className="text-gray-400 text-center py-12">结果不存在</p>;
  }

  const pct = Math.round(result.accuracy * 100);

  return (
    <div className="max-w-lg mx-auto">
      <h1 className="text-xl font-bold mb-6 text-center">练习结果</h1>

      {/* Score card */}
      <div className="bg-white shadow-sm rounded-xl p-6 text-center mb-6">
        <div
          className={`text-5xl font-bold mb-2 ${
            pct >= 80
              ? "text-green-600"
              : pct >= 60
              ? "text-yellow-600"
              : "text-red-600"
          }`}
        >
          {pct}%
        </div>
        <p className="text-gray-500 text-sm">
          答对 {result.correct} / {result.total} 题
        </p>
      </div>

      {/* Wrong answers */}
      {result.wrongs.length > 0 && (
        <div className="mb-6">
          <h2 className="text-lg font-semibold mb-3">
            错题回顾 ({result.wrongs.length})
          </h2>
          <div className="space-y-3">
            {result.wrongs.map((w) => (
              <div
                key={w.question_id}
                className="bg-white shadow-sm rounded-xl p-4"
              >
                <p className="font-medium mb-2">{w.prompt}</p>
                <div className="flex flex-col gap-1 text-sm">
                  <p>
                    <span className="text-red-600">你的答案：</span>
                    {w.user_answer}
                  </p>
                  <p>
                    <span className="text-green-600">正确答案：</span>
                    {w.correct_answer}
                  </p>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Actions */}
      <div className="flex gap-3 justify-center">
        <Link
          href="/app"
          className="bg-gray-100 hover:bg-gray-200 text-gray-700 text-sm font-medium rounded-lg px-5 py-2.5 transition"
        >
          返回首页
        </Link>
        <Link
          href="/app/practice/new"
          className="bg-indigo-600 hover:bg-indigo-700 text-white text-sm font-medium rounded-lg px-5 py-2.5 transition"
        >
          再来一次
        </Link>
      </div>
    </div>
  );
}
