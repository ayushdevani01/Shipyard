"use client";

import { useEffect, useRef, useState } from "react";
import { monoAudio, VOICE_MAX_SECONDS, VOICE_SAMPLE_RATE } from "./voice-audio";

export function useVoiceInput(onTranscript: (value: string) => void) {
  const [supported, setSupported] = useState(false);
  const [listening, setListening] = useState(false);
  const [starting, setStarting] = useState(false);
  const [processing, setProcessing] = useState(false);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const recorder = useRef<MediaRecorder | null>(null);
  const microphone = useRef<MediaStream | null>(null);
  const worker = useRef<Worker | null>(null);
  const mounted = useRef(false);
  const generation = useRef(0);
  const active = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const onResult = useRef(onTranscript);
  onResult.current = onTranscript;

  useEffect(() => {
    mounted.current = true;
    setSupported(
      window.isSecureContext &&
        Boolean(navigator.mediaDevices?.getUserMedia) &&
        typeof MediaRecorder !== "undefined" &&
        typeof Worker !== "undefined",
    );
    return () => {
      mounted.current = false;
      generation.current++;
      clearTimeout(timer.current);
      if (recorder.current) {
        recorder.current.onstop = null;
        recorder.current.ondataavailable = null;
        if (recorder.current.state !== "inactive") recorder.current.stop();
      }
      microphone.current?.getTracks().forEach((track) => track.stop());
      worker.current?.terminate();
      worker.current = null;
      active.current = false;
    };
  }, []);

  const stop = () => {
    clearTimeout(timer.current);
    if (recorder.current?.state === "recording") recorder.current.stop();
    microphone.current?.getTracks().forEach((track) => track.stop());
    microphone.current = null;
  };
  const cancel = () => {
    generation.current++;
    if (recorder.current) {
      recorder.current.onstop = null;
      stop();
      recorder.current = null;
    }
    worker.current?.terminate();
    worker.current = null;
    active.current = false;
    setListening(false);
    setStarting(false);
    setProcessing(false);
    setStatus("");
  };
  const transcribe = async (blob: Blob, run: number) => {
    try {
      if (!blob.size || blob.size > 8 * 1024 * 1024)
        throw new Error("No usable recording. Try a shorter voice message.");
      const context = new OfflineAudioContext(
        1,
        VOICE_SAMPLE_RATE,
        VOICE_SAMPLE_RATE,
      );
      const decoded = await context.decodeAudioData(await blob.arrayBuffer());
      const audio = monoAudio(
        Array.from({ length: decoded.numberOfChannels }, (_, index) =>
          decoded.getChannelData(index),
        ),
      );
      if (!mounted.current || generation.current !== run) return;
      if (!worker.current)
        worker.current = new Worker(
          new URL("./voice.worker.ts", import.meta.url),
          { type: "module" },
        );
      const instance = worker.current;
      const fail = (text: string) => {
        if (mounted.current && generation.current === run) {
          setError(text);
          setProcessing(false);
          setStatus("");
        }
      };
      instance.onerror = () => {
        fail(
          "Local speech could not start. Check your connection for the first model download, then retry.",
        );
        instance.terminate();
        worker.current = null;
      };
      instance.onmessage = (
        event: MessageEvent<{ type: string; text: string }>,
      ) => {
        if (!mounted.current || generation.current !== run) return;
        if (event.data.type === "status") setStatus(event.data.text);
        if (event.data.type === "complete") {
          if (event.data.text) onResult.current(event.data.text);
          else
            setError(
              "No speech was detected. Try again closer to the microphone.",
            );
          setProcessing(false);
          setStatus("");
        }
        if (event.data.type === "error")
          fail(`Local transcription failed: ${event.data.text}`);
      };
      instance.postMessage({ audio }, [audio.buffer]);
    } catch (cause) {
      if (mounted.current && generation.current === run) {
        setError(
          cause instanceof Error
            ? cause.message
            : "Could not decode this recording.",
        );
        setProcessing(false);
        setStatus("");
      }
    }
  };
  const toggle = async () => {
    if (active.current) {
      stop();
      return;
    }
    if (processing || starting) return;
    if (!supported) {
      setError(
        "This browser cannot record microphone audio. Open this app over localhost or HTTPS in a browser that allows microphone access.",
      );
      return;
    }
    const run = ++generation.current;
    active.current = true;
    setError("");
    setStarting(true);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: true, noiseSuppression: true },
        video: false,
      });
      if (!mounted.current || generation.current !== run) {
        stream.getTracks().forEach((track) => track.stop());
        return;
      }
      microphone.current = stream;
      const mimeType = [
        "audio/webm;codecs=opus",
        "audio/webm",
        "audio/mp4",
      ].find((type) => MediaRecorder.isTypeSupported(type));
      const instance = new MediaRecorder(
        stream,
        mimeType ? { mimeType } : undefined,
      );
      const chunks: Blob[] = [];
      recorder.current = instance;
      instance.ondataavailable = (event) => {
        if (event.data.size) chunks.push(event.data);
      };
      instance.onerror = () => {
        cancel();
        setError(
          "The microphone stopped unexpectedly. Check your input device and try again.",
        );
      };
      instance.onstop = () => {
        microphone.current?.getTracks().forEach((track) => track.stop());
        microphone.current = null;
        if (!mounted.current || generation.current !== run) return;
        active.current = false;
        setListening(false);
        setProcessing(true);
        setStatus("Preparing local transcription…");
        void transcribe(new Blob(chunks, { type: instance.mimeType }), run);
      };
      instance.start();
      setStarting(false);
      setListening(true);
      setStatus(
        "Recording on your device… Tap the microphone again to transcribe.",
      );
      timer.current = setTimeout(stop, VOICE_MAX_SECONDS * 1000);
    } catch (cause) {
      stop();
      active.current = false;
      if (!mounted.current || generation.current !== run) return;
      setStarting(false);
      setError(
        cause instanceof DOMException && cause.name === "NotAllowedError"
          ? "Microphone permission was denied. Allow the microphone for this site in the embedded browser, then retry."
          : "Could not open the microphone. Check your input device and browser permission.",
      );
    }
  };
  const transcribeFile = (file: File) => {
    if (active.current || starting || processing) return;
    const run = ++generation.current;
    setError("");
    setProcessing(true);
    setStatus("Preparing local transcription…");
    void transcribe(file, run);
  };
  return {
    supported,
    listening,
    starting,
    processing,
    status,
    error,
    toggle,
    stop,
    cancel,
    transcribeFile,
  };
}
