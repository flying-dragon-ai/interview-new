/**
 * data/avatarModelMap.ts —— 卡片 → 3D 模型 的解析层
 *
 * 选择卡片（面试官 / 群面伙伴）要显示角色形象，形象来源是 data/avatarModels.ts 里
 * 的 13 个文生 3D 模型。约定：**形象 preset_id 与模型 id 同源**，所以解析就是查表。
 *
 * - 角色卡：`card.avatar.preset_id` 直接就是模型 id（12 张卡各占一个，不重复）
 * - 面试官卡：`card.avatar` 已对齐成 preset id（visionary_01 / legend_01 / …）
 * - 主持卡：`HOST_CARD.avatar.preset_id === 'host_01'`
 *
 * 缩略图由 scripts/gen-avatar-thumbs.mjs 从 GLB 渲染，产物提交在 public/avatars/3d/thumbs/。
 * 卡片只引 PNG，运行时不加载 three；要看可旋转的完整模型走检视台 iframe。
 */

import { AVATAR_MODELS } from './avatarModels.ts';
import type { InterviewerCard, RoleCard } from '../types';

/** 卡片缩略图路径 */
export function avatarThumbUrl(modelId: string): string {
  return `/avatars/3d/thumbs/${modelId}.png`;
}

/** 3D 检视台地址（public/avatars/3d/viewer.html，支持 ?id= 单角色） */
export function avatarViewerUrl(modelId: string): string {
  return `/avatars/3d/viewer.html?id=${encodeURIComponent(modelId)}`;
}

/** 模型 id 是否存在 */
export function hasAvatarModel(modelId: string | undefined | null): modelId is string {
  return Boolean(modelId) && Object.prototype.hasOwnProperty.call(AVATAR_MODELS, modelId as string);
}

/** 角色卡 → 模型 id；没有对应模型时返回 undefined（卡片退回首字占位） */
export function modelIdForRoleCard(card: Pick<RoleCard, 'avatar'> | null | undefined): string | undefined {
  const preset = card?.avatar?.preset_id;
  return hasAvatarModel(preset) ? preset : undefined;
}

/** 面试官卡 → 模型 id */
export function modelIdForInterviewer(card: Pick<InterviewerCard, 'avatar'> | null | undefined): string | undefined {
  const preset = card?.avatar;
  return hasAvatarModel(preset) ? preset : undefined;
}
