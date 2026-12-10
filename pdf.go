package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const hostAtta = "https://atta.szlcsc.com"

var rePdfDES = regexp.MustCompile(`pdfDESProductId"\s*:\s*"([A-Fa-f0-9]+)"`)

// resolveRef 把「C编号 或 型号」解析为 code / id / productSignId。
func resolveRef(ctx context.Context, c *Client, query string) (code, signID string, id int64, err error) {
	if reCcode.MatchString(strings.TrimSpace(query)) {
		code = strings.ToUpper(strings.TrimSpace(query))
		list, e := c.Search(ctx, code, 1, 10, 0, false)
		if e != nil {
			return "", "", 0, e
		}
		if h := pickExact(list, code); h != nil {
			return h.Code, h.ProductSignID, h.ID, nil
		}
		return "", "", 0, fmt.Errorf("%w: %s", errNotFound, code)
	}
	list, e := c.Search(ctx, query, 1, 10, 0, false)
	if e != nil {
		return "", "", 0, e
	}
	if len(list) == 0 {
		return "", "", 0, fmt.Errorf("%w: %q", errNotFound, query)
	}
	// 优先取型号名与查询完全一致的（忽略大小写）；否则提示歧义但仍取首个。
	pick := list[0]
	for _, it := range list {
		if strings.EqualFold(strings.TrimSpace(it.Model), strings.TrimSpace(query)) {
			pick = it
			break
		}
	}
	if len(list) > 1 && !strings.EqualFold(strings.TrimSpace(pick.Model), strings.TrimSpace(query)) {
		var codes []string
		for _, it := range list {
			codes = append(codes, fmt.Sprintf("%s(%s)", it.Code, it.Model))
		}
		fmt.Fprintf(os.Stderr, "⚠ %q 命中多个型号，已取首个 %s；如需指定请直接用 C 编号。候选: %s\n",
			query, pick.Code, strings.Join(codes, " / "))
	}
	return pick.Code, pick.ProductSignID, pick.ID, nil
}

// PDFFiles 取某料的全部附件（规格书 + 认证/材料声明），带完整下载地址。
func (c *Client) PDFFiles(ctx context.Context, code string, id int64) ([]PDFFile, error) {
	// 1) 从 PC 详情页提取 pdfDESProductId（= annexNumber）
	annex, err := c.pdfDESID(ctx, id)
	if err != nil {
		return nil, err
	}
	if annex == "" {
		return nil, fmt.Errorf("未能从详情页提取 annexNumber")
	}
	// 2) 调附件接口
	p := url.Values{}
	p.Set("productCode", code)
	p.Set("annexNumber", annex)
	r, err := getJSON[pdfAnnexResult](ctx, c, hostSearch+"/product/showProductPDFAndPCB", p)
	if err != nil {
		return nil, err
	}
	var out []PDFFile
	// 规格书正文：优先 fileList（真实 PDF 附件），它比 fileTypeVOList 里的 fileUrl 可靠
	// （后者在新版页面常为 null，linkAddress 只是原厂官网链接）。
	haveSpec := false
	for _, f := range r.FileList {
		if f.AnnexURL == "" {
			continue
		}
		out = append(out, PDFFile{
			Category: "spec",
			Name:     f.AnnexRealName,
			URL:      hostAtta + ensureSlash(f.AnnexURL) + f.URLSign,
		})
		haveSpec = true
	}
	for _, ft := range r.FileTypeVOList {
		cat := "cert"
		if ft.FileType == "pdf_property" {
			cat = "spec"
		}
		for _, d := range ft.DetailVOList {
			if d.FileURL == "" {
				continue
			}
			if cat == "spec" && haveSpec {
				continue // 已由 fileList 提供
			}
			out = append(out, PDFFile{
				Category: cat,
				Name:     d.FileName,
				URL:      hostAtta + ensureSlash(d.FileURL) + d.URLSign,
			})
		}
	}
	// 回退：部分商品 detail.pdfUrl 为空、附件接口也不给附件，只有顶层 pdfLink
	// （指向原厂官网的直链，如 ti.com）。此前完全忽略该字段，导致有手册却报「未查到」。
	if !haveSpec && r.PDFLink != "" {
		for _, pf := range out {
			if pf.Category == "spec" {
				haveSpec = true
				break
			}
		}
		if !haveSpec {
			out = append(out, PDFFile{
				Category: "spec",
				Name:     code + "_规格书_原厂链接.pdf",
				URL:      r.PDFLink,
				External: true,
			})
		}
	}
	return out, nil
}

// pdfDESID 抓 PC 详情页 HTML 并正则提取 pdfDESProductId。
func (c *Client) pdfDESID(ctx context.Context, id int64) (string, error) {
	u := fmt.Sprintf("%s/%d.html", hostItem, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36")
	cl := &http.Client{Transport: c.http.Transport, Timeout: 20 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("商品详情页 %d: HTTP %d", id, resp.StatusCode)
	}
	body, err := readResponseBody(resp.Body, 4<<20)
	if err != nil {
		return "", fmt.Errorf("商品详情页 %d: %w", id, err)
	}
	m := rePdfDES.FindSubmatch(body)
	if m == nil {
		return "", nil
	}
	return string(m[1]), nil
}

// DownloadFile 下载单个文件到 dir，返回保存路径。
func (c *Client) DownloadFile(ctx context.Context, file PDFFile, dir, saveName string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.UA)
	cl := &http.Client{Transport: c.http.Transport, Timeout: 120 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if saveName == "" {
		saveName = sanitizeName(file.Name)
	}
	path := filepath.Join(dir, saveName)
	if err := writeArtifact(path, resp.Body); err != nil {
		return "", err
	}
	return path, nil
}

// cmdPDF 处理 pdf 子命令。
func cmdPDF(ctx context.Context, c *Client, query string, f flags) int {
	if query == "" {
		fmt.Fprintln(os.Stderr, "用法: lcsc-cli pdf <C编号|型号> [--type spec|cert|all] [--out 目录] [--list] [--json]")
		return 1
	}
	code, signID, id, err := resolveRef(ctx, c, query)
	if err != nil {
		return failErr(err)
	}

	ptype := f.ptype
	if ptype == "" {
		ptype = "spec"
	}

	// 收集文件
	var files []PDFFile
	switch ptype {
	case "spec", "all":
		det, err := c.Detail(ctx, signID)
		if err != nil {
			return failErr(err)
		}
		if det.PdfURL != "" {
			files = append(files, PDFFile{
				Category: "spec",
				Name:     fmt.Sprintf("%s_%s_规格书.pdf", code, det.Model),
				URL:      hostAtta + ensureSlash(det.PdfURL),
			})
		}
		// 新版商品的 detail.pdfUrl 可能为空，回退到附件接口的 fileList。
		if len(files) == 0 && ptype == "spec" {
			all, err := c.PDFFiles(ctx, code, id)
			if err != nil {
				return failErr(fmt.Errorf("查询 %s 规格书: %w", code, err))
			}
			for _, pf := range all {
				if pf.Category == "spec" {
					files = append(files, pf)
					break
				}
			}
		}
	}
	if ptype == "cert" || ptype == "all" {
		all, err := c.PDFFiles(ctx, code, id)
		if err != nil {
			return failErr(err)
		}
		for _, pf := range all {
			if pf.Category == "cert" || (ptype == "all" && pf.Category == "spec" && len(files) == 0) {
				files = append(files, pf)
			}
		}
	}
	if len(files) == 0 {
		return failEmpty()
	}

	if f.json && (f.list || f.out == "") {
		return emitJSON(map[string]interface{}{"code": code, "files": files})
	}

	if f.list {
		for _, pf := range files {
			fmt.Printf("[%s] %s\n    %s\n", pf.Category, pf.Name, pf.URL)
		}
		return 0
	}

	dir := f.out
	if dir == "" {
		dir = "."
	}
	if !f.json {
		fmt.Printf("%s 附件 %d 个，下载到 %s\n", code, len(files), dir)
	}
	paths := make([]string, 0, len(files))
	failed := make([]string, 0)
	for _, pf := range files {
		path, err := c.DownloadFile(ctx, pf, dir, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "下载 %s: %v\n", pf.Name, err)
			failed = append(failed, pf.Name)
			continue
		}
		paths = append(paths, path)
		if !f.json {
			fmt.Printf("  ✓ %s\n", path)
		}
	}
	if f.json {
		if outputStatus := emitJSON(map[string]any{"code": code, "files": files, "written": paths, "failed": failed}); outputStatus != 0 {
			return outputStatus
		}
	}
	if len(failed) > 0 {
		return failErr(fmt.Errorf("%d/%d 个附件下载失败", len(failed), len(files)))
	}
	return 0
}

func ensureSlash(s string) string {
	if strings.HasPrefix(s, "/") {
		return s
	}
	return "/" + s
}

var reBadName = regexp.MustCompile(`[\\/:*?"<>|\r\n\t]+`)

func sanitizeName(s string) string {
	s = reBadName.ReplaceAllString(s, "_")
	s = strings.TrimSpace(s)
	if s == "" {
		s = "download.pdf"
	}
	return s
}
