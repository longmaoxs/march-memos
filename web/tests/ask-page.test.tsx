import { create } from "@bufbuild/protobuf";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { aiServiceClient } from "@/connect";
import Ask from "@/pages/Ask";
import { type AskMemosResponse, AskMemosResponseSchema } from "@/types/proto/api/ai_service_pb";

const state = vi.hoisted(() => ({ enabled: true }));

vi.mock("@/contexts/InstanceContext", () => ({
  useInstance: () => ({ profile: { aiFeatures: { askMemos: state.enabled } } }),
}));

const messages: Record<string, string> = {
  "ask.answer": "Answer",
  "ask.configure": "Configure AI",
  "ask.error": "Could not answer from your memos.",
  "ask.not-configured": "Ask your memos needs both a text-generation model and an embedding model.",
  "ask.placeholder": "What do you want to know from your memos?",
  "ask.question": "Question",
  "ask.retry": "Retry",
  "ask.searching": "Searching your memos…",
  "ask.sources": "Sources",
  "ask.submit": "Ask",
  "ask.title": "Ask your memos",
};

vi.mock("@/utils/i18n", () => ({
  translate: (key: string) => messages[key] ?? key,
  useTranslate: () => (key: string, params?: { limit?: number }) =>
    key === "ask.too-long" ? `Use ${params?.limit} characters or fewer.` : (messages[key] ?? key),
}));

const renderPage = () =>
  render(
    <MemoryRouter>
      <Ask />
    </MemoryRouter>,
  );

describe("<Ask>", () => {
  beforeEach(() => {
    state.enabled = true;
  });

  it("explains how to configure AI without calling the API", () => {
    state.enabled = false;
    const ask = vi.spyOn(aiServiceClient, "askMemos");
    renderPage();

    expect(screen.getByText("Ask your memos needs both a text-generation model and an embedding model.")).toBeVisible();
    expect(screen.getByRole("link", { name: "Configure AI" })).toHaveAttribute("href", "/setting#ai");
    expect(ask).not.toHaveBeenCalled();
  });

  it("does not submit an empty or overlong question", () => {
    const ask = vi.spyOn(aiServiceClient, "askMemos");
    renderPage();

    const input = screen.getByRole("textbox", { name: "Question" });
    const submit = screen.getByRole("button", { name: "Ask" });
    expect(submit).toBeDisabled();

    fireEvent.click(submit);
    expect(ask).not.toHaveBeenCalled();

    fireEvent.change(input, { target: { value: "😀".repeat(1025) } });
    expect(screen.getByRole("alert")).toHaveTextContent("Use 1024 characters or fewer.");
    expect(submit).toBeDisabled();
    fireEvent.click(submit);
    expect(ask).not.toHaveBeenCalled();
  });

  it("renders an answer with links to its source memos", async () => {
    const ask = vi.spyOn(aiServiceClient, "askMemos").mockResolvedValueOnce(
      create(AskMemosResponseSchema, {
        answer: "Project Atlas launches Tuesday after the final QA pass.",
        sources: [{ memo: "memos/atlas-launch", excerpt: "Atlas launch is scheduled after the final QA pass." }],
      }),
    );
    renderPage();

    fireEvent.change(screen.getByRole("textbox", { name: "Question" }), { target: { value: "When does Project Atlas launch?" } });
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));

    expect(await screen.findByText("Project Atlas launches Tuesday after the final QA pass.")).toBeVisible();
    expect(screen.getByRole("heading", { name: "Answer" })).toBeVisible();
    expect(screen.getByRole("heading", { name: "Sources" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Atlas launch is scheduled after the final QA pass." })).toHaveAttribute(
      "href",
      "/memos/atlas-launch",
    );
    expect(ask).toHaveBeenCalledTimes(1);
  });

  it("shows a failed request and retries the same question", async () => {
    const ask = vi
      .spyOn(aiServiceClient, "askMemos")
      .mockRejectedValueOnce(new Error("network down"))
      .mockResolvedValueOnce(create(AskMemosResponseSchema, { answer: "It is back.", sources: [] }));
    renderPage();

    fireEvent.change(screen.getByRole("textbox", { name: "Question" }), { target: { value: "Is it back?" } });
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));

    expect(await screen.findByText("network down")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));

    expect(await screen.findByText("It is back.")).toBeVisible();
    expect(ask).toHaveBeenCalledTimes(2);
    expect(ask.mock.calls[1][0]).toMatchObject({ question: "Is it back?", filter: "" });
  });

  it("passes the question and abort signal while disabling submission", async () => {
    const pending = Promise.withResolvers<AskMemosResponse>();
    const ask = vi.spyOn(aiServiceClient, "askMemos").mockReturnValueOnce(pending.promise);
    const { unmount } = renderPage();

    fireEvent.change(screen.getByRole("textbox", { name: "Question" }), { target: { value: " What changed? " } });
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));

    const submit = screen.getByRole("button", { name: "Ask" });
    expect(submit).toHaveAttribute("aria-disabled", "true");
    expect(submit).toHaveAttribute("aria-busy", "true");
    expect(ask).toHaveBeenCalledWith({ question: "What changed?", filter: "" }, { signal: expect.any(AbortSignal) });

    const signal = ask.mock.calls[0][1]?.signal;
    unmount();
    expect(signal?.aborted).toBe(true);
  });

  it("keeps a slower earlier response from replacing a newer answer", async () => {
    const first = Promise.withResolvers<AskMemosResponse>();
    const second = Promise.withResolvers<AskMemosResponse>();
    const ask = vi.spyOn(aiServiceClient, "askMemos").mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
    renderPage();

    const input = screen.getByRole("textbox", { name: "Question" });
    fireEvent.change(input, { target: { value: "First question" } });
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));
    fireEvent.change(input, { target: { value: "Second question" } });
    fireEvent.keyDown(input, { key: "Enter", ctrlKey: true });

    expect(ask).toHaveBeenCalledTimes(2);
    const firstSignal = ask.mock.calls[0][1]?.signal;
    expect(firstSignal?.aborted).toBe(true);

    second.resolve(create(AskMemosResponseSchema, { answer: "Second answer", sources: [] }));
    expect(await screen.findByText("Second answer")).toBeVisible();
    first.resolve(create(AskMemosResponseSchema, { answer: "First answer", sources: [] }));

    await waitFor(() => expect(screen.queryByText("First answer")).not.toBeInTheDocument());
    expect(screen.getByText("Second answer")).toBeVisible();
  });
});
