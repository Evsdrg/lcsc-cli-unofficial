package main

import "testing"

func TestMapAlias(t *testing.T) {
	cases := map[string]string{
		"TFT":   "LCD显示屏",
		"tft":   "LCD显示屏",
		"GPS":   "卫星定位模块",
		"功放":    "音频功率放大器",
		"mcu":   "单片机(MCU/MPU/SOC)",
		"空气质量":  "气体传感器",
		"颗粒物":   "PM2.5传感器",
		"光强":    "环境光传感器",
		"充电芯片":  "电池管理",
		"降压":    "DC-DC电源芯片",
		"cat.1": "2G/3G/4G/5G模块",
		"adc":   "模数转换芯片ADC",
		"flash": "NOR FLASH",
		"未知词":   "未知词", // 未命中别名，原样返回
	}
	for in, want := range cases {
		if got := mapAlias(in); got != want {
			t.Errorf("mapAlias(%q)=%q want %q", in, got, want)
		}
	}
}

func TestFilterCatalogTree(t *testing.T) {
	tree := []CatalogNode{
		{CatalogID: 1, CatalogName: "显示模块", SonList: []CatalogNode{
			{CatalogID: 11, CatalogName: "LCD显示屏", Count: 100},
			{CatalogID: 12, CatalogName: "OLED显示屏", Count: 50},
		}},
		{CatalogID: 2, CatalogName: "电阻", Count: 999},
	}
	got := filterCatalogTree(tree, "LCD")
	if len(got) != 1 || got[0].CatalogID != 1 {
		t.Fatalf("应只保留祖先节点 1，实际 %+v", got)
	}
	if len(got[0].SonList) != 1 || got[0].SonList[0].CatalogID != 11 {
		t.Fatalf("子节点应只剩 LCD 叶子，实际 %+v", got[0].SonList)
	}
}

func TestToProductRow(t *testing.T) {
	p := Product{
		Code: "C1", Model: "M1", BrandName: "WCH(沁恒)", Standard: "QFN-32",
		CatalogID: 11329, CatalogName: "单片机", TotalStock: 100, StockUnit: "个",
		JsWarehouseStock: 40, GdWarehouseStock: 60, PackageUnit: "圆盘", PackageNumber: 3000,
		MinWholeNumber: 3000, ProductWeight: 0.001, ProductCycle: "normal",
		CouponAmount: 9, CouponThreshold: 10, PriceList: []PriceBreak{{1, 9, 3.29}},
	}
	r := toProductRow(p)
	if r.Brand != "WCH(沁恒)" || r.Stock != 100 || r.StockJS != 40 || r.StockGD != 60 {
		t.Fatalf("toProductRow 字段映射错误: %+v", r)
	}
	if r.Coupon.Amount != 9 || r.Coupon.Threshold != 10 {
		t.Fatalf("coupon 映射错误: %+v", r.Coupon)
	}
	if r.PriceBreaks[0].Price != 3.29 {
		t.Fatalf("priceBreaks 映射错误: %+v", r.PriceBreaks)
	}
}
