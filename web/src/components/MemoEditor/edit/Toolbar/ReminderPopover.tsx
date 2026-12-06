import { Button, Popover, Tooltip } from "@usememos/ui";
import { BellIcon } from "lucide-react";
import { type FC, useState } from "react";
import { ReminderFields, useReminderFields, useReminderSummary } from "@/components/MemoReminder/ReminderFields";
import type { MemoReminderInput } from "@/hooks/useMemoReminderQueries";
import { askForReminderAlertPermission } from "@/lib/reminder-alerts";
import { useTranslate } from "@/utils/i18n";
import { useEditorContext, useEditorSelector } from "../state";

/** The form inside the popover. It mounts on each opening, so it starts from the draft's reminder. */
const ReminderForm: FC<{ reminder?: MemoReminderInput; onDone: () => void }> = ({ reminder, onDone }) => {
  const t = useTranslate();
  const { actions, dispatch } = useEditorContext();
  const fields = useReminderFields(reminder);

  const handleSet = () => {
    const input = fields.toInput();
    if (!input) return;
    askForReminderAlertPermission();
    dispatch(actions.setReminder(input));
    onDone();
  };

  const handleRemove = () => {
    dispatch(actions.setReminder(undefined));
    onDone();
  };

  return (
    <>
      <ReminderFields fields={fields} />
      <div className="flex flex-row justify-end gap-2">
        {reminder && (
          <Button variant="ghost" onClick={handleRemove}>
            {t("memo.reminder.remove")}
          </Button>
        )}
        <Button variant="primary" onClick={handleSet}>
          {t("memo.reminder.set")}
        </Button>
      </div>
    </>
  );
};

/** Chooses a reminder for a memo being written. It is set on the memo once the memo is saved. */
export const ReminderPopover: FC<{ disabled?: boolean }> = ({ disabled }) => {
  const t = useTranslate();
  const [open, setOpen] = useState(false);
  const reminder = useEditorSelector((s) => s.reminder);
  const summary = useReminderSummary(reminder);
  const label = summary ? `${t("memo.reminder.title")}: ${summary}` : t("memo.reminder.title");

  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Tooltip.Root>
        <Tooltip.Trigger
          render={
            <Popover.Trigger
              render={
                <Button
                  variant={reminder ? "ghost" : "neutral"}
                  size="md"
                  disabled={disabled}
                  aria-label={label}
                  icon={<BellIcon className={reminder ? "text-mu-primary" : undefined} />}
                />
              }
            />
          }
        >
          {summary && <span className="max-w-40 truncate">{summary}</span>}
        </Tooltip.Trigger>
        <Tooltip.Popup>{label}</Tooltip.Popup>
      </Tooltip.Root>
      <Popover.Popup align="start">
        <Popover.Title>{t("memo.reminder.title")}</Popover.Title>
        <Popover.Description>{t("memo.reminder.composer-description")}</Popover.Description>
        <ReminderForm reminder={reminder} onDone={() => setOpen(false)} />
      </Popover.Popup>
    </Popover.Root>
  );
};
