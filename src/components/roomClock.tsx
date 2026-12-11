import React from 'react';

/**
 * 房间时钟（1 Hz 倒计时）。
 *
 * 为什么单独抽一个 context：房间每秒要刷新倒计时，但除了倒计时本身，
 * 其余内容（字幕、侧边栏、工具条、角色卡）在这一秒里没有任何变化。
 * 把 now 放进 context 后，只有真正读它的组件会重渲，
 * InterviewRoom 整棵树可以 memo 住，不再每秒重建一次。
 *
 * context 的更新会穿透 React.memo 直接通知消费者，这正是这里需要的行为。
 */
const RoomClockContext = React.createContext<number>(0);

export const RoomClockProvider = RoomClockContext.Provider;

/** 当前墙钟（毫秒）。未提供 Provider 时返回 0，组件按「刚开始」渲染。 */
export function useRoomNow(): number {
  const now = React.useContext(RoomClockContext);
  // 没有 Provider（SSR / 单测 / 静态渲染）时退回墙钟：按 0 算会把倒计时算成负数
  return now === 0 ? Date.now() : now;
}

/** 由阶段起点与时长算出剩余毫秒与进度 0-1 */
export function phaseClock(startedAt: number, durationMs: number, now: number): { remainingMs: number; progress: number } {
  const elapsed = now - startedAt;
  const remainingMs = Math.max(0, durationMs - elapsed);
  const progress = durationMs > 0 ? Math.min(1, Math.max(0, elapsed / durationMs)) : 0;
  return { remainingMs, progress };
}
