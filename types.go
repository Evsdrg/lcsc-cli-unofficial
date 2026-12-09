package main

// PriceBreak 阶梯价格。EndNumber == -1 表示该档无上限。
type PriceBreak struct {
	StartNumber int64   `json:"startNumber"`
	EndNumber   int64   `json:"endNumber"`
	Price       float64 `json:"price"`
}

// SearchProduct 搜索接口返回的单个条目（该接口不含可靠价格/库存）。
type SearchProduct struct {
	ID            int64  `json:"id"`
	ProductSignID string `json:"productSignId"`
	Code          string `json:"code"`
	Model         string `json:"model"`
	Name          string `json:"name"`
	BrandID       int64  `json:"brandId"`
	BrandName     string `json:"brandName"`
	Standard      string `json:"standard"`
	CatalogID     int64  `json:"catalogId"`
	CatalogName   string `json:"catalogName"`
	Image         string `json:"image"`
	StockStatus   string `json:"productStockStatus"`
}

// Product 列表接口返回的条目（含可靠库存与阶梯价）。
type Product struct {
	ID                 int64        `json:"id"`
	ProductSignID      string       `json:"productSignId"`
	Code               string       `json:"code"`
	Model              string       `json:"model"`
	BrandID            int64        `json:"brandId"`
	BrandName          string       `json:"brandName"`
	Standard           string       `json:"standard"`
	CatalogID          int64        `json:"catalogId"`
	CatalogName        string       `json:"catalogName"`
	TotalStock         int64        `json:"totalStockNumber"`
	JsWarehouseStock   int64        `json:"jsWarehouseStockNumber"`
	GdWarehouseStock   int64        `json:"gdWarehouseStockNumber"`
	StockUnit          string       `json:"stockUnit"`
	PackageUnit        string       `json:"packageUnit"`
	PackageNumber      int64        `json:"packageNumber"`
	MinWholeNumber     int64        `json:"minWholeNumber"`
	SplitRatio         int64        `json:"splitRatio"`
	ProductWeight      float64      `json:"productWeight"`
	ProductCycle       string       `json:"productCycle"`
	ProductStockStatus string       `json:"productStockStatus"`
	IsShowPrice        bool         `json:"isShowPrice"`
	CouponAmount       float64      `json:"couponAmount"`
	CouponThreshold    float64      `json:"couponThresholdMoney"`
	PriceList          []PriceBreak `json:"priceList"`
}

// Detail 型号详情（参数表 + 数据手册）。
type Detail struct {
	Code           string                 `json:"code"`
	Model          string                 `json:"model"`
	Name           string                 `json:"name"`
	BrandName      string                 `json:"brandName"`
	Standard       string                 `json:"standard"`
	CatalogID      int64                  `json:"catalogId"`
	CatalogName    string                 `json:"catalogName"`
	Image          string                 `json:"image"`
	PdfURL         string                 `json:"pdfUrl"`
	Param          map[string]interface{} `json:"param"`
	TotalStock     int64                  `json:"totalStockNumber"`
	StockUnit      string                 `json:"stockUnit"`
	PriceList      []PriceBreak           `json:"priceList"`
	MinBuyNumber   int64                  `json:"minBuyNumber"`
	MaxBuyNumber   int64                  `json:"maxBuyNumber"`
	PackageUnit    string                 `json:"packageUnit"`
	PackageNumber  int64                  `json:"packageNumber"`
	SplitRatio     int64                  `json:"splitRatio"`
	MinWholeNumber int64                  `json:"minWholeNumber"`
}

// Substitute 替代料条目。
type Substitute struct {
	ProductCode   string   `json:"productCode"`
	ProductSignID string   `json:"productSignId"`
	ProductModel  string   `json:"productModel"`
	BrandName     string   `json:"brandName"`
	CatalogName   string   `json:"catalogName"`
	EncapStandard string   `json:"encapStandard"`
	ProductDesc   string   `json:"productDesc"`
	SimScore      float64  `json:"simScore"`
	SubLabel      []string `json:"subLabel"`
}

// ---- 筛选 facet ----

type FacetItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Count int    `json:"count"`
}

type ParamFacet struct {
	ParameterName      string   `json:"parameterName"`
	ParameterCode      string   `json:"parameterCode"`
	ParameterValueList []string `json:"parameterValueList"`
}

// Facets 是列表接口返回的聚合筛选面。
type Facets struct {
	Total     int          `json:"total"`
	Brands    []FacetItem  `json:"brands,omitempty"`
	Standards []FacetItem  `json:"standards,omitempty"`
	Arranges  []FacetItem  `json:"arranges,omitempty"`
	Params    []ParamFacet `json:"params,omitempty"`
}

// ---- 分类树 ----

type CatalogNode struct {
	CatalogID   int64         `json:"catalogId"`
	CatalogName string        `json:"catalogName"`
	ParentID    int64         `json:"parentId"`
	Count       int64         `json:"count"`
	SonList     []CatalogNode `json:"sonList,omitempty"`
}

// ---- 内部响应结构 ----

type searchResult struct {
	ProductList []SearchProduct `json:"productList"`
}

type listResult struct {
	ProductList []Product    `json:"productList"`
	Total       int          `json:"total"`
	GroupBrand  []FacetItem  `json:"groupBrand"`
	GroupStd    []FacetItem  `json:"groupStandard"`
	GroupArr    []FacetItem  `json:"groupArrange"`
	ParamList   []ParamFacet `json:"paramList"`
}

type subResult struct {
	SubList struct {
		Domestic []Substitute `json:"domestic"`
		Overseas []Substitute `json:"overseas"`
	} `json:"subList"`
}

type catalogBrandResult struct {
	CatalogList []CatalogNode `json:"catalogList"`
}

// PDFFile 是一个可下载的附件（规格书/认证/材料声明）。
type PDFFile struct {
	Category string `json:"category"` // spec | cert
	Name     string `json:"name"`
	URL      string `json:"url"` // 完整下载地址
}

// pdfAnnexResult 对应 showProductPDFAndPCB 的 result。
type pdfAnnexResult struct {
	FileTypeVOList []struct {
		FileType     string `json:"fileType"`
		DetailVOList []struct {
			FileName string `json:"fileName"`
			FileURL  string `json:"fileUrl"`
			URLSign  string `json:"urlSign"`
		} `json:"detailVOList"`
	} `json:"fileTypeVOList"`
}
