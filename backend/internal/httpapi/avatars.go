package httpapi

import (
	"net/http"
	"strconv"

	"interview/backend/internal/data"
	"interview/backend/internal/httpx"
)

// handleAvatars GET 预设形象列表；DELETE 删除已上传形象（预设不可删，C10）。
func (s *Server) handleAvatars(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		industries := []string{}
		seen := map[string]bool{}
		for _, a := range data.AvatarPresets {
			if !seen[a.Industry] {
				seen[a.Industry] = true
				industries = append(industries, a.Industry)
			}
		}
		httpx.JSON(w, 200, map[string]any{
			"presets":    data.AvatarPresets,
			"count":      len(data.AvatarPresets),
			"industries": industries,
		})
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			httpx.Err(w, 400, "缺少 id")
			return
		}
		for _, a := range data.AvatarPresets {
			if a.ID == id {
				httpx.Err(w, 403, "预设形象不可删除")
				return
			}
		}
		var param any = id
		if n, err := strconv.ParseInt(id, 10, 64); err == nil {
			param = n
		}
		if err := s.Store.DeleteAvatar(r.Context(), param); err != nil {
			httpx.JSON(w, 500, map[string]any{"error": "删除失败", "code": "DB_ERROR"})
			return
		}
		httpx.JSON(w, 200, map[string]any{"deleted": id})
	default:
		methodNotAllowed(w)
	}
}
