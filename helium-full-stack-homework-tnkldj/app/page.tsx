'use client';

import { useState, useEffect, useCallback } from 'react';
import SideNav from './components/SideNav';
import Editor from './components/Editor';
import LocalizationTable from './components/LocalizationTable';
import { LocalizationDB, ComponentEntry } from './lib/database';

export default function Home() {
  const [currentPage, setCurrentPage] = useState<'editor' | 'localization'>('editor');
  const [selectedComponentId, setSelectedComponentId] = useState<string | null>(null);
  const [components, setComponents] = useState<ComponentEntry[]>([]);
  const [editorKey, setEditorKey] = useState(0);
  const db = LocalizationDB.getInstance();

  const loadComponents = useCallback(async () => {
    try {
      const list = await db.getAllComponents();
      setComponents(list);
    } catch (err) {
      console.error('Failed to load components:', err);
    }
  }, [db]);

  useEffect(() => {
    loadComponents();
  }, [loadComponents]);

  const handleNewComponent = useCallback(() => {
    setSelectedComponentId(null);
    setCurrentPage('editor');
    setEditorKey(k => k + 1);
  }, []);

  const handleSelectComponent = useCallback((id: string) => {
    setSelectedComponentId(id);
    setCurrentPage('editor');
    setEditorKey(k => k + 1);
  }, []);

  const handleComponentSaved = useCallback(() => {
    loadComponents();
  }, [loadComponents]);

  const handleDeleteComponent = useCallback(async (id: string) => {
    try {
      await db.deleteComponent(id);
      if (selectedComponentId === id) {
        setSelectedComponentId(null);
        setEditorKey(k => k + 1);
      }
      loadComponents();
    } catch (err) {
      console.error('Failed to delete component:', err);
    }
  }, [db, selectedComponentId, loadComponents]);

  return (
    <div className="flex h-screen">
      <SideNav
        currentPage={currentPage}
        onPageChange={setCurrentPage}
        components={components}
        selectedComponentId={selectedComponentId}
        onSelectComponent={handleSelectComponent}
        onNewComponent={handleNewComponent}
        onDeleteComponent={handleDeleteComponent}
      />

      <main className="flex-1 ml-64">
        {currentPage === 'editor' && (
          <Editor
            key={editorKey}
            componentId={selectedComponentId}
            onComponentSaved={handleComponentSaved}
          />
        )}
        {currentPage === 'localization' && <LocalizationTable />}
      </main>
    </div>
  );
}
