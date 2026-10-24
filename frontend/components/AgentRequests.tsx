"use client";

import { useId, useRef, useState } from "react";
import { ShieldCheck, CircleHelp, Loader2 } from "lucide-react";
import { replyToAgent } from "@/lib/agent-api";
import {
  assertAgentReplyAccepted,
  buildQuestionReject,
  buildQuestionReply,
  getAgentQuestions,
  questionAnswerValues,
  questionFormatError,
} from "@/lib/agent-question";
import type { AgentRequest } from "@/lib/agent-state";
import type { AgentOptions } from "@/lib/types";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";

function RequestCard({
  request,
  projectId,
  enabled,
  chatID,
}: {
  request: AgentRequest;
  projectId: string;
  enabled: boolean;
  chatID?: string;
}) {
  const [pending, setPending] = useState(false);
  const [answered, setAnswered] = useState(false);
  const [error, setError] = useState("");
  const [answers, setAnswers] = useState<Record<number, string[]>>({});
  const [custom, setCustom] = useState<Record<number, string>>({});
  const inFlight = useRef(false);
  const inputId = useId();
  const questions = getAgentQuestions(request.data);
  const formatError = questionFormatError(request.data, questions);
  const complete = questions.every(
    (question, index) =>
      !question.required ||
      questionAnswerValues(question, answers[index], custom[index]).length > 0,
  );

  const respond = async (action: string, payload: Record<string, unknown>) => {
    if (!enabled || inFlight.current) return;
    inFlight.current = true;
    setPending(true);
    setError("");
    try {
      const response = await replyToAgent(projectId, action, {
        ...payload,
        chatID,
      });
      assertAgentReplyAccepted(response);
      setAnswered(true);
    } catch (cause) {
      setError(
        cause instanceof Error
          ? cause.message
          : "Could not send response. Your answers have been kept.",
      );
    } finally {
      inFlight.current = false;
      setPending(false);
    }
  };

  if (request.answered || answered) return null;
  const canReply = enabled && !pending;
  return (
    <section
      className="rounded-lg border bg-card p-3 text-xs"
      aria-label={
        request.type === "permission"
          ? "Agent permission request"
          : "Agent question"
      }
      aria-busy={pending}
    >
      <div className="mb-3 flex items-center gap-2 font-medium">
        {request.type === "permission" ? (
          <ShieldCheck className="size-4" />
        ) : (
          <CircleHelp className="size-4" />
        )}
        OpenCode needs your input
        {pending && (
          <Loader2
            className="ml-auto size-3 animate-spin"
            aria-label="Sending response"
          />
        )}
      </div>
      {request.type === "permission" ? (
        <>
          <p className="mb-2 text-muted-foreground">
            Allow{" "}
            <strong className="text-foreground">
              {String(
                request.data.permission ??
                  request.data.action ??
                  request.data.type ??
                  "this tool",
              )}
            </strong>
            ?
          </p>
          <div className="mb-3 flex flex-wrap gap-1">
            {(Array.isArray(request.data.patterns)
              ? request.data.patterns
              : Array.isArray(request.data.resources)
                ? request.data.resources
                : []
            ).map((pattern, index) => (
              <Badge
                variant="outline"
                key={index}
                className="break-all font-mono text-[10px]"
              >
                {String(pattern)}
              </Badge>
            ))}
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              size="xs"
              disabled={!canReply}
              onClick={() =>
                void respond("permission.reply", {
                  requestID: request.id,
                  reply: "once",
                })
              }
            >
              Allow once
            </Button>
            <Button
              size="xs"
              variant="outline"
              disabled={!canReply}
              onClick={() =>
                void respond("permission.reply", {
                  requestID: request.id,
                  reply: "always",
                })
              }
            >
              Always allow
            </Button>
            <Button
              size="xs"
              variant="ghost"
              disabled={!canReply}
              onClick={() =>
                void respond("permission.reply", {
                  requestID: request.id,
                  reply: "reject",
                })
              }
            >
              Deny
            </Button>
          </div>
        </>
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            try {
              void respond(
                "question.reply",
                buildQuestionReply(request.id, request.data, answers, custom),
              );
            } catch (cause) {
              setError(
                cause instanceof Error
                  ? cause.message
                  : "Check your answers before sending.",
              );
            }
          }}
        >
          {!formatError &&
            questions.map((question, index) => (
              <fieldset
                key={question.key ?? index}
                className="mb-4 space-y-2"
                disabled={!canReply}
              >
                <legend className="mb-2 font-medium">
                  {question.question || question.header || "Your answer"}
                  {!question.required && (
                    <span className="ml-1 text-muted-foreground">
                      (optional)
                    </span>
                  )}
                </legend>
                {question.question && question.header && (
                  <p className="text-[10px] text-muted-foreground">
                    {question.header}
                    {question.multiple ? " · Choose any that apply" : ""}
                  </p>
                )}
                {question.options.map((option, optionIndex) => (
                  <Button
                    key={`${optionIndex}-${option.value}`}
                    type="button"
                    variant="outline"
                    disabled={!canReply}
                    aria-pressed={(answers[index] ?? []).includes(option.value)}
                    className="h-auto w-full flex-col items-start gap-1 whitespace-normal px-2.5 py-2 text-left text-xs aria-pressed:border-foreground aria-pressed:bg-muted"
                    onClick={() => {
                      setAnswers((previous) => ({
                        ...previous,
                        [index]: question.multiple
                          ? (previous[index] ?? []).includes(option.value)
                            ? (previous[index] ?? []).filter(
                                (item) => item !== option.value,
                              )
                            : [...(previous[index] ?? []), option.value]
                          : [option.value],
                      }));
                      if (!question.multiple)
                        setCustom((previous) => ({ ...previous, [index]: "" }));
                    }}
                  >
                    <span>{option.label}</span>
                    {option.description && (
                      <small className="font-normal text-muted-foreground">
                        {option.description}
                      </small>
                    )}
                  </Button>
                ))}
                {question.custom && (
                  <div className="space-y-1">
                    <label htmlFor={`${inputId}-${index}`} className="sr-only">
                      {question.options.length ? "Custom answer" : "Answer"}{" "}
                      {index + 1}
                    </label>
                    <Input
                      id={`${inputId}-${index}`}
                      className="h-8 text-xs"
                      placeholder={
                        question.options.length
                          ? "Or type an answer…"
                          : "Your answer…"
                      }
                      value={custom[index] ?? ""}
                      disabled={!canReply}
                      onChange={(event) => {
                        const value = event.target.value;
                        setCustom((previous) => ({
                          ...previous,
                          [index]: value,
                        }));
                        if (!question.multiple && value.trim())
                          setAnswers((previous) => ({
                            ...previous,
                            [index]: [],
                          }));
                      }}
                    />
                  </div>
                )}
              </fieldset>
            ))}
          {formatError && (
            <p className="mb-3 text-muted-foreground">{formatError}</p>
          )}
          <div className="flex gap-2">
            <Button
              size="xs"
              type="submit"
              disabled={!canReply || Boolean(formatError) || !complete}
            >
              Send answers
            </Button>
            <Button
              size="xs"
              type="button"
              variant="ghost"
              disabled={!canReply}
              onClick={() =>
                void respond(
                  "question.reject",
                  buildQuestionReject(request.id, request.data),
                )
              }
            >
              Skip
            </Button>
          </div>
        </form>
      )}
      {!enabled && (
        <p className="mt-2 text-muted-foreground">
          Replying is unavailable with this OpenCode connection.
        </p>
      )}
      {error && (
        <p role="alert" className="mt-2 text-destructive">
          {error}
        </p>
      )}
    </section>
  );
}

export function AgentRequests({
  requests,
  projectId,
  capabilities,
  chatID,
}: {
  requests: AgentRequest[];
  projectId: string;
  capabilities?: AgentOptions["capabilities"];
  chatID?: string;
}) {
  return (
    <div className="space-y-3">
      {requests
        .filter((request) => !request.answered)
        .map((request) => (
          <RequestCard
            key={`${projectId}:${chatID}:${request.type}:${String(request.data.channel ?? "question")}:${request.id}`}
            request={request}
            projectId={projectId}
            chatID={chatID}
            enabled={Boolean(
              request.type === "permission"
                ? capabilities?.permissions
                : capabilities?.questions,
            )}
          />
        ))}
    </div>
  );
}
