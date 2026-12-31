package printdoc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // yuklangan rasm: GIF
	"image/jpeg"
	"image/png"
	"math"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // yuklangan rasm: WebP
)

// Maket rasmlari (O108): sxema fayli yoki yuklangan rasm (PNG, JPEG, GIF, WebP) katak eniga möljallab kiçraytiriladi va
// PNG yoki JPEG qilib qayta yoziladi - PDF va brauzer bir xil baytlarni çizadi, begona maʼlumot (EXIF) varaqqa tuşmaydi.

const (
	autoImageHeight = 25.0 // mm: qator balandligi berilmagan rasm
	imageDPI        = 300
	maxImagePixels  = 40 << 20
	maxImages       = 500
	maxImageSide    = 3000       // tayyor rasmning böyi, nuqta
	maxImageBytes   = 64 << 20   // varaqdagi tayyor rasmlar jami
	maxDecoded      = 1000 << 20 // varaq uçun oçiladigan nuqtalar jami
	photoBytes      = 100 << 10  // bundan katta PNG JPEG bilan solişturiladi
)

// Image - varaq rasmi.
type Image struct {
	Type string `json:"type"` // image/png yoki image/jpeg
	Data []byte `json:"data"` // JSON'da base64
	W    int    `json:"-"`
	H    int    `json:"-"`
	key  string
}

type images struct {
	load  func(string) []byte
	sheet *Sheet
	seen  map[string]*Image

	bytes, pixels int // hozirgaça
}

var errImagesTooLarge = fmt.Errorf("varaqdagi rasmlar jami juda katta (tayyor holda köpi bilan %d MB)", maxImageBytes>>20)

// get - katakdagi rasm (width - joy eni, mm); topilmagan yoki öqilmagan rasm - nil.
func (im *images) get(ref string, width float64) (*Image, error) {
	if ref == "" || im.load == nil {
		return nil, nil
	}
	px := min(max(int(math.Ceil(width/25.4*imageDPI)), 16), 1600)
	id := fmt.Sprintf("%s|%d", ref, px)
	if img, ok := im.seen[id]; ok {
		return img, nil
	}
	if im.seen == nil {
		im.seen, im.sheet.Images = map[string]*Image{}, map[string]*Image{}
	}
	if len(im.seen) >= maxImages {
		return nil, fmt.Errorf("varaqda %d tadan köp rasm", maxImages)
	}
	data := im.load(ref)
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= maxImagePixels/cfg.Height {
		if im.pixels += cfg.Width * cfg.Height; im.pixels > maxDecoded {
			return nil, errImagesTooLarge
		}
	}
	img, err := prepareImage(data, px)
	if err != nil {
		img = nil
	}
	im.seen[id] = img
	if img != nil {
		if im.bytes += len(img.Data); im.bytes > maxImageBytes {
			return nil, errImagesTooLarge
		}
		img.key = fmt.Sprintf("i%d", len(im.sheet.Images)+1)
		im.sheet.Images[img.key] = img
	}
	return img, nil
}

func prepareImage(data []byte, maxWidth int) (*Image, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImagePixels/cfg.Height {
		return nil, errors.New("rasm ölçami juda katta")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	turn := 1
	if format == "jpeg" {
		turn = jpegOrientation(data)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	side, other := w, h // side - varaqdagi eni böladigan tomon
	if turn >= 5 {
		side, other = h, w
	}
	if k := math.Min(float64(maxWidth)/float64(side), maxImageSide/float64(other)); k < 1 {
		w, h = max(int(math.Round(float64(w)*k)), 1), max(int(math.Round(float64(h)*k)), 1)
	}
	// CatmullRom oraliq xotirasi - tayyor eni x manba böyi: köp marta kiçrayadigan rasm avval tez usulda ikki barobargaça tuşiriladi.
	if b := src.Bounds(); b.Dy() > 2*h && b.Dx() > w {
		half := image.NewNRGBA(image.Rect(0, 0, min(2*w, b.Dx()), 2*h))
		draw.ApproxBiLinear.Scale(half, half.Bounds(), src, b, draw.Src, nil)
		src = half
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	dst = orient(dst, turn)
	out := &Image{Type: "image/png", W: dst.Bounds().Dx(), H: dst.Bounds().Dy()}
	var buf bytes.Buffer
	if format == "jpeg" || (format == "webp" && dst.Opaque()) {
		out.Type = "image/jpeg"
		err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 90})
	} else {
		err = png.Encode(&buf, dst)
		if err == nil && buf.Len() > photoBytes && dst.Opaque() { // PNG'da saqlangan surat: JPEG bir neça barobar kiçik
			var small bytes.Buffer
			if err = jpeg.Encode(&small, dst, &jpeg.Options{Quality: 90}); small.Len() < buf.Len()/2 {
				out.Type, buf = "image/jpeg", small
			}
		}
	}
	out.Data = buf.Bytes()
	return out, err
}

// orient - EXIF yönalişi böyiça buradi (telefon surati).
func orient(src *image.NRGBA, turn int) *image.NRGBA {
	if turn < 2 || turn > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if turn >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch turn {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dst.PixOffset(dx, dy):], src.Pix[src.PixOffset(x, y):src.PixOffset(x, y)+4])
		}
	}
	return dst
}

// jpegOrientation - EXIF 0x0112 tegi (1..8); topilmasa 1.
func jpegOrientation(d []byte) int {
	for i := 2; i+4 <= len(d) && d[i] == 0xFF; {
		size := int(binary.BigEndian.Uint16(d[i+2:]))
		if d[i+1] == 0xDA || size < 2 || i+2+size > len(d) {
			return 1
		}
		seg := d[i+4 : i+2+size]
		i += 2 + size
		if d[i-size-1] != 0xE1 || len(seg) < 14 || string(seg[:6]) != "Exif\x00\x00" {
			continue
		}
		t := seg[6:]
		var bo binary.ByteOrder = binary.BigEndian
		if t[0] == 'I' {
			bo = binary.LittleEndian
		}
		at := uint64(bo.Uint32(t[4:]))
		if at+2 > uint64(len(t)) {
			return 1
		}
		n := uint64(bo.Uint16(t[at:]))
		for e := at + 2; n > 0 && e+12 <= uint64(len(t)); e, n = e+12, n-1 {
			if bo.Uint16(t[e:]) == 0x0112 {
				if v := int(bo.Uint16(t[e+8:])); v >= 1 && v <= 8 {
					return v
				}
				return 1
			}
		}
	}
	return 1
}
