import { useRef, useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { AlertTriangle, Maximize2, Pencil, Plus, Search as SearchIcon, X } from "lucide-react";
import { api } from "@/lib/session";
import { ApiError, type FilterSet, type FilterWarning, type IdentifierFilter, type SearchLine, type SearchResult, type TimeFilter, type Window } from "@/lib/api";
import { useSelection, useSession } from "@/lib/useSession";
import { clockWib, formatWib, formatWindow, splitWibIso, todayWib, toWibIso, widen } from "@/lib/time";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

// Manual search (Req 6 to 9, 12 to 14). Every time the user types or reads is WIB. The server decides
// everything else: the window sizes, the maximum window, the result cap and what counts as vague.

type UiTimeKind = "exact" | "approximate" | "vague" | "range";
type Draft = {
  kind: UiTimeKind;
  date: string; // WIB date; a time without a date means today (Req 9.2)
  time: string; // empty means no time was entered
  dateTo: string; // range only
  timeTo: string; // range only
  identifiers: IdentifierFilter[];
  feature: string;
  errorCode: string;
};

const kindLabels: Record<UiTimeKind, string> = {
  exact: "Exact time",
  approximate: "Around this time",
  vague: "Not sure (confirm the window)",
  range: "From and to",
};

const emptyDraft = (): Draft => ({
  kind: "exact",
  date: todayWib(),
  time: "",
  dateTo: todayWib(),
  timeTo: "",
  identifiers: [],
  feature: "",
  errorCode: "",
});

/** The time part of the Filter_Set. Returns "none" when the user entered no time. */
function buildTime(d: Draft): TimeFilter {
  if (d.kind === "range") {
    if (!d.time || !d.timeTo) return { kind: "none" };
    return { kind: "approximate", from: toWibIso(d.date, d.time), to: toWibIso(d.dateTo, d.timeTo) };
  }
  if (!d.time) return { kind: "none" };
  return { kind: d.kind, at: toWibIso(d.date, d.time) };
}

function buildFilterSet(d: Draft): FilterSet {
  return {
    time: buildTime(d),
    identifiers: d.identifiers,
    ...(d.feature.trim() ? { feature: d.feature.trim() } : {}),
    ...(d.errorCode.trim() ? { error_code: d.errorCode.trim() } : {}),
  };
}

/** What the user reads for a failed call. The server's own text is used when it carries the detail. */
export function searchError(e: unknown): string {
  if (!(e instanceof ApiError)) return "Something went wrong.";
  const d = e.details ?? {};
  switch (e.code) {
    case "window_required":
      return "Add a time. Every search needs a time window.";
    case "window_too_large":
      return typeof d.max_hours === "number"
        ? `The window is longer than the maximum of ${d.max_hours} hours. Shorten it and search again.`
        : e.message;
    case "missing_filters":
      return "Add an identifier (for example a CIF or an account number) or a time before searching.";
    case "source_busy":
      return "The log source is busy with other searches. Try again in a moment.";
    case "invalid_filter":
      return typeof d.expected === "string" ? `${e.message} Expected format: ${d.expected}.` : e.message;
    default:
      return e.message;
  }
}

type Ran = { environment: string; result: SearchResult };
type Pending = { filterSet: FilterSet; window: Window; assumedDate: boolean };

export function Search() {
  const sel = useSelection();
  const { data: session } = useSession();
  const [draft, setDraft] = useState<Draft>(emptyDraft);
  const [idType, setIdType] = useState("");
  const [idValue, setIdValue] = useState("");
  const [warnings, setWarnings] = useState<FilterWarning[]>([]);
  const [pending, setPending] = useState<Pending | null>(null);
  const [confirmFrom, setConfirmFrom] = useState({ date: "", time: "" });
  const [confirmTo, setConfirmTo] = useState({ date: "", time: "" });
  const [ran, setRan] = useState<Ran | null>(null);
  const timeRef = useRef<HTMLInputElement>(null);

  const project = sel?.project ?? "";
  const environment = sel?.environment ?? "";
  const envState = session?.projects.find((p) => p.code === project)?.environments.find((e) => e.name === environment)?.state;
  const envReady = envState === "available";
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));

  const run = useMutation({
    mutationFn: async (v: { filterSet: FilterSet; validate: boolean }) => {
      const confirmed = v.filterSet.time.kind !== "vague" || v.filterSet.time.from !== undefined;
      if (v.validate) {
        const checked = await api.validateFilters(project, v.filterSet);
        setWarnings(checked.warnings);
      }
      const result = await api.search(project, { environment, mode: "manual", filter_set: v.filterSet, confirmed });
      return { environment, result } satisfies Ran;
    },
    onMutate: () => {
      setPending(null);
    },
    onSuccess: (r) => setRan(r),
    onError: (e, v) => {
      setRan(null);
      // A vague time needs the user's confirmation before any query runs (Req 9.1, 9.3).
      if (e instanceof ApiError && e.code === "confirmation_required") {
        const w = e.details?.window_wib as Window | undefined;
        if (w?.from && w?.to) {
          setPending({ filterSet: v.filterSet, window: w, assumedDate: e.details?.assumed_date === true });
          setConfirmFrom(splitWibIso(w.from));
          setConfirmTo(splitWibIso(w.to));
        }
      }
    },
  });

  function addIdentifier() {
    const type = idType.trim().toLowerCase();
    const value = idValue.trim();
    if (!type || !value) return draft.identifiers;
    const next = draft.identifiers.some((i) => i.type === type && i.value === value)
      ? draft.identifiers
      : [...draft.identifiers, { type, value }];
    set("identifiers", next);
    setIdValue("");
    return next;
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const identifiers = addIdentifier();
    const filterSet = buildFilterSet({ ...draft, identifiers });
    run.mutate({ filterSet, validate: true });
  }

  function confirmWindow() {
    if (!pending) return;
    const time: TimeFilter = {
      ...pending.filterSet.time,
      from: toWibIso(confirmFrom.date, confirmFrom.time),
      to: toWibIso(confirmTo.date, confirmTo.time),
    };
    run.mutate({ filterSet: { ...pending.filterSet, time }, validate: false });
  }

  function widenWindow() {
    if (!ran) return;
    const w = widen(ran.result.window_wib.from, ran.result.window_wib.to);
    const from = splitWibIso(w.from);
    const to = splitWibIso(w.to);
    // Show the wider window in the filters, so it can be edited and re-run (Req 6.6).
    setDraft((d) => ({ ...d, kind: "range", date: from.date, time: from.time, dateTo: to.date, timeTo: to.time }));
    run.mutate({ filterSet: { ...buildFilterSet(draft), time: { kind: "approximate", from: w.from, to: w.to } }, validate: false });
  }

  const rangeBackwards = draft.kind === "range" && draft.time !== "" && draft.timeTo !== "" &&
    toWibIso(draft.dateTo, draft.timeTo) <= toWibIso(draft.date, draft.time);

  // Chips for the filters as they stand now. Each can be removed; identifier and time chips can be edited.
  const timeChipText = chipTime(draft);
  const chips: { key: string; label: string; onEdit?: () => void; onRemove?: () => void }[] = [
    { key: "env", label: `Environment: ${environment.toUpperCase() || "-"}` },
    ...(timeChipText
      ? [{ key: "time", label: `Time: ${timeChipText}`, onEdit: () => timeRef.current?.focus(), onRemove: () => setDraft((d) => ({ ...d, time: "", timeTo: "" })) }]
      : []),
    ...draft.identifiers.map((i) => ({
      key: `id-${i.type}-${i.value}`,
      label: `${i.type.toUpperCase()}: ${i.value}`,
      onEdit: () => {
        set("identifiers", draft.identifiers.filter((x) => x !== i));
        setIdType(i.type);
        setIdValue(i.value);
      },
      onRemove: () => set("identifiers", draft.identifiers.filter((x) => x !== i)),
    })),
    ...(draft.feature.trim() ? [{ key: "feature", label: `Feature: ${draft.feature.trim()}`, onRemove: () => set("feature", "") }] : []),
    ...(draft.errorCode.trim() ? [{ key: "error", label: `Error code: ${draft.errorCode.trim()}`, onRemove: () => set("errorCode", "") }] : []),
  ];

  const field = "h-9 rounded-md border border-slate-300 bg-white px-2 text-sm";
  return (
    <div className="space-y-4">
      <Card>
        <CardHeader><CardTitle>Search logs</CardTitle></CardHeader>
        <CardContent>
          <form onSubmit={submit} className="space-y-4">
            <fieldset className="flex flex-wrap items-end gap-3">
              <legend className="mb-1 text-sm font-medium text-slate-700">Time (WIB)</legend>
              <div className="space-y-1">
                <Label htmlFor="t-kind">How sure is the time</Label>
                <select id="t-kind" className={field} value={draft.kind} onChange={(e) => set("kind", e.target.value as UiTimeKind)}>
                  {(Object.keys(kindLabels) as UiTimeKind[]).map((k) => <option key={k} value={k}>{kindLabels[k]}</option>)}
                </select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="t-date">{draft.kind === "range" ? "From date" : "Date"}</Label>
                <input id="t-date" type="date" className={field} value={draft.date} onChange={(e) => set("date", e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label htmlFor="t-time">{draft.kind === "range" ? "From time" : "Time"}</Label>
                <input id="t-time" ref={timeRef} type="time" step={1} className={field} value={draft.time} onChange={(e) => set("time", e.target.value)} />
              </div>
              {draft.kind === "range" && (
                <>
                  <div className="space-y-1">
                    <Label htmlFor="t-date-to">To date</Label>
                    <input id="t-date-to" type="date" className={field} value={draft.dateTo} onChange={(e) => set("dateTo", e.target.value)} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="t-time-to">To time</Label>
                    <input id="t-time-to" type="time" step={1} className={field} value={draft.timeTo} onChange={(e) => set("timeTo", e.target.value)} />
                  </div>
                </>
              )}
            </fieldset>
            {rangeBackwards && <p role="alert" className="text-sm text-red-700">The end of the range must be after its start.</p>}

            <fieldset className="flex flex-wrap items-end gap-3">
              <legend className="mb-1 text-sm font-medium text-slate-700">Identifier (add several values for the same type to search for any of them)</legend>
              <div className="space-y-1">
                <Label htmlFor="i-type">Identifier type</Label>
                <Input id="i-type" className="w-40" value={idType} onChange={(e) => setIdType(e.target.value)} placeholder="cif" />
              </div>
              <div className="space-y-1">
                <Label htmlFor="i-value">Value</Label>
                <Input
                  id="i-value"
                  className="w-56"
                  value={idValue}
                  onChange={(e) => setIdValue(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      addIdentifier();
                    }
                  }}
                />
              </div>
              <Button type="button" variant="outline" disabled={!idType.trim() || !idValue.trim()} onClick={addIdentifier}>
                <Plus size={14} /> Add identifier
              </Button>
            </fieldset>

            <div className="flex flex-wrap items-end gap-3">
              <div className="space-y-1">
                <Label htmlFor="f-feature">Feature or service (optional)</Label>
                <Input id="f-feature" className="w-56" value={draft.feature} onChange={(e) => set("feature", e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label htmlFor="f-error">Error code or message text (optional)</Label>
                <Input id="f-error" className="w-56" value={draft.errorCode} onChange={(e) => set("errorCode", e.target.value)} />
              </div>
            </div>

            <ul className="flex flex-wrap gap-2" aria-label="Filters">
              {chips.map((c) => (
                <li key={c.key} className="flex items-center gap-1 rounded-full border border-slate-300 bg-slate-50 py-0.5 pl-3 pr-1 text-sm">
                  <span>{c.label}</span>
                  {c.onEdit && (
                    <button type="button" className="rounded-full p-1 hover:bg-slate-200" aria-label={`Edit ${c.label}`} onClick={c.onEdit}>
                      <Pencil size={12} />
                    </button>
                  )}
                  {c.onRemove && (
                    <button type="button" className="rounded-full p-1 hover:bg-slate-200" aria-label={`Remove ${c.label}`} onClick={c.onRemove}>
                      <X size={12} />
                    </button>
                  )}
                </li>
              ))}
            </ul>

            <div className="flex flex-wrap items-center gap-3">
              <Button type="submit" disabled={run.isPending || !project || !envReady || rangeBackwards}>
                <SearchIcon size={16} /> {run.isPending ? "Searching" : "Search"}
              </Button>
              {project && !envReady && (
                <span className="text-sm text-amber-700">{environment.toUpperCase()} is not available for this Project yet.</span>
              )}
            </div>
          </form>
        </CardContent>
      </Card>

      {run.isError && !pending && (
        <p role="alert" className="rounded border border-red-200 bg-red-50 p-3 text-sm text-red-800">{searchError(run.error)}</p>
      )}
      {warnings.length > 0 && !run.isError && (
        <ul className="rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900" aria-label="Warnings">
          {warnings.map((w, i) => <li key={i}>{w.message}</li>)}
        </ul>
      )}

      {pending && (
        <Card role="region" aria-label="Confirm the time window">
          <CardHeader><CardTitle>Confirm the time window</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            <p className="text-sm">
              The time you gave is not exact. Nothing was searched yet. The proposed window is{" "}
              <strong>{formatWindow(pending.window.from, pending.window.to)}</strong>.
              {pending.assumedDate && " The date is assumed to be today."}
            </p>
            <div className="flex flex-wrap items-end gap-3">
              <div className="space-y-1"><Label htmlFor="c-from-date">Window starts (date)</Label>
                <input id="c-from-date" type="date" className={field} value={confirmFrom.date} onChange={(e) => setConfirmFrom({ ...confirmFrom, date: e.target.value })} /></div>
              <div className="space-y-1"><Label htmlFor="c-from-time">Window starts (time)</Label>
                <input id="c-from-time" type="time" step={1} className={field} value={confirmFrom.time} onChange={(e) => setConfirmFrom({ ...confirmFrom, time: e.target.value })} /></div>
              <div className="space-y-1"><Label htmlFor="c-to-date">Window ends (date)</Label>
                <input id="c-to-date" type="date" className={field} value={confirmTo.date} onChange={(e) => setConfirmTo({ ...confirmTo, date: e.target.value })} /></div>
              <div className="space-y-1"><Label htmlFor="c-to-time">Window ends (time)</Label>
                <input id="c-to-time" type="time" step={1} className={field} value={confirmTo.time} onChange={(e) => setConfirmTo({ ...confirmTo, time: e.target.value })} /></div>
            </div>
            <div className="flex gap-2">
              <Button type="button" onClick={confirmWindow} disabled={run.isPending || !confirmFrom.time || !confirmTo.time}>Confirm and search</Button>
              <Button type="button" variant="outline" onClick={() => { setPending(null); run.reset(); }}>Cancel</Button>
            </div>
          </CardContent>
        </Card>
      )}

      {ran && <Results ran={ran} onWiden={widenWindow} busy={run.isPending} />}
    </div>
  );
}

function chipTime(d: Draft): string {
  if (!d.time) return "";
  if (d.kind === "range") {
    if (!d.timeTo) return "";
    return formatWindow(toWibIso(d.date, d.time), toWibIso(d.dateTo, d.timeTo));
  }
  const word = d.kind === "exact" ? "exact" : d.kind === "approximate" ? "around" : "not sure";
  return `${formatWib(toWibIso(d.date, d.time))} (${word})`;
}

function Results({ ran, onWiden, busy }: { ran: Ran; onWiden: () => void; busy: boolean }) {
  const { result, environment } = ran;
  const sources = result.sources.map((s) => s.name).join(", ") || "none";
  const failed = result.sources.filter((s) => !s.ok);
  const windowText = formatWindow(result.window_wib.from, result.window_wib.to);
  const noLines = result.lines.length === 0;

  return (
    <Card role="region" aria-label="Results">
      <CardHeader><CardTitle>Results</CardTitle></CardHeader>
      <CardContent className="space-y-3">
        <p className="text-sm text-slate-700" data-testid="summary">
          {result.lines.length} {result.lines.length === 1 ? "line" : "lines"} · {windowText} · {environment.toUpperCase()} · Sources searched: {sources}
        </p>

        {result.partial && (
          <div role="status" className="flex gap-2 rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
            <AlertTriangle size={16} className="mt-0.5 shrink-0" />
            <div>
              <strong>Partial result.</strong>{" "}
              {failed.length > 0
                ? failed.map((s) => `${s.name} failed${s.message ? `: ${s.message}` : ""}`).join(". ")
                : "A source did not answer."}{" "}
              {noLines ? "This does not mean there are no logs. Try again." : "The lines below come from the sources that answered."}
            </div>
          </div>
        )}

        {result.nothing_found && !result.partial && (
          <div className="rounded border border-slate-200 bg-slate-50 p-3 text-sm">
            <strong>Nothing found.</strong> No log line matched these filters in {windowText}, {environment.toUpperCase()}, sources searched: {sources}.
            <div className="mt-2">
              <Button type="button" variant="outline" size="sm" onClick={onWiden} disabled={busy}>
                <Maximize2 size={14} /> Widen the window
              </Button>
            </div>
          </div>
        )}

        {result.more_available && (
          <p role="status" className="rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
            More lines match than are shown. Only the first {result.lines.length} are listed. Narrow the time window or add an identifier.
          </p>
        )}

        {!noLines && <ResultList lines={result.lines} showDate={spansDays(result.window_wib)} />}
      </CardContent>
    </Card>
  );
}

function spansDays(w: Window): boolean {
  return splitWibIso(w.from).date !== splitWibIso(w.to).date;
}

// Only the rows in view are drawn, so 500 lines stay fast (TanStack Virtual).
function ResultList({ lines, showDate }: { lines: SearchLine[]; showDate: boolean }) {
  const parentRef = useRef<HTMLDivElement>(null);
  const v = useVirtualizer({ count: lines.length, getScrollElement: () => parentRef.current, estimateSize: () => 28, overscan: 12 });
  return (
    <div>
      <div className="px-2 pb-1 text-xs text-slate-500">Time (WIB)</div>
      <div ref={parentRef} className="h-[28rem] overflow-auto rounded border border-slate-200" role="list" aria-label="Log lines">
        <div style={{ height: v.getTotalSize(), position: "relative" }}>
          {v.getVirtualItems().map((item) => {
            const l = lines[item.index];
            return (
              <div
                key={item.key}
                data-index={item.index}
                ref={v.measureElement}
                role="listitem"
                className="flex gap-2 border-b border-slate-100 px-2 py-1 font-mono text-xs"
                style={{ position: "absolute", top: 0, left: 0, width: "100%", transform: `translateY(${item.start}px)` }}
              >
                <span className="shrink-0 text-slate-500">{showDate ? formatWib(l.ts) : clockWib(l.ts)}</span>
                {l.matched_value && <span className="shrink-0 rounded bg-blue-50 px-1 text-blue-900">{l.matched_value}</span>}
                <span className="whitespace-pre-wrap break-all">{l.line}</span>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
