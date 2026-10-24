export interface AgentQuestionOption {
  label: string;
  value: string;
  description?: string;
}

export interface AgentQuestion {
  key?: string;
  header?: string;
  question?: string;
  multiple: boolean;
  custom: boolean;
  required: boolean;
  supported: boolean;
  options: AgentQuestionOption[];
}

function record(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : {};
}

export function getAgentQuestions(data: Record<string, unknown>): AgentQuestion[] {
  const fields = Array.isArray(data.fields) ? data.fields.map(record) : [];
  return (Array.isArray(data.questions) ? data.questions : []).map((item) => {
    const question = record(item);
    const field = fields.find((candidate) => typeof question.key === "string" && candidate.key === question.key) ?? {};
    const type = question.type ?? field.type;
    const options = (Array.isArray(question.options) ? question.options : []).flatMap((item) => {
      const option = record(item);
      if (typeof option.label !== "string") return [];
      return [{ label: option.label, value: typeof option.value === "string" ? option.value : option.label,
        ...(typeof option.description === "string" ? { description: option.description } : {}) }];
    });
    return {
      ...(typeof question.key === "string" ? { key: question.key } : {}),
      ...(typeof question.header === "string" ? { header: question.header } : {}),
      ...(typeof question.question === "string" ? { question: question.question } : {}),
      multiple: question.multiple === true || type === "multiselect",
      custom: (question.custom ?? field.custom) !== false,
      required: (question.required ?? field.required) !== false,
      supported: type === undefined || ["string", "text", "textarea", "select", "multiselect"].includes(String(type)),
      options,
    };
  });
}

export function questionAnswerValues(question: AgentQuestion, selected: string[] = [], custom = ""): string[] {
  const allowed = new Set(question.options.map((option) => option.value));
  const chosen = [...new Set(selected.filter((value) => allowed.has(value)))];
  const manual = question.custom ? custom.trim() : "";
  if (!question.multiple) return manual ? [manual] : chosen.slice(0, 1);
  return [...new Set(manual ? [...chosen, manual] : chosen)];
}

export function questionFormatError(data: Record<string, unknown>, questions: AgentQuestion[]): string | undefined {
  if (!questions.length || questions.some((question) => !question.supported)) return "This question format is not supported by this client. You can skip it.";
  if (data.channel === "form") {
    const keys = questions.map((question) => question.key);
    if (keys.some((key) => !key) || new Set(keys).size !== keys.length) return "The agent form is missing unique field keys. You can skip it instead of sending incorrectly mapped answers.";
  } else if (data.channel !== undefined && data.channel !== "question") {
    return "This question channel is not supported by this client. You can skip it.";
  }
  if (questions.some((question) => !question.custom && question.options.length === 0)) return "This question has no available answer choices. You can skip it.";
}

export function buildQuestionReply(requestID: string, data: Record<string, unknown>, selected: Record<number, string[]>, custom: Record<number, string>): Record<string, unknown> {
  const questions = getAgentQuestions(data);
  const invalid = questionFormatError(data, questions);
  if (invalid) throw new Error(invalid);
  const answers = questions.map((question, index) => questionAnswerValues(question, selected[index], custom[index]));
  if (questions.some((question, index) => question.required && answers[index].length === 0)) throw new Error("Answer each required question before sending.");
  if (data.channel === "form") {
    return { requestID, channel: "form", answer: Object.fromEntries(questions.flatMap((question, index) => {
      if (!question.required && answers[index].length === 0) return [];
      return [[question.key!, question.multiple ? answers[index] : answers[index][0]]];
    })) };
  }
  return { requestID, answers };
}

export function buildQuestionReject(requestID: string, data: Record<string, unknown>): Record<string, unknown> {
  return { requestID, ...(data.channel === "form" ? { channel: "form" } : {}) };
}

export function assertAgentReplyAccepted(response: unknown): void {
  if (record(response).ok !== true) throw new Error("OpenCode did not confirm this response. Your answers have been kept; retry when the request is active.");
}
