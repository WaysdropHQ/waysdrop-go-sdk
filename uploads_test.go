package waysdrop_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

const mb = 1 << 20

var jpg = []byte("\xff\xd8\xff\xe0 a photo")

func withTail(head []byte, tail string) []byte {
	return append(append([]byte{}, head...), tail...)
}

// ftyp is an ftyp box: size, "ftyp", brand, version, then the compatible brands.
func ftyp(brand string, compatible ...string) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(16+4*len(compatible)))
	out = append(out, "ftyp"+brand+"\x00\x00\x00\x00"+strings.Join(compatible, "")...)
	return append(out, "rest of the file"...)
}

func uploadStub(t *testing.T, urls ...any) *stub {
	t.Helper()
	if len(urls) == 0 {
		urls = []any{"https://cdn.example/1"}
	}
	return newStub(t, 200, ok(obj{"urls": urls}), nil)
}

// sentImages reads the form of an upload: every part of it, in order.
func sentImages(t *testing.T, c recorded) [][]byte {
	t.Helper()
	kind, params, err := mime.ParseMediaType(c.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/form-data" {
		t.Fatalf("Content-Type %q", c.Header.Get("Content-Type"))
	}
	reader := multipart.NewReader(bytes.NewReader(c.Body), params["boundary"])
	var out [][]byte
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if part.FormName() != "files" || part.FileName() != "image" || part.Header.Get("Content-Type") != "application/octet-stream" {
			t.Errorf("part %v", part.Header)
		}
		data, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, data)
	}
}

// parts gives its pieces one Read at a time: the type is only known after the second.
type parts struct{ left [][]byte }

func (p *parts) Read(b []byte) (int, error) {
	if len(p.left) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.left[0])
	p.left[0] = p.left[0][n:]
	if len(p.left[0]) == 0 {
		p.left = p.left[1:]
	}
	return n, nil
}

func TestUploadTakesBytesAReaderAndAPathInOrderWithoutNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ada-obi-passport.jpg")
	if err := os.WriteFile(path, withTail(jpg, "3"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := uploadStub(t, "https://cdn.example/1", obj{"error": "UPLOAD_FAILED"}, "https://cdn.example/3")

	answer, err := s.client(t, "NGN").UploadImages([]waysdrop.ImageFile{
		waysdrop.ImageBytes(withTail(jpg, "1")),
		waysdrop.ImageReader(&parts{[][]byte{jpg[:2], withTail(jpg[2:], "2")}}),
		waysdrop.ImagePath(path),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []waysdrop.UploadedImage{{URL: "https://cdn.example/1"}, {Error: "UPLOAD_FAILED"}, {URL: "https://cdn.example/3"}}
	if !reflect.DeepEqual(answer.URLs, want) {
		t.Errorf("%+v", answer.URLs)
	}
	sent := s.calls[0]
	if sent.Method != "POST" || sent.URI != "/file/bulk-upload?use=delivery" || sent.Header.Get("api-key") != apiKey || sent.Header.Get("Idempotency-Key") != "" {
		t.Errorf("%s %s %v", sent.Method, sent.URI, sent.Header)
	}
	if got := sentImages(t, sent); !reflect.DeepEqual(got, [][]byte{withTail(jpg, "1"), withTail(jpg, "2"), withTail(jpg, "3")}) {
		t.Errorf("%q", got)
	}
	if bytes.Contains(sent.Body, []byte("ada-obi")) {
		t.Error("the file's name was sent")
	}
}

func TestUploadTakesEveryTypeTheAPITakes(t *testing.T) {
	s := uploadStub(t)
	var files []waysdrop.ImageFile
	for _, data := range [][]byte{
		jpg,
		[]byte("\x89PNG\r\n\x1a\n rest"),
		[]byte("GIF87a rest"),
		[]byte("GIF89a rest"),
		[]byte("RIFF\x00\x00\x00\x00WEBPVP8 "),
		ftyp("avif"),
		ftyp("mif1", "miaf", "avif"),
	} {
		files = append(files, waysdrop.ImageBytes(data))
	}
	if _, err := s.client(t, "").UploadImages(files); err != nil {
		t.Fatal(err)
	}
	if n := len(sentImages(t, s.calls[0])); n != 7 {
		t.Errorf("%d images", n)
	}
}

func TestNineMegabytesIsTakenAndOneByteMoreIsNot(t *testing.T) {
	s := uploadStub(t)
	c := s.client(t, "")
	big := make([]byte, 9*mb+1)
	copy(big, jpg)
	if _, err := c.UploadImages([]waysdrop.ImageFile{waysdrop.ImageBytes(big[:9*mb])}); err != nil {
		t.Fatal(err)
	}
	const want = "waysdrop: Image 2 is over 9 MB. Make it smaller. Nothing was sent."
	_, err := c.UploadImages([]waysdrop.ImageFile{waysdrop.ImageBytes(jpg), waysdrop.ImageBytes(big)})
	if err == nil || err.Error() != want || len(s.calls) != 1 {
		t.Fatalf("%v, %d calls", err, len(s.calls))
	}
}

// endless never ends, and counts what was taken from it.
type endless struct{ given int }

func (e *endless) Read(b []byte) (int, error) {
	e.given += len(b)
	return len(b), nil
}

func TestAnEndlessStreamIsNotReadToItsEnd(t *testing.T) {
	s := uploadStub(t)
	stream := &endless{}
	if _, err := s.client(t, "").UploadImages([]waysdrop.ImageFile{waysdrop.ImageReader(stream)}); err == nil {
		t.Fatal("no error")
	}
	if stream.given != 9*mb+1 || len(s.calls) != 0 {
		t.Errorf("read %d bytes, %d calls", stream.given, len(s.calls))
	}
}

func TestWhatTheAPIRefusesIsRefusedBeforeSending(t *testing.T) {
	const (
		heic     = "waysdrop: Image 1 is a HEIC photo (the iPhone format). Turn it into a JPG or PNG. Nothing was sent."
		notImage = "waysdrop: Image 1 is not a JPG, PNG, WebP, GIF or AVIF image. Nothing was sent."
		count    = "waysdrop: files must be a list of 1 to 7 images. Nothing was sent."
		missing  = "waysdrop: Image 1 is missing: use ImageBytes, ImageReader or ImagePath. Nothing was sent."
	)
	one := func(data []byte) []waysdrop.ImageFile { return []waysdrop.ImageFile{waysdrop.ImageBytes(data)} }
	eight := make([]waysdrop.ImageFile, 8)
	for i := range eight {
		eight[i] = waysdrop.ImageBytes(jpg)
	}
	s := uploadStub(t)
	c := s.client(t, "")
	for _, x := range []struct {
		name  string
		files []waysdrop.ImageFile
		want  string
	}{
		{"heic", one(ftyp("heic")), heic},
		{"mif1 with heic", one(ftyp("mif1", "heic")), heic},
		{"mif1 alone", one(ftyp("mif1")), heic},
		{"isom", one(ftyp("isom")), notImage},
		{"pdf", one([]byte("%PDF-1.7 a paper")), notImage},
		{"svg", one([]byte("<svg></svg>")), notImage},
		{"wave", one([]byte("RIFF\x00\x00\x00\x00WAVE")), notImage},
		{"nothing", one(nil), notImage},
		{"no images", []waysdrop.ImageFile{}, count},
		{"nil list", nil, count},
		{"eight images", eight, count},
		{"zero value", []waysdrop.ImageFile{{}}, missing},
		{"nil reader", []waysdrop.ImageFile{waysdrop.ImageReader(nil)}, missing},
	} {
		if _, err := c.UploadImages(x.files); err == nil || err.Error() != x.want {
			t.Errorf("%s: %v", x.name, err)
		}
	}
	_, err := c.UploadImages([]waysdrop.ImageFile{waysdrop.ImagePath(filepath.Join(t.TempDir(), "no.jpg"))})
	if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), "waysdrop: ") {
		t.Errorf("missing path: %v", err)
	}
	if len(s.calls) != 0 {
		t.Errorf("%d calls", len(s.calls))
	}
}

func TestTheAPIsOwnUploadRefusalsAreAnErrorWithOrWithoutACode(t *testing.T) {
	for _, x := range []struct {
		status int
		body   obj
		code   string
	}{
		{413, obj{"statusCode": 413, "message": "File too large"}, ""},
		{415, obj{"statusCode": 415, "message": "HEIC", "details": obj{"code": "UPLOAD_HEIC_UNSUPPORTED"}}, "UPLOAD_HEIC_UNSUPPORTED"},
	} {
		s := newStub(t, x.status, x.body, nil)
		_, err := s.client(t, "").UploadImages([]waysdrop.ImageFile{waysdrop.ImageBytes(jpg)})
		if e := apiErrorOf(t, err); e.StatusCode != x.status || e.Code() != x.code || len(s.calls) != 1 {
			t.Errorf("%d: %+v, %d calls", x.status, e, len(s.calls))
		}
	}
}
