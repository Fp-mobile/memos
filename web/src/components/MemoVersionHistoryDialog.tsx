import { Dialog } from "@usememos/ui";
import { useEffect, useState } from "react";
import { MemoContentView } from "@/components/MemoEditor/view/MemoContentView";
import { useMemoVersions } from "@/hooks/useMemoQueries";
import { useTranslate } from "@/utils/i18n";

interface Props {
  memoName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export default function MemoVersionHistoryDialog({ memoName, open, onOpenChange }: Props) {
  const t = useTranslate();
  const { data, isLoading, isError } = useMemoVersions(memoName, {
    enabled: open,
  });

  const versions = data?.versions ?? [];
  const [selectedVersionId, setSelectedVersionId] = useState<number | undefined>();

  useEffect(() => {
    if (versions.length > 0) {
      setSelectedVersionId(versions[0].id);
    } else {
      setSelectedVersionId(undefined);
    }
  }, [versions]);

  const selectedVersion = versions.find((version) => version.id === selectedVersionId);

  const formatDate = (seconds: bigint | number | undefined) => {
    if (seconds === undefined) return "";
    return new Date(Number(seconds) * 1000).toLocaleString();
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Popup closeLabel={t("common.close")}>
        <div className="flex flex-col gap-4">
          <h2 className="text-lg font-semibold">{t("memo.version-history")}</h2>

          {isLoading && <p>{t("memo.version-history-loading")}</p>}

          {isError && <p>{t("memo.version-history-error")}</p>}

          {!isLoading && !isError && versions.length === 0 && <p>{t("memo.version-history-empty")}</p>}

          {versions.length > 0 && (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-[220px_1fr]">
              <div className="flex flex-col gap-2">
                {versions.map((version) => (
                  <button
                    key={version.id}
                    type="button"
                    onClick={() => setSelectedVersionId(version.id)}
                    className={`rounded-md border p-3 text-left ${
                      selectedVersionId === version.id ? "border-primary bg-tertiary" : "border-default"
                    }`}
                  >
                    <span className="block font-medium">{formatDate(version.createTime?.seconds)}</span>
                    <span className="text-sm text-secondary">{version.creator}</span>
                  </button>
                ))}
              </div>

              <div className="min-w-0">
                {selectedVersion && (
                  <>
                    <p className="mb-3 text-sm text-secondary">
                      {formatDate(selectedVersion.createTime?.seconds)}
                      {" · "}
                      {selectedVersion.creator}
                    </p>
                    <MemoContentView content={selectedVersion.content} memoName={memoName} compact={false} />
                  </>
                )}
              </div>
            </div>
          )}
        </div>
      </Dialog.Popup>
    </Dialog.Root>
  );
}
