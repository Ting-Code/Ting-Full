package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	mrand "math/rand/v2"
	"strings"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/httpx"
	"ting/server/internal/security"
)

// 去掉 0/O、1/I/L 等容易看错的字符
const captchaChars = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

const (
	captchaW     = 120
	captchaH     = 40
	captchaLen   = 4
	captchaScale = 3
)

type CaptchaResponse struct {
	CaptchaID string `json:"captchaId"`
	Image     string `json:"image"`
}

func (s *Service) newCaptcha(ctx context.Context) (*CaptchaResponse, error) {
	code := randomString(captchaChars, captchaLen)
	id := randomHex(16)
	if err := s.rdb.Set(ctx, security.KeyCaptcha+id, code, s.cfg.Auth.CaptchaTTL).Err(); err != nil {
		return nil, err
	}
	img, err := renderCaptcha(code)
	if err != nil {
		return nil, err
	}
	return &CaptchaResponse{CaptchaID: id, Image: "data:image/png;base64," + img}, nil
}

// verifyCaptcha 取出即删，一个验证码只能试一次。
func (s *Service) verifyCaptcha(ctx context.Context, id, input string) error {
	expected, err := s.rdb.GetDel(ctx, security.KeyCaptcha+id).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	if expected == "" || !strings.EqualFold(expected, strings.TrimSpace(input)) {
		return httpx.Biz("验证码错误或已过期")
	}
	return nil
}

func renderCaptcha(code string) (string, error) {
	img := image.NewPaletted(image.Rect(0, 0, captchaW, captchaH), nil)
	pal := color.Palette{color.RGBA{245, 247, 250, 255}}
	addColor := func(min, max int) uint8 {
		pal = append(pal, randomColor(min, max))
		return uint8(len(pal) - 1)
	}

	for i := 0; i < 6; i++ {
		c := addColor(150, 210)
		drawLine(img, mrand.IntN(captchaW), mrand.IntN(captchaH), mrand.IntN(captchaW), mrand.IntN(captchaH), c)
	}
	for i := 0; i < len(code); i++ {
		c := addColor(20, 120)
		angle := float64(mrand.IntN(31)-15) * math.Pi / 180
		drawGlyph(img, code[i], 14+i*26, 8+mrand.IntN(5), angle, c)
	}
	for i := 0; i < 40; i++ {
		c := addColor(100, 200)
		x, y := mrand.IntN(captchaW-1), mrand.IntN(captchaH-1)
		img.SetColorIndex(x, y, c)
		img.SetColorIndex(x+1, y, c)
		img.SetColorIndex(x, y+1, c)
		img.SetColorIndex(x+1, y+1, c)
	}
	img.Palette = pal

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// drawGlyph 把 5x7 点阵放大后绕字符中心旋转绘制（逐像素反向采样，避免空洞）。
func drawGlyph(img *image.Paletted, ch byte, left, top int, angle float64, c uint8) {
	g, ok := glyphs[ch]
	if !ok {
		return
	}
	w, h := 5*captchaScale, 7*captchaScale
	cx, cy := float64(left)+float64(w)/2, float64(top)+float64(h)/2
	sin, cos := math.Sin(-angle), math.Cos(-angle)
	r := int(math.Ceil(math.Hypot(float64(w), float64(h)) / 2))
	for y := int(cy) - r; y <= int(cy)+r; y++ {
		for x := int(cx) - r; x <= int(cx)+r; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			sx := dx*cos - dy*sin + float64(w)/2
			sy := dx*sin + dy*cos + float64(h)/2
			if sx < 0 || sy < 0 || sx >= float64(w) || sy >= float64(h) {
				continue
			}
			if g[int(sy)/captchaScale][int(sx)/captchaScale] == '#' {
				img.SetColorIndex(x, y, c)
			}
		}
	}
}

func drawLine(img *image.Paletted, x0, y0, x1, y1 int, c uint8) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	e := dx + dy
	for {
		img.SetColorIndex(x0, y0, c)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * e
		if e2 >= dy {
			e += dy
			x0 += sx
		}
		if e2 <= dx {
			e += dx
			y0 += sy
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func randomColor(min, max int) color.RGBA {
	n := func() uint8 { return uint8(min + mrand.IntN(max-min)) }
	return color.RGBA{n(), n(), n(), 255}
}

// randomString 用加密随机数从 alphabet 里取 n 个字符；丢弃超出整倍数的字节，避免取模偏差。
func randomString(alphabet string, n int) string {
	limit := 256 - 256%len(alphabet)
	out := make([]byte, 0, n)
	buf := make([]byte, n*2)
	for len(out) < n {
		_, _ = rand.Read(buf)
		for _, v := range buf {
			if int(v) < limit && len(out) < n {
				out = append(out, alphabet[int(v)%len(alphabet)])
			}
		}
	}
	return string(out)
}

func randomHex(n int) string {
	const hex = "0123456789abcdef"
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	out := make([]byte, n*2)
	for i, v := range buf {
		out[i*2] = hex[v>>4]
		out[i*2+1] = hex[v&0x0f]
	}
	return string(out)
}

var glyphs = map[byte][7]string{
	'A': {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'B': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'C': {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'F': {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
	'G': {".###.", "#...#", "#....", "#.###", "#...#", "#...#", ".####"},
	'H': {"#...#", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'J': {"..###", "...#.", "...#.", "...#.", "...#.", "#..#.", ".##.."},
	'K': {"#...#", "#..#.", "#.#..", "##...", "#.#..", "#..#.", "#...#"},
	'M': {"#...#", "##.##", "#.#.#", "#.#.#", "#...#", "#...#", "#...#"},
	'N': {"#...#", "#...#", "##..#", "#.#.#", "#..##", "#...#", "#...#"},
	'P': {"####.", "#...#", "#...#", "####.", "#....", "#....", "#...."},
	'Q': {".###.", "#...#", "#...#", "#...#", "#.#.#", "#..#.", ".##.#"},
	'R': {"####.", "#...#", "#...#", "####.", "#.#..", "#..#.", "#...#"},
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	'T': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."},
	'U': {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'V': {"#...#", "#...#", "#...#", "#...#", "#...#", ".#.#.", "..#.."},
	'W': {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "#.#.#", ".#.#."},
	'X': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
	'Y': {"#...#", "#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
	'Z': {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
	'2': {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	'3': {"#####", "...#.", "..#..", "...#.", "....#", "#...#", ".###."},
	'4': {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	'5': {"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
	'6': {"..##.", ".#...", "#....", "####.", "#...#", "#...#", ".###."},
	'7': {"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
	'8': {".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
	'9': {".###.", "#...#", "#...#", ".####", "....#", "...#.", ".##.."},
}