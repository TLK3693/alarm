package stats

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
)

// MapCooldown защищает от спама скриншотами одного и того же региона.
type MapCooldown struct {
	mu   sync.Mutex
	last map[string]time.Time
	ttl  time.Duration
}

func NewMapCooldown(ttl time.Duration) *MapCooldown {
	return &MapCooldown{
		last: make(map[string]time.Time),
		ttl:  ttl,
	}
}

func (c *MapCooldown) CanTake(region string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	lastTime, exists := c.last[region]
	if exists && time.Since(lastTime) < c.ttl {
		return false
	}

	c.last[region] = time.Now()
	return true
}

var _regionCoords = map[string]string{
	"Дебальцево":     "https://radar-map.ru/?z=12.50&lon=38.35119&lat=48.37500",
	"Горловка":       "https://radar-map.ru/?z=13.77&lon=37.99825&lat=48.30527",
	"Ростов-на-Дону": "https://radar-map.ru/?z=11.59&lon=39.74531&lat=47.20204",
	"Краснодар":      "https://radar-map.ru/?z=12.17&lon=38.97216&lat=45.03209",
}

const _hideUIScript = `
(function() {
    // 1. Скрываем все элементы в body, кроме .main
    Array.from(document.body.children).forEach(function(el) {
        if (!el.classList.contains('main')) {
            el.style.display = 'none';
        }
    });
    
    // 2. Внутри .main скрываем всё, кроме .map-wrap
    var main = document.querySelector('.main');
    if (main) {
        Array.from(main.children).forEach(function(el) {
            if (!el.classList.contains('map-wrap')) {
                el.style.display = 'none';
            }
        });
    }
    
    // 3. Внутри .map-wrap оставляем только #map
    var mapWrap = document.querySelector('.map-wrap');
    if (mapWrap) {
        Array.from(mapWrap.children).forEach(function(el) {
            if (el.id !== 'map') {
                el.style.display = 'none';
            }
        });
    }
    
    // 4. Заставляем #map занять весь экран
    var map = document.getElementById('map');
    if (map) {
        map.style.position = 'fixed';
        map.style.top = '0';
        map.style.left = '0';
        map.style.width = '100vw';
        map.style.height = '100vh';
        map.style.zIndex = '999999';
        map.style.margin = '0';
        map.style.padding = '0';
    }
    
    // 5. Убираем скроллы и отступы у страницы
    document.documentElement.style.overflow = 'hidden';
    document.body.style.overflow = 'hidden';
    document.body.style.margin = '0';
    document.body.style.padding = '0';
    
    // 6. Принудительно обновляем размер карты
    window.dispatchEvent(new Event('resize'));
})();
`

// CaptureRegion делает скриншот карты для указанного региона.
func CaptureRegion(ctx context.Context, region string) ([]byte, error) {
	// Попытка 1: По координатам URL
	if url, ok := _regionCoords[region]; ok {
		buf, err := captureByURL(ctx, url)
		if err == nil && len(buf) > 30000 {
			return buf, nil
		}
		slog.Warn("map shot: URL method failed or empty, falling back to UI search", "region", region, "err", err, "size", len(buf))
	}

	// Попытка 2: Через поиск в интерфейсе
	return captureBySearch(ctx, region)
}

func captureByURL(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, chromedp.DefaultExecAllocatorOptions[:]...)
	defer cancelAlloc()

	taskCtx, cancelTask := chromedp.NewContext(allocCtx)
	defer cancelTask()

	// 1. Устанавливаем размер видимой области 1280x720
	if err := chromedp.Do(taskCtx, chromedp.EmulateViewport(1280, 720)); err != nil {
		return nil, fmt.Errorf("set viewport: %w", err)
	}

	// 2. Навигация
	if err := chromedp.Do(taskCtx, chromedp.Navigate(url)); err != nil {
		return nil, fmt.Errorf("navigate: %w", err)
	}

	// 3. Скрываем лишний UI (ПЕРВЫЙ РАЗ - сразу после загрузки)
	if _, err := chromedp.Run(taskCtx, chromedp.Evaluate[any](_hideUIScript)); err != nil {
		slog.Warn("map shot: failed to hide UI", "err", err)
	}

	// 4. Ждем, пока OpenLayers отрисует тайлы карты
	waitScript := `
		new Promise((resolve) => {
			let checks = 0;
			const interval = setInterval(() => {
				if (document.querySelector('#map canvas') || checks > 20) {
					clearInterval(interval);
					resolve(true);
				}
				checks++;
			}, 500);
		})
	`
	if _, err := chromedp.Run(taskCtx, chromedp.Evaluate[any](waitScript, chromedp.EvalAwaitPromise)); err != nil {
		slog.Warn("map shot: wait for canvas failed", "err", err)
	}

	// 5. Скрываем UI ВТОРОЙ РАЗ (на случай, если элементы подгрузились позже)
	if _, err := chromedp.Run(taskCtx, chromedp.Evaluate[any](_hideUIScript)); err != nil {
		slog.Warn("map shot: failed to hide UI (second pass)", "err", err)
	}

	// 6. Дополнительная пауза для тайлов
	if err := chromedp.Do(taskCtx, chromedp.Sleep(2*time.Second)); err != nil {
		return nil, fmt.Errorf("sleep: %w", err)
	}

	// 7. Скриншот
	buf, err := chromedp.Run(taskCtx, chromedp.CaptureScreenshot())
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}

	return buf, nil
}

func captureBySearch(ctx context.Context, region string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, chromedp.DefaultExecAllocatorOptions[:]...)
	defer cancelAlloc()

	taskCtx, cancelTask := chromedp.NewContext(allocCtx)
	defer cancelTask()

	if err := chromedp.Do(taskCtx, chromedp.EmulateViewport(1280, 720)); err != nil {
		return nil, fmt.Errorf("set viewport: %w", err)
	}

	// 1. Открываем главную страницу
	if err := chromedp.Do(taskCtx, chromedp.Navigate("https://radar-map.ru/")); err != nil {
		return nil, fmt.Errorf("navigate: %w", err)
	}

	// 2. Скрываем UI (ПЕРВЫЙ РАЗ)
	if _, err := chromedp.Run(taskCtx, chromedp.Evaluate[any](_hideUIScript)); err != nil {
		slog.Warn("map shot: failed to hide UI", "err", err)
	}

	// 3. Кликаем по поиску
	err := chromedp.Do(taskCtx,
		chromedp.Sleep(2*time.Second),
		chromedp.Click("#btnGeoSearchToggle"),
		chromedp.Sleep(500*time.Millisecond),
	)
	if err != nil {
		return nil, fmt.Errorf("open search: %w", err)
	}

	// 4. Вводим название города и нажимаем Enter
	err = chromedp.Do(taskCtx,
		chromedp.WaitVisible("#geoSearchCity"),
		chromedp.SendKeys("#geoSearchCity", region),
		chromedp.Sleep(1*time.Second),
		chromedp.SendKeys("#geoSearchCity", "\r"), // Enter
	)
	if err != nil {
		return nil, fmt.Errorf("type region: %w", err)
	}

	// 5. Ждем, пока карта перелетит и отрисуется
	waitScript := `
		new Promise((resolve) => {
			let checks = 0;
			const interval = setInterval(() => {
				if (document.querySelector('#map canvas') || checks > 20) {
					clearInterval(interval);
					resolve(true);
				}
				checks++;
			}, 500);
		})
	`
	if _, err := chromedp.Run(taskCtx, chromedp.Evaluate[any](waitScript, chromedp.EvalAwaitPromise)); err != nil {
		slog.Warn("map shot: wait for canvas failed", "err", err)
	}

	// 6. Скрываем UI ВТОРОЙ РАЗ
	if _, err := chromedp.Run(taskCtx, chromedp.Evaluate[any](_hideUIScript)); err != nil {
		slog.Warn("map shot: failed to hide UI (second pass)", "err", err)
	}

	// 7. Дополнительная пауза
	if err := chromedp.Do(taskCtx, chromedp.Sleep(2*time.Second)); err != nil {
		return nil, fmt.Errorf("sleep: %w", err)
	}

	// 8. Скриншот
	buf, err := chromedp.Run(taskCtx, chromedp.CaptureScreenshot())
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}

	return buf, nil
}
