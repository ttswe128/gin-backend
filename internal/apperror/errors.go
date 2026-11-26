package apperror

type NotFoundError struct{ Message string }

func (e *NotFoundError) Error() string { return e.Message }

func NotFound(msg string) error { return &NotFoundError{Message: msg} }

type BadRequestError struct{ Message string }

func (e *BadRequestError) Error() string { return e.Message }

func BadRequest(msg string) error { return &BadRequestError{Message: msg} }

type ValidationError struct{ Errors map[string]string }

func (e *ValidationError) Error() string { return "Validation failed" }

type TypeMismatchError struct{ Param string }

func (e *TypeMismatchError) Error() string { return "Invalid value for parameter '" + e.Param + "'" }

type UnreadableBodyError struct{ Cause error }

func (e *UnreadableBodyError) Error() string { return "Malformed request body" }
func (e *UnreadableBodyError) Unwrap() error { return e.Cause }

type HTTPError struct {
	Status int
	Title  string
	Detail string
}

func (e *HTTPError) Error() string { return e.Detail }
