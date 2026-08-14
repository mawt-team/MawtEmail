# 数据库脚本导出目录

本目录存放由 `scripts/export-db.ps1` 生成的**合并建库快照**，用于审阅 schema 或离线建库。

- `schema.sql` — `migrations/` 全部迁移（按编号顺序）合并后的完整建库脚本
- 权威来源是 [`migrations/`](../migrations/) 目录（服务启动时自动按编号执行，无需手工导入本文件）

## 重新导出

```powershell
powershell -ExecutionPolicy Bypass -File scripts\export-db.ps1
```

每次新增迁移后运行一次即可刷新 `schema.sql`。

## 离线建库（可选）

```bash
createdb mawtemail
psql -U <user> -d mawtemail -f db/schema.sql
```

> 注意：`schema.sql` 只建表结构，不含任何数据；密钥、管理员账号由服务首次启动时生成。
