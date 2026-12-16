package web

import (
	"errors"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/media"
)

func (h *Handler) handleAdminMedia(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session) {
	if sub == "/api/media" {
		switch r.Method {
		case http.MethodGet:
			items, err := h.media.List(r.Context())
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "读取媒体列表失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		case http.MethodPost:
			r.Body = http.MaxBytesReader(w, r.Body, media.MaxUploadBytes+64*1024)
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				writeJSONError(w, http.StatusBadRequest, "上传请求格式无效或文件过大")
				return
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "未找到上传文件")
				return
			}
			defer func() { _ = file.Close() }()

			item, err := h.media.Upload(r.Context(), sess.User.ID, header.Filename, file)
			if err != nil {
				switch {
				case errors.Is(err, media.ErrTooLarge):
					writeJSONError(w, http.StatusRequestEntityTooLarge, err.Error())
				case errors.Is(err, media.ErrUnsupportedType):
					writeJSONError(w, http.StatusBadRequest, err.Error())
				default:
					writeJSONError(w, http.StatusInternalServerError, "上传保存失败")
				}
				return
			}
			writeJSON(w, http.StatusCreated, item)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	idStr := strings.TrimPrefix(sub, "/api/media/")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodDelete {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := h.media.Delete(r.Context(), id); err != nil {
		switch {
		case errors.Is(err, media.ErrNotFound):
			writeJSONError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, media.ErrInUse):
			writeJSONError(w, http.StatusConflict, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, "删除媒体失败")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) servePublicMedia(w http.ResponseWriter, r *http.Request, settings SiteSettings, isOwner bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/media/")
	if strings.Contains(idStr, "/") {
		h.serveNotFound(w, r, settings)
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		h.serveNotFound(w, r, settings)
		return
	}

	var unlockTokens []string
	for _, ck := range r.Cookies() {
		if strings.HasPrefix(ck.Name, "wolves_unlock_") && ck.Value != "" {
			unlockTokens = append(unlockTokens, ck.Value)
		}
	}

	item, allowed, err := h.media.CanRead(r.Context(), id, isOwner, unlockTokens)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !allowed {
		setNoStore(w)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	f, err := os.Open(h.media.FilePath(item))
	if err != nil {
		setNoStore(w)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer func() { _ = f.Close() }()

	stat, err := f.Stat()
	if err != nil {
		setNoStore(w)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	setNoStore(w)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", item.MimeType)
	if item.Kind != "image" {
		if disp := mime.FormatMediaType("attachment", map[string]string{"filename": item.OriginalName}); disp != "" {
			w.Header().Set("Content-Disposition", disp)
		} else {
			w.Header().Set("Content-Disposition", "attachment")
		}
	}
	http.ServeContent(w, r, item.OriginalName, stat.ModTime(), f)
}
