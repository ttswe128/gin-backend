package service

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ttswe128/gin-backend/internal/apperror"
	"github.com/ttswe128/gin-backend/internal/dto"
	"github.com/ttswe128/gin-backend/internal/entity"
	"github.com/ttswe128/gin-backend/internal/repository"
)

var (
	cat1      = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	cat2      = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	prod1     = uuid.MustParse("10000000-0000-0000-0000-000000000001")
	prod2     = uuid.MustParse("10000000-0000-0000-0000-000000000002")
	missingID = uuid.MustParse("99999999-9999-9999-9999-999999999999")
)

type fakeTx struct{}

func (fakeTx) ReadOnly(_ context.Context, fn func(pgx.Tx) error) error  { return fn(nil) }
func (fakeTx) ReadWrite(_ context.Context, fn func(pgx.Tx) error) error { return fn(nil) }

type fakeDB struct {
	categories map[uuid.UUID]string
	products   map[uuid.UUID]entity.Product
	calls      []string
	listArgs   [2]int // limit, offset of the last list call
	total      int64
}

func newFakeDB() *fakeDB {
	return &fakeDB{
		categories: map[uuid.UUID]string{cat1: "Category 1", cat2: "Category 2"},
		products:   map[uuid.UUID]entity.Product{},
	}
}

func (f *fakeDB) Exists(_ context.Context, _ repository.DBTX, id uuid.UUID) (bool, error) {
	f.calls = append(f.calls, "Exists")
	_, ok := f.categories[id]
	return ok, nil
}

func (f *fakeDB) FindByID(_ context.Context, _ repository.DBTX, id uuid.UUID) (entity.Product, error) {
	f.calls = append(f.calls, "FindByID")
	p, ok := f.products[id]
	if !ok {
		return p, repository.ErrNotFound
	}
	return p, nil
}

func (f *fakeDB) sorted() []entity.Product {
	out := make([]entity.Product, 0, len(f.products))
	for _, p := range f.products {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b entity.Product) int { return slices.Compare(a.ID[:], b.ID[:]) })
	return out
}

func (f *fakeDB) List(_ context.Context, _ repository.DBTX, limit, offset int) ([]entity.Product, int64, error) {
	f.calls = append(f.calls, "List")
	f.listArgs = [2]int{limit, offset}
	return f.sorted(), f.total, nil
}

func (f *fakeDB) ListByCategory(_ context.Context, _ repository.DBTX, categoryID uuid.UUID, limit, offset int) ([]entity.ProductWithCategory, int64, error) {
	f.calls = append(f.calls, "ListByCategory")
	f.listArgs = [2]int{limit, offset}
	var out []entity.ProductWithCategory
	for _, p := range f.sorted() {
		if p.CategoryID == categoryID {
			out = append(out, entity.ProductWithCategory{Product: p, CategoryName: f.categories[categoryID]})
		}
	}
	return out, f.total, nil
}

func (f *fakeDB) Insert(_ context.Context, _ repository.DBTX, p entity.Product) error {
	f.calls = append(f.calls, "Insert")
	f.products[p.ID] = p
	return nil
}

func (f *fakeDB) Update(_ context.Context, _ repository.DBTX, p entity.Product) error {
	f.calls = append(f.calls, "Update")
	f.products[p.ID] = p
	return nil
}

func (f *fakeDB) Delete(_ context.Context, _ repository.DBTX, id uuid.UUID) (int64, error) {
	f.calls = append(f.calls, "Delete")
	if _, ok := f.products[id]; !ok {
		return 0, nil
	}
	delete(f.products, id)
	return 1, nil
}

func newService() (*ProductService, *fakeDB) {
	db := newFakeDB()
	return NewProductService(fakeTx{}, db, db), db
}

func sampleProduct(id, categoryID uuid.UUID) entity.Product {
	return entity.Product{ID: id, CategoryID: categoryID, Name: "Product " + id.String(),
		Price: decimal.RequireFromString("19.99"), Quantity: 25}
}

func request(categoryID uuid.UUID, name, price string, quantity int32) dto.ProductRequest {
	p := decimal.RequireFromString(price)
	return dto.ProductRequest{CategoryID: &categoryID, Name: name, Price: &p, Quantity: &quantity}
}

var ctx = context.Background()

func TestGetByIDReturnsProduct(t *testing.T) {
	s, db := newService()
	db.products[prod1] = sampleProduct(prod1, cat2)

	response, err := s.GetByID(ctx, prod1)

	require.NoError(t, err)
	assert.Equal(t, prod1, response.ID)
	assert.Equal(t, cat2, response.CategoryID)
	assert.Equal(t, int32(25), response.Quantity)
}

func TestGetByIDReturnsNotFoundWhenMissing(t *testing.T) {
	s, _ := newService()

	_, err := s.GetByID(ctx, missingID)

	var notFound *apperror.NotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Contains(t, err.Error(), missingID.String())
}

func TestGetAllConvertsOneBasedPage(t *testing.T) {
	s, db := newService()
	db.products[prod1] = sampleProduct(prod1, cat1)
	db.products[prod2] = sampleProduct(prod2, cat1)
	db.total = 120

	response, err := s.GetAll(ctx, 2, 50)

	require.NoError(t, err)
	assert.Equal(t, [2]int{50, 50}, db.listArgs)
	assert.Len(t, response.Items, 2)
	assert.Equal(t, 2, response.Page)
	assert.Equal(t, 50, response.Size)
	assert.Equal(t, int64(120), response.TotalItems)
	assert.Equal(t, 3, response.TotalPages)
}

func TestGetByCategoryIDReturnsJoinedProducts(t *testing.T) {
	s, db := newService()
	db.products[prod1] = sampleProduct(prod1, cat1)
	db.total = 25

	response, err := s.GetByCategoryID(ctx, cat1, 1, 10)

	require.NoError(t, err)
	assert.Equal(t, [2]int{10, 0}, db.listArgs)
	require.Len(t, response.Items, 1)
	assert.Equal(t, cat1, response.Items[0].CategoryID)
	assert.Equal(t, "Category 1", response.Items[0].CategoryName)
	assert.Equal(t, 1, response.Page)
	assert.Equal(t, int64(25), response.TotalItems)
	assert.Equal(t, 3, response.TotalPages)
}

func TestGetByCategoryIDReturnsNotFoundWhenCategoryMissing(t *testing.T) {
	s, db := newService()

	_, err := s.GetByCategoryID(ctx, missingID, 1, 10)

	var notFound *apperror.NotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, []string{"Exists"}, db.calls)
}

func TestCreateInsertsTrimmedProduct(t *testing.T) {
	s, db := newService()

	created, err := s.Create(ctx, request(cat1, "  Mechanical Keyboard ", "129.99", 40))

	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, cat1, created.CategoryID)
	assert.Equal(t, "Mechanical Keyboard", created.Name)
	assert.True(t, created.Price.Equal(decimal.RequireFromString("129.99")))
	assert.Equal(t, int32(40), created.Quantity)
	assert.Equal(t, "Mechanical Keyboard", db.products[created.ID].Name)
}

func TestCreateRejectsUnknownCategoryAsBadRequest(t *testing.T) {
	s, db := newService()

	_, err := s.Create(ctx, request(missingID, "Mouse", "49.99", 10))

	var badRequest *apperror.BadRequestError
	require.ErrorAs(t, err, &badRequest)
	assert.NotContains(t, db.calls, "Insert")
}

func TestUpdateModifiesProduct(t *testing.T) {
	s, db := newService()
	db.products[prod1] = sampleProduct(prod1, cat1)

	updated, err := s.Update(ctx, prod1, request(cat2, "Updated Name", "79.50", 15))

	require.NoError(t, err)
	assert.Equal(t, "Updated Name", updated.Name)
	assert.Equal(t, cat2, updated.CategoryID)
	assert.True(t, updated.Price.Equal(decimal.RequireFromString("79.50")))
	assert.Equal(t, int32(15), updated.Quantity)
	assert.Equal(t, cat2, db.products[prod1].CategoryID)
	assert.Equal(t, []string{"Exists", "FindByID", "Update"}, db.calls)
}

func TestUpdateWithoutChangesSkipsUpdate(t *testing.T) {
	s, db := newService()
	db.products[prod1] = sampleProduct(prod1, cat1)

	_, err := s.Update(ctx, prod1, request(cat1, "Product "+prod1.String(), "19.990", 25))

	require.NoError(t, err)
	assert.Equal(t, []string{"Exists", "FindByID"}, db.calls)
}

func TestUpdateReturnsNotFoundWhenProductMissing(t *testing.T) {
	s, _ := newService()

	_, err := s.Update(ctx, missingID, request(cat1, "Name", "1.00", 1))

	var notFound *apperror.NotFoundError
	require.ErrorAs(t, err, &notFound)
}

func TestUpdateRejectsUnknownCategoryAsBadRequest(t *testing.T) {
	s, _ := newService()

	_, err := s.Update(ctx, prod1, request(missingID, "Name", "1.00", 1))

	var badRequest *apperror.BadRequestError
	require.ErrorAs(t, err, &badRequest)
}

func TestDeleteSucceedsWhenRowDeleted(t *testing.T) {
	s, db := newService()
	db.products[prod1] = sampleProduct(prod1, cat1)

	require.NoError(t, s.Delete(ctx, prod1))

	assert.NotContains(t, db.products, prod1)
}

func TestDeleteReturnsNotFoundWhenNothingDeleted(t *testing.T) {
	s, _ := newService()

	err := s.Delete(ctx, missingID)

	var notFound *apperror.NotFoundError
	require.ErrorAs(t, err, &notFound)
}
