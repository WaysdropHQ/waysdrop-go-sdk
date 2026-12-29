package waysdrop

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
)

const (
	maxImages = 7
	// maxImageBytes is the largest image the API takes: 9 MB.
	maxImageBytes = 9 << 20
	// imageHeaderBytes is how far the server reads for the file's own type.
	imageHeaderBytes = 4096
)

type imageSource int

const (
	noImage imageSource = iota
	imageFromBytes
	imageFromReader
	imageFromPath
)

// ImageFile is an image to upload: JPG, PNG, WebP, GIF or AVIF, up to 9 MB.
// Make one with ImageBytes, ImageReader or ImagePath. A plain string is never
// taken for a path: a path that comes from someone else could read any file on
// your server.
type ImageFile struct {
	source imageSource
	data   []byte
	reader io.Reader
	path   string
}

// ImageBytes uploads these bytes.
func ImageBytes(data []byte) ImageFile { return ImageFile{source: imageFromBytes, data: data} }

// ImageReader uploads what reader gives. It is read once, when UploadImages is
// called; it is not closed.
func ImageReader(reader io.Reader) ImageFile {
	return ImageFile{source: imageFromReader, reader: reader}
}

// ImagePath uploads a file on this computer. Never pass a path that comes from
// a user. The file's name is not sent.
func ImagePath(path string) ImageFile { return ImageFile{source: imageFromPath, path: path} }

// UploadedImage is one uploaded image: URL is its address, or Error says why
// this one could not be saved (send that one again).
type UploadedImage struct {
	URL   string `json:"url,omitempty"`
	Error string `json:"error,omitempty"`
}

// UnmarshalJSON takes both forms of an entry: the address as a text, or an
// object with the error.
func (u *UploadedImage) UnmarshalJSON(data []byte) error {
	*u = UploadedImage{}
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &u.URL)
	}
	type plain UploadedImage
	return json.Unmarshal(data, (*plain)(u))
}

// UploadImagesResponse is the answer of UploadImages.
type UploadImagesResponse struct {
	// URLs has one entry per image, in the order you sent them.
	URLs []UploadedImage `json:"urls"`
}

// formBody is a request body that is not JSON.
type formBody struct {
	data        []byte
	contentType string
}

// UploadImages uploads 1 to 7 photos of packages (POST /file/bulk-upload) and
// gives back an address for each, to use as a package's image.
//
// An image that is over 9 MB, a HEIC photo or not an image is an error before
// anything is sent. The files go without their names, which can say something
// about a person. An address opens for 15 to 30 minutes and can be used on a
// package for 24 hours. One billed call, however many images; many large ones
// can need a longer Options.Timeout.
func (c *Client) UploadImages(files []ImageFile) (UploadImagesResponse, error) {
	body, err := imagesForm(files)
	if err != nil {
		return UploadImagesResponse{}, err
	}
	raw, err := c.request("POST", "/file/bulk-upload", body, "", map[string]string{"use": "delivery"}, nil)
	if err != nil {
		return UploadImagesResponse{}, err
	}
	return decodeValue[UploadImagesResponse](raw)
}

// imagesForm checks the files against what the API takes and makes the form.
// O(bytes), and it never holds more than 7 images of 9 MB.
func imagesForm(files []ImageFile) (formBody, error) {
	if len(files) < 1 || len(files) > maxImages {
		return formBody{}, errors.New("waysdrop: files must be a list of 1 to 7 images. Nothing was sent.")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for i, file := range files {
		n := i + 1
		data, err := file.contents(n)
		if err != nil {
			return formBody{}, err
		}
		switch kindOfImage(data[:min(len(data), imageHeaderBytes)]) {
		case imageHEIC:
			return formBody{}, fmt.Errorf("waysdrop: Image %d is a HEIC photo (the iPhone format). Turn it into a JPG or PNG. Nothing was sent.", n)
		case imageOther:
			return formBody{}, fmt.Errorf("waysdrop: Image %d is not a JPG, PNG, WebP, GIF or AVIF image. Nothing was sent.", n)
		}
		part, err := form.CreateFormFile("files", "image")
		if err != nil {
			return formBody{}, err
		}
		if _, err := part.Write(data); err != nil {
			return formBody{}, err
		}
	}
	if err := form.Close(); err != nil {
		return formBody{}, err
	}
	return formBody{data: body.Bytes(), contentType: form.FormDataContentType()}, nil
}

// contents is image n in memory. It stops reading past 9 MB: an endless stream
// can't fill the memory.
func (f ImageFile) contents(n int) ([]byte, error) {
	var reader io.Reader
	switch {
	case f.source == imageFromBytes:
		reader = bytes.NewReader(f.data)
	case f.source == imageFromReader && f.reader != nil:
		reader = f.reader
	case f.source == imageFromPath && f.path != "":
		file, err := os.Open(f.path)
		if err != nil {
			return nil, unreadableImage(n, err)
		}
		defer file.Close()
		reader = file
	default:
		return nil, fmt.Errorf("waysdrop: Image %d is missing: use ImageBytes, ImageReader or ImagePath. Nothing was sent.", n)
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxImageBytes+1))
	if err != nil {
		return nil, unreadableImage(n, err)
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("waysdrop: Image %d is over 9 MB. Make it smaller. Nothing was sent.", n)
	}
	return data, nil
}

func unreadableImage(n int, err error) error {
	return fmt.Errorf("waysdrop: Image %d could not be read, nothing was sent: %w", n, err)
}

type imageKind int

const (
	imageAccepted imageKind = iota
	imageHEIC
	imageOther
)

// kindOfImage is what the first bytes say the file is, by the server's own
// rules; its name is never looked at. O(1): header is at most 4 KiB.
func kindOfImage(header []byte) imageKind {
	text := func(from, to int) string {
		return string(header[min(from, len(header)):min(to, len(header))])
	}
	switch {
	case text(0, 3) == "\xff\xd8\xff", // JPG
		text(0, 8) == "\x89PNG\r\n\x1a\n",
		text(0, 6) == "GIF87a", text(0, 6) == "GIF89a",
		text(0, 4) == "RIFF" && text(8, 12) == "WEBP":
		return imageAccepted
	case len(header) < 16 || text(4, 8) != "ftyp":
		return imageOther
	}
	// AVIF and HEIC share one container. It names its brand at 8, and the ones
	// it is compatible with from 16 to the end of the first box.
	switch text(8, 12) {
	case "avif", "avis":
		return imageAccepted
	case "heic", "heix", "hevc", "hevx", "heim", "heis":
		return imageHEIC
	case "mif1", "msf1":
		boxSize := uint64(binary.BigEndian.Uint32(header))
		end := int(min(uint64(len(header)), max(boxSize, 16)))
		for at := 16; at+4 <= end; at += 4 {
			if brand := text(at, at+4); brand == "avif" || brand == "avis" {
				return imageAccepted
			}
		}
		return imageHEIC
	}
	return imageOther
}
