package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/ttswe128/gin-backend/internal/apperror"
	"github.com/ttswe128/gin-backend/internal/dto"
)

const (
	defaultPage = 1
	defaultSize = 50
	maxSize     = 200
)

func pathUUID(c *gin.Context, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		return uuid.Nil, &apperror.TypeMismatchError{Param: name}
	}
	return id, nil
}

func queryInt(c *gin.Context, name string, def int) (int, error) {
	raw := c.Query(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, &apperror.TypeMismatchError{Param: name}
	}
	return v, nil
}

func pagination(c *gin.Context) (page, size int, err error) {
	if page, err = queryInt(c, "page", defaultPage); err != nil {
		return 0, 0, err
	}
	if size, err = queryInt(c, "size", defaultSize); err != nil {
		return 0, 0, err
	}
	errs := map[string]string{}
	if page < 1 {
		errs["page"] = "must be greater than or equal to 1"
	}
	if size < 1 {
		errs["size"] = "must be greater than or equal to 1"
	} else if size > maxSize {
		errs["size"] = "must be less than or equal to " + strconv.Itoa(maxSize)
	}
	if len(errs) > 0 {
		return 0, 0, &apperror.ValidationError{Errors: errs}
	}
	return page, size, nil
}

// bindProductRequest decodes and validates a JSON ProductRequest body.
func bindProductRequest(c *gin.Context) (dto.ProductRequest, error) {
	var req dto.ProductRequest
	if ct := c.ContentType(); ct != gin.MIMEJSON {
		return req, &apperror.HTTPError{
			Status: http.StatusUnsupportedMediaType, Title: "Unsupported Media Type",
			Detail: "Content-Type '" + ct + "' is not supported.",
		}
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		var verrs validator.ValidationErrors
		if !errors.As(err, &verrs) {
			return req, &apperror.UnreadableBodyError{Cause: err}
		}
		out := &apperror.ValidationError{Errors: map[string]string{}}
		for _, fe := range verrs {
			if _, seen := out.Errors[fe.Field()]; !seen { // first message per field
				out.Errors[fe.Field()] = dto.ValidationMessages[fe.Field()+"."+fe.Tag()]
			}
		}
		return req, out
	}
	return req, nil
}
