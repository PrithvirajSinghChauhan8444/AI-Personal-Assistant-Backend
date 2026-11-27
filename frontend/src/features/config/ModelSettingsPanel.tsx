import React from 'react';
import { Cpu, Lock } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { Switch } from '../../components/ui/Switch';
import { SPECIALIST_HELPERS } from '../../data/helpers';
import { MODEL_OPTIONS } from '../../data/mockConfig';
import { useWorkspace } from '../../state/WorkspaceContext';

export const ModelSettingsPanel: React.FC = () => {
  const { config, updateConfig, setHelperModel } = useWorkspace();

  return (
    <div className="space-y-5">
      <Card className="bg-white">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex items-start gap-3">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#EEECFC] text-[#4B42B2]">
              <Lock className="h-4.5 w-4.5" aria-hidden="true" />
            </span>
            <div>
              <div className="flex items-center gap-2">
                <h3 className="text-sm font-semibold text-[#12151C]">
                  Private Local Mode (Ollama)
                </h3>
                <Badge tone={config.useLocalOllama ? 'emerald' : 'neutral'}>
                  {config.useLocalOllama ? 'Offline Active' : 'Cloud + Local'}
                </Badge>
              </div>
              <p className="mt-1 text-xs text-[#545B68]">
                Run Me2 100% locally on your own machine with zero external telemetry.
              </p>
            </div>
          </div>

          <Switch
            checked={config.useLocalOllama}
            onChange={(checked) => updateConfig({ useLocalOllama: checked })}
            label="Toggle private local Ollama mode"
          />
        </div>
      </Card>

      <Card className="bg-white">
        <div className="flex items-center gap-2">
          <Cpu className="h-4 w-4 text-[#545B68]" aria-hidden="true" />
          <h3 className="text-sm font-semibold text-[#12151C]">
            Default Everyday Model
          </h3>
        </div>
        <p className="mt-1 text-xs text-[#545B68]">
          Used for general chats and planning when a helper does not have a specific override.
        </p>

        <div className="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          {MODEL_OPTIONS.map((opt) => {
            const selected = config.defaultModel === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                onClick={() => updateConfig({ defaultModel: opt.id })}
                className={`rounded-xl border p-3 text-left transition-colors cursor-pointer ${
                  selected
                    ? 'border-[#14171F] bg-[#F8F9FB]'
                    : 'border-[#E5E8EE] bg-white hover:border-[#CFD5E0]'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-semibold text-[#12151C]">
                    {opt.label}
                  </span>
                  <Badge tone={opt.isLocal ? 'emerald' : 'neutral'}>
                    {opt.provider}
                  </Badge>
                </div>
                <p className="mt-1 text-[11.5px] text-[#767D8A]">{opt.speedNote}</p>
              </button>
            );
          })}
        </div>
      </Card>

      <Card className="bg-white">
        <h3 className="text-sm font-semibold text-[#12151C]">
          Per-Helper Model Overrides
        </h3>
        <p className="mt-1 text-xs text-[#545B68]">
          Optionally assign faster or heavier models to specific helpers.
        </p>

        <div className="mt-4 divide-y divide-[#F0F2F5]">
          {SPECIALIST_HELPERS.map((helper) => (
            <div
              key={helper.id}
              className="flex flex-wrap items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
            >
              <div className="flex items-center gap-2.5">
                <HelperAvatar helperId={helper.id} size="sm" />
                <div>
                  <div className="text-xs font-semibold text-[#12151C]">
                    {helper.name}
                  </div>
                  <div className="text-[11px] text-[#767D8A]">{helper.tagline}</div>
                </div>
              </div>

              <select
                aria-label={`Model for ${helper.name}`}
                value={config.helperModels[helper.id] ?? helper.model}
                onChange={(e) => setHelperModel(helper.id, e.target.value)}
                className="h-8 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] px-2.5 font-mono text-xs text-[#12151C] focus:border-[#B9C1D0] focus:outline-none"
              >
                {MODEL_OPTIONS.map((opt) => (
                  <option key={opt.id} value={opt.id}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
};
