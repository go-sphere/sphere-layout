package formfile

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-sphere/httpx"
	"github.com/go-sphere/httpx/stdx"
)

func TestBind(t *testing.T) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("caption", "hi"); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("avatar", "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("content")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	ctx := stdx.FromStd(httptest.NewRecorder(), req)

	file, err := Bind(ctx, "avatar")
	if err != nil {
		t.Fatal(err)
	}
	if file.GetFilename() != "a.txt" || file.GetContentType() != "application/octet-stream" || string(file.GetContent()) != "content" {
		t.Errorf("file = %v", file)
	}
	for _, name := range []string{"caption", "missing"} {
		if file, err := Bind(ctx, name); file != nil || err != nil {
			t.Errorf("%s: got %v, %v, want no file and no error", name, file, err)
		}
	}
}

func TestBindNotMultipart(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	_, err := Bind(stdx.FromStd(httptest.NewRecorder(), req), "avatar")
	if statusErr, ok := errors.AsType[httpx.StatusError](err); !ok || statusErr.GetStatus() != http.StatusBadRequest {
		t.Errorf("err = %v, want a 400", err)
	}
}
