import { useId } from "react";

import { cn } from "cn";
import { ChevronDownIcon, ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@components/UI/DropdownMenu";
import { PAGE_SIZE_OPTIONS } from "@constants/Pagination";

interface PaginationProps {
    page: number;
    pageSize: number;
    total: number;
    pageSizeOptions?: readonly number[];
    onPageChange: (page: number) => void;
    onPageSizeChange: (size: number) => void;
    className?: string;
}

function Pagination({
    className,
    onPageChange,
    onPageSizeChange,
    page: requestedPage,
    pageSize,
    pageSizeOptions = PAGE_SIZE_OPTIONS,
    total,
}: PaginationProps) {
    const { t: translate } = useTranslation("settings");
    const baseId = useId();
    const lastPage = Math.max(1, Math.ceil(total / pageSize));
    const page = Math.min(requestedPage, lastPage);
    const rangeStart = total === 0 ? 0 : (page - 1) * pageSize + 1;
    const rangeEnd = Math.min(total, page * pageSize);

    return (
        <div
            data-slot="pagination"
            className={cn(
                "flex w-full min-w-0 flex-col items-center gap-3 text-sm sm:flex-row sm:justify-between",
                className,
            )}
        >
            <div data-slot="pagination-range" className="text-center text-muted-foreground">
                {translate("{{start}}-{{end}} of {{total}}", { end: rangeEnd, start: rangeStart, total })}
            </div>
            <div className="flex flex-wrap items-center justify-center gap-4">
                <DropdownMenu>
                    <DropdownMenuTrigger
                        render={
                            <Button id={`${baseId}-page-size`} size="sm" variant="outline">
                                {translate("{{size}} / page", { size: pageSize })}
                                <ChevronDownIcon />
                            </Button>
                        }
                    />
                    <DropdownMenuContent align="end">
                        {pageSizeOptions.map((option) => (
                            <DropdownMenuItem key={option} onClick={() => onPageSizeChange(option)}>
                                {translate("{{size}} / page", { size: option })}
                            </DropdownMenuItem>
                        ))}
                    </DropdownMenuContent>
                </DropdownMenu>
                <div className="flex items-center gap-1">
                    <Button
                        aria-label={translate("Previous page")}
                        disabled={page <= 1}
                        id={`${baseId}-prev`}
                        onClick={() => onPageChange(page - 1)}
                        size="icon"
                        variant="outline"
                    >
                        <ChevronLeftIcon />
                    </Button>
                    <Button
                        aria-label={translate("Next page")}
                        disabled={page >= lastPage}
                        id={`${baseId}-next`}
                        onClick={() => onPageChange(page + 1)}
                        size="icon"
                        variant="outline"
                    >
                        <ChevronRightIcon />
                    </Button>
                </div>
            </div>
        </div>
    );
}

export { Pagination };
