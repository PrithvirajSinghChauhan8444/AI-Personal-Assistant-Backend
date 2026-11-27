import React, { useId, useState } from 'react';
import { Card } from '../../../components/ui/Card';
import type { EvalTrendPoint } from '../../../types/evals';

interface EvalTrendChartProps {
  data: EvalTrendPoint[];
}

type MetricMode = 'passRate' | 'latency';

export const EvalTrendChart: React.FC<EvalTrendChartProps> = ({ data }) => {
  const [metric, setMetric] = useState<MetricMode>('passRate');
  const [hoveredIdx, setHoveredIdx] = useState<number>(data.length - 1);
  const gradId = useId();

  const width = 560;
  const height = 210;
  const padLeft = 42;
  const padRight = 18;
  const padTop = 18;
  const padBottom = 30;
  const plotW = width - padLeft - padRight;
  const plotH = height - padTop - padBottom;

  const isPass = metric === 'passRate';
  const minVal = isPass ? 75 : 300;
  const maxVal = isPass ? 100 : 900;

  const coords = data.map((pt, idx) => {
    const val = isPass ? pt.passRatePct : pt.avgLatencyMs;
    const x =
      padLeft + (data.length > 1 ? (idx / (data.length - 1)) * plotW : plotW / 2);
    const ratio = (val - minVal) / (maxVal - minVal);
    const y = padTop + plotH - Math.max(0, Math.min(1, ratio)) * plotH;
    return { x, y, pt, val };
  });

  const linePath = coords
    .map((c, i) => `${i === 0 ? 'M' : 'L'} ${c.x.toFixed(1)} ${c.y.toFixed(1)}`)
    .join(' ');

  const areaPath =
    coords.length > 0
      ? `${linePath} L ${coords[coords.length - 1].x.toFixed(1)} ${(
          padTop + plotH
        ).toFixed(1)} L ${coords[0].x.toFixed(1)} ${(padTop + plotH).toFixed(
          1
        )} Z`
      : '';

  const gridTicks = isPass ? [75, 85, 95, 100] : [300, 500, 700, 900];
  const active = coords[hoveredIdx] ?? coords[coords.length - 1];
  const strokeColor = isPass ? '#116B45' : '#4B42B2';
  const fillColor = isPass ? '#1D9A64' : '#6D63E6';

  return (
    <Card className="bg-white">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-[#12151C]">
            10-Run Performance Trend
          </h2>
          <p className="mt-0.5 text-xs text-[#545B68]">
            {active
              ? `Run ${active.pt.runLabel} (${active.pt.dateLabel}): ${active.pt.passRatePct}% pass · ${active.pt.avgLatencyMs}ms avg`
              : 'Recent eval trajectory'}
          </p>
        </div>

        <div className="flex items-center gap-1 rounded-full border border-[#E5E8EE] bg-[#F8F9FB] p-0.5">
          <button
            type="button"
            onClick={() => setMetric('passRate')}
            className={`rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors cursor-pointer ${
              isPass
                ? 'bg-[#14171F] text-white'
                : 'text-[#545B68] hover:text-[#12151C]'
            }`}
          >
            Pass Rate (%)
          </button>
          <button
            type="button"
            onClick={() => setMetric('latency')}
            className={`rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors cursor-pointer ${
              !isPass
                ? 'bg-[#14171F] text-white'
                : 'text-[#545B68] hover:text-[#12151C]'
            }`}
          >
            Avg Latency (ms)
          </button>
        </div>
      </div>

      <div className="mt-3 w-full">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          role="img"
          aria-label="10-run eval trend chart"
          className="h-auto w-full overflow-visible"
        >
          <defs>
            <linearGradient id={`${gradId}-area`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={fillColor} stopOpacity="0.22" />
              <stop offset="100%" stopColor={fillColor} stopOpacity="0.01" />
            </linearGradient>
          </defs>

          {/* Horizontal Gridlines */}
          {gridTicks.map((tick) => {
            const ratio = (tick - minVal) / (maxVal - minVal);
            const y = padTop + plotH - ratio * plotH;
            return (
              <g key={tick}>
                <line
                  x1={padLeft}
                  y1={y}
                  x2={width - padRight}
                  y2={y}
                  stroke="#EEF0F4"
                  strokeWidth="1"
                />
                <text
                  x={padLeft - 8}
                  y={y + 3.5}
                  textAnchor="end"
                  className="fill-[#767D8A] text-[10px] tabular-nums"
                >
                  {isPass ? `${tick}%` : `${tick}`}
                </text>
              </g>
            );
          })}

          {/* Area & Line */}
          {areaPath && <path d={areaPath} fill={`url(#${gradId}-area)`} />}
          {linePath && (
            <path
              d={linePath}
              fill="none"
              stroke={strokeColor}
              strokeWidth="2.25"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          )}

          {/* Active vertical guide */}
          {active && (
            <line
              x1={active.x}
              y1={padTop}
              x2={active.x}
              y2={padTop + plotH}
              stroke="#D3D8E2"
              strokeWidth="1"
              strokeDasharray="3 3"
            />
          )}

          {/* Data Points & X-axis Labels */}
          {coords.map((c, idx) => {
            const isHovered = idx === hoveredIdx;
            return (
              <g
                key={c.pt.runLabel}
                onMouseEnter={() => setHoveredIdx(idx)}
                className="cursor-pointer"
              >
                <rect
                  x={c.x - 16}
                  y={padTop}
                  width={32}
                  height={plotH + 22}
                  fill="transparent"
                />
                <circle
                  cx={c.x}
                  cy={c.y}
                  r={isHovered ? 5 : 3.2}
                  fill={isHovered ? strokeColor : '#FFFFFF'}
                  stroke={strokeColor}
                  strokeWidth="2"
                />
                <text
                  x={c.x}
                  y={height - 8}
                  textAnchor="middle"
                  className={`text-[10px] tabular-nums ${
                    isHovered ? 'fill-[#12151C] font-semibold' : 'fill-[#767D8A]'
                  }`}
                >
                  {c.pt.runLabel}
                </text>
              </g>
            );
          })}
        </svg>
      </div>
    </Card>
  );
};
