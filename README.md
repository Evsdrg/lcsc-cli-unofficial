# lcsc-cli

> ⚠️ **非官方（第三方）工具**：本项目为个人开发，与立创商城 / 嘉立创 / LCSC 无任何隶属、授权或背书关系。

立创商城（嘉立创 LCSC）元器件查询命令行工具。Go 单二进制，无运行时依赖，跨平台（Linux/macOS/Windows × amd64/arm64）。

## 安装

```
make build        # 或 go build -o lcsc-cli .
```

## 命令

| 命令 | 用途 |
|---|---|
| `search "<关键词>"` | 搜料 |
| `part <C编号\|型号>` | 单料详情（参数、阶梯价、库存、交期、手册链接） |
| `resolve <型号>` | 型号对应的全部 C 号（不同品牌/封装/包装） |
| `filter --catalog <id>` | 按分类 + 品牌/封装/参数/价格筛选 |
| `substitute <C编号> --price` | 替代料并比价 |
| `pdf <C编号> --out <目录>` | 下载数据手册 / 认证 |
| `eda <C编号> --out <目录>` | 导出 EasyEDA 符号 / 封装 |
| `bom <文件>` | BOM 批量核算 |
| `catalogs` | 分类树 |
| `login` / `logout` / `status` | 登录态 |
| `config` / `cache` | 配置 / 缓存 |

加 `--json` 输出结构化结果。

## 开发

```
make test     # 单元测试
make race     # 并发竞态检测
make dist     # 交叉编译 5 平台
```

## Skill

`skills/lcsc-parts/` 为 agent skill 包（`SKILL.md` + `references/`）。

## 说明

本项目使用非官方只读接口访问立创商城数据；接口与数据归立创商城所有，使用时请遵守其服务条款。

## 许可证

以 [Apache License 2.0](LICENSE) 发布（SPDX：`Apache-2.0`），详见 [NOTICE](NOTICE)。第三方依赖许可声明见 [THIRD-PARTY](THIRD-PARTY)。
