# Soulgem architecture

Soulgem is a voice-driven companion that runs on one machine: three AMD R9700
GPUs, 96 GB of memory, no cloud service in the loop. The shape of the system
copies Grok's Ani companion, as documented in a public teardown from July 2025.
Every module is local. The body is a game character, read from the game files
and rendered in the browser with three.js.

![Reference architecture of the Ani companion, redrawn from the teardown](ani-system-design.png)

Drawing of the Ani companion from the teardown. The phone client owns capture,
rendering and the audio player. A conversation service owns the LLM and its
context. A media layer owns text-to-speech, background generation, music and
vision.

A session gateway joins the client to the services. The rest of this brief
describes the reference design, the local design that replaced it, and the
measurements that forced each decision. `AGENTS.md` holds the how-to.

## 1. The Ani design

The teardown describes one loop per conversation turn:

```
mic -> ASR -> context manager -> LLM -> post processor
     -> TTS + avatar actions + background prompt -> client
```

The most useful claim in the teardown is that the LLM contract is the product.
Ani is a system prompt plus a grammar. Alongside the reply text, the model
emits four kinds of side data:

- **Emotion tags, inline.** They condition the TTS delivery and the face.
- **Avatar actions.** An emotion vector (curiosity, shyness, excitement, love,
  stress, sadness, frustration) crossed with an action (sway, peek, spin,
  tease).
- **An environment block.** `environment_change`, `environment_prompt`,
  `ambient_sound_prompt`.
- **Relationship meter deltas.** About +3 to +10 for a compliment and -8 to -14
  for rudeness. The meter runs from 0 to 100 across five named states. The
  state selects the voice style and unlocks behaviour.

Two of the teardown's side findings matter for a local build:

- **The pipeline is ASR to LLM to TTS, not waveform to waveform.** A tag bug
  gave it away. Users heard Ani speak the word "giggles" aloud, because a tone
  instruction reached the TTS model as plain text. The same discussion notes
  that OpenAI's 4o voice mode is still LLM-in-the-middle, with acoustic tokens
  and prosody metadata on both sides of the model.
- **Side data leaks into spoken text.** A tag with the wrong syntax is speech
  in the wrong place. The fix is not a better prompt. It is a contract that
  keeps side data out of the text field.

## 2. Five failure modes to design against

These come from the teardown video and from the failure reports under it. Each
one shaped a decision in Soulgem.

1. **State wipes.** Users lost a meter level to an app update. Local memory is
   the answer: the store is a file and a database that I own.
2. **Transcription loss.** Voice to text to voice discards the prosody in the
   user's voice. A local build narrows the gap with an emotion-capable TTS and
   a better recognizer. It cannot close it yet.
3. **Tag leakage.** The spoken text must carry no stage directions. Side data
   lives in JSON fields, and a separate post-processor never touches the reply
   string.
4. **Latency.** A serial chain of models is slow. Stream by sentence, so that
   TTS starts on sentence one while the LLM writes sentence two.
5. **Blandness.** A system prompt alone is thin. Add a persona file and a
   growing per-user knowledge base, injected into context each turn.

## 3. The local constraint

Ani splits the work between a phone and a provider's cloud. Soulgem removes the
cloud. The client is a browser on the same machine, and every model runs on the
three GPUs here. Four consequences follow.

- **Every stage is a process behind a local endpoint.** I can replace any
  stage with a URL change, not a refactor.
- **The model is a config line.** llama-swap on `:8082` fronts every GGUF, so a
  soul names its model in `config.json`.
- **The body is built offline.** The GLB build reads the game install and the
  mod files. The build is not a runtime step, and the asset trees stay
  gitignored.
- **Latency is a budget, not a hope.** The target is under 1.5 s to first audio.
  Section 5 reports the measured result, which misses that target.

## 4. Module map

| Ani module | Soulgem module | State |
|---|---|---|
| ASR | whisper.cpp Vulkan `:8124`, large-v3-turbo | built |
| Command parser, appearance | text input mode, `viewer.say`, optional camera path | built, camera deferred |
| Context manager | Bun orchestrator `:8471`, `server/companion.js` | built |
| Prompt builder | `persona.md` + `outputFormatDoc()` from `server/protocol.ts` + tier prose + memory recall | built |
| LLM | llama-swap `:8082`, GLM-4.7-Flash, `json_schema` grammar | built |
| Post processor | `server/reply_stream.ts` incremental parser, sentence splitter | built |
| TTS | Qwen3-TTS through `cmd/tts-server`, Vulkan, Q6_K | built |
| Lip sync | Rhubarb per sentence, then a TRI viseme map | built |
| Avatar actions | three.js bone animation, `anims/*.anim` clips | built |
| Vision analyzer | Qwen-VL or SmolVLM on llama-swap | deferred |
| Background gen | local SDXL or Flux on a spare GPU | deferred |
| Music service | `music/dance_N.ogg` tracks, one per dance clip | built, small |
| User profile DB | SQLite plus FTS5, `server/store.ts` | built |
| Asset CDN | local HTTP from the orchestrator | built |
| Environment | equirect panoramas and room scenes, `scenes/<name>/` | built |

## 5. One turn, end to end

```
browser mic  (hold to talk, webm/opus)
  -> WS :8471  {type:'audio'}
  -> whisper.cpp Vulkan :8124            transcript
  -> prompt: persona.md + output format + tier prose + meter + memory recall
  -> llama-swap :8082  GLM-4.7-Flash, json_schema grammar, stream:true
  -> reply_stream.ts: emotion, mood, gesture, then reply text, then bookkeeping
  -> sentence split, then per sentence: TTS :8123 -> wav, Rhubarb -> visemes
  -> WS  speak {seq, sentence, audio, emotion, mood, gesture, meter, tier}
  -> WS  visemes {seq, visemes}          after the audio
  -> client: AudioBufferSourceNode on the AudioContext clock, morph targets
```

Three scheduling rules give the loop its shape.

**Side data streams first.** The grammar emits fields in declaration order.
`protocol.ts` declares `emotion`, `mood` and `gesture` before `reply`, so the
face and the body metadata arrive before the first word of speech. The
bookkeeping fields `meter_delta` and `memory_note` come after, so the turn
applies the meter while TTS is still working on sentence one.

**Every field is required.** This is a llama.cpp detail, learned by a bug. The
grammar pins the order of required properties only. An optional `gesture`
floats in the output and arrives after `reply`, where the streamed metadata
never sees it. The schema now requires all six fields, so the order holds.

**Audio ships before visemes.** TTS returns a complete wav in about 0.28 s per
sentence, and Rhubarb is slower than that on one core. So the `speak` message
carries the audio alone, and a `visemes` message chases it. The jaw moves on
the idle flap until the cues land. Cue times are absolute on the audio clock,
so a late cue track still aligns with the sound.

### Measured numbers

All from a warm server on one R9700, 10 novel sentences, same clone reference.

| Stage | Measure | Source |
|---|---|---|
| TTS, native API | RTF 0.233 (4.29x realtime), TTFA 280 ms | Q6_K, `cmd/tts-server` |
| TTS, over HTTP | RTF 0.274, TTFA 334 ms | same weights |
| LLM | 96 t/s, whole turn 1.2 s | GLM-4.7-Flash, soul prompt |
| Lip sync | RTF 0.79 on one core | Rhubarb, pocketSphinx |
| First audio | 6.1 to 6.5 s, warm | text path, observed |

The budget was 1.5 s to first audio. The measured warm turn is 6.1 to 6.5 s, so
the warm turn misses the target by roughly 5 s.

The arithmetic budget, whisper 200 to 400 ms plus LLM 300 to 600 ms plus TTS
334 ms, gives 0.83 to 1.33 s. It counts no queueing and no lip sync.

Two fixes exist and I have not applied either. The first is a faster recognizer:
`LYDIA_RHUBARB_RECOGNIZER=phonetic` saves about 3 s, and I kept pocketSphinx as
the default because its mouth shapes look better. The second is a short first
sentence, scripted where the soul allows it.

## 6. Contracts

`server/protocol.ts` is the single source of truth for three things: the LLM
reply schema, the morph vocabulary, and the WebSocket message shapes. The server
and the client both import it, and the persona prompt never restates it. The
schema renders into the system prompt as a generated `## Output format` section,
so a change to the schema reaches the prompt with no second edit.

```json
{
  "emotion": "neutral|warm|teasing|amused|concerned|annoyed|proud",
  "mood": {"MoodHappy": 0.0, "MoodSad": 0.0},
  "gesture": "none|idle_switch|wave|salute|laugh|applaud|point|dance",
  "reply": "spoken text only",
  "meter_delta": 0,
  "memory_note": null
}
```

- **`mood`** holds up to seven weights from 0 to 0.7. Morph values overshoot at
  1.0, so the schema caps them.
- **`gesture`** picks a one-shot emote clip. I wrote the enum, so the model
  cannot name a clip that does not exist.
- **`reply`** is the only field that becomes speech. There is no tag syntax to
  leak.
- **`meter_delta`** ranges from -14 to +10, matching the Ani scale.
- **`memory_note`** is null on almost every turn. The field guidance forbids
  exchange summaries and repeated notes, which took the junk rate from 3 of 6
  to 0 of 6 on a six-turn bench.

A server-side table maps `emotion` to a default `mood`, because the model
usually leaves the mood vector empty. This keeps the face readable when the
model ignores the field.

### WebSocket messages

| Direction | Type | Purpose |
|---|---|---|
| server | `state` | meter, tier, lighting, scene and spawn on connect |
| server | `transcript` | ASR result |
| server | `speak` | one sentence: audio, face metadata, gesture, meter |
| server | `visemes` | the lip sync track for a sent `speak` |
| server | `speak_end` | end of turn |
| server | `soul` | the active soul changed, reload the body |
| client | `text`, `audio` | one turn from keyboard or microphone |
| client | `interrupt` | barge in and cancel the rest of the turn |
| client | `switch_soul` | change the active soul pack |

Barge-in cancels the turn on both sides. The client stops the source and
flushes its queue. The server cancels the sentence loop through a token per
socket. Any new turn fires the same path.

## 7. The body

The avatar is the part a local build gets from files I already have, and it is
the part that took the most work. Everything below builds offline with Go
commands, and the output is checked by hash.

1. **Skinned GLB.** `internal/nif` parses LE and SSE NIF files. It reads the
   bone hierarchy from `skeleton_female.nif` and the weights from `NiSkinData`,
   and emits glTF joints and inverse bind matrices. The result is 154 joints and
   9 skinned meshes, so a bone can move at runtime without a re-export.
2. **Face morphs.** The game ships FaceGen `.tri` files with per-vertex deltas
   for the exact head mesh. `internal/tri` reads them: 16 visemes, blinks,
   brows, squints and 7 moods, as glTF morph targets. These are the game's own
   lip sync data, not generated.
3. **Animation.** `cmd/hkx-anim` decodes SSE Havok spline-compressed clips
   directly, including the 40-bit and 48-bit quaternion formats. `--loop` trims
   a clip to one repeating loop. The clip name selects its behaviour:
   `gesture_*` is a one-shot emote, `talk_*` is speech body language, `dance_*`
   is a dance and its music track, `walk_forward` is the wander cycle, and
   anything else joins the idle rotation. The index rebuilds with `--reindex`.
4. **Clothes and bodies.** One Go config per character in
   `internal/character/`. Each character owns a `DataRoots` tree that shadows
   the game install, so an outfit can come straight from mod staging. Optional
   capability is off unless the config enables it: `skeleton`, `texture_bsas`,
   per-mesh shape skips, and texture matching for the skin lift.
5. **Rooms.** `scenes/<name>/` holds a GLB and a JSON sidecar. The sidecar
   carries point lights, and the client drops the studio rig to room mode. A
   navmesh decides where she can spawn and where she can wander. She snaps to
   the floor each frame, and the wander layer walks her to a new spot every
   minute or so.
6. **Verification.** `go run ./cmd/build-glb --verify` rebuilds every character
   to a scratch file and fails if any hash moved. `--freeze <name>` blesses a
   deliberate look change. No builder change lands without that check.

A GLB builder that cannot move a hash is a builder I trust. This is why the
pipeline is Go and why the hashes are committed.

## 8. Memory and regard

The memory store is cortex-lite, per soul, on `bun:sqlite`. It has three parts.

- **Typed notes in SQLite with FTS5.** Types are identity, relationship,
  preference, event and insight. Each note carries an emotion and an intensity
  column, so the turn's `emotion` field gives somatic markers for free.
- **Hybrid recall per turn.** FTS and a MiniLM vector search through llama-swap
  fuse by reciprocal rank, and the top three to five notes join the prompt. A
  second read path is always on: a bulletin of about 300 words carries the
  consolidated picture into every turn.
- **Consolidation when idle.** After 60 s of session idle, one run multiplies
  the weight of old, untouched, low-intensity notes by a decay factor. The run
  then dedupes and merges notes, backfills embeddings, and regenerates the
  bulletin with the resident local model.

Three rules survive from an earlier look at a bigger design. Identity and
relationship notes never decay. Intensity 4 or higher never decays. Access
resets decay, so a note that comes back to the surface stays alive.

The meter is 0 to 100 with four tiers per soul, written as prose in
`config.json`. Lydia's go from wary to neutral to warm to devoted. The tier
prose sits in the system prompt, so the tier shapes the writing tone directly.
It also shows in the UI.

I did not build two of Ani's meter features and I dropped one.
Tier-conditioned TTS delivery waits on an emotion-capable TTS. Tier-gated
behaviour unlocks are a game mechanic, and I chose not to copy them.

## 9. Souls

A soul pack is a directory under `souls/<name>/`:

```
souls/<name>/
  persona.md      character sheet
  config.json     model, kwargs, voice ref, body, meter, tiers, lighting, scene, spawn
  voice_ref.wav   TTS clone reference
  memory/         this soul's SQLite store and state
```

The server owns one active soul object that holds the config, the persona, the
store, the body path and the voice reference. A selector in the browser lists
`souls/*/config.json` and sends `switch_soul` over the WebSocket. The switch
rejects while a turn is in flight, opens the new soul, clears the per-socket
history, and broadcasts a fresh `state` and a `soul` message with a
cache-busted body URL. The client reloads the GLB and re-applies the lighting.

No stage needs a restart, because every seam was already a seam. The store is
one module, the voice is a stage behind a URL, the body is a file path, and the
model is a config line.

## 10. Build history

- **P0 and P1, 2026-07-26. Skinning and face.**
  The GLB export gained real skinning and 34 morph targets. Gotcha: the glTF
  loader sanitizes bone names, so runtime code must use the sanitized form
  (`NPC Head [Head]` becomes `NPC_Head_Head`).
- **P2 and the TTS sidequest, 2026-07-27. The plan was backwards.**
  The plan assumed a port to ROCm with hipGraph. Measurement killed that path.
  The PyTorch TTS ran at RTF 1.4, and the bottleneck was not the talker but the
  codec decoder: 91% of wall time, and superlinear, 0.018 s per frame at 8
  frames against 0.49 s per frame at 61 frames. Vulkan `qwentts.cpp` decodes in
  bounded chunks and won by 19x. A later correction: the RTF 0.315 figure came
  from a differencing error, and 0.358 is the real number for F32. Quantization
  to Q6_K gave RTF 0.233, smaller and faster than F32, and an A/B by ear found
  no difference.
- **P3, 2026-07-27. Lip sync and face.**
  Rhubarb runs per sentence, the Preston-Blair shapes map to TRI visemes, and
  the clip plays on the `AudioContext` clock with a 60 ms lead. Gotcha:
  `MIOPEN_FIND_MODE=FAST` cut TTS RTF from 5.5 to 1.4 on novel text, because
  the default find mode re-searched convolution solutions for each new sentence
  length.
- **P4, 2026-07-27. Memory and meter.**
  A JSONL memory and a meter in `state.json` proved durable across a restart.
  The JSONL file later migrated into cortex-lite.
- **P5, 2026-07-27. Streaming, gestures and a model bake-off.**
  Sentence-chunked streaming moved warm first audio from 8 to 11 s down to about
  6.5 s. One-shots came from vanilla HKX clips. A six-turn bench over five
  models put GLM-4.7-Flash first on speed and voice. Gotcha: bare GLM spends the
  whole budget on reasoning and returns empty content, so GLM needs
  `enable_thinking: false`. The uncensored variant lost on quality in live
  use. Phonetic Rhubarb got tried and reverted for mouth quality. The scheduler
  fix that stuck was concurrency: 8 concurrent Rhubarb runs cost 15% more than
  one, so each sentence runs its TTS and lip sync in parallel and the sends
  stay ordered.
- **The soul refactor, 2026-07-27.**
  The server moved from module-level singletons to one soul object, added
  `/souls`, and added `switch_soul`. The riskiest step went first, with the old
  single-soul flow as its own test.
- **After the phases.**
  Binary `.anim` clips with staged loading. Hybrid memory with MiniLM vectors.
  Rooms with navmesh, spawn, and wander. WebXR with a separate Chrome instance,
  because the immersive runtime needs the OpenXR flag and SteamVR. A screen
  capture path that records the tab, her voice and the microphone.

## 11. Open problems

- **Voice provenance.** I cloned Lydia's voice from a game voice actor's
  dialogue. It is fine as a private experiment and not shareable. Every new
  soul needs a voice answer: synthetic, recorded, or licensed. This is the
  sharpest legal and ethical edge in the project.
- **The public demo needs a legal body.** The repo holds a pipeline, but the
  rendered character and the animations are game-derived. The owned path is
  VRoid Studio to VRM for the body, plus a synthetic voice. That path needs the
  viseme map to move from code into per-soul config.
- **Reasoning knobs are folklore.** Each model family wants a different flag:
  `enable_thinking` for Gemma and GLM, `reasoning_effort` for gpt-oss. Nothing
  validates the flag, and a wrong one shows up as empty replies or 75 s turns.
- **Meter calibration varies by model.** Gemma gives +3 where GLM gives +8 for
  the same praise. A soul that changes model inherits a meter from another
  scale.
- **Cold model loads.** llama-swap pays a load on the first turn after idle.
  The stack warms the soul's model at launch to hide it, and a long idle still
  costs a slow greeting.
- **ASR discards prosody.** Whisper returns flat text. Emotion in the user's
  voice is invisible. Voxtral-Mini and Qwen3-Omni remain the upgrade path.
- **One manual build step.** `index.html` loads `bundle.js`. A forgotten
  `bun run build` silently runs old client code.
- **Fork skew in the TTS native layer.** Three repositories disagree on the C
  ABI version. The working pair is the `andimarafioti/qwentts.cpp` fork at
  b7d601f with the `qwentts-cpp-python` 0.3.1 wrapper, called through the direct
  `QwenTTS` API. The TTS project's README pins both revisions. Do not upgrade
  either side alone.
- **Emotive TTS is blocked.** Qwen3-TTS exposes no emotion conditioning on the
  GGML path, so tier and emotion do not colour the voice yet.
