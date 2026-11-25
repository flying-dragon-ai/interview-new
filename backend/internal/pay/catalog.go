package pay

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"unicode/utf16"
)

type Sku struct {
	SKU         string `json:"sku"`
	Subject     string `json:"subject"`
	Amount      string `json:"amount"`
	Description string `json:"description,omitempty"`
}

// ← 改这里：商品与价格
var defaultCatalog = [...]Sku{
	{SKU: "practice_5", Subject: "群面模拟 5 场", Amount: "9.90", Description: "5 场完整群面练习，含 AI 报告"},
	{SKU: "practice_20", Subject: "群面模拟 20 场", Amount: "29.90", Description: "20 场完整群面练习，含 AI 报告"},
	{SKU: "practice_50", Subject: "群面模拟 50 场", Amount: "59.90", Description: "50 场完整群面练习，含 AI 报告"},
}

var skuPattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func validateSku(sku Sku) (Sku, error) {
	if !skuPattern.MatchString(sku.SKU) {
		return Sku{}, fmt.Errorf("商品 sku 非法（只允许小写字母/数字/下划线/短横线，≤32）：%s", sku.SKU)
	}
	if sku.Subject == "" || len(utf16.Encode([]rune(sku.Subject))) > 256 {
		return Sku{}, fmt.Errorf("商品 subject 非法（1-256 字符）：%s", sku.SKU)
	}
	cents, ok := parseAmountCents(sku.Amount)
	if !ok {
		return Sku{}, fmt.Errorf("商品 amount 非法（元，两位小数）：%s = %s", sku.SKU, sku.Amount)
	}
	if !cents.IsInt64() || cents.Int64() < 1 || cents.Int64() > 100_000_000*100 {
		return Sku{}, fmt.Errorf("商品 amount 超出范围 [0.01, 100000000]：%s = %s", sku.SKU, sku.Amount)
	}
	sku.Amount = formatAmountCents(cents)
	return sku, nil
}

func parseCatalog(raw string) ([]Sku, error) {
	var payload any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, err
	}
	items, ok := payload.([]any)
	if !ok || len(items) == 0 {
		return nil, errors.New("ALIPAY_PAY_CATALOG 必须是非空数组")
	}
	catalog := make([]Sku, 0, len(items))
	for _, item := range items {
		obj, _ := item.(map[string]any)
		// As in RegExp.test in the TS validator, amount may be coerced to
		// text; in all cases the validated catalog holds a fixed-point string.
		sku, err := validateSku(Sku{
			SKU:         stringField(obj, "sku"),
			Subject:     stringField(obj, "subject"),
			Amount:      amountText(obj["amount"]),
			Description: stringField(obj, "description"),
		})
		if err != nil {
			return nil, err
		}
		catalog = append(catalog, sku)
	}
	return catalog, nil
}

func loadCatalog(getenv func(string) string) []Sku {
	if raw := env(getenv, "ALIPAY_PAY_CATALOG"); raw != "" {
		catalog, err := parseCatalog(raw)
		if err == nil {
			return catalog
		}
		log.Printf("[payCatalog] ALIPAY_PAY_CATALOG 解析失败，回退默认目录： %v", err)
	}
	catalog := make([]Sku, len(defaultCatalog))
	for i, sku := range defaultCatalog {
		validated, err := validateSku(sku)
		if err != nil {
			panic(err)
		}
		catalog[i] = validated
	}
	return catalog
}

type catalogState struct {
	once  sync.Once
	items []Sku
}

var catalogCache atomic.Pointer[catalogState]

func init() { ResetCatalogCache() }

func cachedCatalog(getenv func(string) string) []Sku {
	state := catalogCache.Load()
	state.once.Do(func() { state.items = loadCatalog(getenv) })
	return state.items
}

// Catalog returns a copy of the env-override or default catalog.
func Catalog(getenv func(string) string) []Sku {
	return slices.Clone(cachedCatalog(getenv))
}

func FindSku(getenv func(string) string, sku string) *Sku {
	for _, item := range cachedCatalog(getenv) {
		if item.SKU == sku {
			return &item
		}
	}
	return nil
}

// ResetCatalogCache invalidates the cached snapshot for future calls.
func ResetCatalogCache() {
	catalogCache.Store(new(catalogState))
}
