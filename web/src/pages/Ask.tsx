import { Button, Field, Textarea } from "@usememos/ui";
import { CircleAlertIcon, SparklesIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { aiServiceClient } from "@/connect";
import { useInstance } from "@/contexts/InstanceContext";
import { getErrorMessage } from "@/lib/error";
import { extractMemoIdFromName } from "@/lib/resource-names";
import { ROUTES } from "@/router/routes";
import type { AskMemosSource } from "@/types/proto/api/ai_service_pb";
import { useTranslate } from "@/utils/i18n";

const MAX_QUESTION_LENGTH = 1024;

type AskResult =
  | { status: "pending"; question: string }
  | { status: "done"; question: string; answer: string; sources: AskMemosSource[] }
  | { status: "failed"; question: string; message: string };

const Ask = () => {
  const t = useTranslate();
  const { profile } = useInstance();
  const enabled = Boolean(profile.aiFeatures?.askMemos);
  const [question, setQuestion] = useState("");
  const [result, setResult] = useState<AskResult>();
  const request = useRef<AbortController | undefined>(undefined);
  const requestSequence = useRef(0);
  const trimmedQuestion = question.trim();
  const questionLength = [...trimmedQuestion].length;
  const tooLong = questionLength > MAX_QUESTION_LENGTH;
  const pending = result?.status === "pending";

  useEffect(
    () => () => {
      requestSequence.current += 1;
      request.current?.abort();
    },
    [],
  );

  const run = async (value: string) => {
    const nextQuestion = value.trim();
    const nextLength = [...nextQuestion].length;
    if (!enabled || nextLength < 1 || nextLength > MAX_QUESTION_LENGTH) return;

    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    const sequence = ++requestSequence.current;
    setResult({ status: "pending", question: nextQuestion });

    try {
      const response = await aiServiceClient.askMemos({ question: nextQuestion, filter: "" }, { signal: controller.signal });
      if (controller.signal.aborted || sequence !== requestSequence.current) return;
      setResult({ status: "done", question: nextQuestion, answer: response.answer, sources: response.sources });
    } catch (error) {
      if (controller.signal.aborted || sequence !== requestSequence.current) return;
      setResult({
        status: "failed",
        question: nextQuestion,
        message: getErrorMessage(error, t("ask.error")),
      });
    }
  };

  return (
    <section className="mx-auto w-full max-w-3xl py-4 sm:py-8">
      <header className="flex items-center gap-2.5 border-b border-mu-line pb-5">
        <span className="flex size-8 shrink-0 items-center justify-center rounded-mu-md bg-mu-well text-mu-text-secondary">
          <SparklesIcon aria-hidden="true" className="mu-icon" />
        </span>
        <h1 className="min-w-0 text-balance mu-heading text-mu-text">{t("ask.title")}</h1>
      </header>

      {!enabled ? (
        <div className="mt-6 border-s-2 border-mu-line ps-4">
          <p className="max-w-xl mu-body text-mu-text-secondary">{t("ask.not-configured")}</p>
          <Link
            to={`${ROUTES.SETTING}#ai`}
            className="mt-2 inline-flex min-h-6 items-center rounded-mu-sm font-medium text-mu-text underline-offset-4 mu-focus hover:underline"
          >
            {t("ask.configure")}
          </Link>
        </div>
      ) : (
        <>
          <form
            className="mt-6 flex flex-col gap-3"
            onSubmit={(event) => {
              event.preventDefault();
              void run(question);
            }}
          >
            <Field.Root invalid={tooLong}>
              <Field.Label>{t("ask.question")}</Field.Label>
              <Textarea
                value={question}
                rows={4}
                placeholder={t("ask.placeholder")}
                onChange={(event) => setQuestion(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
                    event.preventDefault();
                    void run(question);
                  }
                }}
              />
              {tooLong && (
                <Field.Error match role="alert">
                  {t("ask.too-long", { limit: MAX_QUESTION_LENGTH })}
                </Field.Error>
              )}
            </Field.Root>
            <div className="flex min-h-8 flex-wrap items-center justify-between gap-2">
              <span className="mu-caption tabular-nums text-mu-text-secondary">
                {questionLength}/{MAX_QUESTION_LENGTH}
              </span>
              <Button
                type="submit"
                variant="primary"
                loading={pending}
                loadingLabel={t("ask.searching")}
                disabled={pending || questionLength < 1 || tooLong}
              >
                {t("ask.submit")}
              </Button>
            </div>
          </form>

          <div className="mt-8 min-h-28" aria-live="polite">
            {result?.status === "pending" && (
              <p role="status" className="mu-body text-mu-text-secondary">
                {t("ask.searching")}
              </p>
            )}

            {result?.status === "failed" && (
              <div role="alert" className="flex flex-col items-start gap-3 border-t border-mu-line pt-5">
                <p className="flex items-baseline gap-1.5 mu-body text-mu-danger">
                  <CircleAlertIcon aria-hidden="true" className="mu-icon-sm shrink-0 translate-y-0.5" />
                  <span className="min-w-0 wrap-anywhere">{result.message}</span>
                </p>
                <Button variant="neutral" onClick={() => void run(result.question)}>
                  {t("ask.retry")}
                </Button>
              </div>
            )}

            {result?.status === "done" && (
              <div className="flex flex-col gap-7">
                <section aria-labelledby="ask-answer-heading" className="border-t border-mu-line pt-5">
                  <h2 id="ask-answer-heading" className="mu-label text-mu-text-secondary">
                    {t("ask.answer")}
                  </h2>
                  <p className="mt-3 whitespace-pre-wrap mu-body wrap-anywhere text-mu-text">{result.answer}</p>
                </section>
                {result.sources.length > 0 && (
                  <section aria-labelledby="ask-sources-heading" className="border-t border-mu-line pt-5">
                    <h2 id="ask-sources-heading" className="mu-label text-mu-text-secondary">
                      {t("ask.sources")}
                    </h2>
                    <ol className="mt-3 flex flex-col gap-3">
                      {result.sources.map((source) => {
                        const memoId = extractMemoIdFromName(source.memo);
                        return (
                          <li key={source.memo} className="min-w-0">
                            <Link
                              to={`/memos/${memoId}`}
                              className="block rounded-mu-sm mu-body wrap-anywhere text-mu-text underline decoration-mu-line underline-offset-4 mu-focus hover:decoration-mu-text"
                            >
                              {source.excerpt || memoId}
                            </Link>
                          </li>
                        );
                      })}
                    </ol>
                  </section>
                )}
              </div>
            )}
          </div>
        </>
      )}
    </section>
  );
};

export default Ask;
