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
	"Дебальцево":     "https://radar-map.ru/?z=11.50&lon=38.36083&lat=48.32934",
	"Горловка":       "https://radar-map.ru/?z=12.35&lon=37.99693&lat=48.30",
	"Ростов-на-Дону": "https://radar-map.ru/?z=10.00&lon=39.72&lat=47.23",
	"Краснодар":      "https://radar-map.ru/?z=10.00&lon=38.95980&lat=45.03",
}

// _hideUIScript удаляет лишние элементы и заставляет карту пересчитать размер окна
const _hideUIScript = `
(function() {
    document.querySelector('.top-chrome')?.remove();
    document.querySelector('.feed__scroll')?.remove();
    document.querySelector('.feed--overlay')?.remove();
    document.querySelector('.site-footer')?.remove();
    document.querySelectorAll('aside').forEach(el => el.remove());
    document.querySelector('#newsTicker')?.remove();
    document.querySelector('#serviceBanner')?.remove();

    var style = document.createElement('style');
    style.innerHTML = '.main, .map-wrap, #map { height: 100vh !important; width: 100vw !important; margin: 0 !important; padding: 0 !important; }';
    document.head.appendChild(style);

    window.dispatchEvent(new Event('resize'));
})();
`

func newBrowserContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancelTimeout := context.WithTimeout(ctx, timeout)

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.DisableGPU,
		chromedp.NoSandbox,
		chromedp.Flag("headless", true),
		chromedp.WindowSize(1200, 800),
	)

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	taskCtx, cancelTask := chromedp.NewContext(allocCtx)

	cancel := func() {
		cancelTask()
		cancelAlloc()
		cancelTimeout()
	}
	return taskCtx, cancel
}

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
	taskCtx, cancel := newBrowserContext(ctx, 35*time.Second)
	defer cancel()

	// 1. Открываем страницу и ждем загрузки карты
	if err := chromedp.Do(taskCtx,
		chromedp.Navigate(url),
		chromedp.Sleep(5*time.Second),
	); err != nil {
		return nil, fmt.Errorf("navigate: %w", err)
	}

	// 2. Удаляем лишний UI и даем карте подстроиться под 100vh
	// В captureByURL (строка 116):
	if err := chromedp.Do(taskCtx,
		chromedp.Evaluate[chromedp.Void](_hideUIScript),
		chromedp.Sleep(500*time.Millisecond),
	); err != nil {
		slog.Warn("map shot: failed to hide UI", "err", err)
	}

	// 3. Скриншот
	buf, err := chromedp.Run(taskCtx, chromedp.CaptureScreenshot())
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}

	return buf, nil
}

func captureBySearch(ctx context.Context, region string) ([]byte, error) {
	taskCtx, cancel := newBrowserContext(ctx, 45*time.Second)
	defer cancel()

	// 1. Открываем главную страницу
	if err := chromedp.Do(taskCtx,
		chromedp.Navigate("https://radar-map.ru/"),
		chromedp.Sleep(3*time.Second),
	); err != nil {
		return nil, fmt.Errorf("navigate: %w", err)
	}

	// 2. Открываем поиск, вводим город и жмем Enter (до удаления UI!)
	if err := chromedp.Do(taskCtx,
		chromedp.Click("#btnGeoSearchToggle"),
		chromedp.WaitVisible("#geoSearchCity"),
		chromedp.SendKeys("#geoSearchCity", region),
		chromedp.Sleep(1*time.Second),
		chromedp.SendKeys("#geoSearchCity", "\r"),
		chromedp.Sleep(4*time.Second), // Ждем перелета карты и загрузки тайлов
	); err != nil {
		return nil, fmt.Errorf("ui search: %w", err)
	}

	// 3. Теперь, когда карта на месте, удаляем лишние элементы
	if err := chromedp.Do(taskCtx,
		chromedp.Evaluate[chromedp.Void](_hideUIScript),
		chromedp.Sleep(500*time.Millisecond),
	); err != nil {
		slog.Warn("map shot: failed to hide UI", "err", err)
	}

	// 4. Скриншот
	buf, err := chromedp.Run(taskCtx, chromedp.CaptureScreenshot())
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}

	return buf, nil
}
