import React from 'react';
import { Droplets, MapPin, Sun, Wind, type LucideIcon } from 'lucide-react';
import { Card } from '../../components/ui/Card';
import { WeatherIllustration } from './WeatherIllustration';

const WEATHER = {
  location: 'San Francisco',
  temperature: 18,
  condition: 'Partly cloudy',
  high: 21,
  low: 13,
  humidity: '58',
  wind: '12',
  uv: '3',
} as const;

interface WeatherStatProps {
  icon: LucideIcon;
  value: string;
  label: string;
  unit?: string;
}

const WeatherStat: React.FC<WeatherStatProps> = ({
  icon: Icon,
  value,
  label,
  unit,
}) => {
  return (
    <div className="min-w-0">
      <div className="flex items-center gap-0.5 text-[#2F5E44]">
        <Icon
          className="h-2.5 w-2.5 shrink-0"
          strokeWidth={1.9}
          aria-hidden="true"
        />
        <span className="truncate text-[9.5px] font-semibold tabular-nums text-[#18231C]">
          {value}
        </span>
        {unit && (
          <span className="text-[8px] font-medium text-[#526257]">
            {unit}
          </span>
        )}
      </div>
      <div className="mt-0.5 truncate text-[9px] font-medium text-[#526257]">
        {label}
      </div>
    </div>
  );
};

export const WeatherWidget: React.FC = () => {
  return (
    <Card padding="none" className="relative overflow-hidden">
      <div className="relative h-[92px] overflow-hidden">
        <WeatherIllustration className="absolute inset-0 h-full w-full" />

        <div className="absolute inset-x-0 top-0 flex items-start justify-between gap-2 p-3">
          <span className="inline-flex items-center gap-1 rounded-full bg-white/80 px-2 py-1 text-[10px] font-semibold text-[#1E3B2B] shadow-[0_1px_2px_rgba(24,35,28,0.06)]">
            <MapPin
              className="h-2.5 w-2.5 shrink-0 text-[#2F5E44]"
              aria-hidden="true"
            />
            <span className="whitespace-nowrap">{WEATHER.location}</span>
          </span>

          <span className="rounded-full bg-white/75 px-2 py-1 text-[9.5px] font-medium text-[#4E5B53]">
            Now
          </span>
        </div>
      </div>

      <div className="px-3.5 pb-2.5 pt-2">
        <div className="flex items-end justify-between gap-2">
          <div className="flex items-baseline gap-0.5">
            <span className="text-[34px] font-semibold leading-none tracking-[-0.035em] tabular-nums text-[#18231C]">
              {WEATHER.temperature}
            </span>
            <span className="text-sm font-medium text-[#4E5B53]">°C</span>
          </div>

          <div className="mb-0.5 flex items-center gap-1 text-[10px] tabular-nums text-[#4E5B53]">
            <span className="font-semibold text-[#18231C]">H</span>
            <span>{WEATHER.high}°</span>
            <span className="text-[#B9C7B6]">·</span>
            <span className="font-semibold text-[#18231C]">L</span>
            <span>{WEATHER.low}°</span>
          </div>
        </div>

        <p className="mt-0.5 text-[11px] font-medium text-[#3D4E44]">
          {WEATHER.condition}
        </p>

        <div className="mt-1.5 grid grid-cols-3 gap-1 rounded-[12px] bg-[#F3F7F0] px-2 py-1">
          <WeatherStat
            icon={Droplets}
            value={WEATHER.humidity}
            unit="%"
            label="Humidity"
          />
          <WeatherStat
            icon={Wind}
            value={WEATHER.wind}
            unit="km/h"
            label="Wind"
          />
          <WeatherStat icon={Sun} value={WEATHER.uv} label="UV index" />
        </div>
      </div>
    </Card>
  );
};
