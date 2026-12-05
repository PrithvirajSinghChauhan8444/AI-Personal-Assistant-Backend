import React from 'react';
import { CloudSun, Droplets, MapPin, Sun, Wind } from 'lucide-react';
import { Card } from '../../components/ui/Card';

export const WeatherWidget: React.FC = () => {
  return (
    <Card
      padding="md"
      className="relative overflow-hidden bg-gradient-to-br from-[#E4EFE6] via-[#F2F6F1] to-white"
    >
      {/* Subtle organic atmospheric highlight */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-10 -right-10 h-32 w-32 rounded-full bg-[#D5E6D7]/55 blur-2xl"
      />

      <div className="relative flex items-center justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="inline-flex items-center gap-1 text-xs font-semibold text-[#1E3B2B]">
              <MapPin className="h-3 w-3 text-[#2F5E44]" aria-hidden="true" />
              San Francisco
            </span>
            <span className="rounded-full bg-white/80 px-2 py-0.5 text-[10.5px] font-medium tabular-nums text-[#4E5B53]">
              H 21° · L 13°
            </span>
          </div>

          <div className="mt-2 flex items-baseline gap-2.5">
            <span className="text-[32px] font-bold leading-none tracking-tight tabular-nums text-[#18231C]">
              18°C
            </span>
            <span className="text-sm font-medium text-[#4E5B53]">
              Partly Cloudy
            </span>
          </div>
        </div>

        <div className="flex h-13 w-13 shrink-0 items-center justify-center rounded-2xl bg-white/85 text-[#2F5E44] shadow-[0_4px_14px_rgba(30,59,43,0.06)]">
          <CloudSun className="h-7 w-7" aria-hidden="true" />
        </div>
      </div>

      <div className="relative mt-3 flex flex-wrap items-center gap-2">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-white/75 px-2.5 py-1 text-[11px] font-medium tabular-nums text-[#3D4E44]">
          <Droplets className="h-3 w-3 text-[#2F5E44]" aria-hidden="true" />
          58% Humidity
        </span>
        <span className="inline-flex items-center gap-1.5 rounded-full bg-white/75 px-2.5 py-1 text-[11px] font-medium tabular-nums text-[#3D4E44]">
          <Wind className="h-3 w-3 text-[#2F5E44]" aria-hidden="true" />
          12 km/h
        </span>
        <span className="inline-flex items-center gap-1.5 rounded-full bg-white/75 px-2.5 py-1 text-[11px] font-medium tabular-nums text-[#3D4E44]">
          <Sun className="h-3 w-3 text-[#8B5E24]" aria-hidden="true" />
          UV 3
        </span>
      </div>
    </Card>
  );
};
