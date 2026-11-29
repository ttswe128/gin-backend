package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ttswe128/gin-backend/internal/entity"
)

type ProductRepository struct{}

func NewProductRepository() *ProductRepository { return &ProductRepository{} }

func (ProductRepository) FindByID(ctx context.Context, db DBTX, id uuid.UUID) (entity.Product, error) {
	var p entity.Product
	err := db.QueryRow(ctx,
		`SELECT id, category_id, name, price, quantity FROM products WHERE id = $1`, id,
	).Scan(&p.ID, &p.CategoryID, &p.Name, &p.Price, &p.Quantity)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (ProductRepository) List(ctx context.Context, db DBTX, limit, offset int) ([]entity.Product, int64, error) {
	rows, err := db.Query(ctx,
		`SELECT id, category_id, name, price, quantity FROM products ORDER BY id LIMIT $1 OFFSET $2`,
		limit, offset)
	if err != nil {
		return nil, 0, err
	}
	products, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entity.Product, error) {
		var p entity.Product
		err := row.Scan(&p.ID, &p.CategoryID, &p.Name, &p.Price, &p.Quantity)
		return p, err
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := total(limit, offset, len(products), func() (n int64, err error) {
		err = db.QueryRow(ctx, `select count(p1_0.id) from products p1_0`).Scan(&n)
		return n, err
	})
	return products, total, err
}

func (ProductRepository) ListByCategory(ctx context.Context, db DBTX, categoryID uuid.UUID, limit, offset int) ([]entity.ProductWithCategory, int64, error) {
	rows, err := db.Query(ctx,
		`SELECT p.id, p.category_id, c.name, p.name, p.price, p.quantity
		   FROM products p JOIN categories c ON c.id = p.category_id
		  WHERE p.category_id = $1
		  ORDER BY p.id LIMIT $2 OFFSET $3`,
		categoryID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	products, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entity.ProductWithCategory, error) {
		var p entity.ProductWithCategory
		err := row.Scan(&p.ID, &p.CategoryID, &p.CategoryName, &p.Name, &p.Price, &p.Quantity)
		return p, err
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := total(limit, offset, len(products), func() (n int64, err error) {
		err = db.QueryRow(ctx, `select count(p1_0.id) from products p1_0 where p1_0.category_id=$1`, categoryID).Scan(&n)
		return n, err
	})
	return products, total, err
}

func (ProductRepository) Insert(ctx context.Context, db DBTX, p entity.Product) error {
	_, err := db.Exec(ctx,
		`INSERT INTO products (id, category_id, name, price, quantity) VALUES ($1, $2, $3, $4, $5)`,
		p.ID, p.CategoryID, p.Name, p.Price, p.Quantity)
	return err
}

func (ProductRepository) Update(ctx context.Context, db DBTX, p entity.Product) error {
	_, err := db.Exec(ctx,
		`UPDATE products SET category_id = $2, name = $3, price = $4, quantity = $5 WHERE id = $1`,
		p.ID, p.CategoryID, p.Name, p.Price, p.Quantity)
	return err
}

func (ProductRepository) Delete(ctx context.Context, db DBTX, id uuid.UUID) (int64, error) {
	tag, err := db.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func total(limit, offset, n int, count func() (int64, error)) (int64, error) {
	if n < limit && (n > 0 || offset == 0) {
		return int64(offset + n), nil
	}
	return count()
}
