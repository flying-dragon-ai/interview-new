package pay

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

var wantDefaultCatalog = []Sku{
	{SKU: "practice_5", Subject: "群面模拟 5 场", Amount: "9.90", Description: "5 场完整群面练习，含 AI 报告"},
	{SKU: "practice_20", Subject: "群面模拟 20 场", Amount: "29.90", Description: "20 场完整群面练习，含 AI 报告"},
	{SKU: "practice_50", Subject: "群面模拟 50 场", Amount: "59.90", Description: "50 场完整群面练习，含 AI 报告"},
}

func catalogEnv(raw string) func(string) string {
	return mapGetenv(map[string]string{"ALIPAY_PAY_CATALOG": raw})
}

func TestCatalogDefaults(t *testing.T) {
	ResetCatalogCache()
	t.Cleanup(ResetCatalogCache)
	getenv := catalogEnv("")
	items := Catalog(getenv)
	if !reflect.DeepEqual(items, wantDefaultCatalog) {
		t.Fatalf("default catalog = %#v, want %#v", items, wantDefaultCatalog)
	}
	idPattern := regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	pricePattern := regexp.MustCompile(`^\d+\.\d{2}$`)
	for _, item := range items {
		if !idPattern.MatchString(item.SKU) || !pricePattern.MatchString(item.Amount) {
			t.Errorf("invalid default item: %#v", item)
		}
	}
	if got := FindSku(getenv, "practice_5"); got == nil || *got != wantDefaultCatalog[0] {
		t.Errorf("FindSku(practice_5) = %#v", got)
	}
	if got := FindSku(getenv, "nope"); got != nil {
		t.Errorf("FindSku(nope) = %#v, want nil", got)
	}
}

func TestCatalogOverrides(t *testing.T) {
	maxSubject := strings.Repeat("😀", 128)
	maxSKU := strings.Repeat("a", 32)
	for _, tt := range []struct {
		name, raw string
		want      []Sku
	}{
		{"normalized override", `[{"sku":"custom_1","subject":"自定义商品","amount":"1.5"}]`, []Sku{{SKU: "custom_1", Subject: "自定义商品", Amount: "1.50"}}},
		{"lower amount limit", `[{"sku":"custom-1","subject":"自定义商品","amount":"0.01","description":"说明"}]`, []Sku{{SKU: "custom-1", Subject: "自定义商品", Amount: "0.01", Description: "说明"}}},
		{"upper limits", `[{"sku":"` + maxSKU + `","subject":"` + maxSubject + `","amount":"100000000"}]`, []Sku{{SKU: maxSKU, Subject: maxSubject, Amount: "100000000.00"}}},
		{"numeric amount coerced by TS validator", `[{"sku":"custom_1","subject":"自定义商品","amount":1.5}]`, []Sku{{SKU: "custom_1", Subject: "自定义商品", Amount: "1.50"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ResetCatalogCache()
			t.Cleanup(ResetCatalogCache)
			getenv := catalogEnv(" \n" + tt.raw + "\t ")
			if got := Catalog(getenv); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Catalog = %#v, want %#v", got, tt.want)
			}
			if got := FindSku(getenv, tt.want[0].SKU); got == nil || *got != tt.want[0] {
				t.Errorf("FindSku = %#v, want %#v", got, tt.want[0])
			}
		})
	}
}

func TestCatalogInvalidOverrideFallsBack(t *testing.T) {
	for _, tt := range []struct{ name, raw string }{
		{"invalid JSON", "{ not json"},
		{"non-array", `{"sku":"p1","subject":"练习","amount":"1.00"}`},
		{"null", `null`},
		{"empty array", `[]`},
		{"null entry", `[null]`},
		{"bad SKU", `[{"sku":"P1","subject":"练习","amount":"1.00"}]`},
		{"long SKU", `[{"sku":"` + strings.Repeat("a", 33) + `","subject":"练习","amount":"1.00"}]`},
		{"wrong field case", `[{"SKU":"p1","subject":"练习","amount":"1.00"}]`},
		{"missing subject", `[{"sku":"p1","amount":"1.00"}]`},
		{"long subject in UTF-16", `[{"sku":"p1","subject":"` + strings.Repeat("😀", 129) + `","amount":"1.00"}]`},
		{"amount whitespace", `[{"sku":"p1","subject":"练习","amount":" 1.00"}]`},
		{"fraction under one cent", `[{"sku":"p1","subject":"练习","amount":"0.001"}]`},
		{"zero amount", `[{"sku":"p1","subject":"练习","amount":"0.00"}]`},
		{"too expensive", `[{"sku":"p1","subject":"练习","amount":"100000000.01"}]`},
		{"invalid second item rejects whole override", `[{"sku":"p1","subject":"练习","amount":"1.0"},{"sku":"p2","subject":"练习","amount":"bad"}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ResetCatalogCache()
			t.Cleanup(ResetCatalogCache)
			if got := Catalog(catalogEnv(tt.raw)); !reflect.DeepEqual(got, wantDefaultCatalog) {
				t.Errorf("invalid override did not fall back: %#v", got)
			}
		})
	}
}

func TestCatalogCache(t *testing.T) {
	ResetCatalogCache()
	t.Cleanup(ResetCatalogCache)
	var reads atomic.Int32
	getenv := func(key string) string {
		reads.Add(1)
		if key != "ALIPAY_PAY_CATALOG" {
			t.Errorf("unexpected env key %s", key)
		}
		return `[{"sku":"p1","subject":"练习","amount":"1.50"}]`
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			items := Catalog(getenv)
			if len(items) != 1 || items[0].Amount != "1.50" {
				t.Errorf("bad cached contents: %#v", items)
				return
			}
			items[0].Amount = "0.01" // not allowed to change the shared snapshot
		})
	}
	wg.Wait()
	if got := reads.Load(); got != 1 {
		t.Errorf("read env %d times, want 1", got)
	}
	item := FindSku(catalogEnv(""), "p1")
	if item == nil || item.Amount != "1.50" {
		t.Fatalf("cached override changed: %#v", item)
	}
	item.Amount = "0.01"
	if got := FindSku(catalogEnv(""), "p1"); got == nil || got.Amount != "1.50" {
		t.Errorf("FindSku leaked a mutable cache reference: %#v", got)
	}
	ResetCatalogCache()
	if got := Catalog(catalogEnv("")); !reflect.DeepEqual(got, wantDefaultCatalog) {
		t.Errorf("cache did not reset: %#v", got)
	}
}

func TestSkuJSON(t *testing.T) {
	for _, tt := range []struct {
		item Sku
		want string
	}{
		{Sku{SKU: "p1", Subject: "练习", Amount: "0.01"}, `{"sku":"p1","subject":"练习","amount":"0.01"}`},
		{Sku{SKU: "p1", Subject: "练习", Amount: "0.01", Description: "说明"}, `{"sku":"p1","subject":"练习","amount":"0.01","description":"说明"}`},
	} {
		got, err := json.Marshal(tt.item)
		if err != nil || string(got) != tt.want {
			t.Errorf("json.Marshal = %s, %v, want %s", got, err, tt.want)
		}
	}
}
