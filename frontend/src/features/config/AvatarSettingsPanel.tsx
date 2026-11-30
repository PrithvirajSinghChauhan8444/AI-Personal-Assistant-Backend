import React, { useRef, useState } from 'react';
import { RotateCcw, Upload } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { Switch } from '../../components/ui/Switch';
import { SPECIALIST_HELPERS } from '../../data/helpers';
import { useWorkspace } from '../../state/WorkspaceContext';
import type {
  AvatarFrameShape,
  AvatarMotionState,
  AvatarPackId,
  AvatarTintId,
  HelperId,
} from '../../types/agent';

const PACK_OPTIONS: {
  id: AvatarPackId;
  title: string;
  desc: string;
  previewSrc: string;
  animPreviewSrc?: string;
}[] = [
  {
    id: 'me2_mascots',
    title: 'Pip — Me2 Mascots',
    desc: 'One customizable Me2 companion with role-specific tools and colors for every helper.',
    previewSrc: '/mascots/pip-avatar-planner.png',
  },
  {
    id: 'chibi_doodles',
    title: 'Chibi Animal Doodles',
    desc: 'Clean hand-drawn chibi buddies with calm outfits — hoodie Capybara, office Duck, "?" Dino, Fox, Loaf Cat, Bunny, Duckling & Penguin.',
    previewSrc: '/icons/doodle-auto.png',
    animPreviewSrc: '/icons/doodle-auto-idle.webp',
  },
  {
    id: 'spirit_totems',
    title: 'Me2 Spirit Totems',
    desc: 'Minimalist silhouettes — star, origami bird, owl, fox, cube-cat, elephant, sprout & penguin.',
    previewSrc: '/icons/totem-auto.png',
    animPreviewSrc: '/icons/totem-auto-anim.webp',
  },
  {
    id: 'desk_bots',
    title: 'Porcelain Desk-Bots',
    desc: 'Matte-white mini companions with distinct visor colors & perched composer mascot.',
    previewSrc: '/icons/bot-auto.png',
  },
  {
    id: 'frosted_icons',
    title: 'Frosted Pastel Icons',
    desc: 'Calm object-first translucent icons for minimal utility focus.',
    previewSrc: '/icons/helper-auto.png',
  },
];

const SHAPE_OPTIONS: { id: AvatarFrameShape; label: string }[] = [
  { id: 'circle', label: 'Circle' },
  { id: 'squircle', label: 'Rounded Square' },
  { id: 'cutout', label: 'Floating Cutout' },
];

const TINT_OPTIONS: { id: AvatarTintId; label: string; swatch: string }[] = [
  { id: 'default', label: 'Default', swatch: 'bg-[#E5E8EE]' },
  { id: 'iris', label: 'Iris', swatch: 'bg-[#6D63E6]' },
  { id: 'sky', label: 'Sky', swatch: 'bg-[#2E7AD1]' },
  { id: 'mint', label: 'Mint', swatch: 'bg-[#1D9A64]' },
  { id: 'amber', label: 'Amber', swatch: 'bg-[#D98816]' },
  { id: 'violet', label: 'Violet', swatch: 'bg-[#7A5AF8]' },
  { id: 'rose', label: 'Rose', swatch: 'bg-[#D6457C]' },
  { id: 'obsidian', label: 'Obsidian', swatch: 'bg-[#14171F]' },
];

export const AvatarSettingsPanel: React.FC = () => {
  const {
    config,
    updateAgentAppearance,
    updateHelperVisual,
    resetAgentAppearance,
  } = useWorkspace();
  const [selectedId, setSelectedId] = useState<HelperId>('auto');
  const [previewMotion, setPreviewMotion] = useState<AvatarMotionState>('idle');
  const uploadRef = useRef<HTMLInputElement | null>(null);

  const appearance = config.agentAppearance;
  const activeHelper =
    SPECIALIST_HELPERS.find((h) => h.id === selectedId) ?? SPECIALIST_HELPERS[0];
  const activeVisual = appearance.perHelper[selectedId] ?? {};

  const handleUploadCustom = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        updateHelperVisual(selectedId, { customImageUrl: reader.result });
      }
    };
    reader.readAsDataURL(file);
  };

  return (
    <div className="space-y-5">
      {/* Style Pack Selector */}
      <Card className="bg-white">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-[#12151C]">
              Visual Avatar Pack
            </h2>
            <p className="mt-0.5 text-xs text-[#545B68]">
              Pick the signature look that identifies your Me2 helpers everywhere in the workspace.
            </p>
          </div>
          <Button variant="ghost" size="sm" onClick={resetAgentAppearance}>
            <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
            Reset defaults
          </Button>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
          {PACK_OPTIONS.map((pack) => {
            const active = appearance.globalPack === pack.id;
            return (
              <button
                key={pack.id}
                type="button"
                onClick={() => updateAgentAppearance({ globalPack: pack.id })}
                className={`group flex items-start gap-3.5 rounded-2xl border p-3.5 text-left transition-colors cursor-pointer ${
                  active
                    ? 'border-[#14171F] bg-[#F8F9FB]'
                    : 'border-[#E5E8EE] bg-white hover:border-[#CFD5E0]'
                }`}
              >
                <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl border border-[#E5E8EE] bg-white">
                  {pack.animPreviewSrc && active ? (
                    <picture className="contents">
                      <source
                        srcSet={pack.previewSrc}
                        media="(prefers-reduced-motion: reduce)"
                      />
                      <img
                        src={pack.animPreviewSrc}
                        alt=""
                        aria-hidden="true"
                        className="me2-avatar-hover h-10 w-10 object-contain"
                      />
                    </picture>
                  ) : (
                    <img
                      src={pack.previewSrc}
                      alt=""
                      aria-hidden="true"
                      className="me2-avatar-hover h-10 w-10 object-contain"
                    />
                  )}
                </span>
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-[#12151C]">
                      {pack.title}
                    </span>
                    {active && <Badge tone="obsidian">Active</Badge>}
                  </div>
                  <p className="mt-1 text-[11.5px] leading-relaxed text-[#545B68]">
                    {pack.desc}
                  </p>
                </div>
              </button>
            );
          })}
        </div>

        {/* Shape & Perched Companion Controls */}
        <div className="mt-4 grid grid-cols-1 gap-4 border-t border-[#F0F2F5] pt-4 sm:grid-cols-2">
          <div>
            <div className="text-xs font-medium text-[#12151C]">
              Avatar Frame Shape
            </div>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {SHAPE_OPTIONS.map((shape) => (
                <button
                  key={shape.id}
                  type="button"
                  onClick={() =>
                    updateAgentAppearance({ globalShape: shape.id })
                  }
                  className={`rounded-full px-3 py-1 text-xs font-medium transition-colors cursor-pointer ${
                    appearance.globalShape === shape.id
                      ? 'bg-[#14171F] text-white'
                      : 'border border-[#E5E8EE] bg-[#F8F9FB] text-[#545B68] hover:text-[#12151C]'
                  }`}
                >
                  {shape.label}
                </button>
              ))}
            </div>
          </div>

          <div className="flex items-center justify-between gap-3 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] px-3.5 py-2.5">
            <div>
              <div className="text-xs font-semibold text-[#12151C]">
                Pip on Composer
              </div>
              <div className="text-[11px] text-[#545B68]">
                Shows the active helper sitting above your message box
              </div>
            </div>
            <Switch
              checked={appearance.showSeatedCompanion}
              onChange={(checked) =>
                updateAgentAppearance({ showSeatedCompanion: checked })
              }
              label="Toggle perched companion on composer"
            />
          </div>
        </div>
      </Card>

      {/* Per-Helper Customizer */}
      <Card className="bg-white">
        <h2 className="text-sm font-semibold text-[#12151C]">
          Customize Individual Helpers
        </h2>
        <p className="mt-0.5 text-xs text-[#545B68]">
          Select any specialist below to rename it, change its color aura, swap its style, or upload a custom image.
        </p>

        <div className="mt-4 flex flex-wrap gap-2">
          {SPECIALIST_HELPERS.map((helper) => {
            const active = selectedId === helper.id;
            const customLabel =
              appearance.perHelper[helper.id]?.customName?.trim() ||
              helper.shortLabel;
            return (
              <button
                key={helper.id}
                type="button"
                onClick={() => setSelectedId(helper.id)}
                className={`group inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer ${
                  active
                    ? 'border-[#14171F] bg-[#14171F] text-white'
                    : 'border-[#E5E8EE] bg-[#F8F9FB] text-[#12151C] hover:border-[#CFD5E0]'
                }`}
              >
                <HelperAvatar helperId={helper.id} size="xs" />
                <span>{customLabel}</span>
              </button>
            );
          })}
        </div>

        <div className="mt-5 grid grid-cols-1 gap-5 rounded-2xl border border-[#E5E8EE] bg-[#F8F9FB] p-4 md:grid-cols-[auto_1fr]">
          {/* Live Preview */}
          <div className="flex flex-col items-center justify-center rounded-xl border border-[#E5E8EE] bg-white px-5 py-4 text-center">
            <div
              key={`${selectedId}-${activeVisual.pack ?? appearance.globalPack}-${appearance.globalShape}-${activeVisual.tint ?? 'default'}-${previewMotion}`}
              className="me2-avatar-pop"
            >
              <HelperAvatar
                helperId={selectedId}
                size="lg"
                motion={previewMotion}
              />
            </div>
            <div className="mt-2.5 text-xs font-semibold text-[#12151C]">
              {activeVisual.customName?.trim() || activeHelper.name}
            </div>
            <div className="font-mono text-[11px] text-[#767D8A]">
              {activeHelper.handle}
            </div>
            <div className="mt-2.5 inline-flex rounded-full border border-[#E5E8EE] bg-[#F8F9FB] p-0.5">
              {(
                [
                  { id: 'idle', label: 'Idle' },
                  { id: 'active', label: 'Excited' },
                  { id: 'static', label: 'Still' },
                ] as { id: AvatarMotionState; label: string }[]
              ).map((mode) => (
                <button
                  key={mode.id}
                  type="button"
                  onClick={() => setPreviewMotion(mode.id)}
                  className={`rounded-full px-2 py-0.5 text-[10.5px] font-medium transition-colors cursor-pointer ${
                    previewMotion === mode.id
                      ? 'bg-[#14171F] text-white'
                      : 'text-[#545B68] hover:text-[#12151C]'
                  }`}
                >
                  {mode.label}
                </button>
              ))}
            </div>
          </div>

          {/* Controls */}
          <div className="space-y-3.5">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="helper-custom-name"
                  className="block text-[11px] font-medium text-[#545B68]"
                >
                  Display name
                </label>
                <input
                  id="helper-custom-name"
                  type="text"
                  value={activeVisual.customName ?? ''}
                  placeholder={activeHelper.name}
                  onChange={(e) =>
                    updateHelperVisual(selectedId, {
                      customName: e.target.value,
                    })
                  }
                  className="mt-1 h-9 w-full rounded-xl border border-[#E5E8EE] bg-white px-3 text-xs text-[#12151C] placeholder-[#767D8A] focus:border-[#B9C1D0] focus:outline-none"
                />
              </div>

              <div>
                <label
                  htmlFor="helper-pack-override"
                  className="block text-[11px] font-medium text-[#545B68]"
                >
                  Icon style override
                </label>
                <select
                  id="helper-pack-override"
                  value={activeVisual.pack ?? 'inherit'}
                  onChange={(e) =>
                    updateHelperVisual(selectedId, {
                      pack:
                        e.target.value === 'inherit'
                          ? undefined
                          : (e.target.value as AvatarPackId),
                    })
                  }
                  className="mt-1 h-9 w-full rounded-xl border border-[#E5E8EE] bg-white px-2.5 text-xs text-[#12151C] focus:border-[#B9C1D0] focus:outline-none"
                >
                  <option value="inherit">Use global pack</option>
                  <option value="me2_mascots">Pip — Me2 Mascot</option>
                  <option value="chibi_doodles">Chibi Animal Doodle</option>
                  <option value="spirit_totems">Me2 Spirit Totem</option>
                  <option value="desk_bots">Porcelain Desk-Bot</option>
                  <option value="frosted_icons">Frosted Pastel Icon</option>
                </select>
              </div>
            </div>

            <div>
              <div className="text-[11px] font-medium text-[#545B68]">
                Color aura
              </div>
              <div className="mt-1.5 flex flex-wrap gap-1.5">
                {TINT_OPTIONS.map((opt) => {
                  const isCurrent = (activeVisual.tint ?? 'default') === opt.id;
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() =>
                        updateHelperVisual(selectedId, { tint: opt.id })
                      }
                      className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium transition-colors cursor-pointer ${
                        isCurrent
                          ? 'border-[#14171F] bg-white text-[#12151C]'
                          : 'border-[#E5E8EE] bg-white/70 text-[#545B68] hover:bg-white'
                      }`}
                    >
                      <span
                        className={`h-2.5 w-2.5 rounded-full ${opt.swatch}`}
                      />
                      {opt.label}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 pt-1">
              <input
                ref={uploadRef}
                type="file"
                accept="image/*"
                className="hidden"
                onChange={handleUploadCustom}
              />
              <Button
                variant="secondary"
                size="sm"
                onClick={() => uploadRef.current?.click()}
              >
                <Upload className="h-3.5 w-3.5" aria-hidden="true" />
                Upload custom image
              </Button>
              {activeVisual.customImageUrl && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    updateHelperVisual(selectedId, {
                      customImageUrl: undefined,
                    })
                  }
                >
                  Remove custom image
                </Button>
              )}
            </div>
          </div>
        </div>
      </Card>
    </div>
  );
};
