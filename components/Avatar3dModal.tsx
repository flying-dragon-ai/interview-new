import React, { useEffect } from 'react';
import { avatarViewerUrl } from '../data/avatarModelMap';

/**
 * 角色 3D 模型弹窗：内嵌 public/avatars/3d/viewer.html?id=<模型>。
 *
 * 用 iframe 而不是把 three 打进主包：检视台是现成的静态页（OrbitControls + 待机动画），
 * 主应用只在用户主动点开时才付一次 WebGL 上下文，选择页本身零 3D 开销。
 */
export interface Avatar3dModalProps {
  modelId: string;
  name: string;
  onClose: () => void;
}

const Avatar3dModal: React.FC<Avatar3dModalProps> = ({ modelId, name, onClose }) => {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  return (
    <div
      className="glass-modal-backdrop avatar3d-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={`${name} 的 3D 模型`}
      onClick={onClose}
    >
      <div className="glass-modal avatar3d-modal" onClick={(e) => e.stopPropagation()}>
        <header className="avatar3d-head">
          <strong>{name}</strong>
          <span className="avatar3d-hint">拖动旋转 · 滚轮缩放</span>
          <button type="button" className="glass-btn" onClick={onClose}>
            关闭
          </button>
        </header>
        <iframe className="avatar3d-frame" src={avatarViewerUrl(modelId)} title={`${name} 的 3D 模型`} />
      </div>
    </div>
  );
};

export default Avatar3dModal;
