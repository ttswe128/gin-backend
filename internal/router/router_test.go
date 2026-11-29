package router

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ttswe128/gin-backend/internal/apperror"
	"github.com/ttswe128/gin-backend/internal/dto"
	"github.com/ttswe128/gin-backend/internal/handler"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	decimal.MarshalJSONWithoutQuotes = true
	if err := dto.RegisterValidations(binding.Validator.Engine().(*validator.Validate)); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

var (
	knownID   = uuid.MustParse("42f1e2fa-04bc-46d2-bd22-d11514db6623")
	categoryA = uuid.MustParse("379c0f89-7db0-fa7e-004f-65f52cce2e75")
)

type fakeService struct {
	lastPage, lastSize int
	created            *dto.ProductRequest
}

func (f *fakeService) product() dto.ProductResponse {
	return dto.ProductResponse{ID: knownID, CategoryID: categoryA, Name: "Product 1",
		Price: decimal.RequireFromString("38.13"), Quantity: 17}
}

func (f *fakeService) GetByID(_ context.Context, id uuid.UUID) (dto.ProductResponse, error) {
	if id != knownID {
		return dto.ProductResponse{}, apperror.NotFound("Product not found with id: " + id.String())
	}
	return f.product(), nil
}

func (f *fakeService) GetAll(_ context.Context, page, size int) (dto.PagedResponse[dto.ProductResponse], error) {
	f.lastPage, f.lastSize = page, size
	return dto.NewPagedResponse([]dto.ProductResponse{f.product()}, page, size, 1), nil
}

func (f *fakeService) GetByCategoryID(_ context.Context, id uuid.UUID, page, size int) (dto.PagedResponse[dto.CategoryProductResponse], error) {
	if id != categoryA {
		return dto.PagedResponse[dto.CategoryProductResponse]{}, apperror.NotFound("Category not found with id: " + id.String())
	}
	return dto.NewPagedResponse[dto.CategoryProductResponse](nil, page, size, 0), nil
}

func (f *fakeService) Create(_ context.Context, req dto.ProductRequest) (dto.ProductResponse, error) {
	if *req.CategoryID != categoryA {
		return dto.ProductResponse{}, apperror.BadRequest("Category does not exist: " + req.CategoryID.String())
	}
	f.created = &req
	return f.product(), nil
}

func (f *fakeService) Update(ctx context.Context, id uuid.UUID, _ dto.ProductRequest) (dto.ProductResponse, error) {
	return f.GetByID(ctx, id)
}

func (f *fakeService) Delete(_ context.Context, id uuid.UUID) error {
	if id != knownID {
		return apperror.NotFound("Product not found with id: " + id.String())
	}
	return nil
}

type nopObserver struct{}

func (nopObserver) ObserveRequest(string, string, int, time.Duration) {}

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func newEngine(svc *fakeService, db pinger) *gin.Engine {
	return New(Deps{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Metrics:        nopObserver{},
		MetricsHandler: http.NotFoundHandler(),
		Products:       handler.NewProductHandler(svc),
		Categories:     handler.NewCategoryProductHandler(svc),
		Health:         handler.NewHealthHandler(db),
	})
}

func do(t *testing.T, e *gin.Engine, method, path, contentType, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	var parsed map[string]any
	if w.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &parsed), w.Body.String())
	}
	return w, parsed
}

const validBody = `{"categoryId":"379c0f89-7db0-fa7e-004f-65f52cce2e75","name":" Keyboard ","price":129.99,"quantity":40}`

func TestSuccessResponses(t *testing.T) {
	svc := &fakeService{}
	e := newEngine(svc, pinger{})

	w, body := do(t, e, "GET", "/api/products/"+knownID.String(), "", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 38.13, body["price"])

	w, body = do(t, e, "GET", "/api/products?page=2&size=3", "", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, [2]int{2, 3}, [2]int{svc.lastPage, svc.lastSize})
	assert.Equal(t, float64(2), body["page"])

	_, _ = do(t, e, "GET", "/api/products", "", "")
	assert.Equal(t, [2]int{1, 50}, [2]int{svc.lastPage, svc.lastSize}, "defaults")

	w, body = do(t, e, "GET", "/api/categories/"+categoryA.String()+"/products", "", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, []any{}, body["items"])

	w, _ = do(t, e, "POST", "/api/products", "application/json; charset=utf-8", validBody)
	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "/api/products/"+knownID.String(), w.Header().Get("Location"))
	require.NotNil(t, svc.created)
	assert.Equal(t, " Keyboard ", svc.created.Name, "trimming is the service's job")

	w, _ = do(t, e, "PUT", "/api/products/"+knownID.String(), "application/json", validBody)
	assert.Equal(t, http.StatusOK, w.Code)

	w, _ = do(t, e, "DELETE", "/api/products/"+knownID.String(), "", "")
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Zero(t, w.Body.Len())
}

func TestErrorResponses(t *testing.T) {
	missing := uuid.MustParse("99999999-9999-9999-9999-999999999999").String()
	cases := []struct {
		name, method, path, contentType, body string
		status                                int
		title, detail                         string
		errors                                map[string]any
	}{
		{"not found", "GET", "/api/products/" + missing, "", "", 404, "Resource Not Found", "Product not found with id: " + missing, nil},
		{"bad uuid", "GET", "/api/products/nope", "", "", 400, "Bad Request", "Invalid value for parameter 'id'", nil},
		{"bad page type", "GET", "/api/products?page=abc", "", "", 400, "Bad Request", "Invalid value for parameter 'page'", nil},
		{"page and size out of range", "GET", "/api/products?page=0&size=201", "", "", 400, "Bad Request", "Validation failed",
			map[string]any{"page": "must be greater than or equal to 1", "size": "must be less than or equal to 200"}},
		{"unknown category", "GET", "/api/categories/" + missing + "/products", "", "", 404, "Resource Not Found", "Category not found with id: " + missing, nil},
		{"invalid body", "POST", "/api/products", "application/json", `{"name":"  ","price":-1,"quantity":-1}`, 400, "Bad Request", "Validation failed",
			map[string]any{"categoryId": "Category ID is required", "name": "Product name is required",
				"price": "Price must be non-negative", "quantity": "Quantity must be non-negative"}},
		{"malformed body", "POST", "/api/products", "application/json", `{"categoryId":`, 400, "Bad Request", "Malformed request body", nil},
		{"empty body", "POST", "/api/products", "application/json", ``, 400, "Bad Request", "Malformed request body", nil},
		{"business rule", "POST", "/api/products", "application/json", strings.Replace(validBody, categoryA.String(), missing, 1), 400, "Bad Request", "Category does not exist: " + missing, nil},
		{"unsupported media type", "POST", "/api/products", "text/plain", validBody, 415, "Unsupported Media Type", "Content-Type 'text/plain' is not supported.", nil},
		{"bad id before body", "PUT", "/api/products/zzz", "text/plain", "x", 400, "Bad Request", "Invalid value for parameter 'id'", nil},
		{"delete missing", "DELETE", "/api/products/" + missing, "", "", 404, "Resource Not Found", "Product not found with id: " + missing, nil},
		{"unknown route", "GET", "/api/nope", "", "", 404, "Not Found", "No route for GET /api/nope", nil},
		{"method not allowed", "PATCH", "/api/products/" + knownID.String(), "", "", 405, "Method Not Allowed", "Method PATCH is not allowed for /api/products/" + knownID.String(), nil},
	}
	e := newEngine(&fakeService{}, pinger{})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, body := do(t, e, tc.method, tc.path, tc.contentType, tc.body)
			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, "application/problem+json", w.Header().Get("Content-Type"))
			assert.Equal(t, tc.title, body["title"])
			assert.Equal(t, float64(tc.status), body["status"])
			assert.Equal(t, tc.detail, body["detail"])
			assert.Equal(t, strings.SplitN(tc.path, "?", 2)[0], body["instance"])
			if tc.errors == nil {
				assert.NotContains(t, body, "errors")
			} else {
				assert.Equal(t, tc.errors, body["errors"])
			}
		})
	}
}

func TestHealth(t *testing.T) {
	w, body := do(t, newEngine(&fakeService{}, pinger{}), "GET", "/health", "", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "UP", body["status"])

	w, body = do(t, newEngine(&fakeService{}, pinger{errors.New("down")}), "GET", "/health", "", "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "DOWN", body["status"])

	w, _ = do(t, newEngine(&fakeService{}, pinger{errors.New("down")}), "GET", "/health/readiness", "", "")
	assert.Equal(t, http.StatusOK, w.Code, "readiness does not depend on the database")
}
