package httputil

import (
	"errors"
	"mime/multipart"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
)

func OpenProfileImage(
	w http.ResponseWriter,
	r *http.Request,
	field string,
) (multipart.File, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, profileimage.MaxSize+(1<<20))

	keepMultipartForm := false
	defer func() {
		if !keepMultipartForm && r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	file, header, err := r.FormFile(field)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			WriteError(
				w,
				http.StatusRequestEntityTooLarge,
				"image is too large",
			)
		} else {
			WriteError(
				w,
				http.StatusBadRequest,
				"invalid image upload",
			)
		}
		return nil, "", false
	}

	if header.Size > profileimage.MaxSize {
		_ = file.Close()
		WriteError(
			w,
			http.StatusRequestEntityTooLarge,
			"image is too large",
		)
		return nil, "", false
	}

	if header.Size == 0 {
		_ = file.Close()
		WriteError(
			w,
			http.StatusBadRequest,
			"image is empty",
		)
		return nil, "", false
	}

	contentType, err := profileimage.DetectContentType(file)
	if err != nil {
		_ = file.Close()

		switch {
		case errors.Is(err, profileimage.ErrEmptyImage):
			WriteError(
				w,
				http.StatusBadRequest,
				"image is empty",
			)

		case errors.Is(err, profileimage.ErrUnsupportedImageType):
			WriteError(
				w,
				http.StatusUnsupportedMediaType,
				"unsupported image format",
			)

		default:
			WriteError(
				w,
				http.StatusInternalServerError,
				"failed to validate image",
			)
		}

		return nil, "", false
	}

	keepMultipartForm = true
	return file, contentType, true
}
