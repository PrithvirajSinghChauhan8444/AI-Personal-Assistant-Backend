import React, { useState } from 'react';
import { Check, Plus, X } from 'lucide-react';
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
  const visibleTasks = maxItems ? tasks.slice(0, maxItems) : tasks;

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    addTask(title, dueLabel, 'Personal');
    setTitle('');
    setShowAdd(false);
  };

  return (
    <Card className="flex flex-col justify-between bg-white">
      <div>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <img
              src="/icons/tasks-widget.png"
              alt=""
              aria-hidden="true"
              className="h-5 w-5 object-contain"
            />
            <h2 className="text-sm font-semibold text-[#12151C]">
              Google Tasks
            </h2>
            <Badge tone={openTaskCount > 0 ? 'amber' : 'emerald'}>
              {openTaskCount} open
            </Badge>
          </div>

          <div className="flex items-center gap-1.5">
            {showFullLink && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setActiveRoute('schedule')}
              >
                All tasks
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

        {showAdd && (
          <form
            onSubmit={handleCreate}
            className="mt-3 space-y-2 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] p-3"
          >
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="New task (e.g., Renew library books)"
              className="h-8 w-full rounded-lg border border-[#E5E8EE] bg-white px-2.5 text-xs text-[#12151C] placeholder-[#767D8A] focus:border-[#B9C1D0] focus:outline-none"
            />
            <div className="flex items-center justify-between gap-2">
              <input
                type="text"
                value={dueLabel}
                onChange={(e) => setDueLabel(e.target.value)}
                placeholder="Due (e.g., Tomorrow)"
                aria-label="Task due date"
                className="h-8 flex-1 rounded-lg border border-[#E5E8EE] bg-white px-2.5 text-xs text-[#12151C] focus:border-[#B9C1D0] focus:outline-none"
              />
              <Button
                type="submit"
                variant="primary"
                size="sm"
                disabled={!title.trim()}
              >
                Save Task
              </Button>
            </div>
          </form>
        )}

        <div className="mt-3.5 space-y-2">
          {visibleTasks.map((task) => (
            <button
              key={task.id}
              type="button"
              onClick={() => toggleTask(task.id)}
              className="flex w-full items-start gap-3 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] p-3 text-left transition-colors hover:border-[#CFD5E0] hover:bg-white cursor-pointer"
            >
              <span
                className={`mt-0.5 flex h-4.5 w-4.5 shrink-0 items-center justify-center rounded-[5px] border transition-colors ${
                  task.completed
                    ? 'border-[#14171F] bg-[#14171F] text-white'
                    : 'border-[#CFD5E0] bg-white'
                }`}
              >
                {task.completed && <Check className="h-3 w-3" strokeWidth={2.5} />}
              </span>
              <div className="min-w-0 flex-1">
                <div
                  className={`text-xs font-medium ${
                    task.completed
                      ? 'line-through text-[#767D8A]'
                      : 'text-[#12151C]'
                  }`}
                >
                  {task.title}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px] text-[#767D8A]">
                  <span>{task.listName}</span>
                  <span>·</span>
                  <span>{task.dueLabel}</span>
                </div>
              </div>
            </button>
          ))}
        </div>
      </div>
    </Card>
  );
};
