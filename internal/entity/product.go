package entity

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Product struct {
	ID         uuid.UUID
	CategoryID uuid.UUID
	Name       string
	Price      decimal.Decimal
	Quantity   int32
}

type ProductWithCategory struct {
	Product
	CategoryName string
}
