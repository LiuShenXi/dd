package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCarpoolBuyURL(t *testing.T) {
	for _, link := range []string{"https://shop.example/product/one?sku=two&ref=site", "https://shop.example/#/buy/123", "https://shop.example:8443/商品"} {
		require.True(t, validCarpoolBuyURL(link), link)
	}
	for _, link := range []string{
		"", "http://shop.example", "https://", "javascript:alert(1)", "//shop.example", "https://user:pass@shop.example",
		"https://shop.example/?api%5Fkey=bad", "https://shop.example/#/buy?%74oken=bad", "https://shop.example/?client_secret=bad",
		"https://shop.example/path?sessionTOKEN=bad", "https://shop.example/?passWd=bad", "https://shop.example/?q=%GG",
		"https://shop.example:65536", "https://shop.example/\n", "https://shop.example/\\", "https://shop.example/" + strings.Repeat("x", 2048),
	} {
		require.False(t, validCarpoolBuyURL(link), link)
	}
}
