package core

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const maxImageBytes = 8 << 20
const maxImageDimension = 8192
const maxImagePixels = 16 << 20

type rasterResource struct {
	data          []byte // immutable once indexed; API callers receive copies
	mime          string
	width, height int
}

// Archive images are buffered during ZIP verification. Decoding is on demand
// so an unreferenced raster doesn't consume pixel-decoding work at open time.
type archivedImage struct {
	data   []byte
	once   sync.Once
	raster rasterResource
	valid  bool
}

func resourceName(name string) bool {
	return name != "" && name != "." && name != ".." && utf8.ValidString(name) && path.Clean(name) == name &&
		!strings.HasPrefix(name, "/") && !strings.HasPrefix(name, "../") && !strings.ContainsAny(name, "\\:?#%") && !strings.ContainsFunc(name, unicode.IsControl)
}

func (d *Document) imageResource(name string) (rasterResource, bool) {
	if !resourceName(name) {
		return rasterResource{}, false
	}
	if r, ok := d.addedImages[name]; ok {
		return r, true
	}
	original := d.originalImages[name]
	if original == nil {
		return rasterResource{}, false
	}
	original.once.Do(func() { original.raster, original.valid = validateRaster(original.data); original.data = nil })
	return original.raster, original.valid
}

// Resource serves only prevalidated, in-memory images from this document.
func (d *Document) Resource(name string) ([]byte, string, error) {
	r, ok := d.imageResource(name)
	if !ok {
		return nil, "", problem("RESOURCE_NOT_FOUND", "找不到受支持的本地图片资源")
	}
	return bytes.Clone(r.data), r.mime, nil
}

func rasterMIME(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif"
	}
	return ""
}

func imageSizeOK(w, h int) bool {
	return w > 0 && h > 0 && w <= maxImageDimension && h <= maxImageDimension && w*h <= maxImagePixels
}

// DecodeAll allocates one image per GIF frame. Bound the total frame area
// before calling it, not just the logical screen declared by DecodeConfig.
func boundedGIF(data []byte, width, height int) bool {
	if len(data) < 13 {
		return false
	}
	u16 := func(b []byte) int { return int(binary.LittleEndian.Uint16(b)) }
	paletteSize := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 * (1 << (1 + (flags & 7)))
	}
	i := 13 + paletteSize(data[10])
	total, frames := 0, 0
	subblocks := func() bool {
		for i < len(data) {
			n := int(data[i])
			i++
			if n == 0 {
				return true
			}
			i += n
		}
		return false
	}
	for i < len(data) {
		tag := data[i]
		i++
		switch tag {
		case 0x3b:
			return frames > 0 && i == len(data)
		case 0x21:
			if i >= len(data) {
				return false
			}
			i++
			if !subblocks() {
				return false
			}
		case 0x2c:
			if len(data)-i < 9 {
				return false
			}
			x, y, w, h := u16(data[i:]), u16(data[i+2:]), u16(data[i+4:]), u16(data[i+6:])
			if !imageSizeOK(w, h) || x+w > width || y+h > height {
				return false
			}
			total += w * h
			frames++
			if total > maxImagePixels || frames > 1024 {
				return false
			}
			i += 9 + paletteSize(data[i+8])
			if i >= len(data) {
				return false
			}
			i++ // LZW minimum code size
			if !subblocks() {
				return false
			}
		default:
			return false
		}
	}
	return false
}

func validateRaster(data []byte) (rasterResource, bool) {
	mime := rasterMIME(data)
	if mime == "" || len(data) > maxImageBytes {
		return rasterResource{}, false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || "image/"+format != mime || !imageSizeOK(cfg.Width, cfg.Height) {
		return rasterResource{}, false
	}
	if format == "gif" {
		if !boundedGIF(data, cfg.Width, cfg.Height) {
			return rasterResource{}, false
		}
		_, err = gif.DecodeAll(bytes.NewReader(data))
	} else {
		var decoded image.Image
		reader := bytes.NewReader(data)
		decoded, _, err = image.Decode(reader)
		if format == "png" && reader.Len() != 0 || format == "jpeg" && !bytes.HasSuffix(data, []byte{0xff, 0xd9}) {
			return rasterResource{}, false
		}
		if err == nil && (decoded.Bounds().Dx() != cfg.Width || decoded.Bounds().Dy() != cfg.Height) {
			return rasterResource{}, false
		}
	}
	if err != nil {
		return rasterResource{}, false
	}
	return rasterResource{data: data, mime: mime, width: cfg.Width, height: cfg.Height}, true
}

// Verify the ZIP stream, checking CRC and declared size. Keep only bounded
// candidate images. Calling Resource never opens or decompresses a ZIP entry.
func verifyArchiveEntry(f *zip.File, cacheImage bool) (*archivedImage, error) {
	r, err := f.Open()
	if err != nil {
		return nil, problem("INVALID_ARCHIVE", "资源无法读取："+f.Name)
	}
	defer r.Close()
	reader := io.LimitReader(r, int64(f.UncompressedSize64)+1)
	var first int
	if cacheImage && f.UncompressedSize64 >= 6 && f.UncompressedSize64 <= maxImageBytes && resourceName(f.Name) && f.Mode().IsRegular() {
		var header [8]byte
		first, err = io.ReadFull(reader, header[:])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, problem("INVALID_ARCHIVE", "资源校验失败："+f.Name)
		}
		if rasterMIME(header[:first]) != "" {
			data, err := io.ReadAll(io.MultiReader(bytes.NewReader(header[:first]), reader))
			if err == nil && uint64(len(data)) == f.UncompressedSize64 {
				return &archivedImage{data: data}, nil
			}
			return nil, problem("INVALID_ARCHIVE", "资源校验失败："+f.Name)
		}
	}
	n, err := io.Copy(io.Discard, reader)
	if err != nil || uint64(n)+uint64(first) != f.UncompressedSize64 {
		return nil, problem("INVALID_ARCHIVE", "资源校验失败："+f.Name)
	}
	return nil, nil
}

var imageDataTypes = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif"}

func imageDataParts(s string) (string, string) {
	head, body, ok := strings.Cut(s, ",")
	if !ok || !strings.HasPrefix(head, "data:") || !strings.HasSuffix(head, ";base64") {
		return "", ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64"), body
}
func validImageDataURL(s string) bool {
	mime, data := imageDataParts(s)
	return imageDataTypes[mime] != "" && data != "" && len(data) <= base64.StdEncoding.EncodedLen(maxImageBytes)
}

func (d *Document) addImage(s string) (string, error) {
	mime, encoded := imageDataParts(s)
	if strings.ContainsAny(encoded, "\r\n") {
		return "", problem("INVALID_IMAGE", "图片 base64 编码不合法")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return "", problem("INVALID_IMAGE", "图片 base64 编码不合法")
	}
	r, ok := validateRaster(data)
	if !ok || r.mime != mime {
		return "", problem("INVALID_IMAGE", "图片无效、类型不匹配或超过 8 MiB 或像素限制")
	}
	name := "resources/" + hash(data) + imageDataTypes[mime]
	// Keep original names and entries intact, including names occupied by invalid images.
	for d.archiveHas(name) {
		if old, ok := d.imageResource(name); ok && bytes.Equal(old.data, data) {
			return name, nil
		}
		name = "resources/" + newID() + imageDataTypes[mime]
	}
	if _, ok := d.addedImages[name]; ok {
		return name, nil
	}
	if d.addedImages == nil {
		d.addedImages = map[string]rasterResource{}
	}
	var total = len(data)
	for _, r := range d.addedImages {
		total += len(r.data)
	}
	if total > MaxExpandedSize {
		return "", problem("LIMIT_EXCEEDED", "新增图片资源总量超过限制")
	}
	d.addedImages[name] = r
	return name, nil
}

func (d *Document) archiveHas(name string) bool {
	for _, f := range d.archive.File {
		if f.Name == name {
			return true
		}
	}
	return false
}

func zipEntry(file *zip.File, limit int64) ([]byte, error) {
	if file.UncompressedSize64 > uint64(limit) {
		return nil, problem("LIMIT_EXCEEDED", "压缩包条目过大")
	}
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, problem("LIMIT_EXCEEDED", "压缩包条目过大")
	}
	return data, err
}

func (d *Document) updatedManifest() ([]byte, error) {
	manifest := map[string]any{}
	for _, f := range d.archive.File {
		if f.Name != "manifest.json" {
			continue
		}
		data, err := zipEntry(f, MaxContentSize)
		if err != nil {
			return nil, problem("INVALID_MANIFEST", "无法读取 manifest.json："+err.Error())
		}
		v, err := decodeJSON(data)
		manifest = obj(v)
		if err != nil || manifest == nil {
			return nil, problem("INVALID_MANIFEST", "无法安全更新原始 manifest.json")
		}
		break
	}
	entries := obj(manifest["file-entries"])
	if _, ok := manifest["file-entries"]; ok && entries == nil {
		return nil, problem("INVALID_MANIFEST", "manifest 的 file-entries 不是对象")
	}
	if entries == nil {
		entries = map[string]any{}
		manifest["file-entries"] = entries
		for _, f := range d.archive.File {
			if f.Name != "manifest.json" && !strings.HasSuffix(f.Name, "/") {
				entries[f.Name] = map[string]any{}
			}
		}
	}
	for name := range d.addedImages {
		if _, ok := entries[name]; !ok {
			entries[name] = map[string]any{}
		}
	}
	return json.Marshal(manifest)
}

func (d *Document) writeImages(w *zip.Writer) error {
	names := make([]string, 0, len(d.addedImages))
	for name := range d.addedImages {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		dst, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err = dst.Write(d.addedImages[name].data); err != nil {
			return err
		}
	}
	return nil
}
