package profileimage

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

const (
	MaxSize           = 10 << 20
	MaxRPCMessageSize = MaxSize + (64 << 10)
)

var (
	ErrEmptyImage           = errors.New("image is empty")
	ErrUnsupportedImageType = errors.New("unsupported image format")
	ErrReadFailed           = errors.New("failed to read image")
	ErrResetFailed          = errors.New("failed to reset image")
)

func DetectContentType(file io.ReadSeeker) (string, error) {
	buf := make([]byte, 512)

	n, err := io.ReadFull(file, buf)
	if err != nil &&
		!errors.Is(err, io.EOF) &&
		!errors.Is(err, io.ErrUnexpectedEOF) {
		return "", fmt.Errorf("%w: %v", ErrReadFailed, err)
	}

	if n == 0 {
		return "", ErrEmptyImage
	}

	contentType := http.DetectContentType(buf[:n])

	_, err = file.Seek(0, io.SeekStart)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrResetFailed, err)
	}

	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
		return contentType, nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedImageType, contentType)
	}
}
