import { Fragment, type Key, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Card, Flex, Pagination, Skeleton, Spin } from "antd";

export interface DnsMobileListPagination {
  current: number;
  pageSize: number;
  total: number;
  onChange: (page: number, pageSize: number) => void;
}

export interface DnsMobileListProps<T> {
  loading: boolean;
  items: T[];
  renderItem: (item: T) => ReactNode;
  getKey: (item: T) => Key;
  empty: ReactNode;
  pagination?: DnsMobileListPagination;
}

/** Shared narrow-screen list shell: skeleton, spinning cards, pagination and empty state. */
const DnsMobileList = <T,>({ loading, items, renderItem, getKey, empty, pagination }: DnsMobileListProps<T>) => {
  const { t } = useTranslation();

  if (loading && items.length === 0) {
    return (
      <Card size="small">
        <Skeleton active paragraph={{ rows: 4 }} />
      </Card>
    );
  }

  if (items.length === 0) {
    return (
      <Card size="small" styles={{ body: { padding: "8px 12px" } }}>
        {empty}
      </Card>
    );
  }

  return (
    <>
      <Spin spinning={loading}>
        <div className="flex flex-col gap-2">
          {items.map((item) => (
            <Fragment key={getKey(item)}>{renderItem(item)}</Fragment>
          ))}
        </div>
      </Spin>
      {pagination && (
        <Flex justify="center" className="pt-1">
          <Pagination
            current={pagination.current}
            pageSize={pagination.pageSize}
            total={pagination.total}
            showSizeChanger={false}
            showTotal={(total) => t("dns.table.total", { total })}
            size="small"
            onChange={pagination.onChange}
          />
        </Flex>
      )}
    </>
  );
};

export default DnsMobileList;
