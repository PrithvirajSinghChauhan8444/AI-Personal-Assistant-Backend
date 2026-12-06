import React from 'react';

export interface ChartSeries {
  key: string;
  label: string;
  color: string;
}

export interface StackedDatum {
  label: string;
  values: Record<string, number>;
}

interface ChartLegendProps {
  series: ChartSeries[];
  values?: Record<string, number>;
  className?: string;
}

export const ChartLegend: React.FC<ChartLegendProps> = ({
  series,
  values,
  className = '',
}) => (
  <div className={`flex flex-wrap items-center gap-x-3 gap-y-1.5 ${className}`}>
    {series.map((item) => (
      <span
        key={item.key}
        className="inline-flex items-center gap-1.5 text-[10.5px] font-medium text-[#5B6860]"
      >
        <span
          className="h-2 w-2 rounded-[3px]"
          style={{ backgroundColor: item.color }}
          aria-hidden="true"
        />
        {item.label}
        {values ? (
          <span className="tabular-nums font-semibold text-[#18231C]">
            {values[item.key] ?? 0}
          </span>
        ) : null}
      </span>
    ))}
  </div>
);

interface StackedBarChartProps {
  data: StackedDatum[];
  series: ChartSeries[];
  ariaLabel: string;
  height?: number;
  className?: string;
}

function niceMax(value: number): number {
  const safe = Math.max(1, Math.ceil(value));
  if (safe <= 2) return 2;
  if (safe <= 4) return 4;
  return Math.ceil(safe / 2) * 2;
}

export const StackedBarChart: React.FC<StackedBarChartProps> = ({
  data,
  series,
  ariaLabel,
  height = 132,
  className = '',
}) => {
  const maxTotal = Math.max(
    0,
    ...data.map((datum) =>
      series.reduce((sum, item) => sum + (datum.values[item.key] ?? 0), 0)
    )
  );
  const max = niceMax(maxTotal);
  const ticks = [max, max / 2, 0];

  return (
    <div className={className}>
      <div className="flex gap-2">
        <div
          className="flex w-4 flex-col justify-between text-right text-[9.5px] font-medium tabular-nums text-[#8A968D]"
          style={{ height }}
          aria-hidden="true"
        >
          {ticks.map((tick) => (
            <span key={tick}>{Number.isInteger(tick) ? tick : tick.toFixed(1)}</span>
          ))}
        </div>

        <div className="min-w-0 flex-1">
          <div
            className="relative"
            style={{ height }}
            role="img"
            aria-label={ariaLabel}
          >
            <div className="absolute inset-x-0 top-0 border-t border-dashed border-[#E2E7DD]" />
            <div className="absolute inset-x-0 top-1/2 border-t border-dashed border-[#E2E7DD]" />
            <div className="absolute inset-x-0 bottom-0 border-t border-[#D8DFD5]" />

            <div className="absolute inset-0 flex items-end justify-between gap-1.5">
              {data.map((datum) => {
                const total = series.reduce(
                  (sum, item) => sum + (datum.values[item.key] ?? 0),
                  0
                );
                const barHeight = max > 0 ? (total / max) * 100 : 0;

                return (
                  <div
                    key={datum.label}
                    className="flex h-full flex-1 flex-col items-center justify-end"
                  >
                    <div
                      className="flex w-full max-w-7 flex-col-reverse overflow-hidden rounded-t-[5px] bg-[#F1F4EE]"
                      style={{ height: `${barHeight}%` }}
                    >
                      {series.map((item) => {
                        const value = datum.values[item.key] ?? 0;
                        if (value <= 0) return null;
                        const segmentHeight =
                          total > 0 ? (value / total) * 100 : 0;

                        return (
                          <div
                            key={item.key}
                            className="w-full transition-[filter] duration-150 hover:brightness-95"
                            style={{
                              height: `${segmentHeight}%`,
                              backgroundColor: item.color,
                            }}
                            title={`${datum.label} · ${item.label}: ${value}`}
                          />
                        );
                      })}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          <div className="mt-1.5 flex justify-between gap-1.5">
            {data.map((datum) => (
              <span
                key={datum.label}
                className="flex-1 text-center text-[9.5px] font-semibold uppercase tracking-[0.04em] text-[#8A968D]"
              >
                {datum.label}
              </span>
            ))}
          </div>
        </div>
      </div>

      <ul className="sr-only">
        {data.map((datum) => (
          <li key={datum.label}>
            {datum.label}:{' '}
            {series
              .map((item) => `${item.label} ${datum.values[item.key] ?? 0}`)
              .join(', ')}
          </li>
        ))}
      </ul>
    </div>
  );
};

export interface DonutSegment {
  label: string;
  value: number;
  color: string;
}

interface DonutChartProps {
  segments: DonutSegment[];
  ariaLabel: string;
  centerValue?: string;
  centerLabel?: string;
  size?: 'sm' | 'md';
  showLegend?: boolean;
  className?: string;
}

const DONUT_SIZE = {
  sm: 64,
  md: 112,
};

export const DonutChart: React.FC<DonutChartProps> = ({
  segments,
  ariaLabel,
  centerValue,
  centerLabel,
  size = 'md',
  showLegend = true,
  className = '',
}) => {
  const total = segments.reduce((sum, segment) => sum + segment.value, 0);
  let offset = 0;
  const pixelSize = DONUT_SIZE[size];

  return (
    <div className={`flex items-center gap-4 ${className}`}>
      <div
        className="relative shrink-0"
        style={{ width: pixelSize, height: pixelSize }}
        role="img"
        aria-label={ariaLabel}
      >
        <svg viewBox="0 0 42 42" className="h-full w-full -rotate-90">
          <circle
            cx="21"
            cy="21"
            r="15.9155"
            fill="none"
            stroke="#EEF1EA"
            strokeWidth="6"
            pathLength="100"
          />
          {segments.map((segment) => {
            if (segment.value <= 0 || total <= 0) return null;
            const percent = (segment.value / total) * 100;
            const visiblePercent = Math.max(0, percent - 1.5);
            const dashOffset = -offset;
            offset += percent;

            return (
              <circle
                key={segment.label}
                cx="21"
                cy="21"
                r="15.9155"
                fill="none"
                stroke={segment.color}
                strokeWidth="6"
                pathLength="100"
                strokeDasharray={`${visiblePercent} ${100 - visiblePercent}`}
                strokeDashoffset={dashOffset}
              >
                <title>{`${segment.label}: ${segment.value}`}</title>
              </circle>
            );
          })}
        </svg>

        {(centerValue || centerLabel) && (
          <div className="absolute inset-0 flex flex-col items-center justify-center text-center">
            {centerValue ? (
              <span className="text-[15px] font-bold leading-none tabular-nums text-[#18231C]">
                {centerValue}
              </span>
            ) : null}
            {centerLabel ? (
              <span className="mt-0.5 text-[7.5px] font-semibold uppercase tracking-[0.1em] text-[#8A968D]">
                {centerLabel}
              </span>
            ) : null}
          </div>
        )}
      </div>

      {showLegend ? (
        <div className="min-w-0 flex-1 space-y-1.5">
          {segments.map((segment) => (
            <div
              key={segment.label}
              className="flex items-center justify-between gap-3 text-[11px]"
            >
              <span className="inline-flex min-w-0 items-center gap-1.5 text-[#5B6860]">
                <span
                  className="h-2 w-2 shrink-0 rounded-[3px]"
                  style={{ backgroundColor: segment.color }}
                  aria-hidden="true"
                />
                <span className="truncate">{segment.label}</span>
              </span>
              <span className="tabular-nums font-semibold text-[#18231C]">
                {segment.value}
              </span>
            </div>
          ))}
        </div>
      ) : null}
    </div>
  );
};

export interface HorizontalBarItem {
  label: string;
  value: number;
  color: string;
  valueLabel?: string;
}

interface HorizontalBarChartProps {
  items: HorizontalBarItem[];
  ariaLabel: string;
  maxValue?: number;
  className?: string;
}

export const HorizontalBarChart: React.FC<HorizontalBarChartProps> = ({
  items,
  ariaLabel,
  maxValue,
  className = '',
}) => {
  const max = Math.max(
    maxValue ?? 0,
    ...items.map((item) => item.value),
    1
  );

  return (
    <div className={className} aria-label={ariaLabel}>
      <div className="space-y-2.5">
        {items.map((item) => {
          const percent = Math.max(0, Math.min(100, (item.value / max) * 100));
          const valueLabel = item.valueLabel ?? String(item.value);

          return (
            <div key={item.label}>
              <div className="flex items-center justify-between gap-3 text-[11px]">
                <span className="font-medium text-[#18231C]">{item.label}</span>
                <span className="shrink-0 tabular-nums font-semibold text-[#5B6860]">
                  {valueLabel}
                </span>
              </div>
              <div
                className="mt-1 h-2 overflow-hidden rounded-full bg-[#EEF1EA]"
                role="progressbar"
                aria-label={`${item.label}: ${valueLabel}`}
                aria-valuenow={item.value}
                aria-valuemin={0}
                aria-valuemax={max}
              >
                <div
                  className="h-full rounded-full transition-[width] duration-300"
                  style={{ width: `${percent}%`, backgroundColor: item.color }}
                />
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};
