// Package exception berisi satu-satunya tipe error aplikasi: AppError.
//
// Aturan pakai:
//   - Service mengembalikan exception.* (BadRequest, NotFound, Conflict, ...) untuk error yang
//     pesannya memang untuk user, atau error mentah dari repository.
//   - Handler cukup `return err`, atau exception.Wrap bila pesannya ditentukan handler.
//   - Global error handler (providers.FiberGlobalConfig) satu-satunya tempat error diubah jadi
//     response, lewat exception.From.
//
// Keamanan: yang dikirim ke client hanya Code & Message (teks yang ditulis di kode). Cause (error
// DB/IO asli) hanya masuk log. Error selain AppError selalu jadi 500 "internal server error".
package exception

import (
	"database/sql"
	"errors"

	"github.com/gofiber/fiber/v2"
)

// InternalServerErrorMessage pesan generik untuk error yang tidak boleh terlihat user.
const InternalServerErrorMessage = "internal server error"

type AppError struct {
	Code    int    // status HTTP
	Message string // aman ditampilkan ke user
	Cause   error  // penyebab asli, hanya untuk log (boleh nil)
}

// Error dipakai untuk log; memuat Cause bila ada. Jangan kirim ke client — pakai Message.
func (e *AppError) Error() string {
	if e.Cause == nil {
		return e.Message
	}
	return e.Message + ": " + e.Cause.Error()
}

func (e *AppError) Unwrap() error { return e.Cause }

// New membuat error dengan status & pesan untuk user.
func New(code int, message string) error {
	return &AppError{Code: code, Message: message}
}

func BadRequest(message string) error   { return New(fiber.StatusBadRequest, message) }
func Unauthorized(message string) error { return New(fiber.StatusUnauthorized, message) }
func Forbidden(message string) error    { return New(fiber.StatusForbidden, message) }
func NotFound(message string) error     { return New(fiber.StatusNotFound, message) }
func Conflict(message string) error     { return New(fiber.StatusConflict, message) }
func UnprocessableEntity(message string) error {
	return New(fiber.StatusUnprocessableEntity, message)
}

// Wrap: user menerima code & message yang diberikan, cause (error asli) dicatat ke log.
func Wrap(cause error, code int, message string) error {
	return &AppError{Code: code, Message: message, Cause: cause}
}

// Internal: 500 "internal server error", cause dicatat ke log.
func Internal(cause error) error {
	return Wrap(cause, fiber.StatusInternalServerError, InternalServerErrorMessage)
}

// WhenNoRows mengembalikan notFound bila err adalah sql.ErrNoRows; error lain (koneksi,
// query, dll) jadi Internal supaya disembunyikan dari user & dicatat ke log.
//
//	exception.WhenNoRows(err, exception.NotFound("regulasi tidak ditemukan"))
func WhenNoRows(err error, notFound error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return notFound
	}
	return Internal(err)
}

// From mengubah error apa pun menjadi AppError untuk response:
//   - *AppError    -> apa adanya
//   - *fiber.Error -> code & message dari Fiber (route tidak ada, body terlalu besar, dll)
//   - error lain   -> 500 "internal server error" (isi error hanya untuk log)
func From(err error) *AppError {
	var ae *AppError
	if errors.As(err, &ae) {
		return ae
	}
	var fe *fiber.Error
	if errors.As(err, &fe) {
		return &AppError{Code: fe.Code, Message: fe.Message}
	}
	return &AppError{Code: fiber.StatusInternalServerError, Message: InternalServerErrorMessage, Cause: err}
}
