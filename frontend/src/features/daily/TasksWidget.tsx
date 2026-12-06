import React, { useState } from 'react';
import { Check, Plus, X } from 'lucide-react';
import { DonutChart } from '../../components/charts/Charts';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { useWorkspace } from '../../state/WorkspaceContext';

interface TasksWidgetProps {
  maxItems?: number;
  showFullLink?: boolean;
}

export const TasksWidget: React.FC<TasksWidgetProps> = ({
  maxItems,
  showFullLink = false,
}) => {
  const { tasks, toggleTask, addTask, setActiveRoute } = useWorkspace();
  const [showAdd, setShowAdd] = useState(false);
  const [title, setTitle] = useState('');
  const [dueLabel, setDueLabel] = useState('Today');

  const openTaskCount = tasks.filter((t) => !t.completed).length;
  const completedTaskCount = tasks.length - openTaskCount;
  const completionPercent =
    tasks.length > 0
      ? Math.round((completedTaskCount / tasks.length) * 100)
      : 0;
  const visibleTasks = maxItems ? tasks.slice(0, maxItems) : tasks;

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    addTask(title, dueLabel, 'Personal');
    setTitle('');
    setShowAdd(false);
  };

  return (
    <Card
      padding="md"
      className="flex h-full min-h-0 flex-col bg-gradient-to-br from-[#F7FCFA] via-white to-white"
    >
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <img
            src="/icons/tasks-widget.png"
            alt=""
            aria-hidden="true"
            className="h-4.5 w-4.5 object-contain"
          />
          <h2 className="text-sm font-bold text-[#18231C]">
            Tasks
          </h2>
          <Badge tone={openTaskCount > 0 ? 'emerald' : 'neutral'}>
            {openTaskCount} open
          </Badge>
        </div>

        <div className="flex items-center gap-1">
          {showFullLink && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setActiveRoute('schedule')}
            >
              All
            </Button>
          )}
          <Button
            variant="secondary"
            size="sm"
            onClick={() => setShowAdd((prev) => !prev)}
          >
            {showAdd ? (
              <X className="h-3.5 w-3.5" aria-hidden="true" />
            ) : (
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            )}
            {showAdd ? 'Close' : 'Task'}
          </Button>
        </div>
      </div>

      <div className="mt-2.5 flex shrink-0 items-center gap-3 rounded-2xl border border-[#E2E7DD] bg-[#F7FAF5] px-3 py-2">
        <DonutChart
          segments={[
            { label: 'Done', value: completedTaskCount, color: '#2F5E44' },
            { label: 'Open', value: openTaskCount, color: '#D8E3D8' },
          ]}
          centerValue={`${completionPercent}%`}
          centerLabel="done"
          size="sm"
          showLegend={false}
          ariaLabel={`Task completion: ${completedTaskCount} done, ${openTaskCount} open.`}
        />
        <div className="min-w-0">
          <div className="text-[11px] font-semibold text-[#18231C]">
            Task completion
          </div>
          <p className="mt-0.5 text-[10.5px] tabular-nums text-[#5B6860]">
            {completedTaskCount} done · {openTaskCount} open
          </p>
        </div>
      </div>

      {showAdd && (
        <form
          onSubmit={handleCreate}
          className="mt-2.5 shrink-0 space-y-2 rounded-2xl border border-[#B2DFDB] bg-[#E0F2F1]/45 p-2.5"
        >
          <input
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="New task (e.g., Renew library books)"
            className="h-8 w-full rounded-xl border border-[#B2DFDB] bg-white px-2.5 text-xs text-[#141829] placeholder-[#4A6B66] focus:border-[#00796B] focus:outline-none"
          />
          <div className="flex items-center justify-between gap-2">
            <input
              type="text"
              value={dueLabel}
              onChange={(e) => setDueLabel(e.target.value)}
              placeholder="Due (e.g., Tomorrow)"
              aria-label="Task due date"
              className="h-8 flex-1 rounded-xl border border-[#B2DFDB] bg-white px-2.5 text-xs text-[#141829] focus:border-[#00796B] focus:outline-none"
            />
            <Button
              type="submit"
              variant="primary"
              size="sm"
              disabled={!title.trim()}
            >
              Save
            </Button>
          </div>
        </form>
      )}

      <div className="me2-scroll mt-2.5 min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-0.5">
        {visibleTasks.map((task) => (
          <button
            key={task.id}
            type="button"
            onClick={() => toggleTask(task.id)}
            className="flex w-full items-start gap-2.5 rounded-2xl bg-[#F4F6F3] px-3 py-2 text-left transition-colors hover:bg-[#EAF1EA] cursor-pointer"
          >
            <span
              className={`mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px] border transition-colors ${
                task.completed
                  ? 'border-[#1E3B2B] bg-[#1E3B2B] text-white'
                  : 'border-[#B6C4B8] bg-white'
              }`}
            >
              {task.completed && <Check className="h-2.5 w-2.5" strokeWidth={2.5} />}
            </span>
            <div className="min-w-0 flex-1">
              <div
                className={`truncate text-xs font-medium ${
                  task.completed
                    ? 'line-through text-[#5A7570]'
                    : 'text-[#102A26]'
                }`}
              >
                {task.title}
              </div>
              <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-[#4A6B66]">
                <span>{task.listName}</span>
                <span>·</span>
                <span>{task.dueLabel}</span>
              </div>
            </div>
          </button>
        ))}
      </div>
    </Card>
  );
};
