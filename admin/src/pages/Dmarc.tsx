import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, PageHeader, Pagination, Table, TableEmpty, Tr, Td, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface DMARCReport {
  id: number;
  from_domain: string;
  org_name: string;
  report_id: string;
  records: number;
  pass_count: number;
  received_at: string;
}

// DMARC 聚合报告列表
export default function Dmarc() {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const [reports, setReports] = useState<DMARCReport[]>([]);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const PAGE_SIZE = 20;

  async function load() {
    try {
      const r = await api.get<{ items: DMARCReport[]; total: number }>(`/admin/dmarc-reports?page=${page}&size=${PAGE_SIZE}`);
      setReports(r.items);
      setTotal(r.total);
    } catch (e) {
      toast(e instanceof Error ? e.message : "error");
    }
  }
  useEffect(() => { load(); /* eslint-disable-next-line */ }, [page]);

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("dmarc.title")}
        actions={
          <Button variant="ghost" size="sm" onClick={load}><RefreshCw className="size-3.5" /> {t("common.refresh")}</Button>
        }
      />
      <Card>
      <Table head={[t("dmarc.time"), t("dmarc.domain"), t("dmarc.org"), t("dmarc.records"), t("dmarc.pass")]}>
        {reports.map((r) => (
          <Tr key={r.id}>
            <Td className="whitespace-nowrap">{new Date(r.received_at).toLocaleString(locale, { hour12: false })}</Td>
            <Td>{r.from_domain}</Td>
            <Td className="max-w-40 truncate">{r.org_name || "-"}</Td>
            <Td>{r.records}</Td>
            <Td>
              <span className="text-ink-100 font-medium">{r.pass_count}</span>
              {r.records > 0 && <span className="text-ink-500"> ({Math.round((r.pass_count / r.records) * 100)}%)</span>}
            </Td>
          </Tr>
        ))}
      </Table>
      {reports.length === 0 && <TableEmpty colSpan={5} title={t("dmarc.empty")} />}
      <Pagination page={page} total={total} pageSize={PAGE_SIZE} onChange={setPage} />
    </Card>
    </div>
  );
}
