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

已完成项见 autoresearch.md What's Been Tried（Exp1-Exp7）。
