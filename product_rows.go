package main

type searchRow struct {
	Code          string `json:"code"`
	Model         string `json:"model"`
	Brand         string `json:"brand"`
	Package       string `json:"package"`
	CatalogID     int64  `json:"catalogId"`
	CatalogName   string `json:"catalogName,omitempty"`
	Stock         int64  `json:"stock"`
	StockUnit     string `json:"stockUnit,omitempty"`
	StockJS       int64  `json:"stockJs,omitempty"`
	StockGD       int64  `json:"stockGd,omitempty"`
	PackageUnit   string `json:"packageUnit,omitempty"`
	PackageNumber int64  `json:"packageNumber,omitempty"`
	PurchaseInfo
	Weight       float64      `json:"weight,omitempty"`
	ProductCycle string       `json:"productCycle,omitempty"`
	Coupon       couponView   `json:"coupon"`
	HasPrice     bool         `json:"hasPrice"`
	PriceBreaks  []PriceBreak `json:"priceBreaks,omitempty"`
	PriceText    string       `json:"-"`
}

type productRow struct {
	Code          string `json:"code"`
	Model         string `json:"model"`
	Brand         string `json:"brand"`
	Package       string `json:"package"`
	CatalogID     int64  `json:"catalogId"`
	CatalogName   string `json:"catalogName"`
	Stock         int64  `json:"stock"`
	StockUnit     string `json:"stockUnit"`
	StockJS       int64  `json:"stockJs,omitempty"`
	StockGD       int64  `json:"stockGd,omitempty"`
	PackageUnit   string `json:"packageUnit,omitempty"`
	PackageNumber int64  `json:"packageNumber,omitempty"`
	PurchaseInfo
	Weight       float64      `json:"weight,omitempty"`
	ProductCycle string       `json:"productCycle,omitempty"`
	Coupon       couponView   `json:"coupon"`
	PriceBreaks  []PriceBreak `json:"priceBreaks"`
}

type couponView struct {
	Amount    float64 `json:"amount"`
	Threshold float64 `json:"threshold"`
}

func toProductRow(p Product) productRow {
	return productRow{
		Code: p.Code, Model: p.Model, Brand: p.BrandName, Package: p.Standard,
		CatalogID: p.CatalogID, CatalogName: p.CatalogName,
		Stock: p.TotalStock, StockUnit: p.StockUnit, StockJS: p.JsWarehouseStock, StockGD: p.GdWarehouseStock,
		PackageUnit: p.PackageUnit, PackageNumber: p.PackageNumber,
		PurchaseInfo: purchaseInfo(p, nil),
		Weight:       p.ProductWeight, ProductCycle: p.ProductCycle,
		Coupon:      couponView{Amount: p.CouponAmount, Threshold: p.CouponThreshold},
		PriceBreaks: p.PriceList,
	}
}

func toSearchRow(p Product) searchRow {
	r := toProductRow(p)
	return searchRow{
		Code: r.Code, Model: r.Model, Brand: r.Brand, Package: r.Package,
		CatalogID: r.CatalogID, CatalogName: r.CatalogName,
		Stock: r.Stock, StockUnit: r.StockUnit, StockJS: r.StockJS, StockGD: r.StockGD,
		PackageUnit: r.PackageUnit, PackageNumber: r.PackageNumber,
		PurchaseInfo: r.PurchaseInfo, Weight: r.Weight, ProductCycle: r.ProductCycle, Coupon: r.Coupon,
		HasPrice: true, PriceBreaks: r.PriceBreaks, PriceText: firstPrice(r.PriceBreaks),
	}
}
