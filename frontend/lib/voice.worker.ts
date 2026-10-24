import {
  env,
  pipeline,
  type AutomaticSpeechRecognitionPipeline,
} from "@huggingface/transformers";

env.allowLocalModels = false;
// No cross-origin isolation is required: inference runs in this worker on one CPU thread.
if (env.backends.onnx.wasm) env.backends.onnx.wasm.numThreads = 1;
let transcriber: Promise<AutomaticSpeechRecognitionPipeline> | undefined;

self.onmessage = async (event: MessageEvent<{ audio: Float32Array }>) => {
  try {
    const audio = event.data.audio;
    if (
      !(audio instanceof Float32Array) ||
      !audio.length ||
      audio.length > 16000 * 62
    )
      throw new Error("Invalid voice recording.");
    if (!transcriber) {
      self.postMessage({
        type: "status",
        text: "Downloading local speech model (first use only)…",
      });
      transcriber = pipeline(
        "automatic-speech-recognition",
        "Xenova/whisper-tiny",
        {
          device: "wasm",
          dtype: "q8",
          progress_callback: (progress) => {
            if (progress.status === "progress" && "progress" in progress)
              self.postMessage({
                type: "status",
                text: `Loading speech model · ${Math.round(progress.progress)}%`,
              });
          },
        },
      );
    }
    const model = await transcriber;
    self.postMessage({ type: "status", text: "Transcribing on your device…" });
    const result = await model(audio, {
      chunk_length_s: 30,
      stride_length_s: 5,
      task: "transcribe",
    });
    const text =
      (Array.isArray(result) ? result[0]?.text : result.text)?.trim() ?? "";
    self.postMessage({ type: "complete", text });
  } catch (cause) {
    transcriber = undefined;
    self.postMessage({
      type: "error",
      text:
        cause instanceof Error ? cause.message : "Local transcription failed.",
    });
  }
};
