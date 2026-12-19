import { Button } from "@go-tickets/ui/components/button";
import { CHECK_IN_PAGE_SIZE } from "../../../entities/check-in";

export function Pagination({
  total,
  page,
  onPageChange,
}: {
  total: number;
  page: number;
  onPageChange: (page: number) => void;
}) {
  const pages = Math.max(1, Math.ceil(total / CHECK_IN_PAGE_SIZE));
  return (
    <footer className="flex items-center justify-between gap-3 text-sm text-muted-foreground">
      <span className="tabular-nums">{total}件</span>
      <div className="flex items-center gap-2">
        <Button
          variant="outline"
          className="h-10"
          disabled={page <= 1}
          onClick={() => onPageChange(page - 1)}
        >
          前へ
        </Button>
        <span className="tabular-nums">
          {page} / {pages}
        </span>
        <Button
          variant="outline"
          className="h-10"
          disabled={page >= pages}
          onClick={() => onPageChange(page + 1)}
        >
          次へ
        </Button>
      </div>
    </footer>
  );
}
