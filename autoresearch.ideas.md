# 待办优化（延后但有价值）

- [P2] index.html Google Fonts 渲染阻塞外链 → `media="print" onload="this.media='all'"` + noscript 兜底，或自托管 woff2（国内用户白屏时间）。需跑 build 验证。
- [P2] App.finishSimulation 旧报告晚归竞态：runId（useRef 自增）守卫 setReport；restart 使旧 runId 失效。窗口极窄，先记录。
- [P2] RoomStage 输入模式与 voiceService 内部降级失同步：startAsr 失败时 setInputMode 只改 service；应经 onDegraded 回调写 store，mode 由 store 驱动。需真机吊销权限复现后修。
- [P3] transcript.ts 消息 id 同毫秒碰撞（`${sentAt}-user` / `${endedAt}-${cardId}`）：React key 冲突风险极低，可用自增序号。
- [P3] VoiceService.dispose 不清 asrOnPartial/asrOnFinal/speakingListeners（引用悬挂，闭包极小）。
- [P3] db.ts `Number(process.env.DB_POOL_MAX ?? 3)` 环境变量非法值 → NaN 传给 pg。加 Number.isFinite 守卫。
- [P3] api/pay.ts requireAdmin 与 settings authorize 的令牌比较非常数时间（理论时序侧信道）。用 crypto.timingSafeEqual 对齐 stepfun.ts verifyToken 的做法。
- [perf] RoomStage buildRoomView/buildTrajectory 每渲染全量重算：useMemo 按 snapshot.messages 引用缓存（Bubble 已 memo，收益中等）。
- [perf] api/session.ts GET 列表无分页（wallet 场景单用户行数有限，低优先）。
