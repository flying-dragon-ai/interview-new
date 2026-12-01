# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Chinese-speaking job seekers preparing for group interviews (无领导小组讨论) and structured panel interviews. They practice in a browser, usually alone, on desktop or mobile, with optional microphone and camera. Most arrive without an account and expect to start immediately.

## Product Purpose

An AI interview simulator that runs a realistic, timed interview room with AI interviewers and AI candidates, then produces a multidimensional evaluation report whose evidence can be traced back to the exact transcript line. Success means the user leaves knowing what to say differently next time, not just a score.

## Positioning

A full-duplex AI group-interview room: one host, three AI candidates, and the user, driven by a timed phase engine with turn-taking and barge-in. The report combines deterministic rule scoring with LLM analysis and keeps every dimension evidence-locatable. Camera analysis runs locally in the browser; raw video never leaves the device.

## Operating Context

- Four states: IDLE setup → PREPARING device check → DISCUSSING interview room → FINISHED report.
- Two formats: LGD (host + three candidates) and Panel (two or three interviewers).
- Voice paths degrade in order: StepFun Realtime full-duplex → Web Speech → text input.
- The camera is optional; without it the visual dimension is explicitly not enabled.
- Transcript and events are persisted only after explicit consent; a missing database downgrades to local mode rather than blocking practice.
- The report can be deleted permanently, with a session-level cascade.
- Configuration has a user-facing LLM/voice surface and a separate admin surface for deployment credentials.

## Capabilities and Constraints

- React 19 + Vite frontend; Go backend; StepFun for ASR/TTS/Realtime; an OpenAI-compatible LLM endpoint.
- No registration or login. The product must remain usable anonymously.
- Chinese UI copy. Desktop and mobile web are both first-class.
- Raw audio/video is never uploaded; only transcript, aggregate visual features, events, and reports are persisted.
- The visual world must not imply medical, surveillance, or recruitment-decision authority.
- Existing screenshots in `screenshots/` are historical evidence, not the current visual authority.

## Brand Commitments

- Product name: LGD Simulator / AI 群面模拟器.
- The voice is direct, practical, and non-hype. It explains what the AI is doing and what the user can do next.
- The product is a practice tool, not a verdict on a person's worth or employability.

## Evidence on Hand

- Twelve fictional role cards and thirteen stylized 3D avatar assets under `src/data/` and `public/avatars/3d/`.
- Real engine behavior for four phases, turn-taking, scoring, evidence location, and degraded voice paths.
- Historical UI captures under `screenshots/`.
- No real customer testimonials, hiring outcomes, benchmark scores, or pricing proof may be fabricated.

## Product Principles

1. Practice feels like a real room, not a form.
2. Every score points back to something the user actually said or did.
3. Degrade honestly: name what is unavailable and keep the session moving.
4. Privacy is visible behavior, not a policy paragraph.
5. The next action is always obvious, even under time pressure.

## Accessibility & Inclusion

No formal standard was established. Preserve semantic structure, keyboard operation, visible focus, readable contrast, reduced-motion behavior, and mobile touch targets.
