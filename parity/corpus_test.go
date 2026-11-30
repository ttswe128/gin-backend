//go:build parity

package parity

import (
	"crypto/md5"
	"encoding/hex"
	"strings"
)

// seedID reproduces the deterministic seed IDs: md5('<prefix>-<i>')::uuid.
func seedID(key string) string {
	sum := md5.Sum([]byte(key))
	h := hex.EncodeToString(sum[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

type request struct {
	Name        string
	Method      string
	Path        string
	ContentType string // "" = no body; "-" = body without Content-Type header
	Body        string
}

const jsonCT = "application/json"

// looseCases are compared on status and title only: both reject the body with 400, but Spring reports a
// JSON null body as unreadable while Gin's binding reports the missing fields.
var looseCases = map[string]bool{"post_null_body": true}

// corpus covers every endpoint's success path and every error class of thesis Table 4.3, plus the
// framework-level responses (404 route, 405, 415) and the edge cases that decide which SQL runs.
// Cases that only probe framework/language internals (Java number scale, Jackson's handling of trailing
// tokens, Spring's trailing-slash and duplicate-parameter rules) are deliberately not included.
// Order matters: writes change state seen by later reads, identically on both backends.
func corpus() []request {
	p1, p2, p3 := seedID("product-1"), seedID("product-2"), seedID("product-3")
	c1, c2 := seedID("category-1"), seedID("category-2")
	const miss = "99999999-9999-9999-9999-999999999999"
	body := func(cat, name, price, qty string) string {
		return `{"categoryId":"` + cat + `","name":"` + name + `","price":` + price + `,"quantity":` + qty + `}`
	}
	return []request{
		{"get_ok", "GET", "/api/products/" + p1, "", ""},
		{"get_404", "GET", "/api/products/" + miss, "", ""},
		{"get_bad_uuid", "GET", "/api/products/not-a-uuid", "", ""},
		{"get_upper_uuid", "GET", "/api/products/" + strings.ToUpper(p1), "", ""},

		{"list_default", "GET", "/api/products", "", ""},
		{"list_p2_s3", "GET", "/api/products?page=2&size=3", "", ""},
		{"list_max_size", "GET", "/api/products?size=200", "", ""},
		{"list_partial_last", "GET", "/api/products?page=2513&size=199", "", ""},
		{"list_beyond", "GET", "/api/products?page=100000&size=50", "", ""},
		{"list_page0", "GET", "/api/products?page=0", "", ""},
		{"list_size201", "GET", "/api/products?size=201", "", ""},
		{"list_both_bad", "GET", "/api/products?page=0&size=0", "", ""},
		{"list_page_abc", "GET", "/api/products?page=abc", "", ""},
		{"list_size_abc_page0", "GET", "/api/products?page=0&size=abc", "", ""},
		{"list_page_empty", "GET", "/api/products?page=&size=", "", ""},
		{"list_page_plus", "GET", "/api/products?page=%2B2&size=2", "", ""},

		{"cat_ok", "GET", "/api/categories/" + c1 + "/products", "", ""},
		{"cat_s3_p2", "GET", "/api/categories/" + c1 + "/products?size=3&page=2", "", ""},
		{"cat_s100", "GET", "/api/categories/" + c1 + "/products?size=100", "", ""},
		{"cat_p2_s30", "GET", "/api/categories/" + c1 + "/products?page=2&size=30", "", ""},
		{"cat_p3_s30", "GET", "/api/categories/" + c1 + "/products?page=3&size=30", "", ""},
		{"cat_404", "GET", "/api/categories/" + miss + "/products", "", ""},
		{"cat_bad_uuid", "GET", "/api/categories/xyz/products", "", ""},
		{"cat_bad_uuid_and_page", "GET", "/api/categories/xyz/products?page=0", "", ""},
		{"cat_404_bad_page", "GET", "/api/categories/" + miss + "/products?page=0", "", ""},

		{"post_ok", "POST", "/api/products", jsonCT, body(c1, "  Mechanical Keyboard ", "129.99", "40")},
		{"post_scale", "POST", "/api/products", jsonCT, body(c1, "Scale", "79.5", "1")},
		{"post_exp", "POST", "/api/products", jsonCT, body(c1, "Exp", "1E+3", "1")},
		{"post_html_chars", "POST", "/api/products", jsonCT, body(c1, "<b>Tom & Jerry</b>", "1.10", "1")},
		{"post_unicode", "POST", "/api/products", jsonCT, body(c1, "Kávé ☕ 😀", "2", "2")},
		{"post_charset_json", "POST", "/api/products", "application/json;charset=UTF-8", body(c2, "Charset", "3", "3")},
		{"post_unknown_field", "POST", "/api/products", jsonCT, `{"categoryId":"` + c1 + `","name":"Extra","price":1,"quantity":1,"foo":1}`},
		{"post_unknown_cat", "POST", "/api/products", jsonCT, body(miss, "Mouse", "49.99", "10")},
		{"post_all_null", "POST", "/api/products", jsonCT, `{}`},
		{"post_blank_name", "POST", "/api/products", jsonCT, body(c1, "   ", "1", "1")},
		{"post_long_name", "POST", "/api/products", jsonCT, body(c1, strings.Repeat("a", 256), "1", "1")},
		{"post_max_name", "POST", "/api/products", jsonCT, body(c1, strings.Repeat("b", 255), "1", "1")},
		{"post_neg", "POST", "/api/products", jsonCT, body(c1, "x", "-1", "-1")},
		{"post_digits", "POST", "/api/products", jsonCT, body(c1, "x", "1.234", "1")},
		{"post_bigint", "POST", "/api/products", jsonCT, body(c1, "x", "12345678901", "1")},
		{"post_qty_overflow", "POST", "/api/products", jsonCT, body(c1, "x", "1", "3000000000")},
		{"post_malformed", "POST", "/api/products", jsonCT, `{"categoryId":`},
		{"post_null_body", "POST", "/api/products", jsonCT, `null`},
		{"post_array_body", "POST", "/api/products", jsonCT, `[]`},
		{"post_empty", "POST", "/api/products", jsonCT, ""},
		{"post_bad_uuid_body", "POST", "/api/products", jsonCT, body("nope", "x", "1", "1")},
		{"post_text", "POST", "/api/products", "text/plain", body(c1, "x", "1", "1")},
		{"post_xml", "POST", "/api/products", "application/xml", body(c1, "x", "1", "1")},
		{"post_text_charset", "POST", "/api/products", "text/plain; charset=utf-8", body(c1, "x", "1", "1")},
		{"post_no_ct", "POST", "/api/products", "-", body(c1, "x", "1", "1")},
		{"post_garbage_ct", "POST", "/api/products", "garbage", body(c1, "x", "1", "1")},

		{"put_ok", "PUT", "/api/products/" + p2, jsonCT, body(c2, "Updated Name", "79.50", "15")},
		{"put_same", "PUT", "/api/products/" + p2, jsonCT, body(c2, "Updated Name", "79.5", "15")},
		{"put_trim_same", "PUT", "/api/products/" + p2, jsonCT, body(c2, " Updated Name ", "7.950e1", "15")},
		{"put_404", "PUT", "/api/products/" + miss, jsonCT, body(c1, "Name", "1.00", "1")},
		{"put_bad_cat_and_404", "PUT", "/api/products/" + miss, jsonCT, body(miss, "Name", "1.00", "1")},
		{"put_invalid", "PUT", "/api/products/" + p2, jsonCT, `{"name":""}`},
		{"put_bad_id_bad_ct", "PUT", "/api/products/zzz", "text/plain", "x"},
		{"get_after_put", "GET", "/api/products/" + p2, "", ""},

		{"del_ok", "DELETE", "/api/products/" + p3, "", ""},
		{"del_404", "DELETE", "/api/products/" + p3, "", ""},
		{"del_bad", "DELETE", "/api/products/zzz", "", ""},
		{"get_after_delete", "GET", "/api/products/" + p3, "", ""},

		{"patch_405", "PATCH", "/api/products/" + p1, jsonCT, `{}`},
		{"del_collection_405", "DELETE", "/api/products", "", ""},
		{"post_item_405", "POST", "/api/products/" + p1, jsonCT, `{}`},
		{"unknown_route", "GET", "/api/nope", "", ""},
		{"unknown_root", "GET", "/nope/deeper", "", ""},
	}
}
