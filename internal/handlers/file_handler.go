package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"mime/multipart"

	"github.com/go-chi/chi/v5"

	"github.com/XZaB1/fss/internal/models"
	"github.com/XZaB1/fss/internal/repository"
	"github.com/XZaB1/fss/internal/storage"
)


type FileHandler struct {
	repo    repository.FileRepository
	storage *storage.LocalStorage
}

func NewFileHandler(repo repository.FileRepository, st *storage.LocalStorage) *FileHandler {
	return &FileHandler{repo: repo, storage: st}
}

func (h *FileHandler) Routes(r chi.Router) {
	r.Get("/api/files", h.List)
	r.Post("/api/files", h.Upload)
	r.Get("/api/files/{id}/download", h.Download)
	r.Delete("/api/files", h.Delete)
}

// ---------- GET /api/files ----------

func (h *FileHandler) List(w http.ResponseWriter, r *http.Request) {
	files, err := h.repo.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list files")
		log.Printf("list files: %v", err)
		return
	}
	if files == nil {
		files = []models.FileMeta{} // отдаём [] вместо null
	}
	writeJSON(w, http.StatusOK, files)
}

// ---------- POST /api/files ----------

func (h *FileHandler) Upload(w http.ResponseWriter, r *http.Request) {
	// Ограничим общий размер запроса, чтобы не съесть память.
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32 MB
		writeError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
		return
	}

	fileHeaders := r.MultipartForm.File["files"]
	if len(fileHeaders) == 0 {
		writeError(w, http.StatusBadRequest, "no files in field 'files'")
		return
	}

	created := make([]models.FileMeta, 0, len(fileHeaders))

	for _, fh := range fileHeaders {
		meta, err := h.saveOneFile(r, fh)
		if err != nil {
			log.Printf("upload file %q: %v", fh.Filename, err)
			// Если какой-то файл не удалось сохранить — вернём 500.
			// (Более сложная стратегия — частичный успех — здесь не требуется ТЗ.)
			writeError(w, http.StatusInternalServerError, "failed to save file: "+fh.Filename)
			return
		}
		created = append(created, *meta)
	}

	writeJSON(w, http.StatusCreated, created)
}

// saveOneFile.
func (h *FileHandler) saveOneFile(r *http.Request, fh *multipart.FileHeader) (*models.FileMeta, error) {
	src, err := fh.Open()
	if err != nil {
		return nil, fmt.Errorf("open multipart file: %w", err)
	}
	defer src.Close()

	storedName, size, err := h.storage.Save(src)
	if err != nil {
		return nil, fmt.Errorf("storage save: %w", err)
	}

	meta := &models.FileMeta{
		OriginalFileName: fh.Filename,
		StoredFileName:   storedName,
		FileSize:         size,
		MimeType:         detectMime(fh.Filename, fh.Header.Get("Content-Type")),
	}

	if err := h.repo.Create(r.Context(), meta); err != nil {
		// Если БД упала — удалим уже сохранённый на диск файл, чтобы не мусорить.
		_ = h.storage.Delete(storedName)
		return nil, fmt.Errorf("repo create: %w", err)
	}

	return meta, nil
}
func detectMime(filename, headerType string) string {
	if headerType != "" && headerType != "application/octet-stream" {
		return headerType
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".txt":
		return "text/plain"
	case ".pdf":
		return "application/pdf"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".json":
		return "application/json"
	default:
		return "application/octet-stream"
	}
}

// ---------- GET /api/files/{id}/download ----------

func (h *FileHandler) Download(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	meta, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "file not found")
			return
		}
		log.Printf("get file by id=%d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "failed to get file")
		return
	}

	fullPath := h.storage.Path(meta.StoredFileName)
	f, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "file missing on disk")
			return
		}
		log.Printf("open file %q: %v", fullPath, err)
		writeError(w, http.StatusInternalServerError, "failed to open file")
		return
	}
	defer f.Close()

	// Content-Disposition с оригинальным именем. Кавычки экранируем.
	w.Header().Set("Content-Type", meta.MimeType)
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%q", meta.OriginalFileName))

	// io.Copy отдаёт файл потоком — не грузим целиком в память.
	if _, err := io.Copy(w, f); err != nil {
		log.Printf("stream file: %v", err)
	}
}

// ---------- DELETE /api/files ----------

type deleteRequest struct {
	IDs []int64 `json:"ids"`
}

type deleteResult struct {
	Deleted []int64           `json:"deleted"`
	Errors  map[string]string `json:"errors,omitempty"`
}

func (h *FileHandler) Delete(w http.ResponseWriter, r *http.Request) {

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)) // 1 MB
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}

	ids, err := parseIDs(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(ids) == 0 {
		writeError(w, http.StatusBadRequest, "no ids provided")
		return
	}


	type item struct {
		id   int64
		name string
	}
	var toDelete []item
	result := deleteResult{Errors: map[string]string{}}

	for _, id := range ids {
		meta, err := h.repo.GetByID(r.Context(), id)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				result.Errors[strconv.FormatInt(id, 10)] = "not found"
				continue
			}
			log.Printf("get file id=%d: %v", id, err)
			result.Errors[strconv.FormatInt(id, 10)] = "internal error"
			continue
		}
		toDelete = append(toDelete, item{id: meta.ID, name: meta.StoredFileName})
	}

	if len(toDelete) == 0 {
		writeJSON(w, http.StatusOK, result)
		return
	}


	idsToDelete := make([]int64, len(toDelete))
	for i, it := range toDelete {
		idsToDelete[i] = it.id
	}

	deletedIDs, err := h.repo.DeleteByIDs(r.Context(), idsToDelete)
	if err != nil {
		log.Printf("delete from db: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to delete from db")
		return
	}


	deletedSet := map[int64]struct{}{}
	for _, id := range deletedIDs {
		deletedSet[id] = struct{}{}
	}
	for _, it := range toDelete {
		if _, ok := deletedSet[it.id]; !ok {
			continue
		}
		if err := h.storage.Delete(it.name); err != nil && !os.IsNotExist(err) {
			log.Printf("delete file from disk id=%d: %v", it.id, err)
			result.Errors[strconv.FormatInt(it.id, 10)] = "deleted from db, but disk cleanup failed"
		}
	}

	result.Deleted = deletedIDs
	writeJSON(w, http.StatusOK, result)
}

func parseIDs(body []byte) ([]int64, error) {
	body = []byte(strings.TrimSpace(string(body)))

	// Попытка 1: массив [1,2,3]
	if len(body) > 0 && body[0] == '[' {
		var ids []int64
		if err := json.Unmarshal(body, &ids); err != nil {
			return nil, fmt.Errorf("invalid JSON array of ids")
		}
		return ids, nil
	}

	// 2:  {"ids":[1,2,3]}
	var req deleteRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("invalid JSON body")
	}
	return req.IDs, nil
}


func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}