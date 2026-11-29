package dto

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/ttswe128/gin-backend/internal/entity"
)

type ProductRequest struct {
	CategoryID *uuid.UUID       `json:"categoryId" binding:"required"`
	Name       string           `json:"name"       binding:"notblank,max=255"`
	Price      *decimal.Decimal `json:"price"      binding:"required,nonnegative,money"`
	Quantity   *int32           `json:"quantity"   binding:"required,min=0"`
}

type ProductResponse struct {
	ID         uuid.UUID       `json:"id"`
	CategoryID uuid.UUID       `json:"categoryId"`
	Name       string          `json:"name"`
	Price      decimal.Decimal `json:"price"`
	Quantity   int32           `json:"quantity"`
}

func NewProductResponse(p entity.Product) ProductResponse {
	return ProductResponse{ID: p.ID, CategoryID: p.CategoryID, Name: p.Name, Price: p.Price, Quantity: p.Quantity}
}

type CategoryProductResponse struct {
	ID           uuid.UUID       `json:"id"`
	CategoryID   uuid.UUID       `json:"categoryId"`
	CategoryName string          `json:"categoryName"`
	Name         string          `json:"name"`
	Price        decimal.Decimal `json:"price"`
	Quantity     int32           `json:"quantity"`
}

func NewCategoryProductResponse(p entity.ProductWithCategory) CategoryProductResponse {
	return CategoryProductResponse{
		ID: p.ID, CategoryID: p.CategoryID, CategoryName: p.CategoryName,
		Name: p.Name, Price: p.Price, Quantity: p.Quantity,
	}
}
