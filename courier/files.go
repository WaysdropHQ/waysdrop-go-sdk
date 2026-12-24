package courier

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"os"
)

// maxFileBytes is the largest image the API takes: 9 MB.
const maxFileBytes = 9 << 20

type fileSource int

const (
	noFile fileSource = iota
	fileFromBytes
	fileFromReader
	fileFromPath
)

// CourierFile is an image to upload: JPG, PNG, WebP or AVIF, up to 9 MB. Make
// one with FileBytes, FileReader or FilePath. A plain string is never taken
// for a path: a path that comes from someone else could read any file on your
// server.
type CourierFile struct {
	source fileSource
	data   []byte
	reader io.Reader
	path   string
}

// FileBytes uploads these bytes.
func FileBytes(data []byte) CourierFile { return CourierFile{source: fileFromBytes, data: data} }

// FileReader uploads what reader gives. It is read once, to its end, when the
// method is called; it is not closed.
func FileReader(reader io.Reader) CourierFile {
	return CourierFile{source: fileFromReader, reader: reader}
}

// FilePath uploads a file on this computer. Never pass a path that comes from
// a user. The file's name is not sent.
func FilePath(path string) CourierFile { return CourierFile{source: fileFromPath, path: path} }

// stoppable makes a long read end when the call is stopped.
type stoppable struct {
	ctx    context.Context
	reader io.Reader
}

func (s stoppable) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.reader.Read(p)
}

// contents is the whole file in memory, so that a retry can send it again. It
// stops reading past 9 MB: an endless stream can't fill the memory.
func (f CourierFile) contents(ctx context.Context, operation string) ([]byte, error) {
	var reader io.Reader
	switch {
	case f.source == fileFromBytes:
		reader = bytes.NewReader(f.data)
	case f.source == fileFromReader && f.reader != nil:
		reader = f.reader
	case f.source == fileFromPath && f.path != "":
		file, err := os.Open(f.path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		reader = file
	default:
		return nil, argumentError("File is missing: use courier.FileBytes, courier.FileReader or courier.FilePath")
	}
	data, err := io.ReadAll(io.LimitReader(stoppable{ctx, reader}, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, &CourierError{
			Code:      CodeUploadTooLarge,
			Message:   "The file is over 9 MB. It was not sent.",
			NextStep:  "Make it smaller and send it again.",
			Operation: operation,
		}
	}
	return data, nil
}

// upload is the body of an upload: the fields, then the file.
type upload struct {
	fields [][2]string
	file   CourierFile
}

// encode makes the form once. The file goes last and without its name, which
// can say something about a person.
func (u *upload) encode(ctx context.Context, operation string) ([]byte, string, error) {
	data, err := u.file.contents(ctx, operation)
	if err != nil {
		return nil, "", err
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, field := range u.fields {
		if err := form.WriteField(field[0], field[1]); err != nil {
			return nil, "", err
		}
	}
	part, err := form.CreateFormFile("file", "image")
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(data); err != nil {
		return nil, "", err
	}
	if err := form.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), form.FormDataContentType(), nil
}
