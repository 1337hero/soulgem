#!/usr/bin/env bash
# Start the Soulgem companion stack: whisper ASR + Qwen TTS + orchestrator.
# LLM is assumed already running via llama-swap on :8082.
# SOUL=<name> selects souls/<name>/ (default aster, the one soul that ships in
# git); its config.json may set voice_ref for the TTS clone.
set -e
cd "$(dirname "$0")/.."

# .env (see .env.example) overrides the shell and is read here because bun would
# only apply it to its own children — the Go TTS server and whisper are launched
# from bash and inherit this environment.
if [[ -f .env ]]; then
  set -a
  source .env
  set +a
fi

export SOUL="${SOUL:-aster}"
VOICE_REF=$(bun -e "console.log(JSON.parse(await Bun.file('souls/$SOUL/config.json').text()).voice_ref ?? '')")

# Machine-specific paths, overridable so this runs somewhere other than ArchBox.
WHISPER_BIN="${WHISPER_BIN:-$HOME/Experiments/voice/whisper.cpp/build-vulkan/bin/whisper-server}"
WHISPER_MODEL="${WHISPER_MODEL:-$HOME/.local/share/whisper/models/ggml-large-v3-turbo.bin}"

# Build before launching anything: a compile error under `set -e` must not leave
# a half-started stack behind.
mkdir -p bin
go build -o bin/tts-server ./cmd/tts-server

CHILDREN=()
cleanup() {
  [[ ${#CHILDREN[@]} -gt 0 ]] && kill "${CHILDREN[@]}" 2>/dev/null
  return 0
}
trap cleanup EXIT

# Rhubarb (per-syllable lip sync) is a 90 MB third-party binary, so it is not in
# git. Fetch it once, in the background, non-fatally: until it lands — or on an
# offline box — chunks jaw-flap on loudness. Off CHILDREN on purpose: a download
# started here should finish even if this stack is stopped.
if [[ ! -x server/rhubarb/rhubarb && -f scripts/fetch-rhubarb.sh ]]; then
  echo "fetching rhubarb lip sync (~90 MB, background)"
  ( bash scripts/fetch-rhubarb.sh \
    || echo "rhubarb fetch failed — 'bun run rhubarb' for per-syllable lip sync; jaw-flapping until then" >&2 ) &
fi

"$WHISPER_BIN" -m "$WHISPER_MODEL" --host 127.0.0.1 --port 8124 &
CHILDREN+=($!)

# The Go server binds directly to qwentts.cpp's C ABI; no Python runtime.
TTS_REF="$VOICE_REF" bin/tts-server &
CHILDREN+=($!)
TTS_PID=$!

# If something else is squatting :8123 (e.g. a stale Python TTS), the Go server
# dies at bind and every /speak silently hits the impostor. Fail loudly instead.
sleep 1
if ! kill -0 "$TTS_PID" 2>/dev/null; then
  echo "FATAL: tts-server died at startup — is :8123 already taken?" >&2
  ss -tlnp 2>/dev/null | grep 8123 >&2 || true
  exit 1
fi

bun run server/companion.js
