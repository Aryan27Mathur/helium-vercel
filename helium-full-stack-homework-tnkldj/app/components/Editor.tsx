'use client';

import { useChat } from '@ai-sdk/react';
import { useState, useEffect, useRef, useCallback } from 'react';
import ComponentPreview from './ComponentPreview';
import { LocalizationDB } from '../lib/database';
import {
  extractComponentCode,
  extractTranslations,
  generateComponentName,
} from '../lib/parseAIResponse';

interface EditorProps {
  componentId?: string | null;
  onComponentSaved?: (id: string, name: string) => void;
}

export default function Editor({ componentId, onComponentSaved }: EditorProps) {
  const db = LocalizationDB.getInstance();
  const [input, setInput] = useState('');
  const [currentComponent, setCurrentComponent] = useState<string>('');
  const [savedComponentId, setSavedComponentId] = useState<string | null>(componentId ?? null);
  const [isProcessing, setIsProcessing] = useState(false);
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const hasProcessedRef = useRef<Set<string>>(new Set());

  const savedComponentIdRef = useRef(savedComponentId);
  useEffect(() => { savedComponentIdRef.current = savedComponentId; }, [savedComponentId]);

  const onComponentSavedRef = useRef(onComponentSaved);
  useEffect(() => { onComponentSavedRef.current = onComponentSaved; }, [onComponentSaved]);

  type MessageLike = { id: string; role: string; parts?: Array<{ type: string; text?: string }> };

  const processResponse = useCallback(async (message: MessageLike, allMessages: MessageLike[]) => {
    if (hasProcessedRef.current.has(message.id)) return;
    hasProcessedRef.current.add(message.id);

    setIsProcessing(true);
    try {
      const text = message.parts?.find(p => p.type === 'text')?.text || '';
      const code = extractComponentCode(text);
      if (!code) return;

      setCurrentComponent(code);

      const translationsData = extractTranslations(text);
      if (translationsData) {
        for (const [key, locales] of Object.entries(translationsData)) {
          await db.upsertLocalization(key, locales);
        }
      }

      const firstUserMsg = allMessages.find(m => m.role === 'user');
      const name = firstUserMsg
        ? generateComponentName(firstUserMsg.parts?.find(p => p.type === 'text')?.text || 'Untitled')
        : 'Untitled Component';

      const chatHistoryJson = JSON.stringify(allMessages);
      const currentSavedId = savedComponentIdRef.current;

      if (currentSavedId) {
        await db.updateComponent(currentSavedId, { code, chat_history: chatHistoryJson });
        onComponentSavedRef.current?.(currentSavedId, name);
      } else {
        const id = Date.now().toString(36) + Math.random().toString(36).slice(2, 9);
        await db.createComponent({ id, name, code, chat_history: chatHistoryJson });
        setSavedComponentId(id);
        onComponentSavedRef.current?.(id, name);
      }
    } catch (err) {
      console.error('Failed to process AI response:', err);
    } finally {
      setIsProcessing(false);
    }
  }, [db]);

  const { messages, sendMessage, status, setMessages } = useChat();

  useEffect(() => {
    if (status !== 'ready' || messages.length === 0) return;

    const lastMessage = messages[messages.length - 1];
    if (!lastMessage || lastMessage.role !== 'assistant') return;
    if (hasProcessedRef.current.has(lastMessage.id)) return;

    processResponse(lastMessage, messages);
  }, [status, messages, processResponse]);

  // Load existing component when componentId changes
  useEffect(() => {
    if (!componentId) {
      setCurrentComponent('');
      setSavedComponentId(null);
      setMessages([]);
      hasProcessedRef.current.clear();
      return;
    }

    let cancelled = false;
    (async () => {
      try {
        const component = await db.getComponent(componentId);
        if (cancelled || !component) return;
        setCurrentComponent(component.code);
        setSavedComponentId(componentId);

        const chatHistory = JSON.parse(component.chat_history || '[]');
        if (chatHistory.length > 0) {
          setMessages(chatHistory);
          chatHistory.forEach((m: { id: string }) => hasProcessedRef.current.add(m.id));
        }
      } catch (err) {
        console.error('Failed to load component:', err);
      }
    })();

    return () => { cancelled = true; };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [componentId]);

  // Auto-scroll chat
  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages]);

  const handleSubmit = useCallback(async (e: React.FormEvent) => {
    e.preventDefault();
    if (!input.trim()) return;

    const text = input;
    setInput('');

    let keys: string[] = [];
    try {
      keys = await db.getAllKeys();
    } catch { /* proceed without keys */ }

    sendMessage(
      { text },
      { body: { translationKeys: keys } },
    );
  }, [input, sendMessage, db]);

  const handleKeyDown = useCallback((e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      handleSubmit(e);
    }
  }, [handleSubmit]);

  const isStreaming = status === 'streaming' || status === 'submitted';

  return (
    <div className="flex h-full">
      {/* Chat Section */}
      <div className="w-1/2 flex flex-col relative">
        <div className="flex-1 overflow-y-auto p-6 pb-32">
          <div className="max-w-2xl mx-auto">
            <div className="mb-8">
              <h1 className="text-2xl font-bold text-gray-900 dark:text-white mb-2">
                React Component Creator
              </h1>
              <p className="text-gray-600 dark:text-gray-400">
                Describe the React component you want to create. All text will be automatically localized.
              </p>
            </div>

            {messages.length === 0 && (
              <div className="bg-gray-50 dark:bg-gray-800 rounded-lg p-6 mb-6">
                <h3 className="font-semibold text-gray-900 dark:text-white mb-3">Try these examples:</h3>
                <div className="space-y-2 text-sm text-gray-600 dark:text-gray-400">
                  <div>&bull; &quot;Create a modern pricing card with features list&quot;</div>
                  <div>&bull; &quot;Build a user profile card with avatar and social links&quot;</div>
                  <div>&bull; &quot;Make a responsive navigation menu&quot;</div>
                  <div>&bull; &quot;Design a contact form with validation&quot;</div>
                </div>
              </div>
            )}

            {messages.map(message => (
              <div key={message.id} className="mb-6">
                <div className={`flex ${message.role === 'user' ? 'justify-end' : 'justify-start'}`}>
                  <div className={`max-w-3xl rounded-lg px-4 py-3 ${
                    message.role === 'user'
                      ? 'bg-blue-500 text-white ml-12'
                      : 'bg-gray-100 dark:bg-gray-800 text-gray-900 dark:text-white mr-12'
                  }`}>
                    <div className="text-sm font-medium mb-1">
                      {message.role === 'user' ? 'You' : 'AI Assistant'}
                    </div>
                    {message.parts?.map((part, i) => {
                      if (part.type === 'text') {
                        return (
                          <div key={`${message.id}-${i}`} className="whitespace-pre-wrap text-sm">
                            {part.text}
                          </div>
                        );
                      }
                      return null;
                    })}
                  </div>
                </div>
              </div>
            ))}

            {isStreaming && messages[messages.length - 1]?.role !== 'assistant' && (
              <div className="flex justify-start mb-6">
                <div className="bg-gray-100 dark:bg-gray-800 rounded-lg px-4 py-3 mr-12">
                  <div className="flex items-center gap-2 text-sm text-gray-500 dark:text-gray-400">
                    <div className="flex gap-1">
                      <div className="w-2 h-2 rounded-full bg-blue-500 animate-bounce" style={{ animationDelay: '0ms' }} />
                      <div className="w-2 h-2 rounded-full bg-blue-500 animate-bounce" style={{ animationDelay: '150ms' }} />
                      <div className="w-2 h-2 rounded-full bg-blue-500 animate-bounce" style={{ animationDelay: '300ms' }} />
                    </div>
                    Generating component...
                  </div>
                </div>
              </div>
            )}

            {isProcessing && (
              <div className="flex justify-center mb-4">
                <div className="flex items-center gap-2 text-sm text-green-600 dark:text-green-400 bg-green-50 dark:bg-green-900/20 rounded-full px-4 py-2">
                  <svg className="w-4 h-4 animate-spin" fill="none" viewBox="0 0 24 24">
                    <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" />
                    <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
                  </svg>
                  Saving component &amp; translations...
                </div>
              </div>
            )}

            <div ref={messagesEndRef} />
          </div>
        </div>

        {/* Fixed Chat Input */}
        <div className="absolute bottom-0 left-0 right-0 bg-white dark:bg-gray-900 border-t border-gray-200 dark:border-gray-700 p-6">
          <div className="max-w-2xl mx-auto">
            <form onSubmit={handleSubmit}>
              <div className="relative flex items-end bg-white dark:bg-zinc-800 border border-zinc-200 dark:border-zinc-700 rounded-2xl shadow-lg hover:shadow-xl transition-shadow duration-200">
                <textarea
                  className="flex-1 px-6 py-4 bg-transparent text-lg placeholder-zinc-500 dark:placeholder-zinc-400 focus:outline-none resize-none min-h-[56px] max-h-32 overflow-y-auto"
                  value={input}
                  placeholder={savedComponentId ? 'Describe changes to this component...' : 'Describe the React component you want to create...'}
                  onChange={e => setInput(e.currentTarget.value)}
                  onKeyDown={handleKeyDown}
                  rows={1}
                  style={{ height: 'auto', minHeight: '56px' }}
                  onInput={e => {
                    const target = e.target as HTMLTextAreaElement;
                    target.style.height = 'auto';
                    target.style.height = Math.min(target.scrollHeight, 128) + 'px';
                  }}
                  disabled={isStreaming}
                />
                <button
                  type="submit"
                  disabled={!input.trim() || isStreaming}
                  className="mr-2 mb-2 p-3 bg-blue-500 hover:bg-blue-600 disabled:bg-zinc-300 dark:disabled:bg-zinc-600 text-white rounded-xl transition-colors duration-200 disabled:cursor-not-allowed"
                >
                  <svg
                    width="20"
                    height="20"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  >
                    <path d="m22 2-7 20-4-9-9-4Z" />
                    <path d="M22 2 11 13" />
                  </svg>
                </button>
              </div>
            </form>
          </div>
        </div>
      </div>

      {/* Preview Section */}
      <div className="w-1/2 border-l border-gray-200 dark:border-gray-700">
        <ComponentPreview componentCode={currentComponent} />
      </div>
    </div>
  );
}
