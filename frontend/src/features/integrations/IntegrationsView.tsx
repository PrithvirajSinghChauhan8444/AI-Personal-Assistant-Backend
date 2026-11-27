import React from 'react';
import {
  Play,
  Plug,
  Send,
  Volume2,
} from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { Switch } from '../../components/ui/Switch';
import { useWorkspace } from '../../state/WorkspaceContext';

const VOICE_CHOICES = [
  { id: 'am_michael (Natural English)', label: 'Michael · Natural English (Kokoro)' },
  { id: 'en_US-lessac-medium.onnx', label: 'Lessac · Crisp English (Piper)' },
  { id: 'hi_IN-pratham-medium.onnx', label: 'Pratham · Hindi (Piper)' },
];

export const IntegrationsView: React.FC = () => {
  const {
    mcpPlugins,
    toggleMcpPlugin,
    speechSettings,
    updateSpeechSettings,
    submitPrompt,
  } = useWorkspace();

  return (
    <section className="me2-scroll flex-1 overflow-y-auto bg-[#F8F9FB] px-4 py-5 sm:px-6 lg:px-8 lg:py-6">
      <div className="mx-auto max-w-5xl">
        <header>
          <h1 className="text-xl font-semibold tracking-tight text-[#12151C] sm:text-2xl">
            Connections, Plugins & Voice
          </h1>
          <p className="mt-1 text-sm text-[#545B68]">
            Manage Me2’s MCP tool plugins (YouTube, Excalidraw, Web Browser), local neural speech, and remote Telegram companion.
          </p>
        </header>

        {/* Voice & Telegram Companion Row */}
        <div className="mt-6 grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Card className="bg-white">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-start gap-3">
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#EEECFC] text-[#4B42B2]">
                  <Volume2 className="h-4.5 w-4.5" aria-hidden="true" />
                </span>
                <div>
                  <h2 className="text-sm font-semibold text-[#12151C]">
                    Local Neural Voice (Kokoro / Piper)
                  </h2>
                  <p className="mt-0.5 text-xs text-[#545B68]">
                    Speak summaries aloud offline without sending audio to cloud APIs.
                  </p>
                </div>
              </div>
              <Switch
                checked={speechSettings.enabled}
                onChange={(checked) => updateSpeechSettings({ enabled: checked })}
                label="Enable local neural voice"
              />
            </div>

            <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="voice-select"
                  className="block text-[11px] font-medium text-[#767D8A]"
                >
                  Voice preset
                </label>
                <select
                  id="voice-select"
                  value={speechSettings.voice}
                  onChange={(e) => updateSpeechSettings({ voice: e.target.value })}
                  className="mt-1 h-9 w-full rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] px-2.5 text-xs text-[#12151C] focus:border-[#B9C1D0] focus:outline-none"
                >
                  {VOICE_CHOICES.map((v) => (
                    <option key={v.id} value={v.id}>
                      {v.label}
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label
                  htmlFor="voice-speed"
                  className="block text-[11px] font-medium text-[#767D8A]"
                >
                  Playback speed ({speechSettings.speed.toFixed(1)}x)
                </label>
                <input
                  id="voice-speed"
                  type="range"
                  min={0.8}
                  max={1.4}
                  step={0.1}
                  value={speechSettings.speed}
                  onChange={(e) =>
                    updateSpeechSettings({ speed: Number(e.target.value) })
                  }
                  className="mt-2.5 w-full accent-[#14171F]"
                />
              </div>
            </div>
          </Card>

          <Card className="flex flex-col justify-between bg-white">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-start gap-3">
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#E8F3FF] text-[#1D5BA3]">
                  <Send className="h-4.5 w-4.5" aria-hidden="true" />
                </span>
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-sm font-semibold text-[#12151C]">
                      Telegram Mobile Companion
                    </h2>
                    <Badge tone="neutral">Wireframe Ready</Badge>
                  </div>
                  <p className="mt-1 text-xs leading-relaxed text-[#545B68]">
                    Chat with Me2 from your phone, send files straight to your PC, and tap Approve/Decline on remote HITL alerts.
                  </p>
                </div>
              </div>
            </div>

            <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[#F0F2F5] pt-3 text-xs">
              <span className="font-mono text-[#767D8A]">@me2_companion_bot</span>
              <Button
                variant="secondary"
                size="sm"
                onClick={() =>
                  submitPrompt(
                    'Show me how to pair and test my Telegram mobile bot with Me2.',
                    'system'
                  )
                }
              >
                Pairing guide
              </Button>
            </div>
          </Card>
        </div>

        {/* MCP Servers / Plugins */}
        <h2 className="mt-7 text-base font-semibold text-[#12151C]">
          MCP Tool Plugins
        </h2>
        <p className="mt-1 text-xs text-[#545B68]">
          Toggle extra abilities Me2 can reach for—like YouTube transcripts or Excalidraw diagrams.
        </p>

        <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
          {mcpPlugins.map((plugin) => (
            <Card key={plugin.id} className="flex flex-col justify-between bg-white">
              <div>
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-[#F0F2F5] text-[#12151C]">
                      <Plug className="h-4 w-4" aria-hidden="true" />
                    </span>
                    <div>
                      <h3 className="text-sm font-semibold text-[#12151C]">
                        {plugin.name}
                      </h3>
                      <span className="text-[11px] text-[#767D8A]">
                        {plugin.runtimeLabel}
                      </span>
                    </div>
                  </div>
                  <Switch
                    checked={plugin.enabled}
                    onChange={() => toggleMcpPlugin(plugin.id)}
                    label={`Enable ${plugin.name}`}
                  />
                </div>

                <p className="mt-3 text-xs leading-relaxed text-[#545B68]">
                  {plugin.description}
                </p>
              </div>

              <div className="mt-4 flex items-center justify-between border-t border-[#F0F2F5] pt-3">
                <Badge tone={plugin.enabled ? 'emerald' : 'neutral'}>
                  {plugin.enabled ? 'Enabled' : 'Disabled'}
                </Badge>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={!plugin.enabled}
                  onClick={() => submitPrompt(plugin.samplePrompt, 'research')}
                >
                  <Play className="h-3 w-3" aria-hidden="true" />
                  Try
                </Button>
              </div>
            </Card>
          ))}
        </div>
      </div>
    </section>
  );
};
