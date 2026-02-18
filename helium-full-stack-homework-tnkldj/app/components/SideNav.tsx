'use client';

import { ComponentEntry } from '../lib/database';

interface SideNavProps {
  currentPage: 'editor' | 'localization';
  onPageChange: (page: 'editor' | 'localization') => void;
  components: ComponentEntry[];
  selectedComponentId?: string | null;
  onSelectComponent: (id: string) => void;
  onNewComponent: () => void;
  onDeleteComponent: (id: string) => void;
}

function timeAgo(dateStr: string): string {
  const date = new Date(dateStr + 'Z');
  const now = new Date();
  const seconds = Math.floor((now.getTime() - date.getTime()) / 1000);

  if (seconds < 60) return 'just now';
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days}d ago`;
  return date.toLocaleDateString();
}

export default function SideNav({
  currentPage,
  onPageChange,
  components,
  selectedComponentId,
  onSelectComponent,
  onNewComponent,
  onDeleteComponent,
}: SideNavProps) {
  return (
    <nav className="w-64 h-screen fixed left-0 top-0 bg-white dark:bg-gray-900 border-r border-gray-200 dark:border-gray-700 flex flex-col">
      <div className="p-6 pb-4">
        <h1 className="text-xl font-semibold text-gray-900 dark:text-white">Component Creator</h1>
        <p className="text-sm text-gray-500 dark:text-gray-400 mt-1">Build React components with AI</p>
      </div>

      {/* Navigation */}
      <div className="px-6 space-y-1">
        <button
          onClick={() => onPageChange('editor')}
          className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg text-left transition-colors ${
            currentPage === 'editor'
              ? 'bg-blue-50 dark:bg-blue-900/20 text-blue-600 dark:text-blue-400'
              : 'text-gray-700 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-800'
          }`}
        >
          <svg className="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
          </svg>
          <span className="font-medium">Editor</span>
        </button>

        <button
          onClick={() => onPageChange('localization')}
          className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg text-left transition-colors ${
            currentPage === 'localization'
              ? 'bg-blue-50 dark:bg-blue-900/20 text-blue-600 dark:text-blue-400'
              : 'text-gray-700 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-800'
          }`}
        >
          <svg className="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M3 5h12M9 3v2m1.048 9.5A18.022 18.022 0 016.412 9m6.088 9h7M11 21l5-10 5 10M12.751 5C11.783 10.77 8.07 15.61 3 18.129" />
          </svg>
          <span className="font-medium">Localization</span>
        </button>
      </div>

      {/* Divider */}
      <div className="mx-6 my-4 border-t border-gray-200 dark:border-gray-700" />

      {/* Components Header + New Button */}
      <div className="px-6 flex items-center justify-between">
        <span className="text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
          Components
        </span>
        <button
          onClick={onNewComponent}
          className="p-1 text-gray-500 hover:text-blue-600 dark:text-gray-400 dark:hover:text-blue-400 transition-colors rounded hover:bg-gray-100 dark:hover:bg-gray-800"
          title="New component"
        >
          <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 4v16m8-8H4" />
          </svg>
        </button>
      </div>

      {/* Component List */}
      <div className="flex-1 overflow-y-auto px-3 mt-2 pb-4">
        {components.length === 0 ? (
          <div className="px-3 py-6 text-center">
            <p className="text-xs text-gray-400 dark:text-gray-500">
              No components yet. Create one using the editor.
            </p>
          </div>
        ) : (
          <div className="space-y-1">
            {components.map(comp => {
              const isActive = currentPage === 'editor' && selectedComponentId === comp.id;
              return (
                <div
                  key={comp.id}
                  className={`group flex items-center rounded-lg transition-colors cursor-pointer ${
                    isActive
                      ? 'bg-blue-50 dark:bg-blue-900/20'
                      : 'hover:bg-gray-50 dark:hover:bg-gray-800'
                  }`}
                >
                  <button
                    onClick={() => onSelectComponent(comp.id)}
                    className="flex-1 text-left px-3 py-2 min-w-0"
                  >
                    <div className={`text-sm font-medium truncate ${
                      isActive
                        ? 'text-blue-600 dark:text-blue-400'
                        : 'text-gray-800 dark:text-gray-200'
                    }`}>
                      {comp.name}
                    </div>
                    {comp.updated_at && (
                      <div className="text-xs text-gray-400 dark:text-gray-500 mt-0.5">
                        {timeAgo(comp.updated_at)}
                      </div>
                    )}
                  </button>
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      onDeleteComponent(comp.id);
                    }}
                    className="p-1.5 mr-1 text-gray-400 hover:text-red-500 dark:text-gray-500 dark:hover:text-red-400 opacity-0 group-hover:opacity-100 transition-all rounded"
                    title="Delete component"
                  >
                    <svg className="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                      <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
                    </svg>
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </nav>
  );
}
