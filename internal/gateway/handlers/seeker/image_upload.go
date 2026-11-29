package seeker

import (
	"errors"
	"mime/multipart"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
)

const maxProfileImageSize int64 = 10 << 20

func openProfileImage(
	w http.ResponseWriter,
	r *http.Request,
	field string,
) (multipart.File, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxProfileImageSize+(1<<20))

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
			httputil.WriteError(
				w,
				http.StatusRequestEntityTooLarge,
				"image is too large",
			)
		} else {
			httputil.WriteError(
				w,
				http.StatusBadRequest,
				"invalid image upload",
			)
		}
		return nil, "", false
	}

	if header.Size > maxProfileImageSize {
		_ = file.Close()
		httputil.WriteError(
			w,
			http.StatusRequestEntityTooLarge,
			"image is too large",
		)
		return nil, "", false
	}

	if header.Size == 0 {
		_ = file.Close()
		httputil.WriteError(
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
			httputil.WriteError(
				w,
				http.StatusBadRequest,
				"image is empty",
			)

		case errors.Is(err, profileimage.ErrUnsupportedImageType):
			httputil.WriteError(
				w,
				http.StatusUnsupportedMediaType,
				"unsupported image format",
			)

		default:
			httputil.WriteError(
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
