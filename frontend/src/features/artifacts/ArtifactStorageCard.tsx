import React from 'react';
import { Archive } from 'lucide-react';
import {
  HorizontalBarChart,
  type HorizontalBarItem,
} from '../../components/charts/Charts';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import type { ArtifactItem, ArtifactKind } from '../../types/memory';

const KIND_LABEL: Record<ArtifactKind, string> = {
  report: 'Reports',
  diagram: 'Diagrams',
  document: 'Parsed docs',
  transcript: 'Transcripts',
};

const KIND_COLOR: Record<ArtifactKind, string> = {
  report: '#C28A3C',
  diagram: '#7A74A8',
  document: '#2F5E44',
  transcript: '#5E8A74',
};

const KIND_ORDER: ArtifactKind[] = [
  'document',
  'report',
  'transcript',
  'diagram',
];

function sizeToKb(label: string): number {
  const match = label.match(/([\d.]+)\s*(KB|MB|GB)/i);
  if (!match) return 0;

  const value = Number(match[1]);
  const unit = match[2].toUpperCase();

  if (unit === 'GB') return value * 1024 * 1024;
  if (unit === 'MB') return value * 1024;
  return value;
}

function formatSize(kb: number): string {
  if (kb >= 1024) {
    return `${(kb / 1024).toFixed(1)} MB`;
  }
  return `${Math.round(kb)} KB`;
}

interface ArtifactStorageCardProps {
  artifacts: ArtifactItem[];
}

export const ArtifactStorageCard: React.FC<ArtifactStorageCardProps> = ({
  artifacts,
}) => {
  const grouped = new Map<ArtifactKind, number>();
  let totalKb = 0;

  for (const artifact of artifacts) {
    const size = sizeToKb(artifact.sizeLabel);
    totalKb += size;
    grouped.set(artifact.kind, (grouped.get(artifact.kind) ?? 0) + size);
  }

  const items: HorizontalBarItem[] = KIND_ORDER.filter((kind) =>
    grouped.has(kind)
  ).map((kind) => ({
    label: KIND_LABEL[kind],
    value: grouped.get(kind) ?? 0,
    color: KIND_COLOR[kind],
    valueLabel: formatSize(grouped.get(kind) ?? 0),
  }));

  const sharedCount = artifacts.filter((item) => item.sharedToTelegram).length;

  return (
    <Card className="mt-5 bg-white">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-xl bg-[#F4EAD8] text-[#8B5E24]">
              <Archive className="h-4 w-4" aria-hidden="true" />
            </span>
            <div>
              <h2 className="text-sm font-semibold text-[#18231C]">
                Library composition
              </h2>
              <p className="mt-0.5 text-[11px] text-[#6B7A70]">
                {artifacts.length} artifacts · {formatSize(totalKb)} saved
              </p>
            </div>
          </div>
        </div>
        <Badge tone="emerald">
          {sharedCount} shared to Telegram
        </Badge>
      </div>

      <HorizontalBarChart
        items={items}
        className="mt-4"
        ariaLabel={`Storage by artifact type. Total ${formatSize(totalKb)}.`}
      />
    </Card>
  );
};
