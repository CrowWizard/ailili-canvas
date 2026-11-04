"use client";

import { getErrorMessage } from "@/lib/error-message";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { App } from "antd";

import { fetchAdminCreditLogs } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";

const defaultPageSize = 10;

export function useAdminCreditLogs() {
    const { message } = App.useApp();

    const token = useUserStore((state) => state.token);
    const [keyword, setKeyword] = useState("");
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(defaultPageSize);
    const [type, setType] = useState("");

    const query = useQuery({
        queryKey: ["admin", "credit-logs", token, keyword, type, page, pageSize],
        queryFn: () => fetchAdminCreditLogs(token, { keyword, type, page, pageSize }),
        enabled: Boolean(token),
        retry: false,
    });


    useEffect(() => {
        if (query.isError) {
            const errorMessage = getErrorMessage(query.error, "读取日志失败");
            message.error(getErrorMessage(errorMessage));
        }
    }, [message, query.error, query.isError]);

    const updateFilters = (next: Partial<{ keyword: string; page: number; pageSize: number }>) => {
        const queryState = { keyword, page, pageSize, ...next };
        if (next.keyword !== undefined || next.pageSize !== undefined) queryState.page = 1;
        setKeyword(queryState.keyword);
        setPage(queryState.page);
        setPageSize(queryState.pageSize);
    };

    const data = query.data;

    return {
        logs: data?.items || [],
        keyword,
        type,
        changeType: (value: string) => { setType(value); setPage(1); },
        page,
        pageSize,
        total: data?.total || 0,
        isLoading: query.isFetching,
        searchLogs: (value = keyword) => updateFilters({ keyword: value }),
        changePage: (value: number) => updateFilters({ page: value }),
        changePageSize: (value: number) => updateFilters({ pageSize: value }),
        resetFilters: () => { setType(""); updateFilters({ keyword: "", page: 1, pageSize: defaultPageSize }); },
        refreshLogs: () => query.refetch(),

    };
}
