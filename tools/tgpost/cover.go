package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/Debetuz/irmoqdev/version"
)

// Reliz posti rasmi: tayyor andoza, raqam esa yuborişda tegdan yoziladi - har reliz uçun rasm çizilmaydi.
const (
	coverCyr   = "docs/images/telegram/reliz_kirill.jpg"
	coverLat   = "docs/images/telegram/reliz_lotin.jpg"
	coverSince = "0.68.0" // oldingi postlar matnli çiqqan
	coverFont  = "internal/printdoc/fonts/DejaVuSans-Bold.ttf"
)

var (
	releaseRe  = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	coverColor = color.RGBA{4, 224, 214, 255} // andozadagi çiziq rangi
	coverArea  = image.Rect(64, 455, 505, 530)
)

// addCover - reliz postiga (fayl nomi - teg) andoza rasm va raqam. Faylda öz rasmi körsatilgan bölsa, raqam öşanga yoziladi.
func (p *post) addCover() {
	if !releaseRe.MatchString(p.name) {
		return
	}
	ver := strings.TrimPrefix(p.name, "v")
	if p.image == "" {
		if version.Compare(ver, coverSince) < 0 {
			return
		}
		p.image, p.imageLat = coverCyr, coverLat
	}
	p.version = ver
}

// cover - name rasmiga ver raqamini coverArea içida yozadi, natija PNG.
func cover(root, name, ver string) ([]byte, error) {
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	base, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	ttf, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(coverFont)))
	if err != nil {
		return nil, err
	}
	f, err := opentype.Parse(ttf)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 76, DPI: 72})
	if err != nil {
		return nil, err
	}
	defer func() { _ = face.Close() }()
	if w := font.MeasureString(face, ver).Ceil(); w > coverArea.Dx() {
		return nil, fmt.Errorf("%q rasmga siğmaydi: %d, joy %d", ver, w, coverArea.Dx())
	}
	img := image.NewRGBA(base.Bounds())
	draw.Draw(img, img.Bounds(), base, base.Bounds().Min, draw.Src)
	d := font.Drawer{Dst: img, Src: image.NewUniform(coverColor), Face: face, Dot: fixed.P(coverArea.Min.X-4, coverArea.Max.Y-5)}
	d.DrawString(ver)
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
