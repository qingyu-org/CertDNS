import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconAlertCircle, IconCheck, IconExternalLink, IconRefresh, IconWorldSearch } from "@tabler/icons-react";
import { Alert, Button, Flex, Input, Modal, Select, Skeleton, Table, type TableProps, Tag, Typography } from "antd";

import { discoverZones, getAccounts, manageZones } from "@/api/dns";
import Empty from "@/components/Empty";
import { type DnsAccount, type DnsDiscoveryResult, type DnsDiscoveryZone, type DnsZoneBatchResult } from "@/domain/dns";
import { unwrapErrMsg } from "@/utils/error";

/* eslint-disable react-hooks/set-state-in-effect */

export interface ZoneOnboardModalProps {
  open: boolean;
  initialAccessId?: string;
  onOpenChange: (open: boolean) => void;
  onManaged?: () => void;
}

const ZoneOnboardModal = ({ open, initialAccessId, onOpenChange, onManaged }: ZoneOnboardModalProps) => {
  const { t } = useTranslation();
  const navigate = useNavigate();

  const [accounts, setAccounts] = useState<DnsAccount[]>([]);
  const [accountsLoading, setAccountsLoading] = useState(false);
  const [accountsError, setAccountsError] = useState("");
  const [selectedAccessId, setSelectedAccessId] = useState<string>("");
  const [discovering, setDiscovering] = useState(false);
  const [discovery, setDiscovery] = useState<DnsDiscoveryResult | null>(null);
  const [discoverError, setDiscoverError] = useState("");
  const [keyword, setKeyword] = useState("");
  const [selectedKeys, setSelectedKeys] = useState<string[]>([]);
  const [managing, setManaging] = useState(false);
  const [result, setResult] = useState<DnsZoneBatchResult | null>(null);
  const [discoverNonce, setDiscoverNonce] = useState(0);

  // Reset transient state when the modal opens or closes.
  useEffect(() => {
    if (!open) {
      setResult(null);
      setSelectedKeys([]);
      setKeyword("");
      setDiscoverError("");
      return;
    }
    setResult(null);
    setSelectedKeys([]);
    setKeyword("");
    setDiscoverError("");
    setDiscovery(null);
    setSelectedAccessId(initialAccessId ?? "");
    setAccountsLoading(true);
    setAccountsError("");
    let cancelled = false;
    getAccounts()
      .then((items) => {
        if (cancelled) return;
        const eligible = items.filter((a) => !a.accessDeleted);
        setAccounts(eligible);
        setSelectedAccessId((prev) => {
          if (prev) return prev;
          return eligible.length === 1 ? eligible[0].accessId : "";
        });
      })
      .catch((err) => {
        if (cancelled) return;
        setAccountsError(unwrapErrMsg(err));
      })
      .finally(() => {
        if (!cancelled) setAccountsLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, initialAccessId]);

  useEffect(() => {
    if (!open || !selectedAccessId) {
      setDiscovery(null);
      return;
    }
    let cancelled = false;
    setDiscovering(true);
    setDiscoverError("");
    setDiscovery(null);
    setSelectedKeys([]);
    discoverZones(selectedAccessId)
      .then((res) => {
        if (cancelled) return;
        setDiscovery(res);
      })
      .catch((err) => {
        if (cancelled) return;
        setDiscoverError(unwrapErrMsg(err));
      })
      .finally(() => {
        if (!cancelled) setDiscovering(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, selectedAccessId, discoverNonce]);

  const zones = useMemo(() => discovery?.zones ?? [], [discovery]);

  const filteredZones = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    if (!kw) return zones;
    return zones.filter((z) => z.name.toLowerCase().includes(kw));
  }, [zones, keyword]);

  const managedSet = useMemo(() => new Set(zones.filter((z) => z.managed).map((z) => z.externalId)), [zones]);

  const handleManage = async () => {
    if (!selectedAccessId || selectedKeys.length === 0) return;
    const picked = zones.filter((z) => selectedKeys.includes(z.externalId)).map((z) => ({ externalId: z.externalId, name: z.name }));
    if (picked.length === 0) return;
    setManaging(true);
    try {
      const res = await manageZones(selectedAccessId, picked);
      setResult(res);
      if (res.succeeded > 0) {
        onManaged?.();
      }
    } catch (err) {
      setDiscoverError(unwrapErrMsg(err));
    } finally {
      setManaging(false);
    }
  };

  const handleClose = () => {
    onOpenChange(false);
  };

  const handleGoDns = () => {
    handleClose();
    navigate("/dns");
  };

  const selectedAccount = accounts.find((a) => a.accessId === selectedAccessId);

  const columns: TableProps<DnsDiscoveryZone>["columns"] = [
    {
      key: "name",
      title: t("dns.props.domain"),
      render: (_, record) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <Typography.Text className="font-medium" ellipsis>
            {record.name}
          </Typography.Text>
          {record.nameservers && record.nameservers.length > 0 && (
            <Typography.Text className="text-xs" ellipsis type="secondary">
              {t("dns.onboard.nameservers", { value: record.nameservers.slice(0, 2).join(", ") })}
            </Typography.Text>
          )}
        </div>
      ),
    },
    {
      key: "records",
      title: t("dns.table.records"),
      width: 110,
      align: "right",
      render: (_, record) => <Typography.Text type="secondary">{record.recordCount ?? "—"}</Typography.Text>,
    },
    {
      key: "state",
      title: t("dns.table.actions"),
      width: 120,
      align: "end",
      render: (_, record) =>
        record.managed ? (
          <Flex align="center" gap={6} justify="flex-end">
            <Tag variant="filled" color="success">
              {t("dns.onboard.managed_tag")}
            </Tag>
            {record.zoneId && (
              <Button
                icon={<IconExternalLink size="1em" />}
                size="small"
                type="text"
                onClick={() => {
                  handleClose();
                  navigate(`/dns/${record.zoneId}`);
                }}
              />
            )}
          </Flex>
        ) : (
          <Typography.Text type="secondary">—</Typography.Text>
        ),
    },
  ];

  const renderBody = () => {
    if (accountsLoading) {
      return <Skeleton active paragraph={{ rows: 4 }} />;
    }
    if (accountsError) {
      return (
        <Alert
          showIcon
          description={accountsError}
          title={t("dns.onboard.discover_failed")}
          type="error"
          action={
            <Button
              icon={<IconRefresh size="1em" />}
              size="small"
              onClick={() => {
                setAccountsLoading(true);
                setAccountsError("");
                getAccounts()
                  .then((items) => setAccounts(items.filter((a) => !a.accessDeleted)))
                  .catch((err) => setAccountsError(unwrapErrMsg(err)))
                  .finally(() => setAccountsLoading(false));
              }}
            >
              {t("dns.onboard.refresh_list")}
            </Button>
          }
        />
      );
    }
    if (accounts.length === 0) {
      return (
        <Empty
          description={t("dns.onboard.account_empty")}
          icon={<IconWorldSearch size={24} />}
          title={t("dns.page.no_accounts")}
          extra={
            <Button
              type="primary"
              onClick={() => {
                handleClose();
                navigate("/accesses/new?usage=dns-hosting");
              }}
            >
              {t("dns.onboard.account_empty_action")}
            </Button>
          }
        />
      );
    }

    if (result) {
      const failedItems = result.items.filter((i) => !i.success);
      return (
        <div className="flex flex-col gap-4">
          <Alert
            showIcon
            icon={<IconCheck size={18} />}
            description={t("dns.onboard.result_summary", { succeeded: result.succeeded, failed: result.failed })}
            title={result.failed === 0 ? t("dns.onboard.result_all_succeeded") : t("dns.onboard.result_title")}
            type={result.failed === 0 ? "success" : result.succeeded > 0 ? "warning" : "error"}
          />
          {failedItems.length > 0 && (
            <div className="flex max-h-56 flex-col gap-2 overflow-y-auto rounded-md border p-3">
              {failedItems.map((item, index) => (
                <div key={`${item.name}-${index}`} className="flex flex-col gap-0.5">
                  <Typography.Text strong>{item.name || item.zoneId || "—"}</Typography.Text>
                  <Typography.Text type="danger">{item.message || item.errorKey || t("dns.errors.unknown")}</Typography.Text>
                </div>
              ))}
            </div>
          )}
        </div>
      );
    }

    return (
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <Typography.Text strong>{t("dns.onboard.account_label")}</Typography.Text>
          <Select
            className="w-full"
            loading={accountsLoading}
            options={accounts.map((a) => ({
              value: a.accessId,
              label: `${a.accessName || a.accessId} · ${a.providerName}${a.managedZoneCount > 0 ? ` (${a.managedZoneCount})` : ""}`,
            }))}
            placeholder={t("dns.onboard.account_placeholder")}
            showSearch
            optionFilterProp="label"
            value={selectedAccessId || undefined}
            onChange={(value) => setSelectedAccessId(value)}
          />
        </div>

        {selectedAccount && (
          <div className="flex min-h-0 flex-col gap-3">
            <Flex align="center" gap={8} justify="space-between" wrap>
              <Input.Search
                allowClear
                className="w-full sm:max-w-72"
                placeholder={t("dns.onboard.search_placeholder")}
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
              />
              <Flex align="center" gap={8}>
                {discovery && <Typography.Text type="secondary">{t("dns.onboard.selected", { num: selectedKeys.length })}</Typography.Text>}
                <Button icon={<IconRefresh size="1em" />} loading={discovering} onClick={() => setDiscoverNonce((n) => n + 1)}>
                  {t("dns.onboard.refresh_list")}
                </Button>
              </Flex>
            </Flex>

            {discovering ? (
              <Skeleton active paragraph={{ rows: 5 }} />
            ) : discoverError ? (
              <Alert
                showIcon
                description={discoverError}
                icon={<IconAlertCircle size={18} />}
                title={t("dns.onboard.discover_failed")}
                type="error"
                action={
                  <Button icon={<IconRefresh size="1em" />} size="small" onClick={() => setDiscoverNonce((n) => n + 1)}>
                    {t("dns.onboard.refresh_list")}
                  </Button>
                }
              />
            ) : zones.length === 0 ? (
              <Empty description={t("dns.onboard.discover_empty_description")} icon={<IconWorldSearch size={24} />} title={t("dns.onboard.discover_empty")} />
            ) : filteredZones.length === 0 ? (
              <Empty icon={<IconWorldSearch size={24} />} title={t("common.text.nodata")} />
            ) : (
              <Table<DnsDiscoveryZone>
                columns={columns}
                dataSource={filteredZones}
                pagination={false}
                rowKey={(record) => record.externalId}
                rowSelection={{
                  selectedRowKeys: selectedKeys,
                  onChange: (keys) => setSelectedKeys(keys as string[]),
                  getCheckboxProps: (record) => ({ disabled: managedSet.has(record.externalId) }),
                }}
                scroll={{ x: "max(100%, 560px)", y: 360 }}
                size="middle"
              />
            )}
          </div>
        )}
      </div>
    );
  };

  const footer = result ? (
    <Flex gap="small" justify="end" wrap>
      <Button onClick={handleClose}>{t("dns.onboard.done")}</Button>
      <Button disabled={result.succeeded === 0} icon={<IconExternalLink size="1em" />} type="primary" onClick={handleGoDns}>
        {t("dns.onboard.go_dns")}
      </Button>
    </Flex>
  ) : (
    <Flex gap="small" justify="end" wrap>
      <Button disabled={managing} onClick={handleClose}>
        {t("common.button.cancel")}
      </Button>
      <Button disabled={!selectedAccessId || selectedKeys.length === 0 || discovering} loading={managing} type="primary" onClick={handleManage}>
        {managing ? t("dns.onboard.submitting") : t("dns.onboard.submit")}
      </Button>
    </Flex>
  );

  return (
    <Modal
      destroyOnHidden
      footer={footer}
      mask={{ closable: !managing }}
      open={open}
      title={t("dns.onboard.title")}
      width={780}
      onCancel={() => {
        if (!managing) handleClose();
      }}
    >
      <div className="max-h-[70vh] overflow-y-auto pr-1">{renderBody()}</div>
    </Modal>
  );
};

export default ZoneOnboardModal;
