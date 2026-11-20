import React, { useState } from 'react';
import { avatarThumbUrl } from '../data/avatarModelMap';

/**
 * 选择卡片里的角色形象位。
 *
 * 有模型 → 显示 scripts/gen-avatar-thumbs.mjs 从 GLB 渲染出来的透明底 PNG；
 * 没模型 / 图挂了 → 退回姓名首字占位，卡片永远不空。
 *
 * 注意：卡片本体是 <button>，这里不能再嵌按钮；「看 3D」的触发按钮由外层
 * 以兄弟节点绝对定位，见 SetupForm 的 .persona-cell。
 */
export interface Avatar3dThumbProps {
  modelId?: string;
  name: string;
}

const Avatar3dThumb: React.FC<Avatar3dThumbProps> = ({ modelId, name }) => {
  const [failed, setFailed] = useState(false);
  const showImage = Boolean(modelId) && !failed;
  return (
    <span className="persona-media" data-empty={!showImage}>
      {showImage ? (
        <img
          className="persona-thumb"
          src={avatarThumbUrl(modelId as string)}
          alt={`${name} 的 3D 形象`}
          loading="lazy"
          decoding="async"
          draggable={false}
          onError={() => setFailed(true)}
        />
      ) : (
        <span className="persona-avatar" aria-hidden="true">
          {name.slice(0, 1)}
        </span>
      )}
    </span>
  );
};

export default Avatar3dThumb;
