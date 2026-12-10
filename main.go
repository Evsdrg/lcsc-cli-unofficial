package main

import (
	"context"
	"fmt"
	"os"
	"strings"
)

const usage = `lcsc-cli — 立创商城元器件查询（非官方第三方工具，只读接口）

用法:
  lcsc-cli search <关键词>                 按型号/关键词/C编号搜索（自动带库存与起价）
  lcsc-cli part <C编号|型号>               单料详情（参数/阶梯价/库存/数据手册）
  lcsc-cli substitute <C编号> [--price]       查替代料（--price 附库存/起价对比）
  lcsc-cli resolve <型号|C编号> [--all]        型号→全部候选 C 号（品牌/封装/库存/价格对比）
  lcsc-cli pdf <C编号|型号> [--type spec|cert|all] [--out 目录] [--list]
                                            下载数据手册/认证/材料声明
  lcsc-cli eda <C编号|型号> [--what symbol|footprint|both] [--out 目录]
                                            导出 EasyEDA 符号/封装 JSON
  lcsc-cli filter --catalog <id> [条件...] 按分类+条件筛选（品牌/封装/参数/价格/包装）
  lcsc-cli catalogs [--match 名称] [--leaf]  查看分类树（--match 支持口语别名; --leaf 仅列可用叶子）
  lcsc-cli bom [文件] [--qty N]            批量查 BOM（每行 C编号 [数量]；- 或省略读 stdin）
  lcsc-cli login --from-browser [会话]     从已登录浏览器导入 Cookie（复用登录态）
  lcsc-cli logout                          清除登录 Cookie
  lcsc-cli status                          查看登录态/缓存/Cookie
  lcsc-cli config show|set <k> <v>         配置（archive_enabled / stale_mode / ttl_hours）
  lcsc-cli cache clear                     清空本地缓存

通用参数:
  --json                 输出 JSON（供程序消费）
  --limit N              条数（默认 10，上限 30）
  --page N               页码（默认 1；search/filter 均支持）
  --sort N               0综合 1价格升 2价格降 6销量 8库存降 9库存升
  --stock                仅显示有库存（与默认行为一致，保留兼容）
  --preorder             包含需预定的料（默认只返回现货可购；现货/预定与真实起购量见输出「购买」列）

筛选参数（filter / search）:
  --catalog <id>         分类 id（用 catalogs 查）
  --keyword <词>         关键词
  --brand <id,id>        品牌 id（可逗号分隔，值见 facets.brands[].value）
  --package <封装>       封装，如 LQFP-48(7x7)，逗号分隔多个
  --param "名=值"        按参数名筛选；多值用逗号 OR，如 "CPU内核=RISC-V4C,STM8"
  --param "名>=值"       数值范围（主频/尺寸/RAM 等），用 >= <= > <，如 "CPU最大主频>=72MHz"
                         （单个范围最多展开 150 个档位，过多会提示缩小范围）
  --param "值@编码"      直接给参数编码，如 "ARM Cortex-M3@param_13056"
  --param "品牌=名称"    按品牌名筛选，如 "品牌=WCH(沁恒)"
  --param "封装=规格"    按封装名筛选，如 "封装=QFN-32(4x4)"
  --minprice <元> --maxprice <元>   价格区间
  --facets               附带输出可选筛选项（品牌/封装/参数取值）
  --raw                  filter 的 --json 返回原始字段（不统一为精简字段）

购买方式说明:
  现货可购（purchaseType=in_stock）  立创自有库存，起购量=拆零倍数 minOrderQty（阻容常见 100，芯片 1/5）
  需预定（purchaseType=preorder）     无现货；preorderKind=sourcing 为委托代采（起购量大，如 1000），
                                      stocked 为立创周期备货（常 1 起）。预定料价格需询价、交期较长。
  默认只查现货；无现货结果时会在 stderr 提示预定候选，加 --preorder 查看完整结果。

退出码: 0 成功; 1 用法/参数错误; 2 未查到; 3 接口/网络错误
`

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(os.Stdout, usage)
		if len(args) == 0 {
			return 1
		}
		return 0
	}
	cmd := args[0]

	cfg, cfgExists := LoadConfig()

	// meta 命令（config/login/logout/cache/status）不需要首运行询问；其余命令首次运行时询问。
	switch cmd {
	case "config", "login", "logout", "cache", "status":
	default:
		cfg = InitIfNeeded(cfg, cfgExists)
	}

	// 这些子命令自带参数，跳过通用 flag 解析，直接分发。
	switch cmd {
	case "config":
		return cmdConfig(cfg, args[1:])
	case "login":
		return cmdLogin(context.Background(), args[1:])
	case "logout":
		return cmdLogout()
	case "status":
		return cmdStatus(context.Background(), cfg)
	case "cache":
		return cmdCache(cfg, args[1:])
	}

	f, pos, code := parseFlags(args[1:])
	if code != 0 {
		return code
	}
	if msg := checkFlagScope(cmd, args[1:]); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
		return 1
	}

	ctx := context.Background()
	c := NewClient(cfg)
	defer c.Close()
	query := strings.Join(pos, " ")

	switch cmd {
	case "search":
		return cmdSearch(ctx, c, query, f)
	case "filter":
		return cmdFilter(ctx, c, f)
	case "part":
		return cmdPart(ctx, c, query, f)
	case "substitute":
		return cmdSubstitute(ctx, c, query, f)
	case "catalogs":
		return cmdCatalogs(ctx, c, f)
	case "bom":
		file := ""
		if len(pos) > 0 {
			file = pos[0]
		}
		return cmdBom(ctx, c, file, f.qty, f.json)
	case "pdf":
		return cmdPDF(ctx, c, query, f)
	case "resolve":
		return cmdResolve(ctx, c, query, f)
	case "eda":
		return cmdEDA(ctx, c, query, f)
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", cmd)
		return 1
	}
}

// cmdCache 处理 cache 子命令（目前仅 clear）。
func cmdCache(cfg Config, args []string) int {
	if len(args) > 0 && args[0] == "clear" {
		c := NewClient(cfg)
		defer c.Close()
		if err := c.store.Clear(); err != nil && !os.IsNotExist(err) {
			return failErr(err)
		}
		fmt.Println("缓存已清空")
		return 0
	}
	fmt.Fprintln(os.Stderr, "用法: lcsc-cli cache clear")
	return 1
}
