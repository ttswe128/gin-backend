package repository

import (
	"context"

	"github.com/google/uuid"
)

type CategoryRepository struct{}

func NewCategoryRepository() *CategoryRepository { return &CategoryRepository{} }

func (CategoryRepository) Exists(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	var n int64
	err := db.QueryRow(ctx, `select count(*) from categories c1_0 where c1_0.id=$1`, id).Scan(&n)
	return n > 0, err
}
