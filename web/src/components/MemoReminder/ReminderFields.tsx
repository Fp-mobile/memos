import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Field, Input, Select, Toggle, ToggleGroup } from "@usememos/ui";
import dayjs from "dayjs";
import { useMemo, useState } from "react";
import { browserTimeZone, type MemoReminderInput } from "@/hooks/useMemoReminderQueries";
import { type MemoReminder, MemoReminder_Frequency } from "@/types/proto/api/memo_service_pb";
import { useTranslate } from "@/utils/i18n";

// The value format of a datetime-local input.
const LOCAL_DATE_TIME_FORMAT = "YYYY-MM-DDTHH:mm";

// ISO weekdays, Monday first.
const ISO_WEEKDAYS = [1, 2, 3, 4, 5, 6, 7];

type RepeatOption = "never" | "daily" | "weekly" | "monthly";

const REPEAT_TO_FREQUENCY: Record<RepeatOption, MemoReminder_Frequency> = {
  never: MemoReminder_Frequency.FREQUENCY_UNSPECIFIED,
  daily: MemoReminder_Frequency.DAILY,
  weekly: MemoReminder_Frequency.WEEKLY,
  monthly: MemoReminder_Frequency.MONTHLY,
};

const repeatFromFrequency = (frequency: MemoReminder_Frequency | undefined): RepeatOption => {
  switch (frequency) {
    case MemoReminder_Frequency.DAILY:
      return "daily";
    case MemoReminder_Frequency.WEEKLY:
      return "weekly";
    case MemoReminder_Frequency.MONTHLY:
      return "monthly";
    default:
      return "never";
  }
};

const isoWeekdayOf = (date: Date) => date.getDay() || 7;

// A short weekday name in the viewer's language. 2024-01-01 was a Monday.
const weekdayLabel = (isoWeekday: number) => new Intl.DateTimeFormat(undefined, { weekday: "short" }).format(new Date(2024, 0, isoWeekday));

/** The editable fields of a stored reminder. */
export function reminderInputOf(reminder: MemoReminder): MemoReminderInput {
  return {
    remindTime: reminder.remindTime ? timestampDate(reminder.remindTime) : new Date(),
    timeZone: reminder.timeZone || browserTimeZone(),
    frequency: reminder.recurrence?.frequency ?? MemoReminder_Frequency.FREQUENCY_UNSPECIFIED,
    weekdays: reminder.recurrence?.weekdays ?? [],
  };
}

/** A short label for a reminder, such as "Dec 6, 9:00 AM · Weekly". */
export function useReminderSummary(input: MemoReminderInput | undefined): string | undefined {
  const t = useTranslate();
  if (!input) return undefined;
  const time = input.remindTime.toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
  const repeatLabels: Record<RepeatOption, string | undefined> = {
    never: undefined,
    daily: t("memo.reminder.repeat-daily"),
    weekly: t("memo.reminder.repeat-weekly"),
    monthly: t("memo.reminder.repeat-monthly"),
  };
  const repeat = repeatLabels[repeatFromFrequency(input.frequency)];
  return repeat ? `${time} · ${repeat}` : time;
}

export interface ReminderFieldsState {
  remindAt: string;
  repeat: RepeatOption;
  weekdays: string[];
  timeInvalid: boolean;
  setRemindAt: (value: string) => void;
  setRepeat: (value: RepeatOption) => void;
  setWeekdays: (value: string[]) => void;
  /** The reminder as entered, or undefined after marking the time invalid. */
  toInput: () => MemoReminderInput | undefined;
}

/** The form state of a reminder, starting from `initial` or from the next full hour. */
export function useReminderFields(initial: MemoReminderInput | undefined): ReminderFieldsState {
  const [initialTime] = useState(() => initial?.remindTime ?? dayjs().add(1, "hour").startOf("hour").toDate());
  const [remindAt, setRemindAtValue] = useState(dayjs(initialTime).format(LOCAL_DATE_TIME_FORMAT));
  const [repeat, setRepeat] = useState<RepeatOption>(repeatFromFrequency(initial?.frequency));
  const [weekdays, setWeekdays] = useState<string[]>(
    initial?.weekdays.length ? initial.weekdays.map(String) : [String(isoWeekdayOf(initialTime))],
  );
  const [timeInvalid, setTimeInvalid] = useState(false);

  return {
    remindAt,
    repeat,
    weekdays,
    timeInvalid,
    setRemindAt: (value) => {
      setRemindAtValue(value);
      setTimeInvalid(false);
    },
    setRepeat,
    setWeekdays,
    toInput: () => {
      const remindTime = dayjs(remindAt);
      if (!remindAt || !remindTime.isValid()) {
        setTimeInvalid(true);
        return undefined;
      }
      return {
        remindTime: remindTime.toDate(),
        timeZone: browserTimeZone(),
        frequency: REPEAT_TO_FREQUENCY[repeat],
        weekdays: weekdays.map(Number),
      };
    },
  };
}

/** The time, repeat and weekday fields of a reminder. */
export function ReminderFields({ fields }: { fields: ReminderFieldsState }) {
  const t = useTranslate();
  const repeatOptions = useMemo(
    () => [
      { value: "never", label: t("memo.reminder.repeat-never") },
      { value: "daily", label: t("memo.reminder.repeat-daily") },
      { value: "weekly", label: t("memo.reminder.repeat-weekly") },
      { value: "monthly", label: t("memo.reminder.repeat-monthly") },
    ],
    [t],
  );

  return (
    <>
      <Field.Root invalid={fields.timeInvalid}>
        <Field.Label>{t("memo.reminder.remind-at")}</Field.Label>
        <Input type="datetime-local" value={fields.remindAt} onChange={(event) => fields.setRemindAt(event.target.value)} />
        <Field.Description>{t("memo.reminder.time-zone", { zone: browserTimeZone() })}</Field.Description>
        {fields.timeInvalid && <Field.Error match>{t("memo.reminder.invalid-time")}</Field.Error>}
      </Field.Root>

      <Field.Root>
        <Field.Label>{t("memo.reminder.repeat")}</Field.Label>
        <Select.Root value={fields.repeat} items={repeatOptions} onValueChange={(value) => fields.setRepeat(value as RepeatOption)}>
          <Select.Trigger>
            <Select.Value />
          </Select.Trigger>
          <Select.Popup>
            {repeatOptions.map((option) => (
              <Select.Item key={option.value} value={option.value}>
                {option.label}
              </Select.Item>
            ))}
          </Select.Popup>
        </Select.Root>
      </Field.Root>

      {fields.repeat === "weekly" && (
        <div className="flex flex-col gap-1">
          <p className="mu-label text-mu-text">{t("memo.reminder.weekdays")}</p>
          <ToggleGroup
            multiple
            fullWidth
            value={fields.weekdays}
            onValueChange={(next) => next.length > 0 && fields.setWeekdays(next)}
            aria-label={t("memo.reminder.weekdays")}
          >
            {ISO_WEEKDAYS.map((weekday) => (
              <Toggle key={weekday} value={String(weekday)}>
                {weekdayLabel(weekday)}
              </Toggle>
            ))}
          </ToggleGroup>
        </div>
      )}
    </>
  );
}
