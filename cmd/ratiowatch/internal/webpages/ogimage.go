package webpages

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
)

const (
	ogWidth          = 1200
	ogHeight         = 630
	ogCacheMaxItems  = 512
	ogHighRatioFloor = 1_250_000
	ogLowRatioCeil   = 900_000
)

type ogCacheEntry struct {
	key  string
	png  []byte
	etag string
}

// ogImageCache is a bounded concurrency-safe LRU cache for server-rendered 1200x630 PNG OG images
// (带容量上限的并发安全 LRU 缓存，避免动态 OG PNG 反复编码造成 CPU 抖动与内存无限增长)
type ogImageCache struct {
	mu      sync.Mutex
	maxSize int
	order   *list.List
	items   map[string]*list.Element
}

func newOGImageCache(maxSize int) *ogImageCache {
	if maxSize <= 0 {
		maxSize = ogCacheMaxItems
	}
	return &ogImageCache{
		maxSize: maxSize,
		order:   list.New(),
		items:   make(map[string]*list.Element, maxSize),
	}
}

func (c *ogImageCache) Get(key string) ([]byte, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	elem, ok := c.items[key]
	if !ok {
		return nil, "", false
	}
	c.order.MoveToFront(elem)
	entry := elem.Value.(*ogCacheEntry)
	return entry.png, entry.etag, true
}

func (c *ogImageCache) Put(key string, payload []byte, etag string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		c.order.MoveToFront(elem)
		entry := elem.Value.(*ogCacheEntry)
		entry.png = payload
		entry.etag = etag
		return
	}
	entry := &ogCacheEntry{
		key:  key,
		png:  payload,
		etag: etag,
	}
	elem := c.order.PushFront(entry)
	c.items[key] = elem
	for c.order.Len() > c.maxSize {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.order.Remove(oldest)
		oldEntry := oldest.Value.(*ogCacheEntry)
		delete(c.items, oldEntry.key)
	}
}

func (c *ogImageCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		c.order.Remove(elem)
		delete(c.items, key)
	}
}

func (c *ogImageCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.order.Init()
	c.items = make(map[string]*list.Element, c.maxSize)
}

func computeOGETag(payload []byte) string {
	sum := sha256.Sum256(payload)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// RenderSnapshotOGPNG renders a pure-Go 1200x630 PNG share card for /og/r/{id}.png
// (纯 Go 零 CGO 渲染单次免 Key 查价快照的 1200x630 PNG 分享图)
func RenderSnapshotOGPNG(snap *PublicSnapshotDetail, baseURL string) ([]byte, error) {
	img := newOGCanvas()

	// Top brand header & zero-API-key badge (顶栏品牌标识与零 Key 验证徽章)
	drawOGHeader(img, "RATIOWATCH  //  PUBLIC RATIO SNAPSHOT", "ZERO API KEY VERIFIED")

	// Domain title & timestamp metadata (大号脱敏域名与采样时间/协议副标题)
	hostText := sanitizeOGASCII(snap.Host)
	if hostText == "" {
		hostText = "unknown-host"
	}
	hostScale := 6
	if len(hostText) > 22 {
		hostScale = 5
	}
	if len(hostText) > 28 {
		hostScale = 4
	}
	drawBitmapText(img, 56, 134, truncateASCII(hostText, 38), hostScale, true, ogInk)

	metaLine := fmt.Sprintf(
		"%s  |  %s  |  %s",
		FormatCST(snap.ProbedAt),
		FormatProtocolDisplay(snap.Protocol),
		sanitizeOGASCII(snap.RatioPath),
	)
	drawBitmapText(img, 56, 198, truncateASCII(metaLine, 68), 3, false, ogInkSecondary)

	// Up to 4 group multiplier metric cards (最多 4 个关键分组倍率卡片)
	const (
		cardTop    = 264
		cardHeight = 188
		cardGap    = 20
		cardLeft   = 56
		cardWidth  = 257
	)
	maxCards := 4
	shown := snap.Groups
	if len(shown) > maxCards {
		shown = shown[:maxCards]
	}

	if len(shown) == 0 {
		drawRoundedRect(img, cardLeft, cardTop, ogWidth-cardLeft*2, cardHeight, 14, ogSurface, ogCardBorder, 2)
		drawBitmapText(img, cardLeft+32, cardTop+78, "NO PUBLIC GROUPS RETURNED IN THIS SNAPSHOT", 3, true, ogInkSecondary)
	} else {
		for i, g := range shown {
			x := cardLeft + i*(cardWidth+cardGap)
			drawRoundedRect(img, x, cardTop, cardWidth, cardHeight, 14, ogSurface, ogCardBorder, 2)

			label := sanitizeOGASCII(g.Name)
			if label == "" {
				label = sanitizeOGASCII(g.GroupKey)
			}
			if label == "" {
				label = fmt.Sprintf("group-%d", i+1)
			}
			drawBitmapText(img, x+22, cardTop+28, truncateASCII(label, 14), 3, true, ogInkSecondary)

			valColor := ogPriActive
			if g.RatioMicros >= ogHighRatioFloor {
				valColor = ogBadInk
			} else if g.RatioMicros > 0 && g.RatioMicros <= ogLowRatioCeil {
				valColor = ogOkInk
			}
			ratioStr := FormatRatioMicrosASCII(g.RatioMicros)
			drawBitmapText(img, x+22, cardTop+84, truncateASCII(ratioStr, 9), 5, true, valColor)

			subKey := fmt.Sprintf("micros: %s", FormatInt64Grouped(g.RatioMicros))
			drawBitmapText(img, x+22, cardTop+146, truncateASCII(subKey, 18), 2, false, ogInkMuted)
		}
	}

	// Footer strip with objective summary and canonical short link (底栏客观摘要与永久短链水印)
	summary := fmt.Sprintf(
		"%s  |  RANGE %s - %s  |  MIT OPEN SOURCE",
		PluralizeEN(snap.GroupCount, "GROUP", "GROUPS"),
		FormatRatioMicrosASCII(snap.MinRatioMicros),
		FormatRatioMicrosASCII(snap.MaxRatioMicros),
	)
	shortURL := stripURLScheme(normalizeBaseURL(baseURL)) + "/r/" + sanitizeOGASCII(snap.ShortID)
	drawOGFooter(img, summary, shortURL)

	return encodePNG(img)
}

// RenderSiteOGPNG renders a pure-Go 1200x630 PNG archive card for /og/site/{host}.png
// (纯 Go 零 CGO 渲染单站倍率透明度档案的 1200x630 PNG 分享图，含客观指标与 30 天阶梯曲线)
func RenderSiteOGPNG(profile *PublicSiteProfile, baseURL string) ([]byte, error) {
	img := newOGCanvas()

	badgeText := "ZERO API KEY ARCHIVE"
	if profile.Site.VerifiedBadge == PublicBadgeOfficialVerified {
		badgeText = "OFFICIAL VERIFIED PUBLIC"
	}
	drawOGHeader(img, "RATIOWATCH  //  SITE TRANSPARENCY ARCHIVE", badgeText)

	hostText := sanitizeOGASCII(profile.Site.Host)
	if hostText == "" {
		hostText = "unknown-host"
	}
	hostScale := 6
	if len(hostText) > 22 {
		hostScale = 5
	}
	if len(hostText) > 28 {
		hostScale = 4
	}
	drawBitmapText(img, 56, 134, truncateASCII(hostText, 38), hostScale, true, ogInk)

	metaLine := fmt.Sprintf(
		"%s  |  %s  |  UPDATED %s",
		FormatProtocolDisplay(profile.Site.Protocol),
		sanitizeOGASCII(profile.Site.RatioPath),
		FormatCST(profile.Site.LastOKAt),
	)
	drawBitmapText(img, 56, 198, truncateASCII(metaLine, 70), 3, false, ogInkSecondary)

	// Left column: 3 KPI tiles (左侧 3 项客观量化 KPI 卡片)
	const (
		leftX   = 56
		leftW   = 440
		kpiTop  = 254
		kpiH    = 66
		kpiStep = 76
	)
	drawRoundedRect(img, leftX, kpiTop, leftW, kpiH, 12, ogSurface, ogCardBorder, 2)
	drawBitmapText(img, leftX+20, kpiTop+12, "PUBLIC GROUPS & RANGE", 2, false, ogInkMuted)
	rangeVal := fmt.Sprintf(
		"%s  %s - %s",
		PluralizeEN(profile.Site.GroupCount, "GRP", "GRPS"),
		FormatRatioMicrosASCII(profile.Site.MinRatioMicros),
		FormatRatioMicrosASCII(profile.Site.MaxRatioMicros),
	)
	drawBitmapText(img, leftX+20, kpiTop+34, truncateASCII(rangeVal, 24), 3, true, ogPriActive)

	drawRoundedRect(img, leftX, kpiTop+kpiStep, leftW, kpiH, 12, ogSurface, ogCardBorder, 2)
	drawBitmapText(img, leftX+20, kpiTop+kpiStep+12, "30D OBSERVED DAYS", 2, false, ogInkMuted)
	obsVal := fmt.Sprintf("%s  (MEDIAN %s)", PluralizeEN(profile.Site.ObservedDays, "DAY", "DAYS"), FormatRatioMicrosASCII(profile.Site.MedianRatioMicros))
	drawBitmapText(img, leftX+20, kpiTop+kpiStep+34, truncateASCII(obsVal, 24), 3, true, ogOkInk)

	drawRoundedRect(img, leftX, kpiTop+kpiStep*2, leftW, kpiH, 12, ogSurface, ogCardBorder, 2)
	drawBitmapText(img, leftX+20, kpiTop+kpiStep*2+12, "30D CHANGES / MAX HIKE", 2, false, ogInkMuted)
	chgColor := ogOkInk
	chgVal := "0 CHANGES  (ZERO HIKE)"
	if profile.Site.Changes30d > 0 {
		if profile.Site.MaxHikeBps30d > 0 {
			chgColor = ogBadInk
			chgVal = fmt.Sprintf("%s  %s", PluralizeEN(profile.Site.Changes30d, "CHANGE", "CHANGES"), FormatDeltaBps(profile.Site.MaxHikeBps30d))
		} else {
			chgVal = fmt.Sprintf("%s  (NO HIKE)", PluralizeEN(profile.Site.Changes30d, "CHANGE", "CHANGES"))
		}
	}
	drawBitmapText(img, leftX+20, kpiTop+kpiStep*2+34, truncateASCII(chgVal, 24), 3, true, chgColor)

	// Right column: 30-day genuine step chart box (右侧近 30 天真实观测阶梯走势区)
	const (
		chartX = 520
		chartY = 254
		chartW = 624
		chartH = 218
	)
	drawRoundedRect(img, chartX, chartY, chartW, chartH, 14, ogSurface, ogCardBorder, 2)
	drawBitmapText(img, chartX+22, chartY+18, "30D GENUINE STEP TREND (MEDIAN RATIO)", 2, true, ogInkSecondary)
	drawOGStepCurve(img, chartX+28, chartY+52, chartW-56, chartH-86, profile.DailyPoints)

	summary := "OBJECTIVE PUBLIC RECORDS  |  NO RATINGS  |  MIT OPEN SOURCE"
	siteURL := stripURLScheme(normalizeBaseURL(baseURL)) + "/site/" + sanitizeOGASCII(profile.Site.Host)
	drawOGFooter(img, summary, siteURL)

	return encodePNG(img)
}

func drawOGStepCurve(img *image.RGBA, x, y, w, h int, points []PublicDailyPoint) {
	// Horizontal grid lines (水平网格线)
	for i := 0; i <= 2; i++ {
		gy := y + (i*h)/2
		drawHLine(img, x, x+w, gy, ogLine)
	}
	if len(points) == 0 {
		drawBitmapText(img, x+24, y+h/2-8, "AWAITING MULTI-DAY PUBLIC OBSERVATIONS", 2, false, ogInkMuted)
		return
	}

	minVal := points[0].MedianRatioMicros
	maxVal := points[0].MedianRatioMicros
	for _, p := range points {
		v := p.MedianRatioMicros
		if v <= 0 {
			v = p.MaxRatioMicros
		}
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	span := maxVal - minVal
	pad := span / 5
	if pad < 100_000 {
		pad = 100_000
	}
	yMin := minVal - pad
	if yMin < 0 {
		yMin = 0
	}
	yMax := maxVal + pad
	if yMax <= yMin {
		yMax = yMin + 200_000
	}

	plotLeft := x + 76
	plotW := w - 88
	if plotW < 40 {
		plotW = 40
	}

	drawBitmapText(img, x, y-6, FormatRatioMicrosASCII(yMax), 2, false, ogInkMuted)
	drawBitmapText(img, x, y+h-12, FormatRatioMicrosASCII(yMin), 2, false, ogInkMuted)

	mapY := func(val int64) int {
		num := (val - yMin) * int64(h)
		den := yMax - yMin
		py := y + h - int(num/den)
		if py < y {
			return y
		}
		if py > y+h {
			return y + h
		}
		return py
	}

	n := len(points)
	prevX := plotLeft
	firstVal := points[0].MedianRatioMicros
	if firstVal <= 0 {
		firstVal = points[0].MaxRatioMicros
	}
	prevY := mapY(firstVal)

	if n == 1 {
		drawThickHLine(img, plotLeft, plotLeft+plotW, prevY, 4, ogPri)
		drawFilledCircle(img, plotLeft+plotW, prevY, 7, ogPri)
		return
	}

	for i := 1; i < n; i++ {
		val := points[i].MedianRatioMicros
		if val <= 0 {
			val = points[i].MaxRatioMicros
		}
		px := plotLeft + (i*plotW)/(n-1)
		py := mapY(val)
		segColor := ogPri
		if points[i].MaxHikeBps > 0 {
			segColor = ogBadInk
		}
		drawThickHLine(img, prevX, px, prevY, 4, ogPri)
		drawThickVLine(img, px, prevY, py, 4, segColor)
		prevX = px
		prevY = py
	}
	drawFilledCircle(img, prevX, prevY, 7, ogPri)
}

var (
	ogInk          = color.RGBA{R: 17, G: 24, B: 39, A: 255}
	ogInkSecondary = color.RGBA{R: 75, G: 85, B: 99, A: 255}
	ogInkMuted     = color.RGBA{R: 107, G: 114, B: 128, A: 255}
	ogSurface      = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	ogLine         = color.RGBA{R: 220, G: 229, B: 238, A: 255}
	ogOuterBorder  = color.RGBA{R: 191, G: 224, B: 240, A: 255}
	ogCardBorder   = color.RGBA{R: 213, G: 228, B: 239, A: 255}
	ogPri          = color.RGBA{R: 0, G: 136, B: 204, A: 255}
	ogPriActive    = color.RGBA{R: 0, G: 102, B: 153, A: 255}
	ogOkSoft       = color.RGBA{R: 233, G: 246, B: 239, A: 255}
	ogOkBorder     = color.RGBA{R: 183, G: 228, B: 204, A: 255}
	ogOkInk        = color.RGBA{R: 20, G: 108, B: 67, A: 255}
	ogBadInk       = color.RGBA{R: 156, G: 43, B: 49, A: 255}
)

func newOGCanvas() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, ogWidth, ogHeight))
	// Soft diagonal light gradient (#ffffff -> #e8f5fc) matching RatioWatch light theme (浅色渐变背景)
	for y := 0; y < ogHeight; y++ {
		for x := 0; x < ogWidth; x++ {
			t := (x + y) * 255 / (ogWidth + ogHeight)
			r := uint8(255 - (23*t)/255)
			g := uint8(255 - (10*t)/255)
			b := uint8(255 - (3*t)/255)
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	// Outer border frame (外框描边)
	drawRectOutline(img, 0, 0, ogWidth, ogHeight, 4, ogOuterBorder)
	// Top accent bar (顶部主题蓝高亮条)
	fillRect(img, 4, 4, ogWidth-8, 6, ogPri)
	return img
}

func drawOGHeader(img *image.RGBA, title, badge string) {
	// Brand square icon with pulse glyph (品牌图标)
	drawRoundedRect(img, 56, 44, 44, 44, 10, ogPri, ogPri, 1)
	drawThickHLine(img, 63, 70, 68, 3, ogSurface)
	drawLine(img, 70, 68, 75, 55, 3, ogSurface)
	drawLine(img, 75, 55, 81, 76, 3, ogSurface)
	drawLine(img, 81, 76, 86, 64, 3, ogSurface)
	drawThickHLine(img, 86, 93, 64, 3, ogSurface)

	drawBitmapText(img, 116, 56, title, 3, true, ogPriActive)

	// Right pill badge (右上角绿色零 Key 验证胶囊)
	badgeW := len(badge)*12 + 36
	if badgeW > 420 {
		badgeW = 420
	}
	bx := ogWidth - 56 - badgeW
	drawRoundedRect(img, bx, 46, badgeW, 40, 20, ogOkSoft, ogOkBorder, 2)
	drawBitmapText(img, bx+18, 59, badge, 2, true, ogOkInk)
}

func drawOGFooter(img *image.RGBA, leftText, rightURL string) {
	drawHLine(img, 56, ogWidth-56, 536, ogCardBorder)
	drawBitmapText(img, 56, 564, truncateASCII(leftText, 58), 2, false, ogInkSecondary)

	trimmedURL := truncateASCII(rightURL, 34)
	urlWidth := len(trimmedURL) * 18
	rx := ogWidth - 56 - urlWidth
	if rx < 640 {
		rx = 640
	}
	drawBitmapText(img, rx, 560, trimmedURL, 3, true, ogPriActive)
}

func encodePNG(img *image.RGBA) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("webpages: encode og png: %w", err)
	}
	return buf.Bytes(), nil
}

func stripURLScheme(raw string) string {
	s := strings.TrimPrefix(raw, "https://")
	s = strings.TrimPrefix(s, "http://")
	return strings.TrimRight(s, "/")
}

func sanitizeOGASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '×':
			b.WriteByte('x')
		case r >= 0x20 && r <= 0x7e:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func truncateASCII(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// Geometric drawing primitives (纯标准库像素级绘图原语)
func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	x0 := maxInt(x, b.Min.X)
	y0 := maxInt(y, b.Min.Y)
	x1 := minInt(x+w, b.Max.X)
	y1 := minInt(y+h, b.Max.Y)
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			img.SetRGBA(px, py, c)
		}
	}
}

func drawRectOutline(img *image.RGBA, x, y, w, h, thick int, c color.RGBA) {
	fillRect(img, x, y, w, thick, c)
	fillRect(img, x, y+h-thick, w, thick, c)
	fillRect(img, x, y, thick, h, c)
	fillRect(img, x+w-thick, y, thick, h, c)
}

func drawRoundedRect(img *image.RGBA, x, y, w, h, r int, fill, stroke color.RGBA, strokeW int) {
	if r < 0 {
		r = 0
	}
	if r*2 > w {
		r = w / 2
	}
	if r*2 > h {
		r = h / 2
	}
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			dx, dy := 0, 0
			if px < x+r {
				dx = (x + r) - px
			} else if px >= x+w-r {
				dx = px - (x + w - r - 1)
			}
			if py < y+r {
				dy = (y + r) - py
			} else if py >= y+h-r {
				dy = py - (y + h - r - 1)
			}
			dist2 := dx*dx + dy*dy
			if dx > 0 && dy > 0 && dist2 > r*r {
				continue
			}
			onEdge := px < x+strokeW || px >= x+w-strokeW || py < y+strokeW || py >= y+h-strokeW
			if !onEdge && dx > 0 && dy > 0 && r > strokeW && dist2 >= (r-strokeW)*(r-strokeW) {
				onEdge = true
			}
			if onEdge {
				img.SetRGBA(px, py, stroke)
			} else {
				img.SetRGBA(px, py, fill)
			}
		}
	}
}

func drawHLine(img *image.RGBA, x0, x1, y int, c color.RGBA) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	fillRect(img, x0, y, x1-x0+1, 1, c)
}

func drawThickHLine(img *image.RGBA, x0, x1, y, thick int, c color.RGBA) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	fillRect(img, x0, y-thick/2, x1-x0+1, thick, c)
}

func drawThickVLine(img *image.RGBA, x, y0, y1, thick int, c color.RGBA) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	fillRect(img, x-thick/2, y0, thick, y1-y0+1, c)
}

func drawLine(img *image.RGBA, x0, y0, x1, y1, thick int, c color.RGBA) {
	dx := absInt(x1 - x0)
	dy := absInt(y1 - y0)
	sx := 1
	if x0 > x1 {
		sx = -1
	}
	sy := 1
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		fillRect(img, x0-thick/2, y0-thick/2, thick, thick, c)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := err * 2
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func drawFilledCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for py := cy - r; py <= cy+r; py++ {
		for px := cx - r; px <= cx+r; px++ {
			dx := px - cx
			dy := py - cy
			if dx*dx+dy*dy <= r*r {
				img.SetRGBA(px, py, c)
			}
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// drawBitmapText renders clean scaled 5x7 pixel-grid ASCII glyphs without external font dependencies
// (渲染 5x7 矢量点阵字符，零外部字体与 CGO 依赖)
func drawBitmapText(img *image.RGBA, x, y int, text string, scale int, bold bool, c color.RGBA) {
	if scale < 1 {
		scale = 1
	}
	cursorX := x
	advance := 6 * scale
	for i := 0; i < len(text); i++ {
		ch := text[i]
		glyph, ok := font5x7[ch]
		if !ok {
			glyph = font5x7['?']
		}
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for col := 0; col < 5; col++ {
				if (bits>>(4-col))&1 == 1 {
					px := cursorX + col*scale
					py := y + row*scale
					fillRect(img, px, py, scale, scale, c)
					if bold {
						fillRect(img, px+1, py, scale, scale, c)
					}
				}
			}
		}
		cursorX += advance
	}
}

// font5x7 stores standard 5x7 monochrome bitmaps for printable ASCII (0x20..0x7E)
// (标准 5x7 可打印 ASCII 点阵字形表)
var font5x7 = map[byte][7]uint8{
	' ':  {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'!':  {0x04, 0x04, 0x04, 0x04, 0x04, 0x00, 0x04},
	'"':  {0x0A, 0x0A, 0x00, 0x00, 0x00, 0x00, 0x00},
	'#':  {0x0A, 0x1F, 0x0A, 0x0A, 0x1F, 0x0A, 0x00},
	'$':  {0x04, 0x0F, 0x14, 0x0E, 0x05, 0x1E, 0x04},
	'%':  {0x19, 0x19, 0x02, 0x04, 0x08, 0x13, 0x13},
	'&':  {0x0C, 0x12, 0x14, 0x08, 0x15, 0x12, 0x0D},
	'\'': {0x04, 0x04, 0x00, 0x00, 0x00, 0x00, 0x00},
	'(':  {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')':  {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	'*':  {0x00, 0x0A, 0x04, 0x1F, 0x04, 0x0A, 0x00},
	'+':  {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	',':  {0x00, 0x00, 0x00, 0x00, 0x04, 0x04, 0x08},
	'-':  {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'.':  {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	'/':  {0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10},
	'0':  {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1':  {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2':  {0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	'3':  {0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	'4':  {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5':  {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6':  {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7':  {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8':  {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9':  {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	':':  {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00},
	';':  {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x04, 0x08},
	'<':  {0x02, 0x04, 0x08, 0x10, 0x08, 0x04, 0x02},
	'=':  {0x00, 0x00, 0x1F, 0x00, 0x1F, 0x00, 0x00},
	'>':  {0x08, 0x04, 0x02, 0x01, 0x02, 0x04, 0x08},
	'?':  {0x0E, 0x11, 0x01, 0x02, 0x04, 0x00, 0x04},
	'@':  {0x0E, 0x11, 0x17, 0x15, 0x17, 0x10, 0x0E},
	'A':  {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B':  {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C':  {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D':  {0x1E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x1E},
	'E':  {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F':  {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G':  {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H':  {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I':  {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J':  {0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C},
	'K':  {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L':  {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M':  {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N':  {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O':  {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P':  {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q':  {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R':  {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S':  {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T':  {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U':  {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V':  {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W':  {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X':  {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y':  {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z':  {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'[':  {0x0E, 0x08, 0x08, 0x08, 0x08, 0x08, 0x0E},
	'\\': {0x10, 0x08, 0x08, 0x04, 0x02, 0x02, 0x01},
	']':  {0x0E, 0x02, 0x02, 0x02, 0x02, 0x02, 0x0E},
	'^':  {0x04, 0x0A, 0x11, 0x00, 0x00, 0x00, 0x00},
	'_':  {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1F},
	'`':  {0x08, 0x04, 0x00, 0x00, 0x00, 0x00, 0x00},
	'a':  {0x00, 0x00, 0x0E, 0x01, 0x0F, 0x11, 0x0F},
	'b':  {0x10, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x1E},
	'c':  {0x00, 0x00, 0x0E, 0x10, 0x10, 0x11, 0x0E},
	'd':  {0x01, 0x01, 0x0F, 0x11, 0x11, 0x11, 0x0F},
	'e':  {0x00, 0x00, 0x0E, 0x11, 0x1F, 0x10, 0x0E},
	'f':  {0x06, 0x08, 0x1E, 0x08, 0x08, 0x08, 0x08},
	'g':  {0x00, 0x00, 0x0F, 0x11, 0x0F, 0x01, 0x0E},
	'h':  {0x10, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x11},
	'i':  {0x04, 0x00, 0x0C, 0x04, 0x04, 0x04, 0x0E},
	'j':  {0x02, 0x00, 0x06, 0x02, 0x02, 0x12, 0x0C},
	'k':  {0x10, 0x10, 0x12, 0x14, 0x18, 0x14, 0x12},
	'l':  {0x0C, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'm':  {0x00, 0x00, 0x1A, 0x15, 0x15, 0x15, 0x15},
	'n':  {0x00, 0x00, 0x1E, 0x11, 0x11, 0x11, 0x11},
	'o':  {0x00, 0x00, 0x0E, 0x11, 0x11, 0x11, 0x0E},
	'p':  {0x00, 0x00, 0x1E, 0x11, 0x1E, 0x10, 0x10},
	'q':  {0x00, 0x00, 0x0F, 0x11, 0x0F, 0x01, 0x01},
	'r':  {0x00, 0x00, 0x16, 0x19, 0x10, 0x10, 0x10},
	's':  {0x00, 0x00, 0x0F, 0x10, 0x0E, 0x01, 0x1E},
	't':  {0x08, 0x08, 0x1E, 0x08, 0x08, 0x09, 0x06},
	'u':  {0x00, 0x00, 0x11, 0x11, 0x11, 0x13, 0x0D},
	'v':  {0x00, 0x00, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'w':  {0x00, 0x00, 0x11, 0x11, 0x15, 0x15, 0x0A},
	'x':  {0x00, 0x00, 0x11, 0x0A, 0x04, 0x0A, 0x11},
	'y':  {0x00, 0x00, 0x11, 0x11, 0x0F, 0x01, 0x0E},
	'z':  {0x00, 0x00, 0x1F, 0x02, 0x04, 0x08, 0x1F},
	'{':  {0x02, 0x04, 0x04, 0x08, 0x04, 0x04, 0x02},
	'|':  {0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'}':  {0x08, 0x04, 0x04, 0x02, 0x04, 0x04, 0x08},
	'~':  {0x00, 0x00, 0x08, 0x15, 0x02, 0x00, 0x00},
}
