package dto

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func failingFields(t *testing.T, body string) []string {
	t.Helper()
	v := validator.New()
	v.SetTagName("binding")
	require.NoError(t, RegisterValidations(v))
	var req ProductRequest
	require.NoError(t, json.Unmarshal([]byte(body), &req))
	err := v.Struct(&req)
	if err == nil {
		return nil
	}
	var out []string
	for _, fe := range err.(validator.ValidationErrors) {
		key := fe.Field() + "." + fe.Tag()
		require.Contains(t, ValidationMessages, key)
		out = append(out, key)
	}
	return out
}

const cat = `"categoryId":"379c0f89-7db0-fa7e-004f-65f52cce2e75"`

func TestProductRequestValidation(t *testing.T) {
	cases := map[string]struct {
		body string
		want []string
	}{
		"valid":             {`{` + cat + `,"name":"x","price":129.99,"quantity":40}`, nil},
		"all missing":       {`{}`, []string{"categoryId.required", "name.notblank", "price.required", "quantity.required"}},
		"blank name":        {`{` + cat + `,"name":"  \t ","price":1,"quantity":1}`, []string{"name.notblank"}},
		"negative":          {`{` + cat + `,"name":"x","price":-1,"quantity":-1}`, []string{"price.nonnegative", "quantity.min"}},
		"zero ok":           {`{` + cat + `,"name":"x","price":0.00,"quantity":0}`, nil},
		"three decimals":    {`{` + cat + `,"name":"x","price":1.234,"quantity":1}`, []string{"price.money"}},
		"eleven int digits": {`{` + cat + `,"name":"x","price":12345678901,"quantity":1}`, []string{"price.money"}},
		"ten int digits":    {`{` + cat + `,"name":"x","price":9999999999.99,"quantity":1}`, nil},
		"name too long":     {`{` + cat + `,"name":"` + strings.Repeat("a", 256) + `","price":1,"quantity":1}`, []string{"name.max"}},
		"name at limit":     {`{` + cat + `,"name":"` + strings.Repeat("a", 255) + `","price":1,"quantity":1}`, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, failingFields(t, tc.body))
		})
	}
}
