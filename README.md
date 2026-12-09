# lcsc-cli

立创商城（szlcsc.com，嘉立创 / LCSC 体系）元器件查询命令行工具。**Go 单二进制、零运行时依赖、可交叉编译分发**，同时附带一份 `SKILL.md` 供 agent 作为 skill 使用。

> 非官方、只读接口，无需登录。接口随时可能变动，请控制调用频率并遵守站点条款。

## 安装 / 构建

```bash
make build        # 生成 ./lcsc-cli
make dist         # 交叉编译到 dist/（linux/darwin/windows × amd64/arm64）
```

或直接 `go build -o lcsc-cli .`（Go 1.21+，用到泛型）。

## 用法

```bash
lcsc-cli search "STM32F103" --limit 5          # 关键词搜索，自动带库存与起价
lcsc-cli search "10k 0603" --sort 8            # 按库存降序
lcsc-cli part C8734                            # 单料详情：参数/阶梯价/库存/PDF
lcsc-cli part STM32F103C8T6                    # 也可用型号
lcsc-cli substitute C8734                      # 替代料（含相似度/标签）
lcsc-cli part C8734 --json                     # 任意命令加 --json 供程序消费
```

### 示例输出

```
$ lcsc-cli search STM32F103 --limit 3
C编号    型号             品牌         封装               库存     起价
C8734  STM32F103C8T6  ST(意法半导体)  LQFP-48(7x7)     25749  8.83
C8323  STM32F103RCT6  ST(意法半导体)  LQFP-64(10x10)   60     16.24
C8304  STM32F103CBT6  ST(意法半导体)  LQFP-48(7x7)     1227   12.19
```

## 退出码

`0` 成功 · `1` 用法/参数错误 · `2` 未查到 · `3` 接口/网络错误

## 数据来源与实现要点

| 子命令 | 立创接口 |
|---|---|
| `search` | `so.szlcsc.com/phone/p/product/search`（拿列表+catalogId）→ `list.szlcsc.com/phone/p/product/list?catalog=...`（补库存/阶梯价） |
| `part` | 上述搜索定位 → `item.szlcsc.com/phone/p/{productSignId}`（参数/PDF）+ 列表接口补价 |
| `substitute` | `icsearch.szlcsc.com/phone/p/sub/list?mainCode=Cxxx` |

关键坑（实测）：

- 搜索接口 `product/search` **不含可靠价格库存**，必须按 `catalogId` 回查 `product/list`。
- `product/list` **必须带 `catalog` 参数**，否则 `402 目录不存在`。
- 仓库常见的 `product/price/stock` 接口有签名参数 `s` 未逆向、且实测 `code:500`，**不要用**，价格走 `product/list`。
- 请求需伪装移动端 UA（`iPhone…uni-app` + `X-Lc-Source: Ios` + `Origin/Referer: m.szlcsc.com`）。

## 目录结构

```
main.go      CLI 入口、子命令、表格/JSON 输出
client.go    立创接口封装（HTTP + 泛型响应解码）
types.go     数据结构
util.go      小工具
SKILL.md     agent skill 定义（何时用、参数、字段、退出码）
```

## License

仅供个人研究/自用。接口归立创商城所有，请遵守其服务条款。
