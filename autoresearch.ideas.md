# 待办优化（延后，需额外前置条件）

- [P2] RoomStage 输入模式与 voiceService 内部降级失同步：startAsr 失败时 setInputMode
  只改 service 自身，RoomStage 的 mode 由 caps 快照派生，不知道已降级。修法是
  onDegraded 回调 → controller 写 store。需真机吊销麦克风权限复现后再动（子代理标可疑）。
- [P3] transcript 落库 speaker/speakerId 冗余字段与 schema 对齐检查（api/message.ts 双写
  形态），迁移期结束后收敛。
- [P3] VoiceService.dispose 不清 asrOnPartial/asrOnFinal/speakingListeners（引用悬挂，
  无可观察行为）。
- [P3] api/session.ts GET 列表无分页（wallet 过滤下单用户行数有限，低优先；改 API 契约
  需要前端同步）。
- [perf] RoomStage buildRoomView/buildTrajectory 每渲染全量重算：useMemo 按
  snapshot.messages 引用缓存（Bubble 已 memo，剩余收益中等）。

## go-sqlite-backend 分支（Go 后端）— 2026-11-26 审计，已全部修复

当前基准（`node --test tests/*.test.ts`）不覆盖 `backend/`，所以这一轮不进 pass 计量；
Go 侧单独用 `go test ./...` 计量（120 → 219 个 Test）。修复明细见
`autoresearch.md` 的「Go 后端审计」一节。仍留在待办里的：

- [P2] 分支无 upstream，未推。`go-sqlite-backend` 只在本地。
- [P3] `cmd/server`（123 行启动/优雅停机接线）无单元测试；`scripts/smoke.sh` 覆盖了
  行为（26 项断言），但没有进程内回归。
- [P3] `internal/llm/jsonstream.go` 的 `parseJSONStringAt`（107 行手写 JSON 扫描器）
  只被 `StringFieldReader` 的间接测试覆盖，没有针对转义/截断边界的直接用例。
- [P3] `internal/webui/dist/index.html` 是提交进仓库的占位页。跑过 `pnpm build` 后
  `git status` 会显示它被改，提交前要 `git checkout --` 还原（README 已注明）。
- [P3] 契约测试锁到 handler 响应的键集合层；与 `api/*.ts` 的**值级**逐字段比对
  （同一输入下两边输出完全相同）仍未做，需要能跑 TS handler 的测试夹具。

已完成项见 autoresearch.md What's Been Tried（Exp1-Exp7 + Go 后端审计）。
