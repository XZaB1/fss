package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/XZaB1/fss/internal/models"
	"github.com/XZaB1/fss/internal/repository"
	"github.com/XZaB1/fss/internal/storage"
	"github.com/go-chi/chi/v5"
)
// mockRepo
type mockRepo struct {
	mu     sync.Mutex
	nextID int64
	files  map[int64]*models.FileMeta
}
func newMockRepo() *mockRepo {
	return &mockRepo{nextID: 1, files: map[int64]*models.FileMeta{}}
}
func (m *mockRepo) List(ctx context.Context) ([]models.FileMeta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]models.FileMeta, 0, len(m.files))
	for _, f := range m.files {
		out = append(out, *f)
	}
	return out, nil
}
func (m *mockRepo) Create(ctx context.Context, meta *models.FileMeta) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	meta.ID = m.nextID
	m.nextID++
	cp := *meta
	m.files[meta.ID] = &cp
	return nil
}
func (m *mockRepo) GetByID(ctx context.Context, id int64) (*models.FileMeta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	cp := *f
	return &cp, nil
}
func (m *mockRepo) DeleteByIDs(ctx context.Context, ids []int64) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var deleted []int64
	for _, id := range ids {
		if _, ok := m.files[id]; ok {
			delete(m.files, id)
			deleted = append(deleted, id)
		}
	}
	return deleted, nil
}
// helper+handler
func newTestHandler(t *testing.T) (*FileHandler, *mockRepo) {
	t.Helper()
	repo := newMockRepo()
	st, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}
	return NewFileHandler(repo, st), repo
}
// helper
func buildUploadRequest(t *testing.T, filename, content string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("files", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write([]byte(content)); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/files", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestUploadAndList(t *testing.T) {
	h, repo := newTestHandler(t)
	// Upload
	rec := httptest.NewRecorder()
	h.Upload(rec, buildUploadRequest(t, "hello.txt", "world"))

	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var created []models.FileMeta
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(created) != 1 || created[0].OriginalFileName != "hello.txt" {
		t.Errorf("unexpected created: %+v", created)
	}
	// List
	rec = httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/files", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var listed []models.FileMeta
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed) != 1 {
		t.Errorf("listed %d files, want 1", len(listed))
	}
	//StoredFileName не должно
	if strings.Contains(rec.Body.String(), "storedFileName") {
		t.Errorf("response leaks stored_file_name: %s", rec.Body.String())
	}
	_ = repo
}
func TestDownload_NotFound(t *testing.T) {
	h, _ := newTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/files/999/download", nil)
	// эмулируем URL-параметр {id} через chi — проще всего использовать реальный роутер
	r := newRouterForTest(h)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
func TestDownload_InvalidID(t *testing.T) {
	h, _ := newTestHandler(t)
	r := newRouterForTest(h)

	req := httptest.NewRequest(http.MethodGet, "/api/files/abc/download", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}
func TestDelete_PartialSuccess(t *testing.T) {
	h, _ := newTestHandler(t)
	r := newRouterForTest(h)
	//файл
	rec := httptest.NewRecorder()
	h.Upload(rec, buildUploadRequest(t, "a.txt", "aaa"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d", rec.Code)
	}
	body := strings.NewReader("[1, 999]")
	req := httptest.NewRequest(http.MethodDelete, "/api/files", body)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Deleted []int64           `json:"deleted"`
		Errors  map[string]string `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(result.Deleted) != 1 || result.Deleted[0] != 1 {
		t.Errorf("deleted = %v, want [1]", result.Deleted)
	}
	if _, ok := result.Errors["999"]; !ok {
		t.Errorf("errors missing key 999: %v", result.Errors)
	}
}
func TestDelete_AcceptsBothFormats(t *testing.T) {
	h, _ := newTestHandler(t)
	r := newRouterForTest(h)

	// массивы и пласты
	req := httptest.NewRequest(http.MethodDelete, "/api/files", strings.NewReader("[1]"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("[1] status = %d", rec.Code)
	}
	// файлик или общее
	req = httptest.NewRequest(http.MethodDelete, "/api/files", strings.NewReader(`{"ids":[2]}`))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf(`{"ids":[2]} status = %d`, rec.Code)
	}



	// мусор?
	req = httptest.NewRequest(http.MethodDelete, "/api/files", strings.NewReader("not-json"))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("garbage status = %d, want 400", rec.Code)
	}
}

func newRouterForTest(h *FileHandler) *chi.Mux {
	r := chi.NewRouter()
	h.Routes(r)
	return r
}