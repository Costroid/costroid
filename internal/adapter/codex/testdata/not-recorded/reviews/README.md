# Not a recording

Codex 0.180.0 wrote these two rollout files on 2026-12-27, but no provider answered it. `codex exec` ran with `approval_policy="on-request"` and `approvals_reviewer="auto_review"` against a small server on the same machine, which answered in the form of OpenAI's Responses API with token counts of its own. The files keep the fields the reader takes, under synthetic ids.

The thread made two requests, `response-1` and `response-5`. Between them it asked to run three commands outside the sandbox at the same time, and Codex's reviewer answered each: `response-2`, `response-3` and `response-4`. `reviewer.jsonl` is the reviewer's own file. It holds `response-4` alone, because the other two reviews ran in threads that write no file. `rollout.jsonl` is the thread's file, and names all three.

Request `n` was served 50 + `n` uncached input tokens, 1000 × `n` cache reads, 200 + `n` cache writes and 100 + `n` output tokens, 40 + `n` of them reasoning. At the catalog's 2.00, 0.10, 2.50 and 10.00 USD per million for `gpt-6.2-sol`, the five come to 0.0097175 USD.
