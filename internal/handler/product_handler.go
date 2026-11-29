package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ttswe128/gin-backend/internal/dto"
)

type ProductService interface {
	GetByID(ctx context.Context, id uuid.UUID) (dto.ProductResponse, error)
	GetAll(ctx context.Context, page, size int) (dto.PagedResponse[dto.ProductResponse], error)
	GetByCategoryID(ctx context.Context, categoryID uuid.UUID, page, size int) (dto.PagedResponse[dto.CategoryProductResponse], error)
	Create(ctx context.Context, req dto.ProductRequest) (dto.ProductResponse, error)
	Update(ctx context.Context, id uuid.UUID, req dto.ProductRequest) (dto.ProductResponse, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type ProductHandler struct {
	products ProductService
}

func NewProductHandler(s ProductService) *ProductHandler {
	return &ProductHandler{products: s}
}

func (h *ProductHandler) GetProduct(c *gin.Context) {
	id, err := pathUUID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}
	resp, err := h.products.GetByID(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *ProductHandler) ListProducts(c *gin.Context) {
	page, size, err := pagination(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	resp, err := h.products.GetAll(c.Request.Context(), page, size)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *ProductHandler) CreateProduct(c *gin.Context) {
	req, err := bindProductRequest(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	created, err := h.products.Create(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.Header("Location", "/api/products/"+created.ID.String())
	c.JSON(http.StatusCreated, created)
}

func (h *ProductHandler) UpdateProduct(c *gin.Context) {
	id, err := pathUUID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}
	req, err := bindProductRequest(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	resp, err := h.products.Update(c.Request.Context(), id, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *ProductHandler) DeleteProduct(c *gin.Context) {
	id, err := pathUUID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}
	if err := h.products.Delete(c.Request.Context(), id); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}
