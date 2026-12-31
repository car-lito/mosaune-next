package films

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Pictures the user sends for a collection. What is kept is a new picture,
// no larger than the pages need, without the notes of the original (place,
// camera): the grid stays light whatever was sent.
const (
	picturesDir = "collections/images"

	maxPicture     = 10 << 20 // bytes sent
	maxPictureSide = 12000
	maxDecoded     = 128 << 20 // memory needed to read it
)

// pictureKind is a use, with the size kept.
type pictureKind struct {
	Name          string // of the page: affiche, fond
	Width, Height int
}

var (
	posterKind   = pictureKind{"affiche", 780, 1170}
	backdropKind = pictureKind{"fond", 1920, 1080}
)

var (
	errPictureNone = errors.New("Choisissez une image à envoyer.")
	errPictureBig  = errors.New("Cette image pèse trop lourd : 10 Mio au plus.")
	errPictureType = errors.New("Ce fichier n’est pas une image JPEG ou PNG lisible.")
	errPictureSize = errors.New("Cette image a trop de points pour être traitée ici. Réduisez-la et recommencez.")
)

var pictureFile = regexp.MustCompile(`^[0-9a-f]{16}-[0-9a-f]{16}\.(jpg|png)$`)

// ownPicture: a picture belongs to one collection, which its name says.
func ownPicture(id, name string) bool {
	return pictureFile.MatchString(name) && strings.HasPrefix(name, id+"-")
}

func (r *running) pictureFolder(dir string) string {
	return filepath.Join(r.env.Data, filepath.FromSlash(dir))
}

func (r *running) dropPicture(dir, name string) {
	if err := os.Remove(filepath.Join(r.pictureFolder(dir), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.env.Log.Printf("image de collection : %v", err)
	}
}

// sweepPictures removes what an interruption left: pictures no collection
// uses. Those of a collection that cannot be read are kept.
func (r *running) sweepPictures() {
	r.sweepFolder(picturesDir, func(name string) bool {
		c, broken := r.manual.get(name[:16])
		return broken || (c != nil && (c.Poster.File == name || c.Backdrop.File == name))
	})
}

func (r *running) sweepFolder(dir string, used func(name string) bool) {
	files, err := os.ReadDir(r.pictureFolder(dir))
	if err != nil {
		return
	}
	for _, f := range files {
		name := f.Name()
		if strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp") {
			r.dropPicture(dir, name)
			continue
		}
		if pictureFile.MatchString(name) && !used(name) {
			r.dropPicture(dir, name)
		}
	}
}

// keepPicture checks a picture sent for the collection id and writes it in
// dir, under a new name, which is returned. No collection uses it yet.
func (r *running) keepPicture(dir, id string, raw []byte, kind pictureKind) (string, error) {
	r.decoding.Lock() // one at a time: each may need a lot of memory
	defer r.decoding.Unlock()
	out, ext, err := reducePicture(raw, kind.Width, kind.Height)
	if err != nil {
		return "", err
	}
	folder := r.pictureFolder(dir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	name := id + "-" + newID() + ext
	return name, writeFile(folder, name, out)
}

// servePicture serves the picture of a collection (GET collections/{id}/image/{name}).
func (r *running) servePicture(w http.ResponseWriter, req *http.Request) {
	id, name := req.PathValue("id"), req.PathValue("name")
	c, _ := r.manual.get(id)
	if c == nil || req.PathValue("action") != "image" || !ownPicture(id, name) || (c.Poster.File != name && c.Backdrop.File != name) {
		http.NotFound(w, req)
		return
	}
	r.sendPicture(w, req, picturesDir, name)
}

func (r *running) sendPicture(w http.ResponseWriter, req *http.Request, dir, name string) {
	f, err := os.Open(filepath.Join(r.pictureFolder(dir), name))
	if err != nil {
		http.NotFound(w, req)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	if strings.HasSuffix(name, ".png") {
		w.Header().Set("Content-Type", "image/png")
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // another picture has another name
	http.ServeContent(w, req, "", info.ModTime(), f)
}

// reducePicture reads a JPEG or a PNG, whatever its name says, and gives it
// back within width × height, upright and without anything but its points.
// Its size and the memory it needs are known before it is read.
func reducePicture(raw []byte, width, height int) ([]byte, string, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") || config.Width < 1 || config.Height < 1 {
		return nil, "", errPictureType
	}
	turned := 1
	perPoint := pngBytes(config.ColorModel)
	if format == "jpeg" {
		var ok bool
		if perPoint, turned, ok = readJPEG(raw); !ok {
			return nil, "", errPictureType
		}
	}
	if format == "png" && len(raw) > 28 && raw[28] != 0 {
		perPoint *= 2 // interlaced: its passes, together, are a second picture
	}
	if config.Width > maxPictureSide || config.Height > maxPictureSide || float64(config.Width)*float64(config.Height)*perPoint > maxDecoded {
		return nil, "", errPictureSize
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", errPictureType
	}
	if turned >= 5 { // on its side
		width, height = height, width
	}
	small := upright(shrink(src, width, height), turned)
	var out bytes.Buffer
	if small.Opaque() {
		err = jpeg.Encode(&out, small, &jpeg.Options{Quality: 90})
		return out.Bytes(), ".jpg", err
	}
	err = png.Encode(&out, small)
	return out.Bytes(), ".png", err
}

// pngBytes is the memory a point takes at most. The model does not say that a
// shade of gray is transparent, which makes four times more.
func pngBytes(m color.Model) float64 {
	switch m {
	case color.GrayModel, color.RGBAModel, color.NRGBAModel:
		return 4
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 8
}

// readJPEG walks through the headers for what image/jpeg does not say: the
// memory a point takes, much more in a progressive picture, and how the
// camera was held (Exif orientation, 1 to 8).
func readJPEG(raw []byte) (perPoint float64, turned int, ok bool) {
	turned = 1
	copied := false
	unmixed := false // red, green and blue as they are, says the Adobe note
	for i := 2; i+4 <= len(raw); {
		if raw[i] != 0xff {
			return 0, 0, false
		}
		marker := raw[i+1]
		if marker == 0xff { // filling
			i++
			continue
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			i += 2
			continue
		}
		size := int(binary.BigEndian.Uint16(raw[i+2:]))
		if size < 2 || i+2+size > len(raw) {
			return 0, 0, false
		}
		body := raw[i+4 : i+2+size]
		switch {
		case marker == 0xda || marker == 0xd9:
			if known := perPoint > 0; !known {
				return 0, 0, false
			}
			if copied || unmixed {
				perPoint += 4
			}
			return perPoint, turned, true
		case marker == 0xe1:
			if o := exifOrientation(body); o != 0 {
				turned = o
			}
		case marker == 0xee:
			unmixed = unmixed || (len(body) >= 12 && string(body[:5]) == "Adobe" && body[11] == 0)
		case marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc:
			if len(body) < 6 || len(body) < 6+3*int(body[5]) || body[5] == 0 {
				return 0, 0, false
			}
			sum, most, high := 0, 1, 1
			for c := 0; c < int(body[5]); c++ {
				h, v := int(body[7+3*c]>>4), int(body[7+3*c]&15)
				sum += h * v
				most, high = max(most, h), max(high, v)
			}
			perPoint = float64(sum) / float64(most*high)
			if marker == 0xc2 {
				perPoint *= 5 // its coefficients are kept until the end, 4 bytes each
			}
			// These are copied into a picture of four bytes a point.
			copied = body[5] == 4 || (body[5] == 3 && body[6] == 'R' && body[9] == 'G' && body[12] == 'B')
		}
		i += 2 + size
	}
	return 0, 0, false
}

func exifOrientation(b []byte) int {
	if len(b) < 14 || string(b[:6]) != "Exif\x00\x00" {
		return 0
	}
	b = b[6:]
	var order binary.ByteOrder = binary.LittleEndian
	switch string(b[:4]) {
	case "II*\x00":
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 0
	}
	at := int64(order.Uint32(b[4:]))
	if at+2 > int64(len(b)) {
		return 0
	}
	n := int64(order.Uint16(b[at:]))
	for i := int64(0); i < n; i++ {
		e := at + 2 + 12*i
		if e+12 > int64(len(b)) {
			return 0
		}
		if order.Uint16(b[e:]) == 0x0112 {
			if o := int(order.Uint16(b[e+8:])); o >= 1 && o <= 8 {
				return o
			}
			return 0
		}
	}
	return 0
}

// shrink reduces a picture to fit in width × height, each point being the
// mean of those it covers. A smaller one keeps its size. The source is
// converted by strips, so that little more than itself is in memory.
func shrink(src image.Image, width, height int) *image.RGBA {
	b := src.Bounds()
	scale := math.Max(1, math.Max(float64(b.Dx())/float64(width), float64(b.Dy())/float64(height)))
	w := max(1, int(math.Round(float64(b.Dx())/scale)))
	h := max(1, int(math.Round(float64(b.Dy())/scale)))
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
		return out
	}
	rx, ry := float64(b.Dx())/float64(w), float64(b.Dy())/float64(h)
	const rows = 32
	strip := image.NewRGBA(image.Rect(0, 0, b.Dx(), rows))
	line := make([]float32, 4*w) // a source row, reduced in width
	sum := make([]float32, 4*w)  // the row of out being made
	flush := func(y int) {
		k := float32(1 / (rx * ry))
		row := out.Pix[y*out.Stride:]
		for i, v := range sum {
			row[i] = uint8(min(255, v*k+0.5))
			sum[i] = 0
		}
	}
	y := 0
	for sy := 0; sy < b.Dy(); sy++ {
		if sy%rows == 0 {
			draw.Draw(strip, strip.Bounds(), src, image.Pt(b.Min.X, b.Min.Y+sy), draw.Src)
		}
		row := strip.Pix[(sy%rows)*strip.Stride:]
		for x := 0; x < w; x++ {
			from, to := float64(x)*rx, float64(x+1)*rx
			var p [4]float32
			for sx := int(from); sx < b.Dx() && float64(sx) < to; sx++ {
				k := float32(math.Min(to, float64(sx+1)) - math.Max(from, float64(sx)))
				s := row[4*sx : 4*sx+4]
				p[0] += k * float32(s[0])
				p[1] += k * float32(s[1])
				p[2] += k * float32(s[2])
				p[3] += k * float32(s[3])
			}
			copy(line[4*x:], p[:])
		}
		// The row counts for one row of out, or for two when it is between.
		for from := float64(sy); y < h; {
			end := float64(y+1) * ry
			k := float32(math.Min(end, float64(sy+1)) - from)
			for i, v := range line {
				sum[i] += k * v
			}
			if end > float64(sy+1) {
				break
			}
			flush(y)
			y++
			if from = end; from >= float64(sy+1) {
				break
			}
		}
	}
	if y < h {
		flush(y) // rounding
	}
	return out
}

// upright turns a picture as its Exif orientation asks.
func upright(src *image.RGBA, turned int) *image.RGBA {
	if turned < 2 || turned > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	size := image.Rect(0, 0, w, h)
	if turned >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var to image.Point
			switch turned {
			case 2:
				to = image.Pt(w-1-x, y)
			case 3:
				to = image.Pt(w-1-x, h-1-y)
			case 4:
				to = image.Pt(x, h-1-y)
			case 5:
				to = image.Pt(y, x)
			case 6:
				to = image.Pt(h-1-y, x)
			case 7:
				to = image.Pt(h-1-y, w-1-x)
			case 8:
				to = image.Pt(y, w-1-x)
			}
			out.SetRGBA(to.X, to.Y, src.RGBAAt(x, y))
		}
	}
	return out
}
