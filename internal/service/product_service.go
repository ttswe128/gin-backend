package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ttswe128/gin-backend/internal/apperror"
	"github.com/ttswe128/gin-backend/internal/dto"
	"github.com/ttswe128/gin-backend/internal/entity"
	"github.com/ttswe128/gin-backend/internal/repository"
)

type txRunner interface {
	ReadOnly(ctx context.Context, fn func(pgx.Tx) error) error
	ReadWrite(ctx context.Context, fn func(pgx.Tx) error) error
}

type productStore interface {
	FindByID(ctx context.Context, db repository.DBTX, id uuid.UUID) (entity.Product, error)
	List(ctx context.Context, db repository.DBTX, limit, offset int) ([]entity.Product, int64, error)
	ListByCategory(ctx context.Context, db repository.DBTX, categoryID uuid.UUID, limit, offset int) ([]entity.ProductWithCategory, int64, error)
	Insert(ctx context.Context, db repository.DBTX, p entity.Product) error
	Update(ctx context.Context, db repository.DBTX, p entity.Product) error
	Delete(ctx context.Context, db repository.DBTX, id uuid.UUID) (int64, error)
}

type categoryStore interface {
	Exists(ctx context.Context, db repository.DBTX, id uuid.UUID) (bool, error)
}

type ProductService struct {
	tx         txRunner
	products   productStore
	categories categoryStore
}

func NewProductService(tx txRunner, products productStore, categories categoryStore) *ProductService {
	return &ProductService{tx: tx, products: products, categories: categories}
}

func (s *ProductService) GetByID(ctx context.Context, id uuid.UUID) (dto.ProductResponse, error) {
	var p entity.Product
	err := s.tx.ReadOnly(ctx, func(tx pgx.Tx) (err error) {
		p, err = s.findProduct(ctx, tx, id)
		return err
	})
	if err != nil {
		return dto.ProductResponse{}, err
	}
	return dto.NewProductResponse(p), nil
}

func (s *ProductService) GetAll(ctx context.Context, page, size int) (dto.PagedResponse[dto.ProductResponse], error) {
	var (
		products []entity.Product
		total    int64
	)
	err := s.tx.ReadOnly(ctx, func(tx pgx.Tx) (err error) {
		products, total, err = s.products.List(ctx, tx, size, (page-1)*size)
		return err
	})
	if err != nil {
		return dto.PagedResponse[dto.ProductResponse]{}, err
	}
	items := make([]dto.ProductResponse, len(products))
	for i, p := range products {
		items[i] = dto.NewProductResponse(p)
	}
	return dto.NewPagedResponse(items, page, size, total), nil
}

func (s *ProductService) GetByCategoryID(ctx context.Context, categoryID uuid.UUID, page, size int) (dto.PagedResponse[dto.CategoryProductResponse], error) {
	var (
		products []entity.ProductWithCategory
		total    int64
	)
	err := s.tx.ReadOnly(ctx, func(tx pgx.Tx) error {
		exists, err := s.categories.Exists(ctx, tx, categoryID)
		if err != nil {
			return err
		}
		if !exists {
			return apperror.NotFound("Category not found with id: " + categoryID.String())
		}
		products, total, err = s.products.ListByCategory(ctx, tx, categoryID, size, (page-1)*size)
		return err
	})
	if err != nil {
		return dto.PagedResponse[dto.CategoryProductResponse]{}, err
	}
	items := make([]dto.CategoryProductResponse, len(products))
	for i, p := range products {
		items[i] = dto.NewCategoryProductResponse(p)
	}
	return dto.NewPagedResponse(items, page, size, total), nil
}

func (s *ProductService) Create(ctx context.Context, req dto.ProductRequest) (dto.ProductResponse, error) {
	p := entity.Product{
		ID:         uuid.New(),
		CategoryID: *req.CategoryID,
		Name:       strings.TrimSpace(req.Name),
		Price:      *req.Price,
		Quantity:   *req.Quantity,
	}
	err := s.tx.ReadWrite(ctx, func(tx pgx.Tx) error {
		if err := s.requireCategory(ctx, tx, p.CategoryID); err != nil {
			return err
		}
		return s.products.Insert(ctx, tx, p)
	})
	if err != nil {
		return dto.ProductResponse{}, err
	}
	return dto.NewProductResponse(p), nil
}

func (s *ProductService) Update(ctx context.Context, id uuid.UUID, req dto.ProductRequest) (dto.ProductResponse, error) {
	updated := entity.Product{
		ID:         id,
		CategoryID: *req.CategoryID,
		Name:       strings.TrimSpace(req.Name),
		Price:      *req.Price,
		Quantity:   *req.Quantity,
	}
	err := s.tx.ReadWrite(ctx, func(tx pgx.Tx) error {
		if err := s.requireCategory(ctx, tx, updated.CategoryID); err != nil {
			return err
		}
		existing, err := s.findProduct(ctx, tx, id)
		if err != nil {
			return err
		}
		if unchanged(existing, updated) {
			return nil // nothing changed: skip the UPDATE
		}
		return s.products.Update(ctx, tx, updated)
	})
	if err != nil {
		return dto.ProductResponse{}, err
	}
	return dto.NewProductResponse(updated), nil
}

func unchanged(a, b entity.Product) bool {
	return a.CategoryID == b.CategoryID && a.Name == b.Name &&
		a.Price.Equal(b.Price) && a.Quantity == b.Quantity
}

func (s *ProductService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.tx.ReadWrite(ctx, func(tx pgx.Tx) error {
		deleted, err := s.products.Delete(ctx, tx, id)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return apperror.NotFound("Product not found with id: " + id.String())
		}
		return nil
	})
}

func (s *ProductService) findProduct(ctx context.Context, db repository.DBTX, id uuid.UUID) (entity.Product, error) {
	p, err := s.products.FindByID(ctx, db, id)
	if errors.Is(err, repository.ErrNotFound) {
		return p, apperror.NotFound("Product not found with id: " + id.String())
	}
	return p, err
}

func (s *ProductService) requireCategory(ctx context.Context, db repository.DBTX, id uuid.UUID) error {
	exists, err := s.categories.Exists(ctx, db, id)
	if err != nil {
		return err
	}
	if !exists {
		return apperror.BadRequest("Category does not exist: " + id.String())
	}
	return nil
}
