import React, { useState } from 'react';
import {
  Check,
  FileAudio,
  FileSpreadsheet,
  FileText,
  PenTool,
  Send,
  Sparkles,
} from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { SearchInput } from '../../components/ui/SearchInput';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { ArtifactKind } from '../../types/memory';
import { ArtifactStorageCard } from './ArtifactStorageCard';

const KIND_FILTERS: { id: 'all' | ArtifactKind; label: string }[] = [
  { id: 'all', label: 'All artifacts' },
  { id: 'diagram', label: 'Diagrams' },
  { id: 'document', label: 'Parsed Docs' },
  { id: 'transcript', label: 'Audio Transcripts' },
  { id: 'report', label: 'Reports' },
];

const KIND_ICON: Record<
  ArtifactKind,
  React.ComponentType<{ className?: string }>
> = {
  diagram: PenTool,
  document: FileSpreadsheet,
  transcript: FileAudio,
  report: FileText,
};

export const ArtifactsView: React.FC = () => {
  const { artifacts, shareArtifactToTelegram, submitPrompt } = useWorkspace();
  const [filter, setFilter] = useState<'all' | ArtifactKind>('all');
  const [search, setSearch] = useState('');

  const visible = artifacts.filter((item) => {
    const matchesFilter = filter === 'all' || item.kind === filter;
    const matchesSearch =
      !search.trim() ||
      item.title.toLowerCase().includes(search.toLowerCase()) ||
      item.filename.toLowerCase().includes(search.toLowerCase()) ||
      item.summary.toLowerCase().includes(search.toLowerCase());
    return matchesFilter && matchesSearch;
  });

  return (
    <section className="me2-scroll flex-1 overflow-y-auto bg-[#F8F9FB] px-4 py-5 sm:px-6 lg:px-8 lg:py-6">
      <div className="mx-auto max-w-5xl">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-xl font-semibold tracking-tight text-[#12151C] sm:text-2xl">
              Artifacts & Saved Files
            </h1>
            <p className="mt-1 text-sm text-[#545B68]">
              Visual Excalidraw diagrams, parsed PDFs, Whisper audio transcripts, and long reports saved by Me2.
            </p>
          </div>
          <Button
            variant="primary"
            size="sm"
            onClick={() =>
              submitPrompt(
                'Create a visual Excalidraw diagram summarizing my week.',
                'summarizer'
              )
            }
          >
            <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
            New diagram
          </Button>
        </header>

        <ArtifactStorageCard artifacts={artifacts} />

        <div className="mt-5 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap gap-1.5">
            {KIND_FILTERS.map((tab) => (
              <button
                key={tab.id}
                type="button"
                onClick={() => setFilter(tab.id)}
                className={`rounded-full px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer ${
                  filter === tab.id
                    ? 'bg-[#14171F] text-white'
                    : 'border border-[#E5E8EE] bg-white text-[#545B68] hover:text-[#12151C]'
                }`}
              >
                {tab.label}
              </button>
            ))}
          </div>

          <SearchInput
            value={search}
            onChange={setSearch}
            placeholder="Search files..."
            ariaLabel="Search saved artifacts"
            className="w-full sm:w-64"
          />
        </div>

        <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2">
          {visible.length === 0 ? (
            <Card className="md:col-span-2 text-center text-sm text-[#545B68]">
              No matching artifacts found. Try another filter or ask Me2 to parse a document or create a diagram.
            </Card>
          ) : (
            visible.map((item) => {
              const Icon = KIND_ICON[item.kind];
              return (
                <Card key={item.id} className="flex flex-col justify-between bg-white">
                  <div>
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex items-start gap-3 min-w-0">
                        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#F0F2F5] text-[#12151C]">
                          <Icon className="h-4.5 w-4.5" aria-hidden="true" />
                        </span>
                        <div className="min-w-0">
                          <h2 className="truncate text-sm font-semibold text-[#12151C]">
                            {item.title}
                          </h2>
                          <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[11px] text-[#767D8A]">
                            <span className="font-mono">{item.filename}</span>
                            <span>·</span>
                            <span className="tabular-nums">{item.sizeLabel}</span>
                            <span>·</span>
                            <span>{item.createdAt}</span>
                          </div>
                        </div>
                      </div>
                      <HelperAvatar helperId={item.sourceHelper} size="xs" />
                    </div>

                    <p className="mt-3 text-[13px] leading-relaxed text-[#545B68]">
                      {item.summary}
                    </p>
                  </div>

                  <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[#F0F2F5] pt-3">
                    {item.sharedToTelegram ? (
                      <Badge tone="emerald">
                        <Check className="h-3 w-3" aria-hidden="true" />
                        Sent to Telegram
                      </Badge>
                    ) : (
                      <span className="text-[11px] text-[#767D8A]">
                        Stored in workspace/artifacts
                      </span>
                    )}

                    <div className="flex items-center gap-2">
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled={item.sharedToTelegram}
                        onClick={() => shareArtifactToTelegram(item.id)}
                      >
                        <Send className="h-3 w-3" aria-hidden="true" />
                        {item.sharedToTelegram ? 'Shared' : 'Share to Telegram'}
                      </Button>
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() =>
                          submitPrompt(
                            `Open and summarize "${item.filename}" with next action items.`,
                            item.sourceHelper
                          )
                        }
                      >
                        Ask Me2
                      </Button>
                    </div>
                  </div>
                </Card>
              );
            })
          )}
        </div>
      </div>
    </section>
  );
};
