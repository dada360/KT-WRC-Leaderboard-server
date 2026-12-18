package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/gin-gonic/gin"
)

// 后台涂装列表的缩略图预览。
//
// 原始 thumbnail.png 实际是 512x512 的 JPEG（25~46KB），而列表里只显示 220px 宽。
// 在慢速链路上 30 张图就是 750KB+，这里按需缩到 240px 并缓存，体积能降到约 1/4。
const adminThumbMaxSide = 240

type adminThumbCacheEntry struct {
	modUnixNano int64
	size        int64
	data        []byte
}

var adminThumbCache sync.Map // livery id -> adminThumbCacheEntry

func (s *server) handleAdminLiveryThumb(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	var storedPath string
	if err := s.db.QueryRow(`SELECT thumbnail_path FROM liveries WHERE id = ?`, id).Scan(&storedPath); err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	absPath := s.resolveStoredAssetPath(storedPath)
	info, err := os.Stat(absPath)
	if err != nil || info.IsDir() {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if cached, ok := adminThumbCache.Load(id); ok {
		entry := cached.(adminThumbCacheEntry)
		if entry.modUnixNano == info.ModTime().UnixNano() && entry.size == info.Size() {
			c.Header("Content-Type", "image/jpeg")
			c.Header("Cache-Control", "public, max-age=86400")
			c.Data(http.StatusOK, "image/jpeg", entry.data)
			return
		}
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		// 不是可解码的图片（例如测试里的占位字节），原样返回避免页面直接裂图。
		c.File(absPath)
		return
	}
	preview := resizeBoxImage(src, adminThumbMaxSide)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, preview, &jpeg.Options{Quality: 78}); err != nil {
		c.File(absPath)
		return
	}
	data := out.Bytes()
	if len(data) >= len(raw) && len(raw) > 0 {
		// 缩完反而更大就不折腾。
		data = raw
		c.Header("Content-Type", "image/jpeg")
		c.Header("Cache-Control", "public, max-age=86400")
		c.Data(http.StatusOK, "image/jpeg", data)
		return
	}
	adminThumbCache.Store(id, adminThumbCacheEntry{
		modUnixNano: info.ModTime().UnixNano(),
		size:        info.Size(),
		data:        data,
	})
	c.Header("Content-Type", "image/jpeg")
	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, "image/jpeg", data)
}

// resizeBoxImage 用区域平均（box filter）把图片等比缩到最长边不超过 maxSide。
func resizeBoxImage(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || maxSide <= 0 || (w <= maxSide && h <= maxSide) {
		return src
	}
	nw, nh := w, h
	if w >= h {
		nw = maxSide
		nh = h * maxSide / w
	} else {
		nh = maxSide
		nw = w * maxSide / h
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy0 := y * h / nh
		sy1 := (y + 1) * h / nh
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < nw; x++ {
			sx0 := x * w / nw
			sx1 := (x + 1) * w / nw
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var r, g, bl, a, n uint64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					cr, cg, cb, ca := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r += uint64(cr)
					g += uint64(cg)
					bl += uint64(cb)
					a += uint64(ca)
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((r / n) >> 8),
				G: uint8((g / n) >> 8),
				B: uint8((bl / n) >> 8),
				A: uint8((a / n) >> 8),
			})
		}
	}
	return dst
}
