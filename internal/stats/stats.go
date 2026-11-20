package stats

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log/slog"
	"os"
	"sort"
	"time"

	_ "embed" // <-- добавьте этот импорт

	charts "github.com/vicanso/go-charts/v2"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/alarm/internal/alert"
)

func init() {
	tt, err := opentype.Parse(goregular.TTF)
	if err != nil {
		slog.Error("stats: parse goregular ttf failed", "err", err)
		return
	}
	face, err := opentype.NewFace(tt, &opentype.FaceOptions{
		Size:    13,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		slog.Error("stats: create goregular face failed", "err", err)
		return
	}
	_ttfFace = face
}

var CityGroups = map[string][]string{
	"Горловка":       {"Горловка"},
	"Дебальцево":     {"Дебальцево"},
	"Краснодар":      {"Краснодар"},
	"Ростов-на-Дону": {"Ростов-на-Дону"},
}

const _fontName = "cyrillic"

var (
	_fontInstalled bool
	_ttfFace       font.Face
)

func installFont() {
	if _fontInstalled {
		return
	}
	fontPath := "DejaVuSans.ttf"
	data, err := os.ReadFile(fontPath)
	if err != nil {
		slog.Warn("stats: font file not found, fallback to latin-only", "path", fontPath)
		return
	}

	if err := charts.InstallFont(_fontName, data); err != nil {
		slog.Error("stats: install font for charts failed", "err", err)
	} else {
		fnt, err := charts.GetFont(_fontName)
		if err == nil {
			charts.SetDefaultFont(fnt)
		}
	}

	tt, err := opentype.Parse(data)
	if err != nil {
		slog.Error("stats: parse ttf for image failed", "err", err)
	} else {
		_ttfFace, err = opentype.NewFace(tt, &opentype.FaceOptions{
			Size:    13,
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err != nil {
			slog.Error("stats: create ttf face failed", "err", err)
		}
	}

	_fontInstalled = true
}

func mskLocation() *time.Location {
	return time.FixedZone("MSK", 3*3600)
}

// HourlyReport строит гистограмму по часам с разбивкой по городам.
// HourlyReport строит линейный график по часам с разбивкой по городам через image/draw.
func HourlyReport(records []alert.Alert, now time.Time) ([]byte, error) {
	installFont()
	nowMSK := now.In(mskLocation())
	title := fmt.Sprintf("Сообщения по часам (МСК, 24ч) · %s", nowMSK.Format("02.01.2006 15:04"))

	// Сортируем названия городов для стабильного порядка линий и легенды
	var cityNames []string
	for name := range CityGroups {
		cityNames = append(cityNames, name)
	}
	sort.Strings(cityNames)

	seriesData := make(map[string][]int)
	maxVal := 0

	for _, cityName := range cityNames {
		cities := CityGroups[cityName]
		counts := make([]int, 24)
		for _, r := range records {
			if now.Sub(r.Date) <= 24*time.Hour && now.Sub(r.Date) >= 0 {
				for _, c := range cities {
					if r.City == c {
						counts[r.Date.In(mskLocation()).Hour()]++
						break
					}
				}
			}
		}
		for _, v := range counts {
			if v > maxVal {
				maxVal = v
			}
		}
		seriesData[cityName] = counts
	}

	if maxVal == 0 {
		maxVal = 1
	}

	// Параметры холста
	const (
		width         = 1000
		height        = 500
		paddingLeft   = 70
		paddingRight  = 40
		paddingTop    = 70
		paddingBottom = 90
	)

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)

	// Заголовок
	drawText(img, paddingLeft, 40, title, color.Black)

	plotLeft := paddingLeft
	plotRight := width - paddingRight
	plotTop := paddingTop
	plotBottom := height - paddingBottom
	plotWidth := plotRight - plotLeft
	plotHeight := plotBottom - plotTop

	gridColor := color.RGBA{R: 230, G: 230, B: 230, A: 255}

	// Сетка и деления по оси Y
	divisions := 5
	for i := 0; i <= divisions; i++ {
		val := float64(maxVal) * float64(divisions-i) / float64(divisions)
		y := plotTop + i*plotHeight/divisions

		if i < divisions {
			drawLine(img, plotLeft, y, plotRight, y, gridColor) // горизонтальная линия сетки
		}
		drawLine(img, plotLeft-5, y, plotLeft, y, color.Black) // засечка
		label := fmt.Sprintf("%.0f", val)
		drawText(img, plotLeft-35, y+5, label, color.Black)
	}

	// Деления и подписи по оси X (часы 00:00 - 23:00)
	stepX := float64(plotWidth) / 23.0
	for h := 0; h < 24; h++ {
		x := plotLeft + int(float64(h)*stepX)
		drawLine(img, x, plotBottom, x, plotBottom+5, color.Black)
		if h%2 == 0 { // подписываем каждый 2-й час, чтобы текст не слипался
			label := fmt.Sprintf("%02d:00", h)
			drawText(img, x-16, plotBottom+22, label, color.Black)
		}
	}

	// Основные оси X и Y
	drawLine(img, plotLeft, plotTop, plotLeft, plotBottom, color.Black)
	drawLine(img, plotLeft, plotBottom, plotRight, plotBottom, color.Black)

	cityColors := map[string]color.RGBA{
		"Горловка":       {R: 46, G: 125, B: 50, A: 255},
		"Дебальцево":     {R: 249, G: 168, B: 37, A: 255},
		"Краснодар":      {R: 25, G: 118, B: 210, A: 255},
		"Ростов-на-Дону": {R: 198, G: 40, B: 40, A: 255},
	}

	// Отрисовка линий и точек для каждого города
	for _, cityName := range cityNames {
		counts := seriesData[cityName]
		col, ok := cityColors[cityName]
		if !ok {
			col = color.RGBA{R: 128, G: 128, B: 128, A: 255}
		}

		var prevX, prevY int
		for h := 0; h < 24; h++ {
			x := plotLeft + int(float64(h)*stepX)
			y := plotBottom - int(float64(counts[h])/float64(maxVal)*float64(plotHeight))

			if h > 0 {
				drawThickLine(img, prevX, prevY, x, y, col, 2)
			}
			// Точка-маркер (квадрат 5x5 px)
			draw.Draw(img, image.Rect(x-2, y-2, x+3, y+3), &image.Uniform{col}, image.Point{}, draw.Src)

			prevX, prevY = x, y
		}
	}

	// Легенда внизу холста
	legendX := plotLeft
	legendY := height - 25
	for _, cityName := range cityNames {
		col := cityColors[cityName]
		draw.Draw(img, image.Rect(legendX, legendY-10, legendX+14, legendY+2), &image.Uniform{col}, image.Point{}, draw.Src)
		drawText(img, legendX+20, legendY, cityName, color.Black)
		legendX += len([]rune(cityName))*8 + 45 // сдвигаем вправо для следующего элемента
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("hourly line encode: %w", err)
	}
	return buf.Bytes(), nil
}

// drawThickLine рисует линию заданной толщины между двумя точками (алгоритм Брезенхэма).
func drawThickLine(img *image.RGBA, x1, y1, x2, y2 int, c color.Color, thickness int) {
	dx := x2 - x1
	if dx < 0 {
		dx = -dx
	}
	dy := y2 - y1
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x1 < x2 {
		sx = 1
	}
	sy := -1
	if y1 < y2 {
		sy = 1
	}
	err := dx - dy

	half := thickness / 2
	for {
		draw.Draw(img, image.Rect(x1-half, y1-half, x1-half+thickness, y1-half+thickness), &image.Uniform{c}, image.Point{}, draw.Src)
		if x1 == x2 && y1 == y2 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

// drawCenteredText рисует текст, отцентрированный по горизонтали относительно centerX.
func drawCenteredText(img *image.RGBA, centerX, y int, text string, c color.Color) {
	face := _ttfFace
	if face == nil {
		face = basicfont.Face7x13
	}
	textWidth := font.MeasureString(face, text).Round()
	drawText(img, centerX-textWidth/2, y, text, c)
}

// TopRegions рисует вертикальную столбчатую диаграмму по городам вручную.
// Это гарантирует индивидуальные цвета и правильное расположение столбцов.
func TopRegions(records []alert.Alert, days int, now time.Time) ([]byte, error) {
	installFont()
	nowMSK := now.In(mskLocation())
	title := fmt.Sprintf("Города по упоминаниям (за %d дн.) · %s", days, nowMSK.Format("02.01.2006 15:04"))

	cutoff := now.AddDate(0, 0, -days)
	counts := make(map[string]int)
	for _, r := range records {
		if r.Date.After(cutoff) {
			for cityName, cities := range CityGroups {
				for _, c := range cities {
					if r.City == c {
						counts[cityName]++
					}
				}
			}
		}
	}

	type kv struct {
		Key   string
		Value int
	}
	var sorted []kv
	for k, v := range counts {
		sorted = append(sorted, kv{k, v})
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Value > sorted[j].Value
	})

	// Параметры холста
	const width = 900
	const height = 500
	const paddingLeft = 70
	const paddingRight = 30
	const paddingTop = 70
	const paddingBottom = 80
	const barWidth = 60
	const barGap = 40 // расстояние между столбцами

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)

	// Заголовок
	drawText(img, paddingLeft, 40, title, color.Black)

	// Находим максимум для масштабирования
	maxVal := 0
	for _, item := range sorted {
		if item.Value > maxVal {
			maxVal = item.Value
		}
	}
	if maxVal == 0 {
		maxVal = 1
	}

	// Границы области графика
	plotLeft := paddingLeft
	plotRight := width - paddingRight
	plotTop := paddingTop
	plotBottom := height - paddingBottom
	plotHeight := plotBottom - plotTop

	// Ось Y
	drawLine(img, plotLeft, plotTop, plotLeft, plotBottom, color.Black)
	// Ось X
	drawLine(img, plotLeft, plotBottom, plotRight, plotBottom, color.Black)

	// Деления по оси Y (5 делений)
	divisions := 5
	for i := 0; i <= divisions; i++ {
		val := float64(maxVal) * float64(divisions-i) / float64(divisions)
		y := plotTop + i*plotHeight/divisions
		drawLine(img, plotLeft-5, y, plotLeft, y, color.Black)
		label := fmt.Sprintf("%.0f", val)
		drawText(img, plotLeft-35, y+5, label, color.Black)
	}

	// Цвета для городов
	cityColors := map[string]color.RGBA{
		"Горловка":       {R: 46, G: 125, B: 50, A: 255},
		"Дебальцево":     {R: 249, G: 168, B: 37, A: 255},
		"Краснодар":      {R: 25, G: 118, B: 210, A: 255},
		"Ростов-на-Дону": {R: 198, G: 40, B: 40, A: 255},
	}

	// Рисуем столбцы
	startX := plotLeft + (plotRight-plotLeft-int((barWidth+barGap)*len(sorted)-barGap))/2
	for i, item := range sorted {
		x0 := startX + i*(barWidth+barGap)
		x1 := x0 + barWidth
		barHeight := int(float64(item.Value) / float64(maxVal) * float64(plotHeight))
		y0 := plotBottom - barHeight
		y1 := plotBottom

		col, ok := cityColors[item.Key]
		if !ok {
			col = color.RGBA{R: 128, G: 128, B: 128, A: 255}
		}

		// Столбец
		draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{col}, image.Point{}, draw.Src)

		// Подпись значения над столбцом
		valLabel := fmt.Sprintf("%d", item.Value)
		drawCenteredText(img, x0+barWidth/2, y0-5, valLabel, color.Black)

		// Подпись города под столбцом
		// Разбиваем длинные названия на две строки
		cityName := item.Key
		if len(cityName) > 10 {
			// Ищем пробел для переноса
			mid := len(cityName) / 2
			if cityName[mid] != ' ' {
				// Ищем ближайший пробел
				for j := mid; j < len(cityName); j++ {
					if cityName[j] == ' ' {
						mid = j
						break
					}
				}
			}
			if mid < len(cityName) && cityName[mid] == ' ' {
				line1 := cityName[:mid]
				line2 := cityName[mid+1:]
				drawCenteredText(img, x0+barWidth/2, plotBottom+20, line1, color.Black)
				drawCenteredText(img, x0+barWidth/2, plotBottom+35, line2, color.Black)
				continue
			}
		}
		drawCenteredText(img, x0+barWidth/2, plotBottom+20, cityName, color.Black)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("top regions encode: %w", err)
	}
	return buf.Bytes(), nil
}

// HeatmapReport рисует теплокарту с осями и легендой.
func HeatmapReport(records []alert.Alert, cityName string, days int, now time.Time) ([]byte, error) {
	nowMSK := now.In(mskLocation())
	title := fmt.Sprintf("Теплокарта: %s (за %d дн.) · %s", cityName, days, nowMSK.Format("02.01.2006 15:04"))

	grid := make([][]int, 7)
	for i := range grid {
		grid[i] = make([]int, 24)
	}

	cities, hasCity := CityGroups[cityName]
	if !hasCity {
		cities = []string{}
	}

	cutoff := now.AddDate(0, 0, -days)
	for _, r := range records {
		if r.Date.After(cutoff) {
			for _, c := range cities {
				if r.City == c {
					t := r.Date.In(mskLocation())
					grid[int(t.Weekday())][t.Hour()]++
					break
				}
			}
		}
	}

	maxVal := 0
	for _, row := range grid {
		for _, v := range row {
			if v > maxVal {
				maxVal = v
			}
		}
	}
	if maxVal == 0 {
		maxVal = 1
	}

	const cellSize = 30
	const paddingLeft = 80
	const paddingTop = 60
	const paddingRight = 150
	const paddingBottom = 40
	width := 24*cellSize + paddingLeft + paddingRight
	height := 7*cellSize + paddingTop + paddingBottom

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)

	drawText(img, paddingLeft, 30, title, color.Black)

	// В Go time.Weekday() начинается с воскресенья (0 = Sunday)
	daysOfWeek := []string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}
	for i, day := range daysOfWeek {
		y := paddingTop + i*cellSize + cellSize/2 + 5
		drawText(img, 30, y, day, color.Black)
	}
	for i := 0; i < 24; i++ {
		x := paddingLeft + i*cellSize + cellSize/2 - 7
		drawText(img, x, paddingTop-12, fmt.Sprintf("%d", i), color.Black)
	}

	baseColor := color.RGBA{R: 255, G: 248, B: 225, A: 255}
	darkColor := color.RGBA{R: 180, G: 0, B: 0, A: 255}

	for weekday := 0; weekday < 7; weekday++ {
		for hour := 0; hour < 24; hour++ {
			count := grid[weekday][hour]
			intensity := float64(count) / float64(maxVal)
			r := uint8(float64(baseColor.R)*(1-intensity) + float64(darkColor.R)*intensity)
			g := uint8(float64(baseColor.G)*(1-intensity) + float64(darkColor.G)*intensity)
			b := uint8(float64(baseColor.B)*(1-intensity) + float64(darkColor.B)*intensity)

			x0 := paddingLeft + hour*cellSize
			y0 := paddingTop + weekday*cellSize
			draw.Draw(img, image.Rect(x0, y0, x0+cellSize, y0+cellSize),
				&image.Uniform{color.RGBA{r, g, b, 255}}, image.Point{}, draw.Src)
		}
	}

	legendX := paddingLeft + 24*cellSize + 20
	drawText(img, legendX, paddingTop+12, "Макс.:", color.Black)

	step := float64(maxVal) / 5.0
	for i := 0; i < 5; i++ {
		intensity := float64(4-i) / 4.0
		r := uint8(float64(baseColor.R)*(1-intensity) + float64(darkColor.R)*intensity)
		g := uint8(float64(baseColor.G)*(1-intensity) + float64(darkColor.G)*intensity)
		b := uint8(float64(baseColor.B)*(1-intensity) + float64(darkColor.B)*intensity)

		y0 := paddingTop + 25 + i*cellSize
		draw.Draw(img, image.Rect(legendX, y0, legendX+cellSize, y0+cellSize),
			&image.Uniform{color.RGBA{r, g, b, 255}}, image.Point{}, draw.Src)

		upper := float64(maxVal) - float64(i)*step
		lower := upper - step

		rangeText := fmt.Sprintf("%.0f - %.0f", lower, upper)
		drawText(img, legendX+cellSize+8, y0+cellSize/2+5, rangeText, color.Black)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("heatmap encode: %w", err)
	}
	return buf.Bytes(), nil
}

// drawText рисует текст с использованием TTF, если он загружен.
func drawText(img *image.RGBA, x, y int, text string, c color.Color) {
	face := _ttfFace
	if face == nil {
		face = basicfont.Face7x13
	}
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

// drawLine рисует горизонтальную или вертикальную линию.
func drawLine(img *image.RGBA, x1, y1, x2, y2 int, c color.Color) {
	if y1 == y2 {
		// горизонтальная
		draw.Draw(img, image.Rect(x1, y1, x2+1, y2+1), &image.Uniform{c}, image.Point{}, draw.Src)
	} else if x1 == x2 {
		// вертикальная
		draw.Draw(img, image.Rect(x1, y1, x1+1, y2+1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
}
