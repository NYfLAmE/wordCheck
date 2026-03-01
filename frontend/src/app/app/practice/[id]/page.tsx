"use client";

import { useEffect, useState, useRef, useCallback } from "react";
import { useParams, useRouter } from "next/navigation";
import * as api from "@/lib/api";

export default function PracticeQuizPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const sessionId = Number(id);

  const [questions, setQuestions] = useState<api.PracticeQuestion[]>([]);
  const [current, setCurrent] = useState(0);
  const [loading, setLoading] = useState(true);
  const [inputAnswer, setInputAnswer] = useState("");
  const [feedback, setFeedback] = useState<{
    show: boolean;
    correct: boolean;
  } | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const startTimeRef = useRef(Date.now());

  useEffect(() => {
    api
      .getPracticeSession(sessionId)
      .then((r) => {
        setQuestions(r.questions);
        const firstUnanswered = r.questions.findIndex((q) => !q.answered);
        setCurrent(firstUnanswered >= 0 ? firstUnanswered : 0);
      })
      .catch(() => {})
      .finally(() => setLoading(false));
  }, [sessionId]);

  useEffect(() => {
    startTimeRef.current = Date.now();
    setInputAnswer("");
    setFeedback(null);
  }, [current]);

  const goNext = useCallback(() => {
    if (current + 1 < questions.length) {
      setCurrent((c) => c + 1);
    } else {
      router.push(`/app/practice/${sessionId}/result`);
    }
  }, [current, questions.length, router, sessionId]);

  async function submitUserAnswer(answer: string) {
    const q = questions[current];
    if (!q || submitting) return;

    const duration = Date.now() - startTimeRef.current;
    setSubmitting(true);
    try {
      const res = await api.submitAnswer(sessionId, q.id, answer, duration);
      setFeedback({ show: true, correct: res.is_correct });
      setTimeout(goNext, 1000);
    } catch {
      setFeedback({ show: true, correct: false });
      setTimeout(goNext, 1000);
    } finally {
      setSubmitting(false);
    }
  }

  if (loading) {
    return <p className="text-gray-400 text-center py-12">加载中…</p>;
  }

  if (questions.length === 0) {
    return <p className="text-gray-400 text-center py-12">没有题目</p>;
  }

  const q = questions[current];
  const directionHint =
    q.direction === "en_to_zh"
      ? "请选择/输入中文释义"
      : "请选择/输入英文单词";
  const progress = ((current + 1) / questions.length) * 100;

  return (
    <div className="max-w-lg mx-auto">
      {/* Progress bar */}
      <div className="flex items-center gap-3 mb-6">
        <div className="flex-1 bg-gray-200 rounded-full h-2">
          <div
            className="bg-indigo-600 h-2 rounded-full transition-all duration-300"
            style={{ width: `${progress}%` }}
          />
        </div>
        <span className="text-sm text-gray-500 whitespace-nowrap">
          {current + 1} / {questions.length}
        </span>
      </div>

      {/* Question card */}
      <div className="bg-white shadow-sm rounded-xl p-6">
        <p className="text-xs text-gray-400 mb-3">{directionHint}</p>

        <h2 className="text-2xl font-bold text-center py-8">{q.prompt}</h2>

        {/* Feedback overlay */}
        {feedback?.show && (
          <div
            className={`text-center py-3 rounded-lg mb-4 font-medium ${
              feedback.correct
                ? "bg-green-50 text-green-700"
                : "bg-red-50 text-red-700"
            }`}
          >
            {feedback.correct ? "✓ 正确！" : "✗ 错误"}
          </div>
        )}

        {/* MCQ options */}
        {q.question_type === "mcq" && q.options && !feedback?.show && (
          <div className="grid grid-cols-1 gap-3">
            {q.options.map((opt, i) => (
              <button
                key={i}
                disabled={submitting}
                onClick={() => submitUserAnswer(opt)}
                className="text-left border rounded-lg px-4 py-3 text-sm hover:border-indigo-400 hover:bg-indigo-50 disabled:opacity-50 transition"
              >
                {opt}
              </button>
            ))}
          </div>
        )}

        {/* Input answer */}
        {q.question_type === "input" && !feedback?.show && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (inputAnswer.trim()) submitUserAnswer(inputAnswer.trim());
            }}
            className="space-y-3"
          >
            <input
              value={inputAnswer}
              onChange={(e) => setInputAnswer(e.target.value)}
              className="w-full border rounded-lg px-4 py-3 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
              placeholder="输入你的答案"
              autoFocus
            />
            <button
              type="submit"
              disabled={submitting || !inputAnswer.trim()}
              className="w-full bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white font-medium rounded-lg py-2.5 text-sm transition"
            >
              提交
            </button>
          </form>
        )}
      </div>
    </div>
  );
}
