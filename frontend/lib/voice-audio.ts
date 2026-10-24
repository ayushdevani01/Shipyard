export const VOICE_SAMPLE_RATE = 16000;
export const VOICE_MAX_SECONDS = 60;

export function monoAudio(channels: Float32Array[]): Float32Array {
  if (!channels.length || !channels[0].length)
    throw new Error("No microphone audio was recorded.");
  const length = channels[0].length;
  if (
    length > VOICE_SAMPLE_RATE * (VOICE_MAX_SECONDS + 2) ||
    channels.some((channel) => channel.length !== length)
  )
    throw new Error(
      "The recording is too long or invalid. Record up to one minute at a time.",
    );
  const mono = new Float32Array(length);
  let energy = 0;
  for (let index = 0; index < length; index++) {
    const value =
      channels.reduce(
        (sum, channel) =>
          sum + (Number.isFinite(channel[index]) ? channel[index] : 0),
        0,
      ) / channels.length;
    mono[index] = Math.max(-1, Math.min(1, value));
    energy += mono[index] ** 2;
  }
  if (Math.sqrt(energy / length) < 0.002)
    throw new Error(
      "The recording was silent. Check your microphone input and try again.",
    );
  return mono;
}
