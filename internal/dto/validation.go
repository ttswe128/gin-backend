package dto

import (
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/shopspring/decimal"
)

var ValidationMessages = map[string]string{
	"categoryId.required": "Category ID is required",
	"name.notblank":       "Product name is required",
	"name.max":            "Product name must be at most 255 characters",
	"price.required":      "Price is required",
	"price.nonnegative":   "Price must be non-negative",
	"price.money":         "Price must have at most 10 integer digits and 2 decimal places",
	"quantity.required":   "Quantity is required",
	"quantity.min":        "Quantity must be non-negative",
}

func RegisterValidations(v *validator.Validate) error {
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		return name
	})
	for tag, fn := range map[string]validator.Func{
		"notblank":    notBlank,
		"nonnegative": nonNegative,
		"money":       money,
	} {
		if err := v.RegisterValidation(tag, fn); err != nil {
			return err
		}
	}
	return nil
}

func notBlank(fl validator.FieldLevel) bool {
	return strings.TrimSpace(fl.Field().String()) != ""
}

func nonNegative(fl validator.FieldLevel) bool {
	d, ok := fl.Field().Interface().(decimal.Decimal)
	return ok && !d.IsNegative()
}

var tenBillion = decimal.New(1, 10)

func money(fl validator.FieldLevel) bool {
	d, ok := fl.Field().Interface().(decimal.Decimal)
	return ok && d.Abs().LessThan(tenBillion) && d.Equal(d.Round(2))
}
