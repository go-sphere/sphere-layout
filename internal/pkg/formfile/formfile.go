// Package formfile reads uploaded files into request messages. buf.gen.yaml names
// Bind as the field_binder of upload.v1.File for protoc-gen-sphere.
//
// The generated api packages import this one, so it must import none of them but
// upload/v1.
package formfile

import (
	"io"

	"github.com/go-sphere/httpx"
	uploadv1 "github.com/go-sphere/sphere-layout/api/upload/v1"
)

// Bind reads the first file of the form field name into memory; max_body_bytes
// of the server bounds its size. It returns nil when there is no such file:
// whether one is required is a buf.validate rule of the request.
func Bind(ctx httpx.Context, name string) (*uploadv1.File, error) {
	form, err := ctx.MultipartForm()
	if err != nil {
		return nil, err
	}
	files := form.File[name]
	if len(files) == 0 {
		return nil, nil
	}
	file, err := files[0].Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	return &uploadv1.File{
		Filename:    files[0].Filename,
		ContentType: files[0].Header.Get("Content-Type"),
		Content:     content,
	}, nil
}
