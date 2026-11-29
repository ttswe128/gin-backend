package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type CategoryProductHandler struct {
	products ProductService
}

func NewCategoryProductHandler(s ProductService) *CategoryProductHandler {
	return &CategoryProductHandler{products: s}
}

func (h *CategoryProductHandler) ListCategoryProducts(c *gin.Context) {
	id, err := pathUUID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}
	page, size, err := pagination(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	resp, err := h.products.GetByCategoryID(c.Request.Context(), id, page, size)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, resp)
}
