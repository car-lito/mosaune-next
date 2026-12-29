package films

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaune/internal/extension"
)

// halves is red on its left (or top) half and blue on the other.
func halves(w, h int, across bool) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{200, 0, 0, 255}
			if (across && x >= w/2) || (!across && y >= h/2) {
				c = color.RGBA{0, 0, 200, 255}
			}
			m.SetRGBA(x, y, c)
		}
	}
	return m
}

func asPNG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// asJPEG writes an Exif note too, with a place, when turned is not 0.
func asJPEG(t *testing.T, m image.Image, turned uint16) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	if turned == 0 {
		return raw
	}
	exif := []byte("Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01")
	exif = binary.BigEndian.AppendUint16(exif, turned)
	exif = append(exif, "\x00\x00\x00\x00\x00\x00LIEU-SECRET"...)
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
	return append(append(out, exif...), raw[2:]...)
}

// hugePNG says it is w × h, without its points.
func hugePNG(w, h uint32) []byte {
	head := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), w), h)
	head = append(head, 8, 6, 0, 0, 0)
	out := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), head...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(head))
}

func interlaced(raw []byte) []byte {
	raw[28] = 1
	binary.BigEndian.PutUint32(raw[29:], crc32.ChecksumIEEE(raw[12:29]))
	return raw
}

// The memory counted is never less than that of the picture Go makes, even of
// shades of gray with a transparent one.
func TestPictureMemory(t *testing.T) {
	clear := []byte("\x00\x00\x00\x02tRNS\x00\x00")
	clear = binary.BigEndian.AppendUint32(clear, crc32.ChecksumIEEE(clear[4:]))
	box := image.Rect(0, 0, 4, 4)
	for _, m := range []image.Image{image.NewGray(box), image.NewGray16(box), image.NewRGBA(box), image.NewNRGBA64(box)} {
		raw := asPNG(t, m)
		for _, raw := range [][]byte{raw, append(append(append([]byte{}, raw[:33]...), clear...), raw[33:]...)} {
			config, err := png.DecodeConfig(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			got, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				continue // a transparent colour where there cannot be one
			}
			var used int
			switch v := got.(type) {
			case *image.Gray:
				used = len(v.Pix)
			case *image.Gray16:
				used = len(v.Pix)
			case *image.RGBA:
				used = len(v.Pix)
			case *image.NRGBA:
				used = len(v.Pix)
			case *image.RGBA64:
				used = len(v.Pix)
			case *image.NRGBA64:
				used = len(v.Pix)
			default:
				t.Fatalf("%T", got)
			}
			if counted := int(pngBytes(config.ColorModel) * 16); counted < used {
				t.Errorf("%T read as %T: %d counted, %d used", m, got, counted, used)
			}
		}
	}
	// A JPEG in red, green and blue is copied once read.
	raw := asJPEG(t, halves(16, 16, true), 0)
	plain, _, _ := readJPEG(raw)
	note := append([]byte{0xff, 0xd8, 0xff, 0xee, 0, 14}, "Adobe\x00\x64\x00\x00\x00\x00\x00"...)
	if as, _, ok := readJPEG(append(note, raw[2:]...)); !ok || as != plain+4 {
		t.Error(plain, as, ok)
	}
}

func send(t *testing.T, run extension.Running, path, revision string, file []byte, extra ...string) *httptest.ResponseRecorder {
	t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	_ = form.WriteField("revision", revision)
	for _, name := range extra {
		_ = form.WriteField(name, "x")
	}
	part, _ := form.CreateFormFile("fichier", `C:\Photos\..\vacances.exe`)
	_, _ = part.Write(file)
	_ = form.Close()
	req := httptest.NewRequest("POST", path, &b)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	run.ServeHTTP(w, req)
	return w
}

func isRed(c color.Color) bool { r, _, b, _ := c.RGBA(); return r > b+0x4000 }

// Every way of holding the camera gives the same picture, upright.
func TestPictureUpright(t *testing.T) {
	want := map[uint16]struct {
		across, redFirst bool
	}{0: {true, true}, 1: {true, true}, 2: {true, false}, 3: {true, false}, 4: {true, true}, 5: {false, true}, 6: {false, true}, 7: {false, false}, 8: {false, false}}
	for turned, c := range want {
		out, ext, err := reducePicture(asJPEG(t, halves(64, 32, true), turned), 1000, 1000)
		if err != nil || ext != ".jpg" || bytes.Contains(out, []byte("LIEU")) || bytes.Contains(out, []byte("Exif")) {
			t.Fatal(turned, ext, err)
		}
		m, err := jpeg.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		size := image.Pt(64, 32)
		last := image.Pt(60, 16)
		if !c.across {
			size, last = image.Pt(32, 64), image.Pt(16, 60)
		}
		if m.Bounds().Size() != size || isRed(m.At(last.X, last.Y)) == c.redFirst {
			t.Errorf("%d: %v %v", turned, m.Bounds(), m.At(last.X, last.Y))
		}
	}
}

func TestPictureReduced(t *testing.T) {
	out, ext, err := reducePicture(asPNG(t, halves(3001, 999, true)), 780, 1170)
	if err != nil || ext != ".jpg" {
		t.Fatal(ext, err)
	}
	m, _, err := image.Decode(bytes.NewReader(out))
	if err != nil || m.Bounds().Dx() != 780 || m.Bounds().Dy() != 260 || !isRed(m.At(5, 255)) || isRed(m.At(775, 5)) {
		t.Fatal(m.Bounds(), err)
	}
	// Its see-through points are kept, in a PNG; a small one is not enlarged.
	clear := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	clear.SetNRGBA(3, 3, color.NRGBA{200, 0, 0, 128})
	out, ext, err = reducePicture(asPNG(t, clear), 780, 1170)
	if err != nil || ext != ".png" {
		t.Fatal(ext, err)
	}
	m, _ = png.Decode(bytes.NewReader(out))
	if _, _, _, a := m.At(3, 3).RGBA(); m.Bounds().Dx() != 10 || a>>8 != 128 {
		t.Fatal(m.Bounds(), a)
	}
}

func TestPictureRefused(t *testing.T) {
	whole := asJPEG(t, halves(64, 64, true), 0)
	for name, c := range map[string]struct {
		raw  []byte
		want error
	}{
		"text":           {[]byte("<svg onload=alert(1)>"), errPictureType},
		"gif":            {[]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), errPictureType},
		"cut":            {whole[:len(whole)/3], errPictureType},
		"start only":     {whole[:3], errPictureType},
		"too wide":       {hugePNG(maxPictureSide+1, 1), errPictureSize},
		"too many":       {hugePNG(11000, 11000), errPictureSize},
		"passes too":     {interlaced(hugePNG(5000, 5000)), errPictureSize},
		"in one pass":    {hugePNG(5000, 5000), errPictureType}, // read, and has no points
		"without points": {hugePNG(10, 10), errPictureType},
	} {
		if _, _, err := reducePicture(c.raw, 780, 1170); err != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func imagesLeft(t *testing.T, data string) []string {
	t.Helper()
	files, _ := os.ReadDir(filepath.Join(data, filepath.FromSlash(picturesDir)))
	var out []string
	for _, f := range files {
		out = append(out, f.Name())
	}
	return out
}

// A picture sent is used at once; the one before goes, and nothing stays of
// a refusal or of a collection deleted.
func TestPictureSent(t *testing.T) {
	media, ids := fourFilms(t)
	posterFilm = ids["Bravo"]
	t.Cleanup(func() { posterFilm = "" })
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	making(t, run, c1, "Une", ids["Alpha"], ids["Bravo"])
	at := "/collections/" + c1
	_, body := get(t, run, at)
	contains(t, body, "/x/tmdb/affiche/w342/a.jpg", "/x/tmdb/affiche/fond/films/"+ids["Alpha"])

	if w := send(t, run, at+"/affiche-fichier", "2", asPNG(t, halves(900, 1300, true))); w.Code != 303 || !strings.HasSuffix(w.Header().Get("Location"), "affiche?etat=image") {
		t.Fatal(w.Code, w.Body)
	}
	first := imagesLeft(t, data)
	if len(first) != 1 || !ownPicture(c1, first[0]) {
		t.Fatal(first)
	}
	_, body = get(t, run, at)
	contains(t, body, pictureAddress(c1, first[0]))
	req := httptest.NewRequest("GET", at+"/image/"+first[0], nil)
	w := httptest.NewRecorder()
	run.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatal(w.Code, w.Header())
	}
	for _, c := range []struct {
		revision string
		file     []byte
		extra    []string
		code     int
		says     string
	}{
		{"2", asPNG(t, halves(9, 9, true)), nil, 409, errManualOld.Error()},
		{"3", nil, nil, 400, errPictureNone.Error()},
		{"3", []byte("pas une image"), nil, 400, errPictureType.Error()},
		{"3", make([]byte, maxPicture+1), nil, 413, errPictureBig.Error()},
		{"3", asPNG(t, halves(9, 9, true)), []string{"autre"}, 400, errForm.Error()},
	} {
		if w := send(t, run, at+"/affiche-fichier", c.revision, c.file, c.extra...); w.Code != c.code || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%d for %d: %s", w.Code, c.code, c.says)
		}
	}
	if now := imagesLeft(t, data); len(now) != 1 || now[0] != first[0] {
		t.Fatal(now)
	}
	send(t, run, at+"/fond-fichier", "3", asPNG(t, halves(90, 50, true)))
	send(t, run, at+"/affiche-fichier", "4", asPNG(t, halves(90, 130, true)))
	if now := imagesLeft(t, data); len(now) != 2 || strings.Contains(strings.Join(now, " "), first[0]) {
		t.Fatal(now)
	}
	// Keeping it, then a film instead.
	submit(t, run, at+"/affiche", url.Values{"revision": {"5"}, "image": {"envoyee"}})
	if len(imagesLeft(t, data)) != 2 {
		t.Fatal("lost")
	}
	submit(t, run, at+"/affiche", url.Values{"revision": {"6"}, "image": {"film:" + ids["Bravo"]}})
	if c, _ := run.(*running).manual.get(c1); c.Poster != (savedPicture{Film: ids["Bravo"]}) || len(imagesLeft(t, data)) != 1 {
		t.Fatal(c.Poster, imagesLeft(t, data))
	}
	submit(t, run, at+"/supprimer", url.Values{"revision": {"7"}})
	if now := imagesLeft(t, data); len(now) != 0 {
		t.Fatal(now)
	}
	if code, _ := get(t, run, at+"/image/"+first[0]); code != http.StatusNotFound {
		t.Fatal(code)
	}
}
