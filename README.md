![Soulgem](docs/soulgem-logo.jpg)

> [!WARNING]
> **A demo/concept app, not a product.** This is published so you can take it
> apart: the streaming voice loop, the memory layer, the game-asset → GLB
> pipeline, the persona format.
>
> - Tuned to one machine: 3× Radeon AI PRO R9700, llama-swap on :8082,
>   whisper.cpp and a Qwen3-TTS engine under `~/Experiments`
> - Expect to edit service paths and GPU pins before it runs anywhere else
> - No installer, no support: if it breaks on your box, the code is the
>   documentation

# Soulgem

Soulgem is a fully-local, voice-driven companion built from a 3D character:
push-to-talk → whisper → LLM persona → cloned-voice TTS → lip-synced, animated
reply in the browser. Persona, voice, model and body are all swappable. The
first soul is Astra, rendered via three.js. Nothing leaves the machine.

## What it does

- Streaming voice loop: whisper.cpp ASR → llama-swap LLM → Qwen3-TTS with a
  cloned voice → Rhubarb viseme lip sync in three.js
- Souls are directories: persona, model config, voice reference, body mesh and
  memory all live in `souls/<name>/`
- Durable memory: SQLite notes recalled by FTS and MiniLM embeddings, plus a
  relationship meter that shifts her tone as regard climbs
- Bodies built from real game assets: NIF → GLB, face morphs (16 visemes,
  blinks, brows, 7 moods), idles, talk, gesture, dance and walk animations

## Quick start

```sh
git clone https://github.com/1337hero/soulgem.git
cd soulgem

bun install
bun run build           # once: index.html loads bundle.js, a build output
bun start               # whisper :8124 + TTS :8123 + orchestrator :8471
SOUL=lydia bun start    # pick a different soul (default: aster)
```

Wait for `warmed up` in the output (TTS loads in ~1s, and the stack warms the
soul's LLM at launch so the first turn skips llama-swap's cold load). Then open
**http://localhost:8471**.

The character GLBs (geometry, joints, face morphs and textures embedded), every animation, the dance music and Aster's voice reference all ship in git.

### Prerequisites

Everything below is machine-local and outside git. Copy `.env.example` to `.env`
to point the stack at your own installs: it lists every path and service URL
with the built-in default commented out, so an unedited copy changes nothing.
`bun start` sources it.

| Requirement | Notes |
|---|---|
| **bun** + `bun install` | also Go and a C toolchain: `bun start` compiles `bin/tts-server` (cgo) every boot |
| **ffmpeg** on PATH | every voice turn transcodes the browser's webm/opus clip to 16 kHz wav |
| **llama-swap** on :8082 | the soul's model registered in it (Aster: `GLM-4.7-Flash`). run.sh does not start it |
| **whisper.cpp** Vulkan server and a whisper model | `WHISPER_BIN`, `WHISPER_MODEL` |
| **Qwen3-TTS** engine, qwentts.cpp on Vulkan | `TTS_GGUF_DIR`, `TTS_TALKER`, `TTS_CODEC`, `TTS_REF`, `QWENTTS_CPP_LIB_DIR`, `TTS_PORT`. The Go server `dlopen()`s its `libqwen.so`, so there is no Python or torch at runtime |
| a **Vulkan GPU** | the TTS server pins `GGML_VK_VISIBLE_DEVICES` and `VK_DRIVER_FILES` unless you set them |
| **Rhubarb Lip Sync** (optional) | per-syllable lip sync. 90 MB binary, so not in git: the first `bun start` fetches it into `server/rhubarb/` in the background. Until it lands, or offline, the mouth falls back to jaw-flap. `bun run rhubarb` fetches it up front |

## Controls

- **Voice**: hold the talk button or `T`, release to send.
- **Text**: `I` (or the ⌨ button) swaps the talk button for an input; Enter
  sends, the field stays open, `Esc` returns to voice. The choice persists
  across reloads. `viewer.say('Hello Lydia')` still works from the console.
- **dance for me**: a looping clip and its music track, see [While she talks](#while-she-talks).
- Talking or typing while she speaks barges in and cancels her turn.

Ctrl-C stops everything. run.sh's EXIT trap kills whisper + TTS with it; there
is no partial restart, and killing the orchestrator restarts the whole stack.

## While she talks

Rhubarb visemes drive the mouth per sentence. `talk_*` clips give her body
language while she speaks, and one-shot gestures (wave/salute/laugh/applaud/point)
fire when the model picks them. **dance for me**, or just asking her, plays a
looping dance clip with its music track ducked under her voice. 10 idle stances
rotate between turns. Every minute or so she walks to a new spot and turns back
to you (`viewer.wander` tunables), and she keeps eye contact with the camera
(`viewer.gaze` tunables).

Scenes: `viewer.setScene('/pano.jpg', {height, radius})` puts her in an equirect
panorama with a real floor (CC0 panos from Poly Haven work at 4K).
`viewer.setScene(null)` returns her to the void.

See AGENTS.md for adding any of these.

## Souls

A soul is a directory under `souls/<name>/`:

| File | Holds |
|---|---|
| `persona.md` | the character sheet |
| `config.json` | model, voice ref, body, meter, tiers, lighting |
| `memory/` | durable memories + relationship meter |

`config.json` sets the LLM `model` and its reasoning kwargs, `voice_ref` for
the TTS clone, the `glb` body, and `meter` on/off. Two optional keys: `tiers`
(relationship-tier prose) and `lighting`, a per-soul override of the viewer's
light rig (exposure plus ambient/key/fill/rim color and intensity). Omit
`lighting` and the stock rig applies.

Copy `souls/aster/` (Aster, a lighthouse librarian) to start your own.
Everything under `souls/` except Aster is gitignored. Souls are personal.

## Layout

| Piece | Role |
|---|---|
| `server/run.sh` | starts the stack (`bun start`) |
| `server/companion.js` | orchestrator: WS plumbing, per-connection history, turn loop, LLM call |
| `server/store.ts` | durable state: SQLite memories, hybrid recall, relationship meter/tiers |
| `server/soul.ts` | cancels soul-owned jobs and drains them before closing memory |
| `client/playback.ts` | speech queue, interruption, audio preparation and playback lifetime |
| `server/protocol.ts` | single source of truth: WS message types, LLM reply schema (field order is load-bearing), morph vocabulary, generated persona output-format |
| `server/reply_stream.ts` | pure streaming-JSON reply parser (`bun test server/`) |
| `server/stages.js` | transcribe / synthesize / lipSync adapters (whisper, Qwen3-TTS, Rhubarb) |
| `cmd/tts-server` | Go HTTP server over qwentts.cpp/Vulkan (`/health`, `/speak`, per-request voice refs) |
| `cmd/` | Go CLI entry points for the asset pipeline and TTS |
| `internal/` | Go parsers, math, character configs, GLB builder, and native TTS binding |
| `souls/<name>/` | soul pack: persona + config + voice ref + per-soul memory |
| `main.js` | three.js client: viewer, idle anims, viseme lipsync, WS voice loop |
| `AGENTS.md` | how-to: swap outfits/bodies, add animations, souls |
| `docs/architecture.md` | architecture brief: the Ani reference design, the local build, build history |

**After editing `main.js` (or anything it imports): `bun run build`.**
index.html loads `bundle.js`, not `main.js`; a stale bundle silently runs old
client code.

## Development checks

```sh
bun install
bun run check          # strict types, complexity lint, Bun/Go tests, client build
bun run typecheck      # includes main.js and server JavaScript via checkJs
bun run lint           # ESLint + pinned gocyclo; max complexity 20, including tests
bun test server/ client/
go test ./...
```

Companion integration tests use temporary soul directories, SQLite databases and
localhost servers. They do not use personal souls or the live model/TTS services.
Launcher tests also run in a temporary project with stub executables.

After changing a NIF parser or GLB builder, also run
`go run ./cmd/build-glb --verify`. This requires the original game/mod assets at
the paths in each character config; missing assets prevent verification.

## Asset pipeline

Offline, already baked. Only needed to rebuild a body or add animations.

1. `internal/nif` / `cmd/nif`: minimal NIF parser (LE NiTriShape + SSE
   BSTriShape/BSDynamicTriShape). Bind-pose skinning via NiSkinData, bone globals
   from `skeleton_female.nif` by name (facegen NIFs carry identity bone stubs).
2. `internal/bsa`, `internal/tri` / their commands: BSA v105 extractor (lz4) and
   FaceGen TRI morph parser (16 visemes, blinks, brows, 7 moods → glTF morph
   targets).
3. `cmd/hkx-anim`: decodes SSE Havok spline-compressed animations to
   `anims/*.anim` (Float32 binary, constant tracks stored once; format in
   `internal/anim/binary.go`) and regenerates `anims/index.json`
   (`--reindex` rebuilds the index alone). Any animation is importable.
4. `cmd/build-glb`: assembles a character: mod/facegen NIFs + real facegen head
   (resolved by ORIGIN master), face tint baked diffuse×tint×2, DDS→PNG via
   ImageMagick (`texcache/`, keyed by source path + bake so characters can't
   poison each other), smooth normals across seams (hair/eyes keep NIF normals).
   One Go config per character in `internal/character/<name>.go`. Load-bearing
   arithmetic lives in `internal/mathutil`.
5. `cmd/voice-ref`: builds a TTS clone reference from any voice type
   (fuz → xwma → 60s of 24 kHz mono), e.g.
   `go run ./cmd/voice-ref dlc1seranavoice souls/serana/voice_ref.wav`.

```sh
go run ./cmd/build-glb lydia           # rebuild one character (needs the game)
go run ./cmd/build-glb --verify        # rebuild all, fail if any hash moved
go run ./cmd/build-glb --freeze <name> # bless a deliberate look change
go test ./...                          # Go unit tests
bun run build                          # rebuild bundle.js
```

`go run ./cmd/make-standalone` emits `lydia.html` from
`characters/lydia/lydia.glb` (static viewer only, GLB inlined, opens from
file://). It predates the voice loop and doesn't include it.
