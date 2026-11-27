import React from 'react';
import { Archive, Trash2 } from 'lucide-react';
import { SearchInput } from '../../components/ui/SearchInput';

interface HistorySearchProps {
  query: string;
  onQueryChange: (q: string) => void;
  checkedCount: number;
  onArchiveChecked: () => void;
  onDeleteChecked: () => void;
  onClearChecked: () => void;
}

export const HistorySearch: React.FC<HistorySearchProps> = ({
  query,
  onQueryChange,
  checkedCount,
  onArchiveChecked,
  onDeleteChecked,
  onClearChecked,
}) => {
  return (
    <div className="px-4 pb-3">
      <SearchInput
        value={query}
        onChange={onQueryChange}
        placeholder="Search..."
        ariaLabel="Search chat history"
      />

      {checkedCount > 0 && (
        <div className="mt-2.5 flex items-center justify-between rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] px-2.5 py-1.5 text-xs">
          <span className="font-medium tabular-nums text-[#12151C]">
            {checkedCount} selected
          </span>
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={onArchiveChecked}
              title="Archive selected"
              className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11px] font-medium text-[#545B68] hover:bg-white hover:text-[#12151C] cursor-pointer"
            >
              <Archive className="h-3 w-3" aria-hidden="true" />
              Archive
            </button>
            <button
              type="button"
              onClick={onDeleteChecked}
              title="Delete selected"
              className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11px] font-medium text-[#A62626] hover:bg-[#FDECEB] cursor-pointer"
            >
              <Trash2 className="h-3 w-3" aria-hidden="true" />
              Delete
            </button>
            <button
              type="button"
              onClick={onClearChecked}
              className="rounded-lg px-1.5 py-1 text-[11px] text-[#767D8A] hover:text-[#12151C] cursor-pointer"
            >
              Clear
            </button>
          </div>
        </div>
      )}
    </div>
  );
};
