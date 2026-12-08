import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { api } from "../api";
import { formatDateTime } from "../labels";
import { dateValue } from "../lib/table";
import { siteKeySchema, type SiteKeyValues } from "../lib/schemas";
import { PageHeader } from "../components/PageHeader";
import { ErrorBanner } from "../components/feedback";
import { DataTable, type TableColumn } from "../components/DataTable";
import { StatusBadge } from "../components/StatusBadge";
import { ActionButton } from "../components/ActionButton";
import { Modal } from "../components/Modal";
import { Icons } from "../components/icons";
import { useToast } from "../components/Toast";
import { errorText, Field, FormError } from "../components/ui/form";
import type { SiteKey } from "../types/admin";

const KEYS = ["site-keys"];

// Keys of the exchange websites to the site API (siteapi, port 8090): each site
// has its own key, issued and revoked here (поручение пользователя 07.12.2026).
export default function SiteKeysPage() {
  const qc = useQueryClient();
  const toast = useToast();
  const [creating, setCreating] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [issued, setIssued] = useState<{ key: string; name: string } | null>(null);
  const q = useQuery({ queryKey: KEYS, queryFn: ({ signal }) => api<{ site_keys: SiteKey[] }>("/api/v1/admin/site-keys", { signal }) });

  async function create(values: SiteKeyValues) {
    const res = await api<{ site_key: SiteKey; key: string }>("/api/v1/admin/site-keys", {
      method: "POST",
      body: JSON.stringify({ name: values.name.trim(), description: values.description.trim() }),
    });
    setCreating(false);
    setDirty(false);
    setIssued({ key: res.key, name: res.site_key.name });
    await qc.invalidateQueries({ queryKey: KEYS });
  }

  async function revoke(k: SiteKey) {
    await api(`/api/v1/admin/site-keys/${k.id}/revoke`, { method: "POST" });
    await qc.invalidateQueries({ queryKey: KEYS });
  }

  const columns: TableColumn<SiteKey>[] = [
    { id: "name", header: "Сайт", value: k => `${k.name} ${k.description} ${k.key_prefix}`, cell: k => <><div className="font-medium">{k.name}</div>{k.description && <div className="text-[11px] text-muted">{k.description}</div>}</> },
    { id: "prefix", header: "Ключ", value: k => k.key_prefix, cell: k => <span className="font-mono text-[11px]">{k.key_prefix}…</span> },
    { id: "status", header: "Статус", value: k => k.status, cell: k => <StatusBadge status={k.status} /> },
    { id: "created", header: "Выпущен", value: k => dateValue(k.created_at), cell: k => <><div className="text-[11px]">{formatDateTime(k.created_at)}</div><div className="text-[10px] text-muted">{k.created_by}</div></> },
    { id: "revoked", header: "Отозван", value: k => dateValue(k.revoked_at ?? undefined), cell: k => k.revoked_at ? <><div className="text-[11px]">{formatDateTime(k.revoked_at)}</div><div className="text-[10px] text-muted">{k.revoked_by}</div></> : "—" },
    { id: "actions", header: "Действия", value: () => "", sortable: false, cell: k => k.status === "ACTIVE"
      ? <ActionButton onAction={() => revoke(k)} success={`Ключ сайта «${k.name}» отозван`} failure="Не удалось отозвать ключ"
          confirm={{ title: `Отозвать ключ сайта «${k.name}»?`, description: "Не позже чем через 5 секунд API сайта начнёт отвечать на этот ключ 401, и сайт перестанет получать котировки. Вернуть ключ нельзя: понадобится выпустить новый и заменить его на бэкенде сайта.", confirmLabel: "Отозвать", danger: true }}>
          Отозвать
        </ActionButton>
      : null },
  ];

  return <div className="space-y-4">
    <PageHeader title="Ключи сайтов" subtitle="Доступ сайтов биржи к API сайта (порт 8090): свой ключ у каждого сайта, заголовок X-API-Key"
      actions={<button type="button" className="btn" onClick={() => setCreating(true)}><Icons.plus size={14} />Выпустить ключ</button>} />
    {q.error && <ErrorBanner error={q.error} onRetry={() => q.refetch()} />}
    <DataTable urlState title="Ключи сайтов" rows={q.data?.site_keys ?? []} columns={columns} rowKey={k => k.id} loading={q.isLoading}
      onRefresh={() => void q.refetch()} refreshing={q.isFetching} searchPlaceholder="Сайт, описание, префикс…"
      emptyTitle="Ключей пока нет" emptyHint="Выпустите ключ для каждого сайта, который берёт данные из API сайта"
      summary={rows => [{ label: "Ключей", value: rows.length }, { label: "Действуют", value: rows.filter(k => k.status === "ACTIVE").length, tone: "success" }, { label: "Отозваны", value: rows.filter(k => k.status === "REVOKED").length, tone: "danger" }]} />

    {creating && <Modal title="Выпустить ключ сайта" dirty={dirty} onClose={() => { setCreating(false); setDirty(false); }}>
      <SiteKeyForm onCreate={create} onCancel={() => { setCreating(false); setDirty(false); }} onDirtyChange={setDirty} />
    </Modal>}

    {issued && <Modal title="Ключ выпущен" onClose={() => setIssued(null)}>
      <p className="mb-3 text-sm text-muted">Ключ сайта «{issued.name}» показывается только один раз. Скопируйте его и передайте разработчикам бэкенда сайта: он передаётся в заголовке <span className="font-mono">X-API-Key</span> и в браузер посетителя попадать не должен.</p>
      <div className="mb-4 break-all rounded-lg border border-line bg-surface p-4 font-mono text-sm">{issued.key}</div>
      <div className="flex justify-end gap-2">
        <button type="button" className="btn" onClick={() => navigator.clipboard.writeText(issued.key).then(() => toast.push("Ключ скопирован в буфер обмена", "ok"), () => toast.push("Браузер не дал скопировать: выделите ключ вручную"))}>
          <Icons.copy size={14} />Копировать ключ
        </button>
        <button type="button" className="btn-muted" onClick={() => setIssued(null)}>Закрыть</button>
      </div>
    </Modal>}
  </div>;
}

function SiteKeyForm({ onCreate, onCancel, onDirtyChange }: { onCreate: (values: SiteKeyValues) => Promise<unknown>; onCancel: () => void; onDirtyChange: (dirty: boolean) => void }) {
  const { register, handleSubmit, setError, formState: { errors, isSubmitting, isDirty } } = useForm<SiteKeyValues>({ resolver: zodResolver(siteKeySchema), defaultValues: { name: "", description: "" } });
  useEffect(() => onDirtyChange(isDirty), [isDirty, onDirtyChange]);
  const submit = handleSubmit(async values => {
    try { await onCreate(values); } catch (error) { setError("root", { message: errorText(error, "Не удалось выпустить ключ") }); }
  });
  return <form onSubmit={submit} className="space-y-3" noValidate>
    <Field label="Сайт" hint="Например, kse.kg. Это имя видно в логах API сайта" error={errors.name}><input className="input" placeholder="kse.kg" data-autofocus {...register("name")} /></Field>
    <Field label="Описание" error={errors.description}><textarea className="input min-h-[70px]" placeholder="Кто отвечает за сайт, для чего ключ" {...register("description")} /></Field>
    <FormError error={errors.root} />
    <div className="flex justify-end gap-2">
      <button type="button" className="btn-muted" onClick={onCancel}>Отмена</button>
      <button className="btn" type="submit" disabled={isSubmitting}>{isSubmitting && <Icons.refresh size={14} className="animate-spin" />}{isSubmitting ? "Выпуск…" : "Выпустить"}</button>
    </div>
  </form>;
}
